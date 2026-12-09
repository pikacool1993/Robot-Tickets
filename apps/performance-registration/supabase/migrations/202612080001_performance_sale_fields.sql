begin;

alter table public.performance_registrations
  add column sale_time timestamp(0) without time zone,
  add column ticket_round smallint;

alter table public.performance_registrations
  add constraint performance_ticket_round_range
    check (ticket_round is null or ticket_round between 1 and 999),
  add constraint performance_sale_after_show
    check (sale_time is null or show_time is null or sale_time <= show_time);

grant insert (sale_time, ticket_round)
on public.performance_registrations to authenticated;
grant update (sale_time, ticket_round)
on public.performance_registrations to authenticated;

commit;
