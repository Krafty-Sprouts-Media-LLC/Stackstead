-- +goose Up
-- #306 (design 0016): processes the kernel killed for memory on a server,
-- as its helper placed them: in a part (service_id), in one of Stackstead's
-- own jobs (job: backup, base-backup, restore, files, builder, proxy), or
-- outside both (both null). at_limit: killed at a cap (the part's, the
-- job's or another program's own), not because the whole server ran out.
-- process is the name from the kernel log, '' when it gave none. Rows exist
-- only when something was killed, and are kept 30 days like service_deaths.
-- The rules count a kill from the later of at and received_at.
create table oom_kills (
    id         bigserial primary key,
    server_id  uuid not null references servers (id) on delete cascade,
    service_id uuid,
    job        text,
    at         timestamptz not null,
    process    text not null default '',
    kills      int not null check (kills > 0),
    at_limit   boolean not null,
    -- When the control server got it: samples a helper held while the
    -- control server was away still raise their alert when they arrive.
    received_at timestamptz not null default now()
);
-- A sample resent after a reconnect is stored once.
create unique index oom_kills_once on oom_kills (server_id, at,
    coalesce(service_id, '00000000-0000-0000-0000-000000000000'::uuid), coalesce(job, ''), process, at_limit);
create index oom_kills_service_at on oom_kills (service_id, at) where service_id is not null;
create index oom_kills_server_at on oom_kills (server_id, at);

-- +goose Down
drop table if exists oom_kills;
