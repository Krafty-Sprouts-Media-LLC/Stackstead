-- The bucket map keeps naming a removed service's backups (#1142). Deleting
-- an app deletes its services and their backup records, but its restore
-- points stay in the storage; the map's README is how a person finds them by
-- hand, so each part it lists is remembered here per storage, with when its
-- service went.

-- +goose Up
create table backup_map_entries (
    workspace_id uuid not null references workspaces (id) on delete cascade,
    storage_id   uuid not null,
    service_id   uuid not null,
    entry        jsonb not null,
    updated_at   timestamptz not null default now(),
    removed_at   timestamptz,
    primary key (storage_id, service_id)
);
create index backup_map_entries_workspace on backup_map_entries (workspace_id, storage_id);

-- +goose Down
drop table backup_map_entries;
