# 0020: Managed MariaDB and MySQL (#96)

Date: 2026-12-06. Issue: #96. Status: design, waiting for the owner's review (revision 1). Nothing is built until the owner approves it. Built in 1.9.0, into `release/1.9.0`, in the PRs listed under "Order of work".

## The question

Today Stackstead manages PostgreSQL, Redis and Valkey. A MariaDB or MySQL service runs as an ordinary app part:

- Its backup is a copy of its files. #1428 makes that copy restore, but it is still not a dump.
- It has no per-app user, no links and no version path.
- The Compose importer says "imported as an app; managed MariaDB comes later" (`compose/plan.go`).
- The Dokploy importer grades it "Data needs a step" (`importer/mapping.go`).

StacksteadPress (WordPress stacks, stacksteadpress#1) works around this with its own `mariadb-dump` part and a one-copy setting, and waits for this work.

Should MariaDB and MySQL be databases Stackstead runs, as it runs PostgreSQL? And what does "managed" mean for them?

## Decision

Yes. They become two engines, `mariadb` and `mysql`, in the same `settings.database.engine` field. Nothing in the schema constrains the engine, so no migration is needed for the engine itself.

The two share one code path, called "MySQL-like" below, as Redis and Valkey share `RedisLike`. They differ only in:

- the image;
- the client names (`mariadb`/`mariadb-dump` against `mysql`/`mysqldump`);
- the version lines;
- the collation (section 6).

Every choice below copies what PostgreSQL already does, unless the text says why not.

### 1. Versions and pinning

**MariaDB LTS lines.** Stackstead offers the lines MariaDB still maintains, and a new part gets the newest:

| Line | Supported until |
|---|---|
| 12.3 | June 2029 |
| 11.8 | June 2028 |
| 11.4 | 2029 |
| 10.11 | February 2028 |

10.6 ended in July 2026 and is not offered. The rolling releases (13.x) are not LTS and are not offered. 10.11 and 11.4 stay because imports bring them; a new part never gets them by default.

**MySQL 8.x.** Stackstead offers the 8.4 LTS line only, as the brief says. 8.0 ended in April 2026. 9.7 LTS is out (Question 1).

**Images and pinning.**
- The images are `mariadb:<line>` and `mysql:<line>`, for example `mariadb:12.3` and `mysql:8.4`. These are Docker's official images.
- Pinning works as for every database part (#734). At deploy, the line's moving tag is pinned to its digest (`deploys/engine.go`). The update check offers a newer digest, or a newer patch, inside the line (section 5).
- `proto` gets `MariaDBVersions`, `MySQLVersions` and `MySQLLike(engine)`, beside `ValkeyVersions` and `RedisLike`.
- The engine's versions live in `databases.go`, beside `postgresVersions`.

**Port.** 3306, on the environment's private network under the part's name, and never published on the server. This is the rule for every database part. The developer tunnel (`AllowDeveloperTunnel`) works as for PostgreSQL, on 3306. StacksteadPress's guide points at it.

### 2. Backups that restore

**The dump.** It is streamed from the running part into restic, exactly as `pg_dump` is (`agent/backup.go`, `backupDatabase`). The command is:

`mariadb-dump --defaults-extra-file=<owner file> --single-transaction --routines --events --triggers --hex-blob --databases <every database but the system ones>`

MySQL runs the same command as `mysqldump`, and adds `--set-gtid-purged=OFF`.

- **Which databases.** The system databases (`mysql`, `sys`, `information_schema`, `performance_schema`) are left out. Users are not in the dump. They are made again from Stackstead's own list after every restore (section 3), as ClickHouse's design does.
- **No lock.** `--single-transaction` reads every InnoDB table at one moment, and the dump takes no global lock, so the apps keep writing.
  - A table that is not InnoDB (MyISAM or Aria) is not part of that moment.
  - The dump counts such tables. The backup's line says, for example, "2 tables are not transactional, so they may be a moment apart".
  - WordPress, Laravel and the common apps use InnoDB only.
- **Saved as** `database.sql`, in the existing repository, under the existing keys and schedule.
- **What a backup records.** As the dump streams to restic, the helper reads it and counts, per database, the `CREATE TABLE`, `VIEW`, `PROCEDURE`, `FUNCTION`, `TRIGGER` and `EVENT` statements. These counts are saved where PostgreSQL saves its table count (`BackupSaved.Tables`, plus `Objects` per kind). They come from the backup itself, not from the live server, so writes during the dump never make them disagree.

**Restore.** A restore always goes into a fresh hidden copy, never over the running part. This is the existing `restore_of` machine (`backups/restore.go`).
- The copy starts empty, on the same line as the backup or a newer one, never an older one.
- `restic dump database.sql | mariadb` runs inside it, as the owner.
- Then the users from section 3 are made, and the copy takes the part's place as every restore does.

**The restore test** is the scheduled one in `backups/tests.go`. It checks what was restored, not files:
1. **Room first.** It needs the part's memory floor free, and free disk of at least three times the dump's size (the dump, then the tables and their indexes). Without it the test is skipped with the reason, as today.
2. Restore the newest backup into a throwaway copy.
3. Read `information_schema` in the copy: tables, views, routines, triggers and events per database. Compare with the counts saved at backup time.
4. Run `SELECT COUNT(*)` on every table, so each one is read end to end.
5. It passes only if every count matches and every table reads.

This is the same proof PostgreSQL's test gives (tables), plus each table being read.

**Point in time (binlog).** Out for 1.9.0. The parts run with the binary log off, which also saves disk. The backups page shows the backups list only for these engines, with no point-in-time picker. The page text says "Going back to any second is offered for PostgreSQL only". Nothing about binlogs is drawn.

**What #1428 touches.** Nothing of this changes the volume copy path for app parts (`case "volumes"` and `liveDB*` in `agent/backup.go`), which the main session is fixing. A managed part is backed up only by dump (`scheduler.go` already gives a database part only the `database` part).

### 3. Users and links

**The owner.**
- The part's root password is a secret value, mounted as a file. The image reads it through `MARIADB_ROOT_PASSWORD_FILE` or `MYSQL_ROOT_PASSWORD_FILE`.
- Root is limited to the container itself: `MARIADB_ROOT_HOST=127.0.0.1` (MySQL: `MYSQL_ROOT_HOST`). The images also make `root@localhost` for the socket. Root can never sign in from the network, so it is never given to an app.
- The helper, the terminal and the health check sign in as root with `--defaults-extra-file`, pointing at a mounted `[client]` file. The password is never in an argument or in the environment of a process.

**One user and one database per linked app.** This works as PostgreSQL's does (`databases/users.go`, `username.go`):
- `CREATE DATABASE <app>` with the part's character set and collation (section 6).
- `CREATE USER '<app>'@'%' IDENTIFIED BY …`
- `GRANT ALL ON <app>.* TO '<app>'@'%'`, so no app can see another's data.
- The hourly proof signs in as the app from a short-lived copy of the image on the app's network, and so does the sign-in alert. The existing loop learns the engine; its SQL now filters `engine = 'postgres'` (`users.go:141`, `:334`).
- MySQL 8.4 makes users with `caching_sha2_password`, its default. PHP's mysqlnd (PHP 7.4 and later), WordPress, Laravel and the common drivers sign in with it. MariaDB uses its own default.

**Password changes.** The same two-user swap as PostgreSQL (`password.go`): the app moves to the partner user (`<app>_b`, with the same grants) before the old user's password changes.

**Automatic variables.** The base name is `DATABASE_URL`, as for PostgreSQL. A second linked part gets the `_<NAME>` suffix, as today.
- `DATABASE_URL=mysql://<user>:<password>@<part>:3306/<database>`, for both engines, with the password URL-encoded. MariaDB's drivers read the `mysql://` form too.
- `MYSQL_HOST`, `MYSQL_PORT`, `MYSQL_USER`, `MYSQL_PASSWORD`, `MYSQL_DATABASE`: Stackstead's own split names, given to every linked app.
- **WordPress names** (`WORDPRESS_DB_HOST` as `<part>:3306`, `WORDPRESS_DB_USER`, `WORDPRESS_DB_PASSWORD`, `WORDPRESS_DB_NAME`) are given when the app's image is `wordpress`, or the app already names one of them.
- **Laravel names** (`DB_CONNECTION=mysql` or `mariadb`, `DB_HOST`, `DB_PORT`, `DB_DATABASE`, `DB_USERNAME`, `DB_PASSWORD`) are given when the app sets `DB_CONNECTION` to `mysql` or `mariadb`, or already names `DB_HOST`.
- If an app sets any name of a family itself, Stackstead fills none of that family. This is the rule mail already follows. The WordPress and Laravel families come only from the first linked MySQL-like part.
- The importer's alias table (`apps/read.go`, `dbAlias`) learns `MYSQL_URL` and `MARIADB_URL` as names of `DATABASE_URL`.

**Terminal.**
- The client is `mariadb` or `mysql` (`TermMySQL`), signed in as root from the mounted file. It opens in the app's database when one is chosen.
- The danger checks (`danger`) learn `mariadb -e/--execute` and `mysql -e`, and MySQL's backtick quoting. They reuse the SQL checks: `DROP`, `TRUNCATE`, and `DELETE`/`UPDATE` with no `WHERE`. They add `DROP USER` and `ALTER USER` against the users Stackstead keeps.

**Database changes** (the owner's 15 minutes, `changes.go`):
- Changes run as a `stackstead_changer` user. It may `SELECT`, `INSERT`, `UPDATE` and `DELETE` on the app databases and nothing else, and it signs in only from the container.
- Each statement is first run inside a transaction that is rolled back, which gives the rows it would change. Then it runs for real, as for PostgreSQL.
- Two differences, both because MySQL commits a schema change on its own and a non-InnoDB table cannot roll back:
  - Schema statements (`ALTER`, `CREATE`, `DROP`, `RENAME`) are refused in Database changes; they are for the terminal.
  - A statement on a table that is not InnoDB is refused.
- "A snapshot first" is a fresh backup (a dump, section 2), since these engines have no PostgreSQL snapshot. A part over the snapshot limit asks first and names the newest backup, as today.

**PostgreSQL only, and not shown for these engines:** Look inside, Statements, pre-release snapshots, Going back to a second, and Give objects. The part panel picks its tabs by engine (section 7), so none of them appears.

### 4. Memory and CPU, Stop and Start, Protect

**Memory and CPU.** The same `database.size` action. Stackstead writes `conf.d/stackstead.cnf`, mounted read-only, from the part's memory limit:
- `innodb_buffer_pool_size` is half the limit;
- `max_connections` is scaled, starting at 100 at 512 MB;
- on MySQL under 1 GB, `performance_schema=OFF`, since it alone takes a few hundred MB;
- `skip-log-bin`, since binlogs are not used (section 2), and `character-set-server`/`collation-server` (section 6).

A size change rewrites the file and restarts the part, as Redis's `maxmemory` does. The memory floor is 256 MB for MariaDB and 512 MB for MySQL. A new part starts at 512 MB and 1 GB respectively.

**Stop and Start.** The existing `settings.paused` (`dbcontrol.go`), with no change.

**Protect.** No change: it does not depend on the engine. A new part starts protected.

**Health.** The part is ready when the client signs in as root over TCP to `127.0.0.1` and runs `SELECT 1`. Both images first run a temporary server with networking off. Over TCP, the check cannot pass during that first-start step, or during MariaDB's upgrade step. A socket check (`mariadb-admin ping`) would pass early.

### 5. Version changes

**A patch inside a line** (12.3.1 to 12.3.2) is a minor update, through the existing minor-update path. `dbupdates` learns the engines' repositories (`mariadb`, `mysql`) and their three-part tags.

**A newer MariaDB LTS line** is a major move:
- Upward only. Going down is refused and says why: MariaDB does not read data files from a newer version.
- It is rehearsed first, as PostgreSQL's is (`upgrade.go`):
  1. the newest backup is restored into a hidden copy on the new line;
  2. it is compared with the restore test's checks;
  3. only then does the real part move.
- The real move takes a fresh backup, then starts the new image with `MARIADB_AUTO_UPGRADE=1`. The entrypoint runs `mariadb-upgrade`, and saves the system tables first.
- "Going back" is restoring that backup, and the page says so. The 7-day go-back of PostgreSQL's in-place copy does not apply.
- Skipping lines (10.11 to 12.3) is allowed, because MariaDB supports it. The rehearsal proves it on the part's own data.

**MySQL.** It offers only 8.4 in 1.9.0, so it has no major move yet. If 9.7 is added (Question 1), MySQL moves only LTS to LTS, one at a time, with the same rehearsal. MySQL upgrades its data itself on start.

**MariaDB to MySQL, or back,** is refused. They are not the same database. The way is a dump and a restore into a new part, which the terminal can do.

### 6. Outside systems: what each image does, and what can go wrong

**First start (both images).** It runs only when the data folder is empty.
- The entrypoint makes the system tables, sets root's password from the file, and makes `root@<ROOT_HOST>`.
- Stackstead passes no `MARIADB_DATABASE`/`MARIADB_USER`: the users are made by the helper (section 3), so there is one way to make them.
- A data folder that is not empty is used as it is. The password file is then ignored, which matters for imports (section 7).
- The images run as uid 999 (`mysql`), and the volume is owned by it.

**Crash during a dump.**
- `--single-transaction` holds only a read view. If the dump, the helper or the connection dies, the server ends the transaction; nothing stays locked and nothing is written.
- restic saves a snapshot only when its input ends whole, so no half backup is kept. The run is marked failed, and the next one starts fresh.
- A schema change (`ALTER TABLE`) on a table the dump is reading waits until the dump has read it. The backup's log says so if it waits more than a minute.

**Crash of the part during a write.** InnoDB recovers on the next start, as it always does. The health check waits for it, because recovery runs before networking.

**Character set and collation.** Every part runs `utf8mb4`.
- MariaDB 10.11 still defaults to `latin1`, and 11.6 and later changed the default collation to `utf8mb4_uca1400_ai_ci`. So Stackstead writes `collation-server=utf8mb4_unicode_ci` on every MariaDB line. Data moved up a line keeps one collation, and joins never fail with "illegal mix of collations".
- MySQL keeps its own default, `utf8mb4_0900_ai_ci`.
- An app that names its own collation (WordPress does) is not changed.

**Docker Hub serves the pinned digest.** A pull that fails leaves the part on its current version, which is the existing rule. A new part says the image could not be fetched.

### 7. Adding a part, and imports, never leaving data behind

**Adding a part.** The add-a-database dialog lists MariaDB and MySQL, with their lines. It is placed by the V7 rules (#1039): the engine choice the dialog already has, and nothing redrawn. The part panel picks its tabs by engine: Users, Backups, Numbers, Terminal, Memory & CPU and Settings, but none of the PostgreSQL-only ones (section 3).

**Numbers.** These are read by `agent/dbstats.go`. The part is recognised by its mounted `stackstead.cnf`, not by its image. The figures:
- connections and the most allowed, from `Threads_connected` and `max_connections`;
- queries a second, from the change in `Questions`;
- size on disk, from `information_schema.tables`;
- buffer pool hit rate;
- version.

`metrics` gains these names where they are new.

**Compose import.** A `mariadb` or `mysql` service is offered as **Managed database**, as `postgres` is (`compose/plan.go`, `apps/compose.go`). Its line comes from the tag: an unsupported or missing tag becomes the newest line of that engine, and the plan says so. The app's variables are filled from section 3.
- **The data is never left behind.** If the Compose service names a data volume that already exists on the target server and holds data (a stack that ran there before), the import does not start an empty part. It imports by dump:
  1. The helper refuses while any container still holds that volume, and says to stop the old stack first.
  2. It starts a one-off container of the service's own image on that volume, with `--skip-grant-tables --skip-networking`. That needs no password, and nothing can reach it.
  3. It dumps every database but the system ones, as in section 2.
  4. It restores the dump into the new managed part and checks the counts.
  5. Only then does the part take the place in the app.
- If the counts differ, the import stops and says which database differs. The new part is removed, and the old volume is untouched.
- The old volume is never adopted. It is other software's named volume, which #227 never adopts, and its users and passwords are unknown. It stays, and the disk panel's Review lists it for removal.
- With no existing volume, or an empty one, the part starts new and empty, and the plan says so.

**An existing MariaDB/MySQL app part** is how StacksteadPress runs today. It gets **Make it a managed database**, admins only. This is the import above with Stackstead's own volume:
1. The apps linked to the part are stopped, so nothing writes.
2. The app part is stopped. The one-off dump, restore and count check run.
3. The apps are linked to the new part through the variables of section 3. Their old variables (for example `WORDPRESS_DB_*`) are replaced only where they pointed at the old part.
4. The apps start.

The old part is kept, stopped, with its volume, for 30 days, then removed with a notice. Activity says so. The downtime is the dump and the restore, and the confirm sheet gives the dump's estimated size.

**Dokploy importer.** MariaDB and MySQL move from "Data needs a step" to managed, "Copied by a dump, then checked", as PostgreSQL does (`importer/mapping.go`, `agent/importcopy.go`). The dump is `mariadb-dump`/`mysqldump` over the move's SSH login into the new part, and the counts are compared. The Dokploy password is kept for root (`CreateWith`). The apps get Stackstead's own per-app users.

## What it assumes, is it true, what happens when it fails

- **The images read `*_ROOT_PASSWORD_FILE` and `*_ROOT_HOST`.** True for both official images. A test starts each pinned line and checks that root signs in from inside the container and is refused from the network.
- **`--single-transaction` gives one consistent moment for InnoDB tables.** True. Other tables are counted and named on the backup (section 2).
- **The dump restores into the same line or a newer one.** True for both engines. The restore test proves it on every run, for every part. Restoring into an older line is refused.
- **The client tools are in the images** (`mariadb`, `mariadb-dump`, `mysql`, `mysqldump`). True for the pinned lines. The first PR's test runs each one.
- **`--skip-grant-tables --skip-networking` starts an old data folder for an import.** True for both engines. If the old folder is from a newer version than the image named in the Compose file, the start fails, and the import stops and says so. The old volume is untouched.
- **MySQL 8.4's `caching_sha2_password` works with the apps.** True for current PHP, Node, Python and Go drivers. An app with an old driver fails to sign in, and the existing sign-in alert names it. The fix is a newer driver; Stackstead does not turn the old method back on.
- **The server has room for the restore test.** It is checked first. If there is no room, the test is skipped with the reason and the test-skipped alert fires; the backups themselves go on.

## Order of work (one PR each, into release/1.9.0)

1. **Engine and part:** sections 1, 3 (owner, users, variables, terminal, danger), 4 and 6.
   - Tests: create, link, sign in as the app and see only its own database. Root refused from the network. The memory file follows the limit.
2. **Backups and restore:** section 2.
   - Tests: back up, restore into a copy, compare counts and read every table; a crash during the dump keeps no snapshot; the restore test on both engines.
   - Steps 1 and 2 merge together or not at all. Without 2 the part is no safer than today's app part.
3. **Imports:** section 7's Compose import, Make it a managed database, and Dokploy.
   - Tests: a stack's existing volume is dumped and restored with the same counts, and is never adopted.
4. **Dashboard and numbers:** the dialog, tabs by engine, Numbers, and the backups page text. Placed by V7 rules.
5. **Versions and Database changes:** minor updates, MariaDB line moves with the rehearsal, and Database changes (section 3).

No migration is expected. If one is needed, it is numbered 00140 or later and checked free before the push.

## Not chosen

- **Copying the data folder (`mariabackup`, `xtrabackup`).** A second tool on every server, version-matched to the server. The backup is not portable across lines, and #1428 already covers file copies for app parts. A dump restores into any newer line and is what the restore test can check.
- **Adopting an existing data volume on import.** Its users, passwords and grants are unknown, its version may not match, and #227 never adopts other software's named volumes. A dump into a new part is checked and leaves the old volume untouched.
- **Binlog point in time.** Out for 1.9.0 (section 2). It can come later on the same parts, with the binary log turned on.
- **One user for every app.** One app could read another's data. PostgreSQL already gives each app its own.

## Questions for review

Each one is numbered, and gives the default this design is written with.

1. **MySQL 9.7 LTS.** The brief says MySQL 8.x, and 9.7 LTS is out (April 2026). Default: 8.4 only in 1.9.0. 9.7 can be added later with the LTS-to-LTS move of section 5.
2. **MariaDB 10.11 and 11.4.** Default: both are offered (they are still supported, and imports bring them), and a new part defaults to 12.3. The alternative is offering 11.8 and 12.3 only, and moving imports up a line.
3. **The new menu's words.** It says "PostgreSQL or Redis" (`shell/new-menu.tsx`, `NewServiceDialog.tsx`), and those words are drawn in V7. Default: left as drawn. The dialog lists every engine.
