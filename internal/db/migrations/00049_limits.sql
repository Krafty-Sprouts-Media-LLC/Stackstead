-- Phase 8 rest, task 8: limits a person sets on an app's measures. The rules
-- tick watches each one and raises a "limit" alert that follows routing.
-- A limit belongs to one copy (environment) of an app; cpu and memory limits
-- name one part. Removing the copy, the part or the app removes its limits.

-- +goose Up
create table limits (
	id             uuid primary key,
	workspace_id   uuid not null references workspaces (id) on delete cascade,
	project_id     uuid not null references projects (id) on delete cascade,
	environment_id uuid not null references environments (id) on delete cascade,
	service_id     uuid references services (id) on delete cascade,
	measure        text not null check (measure in ('requests', 'response_ms', 'errors_pct', 'cpu_pct', 'mem_pct')),
	direction      text not null check (direction in ('above', 'below')),
	value          double precision not null check (value > 0),
	minutes        integer not null check (minutes between 1 and 60),
	level          text not null check (level in ('wake', 'today')),
	created_by     uuid references users (id) on delete set null,
	created_at     timestamptz not null default now()
);
create index limits_project on limits (project_id, created_at);
create index limits_environment on limits (environment_id);

-- +goose Down
drop table limits;
