# 0018: Volumes left behind by deploys (#227)

Date: 2026-12-04. Status: approved by the owner (2026-12-05, "Approve with the fixes"), after six rounds of review. It is built in this PR, into release/1.8.0, which waits for the owner's review before it merges.

## The question

Many images say "keep this folder" with a `VOLUME` line: PostgreSQL, MySQL, Redis, and plenty of app images. When nobody gives that folder a name, Docker makes an anonymous volume, with a random name and no owner. Removing the container leaves the volume behind. A Dokploy server we looked at had 982 of them.

Stackstead does the same today:

- It never reads an image's `VOLUME` lines (`ImageInspect` is used only for digests).
- Every `ContainerRemove` is `{Force: true}`, without removing volumes (`agent/docker/driver.go:310, :372, :416, :773`, `oneshot.go:123`, `builder.go:69`).
- The copy of a stopped part is removed too (`reconcile.go:479-485`). Its anonymous volume, which may hold a database's only data, is then mounted by nothing, and nothing records whose it was.

So each deploy of such an image leaves one more volume behind. Nothing lists them. The disk report puts them under "Other", and its clean-up never touches volumes.

Three parts, as the brief asks: keep-this-folder lines; cleaning up behind itself; the unused list on the server's page.

Removing data is permanent. Nothing is removed without the person's confirm naming each volume and its size. A volume that any part, backup, restore, move or Stackstead itself still names is never offered.

## Decision

### 0. Remember whose anonymous volumes are, from now on

This comes before anything else in this PR.

- The helper already lists each copy's mounts (`Beside`). With each copy's state it now sends the copy's anonymous volumes and the folder each is mounted at.
- The control server keeps them in a new table, `part_volumes_seen (service_id, server_id, folder, volume, first_seen, last_seen)`.
- The rows stay after the copy is removed, so a stopped part's data keeps its owner. They go only when the part is deleted and its deleted-app backups are gone.

### 1. Keep-this-folder lines: stop making new ones

At every deploy, the helper reads the image's `Config.Volumes`.

**What counts as covered.** A folder is covered when a part volume is mounted at the same folder, at a parent of it, or at a folder inside it.

- PostgreSQL 18 declares `VOLUME /var/lib/postgresql` while its data lives in `/var/lib/postgresql/18/docker`, so a managed database's volume covers it.
- When the part volume is inside the declared folder, Docker still makes an anonymous volume for the declared folder itself. That volume holds only the mount point of the real one. Part 2 removes it with its copy, and that never touches the named volume inside it.

**The line.** Each folder no part volume covers gets a line in the part's settings, in the **Storage** group: "The image keeps `/data`". It has one choice:

- **Keep it** (the default). The folder gets a named volume, reused by every deploy: one per folder, not one per deploy.
  - Its name is `ss-vol-<env>-<part>-<folder>`, made the usual way (`deploys.VolumeName`) and labelled as Stackstead's.
  - It is backed up like any other part volume.
- **Don't keep it.** The folder starts empty in each new copy, and its volume is removed with the old copy (part 2).

**Before anything is made: finding the data that is already there.** A part that already ran has its data in an anonymous volume. Making a new empty volume would hide that data, and then offer it for removal. So before making anything, the deploy looks for that data in this order:

