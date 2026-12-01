-- The reconcile of restore points against the storage (#1217).
-- located_at is when the storage last began to point at another bucket,
-- endpoint or prefix: points made before it are in the old place and are
-- never judged by a listing of the new one. gone_snapshot_id keeps the name
-- of a run's point the reconcile found missing, so the run takes it back if
-- a later listing shows the point again. A deleted app's point keeps when
-- its run was queued, as the run itself is gone with the app.
--
-- A storage saved before this has no record of when it moved, so its last
-- save in Activity stands in for that: any save may have been a move.
-- A deleted app's point whose run was already gone has no queued_at, so on
-- a storage that moved it is never judged (the safe side).

-- +goose Up
alter table backup_storages add column located_at timestamptz;
alter table backup_runs add column gone_snapshot_id text not null default '';
alter table deleted_app_points add column queued_at timestamptz;
update deleted_app_points p set queued_at = r.queued_at from backup_runs r where r.id = p.id;
update backup_storages s set located_at = a.at
from (select target_id, max(at) as at from activity
    where action = 'backup.storage.save' and target_kind = 'backup-storage' group by target_id) a
where a.target_id = s.id::text and s.workspace_id is not null;

-- +goose Down
alter table deleted_app_points drop column queued_at;
alter table backup_runs drop column gone_snapshot_id;
alter table backup_storages drop column located_at;
