# Phase 8 rest, task 2: A restore test, one part, no address

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 2.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md`.

## What it does

- `backups.RunTest` restores the newest backup of one part into a throwaway copy on its own network, with no temporary address, compares counts to what Task 1 recorded (`SavedOf`), then removes the copy.
- Results land in `restore_tests`. Person-facing `ListRestores` omits rows with `restores.test`.
- Skips when a person's restore of that service is open, or when the helper says there is not enough disk.
- Leftover unfinished tests (control server restarted mid-test) are removed on Recover / the next `RunTest` and recorded as skipped: "Stopped before it finished".

## Storage (migration 00047)

- `restores.test boolean not null default false`
- Table `restore_tests (id, workspace_id, service_id, part, backup_run_id, state, found, reason, started_at, ended_at)`

## Where main differed from the plan

- Migration is `00047` (Task 1 took `00046`).
- Helper volume file count after restore uses `restic ls --json` file nodes (backup side still uses `total_files_processed`); both feed `BackupSaved.Files`.
- `ListRestores` is new (main had get-by-id only); tests use it for "not in the restore list".

## Tests

`internal/backups/tests_test.go`: `TestTestCopyHasNoAddress`, `TestTestPassesWhenCountsMatch`, `TestTestFailsOnEmptyCopy`, `TestTestOfOldBackupOnlyOpens`, `TestCopyRemovedRightAfter`, `TestTestsNotInRestoreList`, `TestSkippedWhenNoRoom`, `TestSkippedWhilePersonRestores`, `TestLeftoverTestCopyRemovedOnStart`.

## Screenshots

No screenshots: Task 2 is backend only. No new pages or redirects.
