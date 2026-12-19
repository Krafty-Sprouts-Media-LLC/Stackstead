-- A server whose Docker answers that it is not running (#1961): Docker's own
-- words, and since when, while its helper keeps reporting.
-- +goose Up
alter table servers add column docker_error text, add column docker_error_at timestamptz;

-- +goose Down
alter table servers drop column docker_error, drop column docker_error_at;
