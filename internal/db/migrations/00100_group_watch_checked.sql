-- #947: when registry watching last asked the registry about a deploy
-- group's image, whatever it found, so the panel can say it.

-- +goose Up
alter table deploy_groups add column watch_checked_at timestamptz;

-- +goose Down
alter table deploy_groups drop column watch_checked_at;
