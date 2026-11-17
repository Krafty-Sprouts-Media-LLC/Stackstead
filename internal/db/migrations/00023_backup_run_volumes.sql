-- Phase 4, backups: the Docker volumes a files backup copied, by their names
-- at that time. A restore reads the files under those names, which an
-- earlier restore's apply may since have changed.

-- +goose Up
alter table backup_runs add column volumes text[] not null default '{}';

-- +goose Down
alter table backup_runs drop column volumes;
