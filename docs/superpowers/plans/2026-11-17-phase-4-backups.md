# Phase 4 Backups Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every service's database, volumes and settings are backed up on a schedule to one or more S3 storages with restic, run by the helpers with a key the control server never holds; failures reach the owner by email and Telegram; any point can be restored into a test copy, checked, and swapped in with an undo; the platform backs itself up every hour.

**Architecture:**
- **Helpers do the work.** New helper jobs run restic in its pinned official image as short-lived containers with only the service's volumes mounted, and stream database dumps from the database's container into restic's standard input. Secrets reach restic only through files in a fresh 0600 folder.
- **The key** is 32 random bytes per workspace, made by a helper, wrapped to each helper's own backup key pair (ECDH P-256, HKDF-SHA256, AES-256-GCM, a format WebCrypto can also open); the control server stores and relays only wrapped copies.
- **The control server orchestrates:** a new `internal/backups` package holds storages, policies, runs, coverage, the scheduler and the restore state machine; a new `internal/notify` package sends email and Telegram from an outbox. The dashboard gets a Backups area, Backups sections on services and projects, a restore page, and Settings, Notifications.

**Tech Stack:** Go 1.27, PostgreSQL 18 (pgx v5, goose, next migration `00019`), Docker Engine API, restic (official image pinned by digest), `crypto/ecdh`, `net/smtp`; React 19, TanStack Router and Query, shadcn/ui on Base UI, Tailwind 4, vitest with Testing Library (`web/src/test/app.tsx`: `mockApi`, `renderAt`, `ME`), WebCrypto.

**Spec:** `docs/superpowers/specs/2026-11-17-phase-4-backups-design.md` ("the design"), on top of `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md` section 5.8. The drawings are `redesign/v3/backups.html`, `backup-runs.html`, `backup-policies.html`, `backup-storage.html`, `backup-key.html`, `backup-states.html`, `service-backups.html`, `project-backups.html` (pictures in `redesign/shots/`). Executors read the design, and open each named drawing before its task.

## Global Constraints

