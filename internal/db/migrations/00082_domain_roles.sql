-- An app's main address (#1089, #1161). Each own domain has a role: main
-- (the address the app is known by), redirect (sends visitors to the main
-- address, keeping the path and query) or serves (serves the app too). The
-- Stackstead (temporary) address is not stored; it is main when no own domain
-- is, and otherwise follows services.temporary_role (redirect or serves).
-- Today's domains keep working: each app's first own domain without a path
-- becomes main, as the owner asked, and the others keep serving.

-- +goose Up
alter table domains add column role text not null default 'serves'
    check (role in ('main', 'redirect', 'serves'));
alter table services add column temporary_role text not null default 'redirect'
    check (temporary_role in ('redirect', 'serves'));

update domains d set role = 'main'
from (
    select distinct on (service_id) id from domains
    where coalesce(path_prefix, '') = '' and host not like '*.%'
    order by service_id, created_at, id
) first
where d.id = first.id;

-- One main address per app (an app is one service in one environment).
create unique index domains_one_main on domains (service_id) where role = 'main';

-- +goose Down
drop index domains_one_main;
alter table services drop column temporary_role;
alter table domains drop column role;
