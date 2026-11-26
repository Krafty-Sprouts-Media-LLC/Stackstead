# PITR task 1: WAL-G in the database, its key on a memory-only mount

Plan: `docs/superpowers/plans/2026-11-26-phase-9-point-in-time.md`, task 1.
Spec: `docs/superpowers/specs/2026-11-26-phase-9-point-in-time-design.md`, 5.1 and 5.3.

## What it does

- `database.pitr.on` sets a database to `archive_mode=on`,
  `archive_command='. /run/stackstead/<timeline>/walg.env && wal-g wal-push %p'`
  and `archive_timeout=60s` (`databases.ArchiveCommand(timeline)`, which also
  loads pg_stat_statements). A **timeline** is the database's history since it
  was made, or since a restore, an Undo or an upgrade replaced its data. It is
  in the database's settings and in its command, so replacing the data starts
  a container that reads another key file: the old data's last changes go to
  the old place, the new data's to the new, and two histories never mix.
  Until task 2 adds generations, changes go to
  `stackstead/wal/<database id>/<timeline>`.
- WAL-G runs with `WALG_PREVENT_WAL_OVERWRITE=true`: a file already sent is
  never replaced by a different one.
- `database.pitr.on` (admins and owners) turns it on for an older database:
  the same version and settings are deployed again, one restart. When where
  its time goes was off too, it comes on in the same restart, and Activity
  says both.
- Where each database sends travels in `Desired.Archives`, beside the
  services and never inside one: the policy's first storage, the prefix, and
  the workspace backup key wrapped to that server. It is not part of a
  version's spec hash, not in the sealed running spec, and a test copy never
  gets one.
- The helper derives the database's WAL-G key in memory (HKDF-SHA256 of the
  workspace key with the database id, 32 bytes, libsodium) and writes
  `walg.env` (0400, owned by postgres, uid 999) into
  `/run/stackstead/walg/<database id>/<timeline>` on the server; a timeline
  no longer listed has its file removed. That folder must be on
  a tmpfs; anything else is refused. It is mounted read-only at
  `/run/stackstead` in the database's container.
- WAL-G v3.0.10 (`wal-g-pg-22.04-amd64.tar.gz`, `wal-g-pg-22.04-aarch64.tar.gz`)
  is downloaded by the helper, used only at the SHA-256 the owner pinned
  (`5dac31ca…2fa4` and `d1b720fc…aea7`, matching GitHub's recorded digests and
  the release's `.sha256` files), and mounted read-only at
  `/opt/stackstead/walg`. A download that answers anything but 200 fails
  before anything is hashed, so a missing file is never taken for the archive.
- Test copies (restore, restore tests, upgrade tries) run `archive_mode=off`
  and get neither mount.

## After the local review (PR #687)

- New databases do **not** archive yet (review item 2): until task 3's disk
  guard, a database whose sending fails for good would fill its disk. Turn on
  is per database; new databases get it by default once the guard lands.
- A passing error on the control server (reading the database or its
  storage) sends `Keep`: the helper leaves a working key file as it is. Only
  a definite answer (no wrap for the server, a secret that does not open, no
  storage) removes it (item 3).
- Folders no longer listed are removed: a timeline's, and a removed, moved
  or no-longer-sending database's whole folder (item 4).
- `/run/stackstead/walg` is `0700` root, so no host user can read another
  database's folder (item 5).
- The unpacked binary is checked against its own pinned checksum
  (`ef16ca5f…` amd64, `b137200f…` aarch64, from the verified archives),
  written with fsync before the rename, and a kept binary that does not match
  (cut short) is fetched again (item 6).
- `BindOptions.CreateMountpoint` needs Docker API 1.42 (Docker 23) or newer.
- Open, waiting for the owner (item 1): the key file holds the storage's
  access key, and PostgreSQL's superuser can read it with `pg_read_file`.

## Failure, who, what is never recorded

- Who: `database.pitr.on` needs admin or owner; new databases get it at
  creation (admins and owners make databases).
- Never recorded: the key, the storage secret, and the key file's content
  are not in Activity, logs, the DesiredService, the container's environment
  or Docker's config. The control server only ever has the wrapped key.
- Failure leaves live as it was: a key that cannot be opened, a storage
  that cannot be read, or no wrap for the server yet removes the key file,
  so `archive_command` fails and PostgreSQL keeps the changes and tries again.
  Nothing is dropped silently. After a server restart the folder is empty
  until the helper heals, which writes the file before it starts any copy.
- A database no backup policy covers gets a file that reports each change
  done without sending it (`exit 0`), so changes do not pile up; it cannot go
  back to any second ("No backup policy covers it, so it cannot go back to
  any second.").

## Tests

- `internal/agent/walg_test.go`: memory-only 0400 file and its contents;
  refused on a disk; the S3 address; a key per database; the key not in the
  service, its environment or the saved desired state;
  `TestKeyRewrittenAfterRestart`; a key that cannot open removes the file; no
  policy drops; WAL-G only at its pinned checksum.
- `internal/agent/walg_integration_test.go`: PostgreSQL 18 with WAL-G and an
  S3 bucket; a WAL file is sent and reads back with the key, not without.
  It uses rclone's S3 server, as the
  backup tests do, rather than MinIO.
- `internal/agent/docker/archive_test.go`: only a sending database gets the
  mounts; a copy gets none.
- `internal/databases/pitr_test.go`: `TestNewDatabaseArchives`.
- `internal/deploys/archive_test.go`: `TestArchiveTurnOnRestartsOnce` (both
  in one restart), Turn on when statements are on, `TestTestCopyNoKeyNoArchive`.
- `internal/backups/pitr_test.go`: the policy's first storage, Off with no
  policy, no key for a server without a wrap.

## Notes for later tasks

- Until task 3's disk guard, a database whose sending fails keeps its
  changes on its own disk. Task 3 must land before a release.
- A major version upgrade (Phase 9 database tools, task 11) keeps the
  database's generation; task 2 should start a new one after an upgrade's
  switch and its Back, as after a restore's swap and Undo, so two PostgreSQL
  versions never share a prefix.
- A helper older than this ignores `Desired.Archives` and does not mount the
  folder, so sending fails there until it is updated.