- Phase 1 to 3 constraints apply: one write path through `actions.Registry.Execute` (`actions.Definition{Name, Risk, MinRole, InstanceLevel, Run}`); workspace and project scoping, "not found" across them; `message` and `detail` on errors; source comments on every file and export; Conventional Commits.
- **The control server never holds the backup key in plain form**, in memory or on disk, at any step, including "Show recovery key". Tests assert it (Task 3, Task 16).
- **No secret in an environment variable or a command line** of a restic container: `RESTIC_PASSWORD_FILE` and `AWS_SHARED_CREDENTIALS_FILE` point at files in a fresh 0600 folder, mounted read only, deleted when the job ends.
- restic image: `restic/restic:<version>@sha256:<digest>`, the newest release at least a week old when Task 4 runs, kept current by `renovate.json` like `RailpackVersion`.
- Backup containers: `--rm`, CPU 1 core, memory 512 MB, `BlkioWeight` 100, **one backup job at a time per server**, a queued run that waits more than **2 hours** becomes "skipped: the server was busy" and counts as a failure.
- Repository per workspace per storage at `<bucket>/<prefix>/stackstead/<workspace id>`; snapshot tags `service:<id>`, `part:<database|volumes|settings>`, `run:<id>`, `keep` when kept for good, `undo` for undo points.
- Retention: `restic forget --tag service:<id> --keep-hourly/--keep-daily/--keep-weekly/--keep-monthly --keep-tag keep --keep-tag undo`; undo points are forgotten by the scheduler after 7 days; the newest successful point of each part is never removed; prune once a week per storage.
- Default policy, made with the first storage: "Daily", every day at 03:00 UTC, keep 7 daily, 4 weekly, 6 monthly; runs spread by up to 10 minutes.
- Late: no success in **26 hours** (hourly policies: 3 failed runs in a row). Storage limit warning at **80%**, failure alert at **95%**.
- Restore: free disk check is the point's size plus **20%**; undo points and replaced volumes kept **7 days**; an untouched test copy is removed after **24 hours**.
- Platform backup: hourly, keep **48 hourly, 30 daily**.
- Messages: one when a service starts failing, then at most **one a day** while failing, one "working again"; a channel that fails **3 times in a row** is "not delivering".
- Who can: viewers see; developers "Back up now" and restore into a test copy; admins and owners apply, replace directly, manage policies, storages and channels; **only owners** see the recovery key (logged in Activity).
- **The bell is not built yet** (it comes with Phase 5's alerts): backup events reach Home's "needs attention", Activity and the channels; the design's "in the bell" joins with Phase 5 (file an issue in Task 8).
- Screen word is "storage", never "destination". **No em dashes** anywhere a person reads. Show only what exists: "Restore tests" (#248) is not in the Backups menu.
- Commit every task on main; push only when the owner asks. One GitHub issue per task (`task` label, `status:` label, milestone "Phase 4: Backups"); close it with the commit.

## Review Focus

1. **A storage refuses mid-run** (wrong key, bucket gone, full): that run fails with restic's reason in plain words, the other storage is still written, coverage says "In one place only", and one message goes out, not one per part. Pinned in Task 7.
2. **A server is offline at schedule time and returns hours later:** one run waits, becomes skipped after 2 hours, and the server does not then run a pile of stale runs. Pinned in Task 7.
3. **"Back up now" pressed while that service's scheduled run is queued or running:** one run, and the button says one is already on its way. Pinned in Task 7.
4. **A new server joins after the key exists:** its services' backups wait with "waiting for another server to share the backup key" until a wrap arrives, and then run. Pinned in Task 5.
5. **Restore into a test copy of an app linked to PostgreSQL:** the app's copy reaches the database's copy by the same address, never the live database, and runs no release step. Pinned in Task 11.

---

### Task 1: The schema and the backups store

**Files:**
- Create: `internal/db/migrations/00019_backups.sql`, `internal/backups/store.go`, `internal/backups/store_test.go`

**Interfaces:**
- Produces, in `internal/backups`:
  - `Storage{ID, WorkspaceID uuid.UUID; Name, Endpoint, Bucket, Region, Prefix, AccessKeyID string; SecretSealed []byte; LimitBytes *int64; UsedBytes int64; CheckedAt *time.Time; CheckError string}` (instance storage: `WorkspaceID` zero and column null).
  - `Policy{ID, WorkspaceID uuid.UUID; Name string; Every string /* "hour" | "day" */; At string /* "HH:MM" UTC, day only */; KeepHourly, KeepDaily, KeepWeekly, KeepMonthly int; StorageIDs []uuid.UUID; IsDefault bool}`.
  - `Attachment{ServiceID, PolicyID uuid.UUID; Parts []string /* subset of database, volumes, settings */}`.
  - `Run{ID, WorkspaceID, ServiceID, StorageID, ServerID uuid.UUID; Part, Status /* queued|running|succeeded|failed|skipped */, Reason, SnapshotID string; Bytes int64; Kept bool; Trigger /* schedule|manual|undo */ string; QueuedAt time.Time; StartedAt, FinishedAt *time.Time}`.
  - Store functions over `db.Querier`: `Storages(ctx, q, ws)`, `GetStorage(ctx, q, ws, id)`, `SaveStorage(ctx, q, s *Storage)`, `Policies(ctx, q, ws)`, `SavePolicy`, `Attach(ctx, q, a Attachment)`, `Detach(ctx, q, serviceID)`, `AttachmentOf(ctx, q, serviceID) (*Attachment, error)`, `QueueRun(ctx, q, r *Run) (created bool, err error)`, `Runs(ctx, q, ws, filter RunFilter) ([]Run, error)`, `FinishRun(ctx, q, id, status, reason, snapshot string, bytes int64)`.
- Tables (00019): `backup_storages`, `backup_policies`, `backup_policy_storages`, `service_backup`, `backup_runs`, `helper_backup_keys(server_id pk, public_key bytea)`, `backup_key_wraps(workspace_id, server_id, wrapped bytea, pk(workspace_id, server_id))`, `restores`, `notification_channels`, `notification_outbox`, `notification_state(workspace_id, subject, failing_since, last_sent_at)`, `instance_backup(id int pk check id=1, storage_id, key_sealed, enabled)`; `services.restore_of uuid null references services on delete cascade`.
- A unique partial index `backup_runs (service_id, storage_id, part) where status in ('queued','running')` makes `QueueRun` idempotent (`on conflict do nothing`).

- [ ] **Step 1: Write the failing tests** (testcontainers, like `internal/deploys/store_test.go`): `TestQueueRunOncePerServiceStoragePart` (second `QueueRun` for the same service, storage and part while queued returns `created == false`); `TestPolicyStoragesRoundTrip`; `TestStorageNeverListsSecret` (the JSON of `Storage` has no `SecretSealed`: tag it `json:"-"`); `TestRestoreOfHiddenFromInEnvironment` (a service with `restore_of` set is not returned by `services.InEnvironment`).
- [ ] **Step 2: Run** `go test ./internal/backups/... ./internal/services/...`. Expected: FAIL, package and table missing.
- [ ] **Step 3: Write `00019_backups.sql`** (goose Up and Down, lowercase SQL, a leading comment) and `store.go`. Add `and restore_of is null` to `services.InEnvironment`, `InGroup`, `Groups`, the search queries in `internal/api/search_handlers.go`, and the workspace counts there.
- [ ] **Step 4: Run** `go test ./internal/backups/... ./internal/services/... ./internal/api/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): the schema and the store`.

### Task 2: Wrapping a key to a public key

**Files:**
- Create: `internal/keywrap/keywrap.go`, `internal/keywrap/keywrap_test.go`, `web/src/lib/keywrap.ts`, `web/src/lib/keywrap.test.ts`

**Interfaces:**
- Produces (Go): `NewPair() (*ecdh.PrivateKey, error)`; `Wrap(to *ecdh.PublicKey, secret []byte) ([]byte, error)`; `Unwrap(priv *ecdh.PrivateKey, wrapped []byte) ([]byte, error)`; `ParsePublic(raw []byte) (*ecdh.PublicKey, error)` (65-byte uncompressed P-256).
- Format, fixed: `ephemeral public key (65 bytes) || nonce (12) || AES-256-GCM ciphertext`; the AES key is `HKDF-SHA256(shared secret, salt = empty, info = "stackstead backup key v1")`, 32 bytes; the AAD is the recipient's 65-byte public key.
- Produces (web): `newPair(): Promise<{ publicRaw: Uint8Array; privateKey: CryptoKey }>`; `unwrap(privateKey: CryptoKey, publicRaw: Uint8Array, wrapped: Uint8Array): Promise<Uint8Array>`.

- [ ] **Step 1: Write the failing tests:** Go `TestWrapUnwrap`, `TestUnwrapWrongKeyFails`, `TestUnwrapTamperedFails`, and `TestKnownVector` (a fixed vector written to `testdata/vector.json` by the Go test with `-update`); web `unwrap opens the Go vector` (reads the same JSON through a Vite `?raw` import, imports its private key as JWK, and gets the secret back).
- [ ] **Step 2: Run** `go test ./internal/keywrap/` and `cd web && npx vitest run src/lib/keywrap.test.ts`. Expected: FAIL, missing.
- [ ] **Step 3: Implement** both with `crypto/ecdh`, `crypto/hkdf`, `crypto/cipher` and WebCrypto (`ECDH`, `HKDF`, `AES-GCM`).
- [ ] **Step 4: Run** both. Expected: PASS.
- [ ] **Step 5: Commit** `feat(keywrap): wrap a key to a P-256 public key, in Go and the browser`.

### Task 3: Each helper's backup key pair

**Files:**
- Modify: `internal/agent/state.go`, `internal/agent/join.go`, `internal/agent/run.go` (hello), `proto/proto.go` (`Hello`), the hello handler in `internal/fleet`
- Test: `internal/agent/state_test.go`, `internal/fleet/hub_test.go`

**Interfaces:**
- Consumes: `keywrap.NewPair`, `ParsePublic`.
- Produces: helper file `backup.key` (0600, PKCS#8) beside `agent.key`; `agent.LoadOrCreateBackupKey(dir string) (*ecdh.PrivateKey, error)` (made at join, or at start when missing, for helpers joined before Phase 4); `proto.Hello.BackupKey []byte` (`json:"backupKey,omitempty"`, raw public key); the control server saves it to `helper_backup_keys` on every hello, and refuses to replace a different key already stored (logs it; a server keeps its first key until it is removed).

- [ ] **Step 1: Write the failing tests:** `TestBackupKeyMadeOnceWith0600` (two calls return the same key; the file mode is 0600 on Unix, skipped on Windows); `TestHelloSavesBackupKey` and `TestHelloKeepsFirstBackupKey`.
- [ ] **Step 2: Run** `go test ./internal/agent/ ./internal/fleet/`. Expected: FAIL.
- [ ] **Step 3: Implement** as above.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): a key pair of its own for backups`.

### Task 4: restic on the helper

**Files:**
- Create: `proto/backup.go`, `internal/agent/restic.go`, `internal/agent/backup.go`, `internal/agent/restic_test.go`, `internal/agent/backup_test.go`, `internal/agent/backup_integration_test.go`
- Modify: `internal/agent/jobs.go` (`RunJob` switch), `internal/agent/build.go` (`RunJobWith`: logs for backup kinds too), `internal/agent/docker/driver.go` (a one-off container with explicit mounts), `renovate.json`

**Interfaces:**
- Produces, in `proto/backup.go`: kinds `JobKeyMake = "keyMake"`, `JobKeyWrap = "keyWrap"`, `JobStorageCheck = "storageCheck"`, `JobBackup = "backup"`, `JobBackupForget = "backupForget"`, `JobBackupRestore = "backupRestore"`, `JobVolumeRemove = "volumeRemove"`; `Job.Backup *BackupJob`; `BackupJob{Repo Repo; Wrapped []byte; Parts []string; Volumes []string; Database *DBRef; Settings []byte; Tags []string; Keep *Retention; SnapshotID string; Into *RestoreTarget; WrapTo [][]byte; Prune bool}`; `Repo{URL, AccessKeyID, SecretKey string}` (URL like `s3:https://endpoint/bucket/prefix/stackstead/<ws>`); `DBRef{ServiceID, Engine string}`; `Retention{Hourly, Daily, Weekly, Monthly int}`; `RestoreTarget{Volumes map[string]string /* stored volume -> new volume */; Database *DBRef}`; `JobResult.Backup *BackupResult{SnapshotIDs map[string]string; Bytes int64; RepoBytes int64; Wraps [][]byte; Tables []Count; SQLite bool /* a backed-up volume holds a .db or .sqlite file */; Settings []byte /* a settings part read back */}`; `Count{Name string; N int64}`.
- Produces, in `internal/agent`: `ResticImage` const (pinned digest); `type Restic struct{ Driver ResticDriver; Dir string }`; `(r *Restic) Run(ctx, repo proto.Repo, password []byte, args []string, mounts []docker.Mount, stdin io.Reader, stdout io.Writer) (stderr string, err error)`; `(r *Reconciler) backupJob(ctx, j proto.Job, logs func(proto.JobLog) error) proto.JobResult`.
- Behaviour per kind:
  - `JobKeyMake`: 32 random bytes, `Wrap` to each of `WrapTo`, return `Wraps`; the plain key is never written anywhere.
  - `JobKeyWrap`: `Unwrap(Wrapped)` with `backup.key`, `Wrap` to each of `WrapTo`.
  - `JobStorageCheck`: `restic cat config` or, when the repository is missing, `restic init`; then `restic stats --mode raw-data --json` for `RepoBytes`.
  - `JobBackup`: per part. Volumes: mount each named Docker volume read only at `/data/<name>`, `restic backup /data --tag ... --host <service id> --json`. Database: `ExecIn` the database container (`pg_dump -U app -d app --format=custom`, or `redis-cli --rdb -`) piped into `restic backup --stdin --stdin-filename database.<dump|rdb>`. Settings: `Settings` bytes into `restic backup --stdin --stdin-filename settings.json`. After each, `restic forget` with `Keep` when given. Return the snapshot ID per part and the bytes added.
  - `JobBackupForget`: `forget` by tags and `--prune` when `Prune`.
  - `JobVolumeRemove`: removes the named volumes if no container uses them.
  - `JobBackupRestore`: Task 10.
- A queue in `Reconciler`: one backup kind at a time per helper (a `chan struct{}` of one); `JobKeyMake`, `JobKeyWrap` and `JobStorageCheck` skip the queue.

- [ ] **Step 1: Write the failing tests** with a fake driver recording containers: `TestResticSecretsOnlyInFiles` (the container's env and command hold no password or secret key; two read-only mounts of a 0600 folder; the folder is gone after `Run`); `TestResticLimits` (NanoCPUs 1e9, Memory 512 MiB, BlkioWeight 100, AutoRemove); `TestBackupVolumesMountsOnlyThatService` (only the named volumes, read only); `TestBackupDatabaseStreamsDump` (the dump command's stdout is restic's stdin; no file written); `TestKeyMakeReturnsWrapsOnly` (each wrap opens with its recipient's key; nothing in `Dir` contains the key bytes); `TestOneBackupAtATime` (a second `JobBackup` waits until the first ends).
- [ ] **Step 2: Write the integration test** `TestBackupAndRestoreAgainstMinIO` (skipped without Docker): a MinIO testcontainer, a volume with two files, a PostgreSQL container with one table; `JobStorageCheck` inits; `JobBackup` all parts; `restic snapshots --json` lists three snapshots with the tags.
- [ ] **Step 3: Run** `go test ./internal/agent/ -run 'Restic|Backup|KeyMake|OneBackup'`. Expected: FAIL.
- [ ] **Step 4: Implement**, pin `ResticImage` (look up the release and its digest on Docker Hub), add a `renovate.json` rule for it.
- [ ] **Step 5: Run** the unit tests and, with Docker running, `go test ./internal/agent/ -run AgainstMinIO`. Expected: PASS.
- [ ] **Step 6: Commit** `feat(agent): back up with restic in a pinned container`.

### Task 5: Storages and the key, on the control server

**Files:**
- Create: `internal/backups/jobs.go`, `internal/backups/storages.go`, `internal/backups/keys.go`, tests beside them, `internal/api/backup_handlers.go`, `internal/api/backup_handlers_test.go`
- Modify: `internal/deploys/engine.go` (export the job call), `internal/api/router.go`, `cmd/brain/serve.go`

**Interfaces:**
- Consumes: the store (Task 1), proto (Task 4), `secrets.Box`.
- Produces:
  - In `internal/deploys`: `(e *Engine) RunJob(ctx, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)`; `HandleMessage` routes `TypeJobLog` to the job's `logs` when one is registered for its `JobID`.
  - In `internal/backups`: `type Jobs interface{ RunJob(ctx, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error) }`; `Deps{Pool; Box *secrets.Box; Jobs Jobs; Online func(server uuid.UUID) bool; Now func() time.Time; Notify Notifier}`; `RegisterActions(reg *actions.Registry, d *Deps)`.
  - Actions: `backup.storage.save` (admin; `{id?, name, endpoint, bucket, region, prefix, accessKeyId, secretKey?, limitGb?}`; the secret sealed with AAD `"backup-storage:"+id`), `backup.storage.test` (admin; makes the key first if the workspace has none, then `JobStorageCheck`; saves `UsedBytes`, `CheckedAt`, `CheckError`; the first passing storage makes the default policy and attaches it to every service), `backup.storage.delete` (admin; refused while a policy uses it; never touches the bucket).
  - `EnsureKey(ctx, ws) error`: `JobKeyMake` on one online helper of the workspace with every known helper public key; stores the wraps. `ShareKey(ctx) error`: for each server with a backup public key and no wrap, `JobKeyWrap` on an online helper that has one; run from the scheduler tick (Task 7).
  - `WrappedFor(ctx, ws, server) ([]byte, error)`; `ErrNoWrap` with the message "Waiting for another server to share the backup key."
  - API: `GET/POST /api/v1/workspaces/{ws}/backups/storages`, `POST .../storages/{id}/test`, `DELETE .../storages/{id}`, `GET .../backups/key` (state: made, servers holding it, servers waiting).

- [ ] **Step 1: Write the failing tests:** `TestStorageTestMakesKeyThenChecks` (fake `Jobs`: `keyMake` before `storageCheck`; wraps saved per server); `TestFirstPassingStorageMakesDefaultPolicy` (name "Daily", at "03:00", keep 7, 4, 6, attached to existing services); `TestControlServerNeverSeesKey` (the fake helper's key bytes appear in no table, no log line and no job sent, only inside wraps); `TestNewServerWaitsThenGetsWrap` (Review Focus 4); `TestStorageSecretNotReturned`; `TestViewerCannotSaveStorage`.
- [ ] **Step 2: Run** `go test ./internal/backups/ ./internal/api/ -run 'Storage|Key|Wrap'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same and `go test ./internal/deploys/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): storages, the key, and sharing it with new servers`.

### Task 6: Policies and what each service backs up

**Files:**
- Create: `internal/backups/policies.go`, `internal/backups/policies_test.go`
- Modify: `internal/backups/store.go`, `internal/api/backup_handlers.go`, service creation in `internal/services` (attach the default policy)

**Interfaces:**
- Produces: actions `backup.policy.save` (admin; validates `every`, `at`, keep numbers 0 to 1000 with at least one above 0, one or more storages that passed a test), `backup.policy.delete` (admin; its services move to the default policy; the default can't be deleted), `backup.attach` (admin; `{serviceId, policyId | null, parts}`; parts limited to what the service has: `database` only for databases, `volumes` only when it has volumes, `settings` always). New services get the default policy with every part they have.
- API: `GET/POST .../backups/policies`, `DELETE .../backups/policies/{id}`, `PUT .../services/{id}/backup`.

- [ ] **Step 1: Write the failing tests:** `TestNewServiceGetsDefaultPolicy`; `TestNoDefaultUntilAStorage` (a new service with no storage stays unattached); `TestPartsLimitedToWhatServiceHas`; `TestDeletingPolicyMovesServicesToDefault`; `TestPolicyNeedsTestedStorage`.
- [ ] **Step 2: Run** `go test ./internal/backups/ -run Polic`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): policies, attached to services`.

### Task 7: The scheduler, runs, retention and coverage

**Files:**
- Create: `internal/backups/scheduler.go`, `internal/backups/coverage.go`, tests beside them
- Modify: `internal/api/backup_handlers.go`, `cmd/brain/serve.go` (start the loop)

**Interfaces:**
- Produces:
  - `(s *Scheduler) Tick(ctx) error`, run every minute by `Run(ctx)`: queues due runs (one per service, storage and part, at the policy time plus a stable random delay up to 10 minutes from the service ID); for each server with no running backup and online, starts its oldest queued run; marks runs queued over 2 hours "skipped: the server was busy"; calls `ShareKey`; once a week per storage queues a prune on one online helper.
  - A run's job: `Wrapped` from `WrappedFor` (or the run fails with `ErrNoWrap`'s message), the storage's repo, the parts, the volumes (`deploys.VolumeName` of each volume in the service's settings, database services excluded), `Settings` (the service's settings with its variables resolved as the deploy does for `DesiredService.Env`), tags, and `Keep` from the policy.
  - Action `backup.run` (developer; "Back up now"; queues every part to every storage of the policy; when runs are already queued or running for it, returns `{alreadyQueued: true}`).
  - Action `backup.keep` (admin; `{runId, keep bool}`; tags or untags `keep` with a `JobBackupForget`-free tag job, recorded on the run).
  - `Coverage(ctx, q, ws, actor) ([]ServiceCoverage, error)`; `ServiceCoverage{ServiceID uuid.UUID; Name, Project, Env string; State string /* covered|one-place|late|failing|none */; Parts []PartCoverage}`; `PartCoverage{Part string; LastAt *time.Time; Held, Wanted int}`. The rules are the design's 6.2.
  - API: `POST .../services/{id}/backup/run`, `GET .../backups/coverage`, `GET .../backups/runs?service=&status=&limit=`, `POST .../backups/runs/{id}/keep`.
  - Events to `Notify` (Task 9): `Failing(service)`, `Late(service)`, `Recovered(service)`, `StorageNearlyFull(storage)`.

- [ ] **Step 1: Write the failing tests** (fake clock, fake `Jobs`): `TestDailyPolicyQueuesOnceAtItsTime`; `TestOneRunAtATimePerServer`; `TestQueuedOverTwoHoursIsSkipped` and `TestReturningServerRunsOnlyFreshRuns` (Review Focus 2); `TestBackUpNowWhileQueued` (Review Focus 3); `TestOneStorageFailsShowsOnePlace` (two storages, one job fails with restic's message: that run's reason is the message, the other succeeds, coverage `one-place`, one `Failing` event; Review Focus 1); `TestLateAfter26Hours`; `TestHourlyLateAfterThreeFailures`; `TestKeepTagsAndRetentionKeepsTag` (the forget arguments include `--keep-tag keep`); `TestStorage95PercentEvent`; `TestRunWithoutWrapFailsWithWaitingMessage`; `TestUndoPointsForgottenAfter7Days`; `TestSQLiteHintRecorded`.
- [ ] **Step 2: Run** `go test ./internal/backups/ -run 'Polic|Queue|Run|Late|Storage95|Keep|Back'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/backups/ ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): scheduled runs, retention and coverage`.

### Task 8: Notifications: email and Telegram

**Files:**
- Create: `internal/notify/channels.go`, `internal/notify/smtp.go`, `internal/notify/telegram.go`, `internal/notify/outbox.go`, `internal/notify/backups.go`, tests beside them, `internal/api/notify_handlers.go`
- Modify: `internal/api/router.go`, `cmd/brain/serve.go`

**Interfaces:**
- Produces:
  - `Channel{ID uuid.UUID; WorkspaceID *uuid.UUID /* nil: the installation's */; Kind /* email|telegram */, Name string; Config map[string]string /* host, port, tls (starttls|tls|none), username, from, to | chatId */; SecretSealed []byte; On bool; FailsInARow int; LastError string}`.
  - `Message{Subject, What, Matters, Todo, Detail, Link string}` (the four fields of the style guide, plus a link).
  - `type Sender interface{ Send(ctx, c Channel, secret string, m Message) error }`; `SMTP{Dial func(...)}`, `Telegram{BaseURL string; Client *http.Client}` (BaseURL defaults to `https://api.telegram.org`).
  - Actions: `notify.channel.save` (admin; a saved channel is off), `notify.channel.test` (admin; sends "Test from Stackstead"; on success turns it on), `notify.channel.delete` (admin); instance-level versions with `InstanceLevel: true` for the installation's channel.
  - `Outbox`: `Enqueue(ctx, q, ws *uuid.UUID, m Message)`, a loop every 30 seconds sending to every channel that is on, retrying with backoff; 3 failures in a row marks the channel "not delivering".
  - `Backups` (implements the scheduler's `Notifier`): uses `notification_state` so a failing service sends once, then at most once a day, and one "working again" on `Recovered`; it also writes the Activity entry and the attention item whether or not a channel is on.
  - API: `GET/POST .../notifications/channels`, `POST .../channels/{id}/test`, `DELETE .../channels/{id}`, and the same under `/api/v1/instance/notifications/channels`.

- [ ] **Step 1: Write the failing tests:** `TestTelegramSendsToChat` (httptest server: path `/bot<token>/sendMessage`, the chat ID and the four fields in the text); `TestSMTPSendsWithStartTLS` (a fake SMTP server in the test); `TestChannelOffUntilTestPasses`; `TestFailingOncePerDay` (fake clock: three failures in one day send one message; the next day one more; `Recovered` sends "working again"); `TestThreeFailuresNotDelivering`; `TestChannelSecretNeverReturned`; `TestMessagesHaveNoEmDash`. File the issue "The bell shows backup events" (`status: deferred`, Phase 5).
- [ ] **Step 2: Run** `go test ./internal/notify/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/notify/ ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(notify): email and Telegram, tested before use`.

### Task 9: The recovery kit

**Files:**
- Create: `internal/backups/kit.go`, `internal/backups/kit_test.go`
- Modify: `internal/api/backup_handlers.go`

**Interfaces:**
- Consumes: `JobKeyWrap` (Task 4), `keywrap` (Task 2).
- Produces: action `backup.key.show` (owner only; `{publicKey: base64 of 65 bytes}`; runs `JobKeyWrap` on an online helper holding a wrap, `WrapTo` the browser's key; returns `{wrapped, kit}` where `kit` is the kit text without the key: the storages' repository URLs, the workspace ID, and the restic commands to list, restore files, dump the database and read `settings.json`, with `<YOUR KEY>` where the key goes); Activity "Showed the backup recovery key". Plus `kitText(storages []Storage, ws uuid.UUID) string`.

- [ ] **Step 1: Write the failing tests:** `TestShowKeyOwnerOnly` (admin refused); `TestShowKeyLogsActivity`; `TestShowKeyRelaysOnlyWrapped` (the response and the job hold no key bytes; the fake helper's wrap opens with the test's private key); `TestKitTextHasCommandsNotSecrets` (no access key secret; contains `restic -r s3:` and `restic dump`).
- [ ] **Step 2: Run** `go test ./internal/backups/ -run 'ShowKey|Kit'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): the recovery kit, opened only in the browser`.

### Task 10: Restoring on the helper

**Files:**
- Modify: `internal/agent/backup.go`, `internal/agent/backup_test.go`, `internal/agent/backup_integration_test.go`

**Interfaces:**
- Produces, `JobBackupRestore` with `Into`:
  - Before anything, free disk on the Docker data root must be at least the snapshot size (`restic stats <id> --json`) times 1.2, or the job fails with "Not enough room: <server> needs <X> GB free, has <Y> GB."
  - Volumes: for each `stored -> new`, create the new volume, mount it read-write at `/data/<stored>`, `restic restore <id> --target / --include /data/<stored>`.
  - PostgreSQL: `restic dump <id> database.dump` piped into `ExecIn` of the target database container: `pg_restore -U app -d app --clean --if-exists --no-owner --no-acl --exit-on-error`; then `Tables` from `select relname, n_live_tup from pg_stat_user_tables` after `analyze`.
  - Redis: the target's data volume gets `dump.rdb` from `restic dump` before its container starts (the brain sends the job before the copy's first start); `Tables` is `[{Name: "keys", N: dbsize}]` after start, from a second call with `Into.Database` only.
  - Settings: `JobBackupRestore` with `Into == nil` and `Parts == ["settings"]` returns `restic dump <id> settings.json` in `BackupResult.Settings`; the helper applies nothing.

- [ ] **Step 1: Write the failing tests:** `TestRestoreRefusesWithoutRoom` (the message has both numbers); `TestRestoreVolumesIntoNewVolumes` (the live volume is never mounted); `TestRestorePostgresPipesDump`; extend the MinIO test: `TestRestoreRoundTrip` (restore into new volumes and a new PostgreSQL container; files and the table's rows match).
- [ ] **Step 2: Run** `go test ./internal/agent/ -run Restore`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same, and the MinIO test with Docker. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): restore a point into new volumes and a database copy`.

### Task 11: Test copies

**Files:**
- Create: `internal/backups/restore.go`, `internal/backups/restore_test.go`
- Modify: `internal/deploys/desired.go` (test copies in the desired state), `internal/domains/domains.go` (`Routes`: basic auth for test copies), `internal/api/backup_handlers.go`

**Interfaces:**
- Produces:
  - `Restore{ID, WorkspaceID, ServiceID uuid.UUID; RunIDs []uuid.UUID; StorageID uuid.UUID; Parts []string; State /* preparing|checking|ready|applying|applied|discarded|failed */; Copies map[uuid.UUID]uuid.UUID /* live service -> copy */; Checks []Check; Address, Username string; PasswordHash string; Error string; CreatedAt time.Time}`; `Check{Name string; OK bool; Detail string}`.
  - Action `backup.restore.start` (developer; `{serviceId, at (a run's snapshot time), storageId, parts, withDatabases []uuid.UUID}`; for an app, `withDatabases` defaults to its `database_links`). It makes one copy service per restored service (`restore_of` set, name `<name>-restore-<6 lowercase letters>`, settings copied, volume names suffixed `-r<6 letters>`), runs `JobBackupRestore` per copy on the service's server, deploys the copies, runs the checks, and moves to `ready`. A password of 20 random characters is returned once in the action's output and stored only as a bcrypt hash.
  - In `deploys` desired state: copies of one restore share a network `ss-net-restore-<restore id 12>` and nothing else; each copy carries the live service's network aliases on that network, so an app's copy reaches the database copy by the live address; copies have no release command and no `Schedule`; the database copy keeps the live database's password.
  - In `domains.Routes`: a test copy's temporary address (`Temporary`) gets `BasicAuth{Username: "restore", PasswordHash}`.
  - Checks: "Starts and passes its health check" (from the copy's status), and per database "Restored without errors" with the table counts, or "Has its keys" for Redis.
  - Action `backup.restore.discard` (developer); the scheduler tick removes copies in `ready` older than 24 hours with an Activity note.
  - API: `POST .../backups/restores`, `GET .../backups/restores/{id}`, `POST .../restores/{id}/discard`.

- [ ] **Step 1: Write the failing tests:** `TestAppCopyReachesDatabaseCopyOnly` (desired state: the copies' network is the restore network, the app copy's env is unchanged, the db copy carries the live alias, no live network attached; Review Focus 5); `TestCopyRunsNoReleaseOrSchedule`; `TestCopyHiddenEverywhere` (services list, project counts, search, coverage, default policy); `TestCopyAddressHasBasicAuth`; `TestPasswordReturnedOnce`; `TestUntouchedCopyRemovedAfter24h`; `TestRestoreRefusedForViewer`.
- [ ] **Step 2: Run** `go test ./internal/backups/ ./internal/deploys/ ./internal/domains/ -run 'Copy|Restore'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/backups/ ./internal/deploys/ ./internal/domains/ ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): restore into a test copy that cannot touch live data`.

### Task 12: Apply, undo and replace directly

**Files:**
- Modify: `internal/backups/restore.go`, `internal/backups/restore_test.go`, `internal/api/backup_handlers.go`

**Interfaces:**
- Produces:
  - Action `backup.restore.apply` (admin, `RiskHigh`; from `ready`): an undo point of the live services' chosen parts (`Trigger: "undo"`, tag `undo`, kept 7 days); then each live service's settings take the copy's volume names, deployed through the normal deploy action; the database copy's data replaces the live one by the same volume switch; shared volumes switch for every service that uses them (listed in the restore's preview: `GET .../restores/{id}` returns `alsoAffected []serviceName`); settings, when chosen, become staged changes (from the settings part read through the brain's `restic dump` job); the copies are removed; replaced volumes are labelled `stackstead.replaced-at` and removed by `JobVolumeRemove` after 7 days (scheduler tick).
  - Action `backup.restore.replace` (admin, `RiskHigh`; `{serviceId, at, storageId, parts, confirmName}`; `confirmName` must equal the service's name): undo point, stop, restore into the live volumes and database, start.
  - Action `backup.undo` (admin; puts the replaced volumes back while they exist).

- [ ] **Step 1: Write the failing tests:** `TestApplyTakesUndoFirst` (a failing undo run stops the apply, nothing live changes); `TestApplySwitchesVolumesByDeploy`; `TestApplySharedVolumeListsAllServices`; `TestSettingsComeBackStaged`; `TestReplaceNeedsTypedName`; `TestReplacedVolumesRemovedAfter7Days`; `TestUndoPutsVolumesBack`.
- [ ] **Step 2: Run** `go test ./internal/backups/ -run 'Apply|Replace|Undo|Settings'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/backups/ ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): apply a restore with an undo, or replace directly`.

### Task 13: The platform's own backup

**Files:**
- Create: `internal/backups/platform.go`, `internal/backups/platform_test.go`
- Modify: `internal/install/install-control.sh` (pull the pinned restic image), `cmd/brain/serve.go`, `internal/api/backup_handlers.go` (instance routes)

**Interfaces:**
- Produces:
  - Instance actions (`InstanceLevel: true`): `platform.backup.storage.save`, `platform.backup.storage.test`, `platform.backup.kit` (returns the platform key, the master key file's contents, and the steps; Activity logged).
  - `Platform{Pool; Box; DataDir string; Run func(ctx, args []string, stdin io.Reader, files map[string][]byte) (string, error) /* docker run of ResticImage */; Dump func(ctx) (io.ReadCloser, error) /* pg_dump of the control database */}`; `(p *Platform) Tick(ctx)`: hourly, `pg_dump --format=custom` into `restic backup --stdin --stdin-filename stackstead.dump --tag platform`, then the sealed secrets folder as files, then `forget --keep-hourly 48 --keep-daily 30`. The platform key is 32 random bytes sealed with the master key (`instance_backup.key_sealed`, AAD `"platform-backup"`).
  - Coverage gains the platform row for instance admins (`ServiceCoverage` with `ServiceID` zero and `Name` "Stackstead itself"); failures notify the installation's channels.
  - API: `/api/v1/instance/backup/storage` (GET, POST), `/test`, `/kit`.

- [ ] **Step 1: Write the failing tests:** `TestPlatformBackupHourly` (fake clock and runner: once per hour, the retention arguments); `TestPlatformKeySealed` (the stored value opens only with the box and AAD); `TestPlatformRowOnlyForInstanceAdmins`; `TestPlatformFailureNotifiesInstance`; extend `internal/install/control_script_test.go`: the script pulls the pinned image.
- [ ] **Step 2: Run** `go test ./internal/backups/ ./internal/install/ -run Platform`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(backups): the control server backs itself up every hour`.

### Task 14: The Backups area

**Files:**
- Create: `web/src/api/backups.ts`, `web/src/routes/backups/BackupsPage.tsx`, `CoverageSection.tsx`, `RunsSection.tsx`, `PoliciesSection.tsx`, `StorageSection.tsx`, `KeySection.tsx`, `web/src/routes/backups/backups.test.tsx`
- Modify: `web/src/shell/nav.ts` (AREAS, `WsPath`), `web/src/shell/things.ts` (a `backups` thing with sections coverage, runs, policies, storage, key), `web/src/router.tsx`

**Interfaces:**
- Consumes: the API of Tasks 5 to 9 and 13.
- Produces: `/w/$ws/backups/$section`; Backups in the Infrastructure group after Servers, icon `shield-check`, as `redesign/v3/shell.js` places it; query options `coverageQuery(ws)`, `runsQuery(ws, filter)`, `policiesQuery(ws)`, `storagesQuery(ws)`, `keyQuery(ws)`.
- Pages follow the drawings, showing only what exists: no "Any moment, last 7 days" (#249), no "Restore tests" (#248), no "Changing the key" action (#251). The key section's "Show recovery key" uses `web/src/lib/keywrap.ts`, shows the key and kit once, offers "Download kit" as a text file, and never caches the key in TanStack Query.

- [ ] **Step 1: Write the failing tests:** `coverage shows one place only and late with plain reasons`; `a storage over 80% of its limit shows a warning`; `a viewer sees coverage but no Back up now or Add storage`; `add storage stays unusable until its test passes`; `show recovery key is only for owners and the key is not kept after closing` (the query cache has no key after close); `no restore tests section in the menu`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/routes/backups`. Expected: FAIL.
- [ ] **Step 3: Implement** the pages from the drawings with `kit.tsx` parts.
- [ ] **Step 4: Run** `cd web && npm test -- --testTimeout=30000 && npm run typecheck && npm run check`. Expected: PASS.
- [ ] **Step 5: Look** in the browser beside `redesign/shots/v3-backups*.png`; screenshot to the issue.
- [ ] **Step 6: Commit** `feat(web): the Backups area`.

### Task 15: Backups on a service and a project, the restore page, Home

**Files:**
- Create: `web/src/routes/services/BackupsSection.tsx`, `web/src/routes/projects/BackupsSection.tsx`, `web/src/routes/backups/RestorePage.tsx`, tests beside them
- Modify: `web/src/shell/things.ts` (service and project `backups` sections), `web/src/router.tsx` (`/w/$ws/backups/restores/$id`), `web/src/routes/HomePage.tsx`, `web/src/routes/home/attention.ts`

**Interfaces:**
- Produces:
  - Service, Backups: what a backup holds (parts with switches for admins), restore points from runs (with "Keep for good" for admins), "Back up now" (developers), "Restore" opening the restore page's choose step; the SQLite warning when a volume holds a `.db` or `.sqlite` file (`backup_runs.sqlite`, from `BackupResult.SQLite`, surfaced as `sqliteHint` on the service's coverage).
  - Project, Backups: coverage of its services and the policy new services start with.
  - Restore page: a stepper (Choose, Prepare, Check, Apply), the copy's address and the password shown once, the checks, `alsoAffected`, Apply (admins), Discard, and "Replace the live service directly" behind a high-risk dialog asking for the service's name.
  - Home: backup problems join `attention()` (failing, late, one place, storage nearly full) and a "Backups" number ("N of M covered") joins the numbers row.

- [ ] **Step 1: Write the failing tests:** `service backups lists points and keeps one for good`; `restore shows the password once`; `replace directly needs the typed name`; `apply lists the other services a shared volume affects`; `home counts a failing backup as needing attention`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/routes/services src/routes/projects src/routes/backups src/routes/home`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full web suite, typecheck and check. Expected: PASS.
- [ ] **Step 5: Look** beside `v3-service-backups.png` and `v3-project-backups.png`; screenshot to the issue.
- [ ] **Step 6: Commit** `feat(web): backups on services and projects, and the restore page`.

### Task 16: Settings, Notifications and This installation

**Files:**
- Create: `web/src/routes/settings/NotificationsSection.tsx`, `web/src/routes/settings/PlatformBackup.tsx`, tests beside them
- Modify: `web/src/shell/things.ts` (settings `notifications`, `minRole: 'admin'`, in the Workspace group), `web/src/routes/settings/SettingsPage.tsx`, the installation section

**Interfaces:**
- Produces: channel list with state ("On", "Off until a test arrives", "Not delivering: <last error>"), add email or Telegram, Send test, Delete; This installation gains the platform storage, its last run, the installation's channel and "Get the platform recovery kit".

- [ ] **Step 1: Write the failing tests:** `a new channel is off until its test succeeds`; `a failing test shows the reason`; `developers do not see Notifications`; `the platform kit is for instance admins only`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/routes/settings`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full web suite, typecheck and check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): notification channels and the platform's backup`.

### Task 17: Docs and the acceptance run

**Files:**
- Modify: `CHANGELOG.md`, `docs/site` (a Backups guide: storages, policies, restore, the recovery kit, what "in one place only" means; a Notifications guide), `AGENTS.md` only if a convention changed

- [ ] **Step 1: Write the guides** in plain words, no em dashes; run the repository's doc checks (`go run ./tools/task check` or what AGENTS.md names).
- [ ] **Step 2: The acceptance run** (the design's section 13) on the test server or a local server, with two buckets the owner creates and pastes keys for. Claude never enters the keys. Record each step's result in the Phase 4 milestone's tracking issue.
- [ ] **Step 3: Run** `go test ./...` (with Docker) and the full web suite. Expected: PASS.
- [ ] **Step 4: Commit** `docs: backups and notifications guides; Phase 4 changelog`.
