-- Set the target account UUID after running preview_superstar_import.sql.
-- Run this entire DO block as one query in the Supabase SQL Editor.
do $$
declare
  target constant uuid := null;
  imported_count integer;
begin
  if target is null or not exists (
    select 1 from performance_registration_private.allowed_users where user_id = target
  ) then
    raise exception 'Supply the UUID of an authorized web account';
  end if;

  create table if not exists performance_registration_private.superstar_import_archive (
    source_id uuid primary key,
    source_version bigint not null,
    source_created_at timestamptz not null,
    source_updated_at timestamptz not null,
    source_payload jsonb not null
  );
  revoke all on performance_registration_private.superstar_import_archive from public, anon, authenticated;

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
  ), inserted as (
    insert into public.performance_registrations
      (id, owner_id, kind, show_name, city, show_time, sale_time, ticket_round, customer, contact,
       phone, wechat, note, attendees, paid_cents, refund_cents)
    select p.id, target, p.kind, p.show_name, p.city, p.show_time, p.sale_time, p.ticket_round,
      '客户', coalesce(nullif(p.phone, ''), p.wechat), p.phone, p.wechat, p.note,
      case when p.kind = 'intent' then '[]'::jsonb else (
        select jsonb_agg(jsonb_build_object(
          'id', lower(person->>'Id'), 'name', btrim(person->>'Name'),
          'documentType', coalesce(person->>'DocumentType', '身份证'), 'documentTypeName', '',
          'documentNumber', case when coalesce(person->>'DocumentType', '身份证') = '身份证'
            then upper(btrim(person->>'DocumentNumber')) else btrim(person->>'DocumentNumber') end,
          'ticketRequests', case when nullif(btrim(person->>'TicketRequest'), '') is null then '[]'::jsonb
            else jsonb_build_array(btrim(person->>'TicketRequest')) end,
          'feeCents', case when p.uses_legacy_fees then
            round(running_fee * 100) - round((running_fee - legacy_fee) * 100)
            else div(p.due_cents, p.person_count) + case when ordinal <= mod(p.due_cents, p.person_count) then 1 else 0 end
            end,
          'profitCents', div(p.profit_cents, p.person_count) +
            case when ordinal <= abs(mod(p.profit_cents, p.person_count)) then sign(p.profit_cents) else 0 end,
          'issued', case when p.old_status = '部分出票' then
            coalesce(person->>'Status' in ('已出票', '未结清', '已完成'), false)
            else p.old_status in ('已出票', '未结清', '已完成') end
        ) order by ordinal)
        from (
          select person, ordinal, legacy_fee, sum(legacy_fee) over (order by ordinal) as running_fee
          from jsonb_array_elements(p.people) with ordinality as a(person, ordinal)
          cross join lateral (
            select greatest(0, case when (person->>'Fee')::numeric > 0
              then (person->>'Fee')::numeric else p.legacy_unit_fee end) as legacy_fee
          ) fees
        ) allocations
      ) end, p.paid_cents, p.refund_cents
    from import_plan p
    where cardinality(p.issues) = 0
    on conflict (id) do nothing
    returning id
  )
  insert into performance_registration_private.superstar_import_archive
  select p.id, p.record_version, p.created_at, p.updated_at, p.payload
  from import_plan p join inserted i on i.id = p.id
  on conflict (source_id) do nothing;

  get diagnostics imported_count = row_count;
  raise notice 'New archive rows: %', imported_count;
end $$;
