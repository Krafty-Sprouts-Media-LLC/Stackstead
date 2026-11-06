-- Phase 2: projects, their environments (each on one server), services
-- (apps and databases) with deploy groups, and project access for members.

-- +goose Up
create table projects (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    name         text not null,
    created_at   timestamptz not null default now()
);
create unique index projects_name on projects (workspace_id, lower(name));

create table environments (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    project_id   uuid not null references projects (id) on delete cascade,
    name         text not null,
    server_id    uuid not null references servers (id),
    created_at   timestamptz not null default now()
);
create unique index environments_name on environments (project_id, lower(name));
create index environments_server on environments (server_id);

-- Services that deploy together, at one version, with one release step.
create table deploy_groups (
    id              uuid primary key,
    workspace_id    uuid not null references workspaces (id) on delete cascade,
    environment_id  uuid not null references environments (id) on delete cascade,
    name            text not null,
    image_repo      text not null default '',
    release_command text[],
    watch_pattern   text,
    watch_every     interval not null default '1 minute',
    created_at      timestamptz not null default now()
);
create unique index deploy_groups_name on deploy_groups (environment_id, lower(name));

-- settings is what the next deploy uses; live_settings is what runs now.
create table services (
    id             uuid primary key,
    workspace_id   uuid not null references workspaces (id) on delete cascade,
    environment_id uuid not null references environments (id) on delete cascade,
    kind           text not null check (kind in ('app', 'database')),
    name           text not null,
    group_id       uuid references deploy_groups (id) on delete set null,
    image          text not null,
    tag            text not null default 'latest',
    settings       jsonb not null default '{}',
    live_settings  jsonb,
    status         text not null default 'new',
    created_at     timestamptz not null default now()
);
create unique index services_name on services (environment_id, lower(name));
create index services_group on services (group_id);

-- A member with rows here sees only these projects; no rows means all of them.
-- Owners and admins always see every project.
create table member_projects (
    workspace_id uuid not null,
    user_id      uuid not null,
    project_id   uuid not null references projects (id) on delete cascade,
    primary key (workspace_id, user_id, project_id),
    foreign key (workspace_id, user_id) references memberships (workspace_id, user_id) on delete cascade
);

-- +goose Down
drop table member_projects;
drop table services;
drop table deploy_groups;
drop table environments;
drop table projects;
