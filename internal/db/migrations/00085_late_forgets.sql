-- Restore points made after their app was deleted, whose forget by name
-- failed (#1181 review): the scheduler tries again with the storage's next
-- prune, so none stays in the storage unknown to Stackstead.

-- +goose Up
create table late_forgets (
    storage_id   uuid not null references backup_storages (id) on delete cascade,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    snapshot_id  text not null,
    created_at   timestamptz not null default now(),
    primary key (storage_id, snapshot_id)
);

-- +goose Down
drop table late_forgets;
