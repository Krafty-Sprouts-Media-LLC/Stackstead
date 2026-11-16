-- The new frame: a deployment made from a GitHub push keeps the first line of
-- its commit message, so the dashboard and search can show and find it.

-- +goose Up
alter table deployments add column commit_message text not null default '';

-- +goose Down
alter table deployments drop column commit_message;
