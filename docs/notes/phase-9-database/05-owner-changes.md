# Phase 9, database tools, task 5: an owner's 15 minutes of changes

Issue #637 (part of #628). Design: section 4.2 (Change data) and 5.3. Plan: Task 5. Builds on task 4's helper job.

## What it does

- `POST …/services/{id}/inside/changes` starts. The control server asks the database's helper for a snapshot (the same job and the same records as snapshots before deploys, `internal/databases/snapshots.go`), records it, then opens 15 minutes through `database.changes.start`. A database over the 10 GB snapshot limit answers `{tooLarge, sizeBytes, backupAt}` (its newest backup that worked, or null) and opens nothing; the same call with `goOnWithoutSnapshot: true` asks for the snapshot again and, only if it is still too large, opens without one. A database under the limit always gets its snapshot: the owner's word cannot skip it.
- `GET …/inside/changes` says `{window}`: until when, who opened it, `mine`, the snapshot's time (or `tooLargeBytes`).
- `POST …/inside/changes/try {sql}` → `{rowsAffected, needsTableName, table?, error?}`: the statement runs inside a transaction that is always rolled back.
- `POST …/inside/changes/run {sql, tableName?}` → `{rowsAffected, error?}`: the same statement for real.
- `POST …/inside/changes/ping`: the owner's page says it is still open (every 30 seconds).
- `DELETE …/inside/changes`: End now.
- Actions: `database.changes.start`, `database.changes.try`, `database.changes.run` (owners, high risk), `database.changes.end` (owners, safe: it only takes a power away, so Stackstead itself can end one that ran out).
- The control server ends, every 15 seconds, the changes whose 15 minutes passed or whose page has not said it is open for 90 seconds, through `database.changes.end`, so each end is in Activity with its reason.

How a statement runs (`internal/agent/dbchange.go`): as the database's owner user, inside a PL/pgSQL `DO` block that `EXECUTE`s exactly the text, then reads `ROW_COUNT`. A try ends the block with an error carrying the count, which rolls the transaction back; a run ends with a notice carrying it. `EXECUTE` refuses `COMMIT` and `ROLLBACK`, so a try cannot keep anything. The block's quoting uses a random tag the statement does not contain. `statement_timeout` is 2 minutes and `lock_timeout` 10 seconds, so a table the app holds gives an answer, not a stall; past the time the helper ends the session from outside. psql's own commands (a leading backslash) are refused, as for questions.

What a statement may be (`databases.ReadChange`): exactly one statement (several could not be counted), at most 20,000 characters. `UPDATE` or `DELETE` with no `WHERE` at the statement's own level (a `WHERE` in a subquery does not count), and `TRUNCATE`, need the table's name typed to run; the name may be typed with or without its schema. Comments and quoted text (including `$$` quotes) are not read as SQL.

## Who may do it, what is never recorded, what a failure leaves

- **Who:** owners only, and while it is open only the owner who opened it may try or run (one person at a time; another owner is told who is changing it). Any owner may end it. Admins and developers who may look inside see that changes are open and by whom. Assistant and API-key callers are refused (high risk). PostgreSQL only.
- **Never recorded:** results. Activity has the start with its snapshot ("Allowed changes to db for 15 minutes, after a snapshot (5 MB)." or, over the limit, "…without a snapshot: it is 12 GB, too large for one. Going back would use its newest backup, from 26 Nov 02:00 UTC"), each statement tried ("Tried a change on db (rolled back, nothing kept): …") and run ("Changing db (as its owner user, tried first): …"), and the end with its reason. Never rows, row counts or the database's error text (which can quote values). Passwords never travel: the helper signs in as the owner over the container's socket.
- **On failure:** a statement that fails is rolled back by the database, so the data is as it was, and the database's own words are shown. A snapshot that fails leaves changes off ("… Changes stay off."). An offline server sends nothing. If a change was wrong, the snapshot taken at the start is in the database's Snapshots list and restores as any snapshot does.

## Where main differs from the plan

- The plan lists actions start, run and end. Tries are recorded too (`database.changes.try`): a try is rolled back, but a statement can reach outside its transaction (ending another session, changing a server setting), so it must not escape Activity.
- The snapshot is taken and recorded by the handler before the start action runs (the job can take minutes, too long for a transaction), as deploys do; the action checks that the snapshot is this database's, under 30 minutes old and still kept.
- Snapshots before changes are kept with the deploy snapshots (the newest 3 per database), so one can let the oldest deploy snapshot go.
- The start waits for the snapshot within the request (up to 30 minutes); the panel says it is taking one.

## Tests

- `internal/databases/changes_test.go`: `TestChangesOwnersOnly`, `TestChangesStartAfterSnapshot` (no snapshot, another database's, an old one, a small database claiming to be large: all refused; 15 minutes; one at a time; another owner told who), `TestChangesTooLargeNamesTheBackup`, `TestChangesRun` (nothing open; another owner; two statements; no WHERE without, with the wrong and with the right name; the statement in Activity), `TestChangesEnd` (End now; open at 14 minutes, ended at 15; open with the page there, ended 90 seconds after it went; no result in Activity), `TestReadChange` (16 statements: WHERE in strings, comments, dollar quotes and subqueries; ON CONFLICT DO UPDATE; CTE; several statements; backslash).
- `internal/agent/dbquery_integration_test.go` `TestChangeTriedThenRun` (real PostgreSQL 18): a try counts 8 rows and changes none; a tried DROP TABLE keeps the table; COMMIT refused in a try; the run changes the 8; a failing run says the database's words without the wrapping and changes nothing; backslash refused; quote-like text stays inside.
- `internal/api/database_changes_handlers_test.go`: `TestChangesThroughTheServer` (admin refused; nothing sent before start; the snapshot recorded; state; try then run with the name; ping; end; the exact Activity), `TestChangesTooLargeAsksFirst`.
