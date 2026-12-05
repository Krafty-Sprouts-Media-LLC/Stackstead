-- +goose Up
-- #251 part 2 (design docs/superpowers/specs/2026-12-04-change-backup-key-design.md):
-- changing a workspace's backup key, step by step. Each step can run again
-- safely, so a control server that restarts resumes from what is recorded
-- here. One change at a time per workspace.
create table backup_key_changes (
    id                uuid primary key,
    workspace_id      uuid not null references workspaces(id) on delete cascade,
    state             text not null check (state in ('making', 'adding', 'proving', 'switching', 'platform',
                          'removing', 'done', 'cancelling', 'cancelled', 'failed')),
    from_generation   int not null check (from_generation >= 1),
    to_generation     int not null check (to_generation > from_generation),
    started_by        uuid references users(id) on delete set null,
    started_by_label  text not null default '',
    rotate_access     boolean not null default false,
    started_at        timestamptz not null,
    saved_at          timestamptz,
    switched_at       timestamptz,
    platform_asked_at timestamptz,
    platform_at       timestamptz,
    finished_at       timestamptz,
    -- what it does or waits for now, for people
    message           text not null default '',
    -- why it stopped, when a test failed ('' for a cancel)
    failed_reason     text not null default '',
    -- when the owners were told a storage has not answered for 24 hours
    told_down_at      timestamptz
);
create unique index backup_key_changes_one_open on backup_key_changes (workspace_id)
    where state not in ('done', 'cancelled', 'failed');

-- One row per storage: where the new key is in it. The storage is named
-- here too: it cannot be removed during a change, but the record outlives it.
create table backup_key_change_storages (
    change_id    uuid not null references backup_key_changes(id) on delete cascade,
    storage_id   uuid not null,
    name         text not null,
    status       text not null default 'waiting' check (status in ('waiting', 'added', 'proven', 'removed')),
    new_key_id   text,
    old_key_id   text,
    -- the new key was taken out again (a cancel), or was never in it
    new_removed  boolean not null default false,
    proof        text not null default '',
    last_error   text not null default '',
    last_try_at  timestamptz,
    down_since   timestamptz,
    primary key (change_id, storage_id)
);

-- One row per database that keeps every change: when its changes moved to
-- the new key's place (its old generation ended, the new one started), and
-- when the new place's first base backup finished. A restart never
-- switches a database twice.
create table backup_key_change_databases (
    change_id         uuid not null references backup_key_changes(id) on delete cascade,
    service_id        uuid not null,
    server_id         uuid,
    old_generation_id uuid not null,
    new_generation_id uuid not null,
    switched_at       timestamptz not null,
    base_at           timestamptz,
    primary key (change_id, service_id)
);

-- A generation of changes ends, and the next starts, when the key changes.
alter table pitr_generations drop constraint pitr_generations_start_reason_check;
alter table pitr_generations add constraint pitr_generations_start_reason_check
    check (start_reason in ('on', 'timeline', 'storage', 'resumed', 'disk', 'key'));
alter table pitr_generations drop constraint pitr_generations_end_reason_check;
alter table pitr_generations add constraint pitr_generations_end_reason_check
    check (end_reason in ('timeline', 'storage', 'off', 'no-policy', 'removed', 'disk', 'key'));

-- +goose Down
update pitr_generations set end_reason = 'storage' where end_reason = 'key';
update pitr_generations set start_reason = 'storage' where start_reason = 'key';
alter table pitr_generations drop constraint pitr_generations_end_reason_check;
alter table pitr_generations add constraint pitr_generations_end_reason_check
    check (end_reason in ('timeline', 'storage', 'off', 'no-policy', 'removed', 'disk'));
alter table pitr_generations drop constraint pitr_generations_start_reason_check;
alter table pitr_generations add constraint pitr_generations_start_reason_check
    check (start_reason in ('on', 'timeline', 'storage', 'resumed', 'disk'));
drop table backup_key_change_databases;
drop table backup_key_change_storages;
drop table backup_key_changes;
