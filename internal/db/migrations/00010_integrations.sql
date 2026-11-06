-- Phase 2: connections to outside services (registry logins now, the
-- Cloudflare connector next), with their secret sealed (AAD
-- "integrations:<id>"), and the last digest registry watching saw.

-- +goose Up
create table integrations (
    id            uuid primary key,
    workspace_id  uuid not null references workspaces (id) on delete cascade,
    kind          text not null check (kind in ('registry', 'cloudflare')),
    name          text not null,
    meta          jsonb not null default '{}',
    secret_sealed bytea not null,
    created_at    timestamptz not null default now(),
    last_check_at timestamptz,
    last_error    text
);
create unique index integrations_name on integrations (workspace_id, kind, lower(name));

alter table deploy_groups add column watch_last text;

-- +goose Down
alter table deploy_groups drop column watch_last;
drop table integrations;
