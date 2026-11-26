# Phase 9, piece 2: database tools

Status: approved by the owner, 2026-11-26.
Drawing: `redesign/compare-phase9-database-v1.html` (owner's verdict 2026-11-26: "proposed"). Base drawing: `redesign/v6` (`views/apps.js` partDetail; `settings.js`).
References: "What the references do for a database" in `redesign/README.md` (2026-11-10, every reference), and the five recommendations the owner approved that day ("proceed with all 5 recommendations").
Parent spec: `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md`, section 6 (Databases) and phase 9 in section 11.

## 1. Why

A database is a part of its app (v6 step 13). Today its part panel shows the container's CPU, memory and disk, and its Settings hold the version, linked apps, the tunnel and pgvector. To understand a slow app or a full database, a person must open a terminal and know psql. The references are the same: only temps reads numbers from the engine itself, and nobody offers a safe query box.

This piece lets a person see what the database is doing (numbers from PostgreSQL itself, and where its time goes), look inside it safely, and gives each linked app its own user with a password that changes in one act. Going back to any second (point-in-time restore) is the next piece.

## 2. Goals, non-goals, anti-goals

Goals:
- The database's part panel shows connections against the most allowed, queries a second, size and growth, how much is answered from memory, and the three queries that take the most time.
- **Look inside** (a side panel): tables largest first, and a query box that only reads. Owners can allow changes for 15 minutes after a snapshot.
- Each linked app signs in as its own user; Stackstead proves the link works by signing in from the app's side; **Change password** sets it in the database and the app together and puts it back if the proof fails.
- A new major version is tried on a copy first.
- Redis shows its own numbers.

Non-goals (now): point-in-time restore (next piece); users of their own for Redis (Redis keeps one password; usually one app uses it); import and export; browsing rows with filters and downloads; editing rows in a grid; a settings text box; more engines than PostgreSQL and Redis.

Anti-goals:
- A query box that can change data without the owner's 15 minutes, or that can run for ever.
- A query's result, or a password, in Activity. The query text is recorded; results never are.
- An app that loses its database because a password change went half way.
- Numbers from the container dressed up as the database's own.
- More on screen than the drawing's right-hand side.

## 3. Approaches

The drawing settled the shape: everything sits in the part panel, one side panel, and the app's Settings, with no new pages (the owner chose it over v6 alone and over v3's database pages). How each part works has one sensible way given what Stackstead has: the helper runs short jobs against the database on its server (as backups and restore tests already do), and the control server only asks and shows.

## 4. What a person sees

As drawn on the right of `compare-phase9-database-v1.html`.

### 4.1 The part panel (PostgreSQL)

- Four numbers: **Connections** "12 of 100"; **Queries a second**; **Size** with growth this week; **Answered from memory** (cache hit ratio).
- **Where its time goes, last 24 hours**: the three statements with the most total time, each with its share of time and time per call; a statement that reads a whole table is marked "reads the whole table".
- Under the address: "Telema signs in as `telema_app`, its own user · signed in 2 minutes ago" (or "could not sign in: <why>" in the error tone).
- **Look inside** beside Logs, Terminal and Restart.
- When the numbers cannot be read (the database is starting, an old helper): "Its numbers show once it is running." No zeros.
- When slow-query tracking is not on yet (see 5.2): "Where its time goes" shows **Turn on** with "Restarts the database once, for a few seconds."

### 4.2 Look inside (side panel)

- Title "Inside Telema's PostgreSQL", "Reading only".
- Tables, largest first, with size and row count (estimated, said as such for large tables).
- **Ask in SQL**: a box, **Run**, and "Only reads. Stops after 30 seconds or 1,000 rows. Recorded in Activity." The result as a table; an error in the database's own words.
- Who: admins and owners; developers too when an admin has allowed developers to reach data (the same switch as the tunnel, `AllowDeveloperTunnel`). The query box reads all data, so it follows the same rule as reaching the data from a computer. (My call, after the builder check.)
- **Change data** (owners only): "Takes a snapshot first, then allows changes for 15 minutes." While open, the panel says "Changes allowed until 14:32 · snapshot taken 14:17" with **End now**. A statement that would change every row of a table (no `WHERE`) asks for the table's name to be typed first. Each statement is tried first inside a transaction that is rolled back, the number of rows it would change is shown on the button ("Change 12 rows"), and only then run for real.

