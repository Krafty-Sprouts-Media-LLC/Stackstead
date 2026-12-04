# 0018: Volumes left behind by deploys (#227)

Date: 2026-12-04. Status: proposed. This is the design only. It is built in this PR after review.

## The question

Many images say "keep this folder" with a `VOLUME` line: PostgreSQL, MySQL, Redis, and plenty of app images. When nobody gives that folder a name, Docker makes an anonymous volume, a random name with no owner. Removing the container leaves the volume behind. A Dokploy server we looked at had 982 of them.

Stackstead does the same today:

- It never reads an image's `VOLUME` lines (`ImageInspect` is used only for digests).
- Every `ContainerRemove` is `{Force: true}`, without removing volumes (`agent/docker/driver.go:310, :372, :416, :773`, `oneshot.go:123`, `builder.go:69`).

So each deploy of such an image leaves one more volume behind. Nothing lists them. The disk report puts them under "Other", and its clean-up never touches volumes.

Three parts, as the brief asks:

1. Keep-this-folder lines.
2. Cleaning up behind itself.
3. The unused list on the server's page.

Removing data is permanent. So nothing is removed without the person's confirm naming each volume and its size, and a volume that any app or backup still names is never offered.

## Decision

### 1. Keep-this-folder lines: stop making new ones

At every deploy, the helper reads the image's `Config.Volumes`. For each folder that no part volume already covers, the part gets a line in its settings, in the **Storage** group: "The image keeps `/var/lib/postgresql/data`".

The line has one choice:

- **Keep it (the default).** The folder gets a named volume, reused by every deploy, so there is one per folder and not one per deploy.
  - Its name is `ss-vol-<env>-<part>-<folder>`, made the usual way (`deploys.VolumeName`) and labelled as Stackstead's.
  - It is backed up like any other part volume.
  - "Keep" is the default for every image, not only databases. Keeping data the image asked to keep is never a loss. The cost is disk, and the list below shows it.
- **Don't keep it.** The folder starts empty in each new copy, and its volume is removed with the old copy (part 2).

**A part that already runs** has its data in today's anonymous volume. Switching that part to a new empty volume would lose the data. So on the first deploy after this change, Stackstead adopts the anonymous volume:

- The volume mounted at that folder in the running copy is recorded as the part's volume, under its existing name.
- It is reused from then on. Nothing is copied and nothing moves.
- Docker cannot add labels to a volume that already exists. So an adopted volume is marked `adopted` in the part's settings, and `EnsureVolume` accepts it unlabelled when the settings name it.

**What it assumes:**

| Assumption | Is it true | When it fails |
|---|---|---|
| The image's `Config.Volumes` is readable at deploy | Yes, from the image the deploy just pulled or built | The deploy goes on as today, and the copy says the folders could not be read |
| The running copy's mount at that folder is the data to keep | Yes, it is the volume the app writes to now | No running copy (stopped part): a new named volume is made, and the old anonymous one shows in the unused list (part 3), where the person can see it |

### 2. Clean up behind itself

When Stackstead removes an old copy of a part that has a "Don't keep" folder, it removes the copy's anonymous volumes with it (`RemoveVolumes: true`, the same as `docker rm -v`).

- Docker removes only that container's **anonymous** volumes this way. Named volumes are never removed by it, so part volumes, databases and adopted volumes are safe.
- This happens only where the old copy is removed today: after the new copy is healthy, or when a failed start is cleaned up.
- Parts set to "Keep" have no anonymous volumes left, so for them nothing changes.

### 3. The unused list on the server's page

**What the helper reports.** A new helper job, `volumeList`, returns every volume on the server:

- its name, labels, size and creation time;
- which containers mount it, running or not;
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

Sizes come from Docker's disk usage, which the helper already caches for 15 minutes.

**What counts as unused.** The control server offers a volume only when every one of these holds:

