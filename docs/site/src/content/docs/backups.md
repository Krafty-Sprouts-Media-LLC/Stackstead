---
title: Backups
description: Back up every service's database, files and settings to S3-compatible storage, see what is protected, restore into a test copy before anything live changes, and keep the recovery kit.
---

**What you will do:** add a storage, let every service back up on its own, read what is protected, restore a service into a test copy and swap it in, and keep the recovery kit somewhere safe.

## How backups work

- **The service is what is backed up**, in up to three parts: its **database** (a dump: `pg_dump` for PostgreSQL, the RDB file for Redis), its **files** (every volume it has) and its **settings** (its settings and what its last deploy runs, variables included).
- **Your servers do the backing up**, with restic, a well-known open-source backup program. Each backup is encrypted, and only the changes since the last one are sent.
- **Every backup is locked with one key** before it leaves a server. Your servers hold it, each in a form only that server can open. The control server never can read it. You hold it in the **recovery kit**.
- **Each storage gets its own copy.** With two storages, one that fails leaves a backup **in one place only**, never lost, and Stackstead tells you.

## Before you start

- You are an **owner or admin** to add storages and change policies. Developers can start a backup and restore into a test copy. Viewers can see everything but change nothing.
- You have a bucket at an S3-compatible provider: Backblaze B2, Cloudflare R2, Wasabi, AWS S3 or MinIO, and a key for it (an access key ID and a secret key) that can read and write that bucket. Make them in your provider's console. For two copies, make a bucket at a second provider too.
- At least one server is online: the first storage test makes the backup key on it.

## Add a storage

1. Open **Backups**, then **Storage**, and choose **Add storage**.
2. Enter a **Name** (for example `B2 main`), the provider's **Address** (for example `s3.eu-central-003.backblazeb2.com`), the **Bucket**, and the **Region** if your provider asks for one.
3. Paste the **Access key ID** and the **Secret key**. The secret key is stored sealed and never shown again.
4. Optional: the **Size limit** you set with your provider. You are warned at 80% and alerted at 95%.
5. Choose **Save and test**. One of your servers opens the bucket, starts the backup store in it, and measures it.

## What you should see

- The storage shows **Working**.
- The first time, Stackstead makes the backup key and the **Daily** policy: every day at 03:00 UTC, keeping 7 daily, 4 weekly and 6 monthly restore points. Every service follows it, and every new service does too.
- Within a minute, each service has its first backup. **Backups**, **Coverage** shows each service **Covered** when every part has a fresh copy in every storage of its policy.

## Read what is protected

**Coverage** lists every service with a state:

- **Covered**: every part has a fresh copy in every storage.
- **In one place only**: the newest copy reached some storages, not all. Nothing is lost; the reason is shown.
- **Late**: nothing has been backed up for 26 hours (or the last three hourly backups failed).
- **Failing**: the last backup failed, with restic's reason in plain words.
- **Not backed up**: it follows no policy, or its first backup is on its way.

"Fresh" means within 26 hours for a daily policy and 3 hours for an hourly one. A schedule alone never counts: only a backup that finished does.

## Policies

Open **Backups**, then **Policies**, to add a policy (for example **Hourly** for a busy database, keeping 24 hourly points) or change one. On a service's **Backups** section, an admin chooses its policy. A database backs up its dump and settings; an app backs up its files and settings.

Files are copied while the app runs. That is fine for uploads and media. If an app keeps a database in a file (SQLite), a copy can catch it mid-write: its Backups section says so. Use a database service for data like that.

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

## Restore tests

Stackstead checks that your backups can be restored, by itself. Each week (or month, or never: **Settings, Backups, Test a restore**; owners and admins choose) it restores the newest backup of every protected database and volume into a throwaway copy and checks it.

- **What it does:** the copy starts, opens, and holds what the backup recorded it saved (a database's tables, Redis keys, a volume's files). A backup made before Stackstead recorded this is only checked to start and open.
- **What it never does:** it gets no address, so nobody can reach it. It never reads or touches live data. It is removed as soon as it is checked, and any copy left behind by a restart is removed when the control server starts.
- **When:** two hours after the latest daily policy's time, in the workspace's time zone, or 04:00 when only hourly policies exist. Parts over 20 GB are tested monthly even when the choice is weekly.
- **What you see:** **Backups** shows the last result, how many parts passed, and when the next run is. A failed test is data at risk and wakes you, with the reason. **Skipped** is not a failure: the server did not have room, or you were restoring that part yourself. It says why, and the test runs again next time. If nothing has passed for 35 days, you are told.

## Keep a restore point for good

On **Runs**, or a service's **Backups**, an admin chooses **Keep for good** on a backup. Retention never removes it.

## The recovery kit

If every server that holds the key were lost, only the recovery kit could open your backups.

1. An **owner** opens **Backups**, then **Recovery key**, and chooses **Show recovery key**. Showing it is kept in Activity.
2. The browser makes a one-time lock, a server locks the key to it, and only your browser opens it. Choose **Download kit**.
3. Keep the file somewhere other than Stackstead and its servers: a password manager, or a printed copy somewhere safe.

The kit holds the key, where the backups are, and the restic commands to list, restore files, and get a database dump or a service's settings back by hand, without Stackstead.

## Stackstead's own backup

An instance admin opens **Settings**, **This installation**, and chooses a storage for **Stackstead's own backup**, preferably at another provider than the workspaces' backups. Every hour the control server backs up its database and its data folder there, keeping 48 hourly and 30 daily copies. **Get the platform recovery kit** gives the platform backup key and the master key: with them, a new server can be made into this Stackstead again.

## When something goes wrong

- **The storage test says the access key does not exist, or access is denied.** The key or bucket is wrong, or the key cannot write that bucket. Make a new key with read and write access to it and save the storage again.
- **"Waiting for another server to share the backup key."** A server joined after the key was made. It gets the key within a minute once a server that holds it is online.
- **"No server of this workspace is online to make the backup key."** Start a server's helper, then test the storage again.
- **A storage is nearly full.** Raise the limit with your provider (and in Stackstead), or keep fewer restore points in the policies that use it.
- **"Not enough room" on a restore.** The server needs the restore point's size plus 20% free. Free some space, then restore again.

## What is next

- Get told about failures by email or Telegram: [Notifications](/notifications/).
- Point-in-time restore for PostgreSQL and changing the key come later.
