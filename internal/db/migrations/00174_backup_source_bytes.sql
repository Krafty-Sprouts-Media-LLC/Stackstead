-- +goose Up
-- #1395 item 3: the size of what a backup read (restic's
-- total_bytes_processed), beside bytes (what it added to the storage,
-- compressed and only the new data). A move's check needs the first to know
-- how much disk the data takes. Null from helpers before 1.11.2.
alter table backup_runs add column source_bytes bigint;

-- +goose Down
alter table backup_runs drop column if exists source_bytes;
