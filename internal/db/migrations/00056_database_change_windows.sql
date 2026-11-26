-- Phase 9 database tools, task 5: an owner's 15 minutes of changes to a
-- database. One row per time changes were allowed: who opened it, until
-- when, the snapshot taken first (none when the database was over the
-- snapshot limit and the owner went on), when the owner's page last said it
-- was still open, and when and why it ended. At most one is open per
-- database. Statements are recorded in Activity, never here.

-- +goose Up
create table database_change_windows (
    id              uuid primary key,
    workspace_id    uuid not null references workspaces (id) on delete cascade,
    service_id      uuid not null references services (id) on delete cascade,
    opened_by       uuid references users (id) on delete set null,
    opened_by_label text not null default '',
    opened_at       timestamptz not null default now(),
    until           timestamptz not null,
    seen_at         timestamptz not null default now(),
    snapshot_id     uuid references snapshots (id) on delete set null,
    too_large_bytes bigint not null default 0,
    ended_at        timestamptz,
    ended_why       text not null default ''
);
create unique index database_change_windows_open on database_change_windows (service_id) where ended_at is null;

-- +goose Down
drop table database_change_windows;