1. **A copy of the part, running or stopped**, that has an anonymous volume mounted at that folder.
2. **This part's own record** (`part_volumes_seen`) for that folder, on this server, whose volume still exists. This covers a stopped part whose copy was already removed.
3. **Neither, but the part ran on this server before, and the server has unmounted anonymous volumes.** The deploy stops before it creates anything and asks the person, whatever the volumes hold. A "Files" folder can be the data just as much as a database folder can. The question lists every unmounted anonymous volume made since the part first ran on this server (Docker's `CreatedAt`), with its size, guess and last change. A volume held back as maybe **another** stopped part's data (part 3) is left out of the question; a volume held back for this part itself is shown first, named as such. Those whose guess fits the folder come first: "postgres keeps `/var/lib/postgresql/data`. This server has 3 unused volumes made since postgres first ran here: `3f9c…` (PostgreSQL data, 1.8 GB, last changed 3 Oct), `a71e…` (Files, 40 MB, 28 Nov), `b02d…` (Empty). Use one, or start empty?" Nothing is made until they answer.
4. **The part never ran on this server, or no unmounted anonymous volume exists.** A new named volume, empty.

**Adopting.** In cases 1 to 3, the found volume is **adopted**:

- It is recorded in the part's settings under its existing name and marked `adopted`, and it is reused from then on. Nothing is copied, nothing moves.
- Docker cannot add labels to a volume that already exists, so `EnsureVolume` accepts an unlabelled volume when the settings name it as adopted.

**Copies.** A kept folder is one folder shared by every copy. Two database processes on one folder corrupt it.

- **A part with one copy:** a kept folder turns on **One copy at a time** for that part, so a deploy stops the old copy before it starts the new one. The line says so.
- **A part with 2 or more copies:** a deploy with a kept image folder is refused, in plain words: "web runs 3 copies, and the image keeps `/data`: every copy would write the same folder. Run 1 copy, or choose Don't keep for it." The same refusal applies when copies are raised later without a deploy: saving 2 or more copies, from the part's settings or a scale action, is refused while a kept image folder is on.

**What it assumes:**

| Assumption | Is it true | When it fails |
|---|---|---|
| The image's `Config.Volumes` is readable at deploy | Yes, from the image the deploy just pulled or built | The deploy goes on as today, and says the folders could not be read |
| A copy's anonymous mount at the folder is the data to keep | Yes, it is what the app writes to | Not found (an old stopped part from before this change): case 3 asks the person |
| A guess from marker files fits the folder | Only a hint | It is never used without the person's answer |

### 2. Clean up behind itself

When Stackstead removes an old copy of a part, it removes the copy's anonymous volumes with it (`RemoveVolumes: true`, the same as `docker rm -v`), but only when:

- every anonymous volume of that copy is for a "Don't keep" folder, or a folder covered by a part volume inside it (part 1), **and**
- none of them is recorded as adopted.

Docker removes only that container's **anonymous** volumes this way. Named volumes are never removed by it. It happens only where the old copy is removed today: after the new copy is healthy, or when a failed start is cleaned up.

**One-off containers too.** One-offs are made and removed far more often than copies, so they would flood a server with anonymous volumes. A minutely scheduled run on an image that keeps a folder leaves about 1,440 a day, and each would then show in the deploy question (case 3). So every one-off is removed with its anonymous volumes as well:

- **Release steps and scheduled runs** (`Exec`, `driver.go:768-772`) run with their part's own mounts, as today. A kept folder is mounted from the part's named volume, so it gets no anonymous volume. Every anonymous volume such a one-off has is for a folder that is covered or set to Don't keep, and its remove passes `RemoveVolumes: true`.
- **Stackstead's own jobs** (`RunOnce`, `oneshot.go:121-123`: restic, wal-g base backups and restores, file jobs) keep their data only in the named volumes they mount. Their remove passes `RemoveVolumes: true` too.
- **Named volumes stay.** Named volumes, the part's and the jobs' alike, are never touched by it.

### 3. The unused list on the server's page

**What the helper reports.** A new helper job, `volumeList`, returns every volume on the server:

- its name, labels, size and creation time;
- which containers mount it, running or stopped;
- when its folder last changed (the modification time of its `Mountpoint`'s top folder);
- a guess at what it holds, from marker files:

| Marker file | Guess |
|---|---|
| `PG_VERSION` | PostgreSQL data |
| `ibdata1` or `mysql/` | MySQL or MariaDB data |
| `dump.rdb` or `appendonly*` | Redis or Valkey data |
| `WiredTiger` | MongoDB data |
| nothing in it | Empty |
| anything else | Files |

**What counts as unused.** The control server offers a volume only when every one of these holds:

1. **No container on the server mounts it**, running or stopped, **and no Swarm service names it.** A Dokploy app runs as a Swarm service. When that service is scaled to 0, or is between tasks, it has no container, but its spec still names the volume.
   - The helper reads every service spec (`ServiceList`, the mounts in each task template), and a volume any service names is left out of the list.
   - Reading the specs needs a Swarm manager. A labels-only hold-back would not be enough: volumes mounted by `docker service create`, as Dokploy's Applications are, carry no stack label.
   - So when the server may be in a Swarm and its services cannot be read, **no volume at all** is offered or removed on that server. "May be in a Swarm" is any `Info.Swarm.LocalNodeState` but `inactive`: `active`, and also `locked`, `pending` and `error`, where the node is in a Swarm but `ServiceList` cannot be read. That covers a worker node, a locked or joining manager, and a `ServiceList` that fails or times out. Only `inactive` (no Swarm) goes on without the service list.
   - The panel says why, in place of the list: "edge-01 is a Swarm worker, so Stackstead cannot see which volumes its services use. Nothing is offered for removal here." When the read failed, it says "could not read its Swarm services" instead of "is a Swarm worker"; when the node is locked, joining or in error, it says "is in a Swarm that is locked" (or "still joining its Swarm", "in a Swarm that reports an error").
   - The bar's group still shows their size as **Volumes nothing mounts**, without Review.
2. **It does not carry Stackstead's label** (`stackstead.managed=true`). This covers every volume Stackstead made, whether or not anything records an owner:
   - the web proxy's `-data`, `-config` and `-admin` volumes (`proxy.go:145`), which hold its TLS certificates and ACME account and are unmounted whenever the proxy is removed because a port is held (`proxy.go:134-143`);
   - `stackstead-restic-cache` (`restic.go:32`). Today it has **no** label: Docker makes it from the job's mount (`restic.go:104`, `oneshot.go:112`), and it is unmounted between backups. This PR makes it with `EnsureVolume` before each job, so new ones carry the label. `EnsureVolume` refuses an existing volume without the label, so for this one name it uses the existing unlabelled cache as it is. A cache that already exists without the label is excluded **by name**, together with the other names Stackstead uses (`stackstead-buildkit`, the proxy's volumes), so a missing label never makes one of them unused;
   - wal-g's `-wal` volumes and restore volumes (`restore.go:82, :105`);
   - `stackstead-buildkit`;
   - every part and database volume.
3. **Nothing Stackstead keeps names it**:
   - any part's `settings` or `live_settings` volumes, mapped to their Docker names, in every workspace with an environment on the server;
   - adopted volumes;
   - `part_volumes_seen` rows of parts that still exist;
   - managed databases;
   - `backup_runs.volumes`;
   - `deleted_app_points.volumes`, and deleted apps' sealed plans while their backups are kept;
   - restore copies (`restores.detail` volumes and stored volumes);
   - database upgrades not yet cleaned (`OldOnServer`, `NewOnServer`);
   - **moves**: after an app moves to another server, its volumes on the old server are kept as the fallback until the move's 30-day reminder ends (#1336), and they are named by the move until then.
4. **It is not held back as maybe a stopped part's data** (below).
5. **It is not marked "Keep"** on this list (below).

If any lookup fails, nothing is offered: an unknown answer is never read as "unused".

**Stopped parts' data from before this change.** `part_volumes_seen` starts with this PR. A part stopped before then already had its copy removed (`reconcile.go:479-485`), so its anonymous volume has no owner on record, and Stackstead cannot know for sure whose it is. So it holds back rather than guess:

- **Held back.** An unmounted anonymous volume is held back when it was made (Docker's `CreatedAt`) while a part on this server existed whose image keeps a folder, that part is now stopped or was deleted with backups still kept, and it has no recorded or adopted volume for that folder. It shows in the list under **May be a stopped part's data**, naming the parts ("may be shop-db's data, stopped since 2 Oct"), with **no Remove** on it.
- **Freed for the list.** It leaves that group only when every such part is deployed again (its adoption question settles it) or deleted for good.
- **Before Stackstead ran parts here.** Volumes made before Stackstead first ran any part on this server, such as Dokploy's, are not held back by this rule.
- **When Stackstead cannot tell what a part's image keeps** (its image is gone from the server and the registry), every unmounted anonymous volume made while that part existed is held back the same way.

**Where it shows.** The server's Overview has the "What fills the disk" panel.

- Unused volumes get their own group in its bar, **Volumes nothing uses**, taken out of "Other".
- Under the bar is one line: "12 volumes nothing uses, 4.3 GB. Review". Review opens a panel listing them largest first.
- Each row shows the volume's name, size, guess, when it was made and when it last changed, plus Docker's labels when it has any (Dokploy and Compose labels name their project).
- On each row the person can choose:
  - **Keep:** it leaves the list for good, recorded per server, and can be undone from a "Kept" filter.
  - **Remove:** ticks it for removal.

This is placed by the #1039 rules, since the screen already answers "what fills this server's disk". It is a drawn screen, so this PR waits for your "merge" after you have seen it live.

**Removing.** The person picks "Remove 3 volumes, 2.1 GB". A confirm names each volume and its size: "Remove these volumes for good? 3f9c… (PostgreSQL data, 1.8 GB), …". A volume that belongs to another tool's app (a Dokploy or Compose project label) also names that app, and says its data goes with the volume. It says the app is **stopped** only when Stackstead knows that: no container and no Swarm service on the server carries that app's project label. Otherwise it says "nothing on this server uses it now". There is no select-all-and-go, and nothing is ever removed on a schedule, even an empty volume.

Then:

1. **The helper must be online.** If the server's helper is not connected now, the action is refused with "edge-01's helper is offline; try again when it is back". The job is never queued for later.
2. **The control server checks again.** It goes through `internal/actions` as `server.volumes.remove`, with one activity line per volume, naming it and its size. Just before sending, the control server runs the unused test again, fresh. Any volume no longer unused is dropped and named in the result.
3. **The helper checks again, right before each removal.** It gets a new job kind, `volumeRemoveUnused`. Today's `volumeRemove`, which refuses unlabelled volumes, stays as it is. For each volume, the helper checks all of these just before removing it:
   - It does not carry Stackstead's label.
   - No container mounts it, from a fresh container list, and no Swarm service names it, from a fresh service list. When the server's `LocalNodeState` is anything but `inactive` and its services cannot be read, the helper removes nothing and answers why for each volume.
   - No part, backup, restore or move names it. The helper checks the newest desired state it holds (every part volume and adopted volume on the server, sent with each reconcile) and the volumes its own running jobs mount (backups, restores, upgrades).
   - Its size, measured now from its `Mountpoint` and not taken from the 15-minute cache, is no larger than the size the person saw.
   - It is not one of the names Stackstead uses (the restic cache, buildkit, the proxy's volumes).
4. **The helper removes it without force.** Docker itself refuses a volume in use.

Each volume's result is said on its own line: removed, or not removed and why. One failure does not stop the others.

### Storage

- `part_volumes_seen`, in migration 00122.
- `kept_volumes (server_id, name, kept_by, kept_at)`, in migration 00123.

Numbers 00120 and 00121 are #306's and #308's. Before the PR is ready I will check that both numbers are still free on release/1.8.0.

## Outside systems

- **Docker's volume API** (list, inspect, disk usage, remove).
  - Disk usage can take long on a server with hundreds of volumes. It is cached for the list, and the job has a time limit.
  - The removal check measures the one volume afresh.
  - If the list fails, the panel says the volumes could not be listed and offers nothing.
- **The volume's folder on disk.** The helper reads the volume's `Mountpoint` as Docker reports it, so a moved Docker root is handled. The helper runs as root.
  - If the folder cannot be read, the guess is "Unknown" and the time it last changed is left blank. The volume is still listed, but it cannot be removed, because its size cannot be checked again.
- **Dokploy and Compose volumes, including named volumes of their stopped apps.** They carry their own labels, and Stackstead names none of them, so they show as unused when no container mounts them. Today's disk note says "What Dokploy left is not Stackstead's to delete". **The owner's answer (2026-12-04, "Remove, with confirm"):** they are listed with Remove. The confirm names each volume, its app (from its Dokploy or Compose project label), and its size, and says that the app is stopped and its data goes with it: "`shop_db-data` (Compose project shop, 2.3 GB): the app shop is stopped, and its data goes with this volume." "Stopped" is said only when Stackstead knows it: no container and no Swarm service carries that project's label. A volume that a Swarm service still names, even one scaled to 0, is never listed. Stackstead never removes them on its own. The disk note changes to match.

## Is it Stackstead's job

- **Not making new orphans, and cleaning up after itself:** yes. Its own deploys make them.
- **Listing what is unused on a server it manages:** yes. It already reports the disk.
- **Removing volumes it did not make:** only on the person's confirm, one named volume at a time, and only while its helper is there to check again.

## What the build found

- **A part volume at a parent folder does not cover the image's folder.** Docker still mounts an anonymous volume at the exact folder, over the parent's. So such a folder gets its own line, like one nothing covers.
- **The part settings have no Storage group.** The image-folder lines sit beside the Volumes line, in **Memory, CPU & copies**.
- **Moves (#546):** a part of an environment moved away from the server still names its volumes there until 30 days after the move ended.
- **The deleted-app rule is broad.** A deleted app whose backups are kept holds back every unmounted anonymous volume made before it was deleted, on any server of a workspace it had an environment in, including volumes made before Stackstead first ran a part there. It cannot say which server it ran on, or when it first deployed, once its environments are gone.
- **Only a deploy marks a volume adopted.** Settings saved by a person, a new part or an import keep the marks only as the last deploy left them, so nobody can mount a volume of their choosing by calling it adopted. Only a volume Docker named itself can be adopted; the helper refuses any other.
- **Copies are checked on every deploy** of a part whose image keeps a folder, copies read from a variable included, before anything is saved.
- **Don't keep** stops mounting the volume made or adopted for that folder. That volume is not removed: an adopted one stays on record as the part's, so it is never offered either, and an old copy that still holds it is never removed with its anonymous volumes.
- **A restore of an adopted volume** makes a copy with a short name of the environment's (`data-<first 12 characters>-r<suffix>`), so the part's setting can hold it once applied.
- **The deploy's question is a step of its own,** "Image folders", after the image is downloaded.

## Questions for review

1. Answered (2026-12-04): Dokploy's and Compose's leftovers, named volumes of stopped apps included, are listed with Remove and a confirm that names the volume, its app and size, and says the app is stopped and its data goes with it.
2. **"Keep" is the default for every image's folder.** The other choice is "Keep" only for database images, and "Don't keep" for the rest.
3. **2 or more copies with a kept folder.** The default built refuses the deploy. The other choice is a warning, like today's shared-volume warning (#789).
4. **"Attach to a part"** (#227's third choice) is left out. Restoring from a backup already covers moving data in, and it can follow later.
