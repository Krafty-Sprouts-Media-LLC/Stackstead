# Move an app to another server (#546): design

Status: design for review. Nothing in it is built yet. The drawing is the
V7 one (redesign/v7/views/apps.js, the app header's More menu, and
redesign/v7/views/servers7.js, a server's rows), so nothing is redrawn.

## What the person asked for

The owner's brief, 2026-12-03:

> Move an app to another server (V7/v6 draw it): copy its volumes and
> databases with a verified restore on the new server first, switch, keep
> the old copy until the person removes it; never a window where the data
> exists only in flight. Design it in the PR before building, and say what
> happens when each step fails.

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
checks it, before anything switches. A's own copy is never touched and is
kept (stopped) until the person removes it.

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

## Before it starts (the menu)

The More menu lists the other servers, as drawn. For each it says either
"N free, fits" or "Needs X, has Y". Needs is the sum of the parts' memory
limits plus the data's stored size and 20%. A server that does not fit is
greyed and says why.

The move is refused, before anything happens, when:

- B is not connected, or its helper is older than this feature;
- there is no backup storage. The data travels through it, so the menu says
  "Connect backup storage first";
- another move, restore, upgrade or deploy of this environment is under way;
- a part is stopped by hand (#1034), so its data can't be checked live.

**Who can:** owners only, high risk. A move restarts every part and changes
where visitors go.

## The steps, and what happens when each fails

| # | Step | If it fails |
|---|------|-------------|
| 1 | **Back up now** every part with data (volumes, databases), on A, while the app runs. | Nothing changed. The move ends as failed and says which backup failed and why. A keeps running. |
| 2 | **Copy the images** to B (`CopyImage`, only missing layers). | Nothing changed on A. Images already copied to B are left, and its usual clean-up removes them. The move ends as failed. |
| 3 | **Restore on B**: each volume into a new volume and each database into a copy on B, from step 1's points. The copies are hidden parts (`restore_of`) of the environment. | The copies on B are removed. A is untouched. The move ends as failed. |
| 4 | **Check on B**: the restore tests' checks (tables and rows of every database, files of every volume, a Redis's keys) against what step 1 counted. | As 3. The move says which check differed. |
| 5 | **Quiet** (the drawing's "read-only for the last few seconds"): databases on A go read-only, every part with a volume stops, then a **last backup** of every data part on A. It is small, since restic keeps only what changed since step 1. | A's databases go back to read-write and its parts start again. B's copies are removed. Nothing changed for visitors except the quiet seconds. |
| 6 | **Last restore on B**: the last backup over the copies (databases: a fresh copy from the last point; volumes: restic restore over the step-3 volume with `--delete`, which writes only what changed and removes what was removed). Then step 4's checks again, against the last backup's counts. | As 5. |
| 7 | **Switch**: in one transaction, `environments.server_id = B`, and each part's settings name its volume on B. Then a normal deploy on B (every part, one copy at a time, health-checked), and A's parts stay stopped. Addresses follow: B's proxy serves every domain; the DNS records Stackstead keeps at Cloudflare move to B's address; for any other domain, A's proxy forwards to B until its DNS is changed (said on the address, see below). | Put back in one transaction (`server_id = A`, the old volume names). A's databases go read-write and A's parts start again. B's copies are removed. |
| 8 | **Done**. A's stopped parts and volumes are kept ("the old copy"). Activity and the app page say: "Moved to B. The old copy on A is kept, stopped, until you remove it." **Remove the old copy** (owners, high risk, typed name) removes A's containers and volumes. Nothing removes them by itself. | — |

The quiet time is steps 5 to 7: a last backup and restore of what changed
in the minutes since step 1, then the deploy. For a small app that is under
a minute; the menu's estimate uses the last backup's speed. Reads keep
working during step 5 for parts without a volume.

### If the control server stops part way

`moves` records the step reached.

- Before step 7, a restarted control server puts things back as in the
  table, the same way a restore that was cut short is put back.
- During step 7, it finishes the switch. The settings and `server_id` were
  written in one transaction, so the database says which side is live.
  Then it deploys there.

### Point-in-time and backups after the move

- Backups go on from B into the same storage under the same parts, so the
  restore points before and after the move form one history.
- A database that sends each change off the server (PITR) starts a new
  timeline on B. Points before the move stay restorable from the old
  timeline, as after a restore (#1170).

## Addresses whose DNS Stackstead doesn't keep

When a domain's DNS points at A and isn't Stackstead's to change, A's proxy
keeps that domain and forwards it to B (a route to B's address). So
visitors never hit a stopped part. The address says "Points at A; change
its DNS to B (IP). A forwards it until then."

The old copy can't be removed while A still forwards an address. The
button says which addresses still point at A.

## What is drawn and what is not

- **Drawn and built:**
  - the More menu's "Move to" with fits / needs;
  - the confirm, with the drawing's words and a real minute estimate;
  - a server's rows "Move to".
- **Not drawn, placed by the V7 rules (#1039):**
  - the move's progress uses the existing deploy progress strip on the app
    page: one line per step, as a restore shows its steps;
  - "Remove the old copy" goes in the app's Settings, Danger zone, next to
    Stop or delete, only while an old copy is kept;
  - the address note above.
- **The drawing's toast says the old parts were removed.** The brief says
  to keep them until the person removes them, so the toast says they are
  kept. The owner's words win over the drawing.

## Questions for review

1. **One environment at a time.** Default: the environment the page shows.
   Moving every environment of an app at once is not offered.
2. **Backup storage is required.** Default: yes. The data goes A → storage →
   B. A direct copy A → B (relayed like images) would work without storage,
   but then the data would be in flight with no second copy. That is the one
   thing the brief rules out.
3. **Read-only quiet time.** Default: databases read-only and parts with
   volumes stopped, only for the last backup and restore. Parts without
   data keep answering.
4. **Owners only.** Default: yes, high risk, confirmed (not typed). Removing
   the old copy is typed.
5. **Old copy kept with no end date.** Default: kept until removed, as the
   brief says. After 30 days a reminder is shown on the app, and nothing is
   removed by itself.
