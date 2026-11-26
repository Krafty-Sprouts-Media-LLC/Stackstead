# Phase 9, piece 3: going back to any second (PostgreSQL point-in-time restore)

Status: approved by the owner, 2026-11-26.
Drawing: `redesign/compare-phase9-pitr-v1.html` (owner's verdict 2026-11-26: "proposed"). Base drawing: `redesign/v6` (`views/more.js`, the Backups page and its Restore).
References: "What the references do for going back to any second" in `redesign/README.md` (2026-11-26, every reference).
Parent spec: `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md`, section 5.8: "PostgreSQL also gets continuous WAL archiving for point-in-time restore over the last 7 days." Earlier owner decision (2026-11-10): "name this moment" as an action, and Stackstead names one before a release step.

## 1. Why

Nightly backups mean a bad migration at 16:00 can cost a whole day of data. With every change sent off the server as it happens, a person can go back to the second before the mistake. The references that offer it (HivePaaS, Zeabur, temps) restore into a new database and leave the person to repoint apps by hand; none measures the newest second really reachable or warns when sending stops. Stackstead does both, and keeps its own copy-first restore with a swap and an undo point.

## 2. Goals, non-goals, anti-goals

Goals:
- Every managed PostgreSQL database sends its changes (write-ahead log, WAL) to the workspace's backup storage as they happen, so any second of the last 7 days can be restored.
- The Backups line says how far back you can go, measured from what was really sent.
- Restore can choose last night's backup (as today), a moment you choose, or a named moment, and still goes into a test copy first, then swaps in with an undo point.
- **Name this moment** on the database's part panel; Stackstead names one before each deploy's release step.
- An alert when sending stops, saying how far back you can still go.

Non-goals (now): Redis (it keeps its nightly backup); restoring a single table; changing the 7 days; read replicas.

Anti-goals:
- The control server ever seeing a backup's contents or the key (the parent spec's rule, section 5.8).
- A window that claims a second it cannot reach.
- A restore that changes the live database before the person has looked at the copy.
- A named moment that says it exists before it is safely sent.
- Archiving that silently stops (the references' failure).

## 3. Approaches

- **WAL-G** (chosen). Used by HivePaaS and temps; streams base backups and WAL to S3-compatible storage; supports libsodium encryption, so the key can stay with the helpers as restic's does. Run by the helper, outside the database's container (owner's spool decision, section 7).
- pgBackRest: strong, but its own repository format and a heavier setup per server; nothing in Stackstead uses it.
- Barman (Zeabur): built for Kubernetes and a separate backup server; does not fit helpers on plain servers.

The drawing settled the shape; the owner chose the proposed version.

## 4. What a person sees

As drawn on the right of `compare-phase9-pitr-v1.html`.

- **Backups, an app's line**: under its parts, for each PostgreSQL: "● PostgreSQL: any second since Thu 19 Nov 02:00 · last sent 40 seconds ago" (green); when sending has stopped: "● PostgreSQL: any second from Thu 19 Nov 02:00 to 14:20 · sending stopped 12 minutes ago" (amber); before the first base backup: "Going back to any second starts after tonight's backup, at 02:00."
- **Restore** (the confirm v6 draws, now with a choice):
  - Last night's backup, from 02:06.
  - A moment you choose: "Any second from Thu 19 Nov 02:00 to 40 seconds ago, in your time zone (UTC+1)." A date and a time to the second. Under it: "That is 13:31:58 UTC. The copy holds the data as of then, not what was written after it." A moment outside the window is refused before anything starts: "That is before the oldest second you can reach (Thu 19 Nov 02:00)." or "That is after the newest second sent (14:20)."
  - A named moment: each with its time.
  - Then, as today: "Into a test copy first … Replacing the live data is one more step from there, after a snapshot." **Restore into a test copy**.
- **The database's part panel**, a "Going back" block: the window line; **Name this moment** (developers and up), which asks for a name and says "Waiting until it is safely sent…" then "Named: Before the import"; the list of moments: name, when, "by Stackstead" for automatic ones, "reachable until Tue 1 Dec".
- **The alert** (data at risk, so it wakes): "Telema's PostgreSQL stopped sending its changes, 12 minutes ago. You can still go back to any second up to 14:20, but not after." with the likely cause and Ask why. It clears when sending catches up: "Telema's PostgreSQL is sending its changes again; you can go back to any second since …".

## 5. How it works

### 5.1 Sending

- Each managed PostgreSQL runs with `archive_mode = on`, an `archive_command` that only copies the WAL file into the database's **spool** folder, and `archive_timeout = 60s`, so at most about a minute is at risk when there are writes. The helper, outside the container, sends each spooled file with WAL-G (`wal-push`) and removes it only after WAL-G confirms the upload (owner, 2026-11-26; section 7).
- WAL-G writes to **one** storage: the first storage of the backup policy that covers this database (its primary). A database on no policy cannot go back to any second, and the Backups line says so: "No backup policy covers it, so it cannot go back to any second." If that storage is removed or replaced, a new generation starts (below). (My call, after the builder check.)
- Under that storage, each database has a prefix per **generation**: `stackstead/wal/<database id>/<generation id>/`. A generation starts when archiving is turned on, after a restore is swapped in, after Undo, after an upgrade's switch or Back, after the storage changes, and when a policy covers the database again; each starts with a base backup. A swap, Undo, an upgrade's switch and Back give the database a new timeline (its spool folder) before the deploy; the old timeline's folder is still sent, to its own generation, for an hour after its generation ended, so the old copy's last changes are not lost (task 2). Older generations are kept until they are older than 7 days, so going back to a second before a restore still works. The window is all generations together, and the Restore choice picks the right one by the moment. (My call: no two timelines ever share a prefix.)
- **No storage secret and no WAL-G key is ever inside a database container** (owner, 2026-11-26, replacing the earlier memory-only key file: apps hold the database's superuser, and a superuser can read any file the container can). `archive_command` copies `%p` into `/var/lib/stackstead/walspool/<timeline>/` under a dot name, flushes it, renames it and flushes the folder, and only then succeeds, so PostgreSQL keeps a WAL file until its spooled copy is safe. The spool is a host folder per database (`/var/lib/stackstead/walspool/<database id>`, owned by postgres, `0700`, in a root-only `0700` root), the only thing of the helper's the container gets. The helper derives the database's libsodium key from the workspace backup key in memory and gives it, with the storage's settings, only to the WAL-G process it runs on the host (in its environment); it is not in the database's environment, `DesiredService`, Docker's config, a file, the control server or a test copy. A file that cannot be sent stays in the spool and is tried again; a database no policy covers has its spooled files removed unsent. The spool folders are made before the database starts, again after a server restart; a missing folder fails the copy and PostgreSQL keeps the file.
- **Restores fetch the same way, in reverse**: the helper fetches base backups and WAL with WAL-G into a folder the restore copy reads (`restore_command` copies from it), so the restore copy needs no secret either.
- **Base backups**: every night, after the nightly backups, a WAL-G `backup-push` run by the helper from outside the container (the key and storage secret stay with the helper, as for sending). WAL-G must see the data folder at the very path PostgreSQL reports, so it runs in a one-off container beside the database (task 2): the database's own image, its named volumes at the same places, its network (to reach its 127.0.0.1), the pinned WAL-G binary mounted read-only, and its settings in a root-only secret file that goes with the one-off; nothing is added to the database's container. Base backups are kept so that the window always covers the last 7 days: the oldest kept is the newest one at or before 7 days ago; older base backups and WAL before it are deleted (`wal-g delete before <that base backup>`, run on the server). A generation that ended over 7 days ago is removed whole (`wal-g delete everything FORCE`).
- Base backups run in the server's backup slot like every other backup, one at a time, so they never crowd the apps. After **Turn on**, the first base backup runs that night with the nightly backups (not straight after the restart); after a swap, Undo or a storage change, it runs at once. (My call.)
- New databases have it from the start. Existing ones need `archive_mode`, which takes effect only after a restart, so they show **Turn on** on the Backups line and the part panel (admins and owners): "Restarts the database once, for a few seconds." (My call, as for slow queries: never restart a database by surprise during an update.) The database tools piece's own Turn on (slow queries) and this one are one action when both are off: one restart.

### 5.2 The window, measured

- The helper reads, every minute, from inside the database: `pg_stat_archiver` (last spooled, last failed, failed count) and the count and age of WAL files waiting to be spooled (`archive_status/*.ready`); and from the spool: the files waiting to be sent and the last one WAL-G confirmed sent. With the spool, PostgreSQL's "archived" means spooled, not sent, so the window comes from the helper's confirmed sends.
- **Newest second reachable**: the time of the last WAL segment confirmed sent, never "now" (writes in the segment not yet switched are not sent). Shown as "to N ago" and "last sent N ago".
- A moment after the last change that was sent (an idle database) replays to the end of what was sent and says: "Nothing changed after 14:02:11, so the copy is the same as at 14:31:58." (PostgreSQL refuses a target past its last record, so the target is set to the end in that case.) (My call.)
- **Oldest second**: the start of the oldest kept base backup, read from WAL-G's list.
- **Stopped**: a WAL file has been waiting more than 5 minutes, or the last attempt failed and none succeeded since. Then the window ends at the newest second reachable.
- The control server keeps the window per database and shows it. Times are shown in the viewer's time zone.

### 5.3 Restoring to a moment

- A new kind of point in the existing restore (`internal/backups/restore.go`): `{time}` or `{named moment}`, beside the existing snapshot points. The copy is made as today (its own network, a temporary address with a password, checked), but its database is built by WAL-G: `backup-fetch` of the newest base backup at or before the moment, then replay to `recovery_target_time` (or the named moment's LSN) with `recovery_target_action = promote`.
- The moment is checked against the window before anything starts (5.2), so PostgreSQL never quietly stops at another point.
- **A test copy never archives** (`archive_mode = off`, no spool folder), so it can never write into live's archive. Swapping into live, and the undo point, are the existing steps; the swapped-in database starts a new generation with a base backup at once (queued in the server's backup slot); until it finishes, the Backups line says "Going back to any second starts again after this backup, in about N minutes." (temps' lesson: a restore must not silently stop archiving.)
- Volumes and Redis in the same restore still come from the nightly backup nearest before the moment, and the confirm says so: "Its files and Redis come from last night's backup (02:06)."

### 5.4 Named moments

- **Name this moment** (developers and up, action `database.moment.name`): `pg_create_restore_point(<name>)`, then `pg_switch_wal()`, then wait until that WAL file is confirmed sent (up to 2 minutes; past that it fails and says why). Stored: name, LSN, time, who.
- **Before each deploy**: when a deploy of an app with a release step (migrations) reaches that step, Stackstead names "Before deploy <commit>" first; the deploy waits for it, up to 2 minutes, then goes on without it and says so in the deploy's steps.
- **Reachable until**: a moment stays reachable while a base backup before it is kept, so 7 days; after that the moment is shown as "No longer reachable" for a day, then removed from the list. Names are unique per database; `stackstead-` names are kept for Stackstead's own.

### 5.5 The alert

Kind `wal-stopped`, data at risk (wake). Raised by the rules tick when 5.2 says stopped; its cause line from the last failure (storage refused, disk full, key, network); it clears when sending catches up.

**Keeping the database up wins** (owner, 2026-11-26). While sending has stopped, changes wait on the database's own disk. When the database's disk reaches 90% full, or 2 GB of changes are waiting, Stackstead stops waiting for them: the helper removes spooled files unsent (and the guard counts the spool as well as `pg_wal`), PostgreSQL frees the space, and the database stays up. The alert then says: "To keep Telema's PostgreSQL running, Stackstead stopped keeping its changes at 15:42. You can go back to any second up to 15:42, but not after, until sending works again." When the storage works again, a new generation starts with a base backup at once. Every drop is in Activity.

### 5.6 Size

The Backups page's storage total includes WAL. The Backups line's tip says how much this database's going-back uses ("2.1 GB of WAL and 3 base backups").

## 6. Constraints

- The key never leaves the helpers in plain form; the control server only sees window times, sizes and moment names.
- Every action (Turn on, Name this moment, restore) is in Activity.
- No new pages, no redirects; the settings engine where a line is a setting.
- Tests: helper tests against a real PostgreSQL with WAL-G and a local S3-compatible store (MinIO) in CI; restore to a time and to a named moment proven by rows written before and after.

## 7. Decided by the owner

- 2026-11-26, after the local review of task 1: **the spool**. No storage secret and no WAL-G key inside any database container. `archive_command` only copies WAL into a per-database spool folder (flush, then rename); the helper uploads it with WAL-G from outside and deletes it after a confirmed upload; restores fetch through the helper the same way. The disk guard (5.5) counts the spool as well as `pg_wal` (5.1). It replaces the memory-only key file, which a database superuser, and so any app, could read.
- 2026-11-26, after the builder check: when sending has stopped, keeping the database up wins over keeping its history (5.5).

- 2026-11-26: the proposed version (`compare-phase9-pitr-v1.html`).
- 2026-11-10: "name this moment" is an action of its own, and Stackstead names one before a release step.
- Parent spec: 7 days.

## 8. Settled after the builder check (2026-11-26)

An Opus reviewer read this as a builder would and asked six questions. Five were the local session's calls, written above: the key lives only in a memory-only file the helper writes (5.1; later replaced by the owner's spool decision, section 7); generations per prefix, so restores and Undo never mix timelines and the window survives a restore (5.1); test copies never archive (5.3); the newest second is the last confirmed send, and an idle tail is said plainly (5.2); one storage, the policy's primary (5.1); base backups in the backup slot, tonight after Turn on, at once after a swap (5.1). One was the owner's: what wins when sending has stopped long enough to fill the disk (keeping the database up, 5.5).

## 9. Left to the builder

- How the WAL-G key is derived from the workspace key, as long as it never reaches the control server.
- The exact WAL-G flags and retention command.
- How the window is stored and sent (the existing metrics path or its own message).
- How WAL-G is put into the database's image (a Stackstead PostgreSQL image, or mounted).
