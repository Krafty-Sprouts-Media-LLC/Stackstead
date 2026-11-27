# PITR task 4: named moments

Parent #685. This builds on task 3 (#695), which it uses to check that a send was confirmed.

## What it does

- **Name this moment** (`database.moment.name`, developers and up; `POST /api/v1/workspaces/{ws}/databases/{id}/moments` with `{name}`). It works in four steps:
  1. **Checks.** The database must keep every change, have an open generation, and have at least one base backup.
  2. **The restore point.** The helper makes it, as the database's owner, then switches the WAL file it is in (`pg_create_restore_point`, `pg_switch_wal`). The restore point's name is Stackstead's own (`stackstead-<moment id>`). The name the person typed stays on the control server and never reaches the database.
  3. **The wait.** It waits until that WAL file is confirmed sent: the generation's newest confirmed file is that file or a later one. It waits up to 2 minutes. Past that it fails with the reason, including the last send's failure, and stores nothing.
  4. **Only then** is the moment stored: name, LSN, WAL file, the database's own time, and who named it. It goes in Activity: "Named the moment “Before the import” of orders-db, at 17 Nov 14:30:00 UTC".
- **Names.**
  - A name is unique per database, case aside.
  - It is 1 to 60 characters, with no line breaks.
  - Names that start with `stackstead-` are kept for Stackstead's own.
- **Before a release step.** For each linked PostgreSQL database that keeps every change, the deploy names "Before deploy <commit>" before the database's snapshot and the release step. When the deploy is not from Git, it uses the tag. It waits up to 2 minutes.
  - When it cannot be named, the deploy goes on. Its step `moment:<database>` is "skipped" and says why.
  - Stackstead's own moments are made unique ("Before deploy v2 (2)") and say "by Stackstead".
- **Reachable until** is the moment plus 7 days: the window keeps a base backup before it for that long. After that the moment is listed as no longer reachable for a day, then removed (scheduler step "removing moments no longer listed").
- **`GET /api/v1/workspaces/{ws}/services/{id}/moments`** returns `{moments: [{id, name, at, by, automatic, reachableUntil, reachable}]}`.
- Migration 00067 `pitr_moments`.

## Who may do it, what is never recorded, how a failure leaves things

- **Who.** Naming a moment needs developers and up. Reading the list needs any member who sees the project. Stackstead names its own before a release step.
- **Never recorded.** No secret is involved. The person's words never reach the database: the restore point's name is Stackstead's own, and psql quotes it as a variable. The helper refuses any other name before anything runs.
- **How a failure leaves things.**
  - A restore point that is never confirmed sent stores no moment. In the database it does nothing (it only marks a place in the WAL).
  - A deploy never stops because of a moment.

## Tests

- `internal/backups/moments_test.go`:
  - stored only after its file was confirmed, not when an earlier file was;
  - the database is given Stackstead's name, never the person's;
  - Activity;
  - over the wait it fails with the reason and stores nothing;
  - names (unique case aside, reserved, empty, too long, line breaks, viewers refused);
  - Stackstead's own made unique;
  - a database that keeps no changes, and one before its first base backup;
  - reachable for 7 days, listed a day more, then removed.
- `internal/deploys/moment_test.go`: named before the snapshot and the release step, and only with a release step; one that cannot be named is skipped, and the deploy goes on.
- `internal/agent/dbmoment_test.go`: the restore point and switch, with the name only as a psql variable; other names are refused before anything runs.
- `internal/agent/walg_integration_test.go`: against a real PostgreSQL 18, the moment's WAL file is spooled, sent and confirmed.
- `internal/api/pitr_handlers_test.go`.

## Questions for review

1. The restore point in the database is named `stackstead-<moment id>`, not the person's words, so nothing a person typed reaches SQL. The design says `pg_create_restore_point(<name>)`. Restoring goes by the stored LSN either way.
2. A moment needs a base backup in its generation. Before the first one (that night), naming is refused: "cannot go back to any second until its first base backup, tonight". The same goes for the deploy's own moment, which is then skipped.
3. A deploy not from Git names "Before deploy <tag>".
4. The naming call holds its request (and its transaction) open while it waits, up to 2 minutes, so the page can show "Waiting until it is safely sent…" and then the result.

## Next

Task 5: restore to a moment.
