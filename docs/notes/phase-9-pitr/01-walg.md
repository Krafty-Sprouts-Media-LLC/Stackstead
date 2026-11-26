# PITR task 1: sending each change, through the spool

Plan: `docs/superpowers/plans/2026-11-26-phase-9-point-in-time.md`, task 1.
Spec: `docs/superpowers/specs/2026-11-26-phase-9-point-in-time-design.md`, 5.1, 5.3 and 7.

The first version wrote WAL-G's key and the storage's secret to a memory-only
file inside the database's container. The local review showed that a
superuser can read it with `pg_read_file`, and apps hold the superuser. The
owner decided (2026-11-26): **the spool**. No storage secret and no WAL-G key
is ever inside a database container.

## What it does

- `database.pitr.on` sets a database to `archive_mode=on`,
  `archive_timeout=60s` and an `archive_command` that only spools
  (`databases.ArchiveCommand(timeline)`, which also loads
  pg_stat_statements):
  `cp %p <spool>/.%f.part && sync <spool>/.%f.part && mv -f <spool>/.%f.part <spool>/%f && sync <spool>`,
  where `<spool>` is `/var/lib/stackstead/walspool/<timeline>`. It succeeds
  only after the copy is flushed and renamed, so PostgreSQL keeps each WAL
  file until its spooled copy is safe. A missing folder fails the copy, and
  PostgreSQL keeps the file and tries again.
- A **timeline** is the database's history since it was made, or since a
  restore, an Undo or an upgrade replaced its data. It is in the database's
  settings and in its command, so a container on replaced data spools into
  another folder, which the helper sends to another place: two histories
  never mix. Until task 2 adds generations, changes go to
  `stackstead/wal/<database id>/<timeline>`.
- The spool is a host folder per database,
  `/var/lib/stackstead/walspool/<database id>` (owned by postgres, uid 999,
  `0700`, inside a root-only `0700` root), bind-mounted at
  `/var/lib/stackstead/walspool`. It is the only thing of the helper's the
  container gets: no key, no secret, no WAL-G binary.
- The helper (`Reconciler.RunSender`, every 10 seconds) sends each finished
  file, oldest name first, with `wal-g wal-push` run on the host, and removes
  it only after WAL-G returns success. A copy still being made (a dot name)
  is left alone. A file that fails stops its folder until the next round;
  other databases go on. WAL-G runs with `WALG_PREVENT_WAL_OVERWRITE=true`
  (a file already sent is never replaced by a different one) and
  `WALG_UPLOAD_CONCURRENCY=1`.
- The helper derives the database's WAL-G key in memory (HKDF-SHA256 of the
  workspace key with the database id, 32 bytes, libsodium) and gives it, with
  the storage's settings, only to the WAL-G process, in its environment. The
  helper runs as root under systemd, so only root can read that process's
  environment.
- Where each database sends travels in `Desired.Archives`, beside the
  services and never inside one: the policy's first storage, the prefix, and
  the workspace backup key wrapped to that server. It is not part of a
  version's spec hash, not in the sealed running spec, and a test copy never
  gets one.
- `database.pitr.on` (admins and owners) turns it on for a database: the
  same version and settings are deployed again, one restart. When where its
  time goes was off too, it comes on in the same restart, and Activity says
  both.
- WAL-G v3.0.10 (`wal-g-pg-22.04-amd64.tar.gz`, `wal-g-pg-22.04-aarch64.tar.gz`)
  is downloaded by the helper and kept in its state folder. It is used only at
  the SHA-256 the owner pinned (`5dac31ca…2fa4` and `d1b720fc…aea7`, matching
  GitHub's recorded digests and the release's `.sha256` files), and the
  unpacked binary at its own pinned checksum (`ef16ca5f…` amd64, `b137200f…`
  aarch64). A download that answers anything but 200 fails before anything
  is hashed. It is a glibc 2.35 build; the supported systems (Ubuntu 24.04 and
  26.04, Debian 12 and 13) have newer.
- Test copies (restore, restore tests, upgrade tries) run `archive_mode=off`
  and get no spool.

## The local review's items (PR #687)

1. **The secret in the container** (owner's decision): the spool, above.
2. **No disk guard yet**: new databases do not archive until task 3's guard
   lands; Turn on is per database. The guard must count the spool as well as
   `pg_wal`.
3. **A passing error** on the control server sends `Keep`: the helper goes on
   sending as it was. A definite answer (no wrap for the server, a secret that
   does not open, no storage) stops sending, and the spooled files wait.
4. **Old folders**: a timeline no longer listed, and the whole folder of a
   database that was removed, moved or stopped sending, are removed.
5. **Permissions**: the spool root is `0700` root; each database's folder is
   `0700` postgres; no host user can read another database's changes.
6. **The binary**: checked against its own pinned checksum, written with
   fsync before the rename; a kept binary that does not match is fetched
   again.

## Failure, who, what is never recorded

- Who: `database.pitr.on` needs admin or owner.
- Never recorded: the key, the storage secret and WAL-G's environment are not
  in Activity, logs, the DesiredService, the container, the spool, Docker's
  config or a file. The control server only ever has the wrapped key.
- Failure leaves live as it was: if sending fails, spooled files wait and are
  tried again; if spooling fails, PostgreSQL keeps the file. Nothing is
  dropped silently. After a server restart the helper makes the spool folders
  before it starts any copy (and the Docker driver makes a missing one at
  start).
- A database no backup policy covers has its spooled files removed unsent, so
  changes do not pile up; it cannot go back to any second ("No backup policy
  covers it, so it cannot go back to any second.").

## Tests

- `internal/agent/walg_test.go`: WAL-G's environment; `archive_command` only
  spools and names no key, storage or WAL-G; no secret in the service, its
  environment, its mounts, the spool or the saved desired state; the spool
  made before the database starts and after a restart; a spooled file
  removed only after it is sent, in order, a copy in progress left alone; a
  key that cannot open leaves files waiting; no policy removes them; each
  timeline sends to its own prefix and an unlisted one is removed; a passing
  error goes on sending; WAL-G only at its pinned checksums; a non-200
  download fails.
- `internal/agent/walg_integration_test.go`: PostgreSQL 18 spools a WAL file;
  the helper sends it with the real WAL-G to an S3 bucket (rclone's S3
  server, as the backup tests use) and removes it; it reads back with the
  database's key and not without; the container's environment and the spool
  hold no secret.
- `internal/agent/docker/archive_test.go`: only a sending database gets the
  spool; a copy gets none; the folders are `0700`.
- `internal/databases/pitr_test.go`: `TestNewDatabaseDoesNotArchiveYet`,
  `TestArchiveCommandPerTimeline`.
- `internal/deploys/archive_test.go`, `internal/backups/pitr_test.go`: as
  before.

## Notes for later tasks

- PostgreSQL's `last_archived_wal` now means spooled, not sent. The window
  (task 3) must come from the helper's confirmed sends.
- Base backups (task 2) and restores (task 4) run WAL-G from the helper
  too: `backup-push` from outside the container, and fetches into a folder
  `restore_command` reads. No secret goes into a database container or a
  restore copy.
- The disk guard (task 3) removes spooled files unsent instead of changing
  `archive_command`, and counts the spool and `pg_wal`.
- A major version upgrade keeps the database's timeline; task 2 should start
  a new one after an upgrade's switch and its Back, as after a restore's swap
  and Undo, so two PostgreSQL versions never share a prefix.
- A helper older than this ignores `Desired.Archives` and does not mount the
  spool, so spooling fails there until it is updated, and PostgreSQL keeps
  the files.
