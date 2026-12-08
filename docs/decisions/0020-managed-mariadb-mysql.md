# 0020: Managed MariaDB and MySQL (#96)

Date: 2026-12-06. Issue: #96. Status: approved by the owner on 2026-12-06 ("Approve"), after three review rounds (recorded at the end). Built in 1.9.0, into `release/1.9.0`, in the PRs listed under "Order of work".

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

10.6 ended in July 2026 and is not offered. The rolling releases (13.x) are not LTS and are not offered.

**A new part picks 12.3 or 11.8** (owner, 2026-12-06), and gets 12.3 unless told otherwise. 11.4 and 10.11 are kept only for imports and for parts that already run them, so an import never forces a line move; the add-a-database dialog does not list them.

**MySQL 8.x.** Stackstead offers the 8.4 LTS line only (owner, 2026-12-06: "8.4 only"). 8.0 ended in April 2026. 9.7 LTS can be added later with the LTS-to-LTS move of section 5.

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
- Then the users from section 3 are made, and each imported database's owner (section 7, "Definers"), and the copy takes the part's place as every restore does.

**The restore test** is the scheduled one in `backups/tests.go`. It checks what was restored, not files:
1. **Room first.** It needs the part's memory floor free, and free disk of at least three times the dump's size (the dump, then the tables and their indexes). Without it the test is skipped with the reason, as today.
2. Restore the newest backup into a throwaway copy.
3. Read `information_schema` in the copy: tables, views, routines, triggers and events per database. Compare with the counts saved at backup time.
4. Run `SELECT COUNT(*)` on every table, so each one is read end to end.
5. Check definers: every view reads (`SELECT … LIMIT 0`), and every routine's, trigger's and event's definer is a user of the copy (section 7).
6. It passes only if every count matches, every table reads and every definer exists.

This is the same proof PostgreSQL's test gives (tables), plus each table being read.

**Point in time (binlog).** Out for 1.9.0. The parts run with the binary log off, which also saves disk. The backups page shows the backups list only for these engines, with no point-in-time picker. The page text says "Going back to any second is offered for PostgreSQL only". Nothing about binlogs is drawn.

**What #1428 touches.** Nothing of this changes the volume copy path for app parts (`case "volumes"` and `liveDB*` in `agent/backup.go`), which the main session is fixing. A managed part is backed up only by dump (`scheduler.go` already gives a database part only the `database` part).

### 3. Users and links

**The owner.**
- The part's root password is a secret value, mounted as a file. The image reads it through `MARIADB_ROOT_PASSWORD_FILE` or `MYSQL_ROOT_PASSWORD_FILE`.
- Root is limited to the container itself: `MARIADB_ROOT_HOST=127.0.0.1` (MySQL: `MYSQL_ROOT_HOST`). The images also make `root@localhost` for the socket. Root can never sign in from the network, so it is never given to an app.
- The helper, the terminal and the health check sign in as root with `--defaults-extra-file`, pointing at a mounted `[client]` file. The password is never in an argument or in the environment of a process.

