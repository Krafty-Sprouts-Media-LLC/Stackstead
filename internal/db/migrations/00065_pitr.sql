-- +goose Up
-- Going back to any second (Phase 9 point-in-time, design 5.1 and 5.4): a
-- generation is one stretch of a database's changes sent to one place, one
-- timeline in one prefix. A new one starts on Turn on, when a restore, Undo
-- or an upgrade gives the database a new timeline, and when its storage
-- changes; each starts with a base backup. A generation ended over 7 days
-- ago is removed from its storage (removed_at). service_id has no foreign
-- key on purpose: a removed database's changes stay for their 7 days.
create table pitr_generations (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    service_id   uuid not null,
    storage_id   uuid not null references backup_storages (id) on delete cascade,
    timeline     text not null,
    prefix       text not null,
    start_reason text not null check (start_reason in ('on', 'timeline', 'storage', 'resumed')),
    started_at   timestamptz not null,
    ended_at     timestamptz,
    end_reason   text check (end_reason in ('timeline', 'storage', 'off', 'no-policy', 'removed')),
    removed_at   timestamptz
);
create unique index pitr_generations_one_open on pitr_generations (service_id) where ended_at is null;
create index pitr_generations_service on pitr_generations (service_id, started_at desc);

-- Base backups of a generation, run by the database's helper in its backup
-- slot, one at a time per server: at once for a new generation (except the
-- first, which waits for the night), and nightly after that.
create table pitr_base_backups (
    id            uuid primary key,
    workspace_id  uuid not null references workspaces (id) on delete cascade,
    service_id    uuid not null,
    generation_id uuid not null references pitr_generations (id) on delete cascade,
    server_id     uuid references servers (id) on delete set null,
    trigger       text not null check (trigger in ('now', 'nightly')),
    status        text not null check (status in ('queued', 'running', 'succeeded', 'failed', 'skipped')),
    reason        text not null default '',
    name          text not null default '',
    bytes         bigint not null default 0,
    queued_at     timestamptz not null,
    started_at    timestamptz,
    finished_at   timestamptz
);
create unique index pitr_base_backups_one_open on pitr_base_backups (generation_id) where status in ('queued', 'running');
create index pitr_base_backups_generation on pitr_base_backups (generation_id, queued_at desc);

-- +goose Down
drop table pitr_base_backups;
drop table pitr_generations;
