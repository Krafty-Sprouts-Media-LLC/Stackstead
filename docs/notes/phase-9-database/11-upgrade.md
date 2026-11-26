# Phase 9, database tools, task 11: the real upgrade, and going back

Issue: #652 (part of #628). Design: section 5.5. Plan: Task 11. Builds on task 10 (#648).

## What it does

- After a passed try on a copy (task 10) for that version, from the version the database runs now, the Version line shows **Upgrade now**. `database.upgrade.run` records an upgrade (`database_upgrade_runs`, kind `upgrade`, one at a time per database) and answers 202 at once: "Upgrading orders-db to PostgreSQL 18: the parts that use it stop until it is done, back in about 8 minutes. The old data is kept for 7 days." The minutes are twice the try's time.
- In the background (`backups.Deps.UpgradeDatabase`), saving what it did as it goes so a restart can undo it:
  0. Room first: the helper (new job `dbMove`, `roomOnly`) checks the database's size plus 20% against free disk. Without room nothing stops: "Did not upgrade orders-db to PostgreSQL 18: main-01 needs 2.4 GB free, has 1.0 GB. Nothing changed."
  1. The running apps linked to it are paused and waited on until they stop; then a snapshot of the database (over the snapshot limit, the newest backup, named as such).
  2. The new version starts as a hidden copy (no address, its own network) on a new volume `<volume>-pg18-<run>`.
  3. The move: `pg_dump -Fc` from the old one piped into `pg_restore --single-transaction --exit-on-error` on the new one, inside the helper. The same dump and restore the try took.
  4. The checks of task 10 on both, compared.
  5. The switch: the copy goes (its volume stays), the database runs the new image on the new volume and data folder (running spec, settings, live settings, version), each app's own user is made again with its stored password, the apps start, and the sign-in proof runs.
- Each step is in Activity as it finishes ("Upgrading orders-db to PostgreSQL 18: step 3 of 5 done, the move: the data moved to PostgreSQL 18."), then the end: "Upgraded orders-db to PostgreSQL 18: the same rows in all 12 tables and the same answers, and web started again and signed in. The old data is kept for 7 days; Go back is open until then. Before the move: a snapshot taken at 14:02 UTC."
- **Go back** (`database.upgrade.back`, owners, within 7 days, once): "Going back to PostgreSQL 17 for orders-db: anything written since the upgrade at 26 November 14:05 UTC is lost." The apps stop, the database runs the old image on the old volume (never written to since), users are made again, the apps start and the proof runs. If it fails it can be tried again.
- After 7 days the volume no longer used (the old one, or after going back the new one) is removed by an hourly sweep.
- The Version line reads the latest run: running ("Upgrading its database to PostgreSQL 18: back in about 8 minutes."), passed with **Go back to PostgreSQL 17** (a red Confirm naming the time and that anything written since is lost), failed and undone, gone back.

## Who may do it, what is never recorded, what a failure leaves

- **Who:** owners, signed in. Both actions are high risk: admins, developers, assistants, MCP and API keys are refused. Upgrade now needs a passed try of that version first.
- **Never recorded:** no row, no query result, no password. The move runs inside the helper between two databases on the same server; nothing passes through the control server. Users are made again from the sealed passwords Stackstead already keeps.
- **On failure (any step):** it stops there and puts everything back: the hidden copy and the new volume are removed, the database runs its old image on its old volume (which the move only read), the apps start again, and Activity names the step and why: "Could not upgrade orders-db to PostgreSQL 18 at step 4, the checks: table tasks has 2999 rows after the move, 3000 before. orders-db is back on PostgreSQL 17, on its old data, and web started again." Without room it never starts. If the control server stops mid-upgrade, the next start undoes it the same way and says so in Activity.
- The apps are down from step 1 to the end of step 5; that is the "back in about N minutes" window.

## Where main differs from the plan

- The plan has it in `internal/databases/upgrade.go`. The actions and records are in `internal/databases/upgrade_run.go`; the work is in `internal/backups/upgrade_run.go` (behind `databases.Upgrader`), for the same reason as task 10. Web tests are in `database.test.tsx`, beside task 10's, not a new `upgrade.test.tsx`.
- No migration: task 10's `00059` already has the columns.
- The new version runs first as a hidden copy, so the move goes from one running PostgreSQL to another with the server's own tools, and the live database is only switched once the checks pass.

## Known gaps (follow-ups, not built here)

1. Deploys of the linked apps are not blocked while an upgrade runs; a deploy in that window may start an app that should stay stopped.
2. The hourly sign-in proof could raise an alert during the switch window.
3. The app's Overview does not yet say "Upgrading its database"; only the Version line does.
4. Room is the database size plus 20% as the helper sees it; the try on a copy needs room for two restores.

## Tests

- `internal/agent/dbmove_integration_test.go`: `TestMoveToANewVersion` (real PostgreSQL 17 into 18: no room refused, a failed move leaves nothing, a move checks the same).
- `internal/backups/upgrade_run_test.go`: `TestUpgradeSwitchesToTheNewVersion` (steps in order, each reported done, the new image, volume, data folder and version, the app started, users made and proved, going back), `TestUpgradeFailureGoesBack` (the move, the checks, the new check, the users, the proof, the snapshot: each leaves the old version running, the app started, the copy and new volume gone, and only the steps before reported done), `TestUpgradeWithoutRoomStopsNothing`.
- `internal/databases/upgrade_test.go`: `TestUpgradeNowOnlyAfterAPassedTry` (owners only, after a passed try, one at a time, each step and the end in Activity, Go back once and again after a failure, the unused volume removed after 7 days), `TestUpgradeLeftByARestartIsUndone`.
- `internal/api/database_upgrade_handlers_test.go`: run and back through the server.
- `web/src/routes/apps/part/database/database.test.tsx`: Upgrade now only after a passed try, its Confirm sends the version, Go back's warning, the running and failed sentences.
