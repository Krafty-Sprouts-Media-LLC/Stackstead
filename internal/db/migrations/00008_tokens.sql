-- Phase 2: API tokens. A personal token acts as the person who made it, with
-- their role, in one workspace. A deploy token can only start deploys of one
-- deploy group or service (target_id). Only a SHA-256 of the token is kept.

-- +goose Up
create table api_tokens (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    user_id      uuid not null references users (id) on delete cascade,
    name         text not null,
    hash         bytea not null unique,
    scope        text not null check (scope in ('personal', 'deploy')),
    target_id    uuid,
    expires_at   timestamptz,
    last_used_at timestamptz,
    created_at   timestamptz not null default now(),
    revoked_at   timestamptz,
    check ((scope = 'deploy') = (target_id is not null))
);
create index api_tokens_workspace on api_tokens (workspace_id);

-- +goose Down
drop table api_tokens;
