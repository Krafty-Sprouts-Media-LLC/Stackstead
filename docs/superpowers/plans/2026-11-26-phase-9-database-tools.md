# Phase 9 Database Tools: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Numbers read from PostgreSQL and Redis themselves, where a database's time goes, a safe Look inside with an owner's 15 minutes of changes, each linked app its own user with a password that changes without cutting the app off, and a major version upgrade rehearsed on a copy and then done for real with 7 days to go back.

**Architecture:** Helper jobs do the work against the database on its server, as backups and restore tests already do; the control server asks, stores, and shows. Engine numbers ride the metrics path as a new kind. Look inside is a helper query job as a read-only role. Per-app users are rows beside `database_links`, filled into `DATABASE_URL` by `databases.Automatic`. The upgrade reuses Phase 8's restore-test mode for the rehearsal and a dump and restore onto a new volume for the real one.

**Tech Stack:** Go 1.27, pgx v5, goose, the helper's Docker driver (exec), React 19, the settings engine, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-26-phase-9-database-tools-design.md` (approved 2026-11-26). Drawing: `redesign/compare-phase9-database-v1.html` (right-hand side) on `redesign/v6`.

## Global Constraints

- PostgreSQL and Redis only. Per-app users are PostgreSQL only; Redis keeps one password.
- Query results and passwords never go in Activity; query text does.
- Look inside: admins and owners; developers only when `AllowDeveloperTunnel` is on. Changes: owners only, 15 minutes, after a snapshot (over 10 GB: ask, naming last night's backup). Each statement tried in a rolled-back transaction first; a statement with no `WHERE` on a table asks for its name.
- Read-only queries: as `stackstead_reader` (granted `pg_read_all_data`), in `BEGIN READ ONLY`, `statement_timeout = 30s`, at most 1,000 rows and 5 MB.
- The shared owner user keeps signing in for Stackstead's own work. Only links Stackstead fills in move to per-app users; an app with its own `DATABASE_URL` is left alone.
- User names: `<app>_<part>` made safe per the design, 5.4 (lower case, `_` for other characters, starts with a letter, at most 63, never `pg_*`, `public`, `postgres`, `app`, `stackstead_*` or a PostgreSQL reserved word, `_2` when taken).
- Change password never cuts the app off: two users take turns; a restart (not a deploy) of the parts that use it.
- New databases get `pg_stat_statements`; existing ones only when someone presses Turn on (one restart).
- Every change through an action (Activity). No new pages, no redirects. Web: `npx tsc -b`, `npx biome check src`, `npx vitest run`.
- Migrations take the next free number when the task starts. One PR per task; merge it yourself on green CI and a clean self-review. Report per task in `docs/notes/phase-9-database/NN-<task>.md`; screenshots in the PR description.

## Review Focus

1. A read-only query that tries to write (`DELETE`, `CREATE TABLE`, `SELECT pg_terminate_backend(...)`, `SET ROLE app`, `COPY ... TO PROGRAM`): refused by the database, the error shown, nothing changed.
2. Change password where the app's restart fails half way: the app ends on the old user, which still works; the new user is removed; nothing in between can't connect.
3. A link whose app typed its own `DATABASE_URL`: no user made, nothing moved, the panel says so.
4. The real upgrade failing at step 3 or 4: the database is back on the untouched old volume and version, the app is started, the step is named.
5. A database whose `pg_stat_statements` is off: the panel shows Turn on, no error, no zeros.

---

### Task 1: Numbers from the engine

**Files:**
- Modify: `internal/metrics/rollup.go` (a new kind), the helper's metrics collection (`internal/agent`), `proto` (the sample)
- Create: `internal/agent/dbstats.go`, `internal/db/migrations/000NN_db_stats.sql` if the metrics tables need it
- Test: `internal/agent/dbstats_test.go`, `internal/metrics/metrics_test.go`, `internal/api/service_metrics_handlers_test.go`

**Interfaces:**
- Produces: `metrics.KindDatabase = "database"` with names `connections`, `max_connections`, `queries_per_s`, `size_bytes`, `cache_hit_pct` (PostgreSQL) and `keys`, `mem_used`, `mem_max`, `hit_pct`, `evicted` (Redis); the service metrics endpoint returns them for a database part as `engine: {...latest..., growthWeekBytes}`.

- [ ] **Step 1:** Failing tests against a real PostgreSQL and Redis in the test harness: `TestPostgresStats` (connections and max read; size grows after an insert; cache hit between 0 and 100), `TestRedisStats` (keys after SETs, used and max memory, evicted 0), `TestNoNumbersWhileStarting` (no sample rather than zeros), `TestGrowthThisWeek`.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement: the helper reads every minute through the database container (exec, as backups do), as the shared owner user.
- [ ] **Step 4:** Run: `go test ./internal/agent/... ./internal/metrics/ ./internal/api/`. PASS.
- [ ] **Step 5:** Commit `feat: numbers read from the database itself`.

### Task 2: Where its time goes

**Files:**
- Create: `internal/databases/statements.go`, `internal/db/migrations/000NN_statement_samples.sql`
- Modify: database creation (new databases get `shared_preload_libraries = 'pg_stat_statements'` and the extension), `internal/databases/databases.go` (action `database.statements.on`, admins and owners, one restart)
- Test: `internal/databases/statements_test.go`

**Interfaces:**
- Produces: table `statement_samples (service_id, at, queryid, query, calls, total_ms, rows)`, hourly, top 50 by total time, kept 30 days; `databases.TopStatements(ctx, q, serviceID, since time.Time, n int) ([]Statement, bool /*tracking on*/, error)` with `Statement{Query string; SharePct float64; MsPerCall float64; WholeTable bool}`; `GET …/services/{id}/statements` → `{on, statements}`.

- [ ] **Step 1:** Failing tests: `TestNewDatabaseHasStatements`; `TestTurnOnRestartsOnce` (setting saved, one restart, Activity); `TestTopByTotalTimeLast24h` (two hourly samples, difference ranks them); `TestWholeTableMarked` (a count over a 20,000-row table without an index marked; an index lookup not); `TestOffSaysOff` (Review Focus 5).
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement. "Reads the whole table" from `pg_stat_user_tables` sequential-scan growth on the statement's table over 10,000 rows (the design, 5.2).
- [ ] **Step 4:** Run: `go test ./internal/databases/`. PASS.
- [ ] **Step 5:** Commit `feat(databases): where a database's time goes`.

### Task 3: The part panel shows them

**Files:**
- Modify: the database part panel on the app's Overview (`web/src/routes/apps/`, the part detail), `web/src/api/observe.ts`
- Test: `web/src/routes/apps/database-panel.test.tsx`

**Interfaces:**
- Consumes: Task 1's `engine`, Task 2's `statements`.

- [ ] **Step 1:** Failing tests: four numbers as the drawing ("12 of 100", queries a second, size "+60 MB this week", "Answered from memory 99%"); three statements with share and ms per call and "reads the whole table"; Turn on with "Restarts the database once, for a few seconds." when off; "Its numbers show once it is running." when none; Redis panel shows keys, memory "48 of 128 MB", found when asked, pushed out today; a **Look inside** button on PostgreSQL only.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement to the drawing's dashed boxes.
- [ ] **Step 4:** Run web checks. PASS.
- [ ] **Step 5:** Commit `feat(web): a database's own numbers on its part panel`.

### Task 4: Look inside, reading

**Files:**
- Create: `internal/databases/inside.go`, the helper's query job (`internal/agent`)
- Modify: `proto` (job), database creation and a one-time step for existing databases (make `stackstead_reader`)
- Test: `internal/databases/inside_test.go`, the helper's job test

**Interfaces:**
- Produces: `GET …/services/{id}/inside/tables` → `[{name, sizeBytes, rows, estimated}]`; `POST …/services/{id}/inside/query` `{sql}` → `{columns, rows, rowCount, truncated, ms}` or `{error}`; action `database.inside.query` (records the text).

- [ ] **Step 1:** Failing tests: tables largest first with estimated rows over 1M; a SELECT answers; Review Focus 1 (each write attempt refused by the database, error returned, nothing changed); 30-second stop; 1,000-row and 5 MB caps with `truncated`; a developer refused unless `AllowDeveloperTunnel`; a viewer refused; Activity has the text and no result.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement as the Global Constraints.
- [ ] **Step 4:** Run: `go test ./internal/databases/ ./internal/agent/...`. PASS.
- [ ] **Step 5:** Commit `feat(databases): look inside, reading only`.

### Task 5: Look inside, an owner's 15 minutes of changes

**Files:**
- Create: `internal/databases/changes.go`
- Test: `internal/databases/changes_test.go`

**Interfaces:**
- Consumes: Task 4's job; `databases.RecordSnapshot` and the snapshot job.
- Produces: `POST …/inside/changes` (start: snapshot, or `{tooLarge, backupAt}` to confirm), `POST …/inside/changes/try` `{sql}` → `{rowsAffected, needsTableName}`, `POST …/inside/changes/run` `{sql, tableName?}`, `DELETE …/inside/changes` (end); actions `database.changes.start|run|end` (owners).

- [ ] **Step 1:** Failing tests: only owners; a snapshot first, recorded; over 10 GB returns `tooLarge` with last night's backup time and starts only after confirmation; try rolls back and returns the row count; a statement without `WHERE` needs the table's name; run changes the rows; the window ends at 15 minutes, on end, and when the owner's page goes away; each statement in Activity, no results.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement. Runs as the shared owner user.
- [ ] **Step 4:** Run: `go test ./internal/databases/`. PASS.
- [ ] **Step 5:** Commit `feat(databases): an owner's 15 minutes of changes`.

### Task 6: The Look inside side panel

**Files:**
- Create: `web/src/routes/apps/part/database/Inside.tsx`
- Test: `web/src/routes/apps/part/database/inside.test.tsx`

- [ ] **Step 1:** Failing tests: title "Inside Telema's PostgreSQL" and "Reading only"; tables largest first; Run shows a result table or the database's error; "Only reads. Stops after 30 seconds or 1,000 rows. Recorded in Activity."; owners see Change data with "Allow changes for 15 minutes"; while open: "Changes allowed until 14:32 · snapshot taken 14:17" and End now; the button reads "Change 12 rows" after a try; a no-WHERE statement asks for the table's name; others do not see Change data.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement to the drawing.
- [ ] **Step 4:** Run web checks. PASS.
- [ ] **Step 5:** Commit `feat(web): look inside a database`.

### Task 7: Each linked app its own user, and the proof

**Files:**
- Create: `internal/databases/users.go`, `internal/databases/username.go`, `internal/db/migrations/000NN_database_users.sql`
- Modify: `internal/databases/databases.go` (`Automatic` uses the link's user; link and unlink make and remove it), the alerts rules (proof failure)
- Test: `internal/databases/users_test.go`, `internal/databases/username_test.go`

**Interfaces:**
- Produces: table `database_users (link_id, name, sealed_password, active boolean, proved_at, proof_error)` (two rows per link at most, one active); `databases.UserName(app, part string, taken func(string) bool) string`; `databases.Prove(ctx, link) error` (helper signs in from the app's private network); alert kind `database-signin` (an outage for the app).

- [ ] **Step 1:** Failing tests: `TestUserNameRules` (a table: "My Shop"/"web" → `my_shop_web`; "café-api" → `caf__api_web`; "pg_cron"/"web" → `u_pg_cron_web` or equivalent never starting with `pg_`; "user" alone gets `_app`; 70 characters cut to 63 with a unique ending; taken → `_2`); link makes a user with the owner role's rights and objects owned by the owner role; unlink removes it; `DATABASE_URL` carries the app's user; existing links get a user at once and the URL at the next deploy (shared user still works meanwhile); Review Focus 3; proof records time; a failed proof raises `database-signin` and clears when it passes.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement as the design, 5.4.
- [ ] **Step 4:** Run: `go test ./internal/databases/ ./internal/alerts/`. PASS.
- [ ] **Step 5:** Commit `feat(databases): each linked app its own user`.

### Task 8: Change password, without cutting the app off

**Files:**
- Modify: `internal/databases/users.go`, the helper (a restart with current settings and variables, if none exists)
- Test: `internal/databases/users_test.go`

**Interfaces:**
- Produces: action `database.user.password` (admins and owners) `{linkId}`; helper job "restart with current variables" (no build, no staged changes).

- [ ] **Step 1:** Failing tests: the inactive user gets a new password and becomes active; the app's parts restart one copy at a time with the new URL; the proof passes; the old user is removed; Review Focus 2 (restart fails → app back on the old user, new one removed, words say so); staged changes are not deployed by it; each step in Activity, no password.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run: `go test ./internal/databases/ ./internal/agent/...`. PASS.
- [ ] **Step 5:** Commit `feat(databases): change a password without cutting the app off`.

### Task 9: Users on screen

**Files:**
- Modify: the database's Settings section (`web/src/routes/apps/part/settings/`), the part panel's address row
- Test: `web/src/routes/apps/part/database/users.test.tsx`

- [ ] **Step 1:** Failing tests: the panel line "Telema signs in as `telema_web`, its own user · signed in 2 minutes ago", or the error tone with the reason, or "Telema uses an address it set itself"; Settings, Users: each app's user, signed in or not, Change password (admins and owners) with its tip; progress and the failure words.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement on the settings engine.
- [ ] **Step 4:** Run web checks. PASS.
- [ ] **Step 5:** Commit `feat(web): a database's users`.

### Task 10: A major version, tried on a copy

**Files:**
- Create: `internal/databases/upgrade.go`
- Modify: `internal/databases/databases.go` (`database.upgrade` no longer refuses a major version; it starts a rehearsal)
- Test: `internal/databases/upgrade_test.go`

**Interfaces:**
- Consumes: Phase 8's restore-test mode (`backups.RunTest` and its copy).
- Produces: action `database.upgrade.rehearse` (owners) → a run with `{state, rowsMatch, queriesMatch, took, differences}`; `GET …/services/{id}/upgrade` (the latest run).

- [ ] **Step 1:** Failing tests: the newest backup restored into a hidden copy, upgraded to the new major version, every table's row count compared, the read queries compared, time taken recorded; a difference is a failed rehearsal that names it and changes nothing live; the copy removed after; no room → not started, how much is needed.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement with dump and restore (the same path the real upgrade takes).
- [ ] **Step 4:** Run: `go test ./internal/databases/ ./internal/backups/`. PASS.
- [ ] **Step 5:** Commit `feat(databases): a major version tried on a copy`.

### Task 11: The real upgrade, and going back

**Files:**
- Modify: `internal/databases/upgrade.go`, the database's Settings Version line and the app's state words (web)
- Test: `internal/databases/upgrade_test.go`, `web/src/routes/apps/part/database/upgrade.test.tsx`

**Interfaces:**
- Produces: actions `database.upgrade.run` (owners; only after a passed rehearsal for that version) and `database.upgrade.back` (owners, within 7 days); the old volume kept 7 days.

- [ ] **Step 1:** Failing tests, following the design 5.5 steps 1 to 6: snapshot (or newest backup over the limit); the parts using it stopped and the app says "Upgrading its database: back in about N minutes"; dump and restore onto a new volume; checks; switch, users made, parts started, proof run; old volume kept 7 days and removed after; Go back switches back and says writes since are lost, with the time; Review Focus 4; no room → not started. Web: the Version line's sentence, Upgrade now only after a passed rehearsal, Go back with its warning.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run Go and web checks. PASS.
- [ ] **Step 5:** Commit `feat(databases): upgrade a major version, with 7 days to go back`.

### Task 12: Guide, changelog and the acceptance list

**Files:**
- Modify: the databases guide page (`docs/site/src/content/docs/`), `CHANGELOG.md` under [Unreleased]
- Create: `docs/notes/phase-9-database/12-guide-and-changelog.md`

- [ ] **Step 1:** Guide: the numbers and where they come from; Turn on and its restart; Look inside and who may; the 15 minutes; per-app users and what moves when; Change password; the upgrade, its pause, and Go back.
- [ ] **Step 2:** CHANGELOG: Added; "Before you update": each linked app moves to its own database user at its next deploy; slow-query tracking needs Turn on (one restart) on existing databases.
- [ ] **Step 3:** Open "Phase 9 database tools: acceptance (owner, on a real server)": numbers on the panel; Turn on, then slow queries appear; Look inside a table and run a SELECT; try a DELETE in the read box (refused); allow changes and change one row; see the app's own user and Change password while the app keeps answering; rehearse an upgrade on a test database, then upgrade it and go back.
- [ ] **Step 4:** Commit `docs: database tools`.
