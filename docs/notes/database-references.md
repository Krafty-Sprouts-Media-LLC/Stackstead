# How the references run databases (2026-12-08)

The owner asked how the references handle databases in general, especially the established ones. This note answers from their code in `.references/`. Each finding gives the file it comes from, relative to `.references/`. Three read-only readers did the reading, and I re-checked the main claims myself (marked "checked").

Earlier notes cover parts of this:
- databases inside an app, for Coolify and Dokploy: issue #1535;
- point-in-time restore in HivePaaS, Zeabur and temps: `docs/superpowers/specs/2026-11-26-phase-9-point-in-time-design.md`;
- the MariaDB/MySQL design: `docs/decisions/0020-managed-mariadb-mysql.md`.

## In one table

| | Own databases | Database inside an app | Backup | Restore | Engine upgrade | Password change | Move to another server |
|---|---|---|---|---|---|---|---|
| **Coolify** | 9 engines, a container each | recognised by image, dumped in place | dump, schedule, S3, retention by count/days/size | Postgres: into a temp DB, then renamed over (safe); others into the same DB | image tag only, no guard | **saves the row only, the real password is unchanged** | dev-only, refused in production |
| **Dokploy** | 6 engines, Swarm services | dumped in place if the person names it | dump, schedule, S3, count retention | into the same DB, not transactional, apps not stopped | image tag only, no guard | really changed (ALTER USER) | real: volume tar between servers |
| **CapRover** | none; one-click templates | not recognised | platform config only, **no database data** | — | image tag | no | no |
| **Dokku** | `datastore` plugin, 18 engines | separate services only | dump, cron, S3, encrypted | import or clone into a new one | `datastore:upgrade` (method not in the folder) | yes, plus extra users | export/import, clone |
| **Kamal** | "accessories", any image | — | none | — | image tag + reboot | no | no |
| **ServerOS** | adopts what is on the machine, creates nothing | matched by the app's env | pg_dumpall / mysqldump all databases, S3 | whole instance, **with an undo snapshot first** | none | none | container clone |
| **ServerAvatar** | on the host (MySQL, MariaDB, Postgres, Mongo) + separate Docker databases | site's databases linked to the site | dump, S3/SFTP/Drive, retention counts verified backups only | drop and re-import, **with a safety backup first** | none | yes, extra users, host allowlists, root password | adopt on the new server, .sql upload |
| **Zeabur** | Kubernetes operators | compose import swaps the image for a managed one, **starting empty** | Barman/WAL to S3, daily/weekly | always into a **new** database, then "point services here" | none | none | export download only |
| **HivePaaS** (skimmed) | Postgres, MariaDB | — | WAL-G, point in time | point in time | — | — | — |
| **temps** (skimmed) | Postgres, MariaDB, Mongo, Redis | — | pg_dump, WAL-G, physical | — | **pg_upgrade with a backup first and a rollback** (checked) | — | — |

## What each one is

**Coolify** (`coolify-main`).
- Engines: Postgres, MySQL, MariaDB, Mongo, Redis, KeyDB, Dragonfly, ClickHouse and SQLite. Each is created by a `Start*` action that writes a compose file (`app/Actions/Database/StartPostgresql.php`). The wizard has presets for PostGIS and pgvector.
- Backups are `pg_dump`, `mysqldump`, `mariadb-dump` or `mongodump` run on a cron (`app/Jobs/DatabaseBackupJob.php`). Redis, KeyDB and Dragonfly are not backed up.
- The Postgres restore goes into a temporary database first and is renamed over the old one only when it worked (`app/Support/DatabaseImport/DatabaseImportCommandBuilder.php`). That is the best restore among the established ones.
- Changing the password in the screen only saves the row (`Postgresql/General.php`). No `ALTER USER` exists anywhere in `app/` (checked). On restart Postgres ignores `POSTGRES_PASSWORD` because its volume is already set up, so the screen and the database disagree.
- Changing the image tag restarts the same volume. Nothing warns about a Postgres major version.
- Moving to another server is refused outside development (`app/Actions/Shared/MigrateResourceToDestination.php`).

**Dokploy** (`dokploy-canary`).
- Engines: Postgres, MySQL, MariaDB, Mongo, Redis and libsql, run as Swarm services. It handles the Postgres 18 data path change (`services/postgres.ts` `getMountPath`).
- Backups stream through `rclone` to S3 and are kept by count.
- Restore is `pg_restore --clean` into the same database. It is not transactional and does not stop the apps.
- The password change really applies (checked, `apps/dokploy/server/api/routers/postgres.ts:422-448`). It builds a shell string, guarded by a regex.
- The image tag can be edited with no upgrade guard.
- There is a real server transfer, a volume tar between servers (`packages/server/src/services/transfer.ts`).

**CapRover** (`caprover-master`).
- It has no database feature. A database is a one-click app (a YAML template) with a random password.
- Its only backup is of CapRover's own `/captain/data`, so database volumes are never backed up (`src/user/system/BackupManager.ts`).

**Dokku** (`dokku-master`; the engine plugins themselves are not in the folder).
- It is the richest of the older ones: `datastore:create`, `link` (sets `DATABASE_URL`), `backup-schedule` to S3 with encryption, `clone`, `import`, `export`, `upgrade`, `create-user` and `set-user-password` (`docs/advanced-usage/datastore-management.md`).
- `expose` publishes on `0.0.0.0` unless told otherwise.
- Its whole-server backup is a tar of the services folder, and the doc warns it "has many caveats".

**Kamal** (`kamal-main`).
- A database is just an "accessory" container. There is no backup, restore or migration.
- An upgrade is a new tag and a reboot.
- One good rule: a port must name its bind address, so it is never public by accident (`lib/kamal/configuration/docs/accessory.yml`).

