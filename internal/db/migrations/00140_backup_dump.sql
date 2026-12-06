-- How a volumes backup of a MySQL or MariaDB app part made its database
-- safe to restore (#1428): 'dump' (dumped into its data folder before the
-- files were copied), 'stopped' (the part was not running, so its files
-- were whole), 'missing' (the helper was asked and did not: an older
-- helper), or '' when the run was not asked to.

-- +goose Up
alter table backup_runs add column dump text not null default '';

-- +goose Down
alter table backup_runs drop column dump;
