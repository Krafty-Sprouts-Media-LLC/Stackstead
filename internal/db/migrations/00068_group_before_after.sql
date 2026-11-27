-- +goose Up
-- A deploy group's commands before its release step and after its deploy
-- (#732): maintenance mode on and off, caches warmed.
alter table deploy_groups add column before_release text[], add column after_deploy text[];

-- +goose Down
alter table deploy_groups drop column before_release, drop column after_deploy;
