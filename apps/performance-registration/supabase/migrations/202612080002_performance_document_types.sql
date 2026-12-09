begin;

create or replace function performance_registration_private.validate_registration()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  person jsonb;
  document_type text;
  document_type_name text;
  document_number text;
begin
  for person in select value from jsonb_array_elements(new.attendees)
  loop
    document_type := coalesce(person->>'documentType', '身份证');
    document_type_name := coalesce(person->>'documentTypeName', '');
    document_number := coalesce(person->>'documentNumber', '');

    if coalesce(
      jsonb_typeof(person) = 'object'
      and person->>'id' ~ '^[0-9a-f-]{36}$'
      and length(trim(person->>'name')) between 1 and 80
      and document_type in ('身份证', '护照', '港澳居民来往内地通行证', '台湾居民来往大陆通行证', '其他')
      and length(trim(document_number)) between 1 and 40
      and (document_type <> '身份证' or document_number ~ '^[0-9]{17}[0-9Xx]$')
      and (document_type <> '其他' or length(trim(document_type_name)) between 1 and 40)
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

commit;
