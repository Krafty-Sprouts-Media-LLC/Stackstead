-- Phase 5, basic observe: check-ins. A job that runs inside an app calls its
-- check-in's URL when it finishes (or /fail when it fails); a call that does
-- not come within the rhythm and its grace is a missed run. The token is a
-- URL secret that admins can see again and renew, not a password.

-- +goose Up
create table checkins (
    id            uuid primary key,
    workspace_id  uuid not null references workspaces (id) on delete cascade,
    service_id    uuid references services (id) on delete cascade,
    name          text not null,
    every_minutes int,
    daily_at      text,
    time_zone     text not null default 'UTC',
    grace_minutes int not null default 0, -- 0: 10% of the rhythm, at least 5 minutes
    token         text not null unique,
    last_ok_at    timestamptz,
    last_fail_at  timestamptz,
    created_at    timestamptz not null default now(),
    check ((every_minutes is null) <> (daily_at is null))
);

create table checkin_events (
    checkin_id uuid not null references checkins (id) on delete cascade,
    at         timestamptz not null,
    ok         boolean not null
);
create index checkin_events_at on checkin_events (checkin_id, at desc);

-- +goose Down
drop table checkin_events;
drop table checkins;
