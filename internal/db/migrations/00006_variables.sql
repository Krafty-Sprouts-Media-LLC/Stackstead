-- Phase 2: variables and secrets, shared by an environment (service_id null)
-- or set on one service. Each row keeps the value the next deploy uses (next)
-- and the value that runs now (live); they differ while a change is staged.
-- Values are sealed (secrets.Box, AAD "variables:<id>"), secret or not.

-- +goose Up
create table variables (
    id                uuid primary key,
    workspace_id      uuid not null references workspaces (id) on delete cascade,
    environment_id    uuid not null references environments (id) on delete cascade,
    service_id        uuid references services (id) on delete cascade,
    name              text not null,
    next              jsonb,  -- {secret, asFile, limitedTo, version}; null: deleted at the next deploy
    next_value_sealed bytea,
    live              jsonb,  -- the same, as deployed; null: not deployed yet
    live_value_sealed bytea,
    updated_at        timestamptz not null default now(),
    unique nulls not distinct (environment_id, service_id, name)
);
create index variables_service on variables (service_id);

-- +goose Down
drop table variables;
