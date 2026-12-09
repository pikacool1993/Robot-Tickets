begin;

create schema if not exists performance_registration_private;

create table performance_registration_private.allowed_users (
  user_id uuid primary key references auth.users(id) on delete cascade
);

create function public.can_use_performance_registration()
returns boolean
language sql
stable
security definer
set search_path = ''
as $$
  select exists (
    select 1 from performance_registration_private.allowed_users
    where user_id = auth.uid()
  );
$$;

revoke all on function public.can_use_performance_registration() from public, anon;
grant execute on function public.can_use_performance_registration() to authenticated;

create table public.performance_registrations (
  id uuid primary key default gen_random_uuid(),
  owner_id uuid not null default auth.uid() references auth.users(id) on delete cascade,
  version integer not null default 1,
  kind text not null check (kind in ('formal', 'intent')),
  show_name text not null check (length(trim(show_name)) between 1 and 120),
  city text not null check (length(trim(city)) between 1 and 60),
  show_time timestamp(0) without time zone,
  customer text not null check (length(trim(customer)) between 1 and 80),
  contact text not null check (length(trim(contact)) between 1 and 120),
  note text not null default '' check (length(note) <= 2000),
  attendees jsonb not null default '[]',
  paid_cents bigint not null default 0 check (paid_cents between 0 and 99999999999),
  refund_cents bigint not null default 0 check (refund_cents between 0 and paid_cents),
  converted_at timestamptz,
  constraint registration_kind_data check (
    (kind = 'formal' and show_time is not null and converted_at is null
      and jsonb_array_length(attendees) between 1 and 100)
    or
    (kind = 'intent' and jsonb_array_length(attendees) = 0 and paid_cents = 0 and refund_cents = 0)
  )
);

create function performance_registration_private.validate_registration()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  person jsonb;
begin
  for person in select value from jsonb_array_elements(new.attendees)
  loop
    if coalesce(
      jsonb_typeof(person) = 'object'
      and person->>'id' ~ '^[0-9a-f-]{36}$'
      and length(trim(person->>'name')) between 1 and 80
      and person->>'documentNumber' ~ '^[0-9]{17}[0-9X]$'
      and jsonb_typeof(person->'ticketRequests') = 'array'
      and not jsonb_path_exists(person->'ticketRequests', '$[*] ? (@.type() != "string")')
      and jsonb_typeof(person->'issued') = 'boolean'
      and jsonb_typeof(person->'feeCents') = 'number'
      and person->>'feeCents' ~ '^[0-9]{1,11}$'
      and jsonb_typeof(person->'profitCents') = 'number'
      and person->>'profitCents' ~ '^-?[0-9]{1,11}$',
      false
    ) is false then
      raise check_violation using message = 'Invalid attendee';
    end if;
  end loop;
  if tg_op = 'UPDATE' then
    new.version := old.version + 1;
  end if;
  return new;
end;
$$;

create trigger validate_performance_registration
before insert or update on public.performance_registrations
for each row execute function performance_registration_private.validate_registration();

create index performance_registrations_owner_id_idx on public.performance_registrations(owner_id, id);

alter table public.performance_registrations enable row level security;

create policy access_own_performance_registrations on public.performance_registrations
for all to authenticated
using (owner_id = (select auth.uid()) and (select public.can_use_performance_registration()))
with check (owner_id = (select auth.uid()) and (select public.can_use_performance_registration()));

revoke all on public.performance_registrations from public, anon, authenticated;
grant select, delete on public.performance_registrations to authenticated;
grant insert (kind, show_name, city, show_time, customer, contact, note, attendees, paid_cents, refund_cents)
on public.performance_registrations to authenticated;
grant update (show_name, city, show_time, customer, contact, note, attendees, paid_cents, refund_cents)
on public.performance_registrations to authenticated;

create function public.convert_performance_intent(intent_id uuid, expected_version integer, draft jsonb)
returns uuid
language plpgsql
security definer
set search_path = ''
as $$
declare
  new_id uuid;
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

  insert into public.performance_registrations
    (kind, show_name, city, show_time, customer, contact, note, attendees, paid_cents, refund_cents)
  values ('formal', draft->>'show_name', draft->>'city', (draft->>'show_time')::timestamp,
    draft->>'customer', draft->>'contact', draft->>'note', draft->'attendees',
    (draft->>'paid_cents')::bigint, (draft->>'refund_cents')::bigint)
  returning id into new_id;

  return new_id;
end;
$$;

revoke all on function public.convert_performance_intent(uuid, integer, jsonb) from public, anon;
grant execute on function public.convert_performance_intent(uuid, integer, jsonb) to authenticated;

commit;
