# The control server updates itself: design

Status: approved by the owner on 2026-11-20. Issue: #348; plan: docs/superpowers/plans/2026-11-20-control-server-updates.md (tasks #349 to #358).

## 1. Why

Today a control server is installed and upgraded only from a computer: `go run ./tools/task deploy` (or `make deploy`) with the server's address, the version and an SSH key. The owner asked: "when I install rc2 how do I update to rc3 or v1?" The honest answer was "run the command again from your PC", and the owner's verdict was that this is not acceptable: the PC may be off or far away, and every update would need a terminal.

Most of the references studied (Coolify, Dokploy, CapRover, ZaneOps, the ServerAvatar open source panel, HivePaaS) update their own panel from a button in the dashboard, and Coolify also updates on a schedule. Only the small command-line tools make people type commands. Stackstead is behind here.

The owner's first real control server is a Hetzner CAX11 (Arm, 4 GB, Ubuntu 26.04), bought on 2026-11-20 to keep the panel apart from the servers that run apps.

## 2. Goals

- **Update from any device:** Settings, Control server shows that a new version exists and what changed; an instance admin presses **Update**.
- **Optional automatic updates** in a time window the admin picks. Off by default.
- **Channels:** pre-releases (`-rc.N`) and finals, or finals only.
- **Safe:** nothing is stopped until the new version is downloaded, its signature checked and Stackstead's own backup taken. A version that does not come up is undone without anyone doing anything, as the command does today.
- **Private:** the code stays private, and so do the built files. The server never holds a GitHub key.
- **Helpers follow:** after the control server updates, it updates the helpers on the app servers in stages, as it already does (issue #52).

## 3. Non-goals

- The very first install still takes one command (or the deploy command). A new server has no Stackstead to press a button in. Every reference has the same first step.
- Going back to an older version from the dashboard. The automatic undo covers a version that does not start; going back after a version ran is a restore from Stackstead's backup.
- Updating the operating system, PostgreSQL or Caddy. This is Stackstead's own files only.
- Offering Stackstead for self-hosting. Decision 0008 stands; this design is also how a hosted or self-hosted Stackstead would later update.

## 4. Anti-goals

- **A server that can publish releases.** Nothing that can sign or upload a release ever sits on a control server.
- **Installing what we did not build.** A file that is not signed by our key is refused, even if it sits in our bucket.
- **Going backwards silently.** An older version, or an rc on the finals channel, is never installed.
- **An update that dies halfway** because the process doing it was the one being replaced.

## 5. How a release reaches the bucket

The release workflow (`.github/workflows/release.yml`) already tests, builds and checks every file on a version tag, and publishes a private GitHub release. It gains two steps at the end:

1. **Sign.** It writes a manifest for the version: the version, the channel (`rc` for a tag with a hyphen, `final` otherwise), the release date, each file's name, size and SHA-256, the changelog section for the version, and `minFrom` (the oldest version that may update straight to this one; empty means any). It signs the manifest with Stackstead's **signing key** (Ed25519), stored only as a GitHub secret.
2. **Upload.** With an **upload key** (GitHub secret) that can write to the releases bucket and nothing else, it uploads the files under `releases/<version>/`, the manifest and its signature beside them, and then replaces `channels/rc.json` (and, for a final, `channels/final.json`) with the new manifest and signature. A final also moves the rc channel, so the rc channel always offers the newest version of either kind.

The bucket is a private Cloudflare R2 bucket (any S3-compatible storage works; R2 is the default because it charges nothing for downloads). Who holds what:

| | Holds | Can do |
|---|---|---|
| GitHub (secrets) | the signing key, the upload key | sign and upload releases |
| The bucket | signed files and manifests | nothing by itself |
| A control server | a read-only key for the bucket; the public half of the signing key, built into Stackstead | download and verify releases, nothing else |

The public signing key is compiled into the control server as a list, so a key can be replaced later: a release signed by the new key ships while the old key is still trusted, then the old key is dropped.

## 6. Finding a new version

- Every hour (and when an admin presses **Check now**), the control server reads its channel's manifest and signature with its read-only key. Hourly checks start at a random minute, so many servers do not all ask at once.
- It verifies the signature. A manifest that fails is ignored and noted in the server's log; the screen says "The last check could not be trusted" with the time.
- If the manifest's version is newer than the running one and the running version is at least `minFrom`, the update is **available**. Versions compare by semantic versioning: `v0.3.0-rc.2` is newer than `v0.3.0-rc.1`, and `v0.3.0` is newer than both.
- Available updates show on Settings, Control server (the version, its date and its changelog) and once in the bell for instance admins. No alert and no message; an update is news, not a problem.

## 7. Updating

Pressing **Update** (instance admins only; an action, `platform.update`, so it is in Activity) or the automatic window starts this, in order. Steps 1 to 3 change nothing; if any fails, the update stops and says why.

1. **Download** the files for this server (the control server for its processor, and the helper for both processors) to a folder only root and the service account can read, and check each against the signed manifest's SHA-256.
2. **Check room:** enough free disk for the files and the backup, and no other update running (a lock).
3. **Back up:** run Stackstead's own backup now (the platform backup in Settings, This installation) and wait for it to finish. If it fails, stop. If no backup storage is set up, the button asks first ("There is no backup of Stackstead to go back to. Update anyway?"); automatic updates are not offered until the backup is set up.
4. **Hand over:** write a request file naming the downloaded folder, and let a separate root service do the rest. The control server runs as its own service account and cannot replace itself; a systemd path unit, `stackstead-update.path`, watches the request folder and starts `stackstead-update.service`, a one-shot unit that runs as root and outlives the control server's restart. This is the pattern the strongest references share: the update runs outside the process it replaces.
5. **Upgrade:** the one-shot verifies everything again as root (section 13, call 1), then runs the same upgrade the command uses today (`install-control.sh --upgrade --from <root-only folder>`): bring the database up to date while the old version keeps serving (database changes only ever add), swap the files, restart, wait up to a minute for the dashboard to answer, and put the old version back if it does not.
6. **Report:** the one-shot writes how it ended (updated, undone, or failed before the swap) and its last output lines to a result file. The control server reads it when it starts and records it in Activity; the screen shows it until dismissed. The admin who pressed Update sees "Updating... the dashboard will be back in about a minute" and the page reloads itself when it answers again.
7. **Helpers:** once updated, the control server rolls the new helper out to the app servers in stages, as it does today.

## 8. Automatic updates

Settings, Control server: **Update automatically**, off by default, with a window (a start hour and the days, in the installation's time zone) and the channel. In the window, an available update starts as if an admin had pressed Update. An update that was undone is not tried again automatically; the screen says so and waits for a person. Coolify is the model.

## 9. The screen

Settings, Control server gains a panel, **Updates**, drawn first as `redesign/v3/control-updates.html` (rule: a drawing before a new screen):

- The running version and the channel.
- When nothing is waiting: "Up to date. Checked 12 minutes ago." and **Check now**.
- When a version is waiting: its version, date and changelog, and **Update**.
- During an update: the steps (downloading, checking, backing up, updating) and that the dashboard will be gone for about a minute.
- After: how the last update ended, and what was undone if it was.
- **Update automatically** with its window and channel.
- **Release source:** the bucket's address and the read-only key, set once by an instance admin (the key is written once, never shown again, like other secrets).

## 10. Set up once (the owner)

1. In Cloudflare: make an R2 bucket for releases, an upload key that can write to it, and a read-only key that can only read it.
2. In GitHub (repository secrets): the upload key and the bucket address, and the signing key's private half. The key pair is made on the owner's computer with a command the plan gives; the private half is pasted straight into GitHub and not kept anywhere else.
3. In Stackstead (Settings, Control server, Release source): the bucket address and the read-only key.

Claude never enters keys or passwords: the owner creates and pastes each one.

## 11. What stays

- The deploy command keeps working, for the first install and as a fallback when the dashboard cannot be reached.
- The private GitHub release keeps being made, for the command.

## 12. Acceptance (the owner, on the Hetzner control server)

1. Install a release with the command, set up the release source, and see "Up to date".
2. Tag a new rc: within an hour, or on **Check now**, the screen offers it with its changelog. Press Update from a phone: the dashboard comes back on the new version, and Activity says who updated it from which version to which.
3. A test release built to fail its start is undone by itself; the old version answers and the screen says what happened.
4. A manifest signed by another key, or a file whose checksum does not match, is refused and nothing changes.
5. On the finals channel an rc is not offered. An older version is never offered.
6. Automatic updates in a window install the next release without anyone.

## 13. Settled after the builder check (my calls; the owner may overrule)

1. **Root checks again; it trusts nothing the service account wrote.** The one-shot runs the installed control server program (`/usr/local/bin/stackstead-brain update-apply`), which is owned by root and carries the public signing keys. It reads the request, copies the downloaded files into a root-only folder, verifies the signed manifest again and every file's SHA-256 against it, and only then runs the upgrade from that root-only copy. A compromised service account can at most ask for an update to a version we signed.
2. **The new release's `install-control.sh` runs** (from the verified root-only copy), so each release's upgrade steps apply, including installing or changing the update units. Nothing installer-shaped is kept on the server to go stale. The owner's Hetzner server gets the units with its first install, as this ships before it.
3. **The download set is the whole release:** the script, `SHA256SUMS`, the control server for this processor, the helper for both processors and the command-line tool builds. The signed manifest lists every file with its SHA-256, `SHA256SUMS` included, so `load_sums` keeps working unchanged.
4. **Every version stays in the bucket,** and each channel file lists them all (version, date, `minFrom`). A server too old for the newest version is offered the newest version it may update to, then the next. The screen says so: "v0.5.0 needs v0.4.0 first; this update goes to v0.4.0."
5. **The backup before an update** is the platform backup run now: a new trigger, `update`, that ignores the schedule. Both parts (database and files) must succeed, or the update stops. A failure raises the usual platform backup alert. A successful platform backup in the last 15 minutes counts, so pressing Update twice does not back up twice.
6. **One channel for the installation,** used by the hourly check, the button and automatic updates. Its default is rc when the running version is an rc, finals otherwise.
7. **The release source** (bucket address and read-only key) is stored sealed in the database, like backup storage keys, and set from the dashboard. A restore may bring back an older key; the screen then shows that checks fail, and an admin pastes the current one.
8. **One lock for both paths:** `install-control.sh --upgrade` takes a file lock (`/var/lib/stackstead/update.lock`), so a pressed update, an automatic one and the deploy command can never run at once. The second one is told an update is already running.
9. **The changelog** is the version's section of `CHANGELOG.md`, cut out by the release workflow. A tag with no section fails the release, before anything is uploaded.
10. **An undone version is remembered.** It is never started automatically again. The button stays, with "This version was undone on 21 Nov: Update again?", until a newer version replaces it.

## 14. Left to the builder

- The manifest's exact fields and file layout in the bucket, within section 5.
- How the one-shot unit and path unit are written, within section 7, and how `install-control.sh` installs them on new and existing servers.
- The check's timing details and the free-disk margin.
