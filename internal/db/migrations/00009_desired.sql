-- Phase 2: each server's desired-state revision. It goes up with every change
-- pushed to the server's helper, which ignores anything older than it has.

-- +goose Up
alter table servers add column desired_revision bigint not null default 0;

-- +goose Down
alter table servers drop column desired_revision;
