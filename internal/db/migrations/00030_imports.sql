-- Phase 6: moving a project from Dokploy. A move holds the Dokploy API key
-- and the move's SSH key pair (both sealed, forgotten at finish or cancel),
-- the Dokploy servers the project uses with their pinned host keys, every
-- item found and what it becomes, and each item's copy log.

-- +goose Up
create table import_moves (
    id                 uuid primary key,
    workspace_id       uuid not null references workspaces (id) on delete cascade,
    created_by         uuid,
    dokploy_url        text not null,
    api_key_sealed     bytea,
    ssh_private_sealed bytea,
    ssh_public         text not null,
    dokploy_version    text not null default '',
    dokploy_project_id text,
    project_name       text,
    project_id         uuid references projects (id) on delete set null,
    target_server_id   uuid references servers (id) on delete set null,
    state              text not null default 'connected'
        check (state in ('connected', 'planned', 'copying', 'done', 'finished', 'cancelled')),
    created_at         timestamptz not null default now(),
    finished_at        timestamptz
);
create index import_moves_workspace on import_moves (workspace_id, created_at desc);

-- One row per Dokploy server the project uses; '' is Dokploy's main server.
create table import_hosts (
    move_id           uuid not null references import_moves (id) on delete cascade,
    dokploy_server_id text not null default '',
    name              text not null,
    address           text not null,
    port              int not null default 22,
    fingerprint       text,        -- the host key the target's helper read
    confirmed_at      timestamptz, -- the owner confirmed it: pinned
    primary key (move_id, dokploy_server_id)
);

create table import_items (
    id                uuid primary key,
    move_id           uuid not null references import_moves (id) on delete cascade,
    key               text not null,
    kind              text not null,
    name              text not null,
    dokploy_id        text not null default '',
    dokploy_server_id text not null default '',
    grade             text not null check (grade in ('comes', 'note', 'step', 'stays')),
    note              text not null default '',
    becomes           jsonb not null default '{}', -- no password, variable value or file content
    secrets_sealed    bytea,       -- a database's password, sealed; deleted at finish or cancel
    service_id        uuid references services (id) on delete set null,
    state             text not null default 'planned'
        check (state in ('planned', 'copying', 'copied', 'switching', 'switched', 'stays', 'failed')),
    copied_at         timestamptz,
    size_bytes        bigint not null default 0,
    copy_seconds      double precision not null default 0, -- the first copy's time, for the switch estimate
    detail            text not null default '',
    counts            jsonb,       -- the last check of both sides
    checked_at        timestamptz,
    dns               jsonb,       -- the records a switched service needs, as last seen
    unique (move_id, key)
);

create table import_logs (
    item_id uuid not null references import_items (id) on delete cascade,
    at      timestamptz not null default now(),
    line    text not null
);
create index import_logs_item_at on import_logs (item_id, at);

-- +goose Down
drop table import_logs;
drop table import_items;
drop table import_hosts;
drop table import_moves;
