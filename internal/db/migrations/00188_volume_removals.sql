-- #2055: volumes a server could not remove when asked (a restore's copies,
-- an upgrade's or import's spare volume), kept until it does. Before, the
-- request was tried 3 times over 20 seconds and then given up for good, so
-- restore tests' copies stayed on servers' disks.
-- +goose Up
create table volume_removals (
    server_id uuid not null references servers (id) on delete cascade,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    volume text not null,
    since timestamptz not null default now(),
    tries int not null default 0,
    next_at timestamptz not null default now(),
    primary key (server_id, volume)
);

-- +goose Down
drop table volume_removals;
