# PITR task 5: restore to a second or a named moment

Parent #685. Builds on task 3 (#695, the window) and task 4 (#700, named moments).

## What it does

- **Two new kinds of point.** `POST /api/v1/workspaces/{ws}/backups/restores` (action `backup.restore.start`) takes `point`:
  - `backup` is the nightly backup, as before. It is the default when `point` is left out.
  - `second` goes back to any second, given as `at`.
  - `moment` goes back to a named moment, given as `moment` (its id). The restore's `at` becomes the moment's time.
- **Checked before anything starts.** Each PostgreSQL database in the restore is checked against its window (task 3). The copies are not made, no job runs, and nothing is recorded when the check fails. The refusals use the design's words:
  - "That is before the oldest second you can reach (Tue 17 Nov 01:30 UTC)."
  - "That is after the newest second sent (14:20 UTC)."
  - Between two generations (my wording): "That second is in a gap in notes-db's changes: they reach … then start again at …".
  - A database that keeps no changes: "notes-db does not keep every change, so it cannot go back to a second. Restore it from a nightly backup, or leave it out."
  - Before the first base backup: "… cannot go back to any second until its first base backup, tonight."
  - A moment past its 7 days, or whose changes were removed: "The moment “…” can no longer be reached …".
- **Which changes.** The generation used is the one that was live at that second. An ended generation counts only up to its end, so changes a swapped-out copy made later never stand in for live. The base backup is the newest one in that generation that finished at or before the second.
- **How the copy's database is built.** This happens before the copies start, in the new helper job `pitrRestore`, which runs a one-off container on the copy's new volumes:
  - The one-off uses the live database's image. Its mounts are each copy volume, at the live volume's place, plus WAL-G read-only.
  - WAL-G's settings are only in its root-only secret file.
  - Inside, `backup-fetch` restores the base backup. PostgreSQL then replays to `recovery_target_time`, or to the moment's restore point (`recovery_target_name`, Stackstead's own `stackstead-<id>`). It promotes, then stops cleanly.
  - It runs with `archive_mode=off`, no listening address, and a socket in /tmp.
  - Afterwards the recovery settings and the copied config are removed. Nothing of the recovery, and no secret, is left in the copy's data.
- **An idle tail (Review Focus 3).** Suppose nothing changed between the last change sent and the second asked for. PostgreSQL then refuses to stop there ("recovery ended before configured recovery target was reached"). The one-off removes the target, replays to the end of what was sent, and reports the last replayed change. The copy's check then says: "Nothing changed after 09:58:11, so the copy is the same as at 10:00:30 UTC."
- **Files and Redis.** These come from the nightly backup at or before the second. Unlike a nightly restore, there is no 15-minute slack after the second. When there is no such backup, the restore is refused: "There is no backup of notes's volumes in that storage from before then."
- **The check.** It reports the copy's exact rows per table, from the upgrade check (`DBQueryCheck`), and where the copy went back to: "orders: 2 As at 10:00:15 UTC.", or "… As at the moment “Before the import” (11:00:07 UTC)."
- **The copy never archives.** `deploys.TestCopy` turns `archive_mode` off, and the one-off does too. Swapping in and Undo are the existing steps. Each gives the database a new timeline, and so a new generation with a base backup at once (task 2).
- **Read side.** `Restore` gains `point` (backup, second or moment) and `moment` (the name).
- **Activity.**
  - "Started restoring notes to 17 Nov 10:00:15 UTC into a test copy".
  - "Started restoring notes-db to the moment “Before the import” into a test copy".

## Who may do it, what is never recorded, how a failure leaves things

- **Who.** Developers and up, as for every restore.
- **Never recorded.** The storage secret and the WAL-G key stay out of four places: the one-off's environment, its command, the copy's data, and the control server. The helper derives the key and writes it only into the one-off's root-only secret file, which goes with the one-off. The restore point's name is Stackstead's own. The helper refuses any other name, and any base backup name that is not WAL-G's, before anything runs.
- **How a failure leaves things.**
  - The one-off never mounts a live volume. The helper refuses a job whose target volumes are live ones, or that are not the copy's new ones.
  - A failed build marks the restore failed with WAL-G's or PostgreSQL's own last words. The copies never start, and live is untouched.
  - A second outside the window is refused before anything starts.

## Tests

- `internal/agent/walg_integration_test.go`. This runs against a real PostgreSQL 18 and real WAL-G with storage. It writes rows 1 and 2 with a second between them, then checks three restores:
  - Restoring to that second gives row 1 only, not in recovery.
  - Restoring to an idle second after row 2 gives rows 1 and 2, says it replayed to the end, and gives the last change's time.
  - Restoring to the moment named before the table existed gives the marker row and no table.
  - In each case the copy has no recovery settings left, and no `recovery.signal`.
