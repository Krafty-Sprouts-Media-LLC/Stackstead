-- +goose Up
-- #546 (docs/superpowers/specs/2026-12-03-move-an-app-design.md): one move
-- of an environment from one server to another, and how far it got, so a
-- control server that restarts goes on or puts things back. While a move of
-- an environment is open (state not done, failed or put_back) the
-- environment is locked: no scheduled or manual backups, restore tests,
-- restores, upgrades, Memory & CPU, Stop or Start, database user jobs,
-- Database changes or database terminal; deploys wait. The step names and
-- detail are the move's own (later pieces of #546).
create table moves (
    id             uuid primary key,
    workspace_id   uuid not null references workspaces (id) on delete cascade,
    environment_id uuid not null references environments (id) on delete cascade,
    from_server    uuid not null references servers (id),
    to_server      uuid not null references servers (id),
    -- running: steps 1 to 7a; switched: 7b's switch is written (fix forward);
    -- choose: A was ended by hand after the switch, the owner picks a copy.
    state          text not null check (state in ('running', 'switched', 'choose', 'done', 'failed', 'put_back')),
    step           text not null default '',
    detail         jsonb not null default '{}',
    error          text not null default '',
    created_by     uuid references users (id) on delete set null,
    created_at     timestamptz not null default now(),
    updated_at     timestamptz not null default now(),
    ended_at       timestamptz,
    check (from_server <> to_server)
);
-- One open move per environment.
create unique index moves_one_open on moves (environment_id) where state in ('running', 'switched', 'choose');
create index moves_workspace on moves (workspace_id, created_at desc);

-- +goose Down
drop table if exists moves;
