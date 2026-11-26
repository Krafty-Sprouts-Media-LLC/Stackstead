# PITR task 2: base backups and generations

Issue #690, parent #685.

## What it does

- **Generations** (`pitr_generations`, migration 00065). A generation is one stretch of a database's changes in one place: one timeline, one storage, one prefix, `stackstead/wal/<database id>/<generation id>`. Because the prefix is per generation, no two timelines ever share one.
- **Every minute, the scheduler matches them** (`internal/backups/generations.go`, `syncGenerations`):
  - A database that starts keeping every change gets generation 1 (`on`). Its base backup waits for the night.
  - A new timeline ends the generation and starts the next (`timeline`), with a base backup at once.
  - A change of the policy's first storage does the same (`storage`).
  - Being covered by a policy again starts a new one (`resumed`), with a base backup at once.
  - No policy (`no-policy`), not keeping changes (`off`) and a removed database (`removed`) end the generation.
  - Test copies (`restore_of` set) never get one.
  - When anything changes, the database's server is sent its desired state again.
- **New timelines.** A restore swapped in, Undo, an upgrade's switch and Back each give a database that keeps every change a new timeline before its deploy (`databases.NewTimelineIn`). The new timeline gets a new spool folder and a new generation. A database that does not keep its changes, Redis and apps are left untouched.
- **Where changes go** (`ArchiveFor`, which now returns a list):
  - The current timeline goes to its open generation's storage and prefix.
  - Until the scheduler has opened that generation (within a minute), the entry is `Keep`, so spooled changes wait rather than going somewhere wrong.
  - A timeline the database left in the last hour (its generation ended by `timeline` or `storage`) is still listed, sent to its own generation, so the old copy's last changes are not lost.
- **Base backups** (`pitr_base_backups`):
  - They are queued nightly after the policy's daily slot (03:00 for an hourly policy), and at once for a new generation that is not the first.
  - They run on the database's server in the same one slot as backups. A base backup starts only when no backup is running and none was queued before it, and a backup does not start while a base backup runs.
  - Stale and dropped handling works as for runs: skipped after 2 hours queued; failed when the server drops or the control server restarts.
  - A generation whose base backups have all failed is tried again hourly.
- **Removal.** A generation that ended over 7 days ago is removed whole from its storage. The helper runs `wal-g delete everything FORCE --confirm`, on any online server that holds the key. A removal that fails is tried again later.

## On the helper (`internal/agent/walgbase.go`)

- **New jobs.** `JobPITRBase` and `JobPITRDrop` are backup jobs and take the server's backup slot. The key arrives wrapped, as for every backup job.
- **Why a one-off container.** WAL-G's `backup-push` refuses a data folder whose path differs from PostgreSQL's own `data_directory`. Run on the server, the path differs (it would be `/var/lib/docker/volumes/...`), so I checked this against a real PostgreSQL 18. Per the owner's rule, nothing may go into the database's container. So WAL-G runs in a **one-off container beside it**:
  - the database's own image;
  - its named volumes at the same places (no bind mounts, so not the spool);
  - its network, `container:<id>`, to reach its 127.0.0.1;
  - the pinned WAL-G binary, mounted read-only;
  - WAL-G's settings (storage, key, `PG*`) in a root-only secret file (`docker.OneShot.Files`), never in its environment or command line.

  The one-off is removed when it ends. The data folder comes from `show data_directory`.
- **After a base backup.** The helper lists base backups on the server (`backup-list --json --detail`) and reports the newest. It then keeps the newest one at or before `KeepFrom` (now minus 7 days), plus everything after it, by running `delete before <that one> --confirm`.
- **Refusals.** A job for a prefix outside `stackstead/wal/<its database>/<generation>`, for another database, or for Redis is refused before anything runs.
- **`WALG.Ensure`** now marks the binary ready when it succeeds.

## Who may do it, what is never recorded, how a failure leaves things

- **Who.** Nobody acts directly: the scheduler runs this. Turning archiving on is still `database.pitr.on` (admin), from task 1.
- **Never recorded.**
  - The WAL-G key and the storage secret exist only in the helper's memory, the one-off's root-only file and WAL-G's environment on the server.
  - They are never in the database's container, a job record, a log, Activity or the control server.
  - Jobs carry the workspace key only wrapped. A test checks that the plain key never appears in a job.
- **A failure.**
  - A base backup that fails is recorded with its reason and tried again in an hour (or that night). The live database is never touched.
  - A removal that fails stays pending and is tried again.
  - A generation the scheduler could not open yet means changes wait in the spool. They are never sent to the wrong place.

## Tests

- `internal/backups/generations_test.go` covers:
  - Turn on: the first base backup comes that night, then nightly;
  - `TestOnePrefixOneTimeline`: a new timeline starts the next generation, its base backup runs at once, and the old timeline is sent to its own place for an hour;
  - storage change;
  - no policy and test copies;
  - removal after 7 days, with a retry, and a removed database;
  - the one slot;
  - control server restart;
  - hourly retry.
- `pitr_test.go` is updated for the list.
- `apply_test.go`: a swap and Undo each give a new timeline.
- `upgrade_run_test.go`: an upgrade's switch and Back each give a new timeline in the settings, in what runs and in the running spec.
- `internal/databases/pitr_test.go`: `NewTimelineIn`.
- `proto/walg_test.go`: `ValidWALPrefix`.
- `internal/agent/walgbase_test.go`:
  - the one-off's image, network, mounts and secret file;
  - no secret in its command or environment;
  - the newest base backup reported, and what the window still needs kept;
  - refusals;
  - removal;
  - WAL-G not ready.
- `walg_integration_test.go`, against real PostgreSQL 18 and an S3 store:
  - a base backup taken beside the database is listed in the storage;
  - nothing is added to the database's environment;
  - removing the generation removes its base backups and its sent changes.

## Questions for review

1. The prefix is per generation (`stackstead/wal/<db>/<generation id>`), as the plan says, not per timeline as task 1 had it for now. I built per generation. Nothing was sent under task 1's prefix, because new databases do not archive before task 3.
2. Restored settings staged after a swap (step 5) keep the timeline they had at backup time. A later deploy of them starts a new generation with a base backup at once, which is safe. I left it that way rather than rewriting the staged settings.
3. A storage that is deleted takes its generation records with it (`on delete cascade`), and the WAL left in that bucket is not removed. The policy must stop using the storage before it can be deleted. Default: built as described.

## Next

Task 3: the window measured from the helper's confirmed sends, the `wal-stopped` alert, and the disk guard. The guard must land before any release.
