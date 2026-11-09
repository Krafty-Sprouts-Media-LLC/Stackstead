# Phase 3: Build from Git Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stackstead builds an app's images from its GitHub repository on the app's own server and deploys them on every push, live in about 2 minutes for a code change, only after the commit's GitHub checks pass.

**Architecture:**
- **The control server (brain)** owns the GitHub App, webhooks, the pipeline (which services a push affects, the order of steps, waiting for checks) and what goes back to GitHub. It drives each server's helper over the existing mutually authenticated connection, as in Phase 2.
- **The helper** runs a dedicated BuildKit builder container that holds the build limits, clones with a token it is handed, builds, streams build output, takes and restores database snapshots, and copies images to and from other servers through the brain.
- **The deploy engine** (Phase 2, with the #132 to #136 fixes) gains steps before the release step: clone, build, wait for checks, snapshot. Everything after the release step is unchanged.
- **Every change goes through the action layer.**

**Tech Stack:**
- Go 1.27; PostgreSQL 18 (pgx v5, goose, next migration `00016`);
- new: `github.com/moby/buildkit/client` (talks to the builder container), `github.com/go-git/go-git/v5` (shallow clone, no `git` needed on servers), `github.com/golang-jwt/jwt/v5` (GitHub App JWT), `github.com/klauspost/compress/zstd` (image copy);
- `moby/buildkit` image and Railpack, each pinned to an exact version and kept current by Renovate (like Caddy);
- the dashboard: React 19, TanStack, shadcn/ui on Base UI (decision 0007).

**Spec:** `docs/superpowers/specs/2026-11-09-phase-3-build-from-git-design.md` ("the design"), with the Phase 2 design and the platform design behind it. The questions, answers and reference evidence are in `docs/notes/phase-3-brainstorm.md`. Executors read the design; it wins over this plan where they differ.

## Global Constraints

Phase 1 and Phase 2 Global Constraints still apply (one write path through `actions.Registry.Execute`; workspace and project scoping, "not found" across them; `message` and `detail`, no em dashes; source comments on every file and export; Conventional Commits; dependencies added `@latest`; secrets sealed with `secrets.Box`, never logged or returned, masked in logs; the glossary binds UI copy).

**Commit every task; push only in batches or when the owner asks** (AGENTS.md). **One GitHub issue per task** (type label, `status:` label, milestone "Phase 3"); close it with the commit. Before any task touches GitHub, studying the matching reference code is already done (design section 15); do not re-derive it, follow the design.

- **GitHub App permissions, exactly:** contents read, metadata read, statuses read, checks write, deployments write. **Events, exactly:** `push`, `check_suite`, `check_run`, `installation`, `installation_repositories`. Nothing else. No pull request permission, no comments.
- **Tokens never in addresses:** installation tokens go in an `Authorization` header (go-git `http.BasicAuth{Username: "x-access-token", Password: token}`, which sends a header), never in a clone URL, `.git/config`, a log line or an error.
- **Build limit defaults** (design 6.2), from the server's reported CPU count, memory and disk:

  | Limit | Default | 16 vCPU / 32 GB / 320 GB | 2 vCPU / 4 GB / 40 GB |
  |---|---|---|---|
  | CPU | half the CPUs (at least 1), low priority (`cpu-shares` 256, `blkio-weight` 100) | 8 | 1 |
  | Memory | 40% of memory, at most 12 GiB; swap equal to memory | 12 GiB | 1.6 GiB |
  | Build slots | one per 4 GiB of build memory, between 1 and 4 | 3 | 1 |
  | Build cache | 10% of the disk, at most 40 GiB | 32 GiB | 4 GiB |

- **Cache rules:** BuildKit GC `maxUsedSpace` = cache cap, `minFreeSpace` = 20%, `keepDuration` 14 days; on Docker 27 and older the helper also prunes by age nightly at 04:00 server time. A build refuses to start below 2 GiB free (or 10% of the disk, whichever is smaller). Never `prune --all`; never prune while a build runs.
- **Timings:**

  | Setting | Value |
  |---|---|
  | Setup state lifetime | 10 min, single use, stored as SHA-256 |
  | Installation token reuse | until 60 s before GitHub's `expires_at` |
  | Webhook body cap | 25 MiB |
  | "No checks" grace | 30 s |
  | Waiting for checks, at most | 30 min |
  | Snapshot skipped above | 10 GiB (`pg_database_size`), with continue or cancel |
  | Snapshots kept | last 3 per database |
  | Images protected per service | last 5 |
  | Build log cap | 1 MiB per step (head and tail kept) |

- **Image tags** on servers and in an optional registry: `stackstead/<serviceShort>:<envShort>-<sha7>-d<deploymentShort>`, never reused, never `:latest`. Identity is the **digest**, recorded on the deployment.
- **Pipeline step keys** (used by the brain, the API and the screen), in order: `queued`, `clone`, `build`, `build:<serviceID>`, `checks`, `checks:<name>`, `snapshot`, `snapshot:<databaseID>`, `release`, `start`, `start:<serviceID>`, `switch`, `stop`.
- **Snapshots** live in `/var/lib/stackstead/snapshots/<databaseID>/<deploymentID>.dump` (custom format), written as `.partial` and renamed, with `<deploymentID>.json` beside it (`{size, sha256, pgVersion, commit, takenAt}`), mode 0600, root-owned.
- **The pipeline screen** follows `demo/pipeline-v2.html` (design 11).

## Review Focus

1. **A push that is not an ordinary push:** a branch deleted (`deleted: true`), a force push whose `before` is not an ancestor, a tag push, or a push of 300+ files (GitHub's compare API stops listing). Expect: a delete or tag push deploys nothing and the trigger log says why; a force push or a too-long compare treats every watch path as changed. (Tests in Task 9.)
2. **A webhook while the brain is restarting or busy:** GitHub retries; a redelivery of a delivery that never queued a deployment must queue one, and one that did must not queue a second. (Tests in Task 2.)
3. **A build runs out of memory:** the builder holds all builds, so one out-of-memory kill can fail the others. Expect each affected deploy to fail at its build step with "The build ran out of memory (12 GB for builds on edge-01). Raise build memory in the server's settings, or build fewer images at once." and a link to the setting; the running version stays. (Tests in Task 7.)
4. **The disk fills during a snapshot or a build:** the partial snapshot is removed, earlier snapshots are kept, and the deploy offers retry, go on without it, or cancel. A build that hits the disk says so plainly. (Tests in Tasks 7 and 12.)
5. **GitHub access goes away mid-flight:** the app is uninstalled, a repository is removed from the installation, or a token expires during a long build. Expect affected services to show "GitHub access was removed" and stop deploying on push; a deploy in flight fails at its current step with that reason, never a 500 or a half-switch. (Tests in Tasks 2 and 9.)

---

## File Structure

```
internal/db/migrations/
  00016_github.sql            github_apps, github_setup_states, github_installations, github_repositories, github_deliveries
  00017_build_from_git.sql    services.source, environments.git_branch, servers.build_limits, deployment_steps,
                              deployments.(commit_sha, source, image_digests, wait_checks), snapshots
internal/github/              the GitHub App: manifest and setup, tokens, thin REST client, webhooks, checks, reporting
  app.go  tokens.go  client.go  webhook.go  checks.go  report.go
internal/services/source.go   a service's two sources, switching, validation
internal/servers/builds.go    build limit defaults and the server setting
internal/deploys/
  git.go                      push -> affected services (branch, watch paths), dedupe, replace queued
  pipeline.go                 the steps before the release step: clone, build, checks, snapshot
  steps.go                    deployment_steps: state, timing, per-step logs (masked, capped)
  images.go                   digests, protection of the last 5, copy or rebuild for rollback and promote
internal/databases/snapshots.go  snapshot records, restore action
proto/build.go                build, snapshot, restore, image copy jobs; job log lines
internal/agent/
  builder.go                  the BuildKit builder container, limits, GC config, free-space check, nightly prune
  build.go                    clone (go-git) and build (BuildKit client), progress lines, out-of-memory detection
  snapshot.go                 pg_dump / pg_restore through the database container
  imagecopy.go                export and import by digest, only missing blobs, zstd
internal/api/
  github_handlers.go          setup callbacks, webhook endpoint, installations
  build_handlers.go           source, branch, build limits, cache, step logs (SSE), retry, cancel, skip checks, restore
web/src/routes/settings/GitHub.tsx            Connect GitHub (instance admin), installations (workspace admins)
web/src/routes/services/settings/Source.tsx   registry or Git, repository, Dockerfile, folder, watch paths, build args, wait for checks
web/src/routes/servers/Builds.tsx             build limits, cache, builds running now
web/src/routes/deployments/                   the pipeline screen (timeline, log panel, banners)
docs/site/src/content/docs/build-from-git.md  guide
```

---

## Part A: GitHub

### Task 1: The GitHub App: manifest setup and installations

**Files:**
- Create: `internal/db/migrations/00016_github.sql`, `internal/github/{app,tokens,client}.go`, `internal/api/github_handlers.go`, plus tests

**Interfaces:**
- **Produces:**
  - Table `github_apps` (instance-wide, at most one row): `id, app_id bigint, slug, client_id, owner_login, base_url, private_key bytea, webhook_secret bytea, client_secret bytea, created_at`; secrets sealed with AAD `"github_apps:<id>"`.
  - Table `github_installations`: `id uuid, workspace_id, installation_id bigint unique, account_login, account_type, suspended_at, removed_at, created_at`; table `github_repositories`: `installation_id, repo_id bigint, full_name, default_branch, private bool`.
  - `github.ManifestFor(publicURL, ownerLogin string) Manifest` (permissions and events exactly as Global Constraints; `redirect_url` = `<public>/api/v1/github/manifest`, `setup_url` = `<public>/api/v1/github/installed`, `hook_attributes.url` = `<public>/hooks/github`, `public: false`).
  - `github.StartSetup(ctx, q, userID uuid.UUID, purpose string) (state string, err error)` and `github.ConsumeState(ctx, q, state, userID, purpose) error` (single use, 10 min, stored hashed).
  - `github.App.Token(ctx, installationID int64) (string, error)` (JWT signed RS256, `iss` = app id, 60 s back-dated, 9 min; installation tokens cached until 60 s before `expires_at`).
  - `github.Client` with only: `ConvertManifest(code)`, `Installation(id)`, `InstallationRepos(id)`, `Compare(repo, base, head)`, `Contents(repo, ref, path)` (exists check), `CheckRuns(repo, sha)`, `CombinedStatus(repo, sha)`, `CreateCheckRun`, `UpdateCheckRun`, `CreateDeployment`, `CreateDeploymentStatus`. Base URL from `github_apps.base_url` (Enterprise).
  - Actions: `github.connect` (instance admin; returns the form to post to `<base>/settings/apps/new?state=` or `/organizations/<org>/settings/apps/new?state=`), `github.replace` (instance admin), `github.link_installation` (workspace owner or admin, from the setup callback), `github.unlink_installation`.
- Conversion refuses when a `github_apps` row exists ("This installation already has a GitHub App. Replace it from Settings if you need a new one.").
- The setup callback checks `installation_id` with `GET /app/installations/{id}` before saving.

- [ ] **Step 1: Write the failing tests** (fake GitHub with `httptest`):
  - `TestManifest_PermissionsAndEventsExactly`
  - `TestSetupState_SingleUseExpiresAndBoundToPerson` (wrong person, used twice, 11 min old: all refused)
  - `TestConvert_StoresKeysSealedAndRefusesSecondApp` (raw columns do not contain the PEM)
  - `TestInstalled_ChecksInstallationWithGitHubBeforeSaving` (an id GitHub does not know is refused)
  - `TestToken_CachedUntilAMinuteBeforeExpiry`
  - `TestClient_EnterpriseBaseURL`
- [ ] **Step 2:** Run `go test ./internal/github/ ./internal/api/ -run 'Manifest|SetupState|Convert|Installed|Token|Client' -v`. Expected: FAIL (package missing).
- [ ] **Step 3:** Implement. Routes: `POST /api/v1/admin/github/connect`, `GET /api/v1/github/manifest` (GitHub's redirect with `code` and `state`), `GET /api/v1/github/installed` (with `installation_id`, `setup_action`, `state`), `GET /api/v1/workspaces/{ws}/github/installations`.
- [ ] **Step 4:** Tests pass; `golangci-lint run ./...` clean.
- [ ] **Step 5:** Commit: `feat(github): one-click GitHub App setup and installations`.

### Task 2: Webhooks

**Files:**
- Create: `internal/github/webhook.go`, plus tests; Modify: `internal/db/migrations/00016_github.sql` (`github_deliveries(delivery_id text primary key, event, received_at, deployment_ids uuid[], outcome)`), `internal/api/github_handlers.go`

**Interfaces:**
- **Consumes:** Task 1.
- **Produces:**
  - `POST /hooks/github`: finds the app by `X-GitHub-Hook-Installation-Target-Id`, verifies `X-Hub-Signature-256` with `hmac.Equal` over the raw body (cap 25 MiB) **before** parsing; unknown events and repositories answer 200.
  - `github.Push{InstallationID int64; RepoID int64; FullName, Ref, Before, After, HeadMessage, Pusher string; Deleted, Forced bool}`
  - `github.Handler` interface: `OnPush(ctx, delivery string, p Push) (deploymentIDs []uuid.UUID, outcome string, err error)`; `OnCheck(ctx, repoID int64, sha string)` (a check suite or run changed); `OnRerequest(ctx, checkRunID int64)`.
  - Delivery claim: a delivery whose row has `deployment_ids` or an outcome is answered 200 without acting; a row with neither (we failed last time) is taken again.
  - `installation` (`deleted`, `suspend`, `unsuspend`, `new_permissions_accepted`) and `installation_repositories` keep Task 1's tables in step; removal marks services that use it (Task 5's `services.SourceAccessLost`).
- `[skip ci]` / `[skip deploy]` in `HeadMessage`: outcome "skipped: the commit asks not to deploy" in the trigger log.

- [ ] **Step 1: Write the failing tests:**
  - `TestWebhook_BadSignatureRefusedBeforeParsing` (a body that is not JSON with a bad signature answers 401, not 400)
  - `TestWebhook_RedeliveryNeverDeploysTwice`
  - `TestWebhook_RedeliveryAfterOurFailureIsTakenAgain` (Review Focus 2)
  - `TestWebhook_UnknownRepoAndEventAnswer200`
  - `TestWebhook_SkipDeployInMessage`
  - `TestWebhook_UninstallMarksServicesAccessLost` (Review Focus 5)
- [ ] **Step 2:** Run `go test ./internal/github/ -run Webhook -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(github): signed webhooks, delivery claims and installation events`.

### Task 3: What goes back to GitHub

**Files:**
- Create: `internal/github/report.go`, plus tests

**Interfaces:**
- **Consumes:** Task 1 `Client`.
- **Produces:** `github.Reporter`:
  - `Start(ctx, inst int64, repo, sha, serviceName, detailsURL string) (checkRunID int64, err error)` creates "Stackstead: <service>" as `queued`;
  - `Step(ctx, ..., checkRunID int64, title string)` sets `in_progress` with the pipeline's current step as the title;
  - `Finish(ctx, ..., checkRunID int64, ok bool, summary string)` sets `success` or `failure` with the reason and the deployment link;
  - `Deployed(ctx, inst, repo, sha, environment, liveURL string) error` creates a GitHub Deployment with `transient_environment: false`, `auto_inactive: true`, and a `success` status with `environment_url`.
- Always the deployed commit's sha, never a branch name. Reporting failures are logged and never fail a deploy.

- [ ] **Step 1: Write the failing tests:**
  - `TestReport_CheckRunOnTheDeployedCommitNotTheBranch`
  - `TestReport_FailureCarriesReasonAndLink`
  - `TestReport_DeploymentWithLiveURLAndOlderInactive`
  - `TestReport_GitHubDownNeverFailsTheDeploy`
- [ ] **Step 2:** Run `go test ./internal/github/ -run Report -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(github): a check per service and a deployment per environment`.

### Task 4: Waiting for the commit's checks

**Files:**
- Create: `internal/github/checks.go`, plus tests

**Interfaces:**
- **Consumes:** Task 1 `Client`, Task 2 `OnCheck` (wakes waiters early).
- **Produces:** `github.WaitChecks(ctx, c *Client, inst int64, repo, sha string, o WaitOptions) (Checks, error)`:
  - `WaitOptions{Grace, Max time.Duration; Ignore string /* our app slug */; Superseded func() bool; Wake <-chan struct{}; Poll time.Duration /* 15 s */}`
  - `Checks{State string /* passed, failed, none */; Items []Check}`, `Check{Name, Source /* check or status */, State, URL string; Took time.Duration}`
  - reads both check runs and the combined status; ignores our own app's check runs; `none` after `Grace` with nothing reported; returns `ErrSuperseded` when `Superseded()` turns true; `ErrChecksTimedOut` after `Max`.

- [ ] **Step 1: Write the failing tests:**
  - `TestChecks_ActionsCheckRunsAndOldStatusesBothCount`
  - `TestChecks_IgnoresOurOwnCheck`
  - `TestChecks_NoChecksPassesAfterGrace` (30 s, fake clock)
  - `TestChecks_FailedNamesAndLinksTheCheck`
  - `TestChecks_TimesOutAfter30Minutes`
  - `TestChecks_NewerPushDropsTheWait`
- [ ] **Step 2:** Run `go test ./internal/github/ -run Checks -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(github): wait for a commit's checks before going live`.

## Part B: Sources and build limits

### Task 5: A service's two sources, and the branch each environment follows

**Files:**
- Create: `internal/db/migrations/00017_build_from_git.sql` (this task adds `services.source jsonb not null default '{"active":"registry"}'`, `services.source_access_lost_at`, `environments.git_branch text not null default 'main'`), `internal/services/source.go`, plus tests
- Modify: `internal/api/ci_handlers.go`, `internal/registry/watch.go`, `internal/deploys/engine.go` (deployment records `source`)

**Interfaces:**
- **Produces:**
  - `services.Source{Active string /* registry, git */; Registry RegistrySource; Git GitSource}`;
  - `GitSource{InstallationID, RepoID int64; FullName, Dockerfile /* default "Dockerfile" */, Context /* default "." */ string; WatchPaths []string /* globs, empty = everything */; BuildArgs map[string]string; SecretBuildArgs []string /* names of the service's secret variables passed as BuildKit secrets */; WaitForChecks *bool /* nil = on when the repository has checks */}`;
  - actions `service.set_source {serviceId, git?, registry?}` (developer; staged like settings) and `service.switch_source {serviceId, to}` (developer): switching to `git` first checks the installation can read the repository and that the Dockerfile exists at the branch (`Client.Contents`); switching changes nothing that runs and turns the other source's automatic deploys off; Activity "Switched booking-api to build from Git (harbourpine/booking, main). Nothing changed yet: deploy to use it.";
  - action `environment.set_branch {environmentId, branch}` (admin);
  - `services.SourceAccessLost(ctx, q, installationID int64, repoID int64 /* 0 = all */) error`.
- **CI refusal:** a deploy token call for a Git-built service answers 409: "booking-api builds from Git, so it deploys on push. Remove the Stackstead deploy step from your workflow, or switch the service back to an image from a registry." The registry watcher skips Git-built services.
- Deployments get `source text` (`registry` or `git`) and `commit_sha text`.

- [ ] **Step 1: Write the failing tests:**
  - `TestSource_SwitchKeepsBothAndChangesNothingRunning` (no desired-state push, no job)
  - `TestSource_SwitchToGitChecksRepoAndDockerfile` (missing Dockerfile: "docker/Dockerfile.api was not found on main in harbourpine/booking.")
  - `TestSource_SwitchBackLosesNothing`
  - `TestCI_GitBuiltServiceRefusedWith409`
  - `TestWatch_SkipsGitBuiltServices`
  - `TestSource_AccessLostShowsOnService`
- [ ] **Step 2:** Run `go test ./internal/services/ ./internal/api/ ./internal/registry/ -run 'Source|CI_Git|Watch_Skips' -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: a service's registry and Git sources, side by side`.

### Task 6: Build limits per server

**Files:**
- Create: `internal/servers/builds.go`, plus tests; Modify: `00017_build_from_git.sql` (`servers.build_limits jsonb`, null = defaults), `internal/api/server_handlers.go`

**Interfaces:**
- **Produces:**
  - `servers.BuildLimits{CPU float64; MemoryBytes, CacheBytes int64; Slots int}`;
  - `servers.DefaultBuildLimits(cpus int, memBytes, diskBytes int64) BuildLimits` (Global Constraints table, exactly);
  - `servers.EffectiveBuildLimits(s Server) BuildLimits` (saved values over defaults; slots recomputed only when not saved);
  - action `server.set_build_limits {serverId, cpu?, memoryBytes?, slots?, cacheBytes?}` (admin; refuses memory below 1 GiB or above 80% of the server's, slots outside 1..8, cache below 1 GiB; Activity names old and new values) and `server.reset_build_limits`;
  - `GET /servers/{id}` gains `builds {limits, defaults, cacheUsedBytes, running []}`.

- [ ] **Step 1: Write the failing tests:**
  - `TestBuildDefaults_OwnersServer` (16, 32 GiB, 320 GiB → 8, 12 GiB, 3, 32 GiB)
  - `TestBuildDefaults_SmallServer` (2, 4 GiB, 40 GiB → 1, 1.6 GiB, 1, 4 GiB)
  - `TestBuildDefaults_HugeServerCaps` (64, 256 GiB, 4 TiB → 32, 12 GiB, 3, 40 GiB)
  - `TestSetBuildLimits_AdminOnlyAndBounds`
- [ ] **Step 2:** Run `go test ./internal/servers/ -run Build -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(servers): build limits from the server's size`.

## Part C: The helper builds

### Task 7: The builder container

**Files:**
- Create: `internal/agent/builder.go`, `proto/build.go`, plus tests; Modify: `renovate.json` and `tools/task/renovate_test.go` (pin `BuildkitImage`)

**Interfaces:**
- **Consumes:** Task 6 `BuildLimits` (sent as `proto.BuildLimits` in `Desired.Builds`).
- **Produces:**
  - `proto.BuildLimits{CPU float64; MemoryBytes, CacheBytes int64; Slots int}`; `Desired.Builds *BuildLimits` (nil = this server does not build);
  - `agent.BuildkitImage = "moby/buildkit:v<exact>"` (newest release at least 7 days old when the task is done);
  - `agent.Builder{Driver; Limits proto.BuildLimits}`: `Ensure(ctx) error` creates or recreates the container `stackstead-builder` (labels `stackstead.managed=true`, `stackstead.service=stackstead-builder`; `Memory` and `MemorySwap` = limit, `NanoCPUs` = CPU, `CPUShares` 256, `BlkioWeight` 100; privileged; volume `stackstead-buildkit` for its state) with `buildkitd.toml` from `builderConfig(limits) string` (GC: `maxUsedSpace`, `minFreeSpace = "20%"`, `keepDuration = "336h"`); a limit change recreates it only when no build runs, otherwise after the running ones finish;
  - `(*Builder) Client(ctx) (*client.Client, error)`; `(*Builder) Slot(ctx) (release func(), err error)` (a semaphore of `Slots`);
  - `(*Builder) FreeSpaceOK() error` ("edge-01 has 1.4 GB free; builds need at least 2 GB. Clear the build cache from the server's page, or free space.");
  - `(*Builder) PruneByAge(ctx)` nightly at 04:00 when Docker is 27 or older; never while a build runs.
  - `proto.JobClearCache` and action `server.clear_build_cache {serverId}` (admin; waits for running builds, never `--all` on images, Activity "Cleared the build cache on edge-01 (31 GB)"); the actual state reports `cacheUsedBytes`.
- The reconciler never touches `stackstead-builder` (like `stackstead-proxy`).

- [ ] **Step 1: Write the failing tests:**
  - `TestBuilderConfig_GCFromLimits` (unit)
  - `TestBuilder_RecreatedOnlyWhenIdle` (fake driver)
  - `TestBuilder_SlotsLimitConcurrency`
  - `TestBuilder_RefusesWhenDiskNearlyFull` (Review Focus 4)
  - `TestBuilder_OutOfMemoryMessageNamesTheSetting` (container OOMKilled during a build → each running build's error is the Review Focus 3 message)
  - `TestBuilder_ClearCacheWaitsForRunningBuilds`
  - `TestBuilder_RealContainerHasLimits` (Docker integration, `go run ./tools/task test-docker`)
- [ ] **Step 2:** Run `go test ./internal/agent/ -run Builder -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass (integration test in `test-docker`).
- [ ] **Step 5:** Commit: `feat(agent): a builder container that holds the build limits`.

### Task 8: Clone and build jobs, with per-step logs

**Files:**
- Create: `internal/agent/build.go`, `internal/deploys/steps.go`, plus tests; Modify: `proto/build.go`, `internal/agent/jobs.go`, `00017_build_from_git.sql` (`deployment_steps(deployment_id, key, state, started_at, run_at, finished_at, log text, message)`), `internal/api/build_handlers.go`

**Interfaces:**
- **Consumes:** Task 7 `Builder`.
- **Produces:**
  - `proto.JobBuild` (`Job.Build *BuildJob`): `BuildJob{RepoURL, Commit, Token, Dockerfile, Context, Tag string; Args map[string]string; Secrets map[string]string; Platform string; StepKey string}`;
  - `proto.TypeJobLog` (helper → brain): `JobLog{JobID, StepKey string; Lines []string; At time.Time}`;
  - `JobResult` gains `Digest string`;
  - the helper clones the one commit with go-git (depth 1, `BasicAuth{"x-access-token", Token}`), builds through the builder's client (Dockerfile frontend, `secret` mounts for `Secrets`, cache from BuildKit), streams progress lines (`#12 [app 4/4] RUN ...`) every 500 ms, tags `Tag`, returns the image digest, removes the checkout;
  - `deploys.Steps`: `Begin(ctx, dep, key)`, `Running(ctx, dep, key)` (separates waiting from running), `Append(ctx, dep, key, lines)` (masked with `variables.MaskerFor`, capped at 1 MiB per step keeping head and tail), `Finish(ctx, dep, key, state, message)`; `List(ctx, dep) []Step`;
  - `GET /api/v1/workspaces/{ws}/deployments/{id}/steps` and `GET .../steps/{key}/log?follow=true` (SSE; replays stored lines, then live).
- Token, secrets and the repository address never appear in a log line, a `JobResult`, an error or `.git/config`.

- [ ] **Step 1: Write the failing tests:**
  - `TestClone_TokenNeverInURLOrConfigOrLogs` (local Git server over HTTP that requires the header)
  - `TestBuild_SecretBuildArgsNotInImageHistory` (Docker integration)
  - `TestBuild_ReturnsDigestAndStreamsLines`
  - `TestSteps_WaitingSeparateFromRunning`
  - `TestSteps_LogMaskedAndCappedHeadAndTail`
  - `TestStepLog_SSEReplaysThenFollows`
- [ ] **Step 2:** Run `go test ./internal/agent/ ./internal/deploys/ ./internal/api/ -run 'Clone|Build_|Steps|StepLog' -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: clone and build jobs with per-step logs`.

## Part D: From push to live

### Task 9: Push to pipeline

**Files:**
- Create: `internal/deploys/{git,pipeline}.go`, plus tests; Modify: `internal/deploys/engine.go`, `00017_build_from_git.sql` (`deployments.image_digests jsonb`, `deployments.wait_checks bool`, `trigger` gains `git`)

**Interfaces:**
- **Consumes:** Tasks 2 to 8.
- **Produces:**
  - `deploys.Engine` implements `github.Handler`;
  - `deploys.Affected(ctx, q, push github.Push) ([]services.Service, reason string, err error)`: services whose active source is Git on that repository, in environments whose `git_branch` matches the ref; watch paths matched against files changed since **each service's last deployed commit** (`Client.Compare`); a force push, a missing base or a compare of 300+ files counts as everything changed; a delete or tag push affects nothing;
  - grouping: affected services in a deploy group deploy as their group (Phase 2 `withGroup`); one deployment per environment per push;
  - dedupe: a commit already queued or running for a service is not queued again; a newer push to the same branch replaces a **queued** deployment (status `cancelled`, reason "replaced by #143") and marks a running one as superseded (its checks wait ends);
  - the pipeline before Phase 2's release step: `clone`/`build:<id>` (side by side within slots, one job per service), `checks` (Task 4, when the service's `WaitForChecks` is on or nil and the repository has checks), then `snapshot` (Task 12), then the Phase 2 steps; each step recorded through Task 8 `Steps`; a Check Run per service started at queue time and moved along (Task 3); `Deployed` after the switch;
  - actions `deploy.retry {deploymentId}` (from the failed step, reusing built images when their digests are still on the server), `deploy.cancel {deploymentId}` (before the switch only), `deploy.skip_checks {deploymentId}` (owner or admin; Activity "Went live without waiting for GitHub checks on 4f1c2a9");
  - `OnRerequest`: GitHub's "Re-run" on our check deploys that commit again.
- A failure at any step leaves the running version (Phase 2 rule); GitHub access lost mid-flight fails the step with "GitHub access to harbourpine/booking was removed." (Review Focus 5).

- [ ] **Step 1: Write the failing tests** (fake GitHub, fake hub):
  - `TestAffected_BranchAndWatchPathsSinceLastDeploy` (a failed deploy's changes still count)
  - `TestAffected_ForcePushOrLongCompareMeansEverything` (Review Focus 1)
  - `TestAffected_DeleteAndTagPushDeployNothing` (Review Focus 1)
  - `TestPush_OneDeploymentPerEnvironmentAndGroupTogether`
  - `TestPush_SameCommitNotQueuedTwice`
  - `TestPush_NewerPushReplacesQueuedAndSupersedesWaiting`
  - `TestPipeline_BuildsSideBySideWithinSlots`
  - `TestPipeline_FailedCheckStopsNothingChanges`
  - `TestPipeline_RetryReusesBuiltImages` (no build job on retry)
  - `TestPipeline_AccessLostMidFlight` (Review Focus 5)
  - `TestPipeline_ReportsToGitHubAndNeverFailsOnIt`
- [ ] **Step 2:** Run `go test ./internal/deploys/ -run 'Affected|Push|Pipeline' -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass, and the Phase 2 deploy tests still pass (`go test ./internal/deploys/`).
- [ ] **Step 5:** Commit: `feat(deploys): deploy on push, from build to live`.

### Task 10: Digests, rollback across sources, protected images

**Files:**
- Create: `internal/deploys/images.go`, plus tests; Modify: `internal/deploys/desired.go` (`keepImages`), `internal/deploys/engine.go` (rollback), `internal/deploys/running.go` (records hold the digest)

**Interfaces:**
- **Consumes:** Task 9 `deployments.image_digests` (`{serviceID: "sha256:..."}`).
- **Produces:**
  - `Desired.KeepImages` becomes each service's last 5 deployed images by digest, regardless of age (replaces "past 24 hours" for built images; registry images keep Phase 2's rule too);
  - rollback deploys the recorded digest whatever the service's current source; history entries carry `source` and `commit`; a rollback across sources says so in the deployment log and Activity;
  - when the digest is not on the server: `deploy.rollback` answers 409 with `{choices: ["copy", "rebuild"], copyFrom: [serverNames]}`; `deploy.rollback {..., how: "copy"|"rebuild"}` continues; a rebuild is labelled "Rebuilt 1e77b03 (not the original image)" in history. Never a silent rebuild.

- [ ] **Step 1: Write the failing tests:**
  - `TestKeep_LastFiveDigestsPerServiceAnyAge`
  - `TestRollback_AcrossSourcesUsesDigest`
  - `TestRollback_MissingImageOffersCopyOrRebuild`
  - `TestRollback_RebuildIsLabelled`
- [ ] **Step 2:** Run `go test ./internal/deploys/ -run 'Keep|Rollback_' -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(deploys): rollback by digest, across sources, never a silent rebuild`.

### Task 11: Copying images between servers, and the optional registry

**Files:**
- Create: `internal/agent/imagecopy.go`, plus tests; Modify: `proto/build.go`, `internal/fleet/hub.go` (relay streams between two helpers), `internal/deploys/images.go`, `internal/integrations/integrations.go`

**Interfaces:**
- **Consumes:** Task 10; the hub's existing `SendFrame` streams (as the tunnel uses).
- **Produces:**
  - `proto.JobImageExport{Digest string; Have []string /* blob digests the receiver has */}` and `proto.JobImageImport{Digest, Tag string}`; blobs stream as frames, zstd-compressed, in OCI layout order;
  - `fleet.Hub.Relay(ctx, from, to uuid.UUID, exportJob, importJob proto.Job) (proto.JobResult, error)`;
  - `deploys.CopyImage(ctx, digest string, from, to uuid.UUID) error`; promote (Phase 2) uses it when the target environment is on another server; the receiver checks the digest before tagging and fails with "The copied image did not match (expected sha256:…)." otherwise;
  - registry integrations gain `pushBuilds bool` and a repository; after each build the helper pushes `<registry>/<repo>:<tag>` (Global Constraints tag) with credentials passed in the job (`--password-stdin` equivalent through the BuildKit client), never written to disk; the repository is checked to exist before the first push ("ghcr.io/harbourpine/booking-api does not exist or this login cannot push to it.").

- [ ] **Step 1: Write the failing tests:**
  - `TestImageCopy_OnlyMissingBlobsSent`
  - `TestImageCopy_DigestMismatchRefused`
  - `TestPromote_OtherServerCopiesExactDigest`
  - `TestRegistryPush_ImmutableTagNoLatestNoPasswordOnDisk` (Docker integration with a local `registry:3`)
- [ ] **Step 2:** Run `go test ./internal/agent/ ./internal/deploys/ -run 'ImageCopy|Promote_Other|RegistryPush' -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: copy images between servers; optional registry for builds`.

### Task 12: Snapshot before the release step, and restore

**Files:**
- Create: `internal/agent/snapshot.go`, `internal/databases/snapshots.go`, plus tests; Modify: `proto/build.go`, `00017_build_from_git.sql` (`snapshots(id, workspace_id, database_id, deployment_id, path, size, sha256, pg_version, commit_sha, taken_at, removed_at)`), `internal/deploys/pipeline.go`

**Interfaces:**
- **Produces:**
  - `proto.JobSnapshot{DatabaseService DesiredService; DeploymentID string; Keep int /* 3 */}` and `proto.JobRestore{DatabaseService DesiredService; Path string; SHA256 string}`;
  - the helper streams `pg_dump --format=custom` from the database container (`docker exec`, stdout to a `.partial` file), renames when complete, writes the JSON record, fails when the dump is under 1% of the median of the kept ones, then removes snapshots beyond the last 3 (only after success); a full disk removes the `.partial` and keeps the others (Review Focus 4);
  - the pipeline runs `snapshot:<databaseID>` for each linked PostgreSQL database when the deploy has a release step, after `checks` and before `release`; above 10 GiB (`pg_database_size`) the deployment pauses with status `waiting` and asks continue or cancel; a failed snapshot pauses and offers retry, go on without it, or cancel (`deploy.snapshot_choice {deploymentId, choice}`); the release step never starts while a dump runs;
  - action `database.restore_snapshot {snapshotId, confirm /* the database's name */, rollbackApp bool}` (owner or admin): stops the linked apps, `pg_terminate_backend` for other connections, `pg_restore --single-transaction --clean --if-exists --no-owner --no-acl`, starts the apps, and with `rollbackApp` rolls the app back to the deployment before; a failed restore changes nothing and says so; Activity records it.

- [ ] **Step 1: Write the failing tests:**
  - `TestSnapshot_PartialThenRenameKeepsLastThree` (Docker integration with `postgres:18`)
  - `TestSnapshot_FullDiskKeepsEarlierOnes` (Review Focus 4)
  - `TestSnapshot_TinyDumpCountsAsFailed`
  - `TestPipeline_SnapshotOnlyWithReleaseStepAndPostgres` (Redis skipped)
  - `TestPipeline_BigDatabaseAsksContinueOrCancel`
  - `TestRestore_SingleTransactionFailureChangesNothing`
  - `TestRestore_StopsAppsAndOffersRollback`
- [ ] **Step 2:** Run `go test ./internal/agent/ ./internal/databases/ ./internal/deploys/ -run 'Snapshot|Restore' -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: snapshot before the release step, and restore`.

## Part E: Dashboard

New screens follow their demos: the pipeline screen follows `demo/pipeline-v2.html`; settings follow demo v4's patterns (`docs/prototype/demo-v4`).

### Task 13: Connect GitHub, sources, branches and build limits

**Files:**
- Create: `web/src/routes/settings/GitHub.tsx`, `web/src/routes/services/settings/Source.tsx`, `web/src/routes/servers/Builds.tsx`, plus tests; Modify: `web/src/api/apps.ts`, `web/src/router.tsx`, `web/src/shell/nav.ts`, the environment settings in `web/src/routes/projects/ProjectPage.tsx`

**Interfaces:**
- **Consumes:** Tasks 1, 5, 6 APIs.
- **Produces:**
  - Settings, GitHub: instance admins see "Connect GitHub" (posts the manifest form) or the connected app with "Replace"; workspace owners and admins see installations and "Add an account or organisation" (GitHub's install page); "GitHub access was removed" states.
  - Service settings, Source: "Image from a registry" / "Build from Git" (a switch that says nothing changes until a deploy, then offers "Deploy now"); repository picker from the installation's repositories; Dockerfile, build folder, watch paths (one per line, with an example), build arguments and secret build arguments (names of the service's secret variables); "Wait for GitHub checks before going live".
  - Environment settings: "Branch this environment follows" (admins).
  - Server page, Builds: the limits with their defaults shown, editable by admins with "Reset to defaults"; cache used of its cap and "Clear the build cache" (confirm); builds running now.

- [ ] **Step 1: Write the failing tests** (Vitest, `renderAt`, `mockApi`):
  - `connect GitHub is for instance admins only`
  - `switching to Git says nothing changes until a deploy`
  - `a missing Dockerfile shows the server's message`
  - `build limits show defaults and only admins can change them`
- [ ] **Step 2:** Run `cd web && npx vitest run src/routes/settings src/routes/services src/routes/servers`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass; `npm run check` and `npm run typecheck` clean.
- [ ] **Step 5:** Commit: `feat(web): connect GitHub, service sources and build limits`.

### Task 14: The pipeline screen

**Files:**
- Create: `web/src/routes/deployments/{DeploymentPage,Timeline,StepLog,Banners}.tsx`, plus tests; Modify: `web/src/router.tsx` (`/w/$ws/deployments/$id`), `web/src/routes/services/DeploymentsTab.tsx` (rows link here and show "Built from Git" with the commit, or "From registry" with the tag), the top bar's running-deploys indicator

**Interfaces:**
- **Consumes:** Task 8 steps and SSE log, Task 9 actions, Task 10 rollback choices, Task 12 snapshot choice and restore.
- **Produces:** the screen in `demo/pipeline-v2.html`:
  - header (commit link, message, author, branch, what started it, deploy group, state, elapsed; the actions for the state);
  - timeline rows in step-key order, parts unfolding beneath (images with their slot, checks, services); bars on one time axis with waiting striped apart from running; a "now" line while running;
  - the log panel beside it (search, follow while live, download with secrets removed, whole log; started, waited, took); the running or failed row chosen by itself;
  - banners: failure (what happened, what still runs, how to fix, snapshot to restore, full error behind a disclosure), waiting for checks, a newer push, the snapshot choice, the rollback choice;
  - the browser tab title shows the state; on a phone the timeline and the log stack.

- [ ] **Step 1: Write the failing tests:**
  - `the failed step is chosen and its log shown`
  - `waiting is drawn apart from running`
  - `retry from the failed step calls deploy.retry`
  - `waiting for checks offers go live without waiting to admins only`
  - `a newer push shows the replacement notice`
  - `the tab title follows the state`
  - `history rows say built from Git or from registry`
- [ ] **Step 2:** Run `cd web && npx vitest run src/routes/deployments`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass; the screen checked in a browser against the demo in all four states (building, waiting for checks, failed at release, live).
- [ ] **Step 5:** Commit: `feat(web): the pipeline screen`.

## Part F: Guide

### Task 15: The "Build from Git" guide and the changelog

**Files:**
- Create: `docs/site/src/content/docs/build-from-git.md`; Modify: `docs/site/src/content/docs/index.md`, `CHANGELOG.md` ([Unreleased], Added)

- [ ] **Step 1:** Write the guide: connect GitHub; point a service at a repository (Dockerfile, folder, watch paths); the branch each environment follows; waiting for checks; build limits; the snapshot and restoring it; moving off GitHub Actions builds (remove the deploy step; the 409 says so); rollback and promote across servers. Plain words, no em dashes.
- [ ] **Step 2:** Run `cd docs/site && npm run build`. Expected: success, no broken links.
- [ ] **Step 3:** Commit: `docs: build from Git guide`.

## Part G: Building without a Dockerfile (last)

### Task 16: Railpack

**Files:**
- Create: `internal/agent/railpack.go`, plus tests; Modify: `internal/services/source.go` (`GitSource.Builder string /* dockerfile, railpack */`), `internal/agent/build.go`, `web/src/routes/services/settings/Source.tsx`, `renovate.json` (pin), `docs/site/src/content/docs/build-from-git.md`

**Interfaces:**
- **Consumes:** Task 8 `BuildJob` (gains `Builder string`).
- **Produces:**
  - Railpack pinned to an exact version (newest at least 7 days old), run on the server to make a build plan, built through the same builder container and limits;
  - switching a service to Railpack checks there is no Dockerfile in the build folder or says the Dockerfile will be ignored;
  - a Railpack failure names what it could not detect ("Railpack found no supported language in apps/web. Add a Dockerfile, or point the build folder at the app.").

- [ ] **Step 1: Write the failing tests:**
  - `TestRailpack_NodeAppBuildsWithinLimits` (Docker integration, sample in `testdata/railpack-node`)
  - `TestRailpack_NothingDetectedSaysWhat`
  - `source settings offer Railpack when there is no Dockerfile` (Vitest)
- [ ] **Step 2:** Run `go test ./internal/agent/ -run Railpack -v` and the Vitest file. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: build without a Dockerfile (Railpack)`.

---

## After the plan: the acceptance run

Not a task here: the design's section 13 checks run when the owner decides the server (`docs/notes/phase-3-brainstorm.md`, "Later, not blocking"). Results go to `docs/notes/phase-3-acceptance.md`, as Phase 2's did.
