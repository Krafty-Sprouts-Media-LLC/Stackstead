-- Removing old restore points can fail (a bucket with object lock, an
-- append-only key, a lock wait that ran out) while backups keep working, so
-- the bucket grows without limit. The last such failure is kept on the
-- storage and shown as a warning; the next clean-up that works clears it
-- (#600).

-- +goose Up
alter table backup_storages add column cleanup_error text not null default '';

-- +goose Down
alter table backup_storages drop column cleanup_error;
