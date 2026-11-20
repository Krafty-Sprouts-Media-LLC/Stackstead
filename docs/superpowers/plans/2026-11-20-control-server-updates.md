# The control server updates itself, Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An instance admin updates the control server from Settings, Control server (or automatically in a window), from signed releases in a private bucket, with a backup first and the existing automatic undo.

**Architecture:**
- **Signing and publishing:** the release workflow signs a manifest (Ed25519) and uploads it with the files to a private R2 bucket.
- **The `internal/update` package:** it verifies the manifest with public keys compiled into the brain, chooses the version to offer, and runs the hourly check.
- **Starting an update:** the `platform.update` action downloads and verifies the files, runs Stackstead's own backup, and writes a request file.
- **Root does the swap:** a systemd path unit starts a root one-shot, `stackstead-brain update-apply`. It verifies everything again, runs the release's `install-control.sh --upgrade` from a root-only copy, and writes a result file. The brain reports that result in Activity when it starts.

**Tech Stack:**
- **Go:** 1.27, pgx v5, goose (next migration 00032), `crypto/ed25519`.
- **Bucket access:** `github.com/minio/minio-go/v7`, to read the bucket over the S3 API (verify its current v7 API at build time). The workflow uploads with the `aws` CLI that GitHub's Ubuntu runners already have.
- **Server side:** systemd path and service units.
- **Dashboard:** React 19, TanStack, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-20-control-server-updates-design.md` (issue #348). Read section 13 (the settled calls) before any task.

## Global Constraints

- Earlier phases' rules hold:
  - one write path through `actions.Registry.Execute`;
  - source comments on every file and export;
  - Conventional Commits;
  - no em dashes anywhere a person reads;
  - show only what exists;
  - plain words.
- Nothing that can sign or upload a release is ever on a control server. The server holds only a read-only bucket key (sealed in the database with `secrets.Box`, AAD `release-source`) and the public keys (compiled in).
- A file is used only if the signed manifest lists it with the same SHA-256. A manifest is used only if one of the compiled-in keys signed it.
- Never offer an older version, or an rc on the finals channel. Versions compare by semantic versioning: `v0.3.0-rc.1` < `v0.3.0-rc.2` < `v0.3.0`.
- Steps that change nothing come first: download and verify, room and lock, backup. Any failure stops the update and says why; the running version is untouched.
- The root side trusts nothing the service account wrote: it copies into a root-only folder (`/var/lib/stackstead-update`, mode 0700, root) and verifies the signature and every checksum again before running anything.
- One lock for every path: `install-control.sh --upgrade` takes `flock` on `/var/lib/stackstead/update.lock`. A second update is told "An update is already running."
- Defaults:
  - **Channel:** `rc` when the running version is an rc, `final` otherwise.
  - **Automatic updates:** off.
  - **Check:** every hour at a random minute.
  - **Recent backup that counts:** 15 minutes.
- Instance admins only: the screen, the check, the update and the settings. Every change is an action (`InstanceLevel: true`, `RiskNeverAI`), so it is in Activity.
- Verification: run the named package tests locally (`TESTCONTAINERS_RYUK_DISABLED=true`, then remove leftover test containers). The full suites run in CI on push; read its result.
- Commit every task on main; push only when the owner asks. One GitHub issue per task (`task` label, `status:` label, milestone "Control server updates"), closed by its commit; #348 is the umbrella.

## Review Focus

1. **A compromised service account** writes its own request, folder or script: the root one-shot refuses anything not signed and checksummed. Pinned in Task 7.
2. **The brain restarting mid-update:** the one-shot keeps going, and the new brain (or the old one after an undo) reports the result exactly once. Pinned in Task 7.
3. **The bucket or key unreachable, a bad signature, or a manifest naming a missing file:** the check says why on the screen, and nothing is offered or started. Pinned in Tasks 4 and 6.
4. **A server several versions behind** (`minFrom`): it is offered the step it may take, with the "needs vX first" sentence. Pinned in Task 2.
5. **Two updates at once** (a button pressed twice, the window during a pressed update, the deploy command during either): exactly one runs. Pinned in Tasks 6 and 7.

---

### Task 1: The drawing

**Files:**
- Create: `redesign/v3/control-updates.html`, shots `redesign/shots/v3-control-updates.png` and `-dark.png`
- Modify: `redesign/README.md` (log entry)

- [ ] **Step 1:** Draw the Updates panel on Settings, Control server (design section 9), in these states:
  - up to date;
  - a version waiting, with its changelog and **Update**;
  - a version that needs another first;
  - updating, with its steps;
  - the last update undone;
  - the last check could not be trusted;
  - no release source set yet;
  - the automatic window settings.

  Follow the existing v3 frame (`system.css`, `shell.js`). Sample data only.
- [ ] **Step 2:** Take light and dark shots and log the drawing in the README.
- [ ] **Step 3: Commit** `design: control server updates drawing`. Send it to the owner. **Task 9 waits for the owner's OK.**

### Task 2: Versions, manifests and what to offer

**Files:**
- Create: `internal/update/version.go`, `internal/update/manifest.go`, `internal/update/keys.go`, `internal/update/update_test.go`

**Interfaces:**
- Produces:
  - `type Version struct{ Major, Minor, Patch, RC int }` (RC 0 = a final);
  - `ParseVersion(s string) (Version, error)`;
  - `(Version) Less(o Version) bool`;
  - `(Version) IsRC() bool`;
  - `(Version) String() string`.
  - `type File struct{ Name string; Size int64; SHA256 string }`;
  - `type Manifest struct{ Version, Channel, Date, MinFrom, Changelog string; Files []File }`.
  - `type Index struct{ Versions []Entry }` with `type Entry struct{ Version, Date, MinFrom string }`.
  - `Verify(body, sig []byte, keys []ed25519.PublicKey) error` (returns `ErrUntrusted`).
  - `var TrustedKeys []ed25519.PublicKey` (in `keys.go`; empty until the owner makes the key pair in Task 3).
  - `Pick(running Version, channel string, idx Index) (offer Entry, needsFirst string, ok bool)`.

- [ ] **Step 1: Write the failing tests:**
  - `TestVersionOrder`: `v0.3.0-rc.1 < v0.3.0-rc.2 < v0.3.0 < v0.3.1-rc.1`. `dev` and junk fail to parse.
  - `TestVerifyRejectsOtherKeyAndTamper`: a manifest signed by a test key verifies with that key; it fails with another key and after one byte changes.
  - `TestPickNeverOlderNorRCOnFinal`: running `v0.3.0` on `final` with `[v0.2.0, v0.3.0, v0.4.0-rc.1]` offers nothing; on `rc` it offers `v0.4.0-rc.1`.
  - `TestPickStepsThroughMinFrom`: running `v0.3.0`, newest `v0.5.0` (minFrom `v0.4.0`), `v0.4.0` present. It offers `v0.4.0` with `needsFirst` empty, and the screen line is built from `v0.5.0`'s minFrom. Running `v0.3.0` with no step available returns `ok=false` and `needsFirst="v0.4.0"`.
- [ ] **Step 2: Run** `go test ./internal/update/`. Expected: FAIL (package missing).
- [ ] **Step 3: Implement.** `Verify` checks the signature over the exact manifest bytes. `Pick` takes the newest entry newer than `running` that is allowed on the channel and whose `MinFrom` is empty or ≤ running.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(update): versions, signed manifests and what to offer`.

