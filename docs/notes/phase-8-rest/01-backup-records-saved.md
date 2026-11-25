# Phase 8 rest, task 1: Each backup records what it saved

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 1.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md` (restore tests need these counts).

## What it does

- A succeeded backup of a database or volumes now records what it saved: PostgreSQL user tables, Redis keys, or volume files.
- `backups.SavedOf` reads those counts back. An older run that recorded nothing returns `known=false`, so a restore test of that backup only checks that the copy opens.
- Settings backups still record nothing.

## How

- Helper (`internal/agent/backup.go`): before a PostgreSQL dump, counts with `information_schema.tables` excluding `pg_catalog` and `information_schema`; before a Redis dump, `DBSIZE`; for volumes, restic's `total_files_processed` while it walks the files. Result: `proto.BackupSaved` on `BackupResult.Saved`.
- Control server stores one of `backup_runs.saved_tables`, `saved_keys`, `saved_files` (nullable) via `SetSaved` when the run succeeds (`scheduler.runOne`, and undo backups in `apply.go`).
- Migration `00046_backup_saved.sql`.

## Where main differed from the plan

- Migration number: plan said "next free on main"; last on main was `00045`, so this is `00046` (plan still named 00045 as last when written).
- Plan named `internal/backups/runs.go` for store; `SetSaved` / `SavedOf` live there, finish path remains in `store.go` + `scheduler.go` as on main.
- Helper tests stay in `internal/agent/restic_test.go` (and `dbuser_test.go` adjusted) rather than a new file; that is where the other backup job tests already live.

## Tests

- `TestRunStoresSaved`, `TestOldRunHasNoSaved` (`internal/backups/runs_test.go`)
- `TestPostgresBackupCountsTables`, `TestVolumeBackupCountsFiles`, `TestRedisBackupCountsKeys` (`internal/agent/restic_test.go`)

## Screenshots

No screenshots: Task 1 is backend only (proto, helper, migration, store). No dashboard pages or copy changed.
