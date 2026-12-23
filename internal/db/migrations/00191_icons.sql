-- Icons for apps and servers and a logo for the workspace (#2162). One row for
-- each that has its own; without a row it shows its first letter, or the server
-- symbol. An uploaded image is a small square PNG the control server wrote
-- itself, never the file that was sent.

-- +goose Up
create table icons (
    id           uuid primary key default gen_random_uuid(),
    workspace_id uuid not null references workspaces (id) on delete cascade,
    -- Neither: the workspace's own logo.
    project_id   uuid references projects (id) on delete cascade,
    server_id    uuid references servers (id) on delete cascade,
    mode         text not null check (mode in ('upload', 'library', 'initials')),
    letters      text,
    color        smallint,
    glyph        text,
    png          bytea,
    hash         text,
    updated_at   timestamptz not null default now(),
    check (project_id is null or server_id is null),
    check ((mode = 'upload') = (png is not null and hash is not null)),
    unique nulls not distinct (workspace_id, project_id, server_id)
);

-- +goose Down
drop table icons;
