-- Phase 4, backups (docs/superpowers/specs/2026-11-17-phase-4-backups-design.md):
-- where backups go, when they run, what each service backs up, every run,
-- the backup key wrapped to each helper (the control server never holds it
-- in plain form), restores into test copies, the platform's own backup, and
-- the email and Telegram channels that report failures.

-- +goose Up
create table backup_storages (
	id            uuid primary key,
	workspace_id  uuid references workspaces (id) on delete cascade, -- null: the installation's own
	name          text not null,
	endpoint      text not null,
	bucket        text not null,
	region        text not null default '',
	prefix        text not null default '',
	access_key_id text not null,
	secret_sealed bytea not null,
	limit_bytes   bigint,
	used_bytes    bigint not null default 0,
	checked_at    timestamptz,
	check_error   text not null default '',
	created_at    timestamptz not null default now()
);
create index backup_storages_workspace on backup_storages (workspace_id);

create table backup_policies (
	id           uuid primary key,
	workspace_id uuid not null references workspaces (id) on delete cascade,
	name         text not null,
	every        text not null check (every in ('hour', 'day')),
	at           text not null default '',
	keep_hourly  int not null default 0,
	keep_daily   int not null default 0,
	keep_weekly  int not null default 0,
	keep_monthly int not null default 0,
	is_default   boolean not null default false,
	created_at   timestamptz not null default now(),
	unique (workspace_id, name)
);
create unique index backup_policies_one_default on backup_policies (workspace_id) where is_default;

create table backup_policy_storages (
	policy_id  uuid not null references backup_policies (id) on delete cascade,
	storage_id uuid not null references backup_storages (id) on delete restrict,
	primary key (policy_id, storage_id)
);

create table service_backup (
	service_id uuid primary key references services (id) on delete cascade,
	policy_id  uuid not null references backup_policies (id) on delete restrict,
	parts      text[] not null
);

create table backup_runs (
	id           uuid primary key,
	workspace_id uuid references workspaces (id) on delete cascade, -- null: the platform's own
	service_id   uuid references services (id) on delete cascade,    -- null: the platform's own
	storage_id   uuid not null references backup_storages (id) on delete cascade,
	server_id    uuid references servers (id) on delete set null,
	part         text not null,
	status       text not null check (status in ('queued', 'running', 'succeeded', 'failed', 'skipped')),
	reason       text not null default '',
	snapshot_id  text not null default '',
	bytes        bigint not null default 0,
	kept         boolean not null default false,
	trigger      text not null default 'schedule',
	sqlite       boolean not null default false,
	queued_at    timestamptz not null default now(),
	started_at   timestamptz,
	finished_at  timestamptz
);
create unique index backup_runs_one_open on backup_runs (service_id, storage_id, part) where status in ('queued', 'running');
create index backup_runs_service on backup_runs (service_id, queued_at desc);
create index backup_runs_workspace on backup_runs (workspace_id, queued_at desc);

create table helper_backup_keys (
	server_id  uuid primary key references servers (id) on delete cascade,
	public_key bytea not null,
	created_at timestamptz not null default now()
);

create table backup_key_wraps (
	workspace_id uuid not null references workspaces (id) on delete cascade,
	server_id    uuid not null references servers (id) on delete cascade,
	wrapped      bytea not null,
	created_at   timestamptz not null default now(),
	primary key (workspace_id, server_id)
);

alter table services add column restore_of uuid references services (id) on delete cascade;

create table restores (
	id            uuid primary key,
	workspace_id  uuid not null references workspaces (id) on delete cascade,
	service_id    uuid not null references services (id) on delete cascade,
	storage_id    uuid not null references backup_storages (id) on delete cascade,
	point_at      timestamptz not null,
	parts         text[] not null,
	state         text not null,
	copies        jsonb not null default '{}',
	checks        jsonb not null default '[]',
	detail        jsonb not null default '{}',
	address       text not null default '',
	username      text not null default '',
	password_hash text not null default '',
	error         text not null default '',
	created_at    timestamptz not null default now(),
	updated_at    timestamptz not null default now()
);
create index restores_workspace on restores (workspace_id, created_at desc);

create table notification_channels (
	id             uuid primary key,
	workspace_id   uuid references workspaces (id) on delete cascade, -- null: the installation's own
	kind           text not null check (kind in ('email', 'telegram')),
	name           text not null,
	config         jsonb not null default '{}',
	secret_sealed  bytea,
	is_on          boolean not null default false,
	fails_in_a_row int not null default 0,
	last_error     text not null default '',
	created_at     timestamptz not null default now()
);

create table notification_outbox (
	id         uuid primary key,
	channel_id uuid not null references notification_channels (id) on delete cascade,
	message    jsonb not null,
	attempts   int not null default 0,
	next_at    timestamptz not null default now(),
	sent_at    timestamptz,
	created_at timestamptz not null default now()
);
create index notification_outbox_due on notification_outbox (next_at) where sent_at is null;

create table notification_state (
	subject       text primary key, -- for example "backup:service:<id>"
	failing_since timestamptz,
	last_sent_at  timestamptz
);

create table instance_backup (
	id         int primary key check (id = 1),
	storage_id uuid references backup_storages (id) on delete set null,
	key_sealed bytea,
	enabled    boolean not null default false
);

-- +goose Down
drop table instance_backup;
drop table notification_state;
drop table notification_outbox;
drop table notification_channels;
drop table restores;
alter table services drop column restore_of;
drop table backup_key_wraps;
drop table helper_backup_keys;
drop table backup_runs;
drop table service_backup;
drop table backup_policy_storages;
drop table backup_policies;
drop table backup_storages;
