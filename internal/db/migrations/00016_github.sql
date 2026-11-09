-- Phase 3: the GitHub App this installation made for itself (at most one),
-- its setup states, the installations linked to workspaces, their
-- repositories, and the webhook deliveries GitHub sent. The app's keys are sealed with the instance key.

-- +goose Up
create table github_apps (
    id             uuid primary key,
    app_id         bigint not null,
    slug           text not null,
    client_id      text not null,
    owner_login    text not null,
    base_url       text not null,
    private_key    bytea not null,
    webhook_secret bytea not null,
    client_secret  bytea not null,
    created_at     timestamptz not null default now()
);
-- At most one app per installation.
create unique index github_apps_one on github_apps ((true));

create table github_setup_states (
    hash       bytea primary key,
    user_id    uuid not null references users (id) on delete cascade,
    purpose    text not null,
    created_at timestamptz not null default now()
);

create table github_installations (
    id              uuid primary key,
    workspace_id    uuid not null references workspaces (id) on delete cascade,
    installation_id bigint not null unique,
    account_login   text not null,
    account_type    text not null,
    suspended_at    timestamptz,
    removed_at      timestamptz,
    created_at      timestamptz not null default now()
);

create table github_repositories (
    installation_id bigint not null references github_installations (installation_id) on delete cascade,
    repo_id         bigint not null,
    full_name       text not null,
    default_branch  text not null,
    private         boolean not null,
    removed_at      timestamptz,
    primary key (installation_id, repo_id)
);

-- Every webhook delivery GitHub sent, by GitHub's id for it. One with an
-- outcome or deployments was handled and is never handled again; one with
-- neither failed on our side and is taken again when GitHub redelivers it.
create table github_deliveries (
    delivery_id    text primary key,
    event          text not null,
    received_at    timestamptz not null default now(),
    deployment_ids uuid[],
    outcome        text
);
create index github_deliveries_received on github_deliveries (received_at);

-- +goose Down
drop table github_deliveries;
drop table github_repositories;
drop table github_installations;
drop table github_setup_states;
drop table github_apps;
