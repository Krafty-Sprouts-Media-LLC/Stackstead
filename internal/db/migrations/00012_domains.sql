-- Phase 2: own domains of services (temporary addresses are worked out from
-- the server's IP and are not stored), with their HTTPS certificate's state,
-- and each server's public address as seen when its helper connects.

-- +goose Up
alter table servers add column public_ip text;

create table domains (
    id              uuid primary key,
    workspace_id    uuid not null references workspaces (id) on delete cascade,
    service_id      uuid not null references services (id) on delete cascade,
    host            text not null,
    force_https     boolean not null default true,
    www_redirect    boolean not null default false,
    basic_auth_user text,
    basic_auth_hash text,
    path_prefix     text,
    cert            jsonb,
    created_at      timestamptz not null default now()
);
create unique index domains_host on domains (lower(host));
create index domains_service on domains (service_id);

-- +goose Down
drop table domains;
alter table servers drop column public_ip;