### 4.3 Settings (the database's section)

- **Users**: each linked app's own user, whether it signed in, and **Change password** (admins and owners). "Sets it in the database and the app together, and puts the old one back if the app cannot sign in."
- **Version**: unchanged, plus for a major version: "A new major version is tried on a copy first: the same rows, the same answers, and how long it took. Only then the real one, with the old data kept for 7 days."

### 4.4 Redis part panel

Keys; memory used against its limit; how often a key is found when asked; keys pushed out today. No Look inside (the Terminal tab opens redis-cli).

## 5. How it works

### 5.1 Numbers

The helper reads, every minute, from PostgreSQL's own views (`pg_stat_database`, `pg_stat_activity`, `max_connections`, database size) and Redis's `INFO`, through the existing metrics path, and keeps 30 days like other numbers. (My call: the same retention as metrics.)

### 5.2 Where its time goes

From `pg_stat_statements`, sampled every hour for its 50 statements with the most time and kept 30 days, so "last 24 hours" is the difference across a day. (My call: hourly keeps it small.) It needs `shared_preload_libraries`, which takes effect only after a restart:
- New databases get it from the start.
- Existing ones show **Turn on** (admins and owners), which sets it and restarts the database once, in a few seconds, recorded in Activity. (My call: never restart a database by surprise during an update.)
- "Reads the whole table": a statement whose plan shows a sequential scan on a table over 10,000 rows, taken from `pg_stat_user_tables` seq-scan counts against the statement's table. (Left to the builder exactly how, as long as the example in the drawing is marked and an index lookup is not.)

### 5.3 Look inside

- A helper job runs the query as a read-only user Stackstead makes in each database (`stackstead_reader`, granted `pg_read_all_data`), inside `BEGIN READ ONLY`, with `statement_timeout = 30s`, and returns at most 1,000 rows and 5 MB.
- The query text and who ran it go to Activity; the result does not.
- The 15 minutes of changes: owners only; first a snapshot (the existing "snapshots before deploys" mechanism, `internal/databases/snapshots.go`). A database over the snapshot limit (10 GB) says "Too large for a snapshot (12 GB). Going back would use last night's backup, from 02:00." and the owner may go on or stop. (My call.) Then then a session window during which statements run as the database's owner user, each tried in a rolled-back transaction first. The window ends at 15 minutes, on **End now**, or if the owner leaves the page. Activity records the snapshot, each statement, and the end.

### 5.4 Each app its own user

- **The user's name** is `<app>_<part>`, made safe: lower case; anything not a letter, digit or `_` becomes `_`; it must start with a letter (else `u_` in front); at most 63 characters (cut, keeping a short unique ending). It never starts with `pg_` and is never `public`, `postgres`, `app`, a name starting with `stackstead_`, or a word PostgreSQL reserves (`user`, `select`, `order` and the rest of its reserved list); any of those gets `_app` added. If the name is taken in that database, `_2`, `_3` and so on. (My call, from PostgreSQL's own rules; the same idea as reserved names in addresses.)
- Linking an app makes a user for it (that name), with a made password sealed like the others, granted the same rights as the database's owner user and set to create objects as that owner, so tables stay owned by one role. `DATABASE_URL` for that app carries its own user.
- Unlinking removes that user.
- Existing links move to their own user automatically: the user is made at once, and the app gets the new `DATABASE_URL` at its next deploy; until then the shared user keeps working. (My call: no app restarts during the update itself.) The shared owner user keeps signing in: Stackstead's own work uses it (backups, snapshots, restores, restore tests, the health check, the tunnel, the 15 minutes of changes). Only apps stop using it.
- Only links whose address Stackstead fills in move. An app that typed its own `DATABASE_URL` (common after moving from Dokploy) is left alone, and the panel says "Telema uses an address it set itself".
- **The proof**: after a link, a password change, and once an hour, the helper signs in with the app's user from the app's own private network and records the result and time. A failure is shown on the panel and raises an alert (an outage for the app: it cannot reach its database).
- **Change password**, with no moment where the app cannot connect: each app link has two users that take turns (`telema_web` and `telema_web_b`). Make the other one with a new password; point the app's variable at it; restart the app's parts with their current settings and variables (a restart, not a deploy: no build, no staged changes; a new helper job if none exists) one copy at a time; prove the sign-in; then remove the old user. On failure, the app goes back to the old user, which was never touched, and the new one is removed. Each step in Activity. (My call, after the builder check.)

