-- #2050: a server's room for new apps comes from what the server really
-- uses (internal/room), not from each part's booking, so the bookings
-- (00179) and "Keep its full size" (00186) go.
-- +goose Up
alter table services
    drop column if exists booked_bytes,
    drop column if exists booked_why,
    drop column if exists booked_peak_bytes,
    drop column if exists booked_at,
    drop column if exists book_full;

-- +goose Down
alter table services
    add column booked_bytes bigint,
    add column booked_why text,
    add column booked_peak_bytes bigint,
    add column booked_at timestamptz,
    add column book_full boolean not null default false;
