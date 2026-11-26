-- Phase 9 database tools, task 2: where a PostgreSQL database's time goes.
-- About once an hour the helper sends the 50 statements with the most total
-- time since the database's counters began; "the last 24 hours" is the
-- difference between the newest sample and the one a day before. Kept 30
-- days, like other numbers. Query is PostgreSQL's normalised text, with
-- constants replaced by $1, $2 and so on.

-- +goose Up
create table statement_samples (
    service_id  uuid not null,
    at          timestamptz not null,
    queryid     bigint not null,
    query       text not null,
    calls       bigint not null,
    total_ms    double precision not null,
    rows        bigint not null,
    whole_table boolean not null default false,
    primary key (service_id, at, queryid)
);

-- +goose Down
drop table statement_samples;
