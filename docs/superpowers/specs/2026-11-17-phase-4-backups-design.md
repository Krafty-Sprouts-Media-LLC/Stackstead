# Phase 4 design: Backups

Status: draft for the owner's approval (2026-11-17). This builds on the platform design (`2026-11-05-stackstead-platform-design.md`, "the spec"; section 5.8 is backups) and the Phase 3 design (`2026-11-09-phase-3-build-from-git-design.md`). Where this document is different, it says so, and this document wins. The screens are drawn in `redesign/v3/` (backups.html, backup-runs.html, backup-policies.html, backup-storage.html, backup-key.html, backup-states.html, service-backups.html, project-backups.html). Anything drawn there that this document does not build is parked in an issue (section 14).

Decisions are marked **owner** (the owner chose it) or **my call** (the owner can overturn it while reading).

## 1. Intent

Phase 4 makes sure that every service's data can be brought back, after a bad deploy or a deleted table, and that the owner knows at a glance when it can't. A lost server is covered in Phase 4 by the recovery kit, by hand; a guided rebuild on a new machine is #252 (**owner**: filed for later). Restores in Phase 4 go back to the service's own server.

**The problem.** Dokploy's backups cover databases only, fail without anyone noticing, and nobody ever tests a restore. The spec's phrase for the fear: the "B2 quota full" morning, where the backups stopped weeks ago and nobody was told.

**Success** is the acceptance run in section 13: a service with a database and a volume is backed up on schedule to two storages, one storage breaks and the screen says "in one place only", an email and a Telegram message arrive, and a restore into a test copy is checked and swapped in, with an undo.

## 2. Goals, non-goals, anti-goals

**Goals (owner: "option A, the essential cut", spec 11 item 4):**
- Back up each service's three parts: the database (a dump), the volumes (files), and the settings.
- Policies: a schedule and how many restore points to keep, attached to services; new services get the default policy.
- Storages: any S3-compatible bucket (Backblaze B2, Cloudflare R2, Wasabi, AWS, MinIO), with a "Test connection".
- One or more storages per policy, **each written separately**, so when one fails the screen says the backup is "in one place only" (**owner**).
- Runs: every run recorded, with size, time and the reason it failed.
- **Keep a restore point for good**, so retention never removes it (**owner**).
- Restore: choose a point, restore into a test copy, check it, swap it in with an undo. Replacing the live service directly is offered, marked high risk.
- The key that encrypts backups is held by the helpers, never by the control server, with a recovery kit for the owner.
- The platform backs itself up every hour.
- Alerts when a backup fails or nothing has succeeded in 26 hours, by email (SMTP) and Telegram.
- Show how much each storage holds, with an optional limit and a warning before it fills.

**Non-goals (later, filed):**
- Weekly restore tests (drills): #248, Phase 8.
- Point-in-time restore for PostgreSQL (WAL archiving): #249.
- Your own checks on a restore test: #250.
- Changing the recovery key: #251.
- A guided rebuild of everything on a new machine: #252.
- Alerts for anything other than backups, alert rules, routing by severity, webhooks: Phase 5 and later (spec 5.9).
- Pausing an app while its volumes are copied (section 6.3): #254.
- Sending the before-deploy snapshot to the storages: #253. Phase 3's local snapshot before a release step stays as it is.
- Restoring onto a different server: with #252.

**Anti-goals (what would make this a failure even if it works):**
- A backup that says "succeeded" but can't be restored. Every run ends with restic confirming the snapshot exists; the test copy is the proof.
- The control server able to read backup data. It never holds the key.
- A failure nobody hears about. Every failure reaches the hub, Home, Activity, and the channels.
- Backups that slow the apps down. Jobs run with CPU and memory caps and one at a time per server.
- Retention deleting the only good copy. Points kept for good, and the newest successful point of each part, are never removed.

## 3. Words on screen

- **Backup:** one run for one service to one storage.
- **Restore point:** what a successful backup leaves; it has up to three parts.
- **Storage:** where backups go (a bucket). The code may say "destination"; the screen says "storage".
- **Policy:** when to back up, how many points to keep, and which storages.
- **Test copy:** a hidden copy of a service, restored from a point, to look at before anything live changes.
- **Recovery kit:** the backup key and the steps to use it without Stackstead.

## 4. Engine (owner: "A")

