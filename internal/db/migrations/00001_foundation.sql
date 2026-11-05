-- Foundation schema: the installation, people, workspaces, sessions, servers,
-- join codes, Activity and server metrics. Every workspace-owned table carries
-- workspace_id so queries can always scope by it.

-- +goose Up
create table instance (
    id                 int primary key check (id = 1),
    setup_completed_at timestamptz,
    ca_cert_pem        text,
    ca_key_sealed      bytea
);
insert into instance (id) values (1);

create table users (
    id                 uuid primary key,
    email              text not null,
    password_hash      text not null,
    totp_secret_sealed bytea,
    totp_enabled       boolean not null default false,
    is_instance_admin  boolean not null default false,
    created_at         timestamptz not null default now()
);
create unique index users_email_lower on users (lower(email));

create table workspaces (
    id              uuid primary key,
    name            text not null,
    organization_id uuid,
    created_at      timestamptz not null default now()
);

create table memberships (
    workspace_id uuid not null references workspaces (id) on delete cascade,
    user_id      uuid not null references users (id) on delete cascade,
    role         text not null check (role in ('owner', 'admin', 'developer', 'viewer')),
    created_at   timestamptz not null default now(),
    primary key (workspace_id, user_id)
);
create index memberships_user on memberships (user_id);

create table sessions (
    token_hash bytea primary key,
    user_id    uuid not null references users (id) on delete cascade,
    mfa_passed boolean not null,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null
);
create index sessions_user on sessions (user_id);

create table invites (
    token_hash   bytea primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    email        text not null,
    role         text not null check (role in ('owner', 'admin', 'developer', 'viewer')),
    created_by   uuid references users (id) on delete set null,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null,
    accepted_at  timestamptz
);

create table servers (
    id               uuid primary key,
    workspace_id     uuid not null references workspaces (id) on delete cascade,
    name             text not null,
    hostname         text,
    os               text,
    os_version       text,
    arch             text,
    cpu_count        int,
    mem_total_bytes  bigint,
    disk_total_bytes bigint,
    agent_version    text,
    cert_serial      text,
    last_seen_at     timestamptz,
    created_at       timestamptz not null default now(),
    removed_at       timestamptz
);
create index servers_workspace on servers (workspace_id);

create table join_codes (
    code_hash    bytea primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    server_name  text not null,
    created_by   uuid references users (id) on delete set null,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null,
    used_at      timestamptz,
    server_id    uuid
);

create table activity (
    id           bigserial primary key,
    workspace_id uuid references workspaces (id) on delete cascade,
    at           timestamptz not null default now(),
    actor_kind   text not null,
    actor_id     uuid,
    actor_label  text not null,
    action       text not null,
    target_kind  text,
    target_id    text,
    summary      text not null,
    detail       jsonb not null default '{}',
    tag          text
);
create index activity_workspace_at on activity (workspace_id, at desc);

create table server_metrics (
    server_id       uuid not null references servers (id) on delete cascade,
    at              timestamptz not null,
    cpu_pct         real,
    mem_used_bytes  bigint,
    disk_used_bytes bigint,
    load1           real,
    load5           real,
    load15          real,
    net_rx_bps      bigint,
    net_tx_bps      bigint,
    primary key (server_id, at)
);

-- +goose Down
drop table server_metrics;
drop table activity;
drop table join_codes;
drop table servers;
drop table invites;
drop table sessions;
drop table memberships;
drop table workspaces;
drop table users;
drop table instance;
