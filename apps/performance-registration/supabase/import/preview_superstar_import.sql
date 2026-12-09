-- Read-only preflight. Run this single query in the Supabase SQL Editor.
with source as (
  select s.*, s.payload->>'Status' as old_status,
    case when s.payload->>'IsIntent' = 'true' then 'intent' else 'formal' end as kind,
    btrim(coalesce(s.payload->>'ShowName', '')) as show_name,
    btrim(coalesce(s.payload->>'City', '')) as city,
    btrim(coalesce(s.payload->>'Phone', '')) as phone,
    btrim(coalesce(s.payload->>'WechatId', '')) as wechat,
    coalesce(s.payload->>'Note', '') as note,
    nullif(s.payload->>'PerformanceTime', '')::timestamptz at time zone 'Asia/Shanghai' as show_time,
    nullif(s.payload->>'SaleTime', '')::timestamptz at time zone 'Asia/Shanghai' as sale_time,
    (s.payload->>'TicketRound')::integer as ticket_round,
    coalesce((s.payload->>'ReceivedAmount')::numeric, (s.payload->>'PaidAmount')::numeric, 0) as received,
    coalesce((s.payload->>'RefundedAmount')::numeric, 0) as refunded,
    coalesce((s.payload->>'Profit')::numeric, 0) as profit,
    case when jsonb_typeof(s.payload->'Attendees') = 'array' then s.payload->'Attendees' else '[]'::jsonb end as people,
    coalesce(nullif((s.payload->>'UnitFee')::numeric, 0), 0) as legacy_unit_fee,
    coalesce((s.payload->>'TicketFaceValue')::numeric, (s.payload->>'Cost')::numeric) as base_amount
  from public.performance_customers s
  where s.deleted_at is null
), totals as (
  select s.*,
    jsonb_array_length(people) as person_count,
    case
      when base_amount is not null or (payload->>'RushFee')::numeric <> 0 then
        greatest(0, coalesce(base_amount, 0) + coalesce((payload->>'RushFee')::numeric, 0) + profit)
      when legacy.has_positive_fee then legacy.total_fee
    end as due,
    (base_amount is null and coalesce((payload->>'RushFee')::numeric, 0) = 0) as uses_legacy_fees,
    legacy.valid_people,
    legacy.has_unknown_issue
  from source s
  cross join lateral (
    select
      coalesce(bool_and(
        greatest(0, case when (p->>'Fee')::numeric > 0 then (p->>'Fee')::numeric else s.legacy_unit_fee end) > 0
      ), false) as has_positive_fee,
      sum(greatest(0, case when (p->>'Fee')::numeric > 0 then (p->>'Fee')::numeric else s.legacy_unit_fee end)) as total_fee,
      coalesce(bool_and(coalesce(
        p->>'Id' ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        and length(btrim(p->>'Name')) between 1 and 80
        and length(btrim(p->>'DocumentNumber')) between 1 and 40
        and coalesce(p->>'DocumentType', '身份证') in
          ('身份证', '护照', '港澳居民来往内地通行证', '台湾居民来往大陆通行证')
        and (coalesce(p->>'DocumentType', '身份证') <> '身份证'
          or btrim(p->>'DocumentNumber') ~ '^[0-9]{17}[0-9Xx]$'),
        false
      )), false) and count(*) = count(distinct lower(p->>'Id')) as valid_people,
      coalesce(bool_or(coalesce(p->>'Status', '') not in ('', '待出票', '已出票', '未结清', '已完成')), false) as has_unknown_issue
    from jsonb_array_elements(s.people) as p
  ) legacy
), amounts as (
  select t.*, round(received * 100) as paid_cents, round(refunded * 100) as refund_cents,
    round(due * 100) as due_cents, round(profit * 100) as profit_cents
  from totals t
), import_plan as (
  select a.*, array_remove(array[
      case when exists (select 1 from public.performance_registrations r where r.id = a.id) then '已存在同一 UUID' end,
      case when length(show_name) not between 1 and 120 or length(city) not between 1 and 60 then '演出名称或城市不符合要求' end,
      case when (phone = '' and wechat = '') or length(phone) > 40 or length(wechat) > 120 then '联系方式缺失或过长' end,
      case when length(note) > 2000 then '备注过长' end,
      case when show_time is not null and sale_time > show_time then '开票时间晚于演出时间' end,
      case when ticket_round not between 1 and 999 then '开票轮次超出 1–999' end,
      case when received < 0 or refunded < 0 or refunded > received or paid_cents > 99999999999 then '实收或退款异常' end,
      case when kind = 'formal' and show_time is null then '正式登记缺少演出时间' end,
      case when kind = 'formal' and (person_count not between 1 and 100 or not valid_people) then '观演人或证件需要核对' end,
      case when kind = 'formal' and (due is null or (due = 0 and received > 0) or due_cents > 99999999999
        or abs(profit_cents) > 99999999999) then '缺少可靠应收或金额超限' end,
      case when kind = 'formal' and (coalesce(old_status, '') not in ('待出票', '部分出票', '已出票', '未结清', '已完成')
        or has_unknown_issue
        or (old_status = '部分出票' and not (
          exists(select 1 from jsonb_array_elements(people) p where p->>'Status' = '待出票')
          and exists(select 1 from jsonb_array_elements(people) p where p->>'Status' in ('已出票', '未结清', '已完成'))
        ))) then '出票状态需要人工核对' end,
      case when kind = 'intent' and (coalesce(old_status, '') <> '待开售' or paid_cents <> 0 or refund_cents <> 0
        or person_count <> 0) then '意向状态或金额需要人工核对' end
    ], null) as issues
  from amounts a
)

select
  count(*) filter (where cardinality(issues) = 0) as ready,
  count(*) filter (where cardinality(issues) > 0) as skipped,
  (select count(*) from public.performance_customers where deleted_at is not null) as soft_deleted,
  coalesce(sum(due_cents) filter (where cardinality(issues) = 0 and kind = 'formal'), 0) as ready_due_cents,
  coalesce(sum(profit_cents) filter (where cardinality(issues) = 0 and kind = 'formal'), 0) as ready_profit_cents,
  coalesce(jsonb_agg(jsonb_build_object('id', id, 'issues', issues) order by id)
    filter (where cardinality(issues) > 0), '[]'::jsonb) as skipped_details
from import_plan;
