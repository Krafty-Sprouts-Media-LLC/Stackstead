-- Phase 9 database tools, task 1: numbers read from each database by its
-- engine (PostgreSQL's statistics views, Redis's INFO), one row per number,
-- about once a minute. They roll up into metric_rollups as kind "database"
-- and are kept as long as other numbers.

-- +goose Up
create table database_samples (
    service_id uuid not null,
    server_id  uuid not null references servers (id) on delete cascade,
    at         timestamptz not null,
    name       text not null,
    value      double precision not null,
    primary key (service_id, at, name, server_id)
);

-- +goose Down
drop table database_samples;
