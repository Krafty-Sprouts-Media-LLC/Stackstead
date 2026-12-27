# 0015: Managed ClickHouse (#715)

Date: 2026-12-03. Status: approved for 1.8.0 by the owner (2026-12-04); not built then. Built in 2.4.0 (2026-12-21, owner's goal), with the corrections in "Checked on the real image" below.

## The question

Analytics and event apps keep their data in ClickHouse: Plausible, Umami, PostHog, OpenPanel, Rybbit and Countlytics all do. Today Stackstead manages PostgreSQL, Redis and Valkey only, so ClickHouse runs as an ordinary app part. The importer recognises the image and still turns it into one (`internal/api/app_map_handlers.go`, `internal/apps/read.go`). Run as an app part, ClickHouse gets:

- file-copy backups that may not restore (#599);
- no version path;
- no memory guard, so it takes most of a small server and is killed;
- no numbers.

Should ClickHouse become a fourth managed database engine, and what does "managed" mean for it?

## Decision

Yes. ClickHouse becomes a database part like PostgreSQL's. Each item below follows a choice PostgreSQL already made. Where ClickHouse differs, the reason is given.

### 1. Engine, image and versions

- **Engine name.** The engine is `clickhouse`, in the same `settings.database.engine` field the other engines use. No migration is needed: nothing in the schema constrains the engine (checked: `00005_projects_services.sql` only checks `kind`).
- **Image.** The image is `clickhouse/clickhouse-server`, pinned to a full tag (for example `26.8.49.6`) like every database part. It is never `latest`.
- **Long-term support lines only.** ClickHouse ships a minor release every month, and only the March and August ones are long-term support, kept for a year. Stackstead offers the supported LTS lines (today 26.3 and 26.8) and defaults to the newest.
  - `proto` gets `ClickHouseVersions` and `ClickHouseVersion(tag)`, as Valkey has.
  - `dbupdates` learns ClickHouse's four-part tags (`26.8.49.6`). A patch inside a line is a minor update. The next LTS line is a major one.
- **Ports.** HTTP is 8123 and native is 9000. Both stay on the environment's private network, under the part's name. Neither is ever published on the server. This is the same rule as every database part (`deploys/desired.go`).

### 2. Configuration Stackstead writes

Two files are mounted read-only, written the way Redis's `stackstead.conf` is (`redisConfig` in `internal/databases/databases.go`). Neither carries a password in the environment or in a command line:

- **`config.d/stackstead.xml`**:
  - `max_server_memory_usage_to_ram_ratio` is `0.8`. ClickHouse reads its cgroup's limit, so the ratio is of the part's memory limit, not of the server.
  - Smaller caches for small parts: `mark_cache_size` and `uncompressed_cache_size` scale with the limit.
  - System log tables that help find a fault (`query_log`, `query_thread_log`, `query_views_log`, `part_log`, `processors_profile_log`, `error_log`, `session_log`) get a 7-day TTL, so the database's own logs never fill the disk. This is the classic slow ClickHouse failure.
  - The heavy ones are off since 3.3.4 (#2509): `metric_log`, `asynchronous_metric_log`, `trace_log`, `text_log` and `query_metric_log`. A TTL limits their disk, not the memory of merging them, and on a live database with a 2 to 4 GB limit that was 1.21 GiB for `metric_log` alone, so an app's questions were refused. ClickHouse's own guide says to turn the first four off under 16 GB. The fifth is ours: measured on 26.8.78 at 2 GB, `metric_log` has 2,124 columns and `query_metric_log` 1,566, and merging 6 MB of each took 203 MiB and 410 MiB. A database from before is changed only when an admin chooses it (`database.clickhouse.logs_off`): it restarts once, after a backup, and the old tables, which ClickHouse keeps on merging, are deleted only when that is ticked.
  - A backups disk (section 4).
  - Its own server log is capped in size.
- **`users.d/stackstead.xml`**:
  - Defines the part's owner user, `stackstead`, with a SHA-256 hash of its password and SQL access management turned on.
  - Makes `default` unusable: no password, no network, no grants.
  - The hash, not the password, sits in the file, which is held as a secret value like Postgres's password file.
  - The variables cleaner learns to find this password, as it finds Redis's (`variables/cleaner.go`).

**A memory limit is required.** The add-a-database form starts at 1 GB, the floor `apps/compose.go` already applies to ClickHouse (#803), and refuses less. A part with no limit is never started.

### 3. A database and a user for each linked app

As PostgreSQL does (`databases/users.go`), each app linked to a ClickHouse part gets its own database and user:

- `CREATE DATABASE app_<name>`
- `CREATE USER app_<name> IDENTIFIED WITH sha256_password`
- `GRANT ALL ON app_<name>.* TO app_<name>`

These are run by the helper through `clickhouse-client` inside the part, with the owner's password read from the mounted file.

The app is given these automatic variables (base name `CLICKHOUSE`, with a second part suffixed `_<NAME>` as for `DATABASE_URL`):

- `CLICKHOUSE_URL=http://app_<name>:<password>@<part>:8123/?database=app_<name>`, with the password URL-encoded (as `DATABASE_URL`'s is), so any character in it is safe. The database is in the `database` query parameter, which is the form ClickHouse's HTTP interface reads; it does not read a database from the path. An app whose own variable wants the database in the path (some drivers parse it that way) gets that form from the importer step (section 7), under the app's own variable name.
- `CLICKHOUSE_USER`
- `CLICKHOUSE_PASSWORD`
- `CLICKHOUSE_DATABASE`

These are Stackstead's own names. Each analytics app reads its own names (one wants a URL, another a host, a user and a password apart), and which app reads which is settled per app in the importer step (section 7), not here. Until then a linked app gets the four above and the person maps them in Variables.

The users live in ClickHouse's own access storage, inside the part's volume. Stackstead keeps the list (which app, which database, which user) as it does for PostgreSQL. After any restore it runs the list again, so a restored part never depends on whether a backup carried the users (section 4).

Changing a password uses the same two-user swap PostgreSQL uses (`password.go`): the app moves to the partner user before the old one changes.

### 4. Backups that restore

PostgreSQL is backed up with `pg_dump` piped into restic. ClickHouse has no dump of a whole server worth trusting. Copying the volume's files while it runs is what #599 warns against. The design uses ClickHouse's own `BACKUP`:

1. **Check space.** The helper checks there is room on the part's volume for a copy of the data (`system.parts`, active bytes). If there isn't, the backup fails before it starts. The message says how much is needed and what is not lost: the last good backup stays.
2. **Back up.** It runs `BACKUP ALL EXCEPT DATABASES system, INFORMATION_SCHEMA, information_schema TO Disk('stackstead_backups', '<id>')`.
   - The disk is a folder in a second volume that Stackstead owns (`db-<name>-backups`), allowed in `config.d`.
   - The folder is owned by uid 101, the `clickhouse` user the image runs as, so the server can write there.
   - This volume is left out of the part's volume backups: what is in it is sent to restic in step 4, and a copy of a half-written backup would be worth nothing.
   - A backup that was interrupted (the helper or the server restarted) leaves its folder behind. The next run deletes every folder there before it starts, so a lost run never fills the disk.
   - ClickHouse takes each table as one consistent set of parts. Tables are not consistent with each other at one moment: an insert landing during the backup may be in one table and not another. Analytics apps write events, not linked records, so this is fine. The restore page says it.
3. **Count.** The counts come from the backup itself, not from the running tables, which go on taking inserts and merging while the backup runs. In each table's folder in the backup, every part carries a `count.txt` with its rows; the helper sums them per table and counts the tables. The counts are saved with the backup, where PostgreSQL saves its table count. A table that is not MergeTree has no parts and no `count.txt`: it is listed as present, its rows not counted. The analytics apps keep their events in MergeTree tables.
4. **Send to restic.** The folder goes to restic like a volume backup, through the same repository and keys. It is then deleted, whatever the result.

**Restore.** Restore always goes into a fresh part or a copy, never over a running one:

1. The new part starts with no data.
2. `restic restore` fills its backups folder.
3. The helper runs `RESTORE ALL FROM Disk('stackstead_backups', '<id>')`, then the users from section 3.

**The restore test** (the scheduled one in `backups/tests.go`) checks rows, not files:

1. **Room first.** It needs 1 GB of free memory (the throwaway part's memory floor) and free disk of at least twice the backup's size (the backup's folder plus the restored tables). If either is short, the test is skipped with that reason, and the existing test-skipped alert says so. It is never run on a server that would run out.
2. **Merges stopped before the restore.** The throwaway part starts empty, and the helper runs `SYSTEM STOP MERGES` and `SYSTEM STOP TTL MERGES` on it before `RESTORE`. A merge that ran during or after the restore could drop rows: a ReplacingMergeTree or CollapsingMergeTree table folds rows, and a TTL merge deletes old ones. Either would fail the test falsely.
   - ClickHouse does not document whether a server-wide stop also covers tables that `RESTORE` creates afterwards. The first PR tests this on the pinned LTS lines.
   - If it does not, the restore is done in two steps: `RESTORE … SETTINGS structure_only = true` creates the empty tables, `SYSTEM STOP MERGES` and `SYSTEM STOP TTL MERGES` run on each of them, then `RESTORE … SETTINGS allow_non_empty_tables = true` loads the data.
3. **Restore** into the throwaway part.
4. **Count** every table's rows as `sum(rows)` over its active parts in `system.parts`, not `count()`. Compare with the counts saved at backup time. The test passes only if every table is there with the same number of rows.

This is the issue's "row counts, not file counts".

**Point in time.** Not offered. ClickHouse has no write-ahead log to replay. The dashboard shows only the backups list for it, not the point-in-time picker.

### 5. Numbers, terminal and danger checks

- **Numbers.** These come from the helper's database reading (`agent/dbstats.go`). The part is recognised by its command and mounted config, as Redis is, not by its image name. The figures:
  - queries a second, from `system.events`;
  - connections, from `system.metrics`;
  - size on disk, from active `system.parts`;
  - memory used and its limit;
  - a new figure, `parts`: the most active parts in any one partition. Too many parts is how ClickHouse refuses inserts, so the usual-levels rules can warn before that.

  `metrics.Names[KindDatabase]` gains `parts`. "Look inside" and statements stay PostgreSQL only at first. The tab says to use the Terminal, as Redis's does.
- **Terminal.** The client is `clickhouse-client` (`TermClickHouse`), signed in as the owner from the mounted file.
- **Danger checks.** `danger` learns `clickhouse-client -q/--query`. It reuses the SQL checks and adds ClickHouse's own destructive statements: `DROP`, `TRUNCATE`, `ALTER … DELETE`, `ALTER … DROP PARTITION`, `DETACH` and `SYSTEM DROP`.

### 6. Version changes

- **A patch inside a line** (26.8.40 to 26.8.49) is a minor update, through the existing minor-update path. ClickHouse keeps its data format inside a line.
- **The next LTS line** is a major move.
  - ClickHouse upgrades its data in place, and cannot go back to an older version afterwards.
  - So a major move always takes a backup first, and states that going back means restoring that backup.
  - It moves one LTS line at a time.
  - PostgreSQL's rehearsal on a copy (`upgrade.go`) is the model. A rehearsal restores the latest backup into a copy, upgrades the copy and compares row counts before the real part moves.
- This comes last (see "Order of work"). Until then the dashboard offers patch updates only, and a part on a line that has gone out of support says so.

### 7. The importer and adding a part

- **Importer.** A ClickHouse image found in a Compose file or a repository is offered as **Managed database**, as PostgreSQL's is (`compose/plan.go`, `apps/compose.go`, `apps/read.go`). The app's `CLICKHOUSE_*` variables are filled from section 3 when it sets none of its own. Moving data from an existing self-run ClickHouse into the managed part is a later step: `BACKUP` on the old one, then the restore above. Until then the importer says the new part starts empty.
- **Adding a part.** The add-a-database form gains ClickHouse with its LTS lines, placed by the V7 rules (#1039) with nothing redrawn.
- **Dashboard tabs by engine.** The part panel chooses its tabs by engine, not by role. Today a non-cache database gets PostgreSQL's Users, Going back and Inside tabs (`part-panel.tsx`), which a ClickHouse part must not show.

## What it assumes, is it true, what happens when it fails

- **ClickHouse honours the container's memory limit through the ratio.** True for current releases, which read the cgroup. An integration test starts a real part with a 1 GB limit and checks `max_server_memory_usage` is at most 0.8 GB. If a release stopped honouring it, the part would be killed at its limit, and the existing out-of-memory alert names it.
- **`BACKUP … TO Disk` and `RESTORE` work on the pinned LTS lines.** They do. The restore test proves it on every scheduled run, for every part.
- **Docker Hub serves the pinned tag.** A pull that fails leaves the part on its current version (the existing deploy rule). A new part says the image could not be fetched.
- **The volume has room for the backup copy.** Checked first (section 4). If there is no room, the backup fails with a message and the last good one stays.
- **Each part in a backup carries its row count in `count.txt`.** True for MergeTree parts, which is what `BACKUP` copies. If a part had none, the backup's count for that table is marked unknown and the restore test fails it with that reason rather than passing it.
- **The server has room for the restore test: 1 GB of free memory, and free disk of twice the backup's size.** Checked before each run. If not, the test is skipped with the reason and the test-skipped alert fires; the backups themselves go on.
- **Merges stay stopped on the throwaway part for the tables `RESTORE` creates.** Not documented. The first PR's test settles it, and if it does not hold, the two-step restore in section 4 is used.
- **Access entities might not be in a backup.** The design does not depend on it: the users are re-created from Stackstead's list after every restore.

## Order of work (one PR each, into release/1.8.0)

1. **Engine and part.** Covers sections 1, 2, 3 and 5's terminal and danger checks.
   - `proto`, `databases.plan`, the config files and the memory floor.
   - Automatic variables and per-app users.
   - Terminal and danger.
   - Tests: create, link, connect as the app's user and see only its own database. A real-container test of the memory cap.
2. **Backups and restore.** Section 4. Tests: back up, restore into a copy and compare every table's row count; and a failed space check.
3. **Numbers and minor updates.** Section 5's numbers and section 6's patch updates.
4. **Importer and dashboard.** Section 7.
5. **Major version moves.** Section 6, with the rehearsal.

Steps 1 and 2 are the ones that make it "managed". Without 2, a ClickHouse part would be no safer than today's app part. So 1 and 2 merge together, or not at all.

## Not chosen

- **`clickhouse-backup` (Altinity's tool).** It is good, but it is a second program with its own configuration and versions on every server. `BACKUP` is built in and is what ClickHouse documents.
- **`FREEZE` and copying the frozen parts.** It is per table, has no restore of its own, and needs file-level work the helper would have to get right for every table engine.
- **`SELECT … FORMAT Native` per table.** It loses table engines, settings and materialised views.
- **One user for every app.** One app could read another's events. PostgreSQL already gives each app its own.

## Checked on the real image (2026-12-21, `clickhouse/clickhouse-server:26.8.72.6`)

Before 2.4.0 was built, each assumption above was tried on the real image:

- **Memory ratio.** With a 1 GB container limit and `max_server_memory_usage_to_ram_ratio` 0.8 in `config.d`, the server set `max_server_memory_usage` to 819 MiB ("1.00 GiB available memory * 0.80"). Holds.
- **Users.** A `users.d` file that removes `default` and defines `stackstead` with `password_sha256_hex` and `access_management`: `default` is refused, `stackstead` signs in, and an app user made with `CREATE USER … IDENTIFIED WITH sha256_password` and `GRANT ALL ON app_x.*` sees only its own database. Holds.
- **`BACKUP` deduplicates files.** A backup stores a file once when two parts hold the same bytes: three parts of 1,000 rows each kept one `count.txt` on disk, and the other two only as entries in the backup's `.backup` index (`<data_file>` names the file holding the bytes). **Correction to section 4 step 3:** the counts are read through the `.backup` index (every `data/<db>/<table>/<part>/count.txt` entry, its bytes from `data_file` when set), not by summing the `count.txt` files on disk, which undercounts.
- **Merges after `RESTORE`.** `SYSTEM STOP MERGES` server-wide, then `RESTORE`: the restored ReplacingMergeTree table's three parts were merged at once into one (3,000 rows became 1,000). A server-wide stop does not cover tables `RESTORE` creates. **So the two-step restore in section 4 is the one used:** `RESTORE … SETTINGS structure_only = true`, `SYSTEM STOP MERGES` and `SYSTEM STOP TTL MERGES`, then `RESTORE … SETTINGS allow_non_empty_tables = true`, which kept 3 parts and 3,000 rows.
- **Where the backup is written.** The stock config allows `BACKUP … TO File(…)` in `backups` under the data folder, with no `Disk` to declare. **Change to section 4 step 2:** the managed part backs up with `File('stackstead-<id>')` into its data volume's `backups` folder, as ClickHouse run as an app does since 2.3.1 (#2061), instead of a second volume and a `stackstead_backups` disk. The folder is sent to restic and removed, as planned; the space check is of the data volume. Fewer moving parts, the same consistency. The backups folder is made by ClickHouse itself: one made by root in the container cannot be written by the server (found in 2.3.1).
- **Merges start again after a restore.** `SYSTEM STOP MERGES` lasts until the server restarts. The restore starts merges again once its rows are counted, whatever happened, or the restored database would gather parts until it refuses inserts. The real-image test checks that `OPTIMIZE … FINAL` merges a restored table afterwards.
- **Names in the backup are escaped.** The backup's file names are written as ClickHouse writes file names: every byte except letters, digits and `_` becomes `%XX`. The counts read them back to the real names before comparing them with the restored copy.
- **Materialized views.** A backup holds a view's rows under the view's own name; the live server keeps them in `.inner_id.<the view's uuid>`. The restored copy's count gives the inner table's rows to the view, so both sides compare the same thing.
- **Empty tables, views and Memory tables.** An empty table or a plain view has no data in a backup: it counts 0 rows. A Memory table has data but no counts, and `RESTORE` did not load its rows (a Memory table loses them at every restart anyway). The restore test requires it to be there and does not compare its rows.
