# Move an app to another server (#546): design

Status: **approved** by the owner on 2026-12-05 ("Approve with the fixes"),
after eleven rounds of review; the two fixes of that approval (a new backup
timeline on "Keep A", and the other copy kept with no end date) are written
in below. It is built into release/1.8.0 in pieces, each its own PR. The
drawing is the V7 one (redesign/v7/views/apps.js, the app header's More
menu, and redesign/v7/views/servers7.js, a server's rows), so nothing is
redrawn.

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

Until visitors move (step 7b), **A keeps the environment exactly as it
is**: `environments.server_id` stays A, so A's desired state still lists
every part, in its quiet state (databases read-only, parts with a volume
stopped), and A's proxy keeps every route. Nothing on A is removed while a
visitor can still reach it.

At 7b `server_id` becomes B. From then A's helper is no longer told to run
the environment's parts, and its reconciler removes their containers
(`internal/agent/reconcile.go`, the loop over services that are no longer
wanted). Containers hold no data, so the design does not fight that:

- **The old copy is A's volumes**: every volume of the environment and
  every database's data volume, under their names on A. Nothing on A
  removes a volume except the explicit volume removal job, which only
  "Remove the old copy" sends.
- The images stay on A while the old copy is kept (they are named in the
  helper's keep list), so putting back needs no download.
- **Putting back** before 7b needs no deploy on A: `server_id` never left
  A, so A's databases go read-write and its stopped parts start again, as
  they were. After 7b nothing puts back by itself (see step 7b).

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
- a part still connects to a PostgreSQL database as the database's main
  user (a superuser, from before each part had its own user, #740): the
  quiet time could not stop its writes. The menu says "web connects as the
  database's main user. Give it its own user first.";
- the quiet time estimate is past the limit (see "Quiet time");
- a Redis-like part's engine has no `CLIENT PAUSE … WRITE` (Redis before
  6.2): its writes could not be held. The menu says "cache runs a Redis
  too old to pause writes. Upgrade it first.".
- **a part's own user owns something** in any database of the part (its
  main database and every second database, #733): anything at all. The
  check reads the owner entries of `pg_shdepend` (`deptype = 'o'`) for the
  part users, in each database and for shared objects, so it catches every
  kind: tables, sequences, views, materialized views, functions, types,
  schemas, large objects and the rest. An owner keeps every right whatever is
  revoked, and any session can turn `default_transaction_read_only` off,
  so the quiet time could not stop its writes. This happens when a part
  made tables under `SET ROLE NONE`, or after a pooler's `RESET ALL`: they
  belong to `app_web`, not to the data role, and the ownership move that
  gives the main user's objects to the data role (`dataRoleSQL`) does not
  touch them. The menu names them, at most five and then "and N more":
  "web owns shop.orders, shop.orders_id_seq. Give them to the data role
  first." beside a **"Give them to the data role"** action (owners, high
  risk, confirmed), which runs the same `ALTER … OWNER TO` as
  `dataRoleSQL`, one database at a time, in a transaction each. The check
  runs again at step 5 **after** the writes are taken away and the parts'
  sessions are ended (so nothing can be made between the check and the
  revoke), and a part user that owns something then stops the move there,
  put back as step 5 fails, with the same words.
- **Functions that run as their owner** (`SECURITY DEFINER`) owned by the
  data role or by the database's main user: any part may call them
  (`EXECUTE` goes to `PUBLIC` by default), and they write with their
  owner's rights, which the quiet time does not take away. The move is not
  refused: for the quiet time, `EXECUTE` on each is taken from `PUBLIC`
  and from the part users (the grants are read from `proacl` first, kept
  with the lease's undo steps, and given back exactly on every way out).
  The confirm names them, at most five and then "and N more": "During the
  quiet time shop.add_order() can't be called. Parts that call it fail
  until the move ends."

The confirm also **warns**, without refusing, when sessions outside
Stackstead log in as a database's main user (seen in `pg_stat_activity`:
not Stackstead's helper, backups or tools): "Something at 10.0.0.7 logs in
to db as its main user. Its writes during the quiet time are not stopped,
and are lost when visitors move to B." The main user is the image's
superuser; nothing Stackstead does can stop it writing.

**Who can:** owners only, high risk, confirmed (not typed). A move restarts
every part and changes where visitors go.

## The environment is locked during a move

From step 1 until the move ends (done, failed or put back), the
environment is locked, as a restore locks it today:

- no scheduled backups, retention runs or restore tests of its parts;
- no deploys, including deploys from a push (they wait and run after the
  move, on whichever server is live);
- no restores, upgrades, Memory & CPU changes, Stop or Start;
- **no proofs of the parts' database users, and no making or ensuring
  them.** The proof loop (`proveDue`, internal/databases/users.go) runs for
  every user whose database and app are running, and a failed proof sends
  `DBUserEnsure`, whose SQL grants the data role to the user again
  (agent/dbuser.go): it would undo step 5's revoke on A. So `proveDue`
  skips the environment while it is locked, no `DBUserEnsure` or
  `DBUserMake` job is sent **to A** for its parts, and A's helper refuses
  both for a database under a lease ("Shop is moving; its database users
  are left as they are until the move ends."), whoever sends them. The
  hold is for A only: the move itself sends `DBUserEnsure` and a proof for
  every part user to **B's** copy at step 6 (see the table);
- **no Database changes and no database terminal** for its parts. The
  database terminal runs as the database's main user (`psql -U`, or a
  shell in its container), which the quiet time cannot stop. Database
  changes run as `stackstead_changer`, which holds `pg_write_all_data`
  (`dbchange.go`), so it writes whatever is revoked from the parts. A
  change made by either during the move would be written on A after the
  last copy and lost. The move is refused while a change window is open
  ("A database change is open on db. Finish or stop it first."). At step
  5, with the parts' writes, `pg_write_all_data` is taken from
  `stackstead_changer` and its sessions are ended (`stopChangesIn`); every
  way out gives it back. Each says "Shop is moving to B. Database changes open again
  when the move ends." The Files and app terminals stay open: they reach
  the parts, whose writes the quiet time already holds.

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
| 6 | **Last restore on B**: the last backup over the copies (databases: a fresh copy from the last point; volumes: restic restore over the step-3 volume with `--delete`, which writes only what changed and removes what was removed). Then step 4's checks again, against the last backup's counts. Then **the parts' own database users are made on B's copy**: a dump holds no roles' logins (restored roles cannot log in, `pgroles.go`), so each part user is made there and proved, with the new pieces named under "Part users on B" below. A user that cannot log in or write on B fails the step. | As 5. |
| 7a | **Start on B, no visitors yet**: *(as built: nothing of the app starts on B before 7b's switch; see "What the build found")* the copies on B start as the environment's parts would run (the same images and settings, with B's volumes), one copy at a time, health-checked. `server_id` is still A: A keeps every part in its quiet state and every route, and B's proxy has no routes for the environment's addresses. | **Put back to A**: A's databases go read-write and its stopped parts start again (nothing on A was removed). B's copies are removed. B's workers may have run jobs from B's copy of Redis since 7a; A still holds those jobs and runs them again, and the put-back message says so. |
| 7b | **Visitors to B**, only after 7a's health checks pass and **A's helper confirms it is still quiet and disarms its quiet-time lease** (see "Quiet time"); if the lease had already run out, A is writable again, 7b never starts and the move puts back. Then, in one transaction: `environments.server_id = B`, each part's settings name its volume on B, and B's copies become the parts. B's proxy takes the addresses; A's desired state swaps the environment's parts for forward routes to B (see "Addresses"); the DNS records Stackstead keeps at Cloudflare move to B's address. From the first request B serves, **nothing puts back to A by itself**. | **Fix forward on B**: the move stays "switched, needs attention", says what failed (a route, a DNS record, a certificate), retries it, and alerts the owners. A's volumes still hold the data as it was at step 5. Going back to A after this is a separate, explicit move from B to A, which backs up B first, so writes B took are not lost. |
| 8 | **Done**. A's volumes are kept ("the old copy"). Activity and the app page say: "Moved to B. The old copy on A is kept until you remove it." **Remove the old copy** (owners, high risk, typed name) removes A's volumes and lets A's clean-up drop the images. Nothing removes them by itself. | — |

### Quiet time

The quiet time is steps 5 to 7b. For volumes it is short: restic sends only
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

- **PostgreSQL**: any session can turn `default_transaction_read_only`
  off, so the setting alone is not enough. Each part's own user writes only
  through the data role (#740): during the quiet time that membership is
  taken away (`revoke app_data from app_web`) and the user gets `SELECT` on
  the tables instead, so it reads but cannot write, whatever it sets. Then
  `default_transaction_read_only = on` (`ALTER SYSTEM` and a reload) and
  `pg_terminate_backend` for every session of the parts' users, so no
  transaction that started before stays writable. The only role left that
  could write is the image's main user, which no part uses (the move is
  refused otherwise, see the menu) and which the backup's `pg_dump` uses to
  read. **Every way out** (put back after step 5, 6 or 7a, the lease running
  out, a control server restart before 7b) gives the membership back,
  removes the extra `SELECT`, and resets the setting. A login whose
  `set role` is no longer allowed still connects on PostgreSQL 18 and
  reads with the extra `SELECT`: the build's
  test `TestQuietTimeOnRealDatabases` (internal/agent) checks it, with the
  writes, the function, the changer and Valkey's pause.
- **Valkey / Redis**: `CLIENT PAUSE <ms> WRITE`, so reads go on and writes
  wait. A pause ends inside Redis at its own time, which nothing outside can
  stop, so each pause is short (30 seconds) and A's helper pauses again
  every 10 seconds while the lease holds. When the lease ends the quiet
  time, the helper stops pausing and sends `CLIENT UNPAUSE`, so writes come
  back at once rather than when the last pause runs out.
- **After the disarm, Redis stays paused until A's helper removes it.** The
  commit does not end A's pause: A's parts, its workers, and visitors whose
  DNS still points at A keep running until A's desired state changes, and
  any write they make to A's Redis after the commit would be lost. So:
  - from the disarm on, each pause is 10 minutes, still renewed every 10
    seconds. A short pause was only there so a helper that is gone never
    leaves A paused; after the disarm A is meant to stay quiet until the
    control server ends it, and a 10-minute pause keeps it so while A's
    helper is away for up to 10 minutes;
  - A's helper stops pausing only when it has removed the Redis part
    itself, as it applies A's new desired state (the forward routes in, the
    parts out). It writes "committed, parts not yet removed" to the lease on
    disk, so a helper that restarts in between pauses again first, then
    applies the desired state;
  - a put back after the disarm (a 7b that failed before any visitor
    reached B, or the owner's "End the quiet time on A") sends
    `CLIENT UNPAUSE` as one of the undo steps, so the long pause never
    outlasts the quiet time while A's helper is there;
  - what stays open, named: if Redis on A restarts after the commit, its
    pause is gone until the helper's next renewal (10 seconds at most), and
    a write in that time lands on A and is lost; and if A's helper is away
    for over 10 minutes after the commit, the pause runs out with A's parts
    still running. The 10-minute alert (below) fires in both cases.
- **A pause that lapsed is caught, not trusted.** A pause can run out with
  nobody noticing: the helper was down for over 30 seconds, or Redis
  restarted (a restart forgets the pause). Writes could then reach A after
  step 5's final copy, while a restarted helper still says "still quiet".
  So the helper records each renewal on disk with the lease (the time by
  its own monotonic clock, and Redis's `run_id` from `INFO server`, which
  changes on a restart). At each renewal, and when asked "still quiet", it
  checks that every renewal since step 5 came within **25 seconds** of the
  one before, measured from the moment the helper sent the previous
  `CLIENT PAUSE` to the moment Redis acknowledged the next one (5 seconds short of the 30-second pause, so a renewal that is
  late but inside the pause still counts as a lapse) and that `run_id` is
  the one it recorded at step 5. If a pause lapsed, or Redis restarted, or
  a renewal failed, "confirm still quiet" answers **"not quiet"** with the
  reason, and 7b goes back to A (A stays live, B's copies are removed), as
  for a lease that ran out. A helper that restarts with a lease on disk
  counts its own downtime: a gap over 25 seconds since the last recorded
  renewal (by the wall clock it wrote with it, the only clock that survives
  a restart) is a lapse.
- **Parts with a volume**: stopped, as the table says.
- **Hard time limit, held as a lease.** A's helper holds the quiet time
  as a lease: the control server renews it every 30 seconds while the move
  goes on, and the helper ends the quiet time by itself when a renewal is
  2 minutes late, or at the hard limit (the estimate times two, never past
  30 minutes), whichever comes first. Ending it gives the writes back (as
  above), unpauses Redis, and starts the stopped parts again, so a control
  server that is gone never leaves A read-only. The move then ends as failed
  ("The quiet time ran past its limit, so A was put back."), and B's copies
  are removed.
- **Disarm before visitors move.** Step 7b first asks A's helper to confirm
  it is still quiet and to disarm the lease, in one step. From then A stays
  quiet until 7b removes its parts; it can never become writable after B
  takes visitors. A lease that already ran out, or a Redis pause that
  lapsed (above), answers "not quiet", and 7b does not start: writes may
  have reached A after the last backup, so A stays live and B's copies are
  removed. 7b's commit itself checks once more, just before its
  transaction: it asks A's helper "still paused?", and the helper reads
  `INFO server` again and answers with Redis's `run_id` now and the age of
  its last renewal **by its own clock**. The control server adds the round
  trip it measured to that age (so the two servers' clocks never meet),
  and writes the transaction only if `run_id` is the one from step 5 and
  the age plus the round trip is 25 seconds or less. Otherwise it goes back
  to A, as for "not quiet".
- **The lease survives a helper restart.** Before it makes A quiet, the
  helper writes the lease to its state directory (as it keeps other state
  there): the move's id, its end time, whether it is disarmed, whether the
  commit came and the parts are still to be removed, each Redis renewal
  and `run_id` (above), and the undo steps: the `ALTER SYSTEM` setting to
  reset, the memberships and `SELECT` grants to give back or take away,
  `stackstead_changer`'s `pg_write_all_data` to give back, the `EXECUTE`
  grants on `SECURITY DEFINER` functions to give back exactly as read from
  `proacl`, the Redis parts to unpause, and the stopped parts to start. Each step is struck off as it is done. A helper
  that starts with a lease on disk keeps A quiet and asks the control server
  about the move. **Undo is only for a move that never committed**:
  - the move was put back, or it ended before 7b's commit, or the lease
    ran out before it was disarmed: the helper runs the undo steps left,
    and A is live again;
  - the move **committed** (7b's switch is written): the helper never
    undoes. It keeps A quiet, removes the environment's parts as A's new
    desired state says, then drops the lease. Its undo steps are thrown
    away, not run: running them would make A writable while visitors write
    on B;
  - the move goes on, before 7b: the lease goes on from its end time as
    written (a lease that ran out while the helper was down counts as run
    out);
  - the lease is disarmed and the helper recorded no commit: it does not
    know whether the commit happened while it was away, so it keeps A
    quiet and waits for the control server's answer, which says either
    committed (as above) or put back (undo). It never decides this on its
    own;
  - the control server can't be reached: a lease not yet disarmed keeps A
    quiet until its end time as written, then undoes; a disarmed one keeps
    A quiet and goes on asking, with the 10-minute alert below.
- **The one exception, for the owner: after the disarm, A has no time
  limit of its own.** Once disarmed, A stays read-only until the control
  server ends the quiet time (7b's switch, or a put back after a 7b that
  failed before any visitor reached B). A time limit that ends by itself
  there could make A writable while visitors already write on B, and the
  writes on A would then be lost. So instead:
  - **an alert** when A has been disarmed and still quiet for over 10
    minutes: "A move of Shop to B has been waiting for 10 minutes; Shop is
    read-only on A until it goes on."; and when, 10 minutes after the
    commit, A's helper has not yet removed A's parts: "Shop moved to B, but
    A has not yet removed its old parts; writes there are held until it
    does.";
  - **"End the quiet time on A"**, owners only, on the move's progress
    line and in the first alert, with a warning: "Shop becomes writable on
    A again. If visitors already reached Shop on B, what they write on A is
    lost." It runs the helper's undo steps and ends the move as failed.
    It is offered **only between the disarm and the commit**. The control
    server refuses it once 7b's switch is written ("Shop has moved to B;
    its quiet time on A ends when A removes the old parts."), and a helper
    that recorded the commit refuses it too. The second alert, after the
    commit, offers nothing to press: A's parts go as soon as its helper
    answers.
  - **End and the commit never both win.** Both go through the `moves`
    row, under its row lock (`select … for update`). End first marks the
    row ended, in its own transaction, and only after that commits tells
    A's helper to undo. 7b's transaction checks, on the same locked row,
    that the move is disarmed and not ended, and writes the switch only
    then; an ended row makes 7b put back instead. A's helper writes "commit
    acknowledged" to the lease on disk before it answers the commit, and
    from then refuses to undo, whoever asks. So an End that loses the race
    is refused ("Shop has moved to B"), and a commit that loses it never
    writes the switch.
- **When the control server is gone after the disarm.** The alert and the
  button above both come from the control server, so a control server
  that stays down after the disarm would leave A read-only with nobody
  told. A's helper therefore has its own way out:
  - **its own alert.** Alert channels are email or Telegram
    (`notify/channels.go`). The helper keeps no mail login and is not given
    one (the installation's mail login stays on the control server). With
    the lease, the control server gives the helper the owners' **Telegram**
    channels, if any: the bot token and the chat, kept with the lease on
    disk, readable by root only, and removed with the lease. When the
    control server has not answered for 10 minutes after the disarm, the
    helper sends to each, then once an hour: "Shop
    is read-only on A: a move to B is waiting for Stackstead, which A
    cannot reach. Run `stackstead-agent move end` on A as root to end it.
    If visitors already reached Shop on B, what they write on A is lost."
    It also writes the same words to the system journal and to
    `/etc/motd.d/stackstead-move`, so whoever logs in to A sees them. With
    no Telegram channel, those two are all there is; the confirm says so
    ("Your alerts go by email, which only Stackstead sends. If Stackstead
    is down during the move, A tells you only on A itself. Add a Telegram
    channel to hear from A directly."), and the Questions for review ask
    whether that is enough;
  - **`stackstead-agent move end`**, run on A as root (the helper's
    binary, like `join` and `run`). It shows the move, the time since the
    disarm, and the warning above, and asks for the app's name typed.
    Then it runs the lease's undo steps and records "ended on A by hand"
    with the time in the lease. It refuses once the helper has
    acknowledged a commit ("Shop has moved to B. A's parts are removed when
    Stackstead is back."), as End does. But the switch can be written
    while A's helper has not yet heard of it (the control server went down
    in between), so `move end` can run after the switch. **One rule** then
    decides, when the control server is back and reads "ended on A by
    hand". **After 7b's switch is written, nothing puts back by itself.**
    Whether B took writes can't be known for every app (volume writes such
    as SQLite or uploads, counters that reset, Redis saves), so the owner
    decides:
    - the control server takes B's routes for the environment out and stops
      B's parts (workers, cron and queue consumers too), and waits for B's
      helper to confirm both. A was made writable by hand and B is stopped,
      so neither takes a visitor's write while the owner decides; A's
      routes still forward to B, which now answers with Stackstead's
      "temporarily unavailable" page;
    - the owners are told, by alert and on the app page: "Shop may have
      writes on both servers since 14:00: on A (ended by hand at 14:02) and
      on B. Choose which copy to keep; the other is kept, not deleted; you're
      reminded after 30 days.";
    - **"Keep A"** or **"Keep B"**, owners only, typed name. Keep B starts
      B's parts and routes again and leaves A's volumes as the old copy.
      Keep A writes, in one transaction, `server_id` back to A and the
      parts' settings back to A's volumes, each database's settings with a
      **new backup timeline** (as Undo does, `databases.NewTimelineIn`,
      internal/backups/apply.go), so point-in-time history after the choice
      has no gap and never mixes with B's; sends DNS records Stackstead
      moved back to A, and keeps B's volumes as a kept copy on B (B's
      containers go). Either way the other copy is kept with no end date,
      with the reminder after 30 days and the removal offered as for any
      old copy; nothing removes it by itself;
    - jobs a queue consumer took from B's Redis are still in A's: on Keep
      A they may run again, and the choice says so ("Jobs your workers took
      on B since 14:00 may run again on A.");
    - until the owner chooses, the move shows "Waiting for you: choose a
      copy" and the environment stays locked.
    - the switch was not written: the move is put back as for any End
      before the commit.
  - **how this meets the hard limit:** before the disarm the lease's hard
    limit still ends the quiet time by itself, as above. After the disarm
    there is no limit that ends by itself (the named exception); the
    helper's alert and `move end` are what replace it when the control
    server cannot.

### If the control server stops part way

`moves` records the step reached.

- Before step 7a, a restarted control server puts things back as in the
  table, the same way a restore that was cut short is put back. If it is
  down longer than the hard limit, A's helper has already ended the quiet
  time by itself.
- During step 7a `server_id` is still A, so A is live. A restarted control
  server puts back to A; the lease ends A's quiet time even before that.
- 7b's switch (`server_id`, the settings, the copies becoming the parts) is
  one transaction, written only after A's helper disarmed. If it was
  written, a restarted control server finishes the switch on B (fix
  forward); if not, it asks A's helper again: still quiet and disarmed,
  with no Redis pause lapsed since step 5, it goes on with 7b; otherwise it
  puts back.
- A helper that ran `move end` while the control server was down: the
  rule under `move end` above decides, before anything else; after the
  switch, that is the owner's choice of copy.
- A 7b whose transaction fails after the disarm (before any visitor reached
  B) puts back: the control server tells A's helper to end the quiet time,
  which a disarmed lease then does only on that explicit word.

### Part users on B (new pieces for step 6)

Today's user jobs can't do this, so the build adds:

- **A job sent to B's helper for the copy.** `targetOf`
  (internal/databases/users.go) reads the environment's `server_id`, which
  is A until 7b, and the live database's id. The move uses its own target:
  B's server and the **copy's** service id, with the live database's
  settings for the engine, names and owner. It sends `DBUserEnsure` there
  for each part user, with the password Stackstead keeps for it.
- **A proof that works before the app is on B, and writes.** The helper's
  proof (`proveUser`, agent/dbuser.go) looks for the app in the desired
  state and refuses when it isn't there, and its SQL only selects. The move
  adds `DBUserProveCopy`: the helper runs `psql` as the part user from a
  short-lived container on **B's copy network** (where the app will run),
  so the network path, the address and `pg_hba` are tested as the app
  will use them, and in one transaction does `set role` to the data role,
  creates a temporary table, inserts a row, then rolls back. No app on B
  is needed, and nothing is left.
- **Results kept off A's rows.** The answers go to the move's own record
  (per part user: proved, or why not), never to `database_users`, whose
  `proof_at`/`proof_error` describe A's users. A failure never goes
  through `proveAs`: nothing sends `DBUserEnsure` to A, and no sign-in
  alert is raised for A. It fails step 6 with "web could not sign in to
  db on B: …", and the move puts back as 6 does.
- At 7b these users are the parts' users, with nothing remade:
  `RemakeUsers` is not called for a move.

### Point-in-time and backups after the move

- Backups go on from B into the same storage under the same parts, so the
  restore points before and after the move form one history.
- A database that sends each change off the server (PITR) starts a new
  timeline on B. Points before the move stay restorable from the old
  timeline, as after a restore (#1170).

## Addresses

From step 7b, **A's proxy forwards every host of the environment to B**,
whoever keeps its DNS.

**How A keeps these routes once it runs nothing of the environment:** A's
desired state gets a forward entry of its own, beside its services: the
host, B's address, and the paths (all, plus `/.well-known/acme-challenge/`
on port 80). The helper's proxy builds a route from each entry as it builds
a part's route today, and keeps it while the entry is in the desired state.
The control server takes an entry out when its time is up (below), and
"Remove the old copy" waits for that. A helper older than this feature
cannot hold such an entry, so the move is refused before it starts when A's
helper is older (as for B).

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
  the host at B's address, then for the TTL it saw plus 10 minutes, and
  **never longer than the proxy hosts below**: at most 14 days, and never
  past 3 days before A's certificate for it runs out. The address says
  "Points at A; change its DNS to B (IP). A forwards it until 18 Dec, then
  stops." The owners get the same alerts: 3 days before that date, and
  when it stops.

- **Hosts behind a proxy Stackstead doesn't manage** (Cloudflare proxied
  in an account Stackstead doesn't keep, a CDN): a lookup shows the proxy's
  address, never B's, so the rule above would forward for ever. A forwards
  such a host (one whose lookup shows neither A nor B) for **at most 14
  days**, and never past 3 days before A's certificate for it runs out
  (below). The address says "Behind a proxy (the lookup shows 104.16.0.1,
  not B). Point the proxy's origin at B (IP). A forwards until 18 Dec, then
  stops." The owners get an alert 3 days before that date, and when it
  stops: "A stopped forwarding shop.example.com. If its proxy still points
  at A, visitors get an error."
- **A's own certificates for forwarded hosts** are not renewed: port 80's
  challenge goes to B, so A's renewal would fail. A Let's Encrypt
  certificate is renewed with 30 days left, so A holds one with about 30
  days or more when forwarding starts; every limit above ends forwarding
  before it runs out.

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
  - "End the quiet time on A", on the move's progress line, owners only;
  - the address note above.
- **The drawing's toast says the old parts were removed.** The brief says
  to keep them until the person removes them, so the toast says they are
  kept. The owner's words win over the drawing.

## Test plan for the build (the parts this design adds)

- End and the commit at once: two transactions on the same `moves` row,
  End's mark and 7b's check, run in both orders and interleaved under the
  row lock; exactly one wins, and the helper refuses to undo after it has
  acknowledged a commit.
- A part user that owns something made after the start (a table under
  `SET ROLE NONE`, a large object, a materialized view): step 5's check,
  run after the revoke, stops the move and puts back.
- A `SECURITY DEFINER` function owned by the data role: a part cannot call
  it during the quiet time, and its grants are exactly as before after
  every way out.
- `stackstead_changer` cannot write during the quiet time; an open change
  window refuses the move.
- The control server stopped after the disarm: the helper's Telegram alert
  at 10 minutes, the motd line, and `move end` (refused after a commit
  acknowledgement).
- `move end` after the switch was written but before A's helper heard it:
  the control server takes B's routes out and stops B's parts, puts
  nothing back by itself, and tells the owners with both times; Keep A
  writes `server_id`, settings and DNS back to A and keeps B's volumes;
  Keep B restarts B and keeps A's volumes; nothing is deleted.
- A move where B's app logs in as its own part user and writes: step 6
  makes and proves every part user on B's copy (the write proof run from
  a container on B's copy network, before the app is on B), B's app starts
  at 7a and writes as that user, A's `database_users` rows are unchanged,
  and no `DBUserEnsure` reaches A, also when a proof on B fails.
- A user proof due during the quiet time: none runs for the environment,
  no `DBUserEnsure`/`DBUserMake` is sent, and A's helper refuses one sent
  by hand under a lease; the part user stays out of the data role.

## Outside systems

| System | What it assumes | Is it true | On failure |
|---|---|---|---|
| Backup storage | reachable from A and B, not on A | checked before the start | step 1 or 3 fails; nothing changed |
| Cloudflare DNS | the API token can edit the records | already used by `moveDomainRecords` | 7b fixes forward and retries; A keeps forwarding |
| Other DNS | the person changes it | shown on the address | A forwards until it does, at most 14 days and never past 3 days before A's certificate runs out, with alerts |
| Let's Encrypt | can reach B for the challenge | via A's forward of port 80 | B keeps trying; visitors still reach B through A, which serves its own certificate for the host |
| Redis / Valkey on A | `CLIENT PAUSE <ms> WRITE` holds writes and keeps reads; `INFO server` gives a `run_id` that changes on every restart | both in Redis 6.2+ and every Valkey; Stackstead's Redis-like engines are newer | an engine without `WRITE` pauses refuses the move at "Before it starts"; a changed `run_id` answers "not quiet" before the commit, and after it is the named gap (seconds) above |
| Clocks of A and the control server | none: every age is measured on one machine (A's monotonic clock for renewals, the control server's for the round trip) | by design | a wall-clock jump on A only matters across a helper restart, and a jump forward makes a lapse, which goes back to A |
| Let's Encrypt, A's renewals | A's certificate for a forwarded host stays valid while A forwards | A does not renew forwarded hosts (the challenge goes to B); forwarding always ends at least 3 days before its certificate does | if a certificate had already failed to renew, forwarding ends 3 days before it runs out, with the owners told |
| Proxies Stackstead doesn't manage (Cloudflare proxied elsewhere, a CDN) | someone points the proxy's origin at B | not checkable: the lookup shows the proxy | A forwards at most 14 days, with an alert 3 days before and when it stops |
| PostgreSQL ownership | parts' own users own nothing, so revoking the data role stops their writes | checked from `pg_shdepend` in every database of the part before the start and again at step 5, after the revoke | the move is refused, naming the objects, with "Give them to the data role" |
| Clients logging in as a database's main user | none outside Stackstead | checked in `pg_stat_activity` at the start | a warning: their writes in the quiet time are lost |
| `SECURITY DEFINER` functions | none owned by the data role or the main user write during the quiet time | not true in general | `EXECUTE` is taken away for the quiet time and given back exactly |
| The owners' Telegram alert channels | one exists, for the helper's own alert when the control server is gone (channels are email or Telegram) | not always | the helper's journal and motd lines only; the confirm says so |
| Telegram's API from A | A can reach api.telegram.org | not checked before the move | the send fails and is logged; journal and motd still hold the words |
| DNS caches of A's address | visitors and resolvers keep A's address after the commit until their cache runs out | true; Cloudflare records Stackstead keeps have a short TTL, other DNS whatever the person set | A forwards them to B (see "Addresses"); A's Redis stays paused until its helper removes it, so nothing they do is written on A |

## What the build found

- Piece 4a (the copy, steps 1 to 4): step 1's backups are runs with trigger
  `move`. They follow no policy (every part with data is backed up, policy
  or not) and run no retention, which the move's lock holds back. Steps 3
  and 4 run together, part by part, through the restore tests' own restore
  and check, on B: a database copy runs there with the restore tests'
  limits (512 MB, one CPU) until step 7a starts it as the part would run.
  A move is held by the control server process that runs it; a running
  move no process holds (the control server restarted) is put back at the
  next scheduler tick. The copies of an open move are never removed by the
  24-hour clean-up of test copies.
- Piece 4b, steps 5 and 6: a database's last copy is a fresh one (its copy
  on B is stopped and its volume removed, then the last point is restored
  and started as at step 3); volumes are restored over step 3's copy, one
  volume at a time with the volume as restic's target, so `--delete`
  never reaches past it (`RestoreTarget.Over`, a helper with
  `HelperCaps.MoveRestore`, which the move check now asks of B). The
  move never takes a backup already queued (a schedule's) for its own: it
  waits for it, then queues its own. A Redis copy is now given its data
  before it starts: restore tests started it empty, so a Redis with keys
  failed its test. The part users' proof on B (`DBUserProveCopy`) signs
  in from a short-lived container on the copy's network and, as the data
  role, makes a temporary table and writes a row in a transaction it
  rolls back. **Stop** (owners) puts back a move at any step before the
  switch.
- Piece 4b, the switch (7a, 7b, 8): **nothing of the app starts on B
  before 7b's switch is written** (#1416): 7a no longer starts B's copies
  as the parts would run, because a worker, cron job or queue consumer
  started there could take jobs from B's copy of the queue, or send mail or
  take a payment, while A may still be the app. B holds only the database
  copies (no schedule, no ports) until the switch; they stop just before
  it, so a part never starts on a volume a copy still has open. The parts
  start on B from the switch, from the same volumes, and are health-checked
  after it: one that does not run leaves the move "switched", saying what
  needs attention, and it is tried again each minute (fix forward). The
  switch changes no image and runs no deploy: what each part runs is its
  last deploy's, with B's volumes (and a new timeline for a database that
  sends its changes), so changes waiting to deploy stay waiting.
- A control server that restarts with a move still running before the
  switch (disarmed or not) puts it back, rather than asking A to go on:
  no visitor has reached B, and A's helper undoes a disarmed lease on that
  word.
- Stop and the switch take the move's row in their own transactions;
  Stop marks it ended in its transaction, so a switch after it never
  writes. A put back first ends the move's own steps in this process and
  waits for them, so no step sends anything after it (no arm after the
  undo, no copy made again after the copies were removed); A's helper also
  refuses an arm for a move whose quiet time already ended there (#1429
  review). An undo for a move that committed is refused, also once its
  lease is gone (#1397).
- The forward: A's proxy sends the visitor's Host on to B (Caddy would
  send B's address to an HTTPS upstream). B answers the forwarded leg as
  `move-<id>.stackstead.internal`, a certificate from Stackstead's own
  authority that B holds only while something is forwarded to it. Until
  the per-host rules (DNS lookups, Cloudflare TTL, certificates) come with
  the old copy's piece, every address is forwarded for 14 days. Visitors'
  own addresses reach B's app as A's, while the forward is used.
- After the switch, A's quiet time may be over: "move end" ran there (A's
  helper says when, with a renewal's or a commit's answer), it holds none
  for the move and refuses the commit, or a Redis pause lapsed after the
  disarm (#1433 reviews). The move then waits for an owner: B's desired
  state leaves the environment out (its containers go, its volumes stay),
  A's never had it since the switch, and A still forwards to B, which
  answers the addresses with nothing. The owners get an alert ("Keep the
  copy on B", an outage), resolved when the copy is kept. A's helper is
  told the move waits (`choose`), so its own alert says so and never asks
  for "move end". The commit is read against the move's state just before
  it is sent; a commit answer that comes after the move began waiting
  changes nothing but marks that A took the switch. A commit refused for a
  reason that says nothing of the quiet time (A could not keep it on disk)
  is tried again on the next round.
- **One choice in 1.9.1: Keep B** (owner, 2026-12-06, after #1433's third
  review). It keeps the copy on B and A's volumes as the old copy, and
  ends A's lease with an undo, asked until A answers (A's parts are gone
  for good there, so nothing is left to give back). Keep A is refused
  before anything changes: A's database was read-only during the move, so
  B's copy has its data (at most a cache's or a session store's last
  writes are not in it), and staying on A after an interrupted switch is
  not offered yet (#1470: an undo while A has no parts strikes the
  database's steps without running them, and a commit whose answer was
  lost can't be undone). The code only Keep A used was removed (the
  `keepCopy` branch and `keepASettings`); the switch still records A's
  volume names (`renames`, `adopted`) for #1470.
- After a move ends with A armed, Stackstead asks A's helper to give the
  writes back until it says it did: three tries at once, then every round
  and whenever A's helper connects, also after a control server restart
  between ending the move and the undo (#1433 review). A disarmed quiet
  time never ends by itself, so the move never says it does.
- "End the quiet time on A" is Stop once A is disarmed: it asks for the
  app's name, and once the switch is written it is refused with the
  design's words.
