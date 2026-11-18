-- Phase 5, basic observe: how many error and warning lines each service
-- wrote per minute, from the helpers, for the logs histogram and the bell.
-- Kept 14 days, as long as the output itself.

-- +goose Up
create table log_counts (
    service_id uuid not null,
    minute     timestamptz not null,
    errors     int not null default 0,
    warns      int not null default 0,
    primary key (service_id, minute)
);

-- +goose Down
drop table log_counts;
