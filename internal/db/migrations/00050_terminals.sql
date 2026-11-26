-- Phase 9, terminals, task 2: one row per terminal session, and the
-- per-server switch that turns terminals off. Each command typed is an
-- Activity entry naming its session (task 3); output is never stored.
-- terminals_changed_by and _at say who switched terminals off, and when,
-- for the sentence "Terminals are off for apps-01 (<who>, <when>)" (task 6).

-- +goose Up
create table terminal_sessions (
	id           uuid primary key,
	workspace_id uuid not null references workspaces (id) on delete cascade,
	user_id      uuid references users (id) on delete set null,
	kind         text not null check (kind in ('part', 'server')),
	service_id   uuid references services (id) on delete set null,
	server_id    uuid references servers (id) on delete set null,
	copy         integer,
	opened_at    timestamptz not null default now(),
	ended_at     timestamptz,
	end_reason   text
);
create index terminal_sessions_workspace on terminal_sessions (workspace_id, opened_at);

alter table servers add column terminals_on boolean not null default true;
alter table servers add column terminals_changed_by uuid references users (id) on delete set null;
alter table servers add column terminals_changed_at timestamptz;

-- +goose Down
alter table servers drop column terminals_changed_at;
alter table servers drop column terminals_changed_by;
alter table servers drop column terminals_on;
drop table terminal_sessions;
