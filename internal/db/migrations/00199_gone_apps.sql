-- #2491 The name of each copy of a deleted app, so what it left on a server
-- can still be named, also when it had no backups.

-- +goose Up
create table gone_apps (
    environment_id uuid primary key,          -- the deleted copy's own id, which its volumes' labels name
    workspace_id   uuid not null references workspaces (id) on delete cascade,
    app            text not null,
    environment    text not null default '',  -- empty for its production copy
    deleted_at     timestamptz not null default now()
);
create index gone_apps_workspace on gone_apps (workspace_id);

-- +goose Down
drop table gone_apps;
