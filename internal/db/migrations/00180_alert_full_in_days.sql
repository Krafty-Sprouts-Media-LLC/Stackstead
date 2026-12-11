-- +goose Up
-- How many days a Disk filling alert said were left when it was raised or last updated (#1798),
-- so the header and the strip read one number.
alter table alerts add column full_in_days double precision;

-- +goose Down
alter table alerts drop column full_in_days;
