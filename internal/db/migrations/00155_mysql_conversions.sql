-- Make it a managed database (#96, decision 0020 section 7): a MariaDB or
-- MySQL app part's data moved by a dump into a new managed part, its apps
-- switched to it, and the old part kept, stopped, for 30 days.
--
-- A run is either finished or undone, never left half done: detail keeps
-- what the undo needs (the new part, the apps it stopped, whether the
-- apps were switched), so a control server that restarts mid-run undoes
-- it, or finishes it once the switch is recorded. No password is in it.
--
-- An import (kind 'import') fills a managed part a Compose import just made
-- from the volume an earlier run of the stack left on the server, if there
-- is one: part_id is then empty, database_id is that part, and a failure
-- holds the part and its apps stopped, the old volume untouched.

-- +goose Up
create table mysql_conversions (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    part_id      uuid references services (id) on delete set null, -- the old app part
    database_id  uuid references services (id) on delete set null, -- the new managed part
    kind         text not null default 'convert' check (kind in ('convert', 'import')),
    part_name    text not null,
    state        text not null check (state in ('running', 'passed', 'failed')),
    step         integer not null default 0,
    reason       text not null default '',
    detail       jsonb not null default '{}',
    started_by   text not null default '',
    started_at   timestamptz not null default now(),
    ended_at     timestamptz,
    kept_until   timestamptz, -- the old part is removed after it
    cleaned_at   timestamptz
);
create unique index mysql_conversions_one on mysql_conversions (part_id) where state = 'running';
create unique index mysql_conversions_one_import on mysql_conversions (database_id) where state = 'running' and kind = 'import';
create index mysql_conversions_latest on mysql_conversions (part_id, started_at desc);

-- +goose Down
drop table mysql_conversions;
