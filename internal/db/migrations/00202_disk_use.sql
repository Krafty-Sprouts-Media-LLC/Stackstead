-- #2521, #2524 What fills each server's disk, kept: the last measure, so its
-- page shows it at once and a restart loses nothing, and what each volume and
-- each part's own writing took on each day, so what grew can be named.

-- +goose Up
create table disk_reports (
    server_id uuid primary key references servers (id) on delete cascade,
    at        timestamptz,                -- when it was measured; null before the first
    report    jsonb,                      -- the helper's own (proto.DiskReport)
    tried_at  timestamptz not null,       -- the last try, a failed one too
    error     text not null default ''    -- why the last try failed
);

create table disk_days (
    server_id      uuid not null references servers (id) on delete cascade,
    day            date not null,
    thing          text not null,         -- volume:<its name>, or part:<its id> for what it wrote outside them
    environment_id uuid,                  -- the copy of an app it is for; no reference: an app deleted keeps its days
    bytes          bigint not null,
    primary key (server_id, day, thing)
);
create index disk_days_environment on disk_days (environment_id, day);

-- +goose Down
drop table disk_days;
drop table disk_reports;
