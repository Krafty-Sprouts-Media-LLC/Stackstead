-- Phase 9 database tools, task 10: a major version tried on a copy first.
-- One row per try (a rehearsal) and, from task 11, per real upgrade: the
-- versions, how it went, what differed (table names and counts, never a
-- row), and how long the move took. At most one runs per database at a time.
-- A real upgrade keeps what going back needs in detail (the old image, data
-- folder and volume, and the new volume; never a password) until kept_until,
-- when the volume no longer used is removed (cleaned_at).

-- +goose Up
create table database_upgrade_runs (
    id            uuid primary key,
    workspace_id  uuid not null references workspaces (id) on delete cascade,
    database_id   uuid not null references services (id) on delete cascade,
    kind          text not null check (kind in ('rehearsal', 'upgrade')),
    from_version  text not null,
    to_version    text not null,
    state         text not null check (state in ('running', 'passed', 'failed', 'skipped')),
    rows_match    boolean not null default false,
    queries_match boolean not null default false,
    tables        integer not null default 0,
    took_ms       bigint not null default 0,
    differences   jsonb not null default '[]',
    reason        text not null default '',
    started_by    text not null default '',
    detail        jsonb not null default '{}',
    kept_until    timestamptz,
    went_back_at  timestamptz,
    cleaned_at    timestamptz,
    started_at    timestamptz not null default now(),
    ended_at      timestamptz
);
create unique index database_upgrade_runs_one on database_upgrade_runs (database_id) where state = 'running';
create index database_upgrade_runs_latest on database_upgrade_runs (database_id, started_at desc);

-- +goose Down
drop table database_upgrade_runs;
