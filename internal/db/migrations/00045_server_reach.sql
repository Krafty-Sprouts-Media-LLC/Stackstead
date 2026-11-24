-- Whether visitors reach a server on ports 80 and 443, as the control
-- server last saw from outside (issue 455, internal/reach): each port's
-- state, whether it serves an app, and the likely cause when not reached.
-- Null until it is first checked.

-- +goose Up
alter table servers add column reach jsonb;

-- +goose Down
alter table servers drop column reach;