1. **No container on the server mounts it**, running or stopped.
2. **Nothing Stackstead keeps names it:**
   - any part's `settings` or `live_settings` volumes, mapped to their Docker names, in every workspace with an environment on the server;
   - managed databases;
   - `backup_runs.volumes`;
   - `deleted_app_points.volumes`, and deleted apps' sealed plans while their backups are kept;
   - restore copies (`restores.detail` volumes and stored volumes);
   - database upgrades not yet cleaned (`OldOnServer`, `NewOnServer`);
   - adopted volumes;
   - the builder's `stackstead-buildkit`.
3. **It is not marked "Keep"** on this list (below).

If any lookup in step 2 fails, nothing is offered. An unknown answer is never read as "unused".

**Where it shows.** The server's Overview has the "What fills the disk" panel.

- Unused volumes become their own group in the bar, **Volumes nothing uses**, taken out of "Other".
- Under the bar is one line: "12 volumes nothing uses, 4.3 GB. Review". Review opens a panel that lists them largest first.
- Each row shows the name, size, the guess, when it was made and when it last changed, and Docker's labels when it has any (Dokploy and Compose labels name their project).
- Each row has two choices:
  - **Keep:** it leaves the list for good, recorded per server. Keep can be undone from a "Kept" filter.
  - **Remove:** tick it for removal.

This is placed by the #1039 rules: the screen already answers "what fills this server's disk". It is a drawn screen, so this PR waits for your "merge" after you see it live.

**Removing.** "Remove 3 volumes, 2.1 GB" opens a confirm that names each volume and its size: "Remove these volumes for good? 3f9c… (PostgreSQL data, 1.8 GB), …". There is no select-all-and-go, and nothing is removed on a schedule, even an empty volume. When the person confirms:

- The remove goes through `internal/actions` as `server.volumes.remove`, with one activity line per volume, naming it and its size.
- Just before sending, the control server runs the unused test again, fresh. Any volume that is no longer unused is dropped and named in the result.
- The helper gets a new job kind, `volumeRemoveUnused`. It is separate from today's `volumeRemove`, which refuses unlabelled volumes and stays as it is. For each name the helper:
  1. checks again that no container mounts it;
  2. checks the size is within 10% of the size the person saw, so a volume that filled up since is not removed;
  3. removes it without force. Docker itself refuses a volume in use.
- Each volume's result is said on its own line: removed, or not removed and why. One failure does not stop the others.

### Storage

Migration 00122 adds `kept_volumes (server_id, name, kept_by, kept_at)`. Numbers 00120 and 00121 are #306's and #308's. I will check the number is still free on release/1.8.0 before the PR is ready.

## Outside systems

- **Docker's volume API** (list, inspect, disk usage, remove):
  - Disk usage can take long on a server with hundreds of volumes. It is cached for 15 minutes, and the job has a time limit.
  - If the list fails, the panel says the volumes could not be listed and offers nothing.
- **The volume's folder on disk.** The helper reads its `Mountpoint`, which Docker reports, so a moved Docker root is handled. The helper runs as root, so it can read it.
  - If the folder cannot be read, the guess is "Unknown" and the last-changed time is left blank. The volume is still listed.
- **Dokploy and Compose volumes.** Their volumes carry their own labels and are not named by Stackstead, so they show as unused when no container mounts them. Today's disk note says "What Dokploy left is not Stackstead's to delete". This design lists them and lets the person remove them after a confirm; it never removes them on its own. See question 1.

## Is it Stackstead's job

- Not making new orphans, and cleaning up behind itself: yes. Its own deploys make them.
- Listing what is unused on a server it manages: yes. It already reports the disk.
- Removing volumes it did not make: only on the person's confirm, one named volume at a time.

## Questions for review

1. **Dokploy's leftovers.** Default built: they are listed and can be removed after the confirm, like any unused volume. The other choice keeps them out of the list, as today's disk note says.
2. **"Keep" is the default for every image's folder.** The other choice is "Keep" only for database images, and "Don't keep" for the rest.
3. **"Attach to a part"** (#227's third choice) is left out. Restoring a part from a backup already covers moving data in. It can follow later.
4. **Size check.** A volume whose size changed more than 10% since the person saw it is not removed. That number is a guess.