- **restic**, run by the helper in the official image, pinned by version and digest (`restic/restic:<version>@sha256:<digest>`), like Railpack in Phase 3. Renovate keeps the pin current a week after each release. A helper that can't pull the pinned digest refuses to run backups and says why.
- Each job is a short-lived container (`--rm`), with:
  - only the volumes that service uses mounted, read only, at `/data/<volume name>`;
  - CPU capped at 1 core and memory at 512 MB (my call), at low IO priority;
  - the restic password and the storage's keys in two files in a fresh 0600 folder, mounted read only and deleted when the job ends (`RESTIC_PASSWORD_FILE`, `AWS_SHARED_CREDENTIALS_FILE`), never in environment variables, which `docker inspect` shows.
- **One restic repository per workspace per storage**, at `<bucket>/<prefix>/stackstead/<workspace id>`. Every snapshot is tagged `service:<id>`, `part:<database|volumes|settings>`, `run:<id>`, and `keep` when kept for good. restic deduplicates across all of a workspace's services in one storage.
- **Databases are dumped, not copied** (spec 5.8). The helper runs the dump inside the database's own container and streams it into restic's standard input, so no dump file touches the disk:
  - PostgreSQL: `pg_dump --format=custom` (the format Phase 3's release snapshots already use, so restore code is shared).
  - Redis: `redis-cli --rdb -`.
  - These are the two engines Stackstead has today (`internal/databases`). A new engine must bring its dump and restore commands before it can be backed up.
  - A database service's data volume is not copied as files; the dump stands for it.
- **Shared volumes** (my call). Volumes belong to an environment (`ss-vol-<env>-<name>`), so two services can use the same one. Each service's backup copies every volume it uses; restic stores the repeated files once, so a shared volume costs time, not space. Restoring a shared volume swaps it for every service that uses it, and the restore page names them before anything happens.
- **Settings** are the service's full settings as JSON, the same record a deployment keeps, **with variables readable inside the backup** (my call). The helper already receives them in plain form to run the service, and restic encrypts the backup with a key the control server doesn't hold. This lets the recovery kit bring back a service's configuration without Stackstead's master key. The control server sends it with the job; the helper streams it into restic.
- **Jobs on the helper** (proto): `JobBackup`, `JobBackupRestore`, `JobBackupForget` (retention, then prune), `JobStorageCheck` (test connection and size), `JobKeyWrap` (section 5). Their progress uses the existing job log (`TypeJobLog`).
- **One backup job at a time per server** (my call), queued in order; a run that waits more than 2 hours is marked "skipped: the server was busy" and counts as a failure for alerts.
- **Retention** runs after each successful backup for that service's snapshots (`restic forget --tag service:<id> --keep-hourly/daily/weekly/monthly --keep-tag keep`). Prune (freeing space) runs once a week per storage, on one online helper of the workspace, because it locks the repository.

## 5. The key (spec 5.8, unchanged in substance)

- **One backup key per workspace**: 32 random bytes, made by the first online helper when the workspace adds its first storage. It is the restic password for all the workspace's repositories.
- **Each helper has its own key pair for this** (P-256, made at join or on upgrade), separate from its TLS key (my call: a key that signs TLS should not also decrypt). It sends the public half to the control server.
- **Wrapped to each helper:** the backup key is encrypted to each helper's public key (ECDH P-256, HKDF-SHA256, AES-256-GCM) and the control server stores only those wrapped copies (`backup_key_wraps`: workspace, server, wrapped bytes). The control server can't open them.
- **A new helper** gets its copy from any online helper that already has one: the control server asks it to wrap the key to the new helper's public key. Until that happens, backups for services on the new server wait and say "waiting for another server to share the backup key".
- **If every helper that had the key is gone**, only the recovery kit can open the backups. The key screen says so in plain words, and asks the owner to keep the kit somewhere other than Stackstead.
- **Recovery kit:** offered once when the key is made (owner only), and again through "Show recovery key", which is logged in Activity. The browser makes a one-time key pair, sends the public half, a helper wraps the backup key to it, and the browser opens it. The control server relays bytes it can't read (my call; it is how "the control server never holds the key" stays true even here). The kit is a text file: the key, the storage addresses (without their secret keys), and the restic commands to restore data and settings by hand.
- Removing a server deletes its wrapped copy.

## 6. Policies, schedules and coverage

### 6.1 Policies
- A policy has a name, a schedule, retention, and one or more storages.
- **Schedule:** every hour, or every day at a chosen time (my call: these two cover the drawings; a cron field is not offered). Times are stored in UTC and shown in the viewer's time zone. Runs are spread with up to 10 minutes of random delay so a workspace's services don't all start at once.
- **Retention:** keep the last N hourly, daily, weekly and monthly points (restic's rules).
- **The default policy** is made with the first storage: "Daily", every day at 03:00 UTC, keep 7 daily, 4 weekly, 6 monthly, to that storage (my call). It is attached to every service that exists then and to every new service; the owner can change or detach it.
- A service has at most one policy. Its parts can be switched off one by one (for a cache like Redis, the owner may not want a dump).

### 6.2 Coverage
Each service's backup state, shown in the hub's matrix, on the service's Backups section, and on Home:
- **Covered:** every switched-on part has a successful point in every storage within its schedule plus a margin.
- **In one place only:** the newest point is in fewer storages than the policy names (**owner**).
- **Late:** nothing succeeded in 26 hours (or 3 hourly runs in a row failed, for hourly policies).
- **Failing:** the last run failed.
- **Not backed up:** no policy, or no storage yet.

### 6.3 Volumes are copied while the app runs
Files are copied live. For most apps (uploads, media) that is fine. An app that keeps a database in a file (SQLite) can be caught mid-write; the service's Backups section says so when a volume holds a `.db` or `.sqlite` file. Pausing during the copy is filed for later.

## 7. Storages

- **Fields:** a name, the endpoint, the bucket, the region, an optional folder (prefix), the access key ID and the secret key. The secret is sealed on the control server like other workspace secrets and sent only with the jobs that need it. The user creates and pastes it; Stackstead never asks for an account password.
- **Test connection** runs `JobStorageCheck` on one online helper: it writes, reads and deletes a small file, and initialises the repository if it's new. A storage can't be used until a test passes.
- **Size:** restic's size of the repository, updated after each prune and each check. An optional limit (in GB) gives a warning at 80% and a failure alert at 95% (my call: S3 has no common way to read a bucket's quota, so the owner types it).
- A storage in use by a policy can't be deleted. Deleting one never deletes the bucket's data; the screen says so.

## 8. Restore (spec 5.8)

A restore is a state machine, kept in the database (`restores`), so a control server restart picks it up where it was.

1. **Choose:** a restore point, which storage to read from, and which parts.
2. **Prepare a test copy:** a hidden service in the same environment, on the same server, named `<service>-restore-<6 letters>`.
   - **It can't touch live data** (my call). Test copies run on a private network of their own, with only the restore's other copies, so they can't reach the live databases. They never run a release step or a schedule.
   - **An app linked to databases** is restored as a set: the linked databases are restored too (on by default), and the app's copy is linked to the database copies. If the owner unticks a database, the app's copy has no database, and the page says so.
   - **Hidden means hidden** (my call). A test copy is a row in `services` that points to the service it restores (`restore_of`). Service lists, counts, search, Home, metrics, alerts and backup policies skip it; it appears only on its restore page. New volumes are made and filled from the point; a database test copy runs the same engine and version and loads the dump. It gets a temporary address (the existing sslip.io temporary addresses, `domains.Temporary`) behind a password (the proxy's existing basic auth), shown once. Before it starts, the helper checks free disk space (the point's size plus 20%) and refuses with numbers if there isn't room.
3. **Check:** automatic checks: the service's own health check passes, and for a database the restore finished without errors and lists its tables (PostgreSQL) or keys (Redis), with counts. The owner can open the address and look.
4. **Apply:** an undo point is taken first (a backup of the live service's chosen parts, tagged `undo`, kept 7 days). Then the live service is pointed at the test copy's volumes through a normal settings change and deploy (Docker volumes can't be renamed, so the swap is a change of which volumes the service uses). The old volumes stay, labelled, for 7 days, then are removed. Settings, if chosen, come back as staged changes for review, not applied at once (my call).
5. **Discard:** removes the test copy and its volumes.

**Replace directly** skips the test copy: undo point, stop, restore into the live volumes (or load the dump into the live database), start. It is marked high risk, needs an admin or owner, and asks them to type the service's name.

A test copy left alone is removed after 24 hours (my call), with a note in Activity.

## 9. The platform's own backup (spec 5.8, 5.2)

- Every hour, the control server backs up its own database (`pg_dump`) and its sealed secrets folder, with a restic binary built into its image at the same pinned version.
- It goes to **one storage set by the instance admin** in Settings, This installation, separate from workspaces' storages.
- It is encrypted with a **platform backup key**, made at first use and sealed with the master key on disk. The instance admin gets a platform recovery kit: that key, the master key (without it the restored database's sealed secrets can't be opened), and the steps (my call).
- Retention: 48 hourly, 30 daily.
- It shows as its own row, "Stackstead itself", in the hub, for instance admins only, and its failures alert instance admins.

## 10. Alerts and Notifications (my call, as agreed)

- **Settings, Notifications** (workspace, admins): channels of two kinds:
  - **Email by SMTP:** host, port, TLS mode, login, password (sealed), sender, recipients.
  - **Telegram:** bot token (sealed) and chat ID.
- **A test message must arrive before a channel is used:** "Send test" sends one; the channel is on only after it succeeds.
- **What sends a message in Phase 4:** a backup failed, a service is late (26 hours), a storage is nearly full (95%), and the platform backup failed (to instance admins, through the instance's own channel in This installation). Each message follows the four-field style (what happened, does it matter, what to do, the technical line) and links to the run.
- **Not noisy:** one message when a service starts failing, then at most one a day while it stays failing, and one "working again" message when it recovers.
- The same events show on Home ("needs attention"), in the bell, and in Activity, whether or not any channel is set up.
- Messages are sent by the control server, with a retry queue in the database; a channel that fails three times in a row is marked "not delivering" on the Notifications page.

## 11. Screens

From the drawings in `redesign/v3/`:
- **Backups** in the platform menu: the hub (coverage matrix with the platform row; runs; policies; storages with size and limit; the key). backups.html, backup-runs.html, backup-policies.html, backup-storage.html, backup-key.html, backup-states.html.
- **Service, Backups section:** coverage per part, restore points (with keep for good), Back up now, Restore. service-backups.html.
- **Project, Backups section:** the project's services' coverage. project-backups.html.
- **Restore:** the steps of section 8 as one page with a stepper.
- **Settings, Notifications** (new) and the platform backup in **Settings, This installation**.
- **Home:** backup problems join "needs attention", and a Backups number joins the numbers row.
- Drawn but not built now: restore tests (backup-tests.html, #248), and anything else the build finds; each gets an issue.

**Who can do what:** viewers see; developers run "Back up now" and restore into a test copy; admins and owners apply a restore, replace directly, and manage policies, storages and channels; only owners see the recovery key.

## 12. Data (new tables, migrations from 00019)

`backup_storages`, `backup_policies` (with `backup_policy_storages`), `service_backup` (service, policy, parts switched on), `backup_runs` (service, storage, part, status, started, finished, bytes, snapshot ID, error, kept-for-good), `backup_key_wraps`, `helper_backup_keys` (server, public key), `restores`, `notification_channels`, `notification_outbox`, plus the platform's `instance_backup` settings. Exact columns are the builder's.

## 13. Acceptance run

On the test server (or a local one), with two buckets (for example B2 and R2) created by the owner:
1. Add both storages; both tests pass. A recovery kit is offered.
2. A project with an app (a volume with files) and a PostgreSQL database. Both get the default policy; change it to hourly, both storages.
3. A run succeeds; the hub shows "Covered" for both; the restic repository has the three parts, tagged.
4. Break one storage's key. The next run shows "In one place only"; an email and a Telegram message arrive, once.
5. Fix it; a "working again" message arrives.
6. Delete a table and a file. Restore the last point of the app and its database into test copies (the app's copy can't reach the live database); open its address with the password; the checks pass; apply. The table and file are back; an undo point exists.
7. Keep a point for good; run retention; the point is still there.
8. Show the recovery key (logged); restore a file and the app's settings by hand with the kit's restic commands from a laptop.
9. The platform backup ran this hour and shows in the hub for the instance admin.
10. Read the control server's database and disk: no backup key in plain text anywhere.

## 14. Parked (issues)

#248 restore tests, #249 point-in-time restore, #250 your own checks, #251 changing the recovery key, #252 guided rebuild (and restoring onto another server), #253 before-deploy snapshot to the storages, #254 pausing an app during a volume copy. More alert kinds and channels come with Phase 5. Any drawn piece the build leaves out gets its own issue.
