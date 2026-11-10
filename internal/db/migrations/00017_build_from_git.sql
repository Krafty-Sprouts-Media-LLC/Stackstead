-- Phase 3: building from Git. A service keeps both of its sources (an
-- image from a registry, and a repository to build) with one of them
-- active; an environment follows one branch; a deployment records which
-- source it came from and, when built from Git, the commit; a server keeps
-- the build limits someone chose for it and how big its build cache is; and
-- each deployment keeps its steps and their logs.

-- +goose Up
-- The registry source stays in image and tag; source holds which one is
-- active and the Git source's settings.
alter table services add column source jsonb not null default '{"active":"registry"}';
-- Set when GitHub says the app can no longer read the service's repository.
alter table services add column source_access_lost_at timestamptz;

alter table environments add column git_branch text not null default 'main';

alter table deployments add column source text not null default 'registry' check (source in ('registry', 'git'));
alter table deployments add column commit_sha text;

-- The build limits someone chose for a server; null means every limit
-- follows the default for the server's size.
alter table servers add column build_limits jsonb;
-- How big the server's build cache was when its helper last reported.
alter table servers add column build_cache_bytes bigint not null default 0;

-- Each step of a deployment, for the pipeline screen. started_at is when the
-- step began (waiting, for a build slot say) and run_at when it ran. A long
-- log keeps its first half megabyte in log and its last in log_tail, with
-- log_cut the bytes dropped between them.
create table deployment_steps (
    deployment_id uuid not null references deployments (id) on delete cascade,
    key           text not null,
    state         text not null default 'waiting' check (state in ('waiting', 'running', 'succeeded', 'failed', 'skipped', 'cancelled')),
    started_at    timestamptz not null default now(),
    run_at        timestamptz,
    finished_at   timestamptz,
    log           text not null default '',
    log_tail      text not null default '',
    log_cut       bigint not null default 0,
    message       text,
    primary key (deployment_id, key)
);

-- What a deploy from Git built: for each service, the image, its ID on the
-- server, the commit, the repository and GitHub's check for it. A retry
-- reuses these images; a rollback finds them by ID.
alter table deployments add column image_digests jsonb;
-- false once an owner or admin chose to go live without waiting for checks.
alter table deployments add column wait_checks boolean;
-- The GitHub delivery that queued a deploy, so a redelivery never queues it again.
alter table deployments add column delivery text;
create index deployments_delivery on deployments (delivery) where delivery is not null;
-- What a deploy is, when its tag does not say: "Rebuilt 1e77b03 (not the original image)".
alter table deployments add column label text;
alter table deployments drop constraint deployments_trigger_check;
alter table deployments add constraint deployments_trigger_check check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote', 'git'));

-- A deploy waits for a person (a big database before its snapshot, a failed snapshot).
alter table deployments drop constraint deployments_status_check;
alter table deployments add constraint deployments_status_check check (status in ('queued', 'running', 'waiting', 'succeeded', 'failed', 'cancelled'));

-- Snapshots of PostgreSQL databases taken before a release step, kept on
-- the database's server (the last 3 per database).
create table snapshots (
    id            uuid primary key,
    workspace_id  uuid not null references workspaces (id) on delete cascade,
    database_id   uuid not null references services (id) on delete cascade,
    deployment_id uuid references deployments (id) on delete set null,
    server_id     uuid not null references servers (id) on delete cascade,
    path          text not null,
    size          bigint not null,
    sha256        text not null,
    pg_version    text not null default '',
    commit_sha    text,
    taken_at      timestamptz not null,
    removed_at    timestamptz
);
create index snapshots_database on snapshots (database_id, taken_at desc);

-- +goose Down
alter table deployments drop constraint deployments_trigger_check;
update deployments set trigger = 'dashboard' where trigger = 'git';
alter table deployments add constraint deployments_trigger_check check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote'));
drop table snapshots;
alter table deployments drop constraint deployments_status_check;
update deployments set status = 'failed' where status = 'waiting';
alter table deployments add constraint deployments_status_check check (status in ('queued', 'running', 'succeeded', 'failed', 'cancelled'));
alter table deployments drop column label;
drop index deployments_delivery;
alter table deployments drop column delivery;
alter table deployments drop column wait_checks;
alter table deployments drop column image_digests;
drop table deployment_steps;
alter table servers drop column build_cache_bytes;
alter table servers drop column build_limits;
alter table deployments drop column commit_sha;
alter table deployments drop column source;
alter table environments drop column git_branch;
alter table services drop column source_access_lost_at;
alter table services drop column source;
