# Phase 9, database tools, task 10: a major version, tried on a copy

Issue: #648 (part of #628). Design: section 5.5. Plan: Task 10.

## What it does

- An owner picks a new major version on the database's Settings (Version line) and presses **Try on a copy**. `database.upgrade` with a newer major version, or `database.upgrade.rehearse`, records a try (`database_upgrade_runs`, state `running`) and answers 202 at once: "Trying PostgreSQL 18 on a copy of orders-db: its newest backup restored on 17 and on 18, then compared. Nothing live changes."
- In the background (`backups.Deps.RehearseUpgrade`):
  1. The newest database backup is restored into a hidden copy on the version the database runs (the restore-test copy: its own network, no address, 1 CPU and 512 MB at most).
  2. The same backup is restored into a second hidden copy on the new version: the same settings with the new image and its data folder (PostgreSQL 18 keeps data under `/var/lib/postgresql`). Restoring the old version's dump into the new version is the dump and restore the real upgrade does. How long it takes is the try's time.
  3. Both copies are checked by the helper (new `dbQuery` mode `check`, as the read-only user, with a one-hour limit): every table's exact rows, its columns and types, its indexes, an MD5 over its rows (each row's MD5, sorted bytewise, so 32 bytes a row); every sequence's last value; the number of views. Counts and fingerprints only, never a row; the SQL is fixed in the helper.
  4. `databases.CompareChecks` names each difference ("table tasks has 2999 rows after the move, 3000 before", "table tasks has the same 3000 rows, but their contents differ", a missing or extra table, columns, indexes, a sequence, views). Rows match when the same tables have the same rows; the answers match when everything else does too.
  5. Both copies and their volumes are removed, whatever happened.
- The result is recorded on the run and in Activity, as the owner who asked: "PostgreSQL 18 tried on a copy of orders-db: the same rows in all 12 tables and the same answers. The move took about 3 minutes. Nothing live changed." or what differed, or why it could not be tried.
- `GET …/services/{id}/upgrade` is the latest try; the Version line shows it in one sentence and polls while it runs. **Upgrade now** comes in task 11, only after a passed try.

## Who may do it, what is never recorded, what a failure leaves

- **Who:** owners, signed in. `database.upgrade` is high risk; `database.upgrade.rehearse` is medium (it changes nothing live) and also owners only. Admins, developers, assistants and keys are refused.
- **Never recorded:** no row, no query result and no password. Differences name tables, sequences and counts.
- **On failure:** nothing live is read or changed, ever: only the two copies are restored into and checked. A failed try names what differed or which step failed, and both copies are removed. No backup, an open restore of the database, or no room means it is not tried ("main-01 needs 2.4 GB free, has 1.0 GB."): each copy's restore checks the dump's size plus 20% first. A try left running by a control server that stopped is ended at the next start, and its copies are removed at the next try of that database.

## Where main differs from the plan

- The plan puts it in `internal/databases/upgrade.go`. The action, the run table and the comparison are there; restoring the copies is in `internal/backups/upgrade.go`, because backups already imports databases (the restore-test plumbing lives there). Databases asks for it through `Rehearser`.
- "Restore the newest backup into a hidden copy, upgrade the copy" is two copies here: one on each version, both from the same backup, so the comparison is between two databases that should be the same and never reads the live one. It needs room for two restores.
- "A few read queries" are the fixed checks above, not arbitrary queries: they work on any database and run the same way on both sides. Tables over a million rows, and tables with floating-point columns (whose text can differ between versions), are compared by rows, columns and indexes only.
- Migration `00059_database_upgrade_runs.sql` also has the columns task 11's real upgrade needs (`detail`, `kept_until`, `went_back_at`, `cleaned_at`), so task 11 adds no migration of its own.
- Only forward: PostgreSQL cannot go back a major version in place, so an older version is refused. Redis has no major versions to move between.

## Tests

- `internal/agent/dbcheck_integration_test.go`: `TestCheckSameAfterDumpAndRestore` (real PostgreSQL 17 and 18: dumped from 17 and restored into 18 checks the same, a schema table and a float table included; a changed row, a missing row and a sequence moved on all show).
- `internal/backups/upgrade_test.go`: passes on two copies (the old image, then the new image with its data folder; the live database never checked; both copies removed), fails on a difference, needs a backup, not started without room (copies removed), leftover copies removed.
- `internal/databases/upgrade_test.go`: owners only, forward only, not before it started, one at a time, the try's Activity and run for failed, passed and skipped, leftovers ended, Redis refused, `CompareChecks`.
- `internal/api/database_upgrade_handlers_test.go`: through the server (before it started 422, admin 403, 202 and handed over, the run reads back, a second at once refused).
- `web/src/routes/apps/part/database/database.test.tsx`: the latest try's sentence, and Try on a copy sends the version.
