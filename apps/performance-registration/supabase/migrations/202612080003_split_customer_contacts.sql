begin;

alter table public.performance_registrations
  add column phone text not null default '',
  add column wechat text not null default '';

update public.performance_registrations
set phone = case
      when regexp_replace(btrim(coalesce(contact, '')), '[^0-9]', '', 'g') ~ '^[0-9]{7,20}$'
        then btrim(contact)
      else ''
    end,
    wechat = case
      when regexp_replace(btrim(coalesce(contact, '')), '[^0-9]', '', 'g') ~ '^[0-9]{7,20}$'
        then ''
      else btrim(coalesce(contact, ''))
    end
where phone = '' and wechat = '';

alter table public.performance_registrations
  add constraint performance_phone_length check (length(phone) <= 40),
  add constraint performance_wechat_length check (length(wechat) <= 120);

grant insert (phone, wechat)
on public.performance_registrations to authenticated;
grant update (phone, wechat)
on public.performance_registrations to authenticated;

create or replace function public.convert_performance_intent(intent_id uuid, expected_version integer, draft jsonb)
returns uuid
language plpgsql
security definer
set search_path = ''
as $$
declare
  new_id uuid;
  legacy_contact text;
begin
  if not public.can_use_performance_registration() then
    raise insufficient_privilege;
  end if;

  update public.performance_registrations
  set converted_at = now()
  where id = intent_id and owner_id = auth.uid() and version = expected_version
    and kind = 'intent' and converted_at is null;

  if not found then
    raise exception using errcode = 'P0002', message = 'Intent changed or already converted';
  end if;

  legacy_contact := coalesce(nullif(trim(draft->>'phone'), ''), nullif(trim(draft->>'wechat'), ''), '客户');

  insert into public.performance_registrations
    (kind, show_name, city, show_time, customer, contact, note, attendees, paid_cents, refund_cents,
     sale_time, ticket_round, phone, wechat)
  values ('formal', draft->>'show_name', draft->>'city', (draft->>'show_time')::timestamp,
    legacy_contact, legacy_contact, draft->>'note', draft->'attendees',
    (draft->>'paid_cents')::bigint, (draft->>'refund_cents')::bigint,
    nullif(draft->>'sale_time', '')::timestamp, nullif(draft->>'ticket_round', '')::smallint,
    coalesce(draft->>'phone', ''), coalesce(draft->>'wechat', ''))
  returning id into new_id;

  return new_id;
end;
$$;

commit;
