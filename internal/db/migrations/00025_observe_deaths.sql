-- Phase 5, basic observe: each copy of a service that died (the helper
-- replaced it, or Docker restarted it), for the "Crashing" alert and to mark
-- deaths on a service's charts. Kept 30 days.

-- +goose Up
create table service_deaths (
    service_id uuid not null,
    server_id  uuid not null references servers (id) on delete cascade,
    at         timestamptz not null,
    exit_code  int not null,
    container  text not null,
    primary key (service_id, at, container)
);

-- +goose Down
drop table service_deaths;