**One user per linked app, on its own database.** The user is made as PostgreSQL's is (`databases/users.go`, `username.go`). Unlike PostgreSQL, where the per-app users share the part's database, here each app also has a database of its own, because MySQL grants are per database:
- **A new link:** `CREATE DATABASE <app>` with the part's character set and collation (section 6).
- **A link made by an import or a conversion (section 7):** the app is linked to the database it already used (for example `wordpress`), kept under its own name with its data. No empty `<app>` database is made. Which database an app used is read from its own variables (`WORDPRESS_DB_NAME`, `MYSQL_DATABASE`, `MARIADB_DATABASE`, `DB_DATABASE`, or the path of `DATABASE_URL`). When they do not say, the confirm sheet asks the admin to pick it from the databases found, and nothing moves until they have.
- **A link holds a list of databases** (a new `databases text[]` column on `database_links`, migration 00141 or later; `names` there is PostgreSQL's list of extra databases, #733, and is not reused). An app that used two databases keeps both: it is granted on each, and the first is the one its variables name. Every later step (grants, variables, the proof, password changes) uses that list, never a name guessed from the app's.
- **Every database found is assigned.** On an import or a conversion the confirm sheet lists each database with the app (or apps) that use it, read from the variables where they say; the admin assigns the rest, or marks a database "no app uses it". Nothing moves while one is unassigned.
- **Two apps may share one database.** Each gets its own user, granted on it.
- `CREATE USER '<app>'@'%' IDENTIFIED BY …`
- `GRANT ALL ON <that database>.* TO '<app>'@'%'`, so no app can see another's data.
- The split names and `*_DB_NAME` (below) are set to that database.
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

**Where Database changes live (owner, 2026-12-07):** on a **Look inside** panel, as for PostgreSQL, opened from the part for owners, holding only Change data for these engines; their tables and read-only questions may join it later. **As built (1.11.0):** only one `INSERT`, `UPDATE`, `DELETE` or `REPLACE` runs, on one line (a line break outside quotes becomes a space, and the client runs in `--binary-mode`), with no comment and no backslash outside quotes, so neither a schema change nor the client's own commands reach the server; backslash escapes are set on for the session; a database with any table that is not InnoDB refuses changes, naming it (stricter than above: every table, not only the one changed); the changer is granted only databases with plain names; the fresh backup is the normal backup, taken and waited for (`BackupBeforeUpdate`), and one that follows no backup plan asks before going on without one.

**PostgreSQL only, and not shown for these engines:** Statements, pre-release snapshots, Going back to a second, and Give objects. The part panel picks its tabs by engine (section 7), so none of them appears.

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

**A patch inside a line** (12.3.1 to 12.3.2) is a minor update, through the existing minor-update path. `dbupdates` learns the engines' repositories (`mariadb`, `mysql`) and their three-part tags. Where PostgreSQL takes a snapshot first, these engines take their normal backup (the dump with its counts) and the update waits for it, with the snapshot's choice when it fails: retry, go on without it, or cancel (review of #1489). If the newer patch does not start, the older one starts again on the same files; a real-image test starts the older patch on files the newer one wrote, on every offered line.

**A newer MariaDB LTS line** is a major move:
- Upward only. Going down is refused and says why: MariaDB does not read data files from a newer version.
- It is rehearsed first, as PostgreSQL's is (`upgrade.go`):
  1. the newest backup is restored into a hidden copy on the new line;
  2. it is compared with the restore test's checks;
  3. only then does the real part move.
- The real move copies first (owner's decision, 2026-12-07, which replaces "a fresh backup, then the new image on the same volume"): the parts stop and the database is checked; the database stops and its volume is copied with `cp -a` in a one-off container of the old image; the new line starts on the copy with `MARIADB_AUTO_UPGRADE=1` (the entrypoint runs `mariadb-upgrade`); the copy's checks are compared with the old ones; then the part switches to the copy. The old volume is never written to.
- "Going back" starts the old line again on the old volume, kept 7 days, as PostgreSQL's go-back does, and says that what was written since is lost.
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

**Adding a part.** The add-a-database dialog lists MariaDB (12.3 and 11.8) and MySQL (8.4). It is placed by the V7 rules (#1039): the engine choice the dialog already has. The new menu's words change from "PostgreSQL or Redis" to "A database", in the V7 drawing and live (owner, 2026-12-06). The part panel picks its tabs by engine: Users, Backups, Numbers, Terminal, Memory & CPU and Settings, but none of the PostgreSQL-only ones (section 3).

**Numbers.** These are read by `agent/dbstats.go`. The part is recognised by its mounted `stackstead.cnf`, not by its image. The figures:
- connections and the most allowed, from `Threads_connected` and `max_connections`;
- queries a second, from the change in `Questions`;
- size on disk, from `information_schema.tables`;
- buffer pool hit rate;
- version.

`metrics` gains these names where they are new.

**Compose import.** A `mariadb` or `mysql` service is offered as **Managed database**, as `postgres` is (`compose/plan.go`, `apps/compose.go`). The app's variables are filled from section 3.

**Which line an import gets. It never moves a database down.**
- A tag on an offered line (`mariadb:11.4`, `mysql:8.4.3`) keeps that line.
- A tag older than every offered line (`mariadb:10.6`, `mysql:8.0`, `mysql:5.7`) is imported by dump into the oldest offered line at or above it (10.11, 8.4), and the plan says so. A dump loads into a newer line; the count check and the app's sign-in proof (below) decide whether it did.
- A tag newer than the newest offered line (`mysql:9.x`, `mariadb:13.x`), or a moving tag whose real version is not known (`latest`, `lts`, none) while existing data must be kept, **stays an app part**, and the plan says why: "Runs MySQL 9.1, newer than Stackstead offers (8.4). It stays an app; its files are backed up with a dump first (#1428)." With no existing data, a moving tag gets the newest line a new part may pick.

**The data is never left behind, and the old data is never changed.** If the Compose service names a data volume that already exists on the target server and holds data (a stack that ran there before), the import does not start an empty part. It imports by dump:
1. The helper refuses while any running container holds that volume, and says to stop the old stack first.
2. **The exact image the data last ran on.** It reads the image ID of the container that last held the volume (`docker inspect` of the stopped container; Docker keeps it until the container is removed). If that container is gone, or the image is no longer on the server and cannot be pulled by that ID, the import does not guess a version: the service stays an app part on its volume, and the plan says why. A newer server started on an older data folder upgrades it in place (MySQL 8.0.16 and later rewrite the data dictionary on start; MariaDB rewrites its redo log), after which the old stack may never start again.
3. **A copy, not the volume.** It copies the volume into a throwaway volume (room is checked first, below) and starts the one-off container of that exact image on the copy, with `--skip-grant-tables --skip-networking`, and, on MySQL 8.0.16 and later, `--upgrade=NONE` (older images do not know the option and do not upgrade on start). Crash recovery and anything else the server writes lands on the copy. The old volume is mounted read-only for the copy and is never written.
4. It dumps every database but the system ones, as in section 2, and removes the throwaway volume.
5. It restores the dump into the new managed part, assigns each database to its apps (section 3), and rewrites definers to each database's owner (below).
6. **The checks:** the counts match (section 2), and each linked app's user signs in and reads a table in every database assigned to it. Only then does the part take the place in the app.
- If any step fails, the import stops and says which. The new part and the throwaway volume are removed, and the old volume is untouched.
- The old volume is never adopted. It is other software's named volume, which #227 never adopts, and its users and passwords are unknown. It stays, and the disk panel's Review lists it for removal.
- With no existing volume, or an empty one, the part starts new and empty, and the plan says so.

**Room, checked before anything starts** (both the import and the conversion below). A full disk would stop every other part on the server, so the helper refuses, with the numbers, unless the server has free:
- the volume's size again, for the copy (imports only);
- the volume's size again, for the dump as it is restored into the new part (the dump streams, so it is not kept on disk, but the restored data is about the size of the old);
- and a tenth of the disk, or 2 GB if that is more, left over.

**Definers.** Views, triggers, routines and events in a dump carry `DEFINER=` clauses naming the old installation's users. Those users are not made in the new part, so a trigger would fail the app's writes with error 1449.
- **One owner per database.** For each imported database Stackstead makes a user that owns its objects and can never sign in (`<database>_owner`, `ACCOUNT LOCK`, no password, granted on that database only). Every definer in that database becomes that owner. It does not depend on any app: unlinking an app drops the app's user, never the owner, so another app sharing the database keeps its triggers. The owners are kept in Stackstead's own list with the part's other users (section 3), so **every restore, restore test and upgrade rehearsal makes them again**, locked, with their grants, before anything reads the copy. Without that, a restored trigger would name a user that is not there.
- **Where the rewrite happens.** Only at the start of a statement: a line that begins with `CREATE` or with a versioned comment (`/*!50003`, `/*!50013`, `/*!50017`, `/*!50106`). A line of row data (`INSERT`) is never changed, so the same text inside a stored value stays as it was.
- **The check** then reads every view (`SELECT … LIMIT 0`) and lists the routines, triggers and events with their definers; any definer that is not that database's owner stops the import and names the object.

**An existing MariaDB/MySQL app part** is how StacksteadPress runs today. It gets **Make it a managed database**, admins only. The old part is running and Stackstead knows it, so nothing is started on its data folder, and nothing is written to it:
1. **Before anything:** the old part's root password must be known (its `MARIADB_ROOT_PASSWORD`/`MYSQL_ROOT_PASSWORD`, or the file they name) and must sign in. Without root, the databases cannot be listed nor their routines and events dumped, so the conversion is refused and says why. Room is checked (above).
2. The confirm sheet names the databases found and assigns each (section 3), names **the apps that will be stopped**, and gives the dump's estimated size and the downtime. The apps are every part of the environment whose variables name the old part's host (its name, or an address of it), and the admin can add others. An app part has no links of its own, so this list is what "its apps" means.
3. Those apps are stopped.
4. **The old database is made read-only** for the copy, after its open sessions are ended. On MySQL: `SET GLOBAL super_read_only=ON`, which stops root too. On MariaDB, `read_only` does not stop root (and many stacks, cron jobs and tools write as root), so the helper holds `FLUSH TABLES WITH READ LOCK` in a session of its own for the whole copy; the `--single-transaction` dump reads under it. The lock is released when the conversion ends, either way; if the helper's session dies, the server releases it, and the conversion is undone rather than carried on. A writer the sheet did not list (a cron job, another app, the developer tunnel) is then refused instead of losing its writes at the switch; its refused writes are counted and said on the result.
5. The dump is taken from the running old part with section 2's own command (`--single-transaction`, the system databases left out, routines, events and triggers), as root, and **streamed** into the new managed part. Nothing is written into the old part's data folder; this is not the backup's dump-to-a-file of #1428, which includes the system database and would overwrite the new part's users.
6. Links, owners and definers, and the checks run as in the import above (the counts, then each app's user signs in and reads a table in every database assigned to it).
7. **Only then** are the apps' variables switched to the new part (section 3). Their old variables (for example `WORDPRESS_DB_*`) are replaced only where they pointed at the old part.
8. **The old part is stopped**, and then the apps start, on the new part.

**If any step fails** (the dump, the restore, the counts, a definer, an app's sign-in): the new part is removed, the apps' variables are left exactly as they were, the old database is made writable again and keeps running, the apps are started again, and Activity says what failed and that nothing changed. The apps never point at an empty or half-filled database, because the variables switch only after every check has passed. If the control server restarts in the middle, the same undo runs when it comes back: a conversion is either finished or undone, never left half done with the old database read-only.

After a conversion that succeeded, the old part is kept, stopped, with its volume, for 30 days, then removed with a notice. Activity says so. The downtime is the dump and the restore.

**Dokploy importer.** MariaDB and MySQL move from "Data needs a step" to managed, "Copied by a dump, then checked", as PostgreSQL does (`importer/mapping.go`, `agent/importcopy.go`). The dump is `mariadb-dump`/`mysqldump` over the move's SSH login into the new part, and the counts are compared. The Dokploy password is kept for root (`CreateWith`). The apps get Stackstead's own per-app users. Each app is linked to the database it used, definers are rewritten, and the same checks run (counts, then each app's user reads its own table), as in the Compose import above. A Dokploy database newer than Stackstead offers stays an app, as today.

## What it assumes, is it true, what happens when it fails

- **The images read `*_ROOT_PASSWORD_FILE` and `*_ROOT_HOST`.** True for both official images. A test starts each pinned line and checks that root signs in from inside the container and is refused from the network.
- **`--single-transaction` gives one consistent moment for InnoDB tables.** True. Other tables are counted and named on the backup (section 2).
- **The dump restores into the same line or a newer one.** True for both engines. The restore test proves it on every run, for every part. Restoring into an older line is refused.
- **The client tools are in the images** (`mariadb`, `mariadb-dump`, `mysql`, `mysqldump`). True for the pinned lines. The first PR's test runs each one.
- **`--skip-grant-tables --skip-networking` starts an old data folder for an import.** True for both engines, when the image is the one the data last ran on. It is not safe with a newer image, which upgrades the folder in place; so the import uses the exact image ID from the old container, on a copy of the volume, and stays an app part when that image is not known (section 7).
- **Docker keeps a stopped container's image ID.** True until the container is removed (`docker compose down` removes it). Then the import does not guess: the service stays an app part.
- **A dump's `DEFINER=` clauses can be rewritten as it streams.** They appear in fixed forms (`CREATE DEFINER=`, and inside `/*!50013 … */`, `/*!50017 … */`, `/*!50106 … */` comments). The check after the restore lists every definer left, so one missed form stops the import instead of breaking the app later.
- **An app's variables say which database it uses.** Often, not always. When they do not, the admin picks it on the confirm sheet; nothing is guessed from the app's name.
- **MySQL 8.4's `caching_sha2_password` works with the apps.** True for current PHP, Node, Python and Go drivers. An app with an old driver fails to sign in, and the existing sign-in alert names it. The fix is a newer driver; Stackstead does not turn the old method back on.
- **The server has room for the restore test.** It is checked first. If there is no room, the test is skipped with the reason and the test-skipped alert fires; the backups themselves go on.

## Order of work (one PR each, into release/1.9.0)

1. **Engine and part:** sections 1, 3 (owner, users, variables, terminal, danger), 4 and 6.
   - Tests: create, link, sign in as the app and see only its own database. Root refused from the network. The memory file follows the limit.
2. **Backups and restore:** section 2.
   - Tests: back up, restore into a copy, compare counts and read every table; a crash during the dump keeps no snapshot; the restore test on both engines.
   - Steps 1 and 2 merge together or not at all. Without 2 the part is no safer than today's app part.
3. **Imports:** section 7's Compose import, Make it a managed database, and Dokploy.
   - Tests: a stack's existing volume is dumped and restored with the same counts, and is never adopted. The old volume's files are byte-for-byte unchanged after an import. An import whose old container is gone stays an app part. A converted WordPress signs in as its own user and sees its tables, not an installer. A trigger with an old definer works after the import. A conversion that fails at each step leaves the apps running on the old part with their variables unchanged. A `mysql:9` service stays an app part.
4. **Dashboard and numbers:** the dialog, tabs by engine, Numbers, and the backups page text. Placed by V7 rules.
5. **Versions and Database changes:** minor updates, MariaDB line moves with the rehearsal, and Database changes (section 3).

One migration: the link's database name (section 3), numbered 00141 or later (00140 is taken by #1428) and checked free before the push.

## Not chosen

- **Copying the data folder (`mariabackup`, `xtrabackup`).** A second tool on every server, version-matched to the server. The backup is not portable across lines, and #1428 already covers file copies for app parts. A dump restores into any newer line and is what the restore test can check.
- **Adopting an existing data volume on import.** Its users, passwords and grants are unknown, its version may not match, and #227 never adopts other software's named volumes. A dump into a new part is checked and leaves the old volume untouched.
- **Binlog point in time.** Out for 1.9.0 (section 2). It can come later on the same parts, with the binary log turned on.
- **One user for every app.** One app could read another's data. PostgreSQL already gives each app its own.

## Questions, answered by the owner (2026-12-06)

1. **MySQL 9.7 LTS.** "8.4 only" in 1.9.0. 9.7 can be added later with the LTS-to-LTS move of section 5.
2. **MariaDB lines.** A new part picks 12.3 or 11.8. 11.4 and 10.11 are kept only for imports and existing data, so an import never forces a line move.
3. **The new menu's words.** Changed to "A database", in the V7 drawing (`redesign/v7`) and live (`shell/new-menu.tsx`, `NewServiceDialog.tsx`). The dialog lists every engine.

## Review, round 1 (2026-12-06), and what changed

Four points, all in imports and conversion (section 7 and section 3's links):
1. An imported or converted app is linked to the database it already used, not to a new empty one; definers are rewritten and checked; the check signs in as the app's user and reads its own table.
2. An import never starts a server on the old volume itself: a copy, with the exact image the data last ran on, or the service stays an app part. A conversion dumps from the running old part and starts nothing on its data.
3. A conversion that fails at any step removes the new part and leaves the apps on the old one, unchanged; variables switch only after every check has passed.
4. An import never moves a database down a version: a source newer than Stackstead offers stays an app part.

Smaller points for the build are in issue #1442.

## Review, round 2 (2026-12-06), and what changed

1. A conversion dumps with section 2's command, streamed, as root; it is refused when root is not known. It writes nothing into the old data folder.
2. "Its apps" is defined (the parts whose variables name the old part), the old database is read-only during the copy, and the old part is stopped before the apps start on the new one.
3. Each imported database has one locked owner as definer; a link holds a list of databases and every database found is assigned; definers are rewritten only at the start of a statement, never in row data.
4. Room is checked for the copy and the restored data, with a margin, before either path starts.

## Review, round 3 (2026-12-06), the last, and what changed

1. MariaDB's `read_only` does not stop root: the conversion holds a global read lock for the copy on MariaDB (`super_read_only` on MySQL).
2. Each database's owner is kept in Stackstead's list and made again after every restore, restore test and rehearsal; the restore test checks definers.

**"Holds the volume" (#1442 item 7).** A container holds a volume's files in use when it is running, restarting or paused. A stopped, created or dead container still mounts the volume, and is listed (it keeps its image), but does not block a copy: its files are not changing. Only holders that hold the files in use stop an import or a move (`docker.holdsFilesInUse`).

Left for the build (issue #1442): naming an app that reaches the old part some other way; how the old root password reaches the dump (a file, never an argument); where "refused writes" are counted from.

## What the build found (steps 1 and 2)

- **Server options are flags, not a mounted file.** The options of section 4 (utf8mb4 and the collation, `character_set_collations` on MariaDB 11.2 and later, no binary log, the buffer pool at half the limit, connections by memory, `performance_schema` off on MySQL under 1 GB) go on the server's command line, worked out at each deploy from the part's line and memory (`databases.MySQLCommand`). A memory change then needs no file rewrite, and a restore test's copy gets options for its own, smaller limit.
- **The address names the app's own user from the start.** MariaDB and MySQL have no owner user an app could fall back on, as PostgreSQL's apps do while their user is being made. So when a link's variables are first worked out, the app's user is recorded (to be made) and the link's database is named for it.
- **A deploy makes those users before the app runs.** Before the release step and before the app's start, the deploy makes any of the app's users not yet made (`Users.MakeForApp`). A name already used in the database by a user Stackstead did not make is changed, with the link's database, and the deploy stops and says to deploy again, as the address it holds names the first one. Any other failure (the database not running yet) is left to the minute's loop.
- **A removed user that defines objects is locked, not dropped.** An unlink or a password change removes the app's old user. If it is the definer of a view, routine, trigger or event, it is locked instead (sessions ended, `ACCOUNT LOCK`, grants kept), so its triggers keep firing: MariaDB would leave them naming a user that is gone, and MySQL refuses the drop (error 4006). Before step 3's owners exist, this is what keeps an app's own triggers working. When a revived app's user is made (its link's databases kept) under a name held by a locked user granted on nothing but those databases, Stackstead takes it back (new password, unlocked) instead of choosing another name: that is how a deleted app's revived apps get their data and their triggers' definer back.
- **A deleted app's revive keeps each link's databases** (`database_links.databases`), so its apps are granted on their own data again, not on new empty databases.
- **A new link's database is new.** A make for a new link first looks for its databases on the server: one already there (an unlinked app's, which stays with its data, or one made from the terminal) is a taken name, like a user's, and the app's user and database take the next name; the old data is never granted. The make script uses plain `CREATE DATABASE`. Only a link whose databases are kept on purpose (`database_links.databases_kept`: a deleted app's revive now, an import in step 3) is granted on databases that exist, and only such a make takes back a locked user.
- **One maker at a time.** The deploy and the minute's loop may both come to make the same app's user. A lock on the app and database, held in the control server's process, lets one through; the other then finds the user made. No database connection is held while the helper works, so many makers at once (one push deploying many apps onto one part) never take the pool the rest of the control server needs.
- **A password change's second user is on kept databases.** It is granted on the app's own database, which exists: the new-database check is for a new link only. A rename and the link's database change in one transaction, and a user made meanwhile is never renamed.
- **A value is at most 16 MB.** The server's packet limit is 16 MB (MariaDB's own default) on both engines; a larger value is refused by the database, with its own error. A dump writes a row as one `INSERT` and `--hex-blob` doubles a `BLOB`, so a value at the limit is a 32 MB statement: the dump and the loading client take 1 GB (`--max-allowed-packet`), and a restore raises its copy's server to 1 GB while it loads, then sets it back. A larger server limit was tried: a 60 MB statement got a 512 MB copy killed for memory, and a 130 MB value killed the dump in a 512 MB part. A 16 MB value is backed up and restored on every line.
- **Grants escape `_`.** In a grant's database name `_` is a wildcard: `shop_web` would also grant `shopXweb`. Grants write it `\_`; a test on every line checks an app's user sees only its own databases.
- **A restore makes the apps' users in the copy itself.** The restore job carries the users (from Stackstead's list, with the databases each is granted on), makes them after the load, and signs in as each to read its tables. A trigger an app's user defined fires after the restore (tested on every line). Every restore makes a definer that is not a user of the copy a locked user, granted only on the databases its objects are in, so what it defined runs as before and no one signs in as it (tested on every line); one whose name Stackstead would not write into SQL fails the restore by name.
- **The dump is counted as it streams,** from lines the dump programs write at the start of a line (`USE`, `CREATE TABLE` and its `ENGINE=` line, `/*!50001 VIEW`, routines, `/*!50003 … TRIGGER`, `/*!50106 … EVENT`), so row data never counts. Inside `DELIMITER ;;` blocks only each statement's first line is read, so a routine's or event's body that holds `CREATE TABLE` counts nothing. A dump that fails, or ends without its "Dump completed" line, stops restic before it saves, so no restore point is made (tested by killing a dump halfway). Error 1412 (a table changed under the dump) is tried once more.
- **Counts per database** are kept with the backup run (`backup_runs.saved_objects`, migration 00141, beside `database_links.databases`), and the restore test compares tables, views, procedures, functions, triggers and events database by database.
- **Room for a restore** is three times the dump (PostgreSQL's is four). The restore test's copy runs with at most 512 MB, as PostgreSQL's does; the memory floor check of section 2 is that limit.
- **The real-image tests** run on every offered line (MariaDB 12.3, 11.8, 11.4, 10.11 and MySQL 8.4) when asked: `STACKSTEAD_MYSQL_IMAGES=all go test ./internal/agent -run 'TestMySQL.*Real'`. They pull images, so CI does not run them by default.

## What the build found (step 3)

- **One helper job does both kinds of copy** (`JobMySQLImport`). From a volume, it copies the volume into a throwaway one with `cp -a` in the exact image the data last ran on (the image ID of the newest container that held it, not a one-off), refused while any running container holds it, and reads the copy with that image under `--skip-grant-tables --skip-networking` (and `--upgrade=NONE` on MySQL 8.0.16 and later). From a running part, it signs in as root through a client file written with `dd` into a temporary file the script removes, never an argument. Both stream the same dump (section 2's command) through the definer rewrite and the counter into the new part, then run the same checks.
- **Read-only, as round 3 said, until the old part stops.** On MySQL `super_read_only` is set; on MariaDB the helper holds `FLUSH TABLES WITH READ LOCK` in a session of its own, unbuffered, with `--skip-reconnect` and its `wait_timeout` and `net_*` timeouts raised so a server tuned with short ones keeps it; the session's `CONNECTION_ID()` is read when the lock is granted and asked again, with an answer waited for, before the copy counts as passed. Other sessions are ended first. When the copy passed, the helper stops the old part while it is still read-only and keeps it stopped (saved on the server, across helper restarts) until the switch drops it from the desired state: a writer the apps' stop missed is refused, never told it wrote what the new part lacks (owner's review of #1485, blockers 1 and 2). Only a failure makes it writable again, as the look found it (MySQL's `read_only` and `super_read_only` are read at the look and kept in the run's detail); every undo past the apps' stop asks the helper for that, which also lets a held part run again.
- **The owners are made before the load**, locked, granted on their database only, so the rewritten definers name a user that is there. They are not kept in Stackstead's own list: every restore already makes each definer that is not an app's user a locked user granted only on its databases (steps 1 and 2), which is the owner again. A restore test checks the definers as before.
- **The switch stages the apps' variables.** The names that named the old part are staged for removal (the link fills them) in the same transaction that holds the old part stopped and records the switch; the apps are then deployed, which applies them. A control server that restarts after the switch deploys them when it comes back; one that restarts before it undoes the conversion (the old part running and writable as the look found it, the new part and its volume removed, the apps started).
- **Every app that names the old part gets a database.** Its variables go at the switch, so one left without a database would start with none: the action gives it the one its own variables name when the sheet gave it none, and refuses the conversion when they name none (owner's review of #1485, blocker 4).
- **The old part is removed after 30 days only if it is still held stopped.** One started again in the meantime is the person's: it stays, and Activity says so.
- **Room for a conversion** is read from `information_schema` sizes, which can be below the files on disk; the tenth of the disk (at least 2 GB) left over covers the difference.
- **A Compose import's database names its own volume** (`<name>-db`), not the file's: the file's volume is where an earlier run's data may be. That volume is looked for under Stackstead's own name for it in the environment, and under the name `docker compose` gives it (`<stack>_<volume>`, by the `com.docker.compose.project` and `com.docker.compose.volume` labels) only when the file says the stack's name (`name:`); a stack's name read from a repository's folder is used for an app added from a repository. Without it, a volume of the same name in another stack is never taken. Two candidates stop the import.
- **The import runs after the import action.** The action makes the part and its apps held stopped and records the import; the control server takes it within seconds (one control server only), so a first deploy meanwhile runs nothing. With no data the part and its apps are let go and start new with the first deploy; with data the part starts on the line at or above the data's own and the copy runs.
- **A failed import holds, it does not remove.** The part was made by the import, with its apps' variables already the link's, so removing it would leave the apps pointing at nothing. The part and its apps stay held stopped, the part's volume emptied, the old volume untouched, and Activity says why; an admin imports again (`database.import.again`) once it is put right, or removes the part. A control server that restarts mid-import holds it the same way, unless the part and its apps were already let go: that is recorded in the same transaction, and such an import is finished, never held, since its part now holds live data. Only a volume that is not there counts as empty; any other error reading it fails the import.
- **The look at a volume does not list its databases** (that needs the copy started). Each app is given the database its variables name (`WORDPRESS_DB_NAME`, `MYSQL_DATABASE`, `DB_DATABASE`, the path of `DATABASE_URL`), or the image's `MARIADB_DATABASE`/`MYSQL_DATABASE`. An app that names none gets a new database of its own, and the result says so. Every database in the volume is copied, with its owner.
- **Dokploy is not in this step's build.** Dokploy's MariaDB and MySQL still come over as apps on the same image, their files copied with the database stopped at the switch, which keeps their data. Moving them to managed needs the importer's switch to load the last copy into a part that already holds the first (Postgres does this with `pg_restore --clean`), and the importer to give each app its own user in place of Dokploy's: that is its own PR, after this one.

## What the build found (moving to a newer MariaDB line)

- **The same upgrade run as PostgreSQL's**, with MariaDB's steps: "stopping the parts and checking the database", "copying its files", "starting the new line on the copy, which upgrades it", "the checks", "the switch". The rehearsal restores the newest backup into a hidden copy on the new line, with that line's server flags (`MySQLCommand`), and compares it as a restore test does.
- **The check is read from the running server, the same way PostgreSQL's is compared** (`CompareChecks`): every table's rows, its columns and their types, its number of indexes, a `CHECKSUM TABLE … EXTENDED` of each table up to a million rows, and the number of views. A difference stops the move before the switch; the old volume and the old line are untouched, and the parts start again on them.
- **The users come with the files.** The switch does not make them again; it proves each linked part's sign-in, as a password change does.
- **Room** is the files' size plus a fifth, checked before anything stops.
- **Proved on real images**: one volume moved 10.11 to 11.4 to 11.8 to 12.3 with an InnoDB table with foreign keys, a MyISAM table, a view, a trigger, a procedure, an event and an app's user; each hop's checks matched, the procedure ran, the trigger fired, the user read its rows; then 10.11 started again on the first volume, which still held its rows.
