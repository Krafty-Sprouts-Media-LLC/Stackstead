-- Phase 5, basic observe: uptime checks. Each public address of an app is
-- checked every minute from the control server; results are kept 7 days and
-- a row a day for 90, with the incidents (down from when to when, and why).

-- +goose Up
create table uptime_checks (
    id              uuid primary key,
    workspace_id    uuid not null references workspaces (id) on delete cascade,
    service_id      uuid not null references services (id) on delete cascade,
    address         text not null,
    path            text not null default '/',
    word            text not null default '',
    cert_expires_at timestamptz,
    created_at      timestamptz not null default now(),
    unique (service_id, address)
);

create table uptime_results (
    check_id uuid not null references uptime_checks (id) on delete cascade,
    at       timestamptz not null,
    up       boolean, -- null: could not check (the control server was cut off)
    status   int,
    ms       int,
    error    text not null default '',
    primary key (check_id, at)
);

create table uptime_days (
    check_id   uuid not null references uptime_checks (id) on delete cascade,
    day        date not null,
    up_share   real,
    slowest_ms int,
    primary key (check_id, day)
);

create table uptime_incidents (
    id         uuid primary key,
    check_id   uuid not null references uptime_checks (id) on delete cascade,
    started_at timestamptz not null,
    ended_at   timestamptz,
    cause      text not null
);
create index uptime_incidents_check on uptime_incidents (check_id, started_at desc);

-- +goose Down
drop table uptime_incidents;
drop table uptime_days;
drop table uptime_results;
drop table uptime_checks;
