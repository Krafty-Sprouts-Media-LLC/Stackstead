-- +goose Up
-- #1619: what each part books of its server's memory, refreshed hourly from
-- its busiest hour of the last week (internal/booking). booked_peak_bytes is
-- the busiest copy's peak the booking came from, booked_why how it was made
-- ('measured', 'kind', 'half', 'no-ceiling'). All null until the first
-- refresh: a part without them books its starting estimate.
alter table services
    add column booked_bytes bigint,
    add column booked_why text,
    add column booked_peak_bytes bigint,
    add column booked_at timestamptz;

-- +goose Down
alter table services
    drop column if exists booked_bytes,
    drop column if exists booked_why,
    drop column if exists booked_peak_bytes,
    drop column if exists booked_at;
