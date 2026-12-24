---
title: Backups
description: Back up every service's database, files and settings to S3-compatible storage, see what is protected, restore into a test copy before anything live changes, go back to any second of a PostgreSQL database, and keep the recovery kit.
---

**What you will do:** add a storage, let every service back up on its own, read what is protected, restore a service into a test copy and swap it in, and keep the recovery kit somewhere safe.

## How backups work

- **The service is what is backed up**, in up to three parts: its **database** (a dump: `pg_dump` for PostgreSQL, the RDB file for Redis; see [What a database dump holds](#what-a-restore-keeps-of-a-database)), its **files** (every volume it has) and its **settings** (its settings and what its last deploy runs, variables included).
- **Your servers do the backing up**, with restic, a well-known open-source backup program. Each backup is encrypted, and only the changes since the last one are sent.
- **Every backup is locked with one key** before it leaves a server. Your servers hold it, each in a form only that server can open. The control server never can read it. You hold it in the **recovery kit**.
- **Each storage gets its own copy.** With two storages, one that fails leaves a backup **in one place only**, never lost, and Stackstead tells you.

## Before you start

- You are an **owner or admin** to add storages and change policies. Developers can start a backup and restore into a test copy. Viewers can see everything but change nothing.
- You have a bucket at an S3-compatible provider: Backblaze B2, Cloudflare R2, Wasabi, AWS S3 or MinIO, and a key for it (an access key ID and a secret key) that can read and write that bucket. Make them in your provider's console. For two copies, make a bucket at a second provider too.
- At least one server is online: the first storage test makes the backup key on it.

## Add a storage

1. Open **Backups**, then **Schedule and storage**, and choose **Add storage**.
2. Enter a **Name** (for example `B2 main`), the provider's **Address** (for example `s3.eu-central-003.backblazeb2.com`), the **Bucket**, and the **Region** if your provider asks for one.
3. Paste the **Access key ID** and the **Secret key**. The secret key is stored sealed and never shown again.
4. Optional: the **Size limit** you set with your provider. You are warned at 80% and alerted at 95%.
5. Choose **Save and test**. One of your servers opens the bucket, starts the backup store in it, and measures it.

## What you should see

- The storage shows **Working**.
- The first time, Stackstead makes the backup key and the **Daily** policy: every day at 03:00 UTC, keeping 7 daily, 4 weekly and 6 monthly restore points. Every service follows it, and every new service does too.
- Within a minute, each service that has been deployed has its first backup. A part never deployed has nothing to back up yet, so it is left until its first deploy. **Backups** lists each app under **What is backed up**, with when its last backup finished. An app that needs you says why there: a part is late, or is not in every storage of its policy.

## Read what is protected

**Coverage** lists every service with a state:

- **Covered**: every part has a fresh copy in every storage.
- **In one place only**: the newest copy reached some storages, not all. Nothing is lost; the reason is shown.
- **Late**: nothing has been backed up for 26 hours (or the last three hourly backups failed).
- **Failing**: the last backup failed, with restic's reason in plain words.
- **Not backed up**: it follows no policy, or its first backup is on its way.

"Fresh" means within 26 hours for a daily policy and 3 hours for an hourly one. A schedule alone never counts: only a backup that finished does.

## Policies

Open **Backups**, then **Schedule and storage**, to add a policy or change one. On a service's **Backups** section, an admin chooses its policy. A database backs up its dump and settings; an app backs up its files and settings.

A policy has a **Name**, a schedule, the **keeps**, and the **Storages** it sends to.

- **Runs**: **Every day** (tick **On** the days it runs; all days by default), **Every few hours** (**Every** 1, 2, 3, 4, 6 or 12 hours), **Every week** (**On** one weekday), or **Every month** (**On the** day of the month, 1st to 28th, or **Last day**). Times are in UTC: **At (UTC)**, and for a daily policy an optional **And at (UTC)** for a second backup in the day (twice a day).
- **Keeps** are how many restore points of each kind stay: **Hourly**, **Daily**, **Weekly** and **Monthly**. Points you keep for good are never removed. A daily policy with two times keeps one point a day unless you also keep hourly points: the daily keep holds the later of the two.
- **Keeps are never lowered quietly.** A save that would remove restore points says how many ("This keeps fewer restore points than before.") and asks first: choose **Keep fewer** to go on.

Files are copied while the app runs. That is fine for uploads and media. If an app keeps a database in a file (SQLite), a copy can catch it mid-write: its Backups section says so. Use a database service for data like that.

**MySQL and MariaDB run as an app part** (a WordPress site's database, for example) are dumped before their files are copied. Stackstead runs `mariadb-dump` or `mysqldump` in the part's own container, in one transaction, and writes the result to `stackstead-dump.sql` in the data folder (`/var/lib/mysql`, or `/bitnami/mariadb` or `/bitnami/mysql` for Bitnami's images), so every restore point holds a whole copy of the databases beside the files. The password never leaves the container.

- A restore brings the data folder back. If the database does not start from the copied files, load the dump into a fresh one: `mariadb -u root -p < stackstead-dump.sql`.
- **Bitnami images keep their data one folder down.** Bitnami's MariaDB and MySQL mount the volume at `/bitnami/mariadb` (or `/bitnami/mysql`) and keep the databases in its `data` folder. `stackstead-dump.sql` is written in the mounted folder itself, beside `data`, not inside it. Look for it there after a restore.
- If the dump fails (a wrong root password, an image with no dump program), the backup fails and says why; no restore point is made that may not restore.
- A part that is stopped is copied without a dump: a stopped database's files are whole.
- The dump takes about as much disk as the data. It is replaced at each backup.
- A server whose helper is older than 1.9.0 copies the files without a dump; Coverage then says the copy may not restore, until the helper updates.

**PostgreSQL run as an app part** (an app's own `postgres`, `postgis`, `pgvector`, `timescaledb` or Bitnami `postgresql` image) is dumped the same way. Stackstead runs `pg_dumpall` in the part's own container (or `pg_dump` of its one database when the image's user is not a superuser) and writes `stackstead-dump.sql` into the data folder (`/var/lib/postgresql/data`, or `/var/lib/postgresql` from PostgreSQL 18; `/bitnami/postgresql` for Bitnami's image, beside its `data` folder as above; `/home/postgres/pgdata` for `timescaledb-ha`). The password never leaves the container.

- If the database does not start from the copied files, load the dump into a fresh one: `psql -U postgres -f stackstead-dump.sql postgres`. Lines that re-create a role or database the fresh one already has fail harmlessly.
- Each database in the dump is whole on its own; two databases are not taken at the same instant.
- **TimescaleDB, a PostgreSQL add-on, needs two extra steps.** Loading its dump with plain `psql` can lose rows without a clear error. In a test with compressed data, 21 of 2,000 rows were missing and the only sign was one line, `could not find hypertable`, among the harmless "role already exists" lines. This order loaded every row. Use a fresh database from the same TimescaleDB image, so the add-on has the same version:
  1. Make the app's own database. Its name is on the `CREATE DATABASE` line of the dump (here `shop`): `psql -U postgres -c "CREATE DATABASE shop"`
  2. In that database, run `psql -U postgres -d shop -c "SELECT timescaledb_pre_restore();"`
  3. Load the dump: `psql -U postgres -f stackstead-dump.sql postgres`
  4. In that database again, run `psql -U postgres -d shop -c "SELECT timescaledb_post_restore();"`

  Run steps 2 and 4 in the app's own database, not in `postgres`: in `postgres` they change nothing that matters and rows go missing. The steps can be separate `psql` runs, as above, or one session. For one session, put this in `restore.sql` and run `psql -U postgres -f restore.sql postgres`. The second `\connect` is needed because the dump moves between databases while it loads:

  ```sql
  \connect shop
  SELECT timescaledb_pre_restore();
  \i stackstead-dump.sql
  \connect shop
  SELECT timescaledb_post_restore();
  ```

  Errors that say `database "shop" already exists` or `role "postgres" already exists` are harmless. The copied files are not affected: this only matters when you load the dump by hand.
- **A dump from a recent PostgreSQL minor version (17.6 and later, and the matching fixes in older lines) starts with `\restrict` lines.** An older `psql` cannot read them and prints errors. Load the dump with a `psql` of the same release or newer, or delete the `\restrict` and `\unrestrict` lines first.
- The rest is as for MySQL above: a failed dump fails the backup, a stopped part is copied as files, and a helper older than 1.11.0 copies without a dump.

**ClickHouse run as an app part** (the `clickhouse/clickhouse-server` image, which analytics apps such as Countlytics, Plausible or Umami use) is backed up with ClickHouse's own `BACKUP` command before its files are copied, since ClickHouse merges its data files in the background and a plain copy can catch them half-merged. Stackstead runs it in the part's own container, as the image's `CLICKHOUSE_USER` (or `default`), and writes every database but ClickHouse's own `system` to `backups/stackstead-dump.zip` in the data folder (`/var/lib/clickhouse`). The password never leaves the container.

- If ClickHouse does not start from the copied files, or a table is missing rows, load the backup into a fresh one: put `stackstead-dump.zip` in the `backups` folder of its data folder and run `clickhouse-client -q "RESTORE ALL FROM File('stackstead-dump.zip')"`.
- The backup needs about as much free disk as ClickHouse's data takes; the backup fails, saying how much, when there is not enough.
- The rest is as for MySQL above: a failed backup fails the restore point, a stopped part is copied as files, and a helper older than 2.3.1 copies without a backup.

**ClickHouse databases Stackstead runs** are backed up with ClickHouse's own `BACKUP` into the `backups` folder of their data volume, sent to the storage and removed. The rows of each table are read from the backup itself and kept with the restore point. A restore loads it into a fresh copy in two steps (the tables, then their data, with background merges held until the rows are counted), makes your apps' users again, and checks that every table is there with the same rows. A view's rows are counted as its own; a `Memory` table must be there, but its rows are not compared, since it loses them at every restart. The backup needs free disk about the size of the data.

**MariaDB and MySQL databases Stackstead runs** are backed up by a dump in one transaction, counted as it streams (tables, views, routines, triggers, events), and stored as the restore point. A restore loads it into a fresh copy, makes your apps' users again and reads every table.

- **A single value can be at most 16 MB.** The database refuses a larger one with its own error ("max_allowed_packet") when the app writes it. A backup writes each row as one statement, twice the size of its binary values, so this limit is what lets every backup load again, even into a 512 MB copy.

## Restore

1. Open the service (or database), then **Backups**. **Moments you can go back to** lists every backup.
2. Choose **Restore** on the moment you want, tick what to restore, and choose **Restore into a test copy**. An app's linked databases are restored with it.
3. The restore page shows each step. The copies run on a network of their own: an app's copy reaches the database's copy by the address it already uses, never the live database. No release step or schedule runs.
4. When it is **Ready to look at**, open the copy's address. Sign in with the user name `restore` and the password shown on that page. **The password is shown once**: note it before you leave the page.
5. Read the **Checks** (the app started and passed its health check; the database restored, with each table's rows).
6. To use it, an admin chooses **Apply**. An undo point is taken first. Then the copies stop, and the live services move to the restored data through a normal deploy. Services that share a volume with it switch too; the dialog names them.
7. To throw it away, choose **Discard**. A copy nobody applies or discards is removed after 24 hours.

If you restored the **settings** too, they come back as changes waiting to deploy, for you to review.

**Undo:** for 7 days after an apply, an admin can choose **Undo** on the restore page. The services go back to the data they had before.

**Replace directly:** an admin can skip the test copy with **Replace the live data directly**, after typing the service's name. An undo point is taken first, and the old data is kept 7 days for Undo. Use it only when the live data is clearly broken.

### What a restore keeps of a database

A PostgreSQL dump (the nightly backup, and the snapshot taken before a release step, an upgrade or a change window) is one database, the one Stackstead made (named `app` unless you chose another), with every schema in it. **Other databases** on the same PostgreSQL are not in it. [Going back to any second](#going-back-to-any-second) does cover them: it copies the whole PostgreSQL.

**A restore keeps the roles your app made itself, and who owns each table.** The roles are made again in the copy, and each table, view and schema comes back owned by the role it had. Apply moves them to the live database with the data. Nothing needs doing by hand.

The restore's **Checks** has a line, "keeps its tables' owners", that says how it went, and it says so **before you choose Apply** when it did not go fully:

- **Yes**: every owner came back.
- **Yes**, with "Made without a login, as none was found to copy": a role was made but had no login to copy. If the app signs in as one of them, set its password again.
- **Not kept** ("Restored without the app's own owners…" with the reason): the tables came back owned by the database's own login (`app` unless you chose another), so the app's own role may not reach them. Read the reason before you choose Apply.

A restore from a backup made before 1.6.1 is checked to start and open only; the line is left out when the backup did not record owners.

## Going back to any second

A PostgreSQL database can go back to **any second of the last 7 days**, not only to last night. Use it after a bad migration or a mistaken import at 16:00, when last night's backup would lose a day.

### What is sent, and where

- **Every change is sent as it happens.** PostgreSQL writes each change into its log (WAL). It copies each finished log file into a folder on the server. The server's helper sends each file with WAL-G, an open-source tool for PostgreSQL, and removes it only once the storage confirms it.
- **At most about a minute is at risk.** While there are writes, a file is finished at least once a minute.
- **It goes to one storage**: the first storage of the backup policy that covers the database. A database on no policy cannot go back to any second, and Backups says so.
- **Once a night**, after the nightly backups, a **base backup** (a whole copy) is taken. Going back starts from the newest base backup before the second you choose, then replays the changes after it.
- **It uses storage.** It keeps the changes and base backups of the last 7 days.

### The key stays on your servers

- **The changes are encrypted** on your server before they leave it, with a key made from the workspace's backup key.
- **No storage secret and no key is ever inside the database's container.** PostgreSQL only copies files into a folder. The helper, outside the container, holds the key and the storage's secret, and only while it sends.
- **The control server never has the key**, and neither does a test copy.
- **Restoring keeps them apart too.** WAL-G fetches the base backup and the changes on its own, with PostgreSQL not running. PostgreSQL then replays them with no network and no key.

### Turn it on

New PostgreSQL databases keep every change from their first start. For a database made before, an admin opens its part on the app's map and chooses **Turn on** under **Going back**.

- It **restarts the database once**, for a few seconds. Its data stays as it is.
- **Going back starts after that night's base backup.** Until then, Backups says "Going back to any second starts after tonight's backup."

### How far back you can go

Backups shows a line under the app for each PostgreSQL. The part panel's **Going back** shows the same.

- **Green**: "PostgreSQL: any second since Thu 19 Nov 02:00 · last sent 40 seconds ago."
- **Amber**: "PostgreSQL: any second from Thu 19 Nov 02:00 to 14:20 · sending stopped 12 minutes ago."

How it is measured:

- **The newest second is the last change the storage confirmed**, never "now". A change still on the server does not count.
- **The oldest second** is where the oldest kept base backup finished, at most 7 days back.
- **Times are in your time zone.**

### Name a moment

Before a migration or an import, open the database's part and choose **Name this moment** (developers and up). Give it a name, such as "Before the import".

- Stackstead marks the place in the database's changes.
- It waits until that place is **safely sent** ("Waiting until it is safely sent…"), at most 2 minutes. A moment is never stored before then.
- Stackstead also names one itself before each deploy's release step ("Before deploy a41c9e2", **by Stackstead**). The deploy waits for it for at most 2 minutes, then goes on without it and says so in its steps.
- Each moment says how long it stays **reachable**: 7 days. After that it shows as "No longer reachable" for a day, then goes.

### Restore to a second or a moment

1. Open the database on **Backups**, and choose **Restore** on a backup.
2. Under **When**, choose **This backup**, **A moment you choose**, or **A named moment**.
3. For a moment you choose, enter a date and a time to the second, in your time zone. The dialog shows the same second in UTC.
   - The copy holds the data **as of then**, not what was written after it.
   - A second outside the window is refused before anything starts: "That is before the oldest second you can reach (…)." or "That is after the newest second sent (…)."
4. Choose **Restore into a test copy**. From there it is a restore like any other: look at the copy, then **Apply** with its undo point, or **Discard**.

Things to know:

- **Nothing changed after the last change sent.** If the second you chose is later than the database's last change, the copy is built up to that last change. The check says so: "Nothing changed after 14:02:11, so the copy is the same as at 14:31:58."
- **A named moment is exact.** If its place cannot be found in the changes, the restore fails and says so. It never stops somewhere else.
- **It needs room on the server.** The disk must hold the copy, the changes to replay, and a tenth of the disk spare, so live keeps running. If it cannot, the restore says how much it needs and starts nothing.
- **Files and Redis come from the nightly backup** before the second, when they are restored with it.
- **A test copy never keeps or sends its own changes.** It can never write into the live database's.
- **Applying starts afresh.** After you apply the restore, or Undo, the database starts a new stretch of changes with a base backup at once. Going back to a second before the restore still works.

### When sending stops

Data is at risk, so this wakes you. The alert says how far back you can still go: "Telema's PostgreSQL stopped sending its changes, 12 minutes ago. You can still go back to any second up to 14:20, but not after." It gives the likely cause, such as the storage refusing the key. It clears when sending catches up.

**Changes piling up in PostgreSQL** means one of two things. Either PostgreSQL cannot copy its changes into the server's folder, or its own log folder (`pg_wal`) passed 2 GB. Either fills the database's disk. Check the server's free disk, and use **Ask why**.

### The disk guard

When sending has stopped long enough to fill the server, **keeping the database running wins**. The helper removes the changes waiting on the server, unsent, when either of these holds:

- 2 GB of them wait;
- or the disk is 90% full and a change has waited over 5 minutes.

What happens then:

- The alert and Activity say where going back now ends: "To keep Telema's PostgreSQL running, Stackstead stopped keeping its changes at 15:42 UTC. You can go back to any second up to 14:29 UTC, but not after, until sending works again."
- Once sending works again, a new stretch starts with a base backup at once.
- The seconds in between cannot be gone back to.

## Restore tests

Stackstead checks that your backups can be restored, by itself. Each week (or month, or never: **Settings, Backups, Test a restore**; owners and admins choose) it restores the newest backup of every protected database and volume into a throwaway copy and checks it.

- **What it does:** the copy starts, opens, and holds what the backup recorded it saved (a database's tables, Redis keys, a volume's files). A backup made before Stackstead recorded this is only checked to start and open.
- **What it never does:** it gets no address, so nobody can reach it. It never reads or touches live data. It is removed as soon as it is checked, and any copy left behind by a restart is removed when the control server starts.
- **When:** two hours after the latest daily policy's time, in the workspace's time zone, or 04:00 when only hourly policies exist. Parts over 20 GB are tested monthly even when the choice is weekly.
- **What you see:** **Backups** shows the last result, how many parts passed, and when the next run is. A failed test is data at risk and wakes you, with the reason. **Skipped** is not a failure: the server did not have room, or you were restoring that part yourself. It says why, and the test runs again next time. If nothing has passed for 35 days, you are told.

## When you delete an app

Deleting an app (its **Settings**, **Stop or delete**, **Delete**) asks what happens to its backups. Nothing else in Stackstead brings back a deleted app, so the default keeps them.

- **Keep its backups for 30 days** (the default). The dialog says until when. **Backups** lists the deleted app under **Deleted apps** until then, with **Restore into a new app**. After 30 days its restore points are deleted from the storage, and Activity says so.
- **Delete its backups now.** A second step names every restore point that goes (how many, how big, of which parts, in which storage) before anything is deleted. They are removed from the storage within a minute, and the storage frees their space at once. They cannot be restored afterwards.

**Restore into a new app** (owners and admins) makes a new app as the deleted one was: its environments, parts, settings and variables. It never reuses the deleted app, and asks for another name when an app already has its name. Its databases are new, with new passwords, and its data goes back in from its newest backups: files into its volumes, Redis data in place, then PostgreSQL's data once the database has started. Secrets come back by name only, as variables to set: an app that needs one starts once you set it and deploy. Its own domains are not moved; add them to the new app.

While they are kept, the bucket's README names the deleted app's parts and says until when, so you can also restore them by hand.

## Keep a restore point for good

On **Runs**, or a service's **Backups**, an admin chooses **Keep for good** on a backup. Retention never removes it.

## The recovery kit

If every server that holds the key were lost, only the recovery kit could open your backups.

1. An **owner** opens **Backups**, then **Schedule and storage**, finds the recovery key and chooses **Show recovery key**. Showing it is kept in Activity.
2. The browser makes a one-time lock, a server locks the key to it, and only your browser opens it. Choose **Download kit**.
3. Keep the file somewhere other than Stackstead and its servers: a password manager, or a printed copy somewhere safe.

The kit holds the key, where the backups are, and the restic commands to list, restore files, and get a database dump or a service's settings back by hand, without Stackstead.

## Stackstead's own backup

An instance admin opens **Settings**, **This installation**, and chooses a storage for **Stackstead's own backup**, preferably at another provider than the workspaces' backups. Every hour the control server backs up its database and its data folder there, keeping 48 hourly and 30 daily copies. **Get the platform recovery kit** gives the platform backup key and the master key: with them, a new server can be made into this Stackstead again.

## When something goes wrong

- **The storage test says the access key does not exist, or access is denied.** The key or bucket is wrong, or the key cannot write that bucket. Make a new key with read and write access to it and save the storage again.
- **"Waiting for another server to share the backup key."** A server joined after the key was made. It gets the key within a minute once a server that holds it is online.
- **"No server of this workspace is online to make the backup key."** Start a server's helper, then test the storage again.
- **The storage test warns about a bucket rule.** The test reads the bucket's lifecycle (expiry) rules. A rule that expires or deletes objects under `stackstead/` silently breaks backups: once the bucket removes their files, the restore points that need them cannot be restored. The storage still works today, so Stackstead warns and leaves the decision to you. Remove the rule, or limit it so it leaves `stackstead/` alone, then test the storage again. AWS S3, Cloudflare R2, Backblaze B2 and MinIO answer this question. If your provider does not, or the key may not read the rules, the test says "Could not check expiry rules": check by hand that nothing deletes `stackstead/`.
- **A storage is nearly full.** Raise the limit with your provider (and in Stackstead), or keep fewer restore points in the policies that use it.
- **"Not enough room" on a restore.** The server needs the restore point's size plus 20% free. Free some space, then restore again.
- **"That is after the newest second sent."** The changes after that second have not reached the storage yet. Wait a minute and try again; if the line on Backups is amber, sending has stopped (see the alert for why).
- **"cannot go back to any second until its first base backup, tonight."** It was turned on today. Going back starts after that night's base backup.

## What is next

- Get told about failures by email or Telegram: [Notifications](/notifications/).
- Changing the key comes later.
