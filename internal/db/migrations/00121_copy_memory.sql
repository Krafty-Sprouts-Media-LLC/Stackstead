-- +goose Up
-- #308 (design 0017): each copy's own memory, for the warning that a copy
-- keeps growing. A part's memory is a sum over its copies, which cannot show
-- one copy leaking. A copy's line is (container, started_at): a new start is
-- a new line. Minute rows (step 60) are kept 48 hours; hour rows (step 3600),
-- folded from them, 35 days, so a check can compare with the same hours a
-- week and a month before. samples is how many 15-second samples a minute
-- row holds, so its average can take the next one.
create table copy_memory (
    service_id  uuid not null,
    server_id   uuid not null references servers (id) on delete cascade,
    container   text not null,
    started_at  timestamptz not null,
    step        int not null check (step in (60, 3600)),
    at          timestamptz not null,
    avg_bytes   bigint not null,
    peak_bytes  bigint not null,
    limit_bytes bigint not null default 0,
    samples     int not null default 1,
    primary key (service_id, container, started_at, step, at)
);
create index copy_memory_server_at on copy_memory (server_id, step, at);
create index copy_memory_at on copy_memory (step, at);

-- +goose Down
drop table if exists copy_memory;