### 5.5 A major version, tried on a copy first

When an owner chooses a new major version: restore the newest backup into a hidden copy (the restore-test mode from Phase 8), upgrade the copy, compare row counts of every table and run a few read queries on both, and report the time taken. Only if they match does **Upgrade now** become available; the real upgrade keeps the old data for 7 days. A failed rehearsal says what differed and changes nothing.

**The real upgrade** (owner, 2026-11-26: build it in this piece; owners only):
1. A snapshot of the live database (or, over the snapshot limit, the newest backup, said as such).
2. The app's parts that use this database are stopped, so nothing writes during the move. The panel and the app say "Upgrading its database: back in about N minutes" (N from the rehearsal's time).
3. A dump of the old version is restored into a new database of the new version, on a new volume (dump and restore: the same path the rehearsal took, so the rehearsal's result predicts this one).
4. The same checks as the rehearsal: row counts of every table, the read queries.
5. The database part switches to the new volume and version; each app user (5.4) is made in it; the app's parts start; the sign-in proof runs.
6. The old volume is kept for 7 days. **Go back** (owners, within 7 days) stops the app's parts, switches back to the old volume and version, and starts them: anything written since the upgrade is lost, and the button says so with the time of the upgrade.
- If any step fails, it stops there, switches back to the untouched old volume, starts the app, and says which step failed. Each step is in Activity.
- Free disk is checked first (the database's size plus 20%), as restore tests do; without room it does not start and says how much is needed.

## 6. Constraints

- Every change goes through an action (Activity). Query results and passwords are never in Activity.
- Helpers do the work on servers; nothing opens a port; the tunnel is unchanged.
- The settings engine for setting lines; the side panel pattern Stackstead already uses; no new pages, no redirects.
- Tests: Go unit and integration tests against a real PostgreSQL and Redis in CI; vitest for the web.

## 7. Decided by the owner

- 2026-11-26, after the builder check: the real major upgrade is built in this piece (5.5), not only the rehearsal.

- 2026-11-26: the proposed version (`compare-phase9-database-v1.html`).
- 2026-11-10: the five recommendations: each linked app its own user; a sign-in proof from the app's side; a major upgrade rehearsed on a copy; the query box only reads, with 15 minutes of changes for an owner after a named moment; "name this moment" as an action of its own (that action belongs to the point-in-time piece; here the snapshot before changes stands in).
- Earlier: a database is a part of its app (v6 step 13); less on screen.

## 8. Settled after the builder check (2026-11-26)

A reviewer read this as a builder would and asked eight questions. One was the owner's (the real major upgrade: build it now). The other seven were the local session's calls, written above: the shared owner user keeps signing in for Stackstead's own work (5.4); only links Stackstead fills in move to their own users (5.4); Change password takes turns between two users so the app never loses its connection, and uses a restart, not a deploy (5.4); Look inside follows the tunnel's developer switch (4.2); a database over the snapshot limit asks before changes with last night's backup named (5.3); Redis keeps one password (non-goals); and "last 24 hours" comes from hourly samples (5.2). Also: user names follow PostgreSQL's rules and avoid its reserved words (5.4).

## 9. Left to the builder

- The exact queries for each number, and how "reads the whole table" is judged, within 5.2.
- The side panel's components.
- How row counts are estimated for large tables.
- The order of steps inside Change password, as long as the failure path puts both places back.
