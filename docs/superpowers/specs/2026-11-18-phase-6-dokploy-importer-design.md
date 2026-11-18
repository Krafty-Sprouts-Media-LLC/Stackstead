# Phase 6 design: the Dokploy importer

Status: draft for the owner's approval (2026-11-18). It builds on the platform design (`2026-11-05-stackstead-platform-design.md`, "the spec", section 5.12 and Milestone A item 6). Where this document is different, it says so, and this document wins. What the reference platforms do is in `docs/notes/phase-6-references.md`. The screens are drawn in `redesign/v3/import-dokploy.html`; this design changes its steps 1, 4 and 5 (section 8).

Decisions are marked **owner** (the owner chose it) or **my call** (the owner can overturn it while reading).

## 1. Intent

Phase 6 moves the owner's apps off Dokploy onto Stackstead, one service at a time, with each one checked before it takes visitors.

**Why now:** this is the reason Milestone A exists. The owner moved from managed panels to Dokploy and stopped trusting it (spec section 1). Today their main Dokploy server runs about 20 WordPress stacks and other apps (Bingegy, Teme and more), and twice on 2026-11-18 every site on it went down while Dokploy's monitoring showed nothing.

**What success looks like:** the owner moves their own services with the importer (spec: "the owner moves his own services and keeps a fix list"). Each one runs on Stackstead with its data checked equal on both sides. The only step done outside Stackstead is pointing their domain at the new server. The report of each move is kept.

## 2. Goals, non-goals, anti-goals

**Goals:**
- Read a Dokploy installation's projects, apps, compose stacks, databases, domains, variables and volumes through its API, with nothing changed there until a service switches.
- Show a report before anything moves: each Dokploy item, what it becomes in Stackstead, and a grade with a plain note.
- Copy each item's data across, check it is the same on both sides, and run it on a temporary address while Dokploy keeps serving.
- Switch one service at a time, with a short final copy of what changed.
- Leave Dokploy running and untouched apart from the switched services, for the owner to shut down.

