# Move an app to another server (#546): design

Status: design, second round. The owner answered the five questions on
2026-12-04, and the main session's review asked for seven changes; both are
written in below. Nothing in it is built yet. The drawing is the V7 one
(redesign/v7/views/apps.js, the app header's More menu, and
redesign/v7/views/servers7.js, a server's rows), so nothing is redrawn.

## What the person asked for

The owner's brief, 2026-12-03:

> Move an app to another server (V7/v6 draw it): copy its volumes and
> databases with a verified restore on the new server first, switch, keep
> the old copy until the person removes it; never a window where the data
> exists only in flight. Design it in the PR before building, and say what
> happens when each step fails.

## The owner's answers (2026-12-04)

1. **One environment at a time.** Moving every environment of an app at
   once is not offered.
2. **Backup storage is required.** The data goes A → storage → B.
3. **Read-only quiet time**, enforced as described under "Quiet time", with
   a hard time limit that ends it by itself.
4. **Owners only.** Removing the old copy asks for the app's name typed.
5. **The old copy is kept with no end date.** After 30 days a reminder is
   shown on the app, with the disk it uses on A. Nothing is removed by
   itself.

## What moves

An app is a project. Each of its environments (production, staging…) runs
on one server: `environments.server_id`. A move takes **one environment**
(the one the app page shows) to another server. Every part in it moves:

- its code parts, with the same images;
- its databases;
- its volumes;
- its addresses.

The environment keeps its id, so its parts, variables, links, deploy
history, backups and alerts stay with it. Only where it runs changes.

## The idea in one line

**Move with the backups.** Every byte goes from server A to the backup
storage, and from there onto server B. It is checked there, as a restore test
checks it, before anything switches. A's volumes are never touched and are
kept until the person removes them.

So at every moment the data is in at least two whole places: on A, and in
the storage. Once B is checked, it is in three. Nothing exists "only in
flight".

The pieces exist already:

- backups (the scheduler's Back up now);
- restores into new volumes and database copies, with their checks and the
  roles of #808;
- the restore of a deleted app onto a chosen server (#1031);
- image copies between servers (`Engine.CopyImage`, relayed by the control
  server);
- DNS records that follow their environment's server (`moveDomainRecords`,
  `syncAppRecords`).

A move puts them in one order, with one record (`moves`) that says how far
it got, so a control server that restarts goes on or puts things back.

## What "the old copy" is

Once `server_id` points at B, A's helper is no longer told to run the
environment's parts, and its reconciler removes their containers
(`internal/agent/reconcile.go`, the loop over services that are no longer
wanted). Containers hold no data, so the design does not fight that:

- **The old copy is A's volumes**: every volume of the environment and
  every database's data volume, under their names on A. Nothing on A
  removes a volume except the explicit volume removal job, which only
  "Remove the old copy" sends.
- The images stay on A while the old copy is kept (they are named in the
  helper's keep list), so putting back needs no download.
- **Putting back** (before visitors reach B, see step 7) is a normal deploy
  on A from those volumes: `server_id = A` and the old volume names, then
  every part starts again on A, health-checked.

## Before it starts (the menu)

The More menu lists the other servers, as drawn. For each it says either
"N free, fits" or "Needs X, has Y". Needs is the sum of the parts' memory
limits plus the data's stored size and 20%. A server that does not fit is
greyed and says why.

The confirm gives the **quiet time estimate** (see "Quiet time") from the
last backup and the last restore test of each data part.

The move is refused, before anything happens, when:

- B is not connected, or its helper is older than this feature;
- there is no backup storage. The data travels through it, so the menu says
  "Connect backup storage first";
- **the backup storage is on A** (a storage whose address is A's address,
  or a folder on A): A would hold both of the data's copies. The menu says
  "The backup storage is on A. Use storage that is not on this server.";
- another move, restore, upgrade or deploy of this environment is under way;
- a part is stopped by hand (#1034), so its data can't be checked live;
- the quiet time estimate is past the limit (see "Quiet time").

**Who can:** owners only, high risk, confirmed (not typed). A move restarts
every part and changes where visitors go.

## The environment is locked during a move

From step 1 until the move ends (done, failed or put back), the
environment is locked, as a restore locks it today:

- no scheduled backups, retention runs or restore tests of its parts;
- no deploys, including deploys from a push (they wait and run after the
  move, on whichever server is live);
- no restores, upgrades, Memory & CPU changes, Stop or Start.

The move's own backups are tagged `move` and **kept out of retention** until
the move ends; then they are ordinary restore points and retention treats
them as usual.

**Alerts** for the environment's parts are muted during the quiet time
(steps 5 to 7) only, so a stopped part or a read-only database does not page
anyone. Outside the quiet time alerts work as usual, and a failed move
raises its own alert.

## The steps, and what happens when each fails

| # | Step | If it fails |
|---|------|-------------|
| 1 | **Back up now** every part with data (volumes, databases), on A, while the app runs. | Nothing changed. The move ends as failed and says which backup failed and why. A keeps running. |
| 2 | **Copy the images** to B (`CopyImage`, only missing layers). | Nothing changed on A. Images already copied to B are left, and its usual clean-up removes them. The move ends as failed. |
| 3 | **Restore on B**: each volume into a new volume and each database into a copy on B, from step 1's points. The copies are hidden parts (`restore_of`) of the environment. | The copies on B are removed. A is untouched. The move ends as failed. |
| 4 | **Check on B**: the restore tests' checks (tables and rows of every database, files of every volume, a Redis's keys) against what step 1 counted. | As 3. The move says which check differed. |
| 5 | **Quiet** (the drawing's "read-only for the last few seconds"): databases on A go read-only, every part with a volume stops, then a **last backup** of every data part on A. See "Quiet time" for how. | A's databases go back to read-write and its parts start again. B's copies are removed. Nothing changed for visitors except the quiet seconds. |
| 6 | **Last restore on B**: the last backup over the copies (databases: a fresh copy from the last point; volumes: restic restore over the step-3 volume with `--delete`, which writes only what changed and removes what was removed). Then step 4's checks again, against the last backup's counts. | As 5. |
| 7a | **Deploy on B, no visitors yet**: in one transaction, `environments.server_id = B`, and each part's settings name its volume on B. Then a normal deploy on B (every part, one copy at a time, health-checked). B's proxy has no routes for the environment's addresses yet, and DNS still points at A. | **Put back to A** in one transaction (`server_id = A`, the old volume names), then a deploy on A from its kept volumes; A's databases go read-write. B's copies are removed. |
| 7b | **Visitors to B**, only after 7a's health checks pass: B's proxy takes the addresses; A's proxy forwards every host of the environment to B (see "Addresses"); the DNS records Stackstead keeps at Cloudflare move to B's address. From the first request B serves, **nothing puts back to A by itself**. | **Fix forward on B**: the move stays "switched, needs attention", says what failed (a route, a DNS record, a certificate), retries it, and alerts the owners. A's volumes still hold the data as it was at step 5. Going back to A after this is a separate, explicit move from B to A, which backs up B first, so writes B took are not lost. |
| 8 | **Done**. A's volumes are kept ("the old copy"). Activity and the app page say: "Moved to B. The old copy on A is kept until you remove it." **Remove the old copy** (owners, high risk, typed name) removes A's volumes and lets A's clean-up drop the images. Nothing removes them by itself. | — |

### Quiet time

The quiet time is steps 5 to 7a. For volumes it is short: restic sends only
what changed since step 1. **For databases it is not**: a database's
backup is a full `pg_dump` (or a full Redis dump) and its restore a full
load, so the quiet time grows with the database's size.

- **Estimate.** For each data part: the last backup's duration plus the last
  restore test's duration (or, with no restore test yet, the last backup's
  duration twice), plus the deploy's usual time. The data parts run side by
  side, so the estimate is the longest one plus the deploy. The confirm
  shows it: "Your app will be read-only for about N minutes."
- **Warning.** Past 5 minutes the confirm says so, in the warning colour:
  "That is longer than usual, because the database is large."
- **Limit.** Past 30 minutes the move is refused: "The quiet time would be
  about N minutes, longer than the 30 minutes a move allows." A later
  version can shorten it with PITR (catch up from WAL on B instead of a last
  full dump); not in this version.

**How read-only is enforced:**

- **PostgreSQL**: `ALTER SYSTEM SET default_transaction_read_only = on`, a
  reload, then `pg_terminate_backend` for every session of the app's users,
  so no transaction that started before stays writable. New sessions are
  read-only. Putting back: `ALTER SYSTEM RESET default_transaction_read_only`
  and a reload. (The backup's `pg_dump` reads only, so it is unaffected.)
- **Valkey / Redis**: `CLIENT PAUSE <ms> WRITE`, with the time set to the
  hard limit, so reads go on and writes wait. Putting back: `CLIENT
  UNPAUSE`.
- **Parts with a volume**: stopped, as the table says.
- **Hard time limit.** Quiet time ends by itself at the estimate times two,
  and never later than 30 minutes, even if the control server is gone: the
  helper on A holds the limit, and when it passes it resets read-only,
  unpauses, and starts the stopped parts again. The move then ends as failed
  ("The quiet time ran past its limit, so A was put back."), and B's copies
  are removed.

### If the control server stops part way

`moves` records the step reached.

- Before step 7a, a restarted control server puts things back as in the
  table, the same way a restore that was cut short is put back. If it is
  down longer than the hard limit, A's helper has already ended the quiet
  time by itself.
- During step 7a, `server_id` and the settings were written in one
  transaction, so the database says which side is live. A restarted control
  server puts back to A (no visitor has reached B yet).
- From step 7b on, it finishes the switch on B (fix forward).

### Point-in-time and backups after the move

- Backups go on from B into the same storage under the same parts, so the
  restore points before and after the move form one history.
- A database that sends each change off the server (PITR) starts a new
  timeline on B. Points before the move stay restorable from the old
  timeline, as after a restore (#1170).

## Addresses

From step 7b, **A's proxy forwards every host of the environment to B**,
whoever keeps its DNS:

- A's proxy ends the visitor's HTTPS with the certificate it already holds
  for the host, and forwards over HTTPS to B's address. That leg is checked
  against Stackstead's own certificate authority (internal/pki), which issued
  both servers' certificates, so traffic between A and B is encrypted and
  does not wait for B's public certificate.
- `/.well-known/acme-challenge/` on port 80 is forwarded too, so B can get
  or renew certificates while DNS still points at A.
- **Hosts whose DNS Stackstead keeps** (Cloudflare): the records move to B at
  7b, and A keeps forwarding for at least the record's TTL plus 10 minutes,
  so resolvers that still hold A's address reach B.
- **Hosts whose DNS isn't Stackstead's**: A forwards until a DNS lookup shows
  the host at B's address, then for the TTL it saw plus 10 minutes. The
  address says "Points at A; change its DNS to B (IP). A forwards it until
  then."

The old copy can't be removed while A still forwards an address. The button
says which addresses still point at A.

## The old copy's reminder

After 30 days the app page shows: "The old copy on A has been kept for N
days and uses X GB of A's disk. Remove it when you no longer need it." The
size is the sum of the kept volumes on A, measured as the server's disk
view measures volumes. Nothing is removed by itself.

## What is drawn and what is not

- **Drawn and built:**
  - the More menu's "Move to" with fits / needs;
  - the confirm, with the drawing's words and a real quiet-time estimate;
  - a server's rows "Move to".
- **Not drawn, placed by the V7 rules (#1039):**
  - the move's progress uses the existing deploy progress strip on the app
    page: one line per step, as a restore shows its steps;
  - "Remove the old copy" goes in the app's Settings, Danger zone, next to
    Stop or delete, only while an old copy is kept;
  - the 30-day reminder, as a problem strip on the app page;
  - the address note above.
- **The drawing's toast says the old parts were removed.** The brief says
  to keep them until the person removes them, so the toast says they are
  kept. The owner's words win over the drawing.

## Outside systems

| System | What it assumes | Is it true | On failure |
|---|---|---|---|
| Backup storage | reachable from A and B, not on A | checked before the start | step 1 or 3 fails; nothing changed |
| Cloudflare DNS | the API token can edit the records | already used by `moveDomainRecords` | 7b fixes forward and retries; A keeps forwarding |
| Other DNS | the person changes it | shown on the address | A forwards until it does |
| Let's Encrypt | can reach B for the challenge | via A's forward of port 80 | B keeps trying; visitors still reach B through A, which serves its own certificate for the host |
