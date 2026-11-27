-- Restic trusts its index: if a bucket rule or another tool deletes objects
-- under the repository, new backups still "succeed" while depending on
-- data that is gone. Each week's prune now reads back one share of the
-- data (a whole year reads it all); damage found is kept here and shown on
-- the storage until a later check finds none (#601).

-- +goose Up
alter table backup_storages add column damage text not null default '';
alter table backup_storages add column verified_at timestamptz;

-- +goose Down
alter table backup_storages drop column verified_at;
alter table backup_storages drop column damage;
