-- The reconcile of restore points against the storage (#1217).
-- located_at is when the storage last began to point at another bucket,
-- endpoint or prefix: points made before it are in the old place and are
-- never judged by a listing of the new one. gone_snapshot_id keeps the name
-- of a run's point the reconcile found missing, so the run takes it back if
-- a later listing shows the point again.

-- +goose Up
alter table backup_storages add column located_at timestamptz;
alter table backup_runs add column gone_snapshot_id text not null default '';

-- +goose Down
alter table backup_runs drop column gone_snapshot_id;
alter table backup_storages drop column located_at;
