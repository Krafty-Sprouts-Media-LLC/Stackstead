-- The name a deploy group has in its Compose file, kept when a person renames the group, so importing
-- the file again finds it and does not make a second one (#1337). Null: the same as its name.
-- +goose Up
alter table deploy_groups add column compose_name text;

-- +goose Down
alter table deploy_groups drop column compose_name;
