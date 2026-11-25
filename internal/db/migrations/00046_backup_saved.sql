-- Phase 8 rest: each backup run records what it saved (PostgreSQL tables,
-- Redis keys, volume files), so a restore test can compare. Null means the
-- run did not record counts (backups made before this, or settings).

-- +goose Up
alter table backup_runs
	add column saved_tables bigint,
	add column saved_keys bigint,
	add column saved_files bigint;

-- +goose Down
alter table backup_runs
	drop column saved_tables,
	drop column saved_keys,
	drop column saved_files;