**ServerOS** (`ServerOS`).
- It creates no databases. It adopts the ones already running on the machine, on the host or in containers (`daemon-backup/src/strategy.rs`), and matches apps to them by their `DATABASE_URL` or `DB_HOST` (`panel-main/app/Support/Deploys/AppDatabase.php`).
- Backups dump all databases.
- Restore takes a snapshot first, so a restore can be undone (`snapshot.rs`).

**ServerAvatar** (`open-source-sa-main`).
- It follows the hosting-panel model: MySQL, MariaDB, Postgres or Mongo installed on the server, with many databases and users per server, each linked to a site.
- It covers the most "everyday database" ground:
  - extra users;
  - users limited to a host or IP range;
  - a firewall that opens for remote users and closes again;
  - a root password change;
  - chunked `.sql` upload with a sanitiser;
  - phpMyAdmin and Adminer with sign-in done for you;
  - a safety backup before every restore;
  - retention that counts only verified backups.
- Its separate Docker databases bind to `127.0.0.1` and cannot be changed once made. It has no engine upgrade.

**Zeabur** (`zeabur-main`).
- Kubernetes operators run everything (CloudNativePG, MOCO, mariadb-operator, Percona).
- Importing a compose file swaps its database images for managed databases. The new database starts empty, and connection strings are rewritten.
- Restore always goes into a new database, then "Point services here" rewrites the apps.
- There is no dump upload and no user management.
- It warns when a database has one instance or no backups.

## Where Stackstead stands

**Ahead of all of them:**
- a scheduled restore test that checks what came back, not just files (`backups/tests.go`; decisions 0015 and 0020);
- restore onto a copy, with a swap and an undo point;
- point in time with the newest reachable second measured;
- engine upgrades on a copy with a way back;
- a database inside an app that can be made a managed one, keeping its data (none of the references does this: Zeabur starts the new one empty, and Coolify only relabels);
- passwords changed inside the database, not only in a row (`internal/agent/dbuser.go`, `mysqluser.go`, `pgroles.go`);
- moves between servers.

**Only temps** has a real Postgres major upgrade, and only ServerOS and ServerAvatar take a safety copy before a restore. Both ideas are already in Stackstead.

**Gaps this study shows in Stackstead:**
- **A Postgres inside an app is copied as files while it runs.** The dump-first care of #1439 covers only MySQL/MariaDB. Coolify, Dokploy and ServerOS all dump it in place. Filed as **#1559**, priority high.
- ServerAvatar's everyday database tools are worth comparing against Stackstead's database page: users limited to a host, a firewall that closes itself, uploading a `.sql` file, a web database tool with sign-in done for you. This is not checked yet; it is the next thing to compare, not a decision.

## What the references do badly, so Stackstead must not

- A password changed in the screen but not in the database (Coolify).
- A restore over the live database that is not in one transaction and does not stop the apps (Dokploy).
- A backup that leaves database data out (CapRover), or copies a running database's files (Dokku's server backup, Zeabur's K8up volume copies, and Stackstead's own Postgres app parts until #1559).
- A new image tag on old data with no warning (Coolify, Dokploy, Kamal, CapRover).
- A public port bound to every address by default (Dokku `expose`).

## ServerAvatar's everyday tools against Stackstead (compared 2026-12-08)

ServerAvatar is a hosting panel. It installs one database server on the machine and lets a person do everything by hand. Stackstead runs each database in its own container on a private network, makes a login for each app, and does risky things on a copy first. So some gaps below are gaps, and some are deliberate differences.

| ServerAvatar tool | Stackstead today |
|---|---|
| Extra users per database, with their own passwords | One login per linked app, made and checked hourly; a password change switches to a second login so the app is never cut off (`internal/databases/users.go`, `password.go`). **No free-form extra user** (e.g. a read-only one for reports). |
| A user limited to localhost, an IP range or anywhere; firewall opened and closed for them | **Different by design:** nothing is open to the internet; a developer connects through `stackstead db connect` (a tunnel with limits and an Activity record, `internal/api/tunnel_handlers.go`). No public port and no IP allowlist. |
| Change the root password | **Not offered.** Stackstead makes the password; admins can reveal it (recorded). |
| Upload a `.sql` file (chunked, cleaned of owners and definers) | **Not offered** from the dashboard. Data comes in by import from another product, a compose import, "Make it a managed database", or a restore. |
| Download an export | **No download button.** Backups are restore points; the Download kit lets a person pull one out by hand. |
| Adopt existing databases where they are | **Different by design:** data is copied into a new managed part; nothing is taken over in place. |
| phpMyAdmin / Adminer with sign-in done | **No browser database tool.** "Look inside" answers read-only questions for Postgres (`internal/agent/dbquery.go`); for MariaDB/MySQL only the 15-minute change window exists, no table browsing. |
| Safety backup before a restore | **Stronger:** a restore goes to a test copy with checks first, then Apply with Undo for 7 days. |
| Retention counts only verified backups | **Different:** keep hourly/daily/weekly/monthly; a lower keep asks first; restore tests run on schedule. Not tied to retention. |
| Leave a database out of a site's backup | **Not offered.** |
| Several databases on one server | **Yes, per part:** "Add a database" (Postgres only), each with its own `DATABASE_URL_<NAME>`. |

**What a person running a business on Stackstead would most likely miss** (candidates, not decisions):
1. uploading a `.sql` file into a database, and downloading one out;
2. an extra login, especially a read-only one for reports or a contractor;
3. browsing MariaDB/MySQL tables the way Postgres can be looked inside.

Changing the root password, public ports with IP allowlists, adopting in place, and a phpMyAdmin-style tool are things Stackstead does another way on purpose. Each would need the owner's word before it changed.
