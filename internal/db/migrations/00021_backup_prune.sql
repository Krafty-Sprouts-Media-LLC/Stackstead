-- Phase 4, backups: when each storage last freed the space of restore points
-- past their keep date (restic prune), done once a week.

-- +goose Up
alter table backup_storages add column pruned_at timestamptz;

-- +goose Down
alter table backup_storages drop column pruned_at;
