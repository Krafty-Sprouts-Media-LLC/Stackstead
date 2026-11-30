-- A deleted app's backups (#1031). Deleting an app deletes its parts, and
-- with them their backup records (00019 cascades backup_runs from services),
-- while the restore points stay in the storage where Stackstead no longer
-- knows them. Now an app deleted with its backups kept is remembered here:
-- its restore points (copied from backup_runs before the parts go) stay
-- restorable into a new app for 30 days, then the scheduler removes them
-- from the storage; "Delete its backups now" removes them at once.

-- +goose Up
create table deleted_apps (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    project_id   uuid not null, -- the deleted app's own id, no longer in projects
    name         text not null,
    description  text not null default '',
    deleted_at   timestamptz not null,
    deleted_by   text not null default '',
    keep_until   timestamptz not null,
    -- kept: restorable until keep_until; removing: its restore points are
    -- being removed from the storage; removed: they are gone.
    state        text not null check (state in ('kept', 'removing', 'removed')),
    delete_now   boolean not null default false, -- the person chose "Delete its backups now"
    removed_at   timestamptz,
    -- Its parts as Backups lists them: name, kind, environment, engine and
    -- the parts of each that have restore points.
    parts        jsonb not null default '[]',
    -- What "Restore into a new app" rebuilds (environments, deploy groups,
    -- parts with their settings, links, variables: secrets by name only),
    -- sealed with the master key.
    plan_sealed  bytea not null
);
create index deleted_apps_workspace on deleted_apps (workspace_id, deleted_at desc);
create index deleted_apps_due on deleted_apps (keep_until) where state <> 'removed';

create table deleted_app_points (
    id             uuid primary key, -- the backup run's id
    deleted_app_id uuid not null references deleted_apps (id) on delete cascade,
    workspace_id   uuid not null references workspaces (id) on delete cascade,
    service_id     uuid not null,    -- the deleted part's id: the restic host of its points
    storage_id     uuid not null references backup_storages (id) on delete cascade,
    part           text not null,
    snapshot_id    text not null,
    bytes          bigint not null default 0,
    volumes        text[] not null default '{}',
    finished_at    timestamptz not null,
    pinned         boolean not null default false, -- kept for good or an undo point: retention never forgot it
    undo           boolean not null default false  -- an undo point: never what a restore brings back
);
create index deleted_app_points_app on deleted_app_points (deleted_app_id, storage_id);
create index deleted_app_points_service on deleted_app_points (service_id);

create table deleted_app_restores (
    id             uuid primary key,
    workspace_id   uuid not null references workspaces (id) on delete cascade,
    deleted_app_id uuid not null references deleted_apps (id) on delete cascade,
    project_id     uuid references projects (id) on delete set null, -- the new app
    state          text not null check (state in ('preparing', 'ready', 'failed')),
    detail         jsonb not null default '{}',
    words          text not null default '',
    error          text not null default '',
    created_at     timestamptz not null default now(),
    updated_at     timestamptz not null default now()
);
create index deleted_app_restores_app on deleted_app_restores (deleted_app_id, created_at desc);

-- A deleted database's changes go with its backups when they are deleted
-- now, instead of 7 days after it went.
alter table pitr_generations add column drop_now boolean not null default false;

-- +goose Down
alter table pitr_generations drop column drop_now;
drop table deleted_app_restores;
drop table deleted_app_points;
drop table deleted_apps;
