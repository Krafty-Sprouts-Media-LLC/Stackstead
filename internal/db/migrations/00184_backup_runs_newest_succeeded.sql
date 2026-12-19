-- The Backups page reads each part's newest good backup for its sizes (#1947):
-- a partial index on succeeded runs, in the order it reads them (#1967).
-- +goose Up
create index if not exists backup_runs_newest_succeeded
	on backup_runs (service_id, part, (coalesce(finished_at, queued_at)) desc, id desc)
	where status = 'succeeded';

-- +goose Down
drop index if exists backup_runs_newest_succeeded;
