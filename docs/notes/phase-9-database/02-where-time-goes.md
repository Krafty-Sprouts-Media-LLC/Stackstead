# Phase 9, database tools, task 2: where a database's time goes

Issue #631 (part of #628). Design: `docs/superpowers/specs/2026-11-26-phase-9-database-tools-design.md`, section 5.2. Plan: Task 2.

## What it does

- **New PostgreSQL databases** start with `postgres -c shared_preload_libraries=pg_stat_statements` (`databases.StatementsCommand`) and `Settings.Statements`. The helper makes the extension in the database at its first read.
- **The helper** (`internal/agent/dbstatements.go`), with the minute's numbers, reads the 50 statements with the most total time about once an hour (every minute while they are off, so they appear right after Turn on). Stackstead's own reads carry `/* stackstead */` and are left out. The result rides `DatabaseSample.Statements`.
- **Reads the whole table:** each listed SELECT or WITH is planned with `EXPLAIN (GENERIC_PLAN)` inside a DO block, inside `BEGIN READ ONLY` with a 20-second limit, then rolled back. A plan with a sequential scan of a table holding over 10,000 rows (the larger of `pg_class.reltuples` and `pg_stat_user_tables.n_live_tup`) marks the statement. A statement that cannot be planned is not marked.
- **The control server** keeps the samples in `statement_samples` (migration 00055) for 30 days. `databases.TopStatements` takes the newest sample less the latest one at or before 24 hours ago (counters that went down count from zero), and gives each statement's share of the time and its time per call.
- `GET …/services/{id}/statements` → `{on, statements}` (top three). `on` is whether what runs loads the library.
- **Turn on:** `POST …/databases/{id}/statements` runs `database.statements.on` (admins and owners). It sets the library in the database's settings and live settings and deploys the database again at its live version, with no staged changes: one restart, a few seconds. Recorded in Activity.

## Who may do it, what is never recorded, what a failure leaves

- **Who:** any member who sees the project reads the statements. Only admins and owners turn it on.
- **Never recorded:** results of statements; PostgreSQL stores statement text with constants replaced by `$1`, `$2`, so values written in queries are not kept. Plans are never run (`EXPLAIN` without `ANALYZE`), inside a read-only transaction that is rolled back.
- **On failure:** a read that fails sends no statements that hour; nothing is written. A Turn on whose deploy fails leaves the database on its old copy like any failed deploy (the health check gates the switch); its settings keep the library, so the next deploy or restart turns it on.

## Where main differs from the plan

- The action is registered by the deploy engine (`internal/deploys/statements.go`), not in `databases.go`: turning it on is a deploy at the same version, and `databases` cannot import the engine.
- "Reads the whole table" uses the statement's plan (`EXPLAIN (GENERIC_PLAN)`, PostgreSQL 16 and up, every version offered) rather than seq-scan counts in `pg_stat_user_tables`, which cannot say which statement scanned. The design leaves the method to the builder.
- Statements are sampled by the helper with the minute's numbers instead of a separate hourly job.

## Tests

- `internal/agent/dbstats_integration_test.go` (real PostgreSQL 18): `TestWholeTableMarked` (a count over 20,000 rows marked, an index lookup not, Stackstead's reads left out, no data changed), `TestStatementsOffSaysOff`.
- `internal/databases/statements_test.go`: `TestNewDatabaseHasStatements`, `TestOffSaysOff`, `TestTopByTotalTimeLast24h`.
- `internal/deploys/statements_test.go`: `TestTurnOnRestartsOnce` (developers refused, one start, the command in what runs, Activity, twice refused, Redis refused).