- `internal/agent/walgrestore_test.go` checks the one-off:
  - the copy's volume only, never the live one;
  - the binary read-only;
  - secrets only in the file;
  - the target as a setting;
  - the cleanup steps;
  - refusals before anything runs: no place, both, typed words, a bad base name, a live or foreign volume.
- `internal/backups/pitrrestore_test.go`:
  - an app restored to a second: the job's base, prefix, target and volumes, run before any copy starts; the dump not restored over it; files from the nightly; the copy never archives; the check's words; Activity;
  - the idle tail's words;
  - the three refusals, including the gap, with no job and no restore recorded, and each side of the gap from its own generation;
  - files only from before the second;
  - a database that keeps no changes, and an unknown point;
  - a named moment: the target name, the words, past 7 days, removed changes, unknown;
  - a failed build: restore failed, copies never started.

## Review fixes

The local session's review (27 Nov) asked for 1 to 3, and 4 if cheap. All four are done.

1. **No secret where PostgreSQL runs.** Building the copy now takes two one-offs.
   - **Fetching** runs WAL-G alone. PostgreSQL never starts in it. It fetches the base backup into the copy's new volume and the generation's WAL files into a fetch volume of the copy's own (`<copy volume>-wal`). WAL-G's settings and the list of files are in its root-only secret files.
   - **Replaying** runs PostgreSQL with `--network none`, no secret file and no WAL-G. `restore_command` only copies from the fetch volume, which is mounted read-only. Restored data that loads code of its own finds no secret and no way out.
   - The fetch volume is removed afterwards.
2. **No silent fallback.**
   - The control server fixes the last WAL file when the job starts:
     - for a named moment, the file its restore point is in;
     - for a second, the generation's newest confirmed send;
     - or, when a later base backup of the same generation began after the second, the file that one began in. Everything up to it already reaches past the second.
   - The helper fetches exactly those files.
   - A named moment never falls back. If its place is not found, the build fails: "The moment's place is not in its changes, so the copy was not built."
   - For a second, "replay to the end" is accepted only when the last fixed file was replayed and the file after it was asked for and missing. Otherwise: "The changes stopped before the last file sent (…) was replayed, so the copy was not built."
   - A copy whose last change is after the second asked for is refused, by both the helper and the control server.
   - If nothing was confirmed sent since the base backup, the restore is refused before it starts.
3. **Room on the disk.** Before anything runs, the disk that holds the live database's volume must have room for three things. If it does not, the restore is refused with the numbers: "The server has 15 GB free, and the copy needs about 19 GB (8 GB of data, 1 GB of changes to replay, and 10 GB kept free so live keeps running), so it was not built."
   - the base backup once fetched (WAL-G's `uncompressed_size`);
   - the WAL files, at 16 MB each;
   - a tenth of the disk, at least 1 GB, so the copy never pushes the disk past the guard's 90%.
4. **Its own slot.** A restore to a second waits for a slot of its own, one at a time. Nightly backups, base backups and drops no longer wait behind up to 2 hours of replay.

Tests:
- `internal/agent/walgrestore_test.go`:
  - the two one-offs, with no secret, no WAL-G and no network in the replay;
  - the fixed list, including across a log number;
  - a moment never falling back;
  - a later change refused;
  - the disk check's words;
  - new refusals: a bad last file, one before the base, another timeline;
  - a removal running beside a restore.
- `internal/backups/pitrrestore_test.go`:
  - the last file from the newest confirmed send, from a later base backup, and from a moment;
  - no file sent;
  - a copy holding a later change fails before any copy starts.
- `proto/walg_test.go`: which sent names are segments.
- The real PostgreSQL 18 test now builds through both one-offs, with no network for PostgreSQL. A moment whose place is past the fixed files fails.

## Questions for review

1. **Input shape.** The input is `point` plus `at` or `moment`, beside the existing fields, with `point` defaulting to `backup`. The plan's `{at}` alone could not be told apart from today's nightly `at`.
2. **A moment uses the restore point's name.** It goes back to `recovery_target_name = 'stackstead-<id>'`, not to the stored LSN (`recovery_target_lsn`). Both stop at the same place. The name is checked by the helper, and an LSN would need its own parsing. The LSN stays stored.
3. **Restoring an app.** Restoring an app to a second goes back to that second in every linked PostgreSQL database chosen. If one of them keeps no changes, the restore is refused and names it. The person can leave that database out (`withDatabases`). For a moment, the moment's database goes to the moment's restore point and any other linked PostgreSQL goes to the moment's time.
4. **No storage given.** For a second or a moment, a missing `storageId` means the policy's first storage, where the changes go too.
5. **Gap wording.** The design has no words for a second between two generations. Mine are above.
6. **The check's counts.** They come from the exact-rows check that upgrades use, not from the dump restore's counts, because there is no dump here.
7. **WAL file size.** The list of files assumes PostgreSQL's default 16 MB WAL files, which Stackstead's databases use. A database with another size fails to fetch, rather than replaying the wrong files.

## Next

Task 6: on screen.
