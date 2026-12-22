-- #715: a ClickHouse backup's tables and their rows, read from the backup
-- itself, which its restore test compares table by table.
-- +goose Up
alter table backup_runs add column saved_rows jsonb;

-- +goose Down
alter table backup_runs drop column saved_rows;
