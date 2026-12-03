-- #1267: the part whose image a deploy group's release step runs in, by
-- name: the part whose folder Add an app found the migrations in. Empty
-- keeps the first part built from the repository, as before.

-- +goose Up
alter table deploy_groups add column release_part text;

-- +goose Down
alter table deploy_groups drop column release_part;
