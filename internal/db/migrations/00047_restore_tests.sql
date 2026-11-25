-- Phase 8 rest: restore tests (one part, no address). A person's restore is
-- marked test=false; automated checks use restore_tests and are removed at once.

-- +goose Up
alter table restores add column test boolean not null default false;

create table restore_tests (
	id             uuid primary key,
	workspace_id   uuid not null references workspaces (id) on delete cascade,
	service_id     uuid not null references services (id) on delete cascade,
	part           text not null,
	backup_run_id  uuid references backup_runs (id) on delete set null,
	state          text not null,
	found          jsonb not null default '{}',
	reason         text not null default '',
	started_at     timestamptz not null,
	ended_at       timestamptz
);
create index restore_tests_workspace on restore_tests (workspace_id, ended_at desc);
create index restore_tests_open on restore_tests (id) where ended_at is null;

-- +goose Down
drop table restore_tests;
alter table restores drop column test;
