-- #2192 Stop and Start for an app and its parts. A part is stopped by
-- "paused" in its settings, as a database's Stop does; this is when it was
-- last started again, so nothing it did not do while stopped (a scheduled
-- run, a check-in) counts as missed, and its site has a moment to answer.

-- +goose Up
alter table services add column resumed_at timestamptz;

-- +goose Down
alter table services drop column if exists resumed_at;
