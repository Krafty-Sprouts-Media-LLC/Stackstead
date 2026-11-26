# Phase 9, database tools, task 4: look inside, reading only

Issue #635 (part of #628). Design: sections 4.2 and 5.3. Plan: Task 4.

## What it does

- A helper job `dbQuery` (`proto/dbquery.go`, `internal/agent/dbquery.go`):
  - `tables`: every table, largest first (at most 100), with its size including indexes, and an exact row count under a million rows or PostgreSQL's estimate above (said as `estimated`).
  - `read`: one question in SQL, answered as columns and rows (NULL kept apart from an empty string), with the time it took.
- Before each look the helper makes, as the database's owner user, the role `stackstead_reader`: `LOGIN` with no password (it can only sign in over the container's own socket), `pg_read_all_data` and nothing else, and these settings on the role: `default_transaction_read_only = on`, `statement_timeout = 30s`, `idle_in_transaction_session_timeout = 30s`. Questions run as that role, named in `application_name` so they can be found.
- Limits: 30 seconds, 1,000 rows, 5 MB. Past the size cap the answer is cut at a whole row and says `truncated`. Past 30 seconds (including a question that turns its own timeout off) the helper ends the session from outside with `pg_terminate_backend` as the owner, and says "It ran for 30 seconds without an answer, so it was stopped. Nothing was changed."
- `GET …/services/{id}/inside/tables` and `POST …/services/{id}/inside/query {sql}`, signed-in people only (no API keys: the answers are the data itself). The question runs through the action `database.inside.query`, which records "Asked <database> (reading only): <the question>" in Activity.

## Who may do it, what is never recorded, what a failure leaves

- **Who:** owners and admins; developers only when an admin has allowed developers to reach the data from their computers (the tunnel's `AllowDeveloperTunnel`); never viewers. Assistant and API-key callers are refused (medium risk, as for any change). Redis has no Look inside (its Terminal opens redis-cli).
- **Never recorded:** the answer. It goes from the helper to the control server to the person's browser only; it is not logged, stored or put in Activity. The question's text is recorded, as the design says.
- **On failure:** nothing can change. Every write is refused by the database itself, whatever the text: the role has no write rights, its sessions are read-only, it is not a member of any other role, and it cannot run programs. psql's own commands (a question starting with a backslash, such as `\!`, which would run on the container) are refused before psql sees them. A database that is not running says so.

## Where main differs from the plan

- The plan has "database creation and a one-time step for existing databases" make the role. The helper makes it (or puts its settings back) before every look instead, so new, existing, imported and restored databases are all covered with no separate step, and a role someone loosened is tightened again.
- The tables list needs no Activity record, so it is checked with `databases.LookInside` alone; only questions go through an action.
- The helper's `ExecIn` now closes the attached stream when its context ends; before, a stuck command could hold a job past its time limit.

## Tests

- `internal/agent/dbquery_integration_test.go` (real PostgreSQL 18): `TestInsideReadsAndRefusesWrites` (tables largest first with counts; a SELECT; NULL and empty; DELETE, CREATE TABLE, pg_terminate_backend, SET ROLE, COPY TO PROGRAM, COMMIT then read-write then DELETE, UPDATE all refused; `\!` refused; nothing changed and no file made), `TestInsideLimits` (1,000 rows, the size cap at a whole row, a question that turns its timeout off stopped within 32 seconds and gone from the database).
- `internal/agent/dbstats_test.go`: `TestLookInsideNeedsARunningPostgres` (not running, Redis, the role made as the owner, the question as the reader).
- `internal/api/database_inside_handlers_test.go`: `TestLookInsideWhoMayAndWhatIsRecorded` (admin; developer refused until allowed; viewer refused; the question in Activity and the answer nowhere), `TestLookInsideRedisRefused`.
