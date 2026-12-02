-- The reconcile of restore points (#1223). Migration 00087 took each
-- storage's located_at from its last save in Activity, but a save may only
-- have renamed the storage or created it, so most points made before 1.6.0
-- were never judged. Only a change that moves the repository counts: a
-- time 00087 took from Activity is dropped, and a move recorded after
-- 00087 ran (by backup.storage.save) stays.
--
-- A deleted app's point the storage no longer holds is marked, as a run's
-- is: it keeps its name in gone_snapshot_id and is offered again when a
-- later listing shows it.

-- +goose Up
update backup_storages set located_at = null
where located_at is not null
    and located_at <= (select max(tstamp)::timestamptz from goose_db_version where version_id = 87 and is_applied);
alter table deleted_app_points add column gone_snapshot_id text not null default '';

-- +goose Down
alter table deleted_app_points drop column gone_snapshot_id;