**Non-goals (later, or never):**
- **Switching back** (**owner**). After the switch Stackstead has everything. Dokploy is left running with its data as it was at the switch. Where the domain points is the owner's business: they hold the DNS and can point it anywhere. No reverse copy is built.
- Importers for Coolify, Dokku or a plain Docker server. They come later, built on the same server-to-server copy (approach B in section 4).
- New managed database engines. Dokploy's MySQL, MariaDB, MongoDB and libsql databases come over as apps (section 6).
- Moving Dokploy's own settings: its users, its notification channels, its backup schedules.
- Changing DNS records Stackstead did not make (the Cloudflare connector's existing rule).

**Anti-goals:**
- **Installing anything on the Dokploy server** (**owner**). Data is read over a temporary SSH login instead.
- **Changing Dokploy beyond what a switch needs.** The only change is stopping the services being switched, at the owner's word (section 7).
- **A switch without a passing check.** A service whose data does not match cannot switch.
- **Secrets on screen or in logs.** Variable values and passwords are carried across sealed. The report names them but never shows them.

## 3. Words on screen

- **Move:** one import of one Dokploy project into one Stackstead project (section 5a).
- **Report:** the list of what was found and what each becomes, with grades. The four grades are **Comes over**, **With a note**, **Data needs a step** and **Stays behind**.
- **Copy:** data copied while the Dokploy service keeps running.
- **Switch:** the moment a service stops on Dokploy, its last changes are copied, and it starts taking visitors on Stackstead.
- **Finish:** removing the move's keys once every service has switched or been left behind.

## 4. Approaches

Three ways were considered, none installing anything on the Dokploy server:

- **A. Dokploy's API for the settings, a temporary SSH login for the data** (**owner** chose this).
  - Settings are exact: Git source and branch, build settings, domains, variables, database credentials.
  - Data goes straight from the Dokploy server to the new one. That covers everything on disk, including Redis data and bind mounts, and gives a short final copy at the switch.
- **B. A temporary SSH login only, reading what Docker runs** (Openship's way).
  - The same importer would later serve Coolify, Dokku and plain Docker.
  - It loses what a running container does not show: the Git branch an app builds from, its build settings, its domain options. They would be re-entered by hand.
  - Kept as the base for later importers.
- **C. Dokploy's API plus Dokploy's own S3 backups, with no login.**
  - Dokploy cannot dump Redis or back up bind mounts.
  - Every copy is a full one, so switches take longer.
  - It would leave backup schedules behind in Dokploy.

## 5. Connecting

1. **The Dokploy API.** The owner pastes the Dokploy address and an API key (Dokploy: Settings, Profile, API).
   - The key is sealed at rest, used only to read, and deleted at finish.
   - Dokploy's keys cannot be limited to reading, so the screen says Stackstead only reads with it.
   - The one exception is stopping services at their switch (section 7).
2. **The SSH login** (**my call**, from Openship and Dokploy's own transfer):
   - Stackstead makes an ed25519 key pair for this move. The private half is sealed and goes only to the helper of the Stackstead server the move targets.
   - The screen shows one line to run on the Dokploy server as root, which adds the public key to `/root/.ssh/authorized_keys` with `from="<the target server's address>"`. Only that server can use the key.
   - It also shows the line that removes the key.
3. **Trust on first use.** When the target's helper first connects, Stackstead shows the Dokploy server's host key fingerprint. The owner confirms it (or compares it with `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` on that server). After that the fingerprint is pinned for the move.
4. **Version check.** The importer is written against the Dokploy release in `.references/dokploy-canary` and records that version. A newer Dokploy is read anyway; whatever cannot be read is named in the report.

**Who:** only owners import (as drawn). Moves happen onto fresh servers (spec Milestone A, **owner**, earlier): the target server must be a Stackstead server, and the Dokploy server is never the target.

**Dokploy's remote servers** (**my call**): a Dokploy project's services may run on Dokploy's main server or on its remote servers (each service has a `serverId`). The connect step shows one SSH line, and one fingerprint to confirm, for each Dokploy server the chosen project uses. Each item is copied from its own server.

## 5a. How Dokploy's structure maps

- **One move per Dokploy project** (**my call**). The owner picks a Dokploy project; the move makes one Stackstead project of the same name. The owner's roughly 20 WordPress stacks are likely spread across many Dokploy projects, so they are moved one project at a time; the connect step is shared.
- **Each Dokploy environment becomes a Stackstead environment** on the target server the owner picks for it (Stackstead keeps one server per environment).
- **Git branches.** In Stackstead the branch belongs to the environment, not the service.
  - When every Git app in a Dokploy environment builds from one branch, that becomes the environment's branch.
  - When they differ, the branch most of them use becomes the environment's. Each other app comes over on its last built image, **With a note** naming its branch. It can later be moved to an environment of its own.

## 6. The report: what each Dokploy item becomes

| In Dokploy | Becomes | Grade and note |
|---|---|---|
| Application from GitHub built from a Dockerfile, or with Railpack | An app built from the same repository, on the environment's branch (section 5a), through Stackstead's GitHub connection | **Comes over**, or **With a note** when the GitHub App cannot see that repository yet, saying which repository to add |
| Application from GitHub built with Nixpacks, Heroku or Paketo buildpacks, or "static" | An app on the image Dokploy last built, copied across; its repository stays recorded | **With a note**: "Stackstead builds with Railpack or a Dockerfile; this keeps Dokploy's last build. Switch it to Railpack when you are ready to test a new build." (**my call**: the exact image that runs today, not a rebuild that may behave differently) |
| Application from other Git providers, a Dockerfile upload or a drop | An app on the image Dokploy last built, copied across | **With a note**: builds on push come back once a GitHub repository is connected |
| Application from an image | An app on the same image and tag; a private registry's login becomes a Stackstead registry connection | **Comes over** |
| Compose stack | Stackstead's existing Compose import, one service per Compose service, from the file Dokploy deploys, with Dokploy's network and Traefik labels taken out first | Per service, from what the Compose import reports, with two additions made in this phase (**my call**): a `build:` line runs on the image Dokploy last built for it, **With a note**; a bind mount becomes a volume holding the folder's content, **With a note**. Anything the Compose import still cannot run is **Stays behind**, named |
| Postgres (official images, any major version from 12) | A Stackstead Postgres. It is a minor or major version up to Stackstead's oldest offered (16) when older, **With a note** naming both versions. It keeps **the same database names, user and password** | **Comes over** |
| Postgres on another image (PostGIS, Timescale and the like) | An app on the same image, like the MySQL row below | **Data needs a step** |
| Redis | A Stackstead Redis (8), its data file copied; it keeps the same password | **Comes over**, **With a note** when the version changes |
| MySQL, MariaDB, MongoDB, libsql | An app on the same image, with its data volume copied | **Data needs a step**: "Stackstead backs this up as files, not as a database dump; consider moving to Postgres later" (**my call**: no new engines in this phase) |
| Named volume in use | A volume of the same service, copied | **Comes over** |
| Bind mount (of an application) | A volume of the same service, holding the folder's content | **With a note** (the path on the server changes; the path inside the container does not) |
| File mount | A file in the service's settings, from its content | **Comes over** |
| Volume no service uses | Nothing | **Stays behind**, with its name and size |
| Domains: host, path, HTTPS, the port it reaches | The same, on the new service | **Comes over**; a domain starts serving visitors only at the switch |
| Domains: internal path or strip path, middlewares, custom certificates, regex redirects | Nothing | **Stays behind**, each named |
| Variables | The service's own variables (section 6a) | **Comes over** |
| Resource limits, replicas, health checks, watch paths | The same settings | **Comes over** |
| Dokploy schedules on a service | A scheduled service on the same image, variables and volumes as the app, with the same command (section 6a) | **With a note** |
| Dokploy schedules on the server itself | Nothing | **Stays behind**, named, with the command |
| Dokploy backups and volume backups | Nothing; the report suggests the Stackstead backup policy to follow | **Stays behind** |
| Preview deployments, Swarm placement | Nothing | **Stays behind**, each named |

The report is kept in the target project's Activity and can be downloaded. It carries no secret values.

## 6a. Databases, variables and schedules, in detail

**How apps find their databases afterwards** (**my call**: no variable rewriting):
- Each database keeps its Dokploy credentials: the same database names, user and password. Stackstead's databases gain a way to be created with chosen names and a chosen password on import. Today they always use `app` and a new password.
- Each imported service and database also answers to its **Dokploy name** (its `appName`) on the environment's network, as an extra alias beside its Stackstead name. A connection string written for Dokploy, such as `postgres://user:pass@shop-db-x8k2:5432/shop`, keeps working unchanged.
- A Dokploy Postgres holding several databases comes over whole: the roles first (`pg_dumpall --globals-only`), then each database (`pg_dump -Fc`).

**Variables** (**my call**):
- Dokploy's project and environment variables are used only through references (`${{project.X}}`, `${{environment.X}}`). The importer resolves each reference into the service's own variable, with its value. Stackstead's shared variables reach every service automatically, so they are not used here.
- `${{vault.…}}` references cannot be read from the API: such a variable is **Stays behind**, named, for the owner to set.
- Secrets: Dokploy has no secret flag, so Stackstead's existing secret-name rule decides (for example `*_KEY`, `*_SECRET`, `*PASSWORD*`). Database passwords are always secret.

**Schedules** (**my call**):
- A Dokploy schedule runs a command inside the app's container. In Stackstead a schedule is its own service. So each one becomes a scheduled service on the app's image, with the app's variables and volumes, running the same command.
- Dokploy stores a time zone per schedule. Stackstead reads schedules in UTC, so the importer converts the times. When the zone has daylight saving, the note says the run moves by an hour for part of the year.

## 7. Copying, checking, switching, finishing

**Who does the work** (**my call**): the target server's helper runs every SSH command, as jobs from the control server, like Phase 4's backup jobs. Data goes straight from the Dokploy server to the target server, never through the control server.

**Copy**, while Dokploy keeps serving:
- **Postgres:** `pg_dump -Fc` run in the Dokploy database's container over SSH, streamed into `pg_restore` on the new database.
- **Redis:** its data file (`dump.rdb`, after a `BGSAVE`) is copied into the new Redis's volume.
- **Volumes, bind mounts, and the data of databases that come over as apps:** `rsync` over SSH, server to server, resumable, with progress shown. If the Dokploy server has no rsync, it falls back to a `tar` stream; then the switch's last copy is a full one too.
- **Images** of apps that come over as images Dokploy built: `docker save` streamed into `docker load`.
- Then each web service starts on its temporary address.

**What runs before the switch** (**my call**: nothing runs twice):
- Only services with a domain start on their temporary address, so the owner can try them.
- Scheduled services, workers (services with no domain) and the copies of Dokploy's schedules wait until their switch, so jobs, emails and webhooks do not run twice.
- A web app that does its own background work on page views (WordPress's own cron, for example) can still do it on the temporary address. The note on such a service says so.

**Check.** There are two, and only the second blocks:
- **After the copy** (for the owner's information): the counts on both sides as they were when the copy ran, and the service answering on its temporary address and passing its health check. The live Dokploy side keeps changing, so a difference here is expected, and it is shown with the time of the copy.
- **After the switch's last copy** (this one gates): the Dokploy side is stopped, so the two sides must match exactly. A mismatch keeps the service from starting here and says what differs.
  - Postgres: every table's row count in every database, and the newest row of each table with a timestamp column.
  - Files (volumes, and the data of databases that come over as apps, such as WordPress's MySQL): file counts and total bytes. rsync's own checksums cover the content.

**Switch**, per service or per group the owner picks, after a confirmation that names what will stop:
1. Stop the service's temporary copy on Stackstead, so nothing writes to the new side.
2. Stop the service on Dokploy through Dokploy's API (`application.stop`, `compose.stop` and each engine's `stop`). Dokploy then shows it as stopped. This is the one change made to Dokploy.
3. Copy what changed: rsync with `--delete` for files, so the new side becomes exactly the old one, and a fresh dump and restore for Postgres and Redis.
4. Check (the gating check above).
5. Start the service on Stackstead, with its domains, schedules and workers.
6. **DNS is the owner's** (**owner**: they hold the DNS):
   - Stackstead shows the exact records to set, with the new server's address, and checks every minute until they point here. The certificate is issued then.
   - When a domain's records were made by Stackstead's Cloudflare connector, Stackstead changes them itself. It never changes records it did not make.
   - Before the switch, the screen says how long the current records are remembered (their TTL). It suggests lowering it a day ahead, so visitors move within minutes.

The screen estimates the time between steps 2 and 5 from the copy's size and speed, before the owner confirms.

**Finish**, when every service has switched or been left behind:
- The helper removes its key line from the Dokploy server's `authorized_keys`. The removal line is still shown, in case it could not.
- The API key and SSH key pair are deleted.
- The report stays in Activity.
- Dokploy and everything on it is left as it is. Stackstead never deletes anything there.

**If something stops halfway:**
- A copy that fails can be run again, and resumes where rsync can.
- If a switch fails after step 2, the service stays stopped on Dokploy and is not started here. The screen says so, with the reason and a "Start it on Dokploy again" button. This undoes the one change Stackstead made to Dokploy; it is not a switch back.
- The button uses each kind's own start: `application.start` and each engine's `start`. A Compose stack uses `compose.deploy`, because for Dokploy's "stack" kind `compose.stop` removes the stack and `compose.start` does nothing.

## 8. Screens

From `redesign/v3/import-dokploy.html`, showing only what exists, opened from **New, Import from Dokploy** (owners only):
1. **Connect:** the Dokploy address and API key, then the SSH line with a copy button, then the fingerprint to confirm. This replaces the drawing's "install the helper" line.
2. **The report:** grouped by grade, each row with its note; the target project and server are chosen here.
3. **Copied and checked:** each item's copy progress and its check results, side by side, and each service's temporary address.
4. **Switch:** choose services, see the estimate and the TTL advice, confirm. Then the records to set, checked every minute. There is **no "Switch back" button** (it is drawn, not built).
5. **Finish:** what was removed, what was left, and the report.

A new numbered drawing (`import-dokploy-2.html`) with these changes is made and shown to the owner before the screens are built (**my call**, following the rule that new screens get a drawing first and earlier drawings are kept).

## 9. Data (new tables, migrations from 00030)

- **A move:** its workspace, target project and server, the Dokploy address, the API key (sealed), the SSH key pair (sealed), the pinned host fingerprint, the Dokploy version, and its state.
- **The move's items:** the Dokploy item, what it becomes, its grade and note, the Stackstead service it made, and its state (planned, copying, copied, checked, switching, switched, stays behind, failed).
- **Each step's log lines,** kept with the item.

## 10. Helper jobs

New job kinds, run by the target server's helper, with the move's SSH key:
- `importSurvey`: sizes of volumes and folders, whether rsync is present, database sizes.
- `importCopy`: one item's data (dump and restore, rsync or tar, image save and load), streaming progress.
- `importCheck`: the counts on both sides.
- `importForget`: remove the key line from the Dokploy server.

No command takes a value from Dokploy that is not first checked:
- Container and volume names are matched against Docker's own allowed characters.
- Paths are checked to be under `/var/lib/docker/volumes` or the mount's own path.

## 11. What is left to the builder

- Mapping Dokploy's Swarm service names to container names on the server, for `docker exec`.
- How Dokploy's compose files are read: the API gives the file, and the Compose import takes it from there.
- How progress is streamed to the screen (the Phase 3 build log pattern fits).
- The exact wording of each note in section 6, in the project's plain style.

## 12. Acceptance run

On the owner's main Dokploy server and a fresh Stackstead server:
1. Connect, with the SSH line added and the fingerprint confirmed.
2. The report lists a WordPress compose stack, a Git app, a Postgres app and an unused volume, each with the right grade.
3. Copy the WordPress stack and the Postgres app; the checks show the same counts on both sides; each opens on its temporary address.
4. Switch the WordPress stack:
   - it stops on Dokploy;
   - the last copy takes seconds;
   - it starts here;
   - the records to set are shown;
   - after the owner changes DNS, the site loads from Stackstead with HTTPS.
5. Write a post on the old site after the first copy, then switch: the post is on the new site.
6. Make the gating check fail: during a switch, after the last copy and before the check, delete a row on the new side (a test hook in the importer's own tests; on the server, by hand from a database console). The service does not start here, the screen says which table differs, and "Start it on Dokploy again" brings the old one back.
7. Finish: the key line is gone from the Dokploy server, the keys are deleted, the report is in Activity, and everything else on Dokploy still runs.

## 13. Parked (issues to file with the plan)

- The Coolify, Dokku and plain Docker importers, built on approach B.
- Managed MySQL and MariaDB databases, so WordPress databases are backed up by dump.
- Importing from Dokploy's other Git providers with build-on-push.
- Rebuilding Nixpacks, Heroku and Paketo apps with Railpack, with a side-by-side check against the old image.
- Domain features Stackstead does not have: internal path or strip path, middlewares, custom certificates, regex redirects.
