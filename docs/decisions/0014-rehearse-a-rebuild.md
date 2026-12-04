# 0014: Rehearsing a control-server rebuild (#1307)

Date: 2026-12-03. Status: proposed in the PR that builds it.

## The question

Can a lost control server be rebuilt from Stackstead's own backup? It should be proven
before business apps move (#878's last step), on a spare machine, without touching the live
control server or anything it reaches. The real rebuild (#782, `install-control.sh
--restore-from`) stays as it is.

## What a rehearsal is

The installer runs it on a spare machine:

    sudo sh /root/release/install-control.sh --from /root/release --rehearse-from /root/kit.txt

with the storage's access keys in `STACKSTEAD_RESTORE_ACCESS_KEY_ID` and
`STACKSTEAD_RESTORE_SECRET_KEY`, as for the real rebuild. It refuses on a machine where
Stackstead is installed (the settings file or the service exists), and writes the marker
(below) before it installs anything. It:

1. **Installs the backup's version.** New platform backups carry a `version:<v>` tag. The
   installer asks the `stackstead-brain` it has which version made the newest backup
   (`rehearse version`, read without a lock). When it downloads releases, it fetches that one
   instead. Releases are private for now, so a rehearsal usually runs from a copied release
   (`--from`, as the rebuild does): if that release is another version, it stops and names the
   one to copy, unless `--version` says to go on with it. An older backup without the tag is
   rehearsed on the release given, and the report says so.
2. **Restores the database and the data folder (with the master key)**, using the same code as
   the real rebuild (`backups.PlatformRestore`), with restic's `--no-lock`. Without that flag,
   restic would write a lock file into the live backup bucket. The restored master key must be
   the kit's, as for a rebuild.
3. **Starts the control server program in rehearsal mode.** That means `stackstead-brain rehearse
   start`: the program opens the restored database, runs its migrations and opens the secrets
   with the restored key. It does **not** start `serve`, so none of the following start:
   - the dashboard;
   - the helper port;
   - any scheduler;
   - the certificate, DNS, mail, alert, backup, update or deploy loops.
4. **Checks and reports.** The checks are listed below. The report is printed and kept in
   `/var/lib/stackstead-rehearsal/report-<time>.txt`, outside the data folder, so it outlives
   the removal.
5. **Removes itself**, however it ends (passed, failed, Ctrl-C, a dropped connection: a trap
   on EXIT, INT, TERM and HUP, #1316), and shreds the kit on the machine, then says to delete
   the spare machine. restic's password and credentials files are kept inside the data folder,
   so they go with it even if restic was killed. Removal: it drops the database and its user,
   and removes the data folder, the settings file and the control server program. PostgreSQL
   stays installed. A rehearsal cut off by a reboot or power loss is removed with
   `install-control.sh --remove-rehearsal`, which refuses on a machine without the marker or
   with the control server's service, so it can never remove a real control server. A
   rehearsal machine never gets a systemd unit, so nothing starts again after a reboot.

## Nothing outside changes

The rehearsal never runs the code that could change something outside, so each item below
holds by construction:

| Outside effect | Why it cannot happen |
|---|---|
| Helpers told to move or to deploy | No helper port is opened and no hub exists. Helpers keep talking to the live control server, which the rehearsal never contacts. |
| DNS writes (Cloudflare) | `certs.Loop` and the domain actions are never started. No Cloudflare client is made. |
| Mail, Telegram | The notify outbox is never started. No sender is made. |
| Webhooks, GitHub statuses | No HTTP server is started, so no webhook can arrive, and no GitHub client is made. |
| Deploys | No engine is made. |
| Writes to the real backup buckets | Restic runs only `snapshots`, `restore` and `dump`, all with `--no-lock`. The storage checks list objects only (S3 `ListObjects`); they never put or delete. The platform backup is never started, and it is switched off in the restored database (`control.AfterRebuild`) in case the machine is later made a real control server by hand. |
| ACME / Let's Encrypt | No certificate is asked for: there is no dashboard. |
| The live control server | It is never contacted. Its database and backups are only read through the bucket. |

**What it does reach, only to read:** the release files (copied, or from GitHub); restic's
binary from GitHub, checked against its pinned checksum, as the rebuild does; the PostgreSQL
package repository; the platform backup bucket through restic (`snapshots`, `restore`, `dump`,
all `--no-lock`); and each workspace storage through one S3 list of its `snapshots/` folder.
When one of these fails, the rehearsal stops (or that check fails) and nothing else is touched.

**Never on the live server (#1316):** `rehearse start` checks before it writes the marker
that the machine has no control server service, that its settings carry the rehearsal's
address (`https://rehearsal.invalid`, which no control server has), that the data folder holds
no master key and that the database has no tables. Run by mistake on the live server, it
refuses and changes nothing. A normal install, a rebuild, `--upgrade` and `--enable-apps` all
refuse on a machine that holds the marker.

**Defence in depth:**
- `rehearse start` writes a marker, `rehearsal.json`, in the data folder before anything else.
- `serve` refuses to start while the marker is there, with: "This machine holds a rehearsal of a
  rebuild; remove it with install-control.sh --remove-rehearsal". So an operator who starts the
  service by hand still cannot bring the copy online.

## The checks

Each line of the report is passed or failed, with its numbers:

- **The backup:** when it was made, the version that made it, and the version rehearsing it.
- **Restored:** the database loaded and the migrations ran (so this version opens it), and the
  master key is the kit's.
- **Counts:** workspaces, apps, parts, variables (secret and plain), servers, backup storages,
  backup policies, and restore points (successful backup runs with a snapshot).
- **The recovery key opens the secrets:** every sealed value the control server keeps is opened
  with the restored key:
  - variables;
  - backup storages' secret keys;
  - registry and Git credentials;
  - certificates' keys;
  - two-step secrets;
  - mail settings.
  The report gives how many opened, and names any that did not (table and row id, never the
  value).
- **Backup storages are readable:** for each storage, its secret key opens and the bucket
  answers a list of the workspace's `snapshots/` folder. Every restore point the database
  records is looked for there by its snapshot id. The control server never holds the
  workspaces' backup keys (helpers do), so it checks that the restore points are there, not
  their contents. Restoring them is what the restore tests on the servers prove every day.
  - Keep rules remove old points every day, so a point recorded in the backup may be gone by
    the time of the rehearsal. A missing older point is named in the report but does not fail
    the check.
  - Even the newest point the backup recorded may be gone, once a newer one came and keep rules
    ran. Only a point kept for good is never removed: if one is missing, the check fails. It
    also fails when none of the recorded points is there (another place, or all lost).
    (Question 2 in the PR.)
  - Points made before the storage last moved may be in the old place, so they are not looked
    for, as in the daily reconcile (#1217).
- **How long it took:** from the start of the restore to the end of the checks, and each step's
  time.

## When a step fails

| Step | What happens |
|---|---|
| The kit cannot be read, or the keys are missing | It stops before anything is installed. Same messages as the rebuild. |
| Stackstead is installed on the machine, or a stackstead database is there | It stops before anything is installed. A normal install or a rebuild likewise refuses on a machine that still holds a rehearsal. |
| The backup's version cannot be found | Latest version; the report says so. |
| The restore fails | It stops, says what failed, and removes what it set up. |
| The migrations fail | That is a finding: this version cannot open the backup. The report says it fails, and the remaining checks still run where they can. |
| A secret does not open | The check fails, naming the table and row. The other checks go on. |
| A storage does not answer | That storage fails, with the storage's error. The other storages go on. |

The report always ends with "Passed" or "Failed: N checks", and the installer exits with an
error when any check failed, so the rehearsal can run unattended.

## Not in this

- **A dashboard on the rehearsal machine.** Looking around the restored copy in a browser would
  mean starting `serve` with every outward path gated one by one, and a loop added later could
  slip through. The report gives the same counts without that risk. (Question 1 in the PR.)
- **Restoring a workspace's app data on the spare machine.** That needs the helpers' backup
  keys, which the control server never holds. The servers' own restore tests cover it.
