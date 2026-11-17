-- Phase 4, backups: applying a restore deploys the live services with the
-- restored volumes (trigger "restore"), and the undo point it takes first
-- must be possible even while a scheduled run of the same part is queued.

-- +goose Up
alter table deployments drop constraint deployments_trigger_check;
alter table deployments add constraint deployments_trigger_check check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote', 'git', 'restore'));
drop index backup_runs_one_open;
create unique index backup_runs_one_open on backup_runs (service_id, storage_id, part) where status in ('queued', 'running') and trigger <> 'undo';

-- +goose Down
drop index backup_runs_one_open;
create unique index backup_runs_one_open on backup_runs (service_id, storage_id, part) where status in ('queued', 'running');
alter table deployments drop constraint deployments_trigger_check;
alter table deployments add constraint deployments_trigger_check check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote', 'git'));
