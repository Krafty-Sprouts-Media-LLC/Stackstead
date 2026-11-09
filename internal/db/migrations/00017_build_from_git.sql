-- Phase 3: building from Git. A service keeps both of its sources (an
-- image from a registry, and a repository to build) with one of them
-- active; an environment follows one branch; a deployment records which
-- source it came from and, when built from Git, the commit; a server keeps
-- the build limits someone chose for it and how big its build cache is.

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

-- +goose Down
alter table servers drop column build_cache_bytes;
alter table servers drop column build_limits;
alter table deployments drop column commit_sha;
alter table deployments drop column source;
alter table environments drop column git_branch;
alter table services drop column source_access_lost_at;
alter table services drop column source;