### Task 3: Signing and publishing releases

**Files:**
- Create: `tools/task/publish.go`, `tools/task/publish_test.go`
- Modify: `tools/task/main.go` (tasks `signing-key`, `publish`), `.github/workflows/release.yml`, `internal/update/keys.go` (once the owner has the key)

**Interfaces:**
- Consumes: `update.Manifest`, `update.Index`, `update.ParseVersion`.
- Produces:
  - `changelogFor(changelog []byte, version string) (string, error)`: the text under `## [<version without v>]`, up to the next `## [`. Fails when the section is missing.
  - `buildManifest(dir, version, date string, changelog string) (update.Manifest, error)`: every file in `dir`, `SHA256SUMS` included.
  - `mergeIndex(old update.Index, e update.Entry) update.Index`: sorted, no duplicates.

- [ ] **Step 1: Write the failing tests:**
  - `TestChangelogFor`: picks the right section; a missing section fails, saying so.
  - `TestBuildManifestListsEveryFile`: names, sizes and SHA-256s match the files, `SHA256SUMS` included.
  - `TestMergeIndex`: adding `v0.3.0-rc.2` keeps the order, and adding the same version twice keeps one.
- [ ] **Step 2: Run** `go test ./tools/task/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `go run ./tools/task signing-key` prints a new Ed25519 pair: the private half as base64 for the GitHub secret `STACKSTEAD_SIGNING_KEY`, and the public half as a Go line for `keys.go`.
  - `go run ./tools/task publish` reads `STACKSTEAD_SIGNING_KEY` and `RELEASE_BUCKET` / `RELEASE_ENDPOINT` / `RELEASE_KEY_ID` / `RELEASE_KEY_SECRET`. It:
    - writes `manifest.json` and `manifest.sig` into `dist/release`;
    - uploads `releases/<v>/*` with `aws s3 cp --endpoint-url`;
    - fetches the channel index, merges it, signs it (`channels/<channel>.json` and `.sig`) and uploads it;
    - for a final, updates both `rc` and `final`.
  - In `release.yml`, after "Check the files", add a **Publish to the release bucket** step that runs it with the secrets. Without `STACKSTEAD_SIGNING_KEY` the step says so and is skipped, so a release still works before setup.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(release): sign releases and publish them to the release bucket`.
- [ ] **Step 6 (with the owner):** the owner runs `signing-key`, pastes the private half into GitHub, and makes the bucket and its two keys (design section 10). Commit the public half into `keys.go`: `feat(update): trust the release signing key`.

### Task 4: The release source and the hourly check

**Files:**
- Create: `internal/db/migrations/00032_updates.sql`, `internal/update/check.go`, `internal/update/source.go`, `internal/update/actions.go`, `internal/update/check_test.go`
- Modify: `cmd/brain/serve.go` (start the checker), `go.mod`

**Interfaces:**
- Consumes: Task 2's `Verify`, `Pick`, `TrustedKeys`.
- Produces:
  - Migration: `instance` gains these columns.

    | Column | Type | Default |
    |---|---|---|
    | `release_endpoint` | `text` | `''` |
    | `release_bucket` | `text` | `''` |
    | `release_key_id` | `text` | `''` |
    | `release_key_sealed` | `bytea` | |
    | `update_channel` | `text` | `''` (`''` = the default rule) |
    | `update_auto` | `boolean` | `false` |
    | `update_hour` | `int` | `3` |
    | `update_days` | `int[]` | `'{0,1,2,3,4,5,6}'` |
    | `update_checked_at` | `timestamptz` | |
    | `update_check_error` | `text` | `''` |
    | `update_offer` | `jsonb` | |
    | `update_undone` | `text` | `''` |

  - `type Source interface{ Get(ctx context.Context, path string) ([]byte, error) }` with `NewS3Source(endpoint, bucket, keyID, secret string) Source`.
  - `type Checker struct{ Pool; Box *secrets.Box; Running update.Version; Keys []ed25519.PublicKey; Now func() time.Time; NewSource func(...) Source; Logf }`.
  - `(*Checker) Check(ctx) (State, error)`;
  - `(*Checker) Run(ctx)` (hourly at a random minute);
  - `type State struct{ Running, Channel string; CheckedAt *time.Time; CheckError string; Offer *update.Manifest; NeedsFirst string; Undone string; Auto bool; Hour int; Days []int; SourceSet bool }`;
  - `LoadState(ctx, q) (State, error)`.
  - Actions:
    - `platform.set_release_source` (endpoint, bucket, keyId, secret; the secret is sealed and never returned);
    - `platform.set_updates` (channel, auto, hour, days);
    - `platform.check_updates`.

- [ ] **Step 1: Write the failing tests** (a fake `Source` from a map, keys from a test pair):
  - `TestCheckOffersNewerOnChannel`: with an rc and the default channel, it offers `v0.3.0-rc.2`.
  - `TestCheckUntrustedSaysWhy`: a bad signature stores `update_check_error = "The last check could not be trusted."`, and there is no offer.
  - `TestCheckUnreachable`: a source error is stored as a plain sentence, and there is no offer.
  - `TestCheckNoSourceSet`: there is no check, and `SourceSet=false`.
  - `TestReleaseKeySealedNeverReturned`: the action stores the secret sealed, and `LoadState` has no secret field.
  - `TestUpdateActionsInstanceAdminOnly`.
- [ ] **Step 2: Run** `go test ./internal/update/`. Expected: FAIL.
- [ ] **Step 3: Implement.** `NewS3Source` uses minio-go `GetObject`. The check reads `channels/<channel>.json` and `.sig`, then for the picked entry `releases/<v>/manifest.json` and `.sig`, verifies both, and stores the offer and the time. `Run` jitters the minute once at start. `Running` comes from the brain's build version; a `dev` build (which does not parse) never checks, and the state says "This is a development build; it does not update itself."
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(update): the release source and the hourly check`.

### Task 5: Back up now

**Files:**
- Modify: `internal/backups/platform.go`, `internal/backups/platform_test.go`

**Interfaces:**
- Produces:
  - `(*Platform) BackUp(ctx context.Context, trigger string) error`: both parts. Returns an error naming the part that failed. Raises the usual platform-backup alert on failure.
  - `(*Platform) BackedUpWithin(ctx, d time.Duration) (bool, error)`: both parts succeeded within `d`.
  - `ErrNoPlatformBackup` when no storage is set.
  - `Tick` calls `BackUp(ctx, "schedule")` when due.

- [ ] **Step 1: Write the failing tests:**
  - `TestBackUpNowIgnoresSchedule`: right after a scheduled backup, `BackUp(ctx, "update")` still runs both parts, with trigger `update`.
  - `TestBackUpNowFailsOnEitherPart`: a failing files part returns an error and raises the alert.
  - `TestBackedUpWithin`: true at 10 minutes, false at 20, false if one part failed.
  - `TestNoPlatformBackupSaysSo`.
- [ ] **Step 2: Run** `go test ./internal/backups/ -run 'BackUp|BackedUp|NoPlatform'`. Expected: FAIL.
- [ ] **Step 3: Implement** by moving the body of `Tick` into `BackUp`.
- [ ] **Step 4: Run** the same, plus the existing platform tests. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): back Stackstead up now, for an update`.

### Task 6: Starting an update (the brain side)

**Files:**
- Create: `internal/update/start.go`, `internal/update/start_test.go`

**Interfaces:**
- Consumes: Task 4's `Source`, `State`; Task 5's `BackUp` and `BackedUpWithin`; `Verify`.
- Produces:
  - Action `platform.update` (input `{version, confirmNoBackup bool}`), which calls `Start(ctx, st State, opts StartOptions) error`.
  - `type StartOptions struct{ Dir string; RequestDir string; Backup func(ctx) error; Recent func(ctx) (bool, error); MinFreeBytes int64 }`. The defaults are `Dir=/var/lib/stackstead/updates/<v>`, `RequestDir=/var/lib/stackstead/update-requests` and `MinFreeBytes = 2 * release size`.
  - A request file `<RequestDir>/request.json`: `{version, dir, startedBy, at}`.
  - Errors, each a plain sentence:
    - `ErrUpdateRunning` ("An update is already running.");
    - `ErrNoRoom`;
    - `ErrNoBackup` ("There is no backup of Stackstead to go back to.");
    - `ErrBackupFailed`;
    - `ErrBadFile`.

- [ ] **Step 1: Write the failing tests** (temp dirs, a fake source):
  - `TestStartDownloadsVerifiesThenRequests`: it downloads every manifest file, checks each against its SHA-256, backs up, then writes the request with the right version.
  - `TestStartBadChecksumStopsBeforeBackup`: there is no backup and no request; `ErrBadFile`.
  - `TestStartBackupFailsNoRequest`.
  - `TestStartNoBackupNeedsConfirm`: without a platform backup and `confirmNoBackup=false` it returns `ErrNoBackup`; with true it proceeds.
  - `TestStartRecentBackupCounts`: a backup within 15 minutes means `Backup` is not called.
  - `TestStartTwiceOneRequest`: the second call while a request exists returns `ErrUpdateRunning`.
  - `TestStartRefusesOlderOrNotOffered`: a version that is not the current offer is refused.
- [ ] **Step 2: Run** `go test ./internal/update/ -run Start`. Expected: FAIL.
- [ ] **Step 3: Implement** in the order of design section 7, steps 1 to 4. The activity summary is "Started updating the control server from <old> to <new>".
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(update): start an update after downloading, checking and backing up`.

### Task 7: The root one-shot, the units, the lock and the result

**Files:**
- Create: `internal/update/apply.go`, `internal/update/apply_test.go`, `internal/update/result.go`
- Modify: `cmd/brain/main.go` (subcommand `update-apply`), `internal/install/install-control.sh` (units, lock, the `/var/lib/stackstead-update` folder), `cmd/brain/serve.go` (read the result on start), the install-script CI job's checks

**Interfaces:**
- Consumes: `Verify`, `TrustedKeys`, the request file from Task 6.
- Produces:
  - `Apply(ctx context.Context, o ApplyOptions) Result`, with `type ApplyOptions struct{ RequestDir, RootDir, ResultPath string; Keys []ed25519.PublicKey; Run func(ctx, dir string) (output string, err error) }`. `Run` is `sh <dir>/install-control.sh --upgrade --from <dir>` in production.
  - `type Result struct{ Version, From string; Outcome string; Output string; At time.Time }`, where `Outcome` is `updated`, `undone` or `refused`.
  - `ReadResult(path) (*Result, error)` and `ReportResult(ctx, pool, *Result)`, which writes Activity and `update_undone` once, then deletes the file.
  - Units installed by `install-control.sh` on install and upgrade:
    - `stackstead-update.path`: `PathExists=/var/lib/stackstead/update-requests/request.json`.
    - `stackstead-update.service`: `Type=oneshot`, `User=root`, `ExecStart=/usr/local/bin/stackstead-brain update-apply`.
  - `--upgrade` wraps its work in `flock -n /var/lib/stackstead/update.lock` and fails with "An update is already running." when the lock is held.

- [ ] **Step 1: Write the failing tests** (temp dirs, a fake `Run`):
  - `TestApplyCopiesThenVerifiesAsRoot`: after the copy into `RootDir`, a file changed in the request folder does not matter. A file changed in the root copy before verifying is refused, with `Outcome=refused`, and `Run` is not called.
  - `TestApplyRefusesUnsignedManifest` and `TestApplyRefusesScriptNotInManifest`.
  - `TestApplyRunsAndReportsUpdated` and `TestApplyReportsUndone`: `Run` output containing "was undone" means `Outcome=undone`.
  - `TestApplyRemovesRequest`: the request is gone afterwards, in every outcome.
  - `TestReportResultOnce`: two starts write one Activity entry; `undone` sets `update_undone` to the version.
- [ ] **Step 2: Run** `go test ./internal/update/ -run 'Apply|Report'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - **Brain:** add `update-apply` to `cmd/brain/main.go`. `serve` calls `ReadResult` and `ReportResult` at start.
  - **Installer:** creates `/var/lib/stackstead/update-requests` and `/var/lib/stackstead/updates` (both owned by the service account), `/var/lib/stackstead-update` (root, 0700), the two units (enabled), and the lock.
  - **Cleanup:** `Apply` removes the download folder and the root copy when it ends, whatever the outcome.
  - **CI:** the install-script job checks that the units exist and are enabled, and that a second `--upgrade` while the lock is held fails with the sentence.
- [ ] **Step 4: Run** the same, `go test ./cmd/brain/`, and `sh -n internal/install/install-control.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(update): the root one-shot verifies again and upgrades; the result reaches Activity`.

### Task 8: Automatic updates in a window

**Files:**
- Modify: `internal/update/check.go`, `internal/update/check_test.go`

**Interfaces:**
- Consumes: Task 4's `State`, Task 6's `Start`.
- Produces: `(*Checker) MaybeAuto(ctx, now time.Time) error`, called after each check. It starts the update as the system actor ("Automatic update") when all of these hold:
  - auto is on;
  - `now` is in the hour and on one of the days, in the installation's time zone;
  - there is an offer;
  - the offer is not `update_undone`;
  - a platform backup is set.

- [ ] **Step 1: Write the failing tests:**
  - `TestAutoInWindowStarts`.
  - `TestAutoOutsideWindowWaits`.
  - `TestAutoSkipsUndoneVersion`.
  - `TestAutoNeedsBackupSet`: no start, and the state says "Set up Stackstead's backup to update automatically".
  - `TestAutoOffByDefault`.
- [ ] **Step 2: Run** `go test ./internal/update/ -run Auto`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(update): automatic updates in a window`.

### Task 9: The API and the screen

Waits for the owner's OK on Task 1's drawing.

**Files:**
- Create: `internal/api/update_handlers.go`, `internal/api/update_handlers_test.go`, `web/src/api/updates.ts`, `web/src/routes/settings/ControlUpdates.tsx`, `web/src/routes/settings/updates.test.tsx`
- Modify: `internal/api/router.go`, `web/src/routes/settings/ControlSettings.tsx`, the bell (one item for instance admins when an update is waiting)

**Interfaces:**
- Consumes: `LoadState` and the actions from Tasks 4 and 6.
- Produces (all instance admin, session only):
  - `GET /api/v1/admin/updates` returns `State`, without any secret.
  - `POST /api/v1/admin/updates/check`.
  - `POST /api/v1/admin/updates/apply` with `{version, confirmNoBackup}`, answering 202.
  - `PUT /api/v1/admin/updates/settings`.
  - `PUT /api/v1/admin/updates/source`.

- [ ] **Step 1: Write the failing tests:**
  - Go: `TestUpdatesAdminOnly`, `TestUpdatesStateHasNoSecret`, `TestApplyAnswers202AndRequests`.
  - Vitest:
    - `up to date with check now`;
    - `a waiting version shows its changelog and Update`;
    - `no backup asks before updating`;
    - `needs another version first says which`;
    - `the last update undone says so and Update again`;
    - `untrusted check says so`;
    - `automatic window saves`;
    - `release key is written once and never shown`.
- [ ] **Step 2: Run** `go test ./internal/api/ -run Updates` and `cd web && npx vitest run src/routes/settings/updates.test.tsx`. Expected: FAIL.
- [ ] **Step 3: Implement from the drawing.** While an update runs, the page polls `GET /api/v1/admin/updates` every 3 seconds and reloads once the version changes.
- [ ] **Step 4: Run** the same, `npx biome check`, `npx tsc -b --noEmit`; look in the browser beside the drawing. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): update the control server from Settings`.

### Task 10: Guide, changelog and the acceptance run

**Files:**
- Modify: `docs/site/src/content/docs/install-control-server.md` (the Update section becomes the button; the command stays as the fallback), `CHANGELOG.md`

- [ ] **Step 1:** Write it in plain words:
  - setting up the release source (design section 10);
  - the Update button and the automatic window;
  - what is checked;
  - what an undo looks like;
  - the command as the fallback.

  Build the site (`npm --prefix docs/site run build`).
- [ ] **Step 2:** Post the acceptance run (design section 12) on #348 as a checklist for the owner.
- [ ] **Step 3: Commit** `docs: updating the control server from the dashboard`. Push when the owner asks; read CI's result.
