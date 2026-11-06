-- Phase 2: HTTPS certificates the control server obtains through DNS
-- (DNS-01, with the Cloudflare connector), sealed, pushed to the servers
-- that serve those names; and each workspace's own app domain (its apps get
-- <service>.<app domain> addresses under one wildcard certificate).

-- +goose Up
create table certificates (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    hosts        text[] not null,
    cert_sealed  bytea,
    key_sealed   bytea,
    not_after    timestamptz,
    last_error   text,
    updated_at   timestamptz not null default now()
);
create unique index certificates_hosts on certificates (workspace_id, hosts);

alter table workspaces add column app_domain text;

-- +goose Down
alter table workspaces drop column app_domain;
drop table certificates;
