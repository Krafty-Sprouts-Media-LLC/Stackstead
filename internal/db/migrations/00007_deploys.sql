-- Phase 2: deployments (with their settings snapshot and log), the trigger
-- log (every deploy request and registry check, with its outcome), and the
-- runs of scheduled jobs. Staged changes are not stored: they are where a
-- service's or variable's next value differs from its live one.

-- +goose Up
alter table services add column live_image text, add column live_tag text;

create table deployments (
    id             uuid primary key,
    workspace_id   uuid not null references workspaces (id) on delete cascade,
    environment_id uuid not null references environments (id) on delete cascade,
    group_id       uuid references deploy_groups (id) on delete set null,
    service_id     uuid references services (id) on delete cascade,
    service_ids    uuid[] not null default '{}',
    trigger        text not null check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote')),
    tag            text not null default '',
    status         text not null default 'queued' check (status in ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
    failed_step    text,
    reason         text,
    snapshot       jsonb,
    log            text not null default '',
    started_by     text not null default '',
    created_at     timestamptz not null default now(),
    started_at     timestamptz,
    finished_at    timestamptz
);
create index deployments_service on deployments (service_id, created_at desc);
create index deployments_group on deployments (group_id, created_at desc);
create index deployments_running on deployments (status) where status in ('queued', 'running');

create table trigger_events (
    id            uuid primary key,
    workspace_id  uuid not null references workspaces (id) on delete cascade,
    group_id      uuid references deploy_groups (id) on delete cascade,
    service_id    uuid references services (id) on delete cascade,
    at            timestamptz not null default now(),
    source        text not null,
    outcome       text not null,
    reason        text not null default '',
    deployment_id uuid references deployments (id) on delete set null
);
create index trigger_events_group on trigger_events (group_id, at desc);
create index trigger_events_service on trigger_events (service_id, at desc);

create table job_runs (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    service_id   uuid not null references services (id) on delete cascade,
    started_at   timestamptz not null,
    finished_at  timestamptz not null,
    exit_code    int,
    outcome      text not null,
    output       text not null default ''
);
create index job_runs_service on job_runs (service_id, started_at desc);

-- +goose Down
drop table job_runs;
drop table trigger_events;
drop table deployments;
alter table services drop column live_tag, drop column live_image;
