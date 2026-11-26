# Phase 9 Going Back to Any Second: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every managed PostgreSQL sends its changes off the server as they happen (WAL-G), so any second of the last 7 days can be restored into a test copy and swapped in with an undo point; the window is measured and shown; named moments; an alert when sending stops; the database is kept up if sending stays down.

**Architecture (changed by the owner's spool decision, 2026-11-26; see the design, sections 5.1 and 7):** `archive_command` only copies WAL into a per-database spool folder; the helper sends it with WAL-G from outside the container, and fetches for restores the same way. No key or storage secret is ever inside a database container. Where a task below names the old memory-only key file, read it as the spool. ~~WAL-G runs inside the database container from `archive_command`, reading its key and storage settings from a file the helper writes to a memory-only mount.~~ Base backups are helper jobs in the backup slot, one prefix per generation. The helper reports the window every minute; the control server stores and shows it and raises the alert. Restoring to a moment is a new point kind in the existing restore state machine.

**Tech Stack:** Go 1.27, pgx v5, goose, WAL-G, MinIO in CI for tests, the helper's Docker driver, React 19, the settings engine, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-26-phase-9-point-in-time-design.md` (approved 2026-11-26). Drawing: `redesign/compare-phase9-pitr-v1.html` (right-hand side) on `redesign/v6`.

## Global Constraints

- The key never leaves the helpers in plain form: not in the container's environment, not in `DesiredService`, not in Docker's config, not on the control server, not in a test copy. Only in a file on a tmpfs mount, written by the helper.
- One storage per database: its policy's primary. A database on no policy cannot go back, and says so.
- Prefix per generation: `stackstead/wal/<database id>/<generation id>/`. A generation starts on Turn on, after a swap, after Undo, after a storage change, and after the disk guard dropped changes; each starts with a base backup. Generations older than 7 days are deleted.
- `archive_timeout = 60s`. Test copies never archive.
- The newest reachable second is the last confirmed send, never "now". A moment outside the window is refused before anything starts.
- Disk guard (owner, 2026-11-26): at 90% disk or 2 GB waiting, stop keeping changes so the database stays up; say where going back now ends; in Activity.
- Base backups in the helper's backup slot. After Turn on: that night. After a swap, Undo, storage change or the disk guard: at once.
- Every action in Activity. No new pages, no redirects. Web: `npx tsc -b`, `npx biome check src`, `npx vitest run`.
- Migrations take the next free number when the task starts. One PR per task; merge it yourself on green CI and a clean self-review. Report per task in `docs/notes/phase-9-pitr/NN-<task>.md`; screenshots in the PR description.

## Review Focus

1. A server restart: the tmpfs key file is empty; the helper rewrites it before the database starts; if it cannot, sending fails and the alert says why, never a silent gap.
2. A restore swapped in, then Undo: the window covers before the restore, the restore's generation, and after Undo, with no two timelines in one prefix.
3. An idle database: a moment after the last change replays to the end and says "Nothing changed after …".
4. A test copy started from live settings: archiving off, no key file, nothing written to live's prefix.
5. The disk guard firing, then storage recovering: changes dropped only past the limit, the window's end said, a new generation with a base backup at once, the alert cleared.

---

### Task 1: WAL-G in the database, and its key on a memory-only mount

**Files:**
- Modify: the managed PostgreSQL image or mount (WAL-G binary), `internal/agent` (the tmpfs mount and the key file), `internal/databases` (archive settings for new databases), `proto` (whatever the helper needs to write the file)
- Create: `internal/agent/walg.go`
- Test: `internal/agent/walg_test.go`

**Interfaces:**
- Produces: `agent.WriteWALGEnv(dir string, key []byte, storage proto.Repo, prefix string) error` (file mode 0400, on tmpfs at `/run/stackstead/walg.env` inside the container); PostgreSQL settings `archive_mode=on`, `archive_command='. /run/stackstead/walg.env && wal-g wal-push %p'`, `archive_timeout=60s`; action `database.pitr.on` (admins and owners; one restart; combined with the database tools' slow-query Turn on when both are off).

- [ ] **Step 1:** Failing tests: the key file is written to tmpfs, 0400, and never appears in the container's `Env`, `DesiredService`, or the control server's stored spec (Global Constraints); `TestTestCopyNoKeyNoArchive` (Review Focus 4: a copy made from live settings has `archive_mode=off` and no mount); `TestKeyRewrittenAfterRestart` (Review Focus 1); `TestNewDatabaseArchives`; `TestTurnOnRestartsOnce` (and one restart when both Turn ons are pending); a WAL segment pushed to MinIO under the generation's prefix, encrypted (unreadable without the key).
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement. The key is derived from the workspace backup key in the helper's memory (libsodium-compatible 32 bytes).
- [ ] **Step 4:** Run: `go test ./internal/agent/... ./internal/databases/`. PASS.
- [ ] **Step 5:** Commit `feat: send a database's changes off the server as they happen`.

### Task 2: Base backups and generations

**Files:**
- Create: `internal/backups/pitr.go`, `internal/db/migrations/000NN_pitr.sql`
- Modify: `internal/backups/scheduler.go` (nightly base backups in the slot), the helper's backup job (WAL-G `backup-push`, `delete retain` by time)
- Test: `internal/backups/pitr_test.go`

**Interfaces:**
- Produces: table `pitr_generations (id, database_id, storage_id, prefix, started_at, ended_at, end_reason)`; `backups.StartGeneration(ctx, db, reason string) (Generation, error)` (queues a base backup at once); nightly base backup per active generation after the nightly backups; retention removes generations older than 7 days and base backups not needed for the window.

- [ ] **Step 1:** Failing tests: Turn on starts generation 1 and its base backup runs that night; a swap, Undo, a storage change and the disk guard each end the current generation and start a new one with a base backup at once (queued in the slot, one at a time); `TestOnePrefixOneTimeline` (Review Focus 2); generations older than 7 days removed; a database on no policy gets no generation and the words "No backup policy covers it, so it cannot go back to any second."
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run: `go test ./internal/backups/`. PASS.
- [ ] **Step 5:** Commit `feat(backups): base backups and generations for going back`.

### Task 3: The window, measured, and the disk guard

**Files:**
- Modify: the helper's per-minute report (read `pg_stat_archiver`, the `.ready` files' count and age, disk use), `internal/backups/pitr.go`, `internal/alerts` (kind `wal-stopped`, data at risk)
- Test: `internal/backups/window_test.go`, `internal/agent/walg_test.go`

**Interfaces:**
- Produces: `backups.Window(ctx, q, db) (from, to time.Time, sending bool, lastSent time.Time, err error)` across generations; `GET …/services/{id}/pitr` → `{from, to, sending, lastSentAt, stoppedAt, bytes, generations}`; the disk guard has the helper remove spooled files unsent (it counts the spool and `pg_wal`; no restart) and records `end_reason = 'disk'`.

- [ ] **Step 1:** Failing tests: newest second is the last confirmed send, never now; stopped when a file waits over 5 minutes or the last attempt failed with none after; the alert's words ("stopped sending its changes, 12 minutes ago. You can still go back to any second up to 14:20, but not after.") and its clearing words; Review Focus 5 (guard at 90% disk or 2 GB waiting: drops past the limit only, words "To keep Telema's PostgreSQL running, Stackstead stopped keeping its changes at 15:42 …", in Activity; recovery starts a new generation at once and clears the alert); the window spans generations.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run: `go test ./internal/backups/ ./internal/alerts/ ./internal/agent/...`. PASS.
- [ ] **Step 5:** Commit `feat: the window to go back, measured, and the database kept up`.

### Task 4: Named moments

**Files:**
- Create: `internal/backups/moments.go`, migration for `pitr_moments`
- Modify: `internal/deploys/engine.go` (a moment before the release step)
- Test: `internal/backups/moments_test.go`, `internal/deploys` release-step test

**Interfaces:**
- Produces: table `pitr_moments (id, database_id, generation_id, name, lsn, at, by_user, automatic)`; action `database.moment.name` (developers and up) → waits up to 2 minutes until the switched WAL file is confirmed sent; `GET …/services/{id}/moments` → `[{name, at, by, automatic, reachableUntil, reachable}]`.

- [ ] **Step 1:** Failing tests: a moment is stored only after its WAL file is sent; over 2 minutes fails with the reason and stores nothing; names unique per database, `stackstead-` reserved; a deploy with a release step names "Before deploy <commit>" first and waits up to 2 minutes, then goes on and says so in its steps; reachable until = 7 days; "No longer reachable" for a day after, then gone.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement with `pg_create_restore_point`, `pg_switch_wal`, and the window's confirmed-send check.
- [ ] **Step 4:** Run: `go test ./internal/backups/ ./internal/deploys/`. PASS.
- [ ] **Step 5:** Commit `feat: name this moment`.

### Task 5: Restore to a moment

**Files:**
- Modify: `internal/backups/restore.go` (a time or a moment as the point), the helper's restore job (WAL-G `backup-fetch`, recovery settings, promote)
- Test: `internal/backups/restore_test.go`, the helper's restore test

**Interfaces:**
- Consumes: Task 2's generations, Task 3's window, Task 4's moments.
- Produces: restore input `{at: time}` or `{moment: id}` beside the existing snapshot point; the copy's database built by WAL-G to `recovery_target_time` or the moment's LSN, `recovery_target_action = promote`.

- [ ] **Step 1:** Failing tests: rows written before and after a chosen second; the copy has the first and not the second; the same for a named moment; a moment outside the window refused before anything starts, with the design's two sentences; Review Focus 3 (idle tail: replays to the end and the words "Nothing changed after …"); the copy's volumes and Redis come from the nightly backup before the moment, and the confirm says so; the copy never archives; swapping in starts a new generation (Task 2); Undo too.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run: `go test ./internal/backups/ ./internal/agent/...`. PASS.
- [ ] **Step 5:** Commit `feat(backups): restore to any second`.

### Task 6: On screen

**Files:**
- Modify: the Backups page line (`web/src/routes/backups/`), the Restore confirm, the database part panel (`web/src/routes/apps/`), `web/src/api/backups.ts`
- Test: `web/src/routes/backups/pitr.test.tsx`, `web/src/routes/apps/moments.test.tsx`

- [ ] **Step 1:** Failing tests, with the design's words (section 4): the Backups line green, amber, before the first base backup, and on no policy; Turn on with its restart sentence; Restore's three choices, the window sentence in the viewer's zone, the UTC echo, "as of then, not what was written after it", a refused moment's words, the files-and-Redis note; the part panel's Going back block with the window, Name this moment (and "Waiting until it is safely sent…"), the moments list with "by Stackstead" and "reachable until"; the alert's words on Alerts.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement to the drawing.
- [ ] **Step 4:** Run web checks. PASS.
- [ ] **Step 5:** Commit `feat(web): going back to any second`.

### Task 7: Guide, changelog and the acceptance list

**Files:**
- Modify: the backups guide page (`docs/site/src/content/docs/`), `CHANGELOG.md` under [Unreleased]
- Create: `docs/notes/phase-9-pitr/07-guide-and-changelog.md`

- [ ] **Step 1:** Guide: what is sent and where, the key staying on your servers, the window and how it is measured, Turn on and its restart, named moments, restoring to a second, what the disk guard does and why.
- [ ] **Step 2:** CHANGELOG: Added; "Before you update": existing databases need Turn on (one restart); going back starts after that night's base backup; WAL uses storage.
- [ ] **Step 3:** Open "Phase 9 going back to any second: acceptance (owner, on a real server)": Turn on and see the window start that night; name a moment, change a row, restore to the moment into a test copy and see the old row; restore to a second; stop the storage and see the alert and the amber line; Undo a swapped restore.
- [ ] **Step 4:** Commit `docs: going back to any second`.
