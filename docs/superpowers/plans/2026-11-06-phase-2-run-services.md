# Phase 2: Run Services Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stackstead runs real apps on the servers it watches:
- images and Compose stacks, PostgreSQL and Redis;
- HTTPS on temporary and own domains (Cloudflare-aware);
- deploys from the dashboard, CI or a registry, with no downtime, a release step and rollback;
- the owner can start moving off Dokploy.

**Architecture:**
- **The control server (brain) owns the model:** projects, environments, services, variables, deploys and domains. It drives each server's helper over the existing mutually authenticated connection.
- **The helper runs services as Docker containers** from a stored desired state, healing them when the brain is unreachable. It executes deploy steps as jobs, and manages a Caddy proxy container through Caddy's admin API.
- **Certificates:** HTTP-01 certificates are issued by Caddy on the server. DNS-01 and wildcard certificates (Cloudflare) are issued by the brain and pushed to helpers.
- **Every change goes through the action layer.**

**Tech Stack:**
- Go 1.27; PostgreSQL 18 (pgx v5, goose);
- the Docker Engine Go client (`github.com/moby/moby/client`), Caddy 2.11 (official image, admin API), `github.com/compose-spec/compose-go/v2`, `github.com/google/go-containerregistry`, certmagic with `github.com/libdns/cloudflare`;
- `github.com/coder/websocket`;
- the dashboard: React 19, TanStack, shadcn/ui on Base UI (decision 0007).

**Spec:** `docs/superpowers/specs/2026-11-06-phase-2-run-services-design.md` ("the design"), which builds on `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md` ("the spec"). Executors read both. The design wins where they differ.

## Global Constraints

Phase 1's Global Constraints still apply:
- one write path through `actions.Registry.Execute`;
- workspace scoping, where cross-workspace access is "not found";
- the message style: `message` and optional `detail`, no em dashes;
- source comments on every file and export;
- Conventional Commits;
- dependencies added `@latest`, never pinned from memory.

**Commit every task; push only in batches or when the owner asks** (AGENTS.md). **Close each task's issue when it is pushed.**

- **Glossary** (spec section 4) binds UI copy and API names: workspace, project, environment, service (an **app** or a **database**), server, helper, deployment, staged change, Activity. The default view never says "container", "volume" or "compose" without context.
- **Project access:**
  - every new action and query on project-owned data checks project access as well as workspace membership;
  - a member limited to projects gets "not found" for others;
  - owners and admins see all projects.
- **Secrets** (variables marked secret, registry and Cloudflare tokens, database passwords) are:
  - sealed with `secrets.Box`, with AAD `"<table>:<id>"`;
  - never logged and never returned after creation (only "set" or "not set" and a change marker);
  - masked in deployment logs and the trigger log (every secret value of the environment replaced with `••••`);
  - revealed only through a logged action.
- **Versions:**
  - Docker Engine 29.x from Docker's apt repository;
  - Caddy: the official `caddy` image, pinned by tag to the newest 2.11.x patch released at least 7 days before the task is done, recorded in `docs/decisions/0009-phase-2-runtime.md`;
  - PostgreSQL images `postgres:16`, `postgres:17` and `postgres:18`, and `pgvector/pgvector:pg16`, `pg17` and `pg18`;
  - Redis `redis:8`.
- **Timings and limits:**

  | Setting | Value |
  |---|---|
  | Registry watch interval | 60 s (per group, configurable 60 s to 1 h) |
  | Graceful stop | default 30 s, max 60 min |
  | Health check fallback ("stays up") | 10 s |
  | Health check timeout before the deploy fails | 5 min (configurable) |
  | Kept for rollback | last 5 deployments per service, images kept 24 h |
  | Deploy call wait (CI) | up to 30 min, then 202 with a deployment URL |
  | Deployment log cap | 1 MiB (head and tail kept) |
  | Trigger log kept | 500 entries per group or service |
  | Tunnel | closes after 8 h, or 30 min idle |

- **Deploy order** (design 9), exactly:
  1. pre-deploy checks;
  2. pull;
  3. release step, once;
  4. start the new copies;
  5. health checks;
  6. switch;
  7. stop the old copies after the graceful stop.

  A failure at any step leaves the current version running.
- **Downtime rules** (design 9):
  - no downtime by default, including services with volumes;
  - `oneCopyAtATime` services stop, then start;
  - databases are always one copy.
- **CI and registry deploys change only the image tag.** Staged changes stay staged, and the trigger log says how many were left out.
- **Tunnels:** owners and admins; developers only where the database's `allowDeveloperTunnel` is true (default false).
- **Container naming and labels:**
  - every container, network and volume carries `stackstead.managed=true`, `stackstead.workspace`, `stackstead.environment` and `stackstead.service` labels;
  - names are `ss-<serviceShortID>-<deploymentShortID>-<n>`;
  - environment networks are `ss-env-<envShortID>`;
  - the helper never touches Docker objects without `stackstead.managed=true`.

## Review Focus

1. **A deploy fails half-way.** For example, the image pulls but the health check never passes, or the release step exits non-zero. The old version keeps serving, the new copies are removed, the deployment shows the failed step and its reason, and the service status says so. (Tests in Tasks 11 and 12.)
2. **The control server is down or restarts during normal running.** Apps keep running, crashed containers restart, and when the brain comes back nothing is redeployed or duplicated. A deploy that was in flight is reported as failed with "the control server restarted during this deploy". (Tests in Tasks 4 and 11.)
3. **A secret appears where it must not.** Every secret value is checked against:
   - the deployment log (including a release command that prints its environment);
   - the trigger log, Activity, API responses and settings snapshots;
   - the Compose import report.

   It must never appear. (Tests in Tasks 8, 11 and 21.)
4. **Someone in another workspace, or a member limited to other projects,** deploys, reads logs, opens a tunnel or uses a deploy token by guessing ids. Expect "not found"; a deploy token for group A cannot deploy group B. (Tests in Tasks 7, 10, 14 and 17.)
5. **The shared machine switch goes wrong.** The dashboard must stay reachable at its address with valid HTTPS. If the switch cannot complete within 60 s, the old layout is restored by itself. (Tests in Task 6.)

---

## File Structure

```
cmd/stackstead/                 command-line tool: login, deploy, db connect
proto/proto.go                  + desired state, jobs, results, logs, tunnel, update messages
internal/agent/
  docker/                       Docker Engine driver (containers, networks, volumes, pull, logs, health)
  reconcile.go                  desired state -> containers, self-heal, actual-state reports
  jobs.go                       deploy step jobs
  proxy.go                      Caddy container + admin API routes and pushed certificates
  tunnel.go                     tunnel streams to database containers
  update.go                     self-update
internal/fleet/                 hub: + desired state push, jobs, logs, tunnel relay, update rollout
internal/projects/              projects, environments, project access, promote
internal/services/              services, deploy groups, scheduled jobs, store and actions
internal/variables/             three layers, sealing, resolution, file mounts
internal/deploys/               staged changes, deployments, engine, pre-deploy checks, rollback, trigger log
internal/registry/              registry credentials, manifest checks, tag watcher
internal/databases/             managed PostgreSQL/Redis (MariaDB stretch), links, automatic variables
internal/domains/               temporary addresses, own domains, DNS checks (Cloudflare-aware), certificate state
internal/integrations/          Cloudflare connector (DNS records, DNS-01 certificates)
internal/compose/               Compose import, mapping, report, re-import diff
internal/tokens/                API tokens: personal and deploy-scoped
internal/api/                   + handlers for all of the above
internal/install/               install.sh: Docker, swap; install-control.sh: --enable-apps
web/src/routes/projects/        projects, project, environment
web/src/routes/services/        service tabs, new service, Compose import, staged changes bar
web/src/routes/databases/       database pages
web/src/routes/settings/        + Integrations (Cloudflare, registries), API tokens
docs/site/src/content/docs/     + run-an-app, deploy-from-ci, databases, domains, compose guides
```

---

## Part A: Server runtime

### Task 1: Docker, swap and the proxy image on every server

**Files:**
- Modify: `internal/install/install.sh`, `internal/install/install-control.sh`, `internal/install/*_test.go`
- Create: `docs/decisions/0009-phase-2-runtime.md`

**Interfaces:**
- **Produces:** servers with Docker Engine 29.x running and `stackstead-agent` in the `docker` group (or root, as today). The helper reads `DockerVersion` in Task 2's `Hello`.
- **The installer, when Docker is missing:**
  - adds Docker's apt repository (signed-by key in `/etc/apt/keyrings/docker.asc`);
  - installs `docker-ce docker-ce-cli containerd.io`;
  - enables the service;
  - prints "Installing Docker (it runs your apps)...".
- **Swap (#51):** if `swapon --show` is empty and memory is under 8 GiB, create `/swapfile` (memory size, capped at 4 GiB, and only if free disk is at least swap plus 5 GiB), add it to `/etc/fstab`, and set `vm.swappiness=10`. `--no-swap` skips it. Print "Added a 4 GB swap file: small servers without swap stop apps when memory runs out."
- **Decision 0009** records:
  - Caddy runs as a container (`stackstead-proxy`, host network, admin API on `127.0.0.1:2019`, data volume `stackstead-proxy-data`);
  - DNS-01 certificates are issued by the brain and pushed to helpers;
  - the pinned Caddy tag;
  - the container naming and labels.

- [ ] **Step 1: Write the failing tests** (content checks, as in Phase 1): `TestInstallScript_InstallsDockerFromDockerRepo`, `TestInstallScript_OffersSwapOnSmallServers` (checks `--no-swap`, the 8 GiB rule and the plain message).
- [ ] **Step 2:** Run `go test ./internal/install/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement in both installers (the control server machine can also run apps, Task 6). Run shellcheck through Docker (`koalaman/shellcheck:stable`).
- [ ] **Step 4:** Tests and shellcheck pass. Then run the helper installer on the test VPS by hand: `docker version` reports 29.x, and swap is added.
- [ ] **Step 5:** Commit: `feat(install): Docker Engine and swap on servers`.

### Task 2: Protocol v2: desired state, jobs, logs, tunnel and update messages

**Files:**
- Modify: `proto/proto.go`, `proto/proto_test.go`

**Interfaces:**
- **Produces** (all JSON in `Envelope`; `Version` stays 1, and new types are ignored by old peers):
  - `Hello` gains `ProtocolLevel int` (2 for this phase) and `DockerVersion string`. The brain sends Phase 2 messages only to helpers with `ProtocolLevel >= 2`.
  - `TypeDesired = "desired"`, brain to helper: `Desired{Revision int64; Networks []Network; Volumes []Volume; Services []DesiredService; Proxy ProxyConfig}`:
    - `DesiredService{ID, Name string; Image string; Command []string; Env map[string]string; Files []File; Volumes []Mount; Ports []PublishedPort; Network string; Aliases []string; Replicas int; CPU float64; MemoryBytes int64; Health HealthCheck; StopGrace time.Duration; Labels map[string]string; OneCopyAtATime bool; Schedule string}`
    - `ProxyConfig{Routes []Route; Certs []CertBundle; DashboardUpstream string}`
    - `Route{Hosts []string; Upstreams []string; ForceHTTPS, WWWRedirect bool; BasicAuth *BasicAuth; PathPrefix string}`
    - `CertBundle{Hosts []string; CertPEM, KeyPEM []byte}`
    - the smaller pieces:
      - `Network{Name string; Labels map[string]string}`
      - `Volume{Name string; Labels map[string]string}`
      - `Mount{Volume, Path string}`
      - `File{Path string; Content []byte; Mode uint32}`
      - `PublishedPort{Host, Container int; Proto string}`
      - `HealthCheck{Kind string /* http|tcp|exec|image|stays-up */; Path string; Port int; Command []string; Timeout time.Duration}`
      - `BasicAuth{Username, PasswordHash string}`
      - `RegistryAuth{Server, Username, Password string}`
    - `Desired.KeepImages []string`: images the helper must not remove (rollback; Task 4)
  - `TypeActual = "actual"`, helper to brain: `Actual{Revision int64; Services []ActualService; ProxyOK bool; CaddyVersion string; Certs []CertState}`, with:
    - `ActualService{ID string; Containers []ContainerState}`
    - `ContainerState{Name, Image, State, Health string; StartedAt time.Time; Restarts int; CPUPercent float64; MemoryBytes int64; ListensOn []int}`
    - `CertState{Host, Issuer string; NotAfter time.Time; LastError string}`
  - `TypeJob = "job"`, brain to helper: `Job{ID string; Kind JobKind; Service DesiredService; Auth *RegistryAuth; Old []string; Timeout time.Duration}`, where `JobKind` is one of `pull | release | start | health | switch | stop`.
  - `TypeJobRun = "jobRun"`, helper to brain: a scheduled job finished. `JobRun{ServiceID string; StartedAt, FinishedAt time.Time; ExitCode int; Output string}` (output capped at 64 KiB).
  - `TypeJobResult = "jobResult"`: `JobResult{ID string; OK bool; Step string; Message, Detail string; Output string; Containers []string}`.
  - `TypeLogsSubscribe`, `TypeLogsUnsubscribe`, `TypeLogLines`: `LogLines{ServiceID string; Lines []LogLine}` with `LogLine{At time.Time; Stream, Text, Container string}`.
  - `TypeTunnelOpen` with `TunnelOpen{StreamID uint32; ServiceID string; Port int}`, and `TypeTunnelClose` with `TunnelClose{StreamID uint32; Reason string}`. Tunnel bytes travel in **binary** WebSocket frames: 4-byte big-endian stream id, then the payload.
  - `TypeUpdate` with `Update{Version, URL, SHA256 string}`, and `TypeUpdateResult` with `UpdateResult{Version string; OK bool; Message string}`.

- [ ] **Step 1: Write the failing tests:**
  - `TestEnvelope_RoundTripsEveryNewType`
  - `TestBinaryFrame_StreamIDAndPayload` (`proto.EncodeFrame(id uint32, p []byte) []byte`, `proto.DecodeFrame(b []byte) (uint32, []byte, error)`)
  - `TestHello_OldHelperHasLevel0` (a helper without the field decodes as level 0)
- [ ] **Step 2:** Run `go test ./proto/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement the types and the frame helpers. Doc comments on every type say which side sends it.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(proto): desired state, jobs, logs, tunnel and update messages`.

### Task 3: Helper Docker driver

**Files:**
- Create: `internal/agent/docker/driver.go`, `internal/agent/docker/driver_test.go`

**Interfaces:**
- **Consumes:** `proto.DesiredService`, `proto.ContainerState`.
- **Produces:** `docker.New() (*Driver, error)` (Docker socket from the environment), with:
  - `Pull(ctx, image string, auth *proto.RegistryAuth) error`
  - `RemoveImagesExcept(ctx, keep []string) error` (only images used by managed containers before)
  - `EnsureNetwork(ctx, name string, labels map[string]string) error`
  - `EnsureVolume(ctx, name string, labels map[string]string) error`
  - `Start(ctx, s proto.DesiredService, name string) (id string, err error)`: creates and starts a container with labels, network aliases, files written into a per-container `tmpfs`-backed mount, limits and the published ports
  - `Health(ctx, id string, hc proto.HealthCheck, timeout time.Duration) error`: HTTP path (200–399), TCP port, `exec` command, the image `HEALTHCHECK`, or "stays up 10 s"
  - `Stop(ctx, id string, grace time.Duration) error` (SIGTERM, wait, kill), and `Remove(ctx, id string) error`
  - `List(ctx, serviceID string) ([]proto.ContainerState, error)` (only `stackstead.managed=true`)
  - `Logs(ctx, id string, since time.Time, follow bool) (<-chan proto.LogLine, error)`
  - `Exec(ctx, image string, s proto.DesiredService, cmd []string, timeout time.Duration) (output string, exitCode int, err error)`: a one-off container (the release step and scheduled jobs)
  - `Platforms(ctx, image string) ([]string, error)` for the platform check

- [ ] **Step 1: Write the failing tests.** These are integration tests: they skip with `t.Skip("Docker is not available")` when the socket is missing, and CI runs them, because GitHub's Ubuntu runners have Docker.
  - `TestDriver_StartHealthStop_HTTP` (`traefik/whoami`, health path `/`)
  - `TestDriver_HealthFailsWithinTimeout` (wrong port; error message names the port)
  - `TestDriver_StopRespectsGrace` (a container trapping SIGTERM exits within its grace period)
  - `TestDriver_ExecReturnsOutputAndExitCode`
  - `TestDriver_NeverTouchesUnmanagedContainers`
  - `TestDriver_FilesMountedNotInEnv` (a variable mounted as a file is readable at the path and absent from `docker inspect` env)
- [ ] **Step 2:** Run `go test ./internal/agent/docker/ -v` with Docker running. Expected: FAIL.
- [ ] **Step 3:** Implement with the Docker Engine Go client. `go get github.com/moby/moby/client@latest`.
- [ ] **Step 4:** Tests pass locally (Docker Desktop) and in CI.
- [ ] **Step 5:** Commit: `feat(agent): Docker driver`.

### Task 4: Helper desired state, self-healing and actual-state reports

**Files:**
- Create: `internal/agent/reconcile.go`, `internal/agent/reconcile_test.go`
- Modify: `internal/agent/run.go`, `internal/agent/state.go`

**Interfaces:**
- **Consumes:** the Task 3 `Driver`, `proto.Desired`, `proto.Actual`.
- **Produces:**
  - `agent.Reconciler{Driver Driver; StatePath string}`, where `Driver` is an interface matching Task 3's methods (so tests use a fake);
  - `(r *Reconciler) Apply(ctx, d proto.Desired) error`: saves `desired.json` (0600) **first**, then makes the containers match: missing ones started, extra managed ones for removed services stopped, crashed ones restarted;
  - `(r *Reconciler) Loop(ctx, every time.Duration)`: every 10 s re-checks and heals using the last saved desired state, with or without a connection;
  - `(r *Reconciler) Actual(ctx) proto.Actual`, sent on connect and every 30 s (it carries per-container usage, so service pages show CPU and memory); the brain decides whether to resend `Desired`;
  - **images:** once an hour, `RemoveImagesExcept(Desired.KeepImages + running images)`. The brain puts the images of each service's last 5 deployments from the past 24 h in `KeepImages`;
  - **scheduled jobs:** services with `Schedule` are not kept running. The reconciler runs them on schedule (standard 5-field cron, parsed with `github.com/robfig/cron/v3`), one at a time (a run still going skips the next, recorded as "skipped: the previous run is still going"), killed at `Health.Timeout`. Each run is reported as `JobRun`, and kept on disk until sent, so runs while the brain is down are not lost. Plain words such as "every day at 03:00" are turned into cron by the brain (Task 7).

- [ ] **Step 1: Write the failing tests** (fake driver):
  - `TestReconcile_StartsMissingAndRemovesUnwanted`
  - `TestReconcile_RestartsCrashedContainers`
  - `TestReconcile_SurvivesRestartFromSavedState` (a new Reconciler with the same `StatePath` heals without a connection)
  - `TestReconcile_SameRevisionIsNoOp`
  - `TestReconcile_OneCopyAtATimeNeverRunsTwo`
  - `TestReconcile_KeepsRollbackImages`
  - `TestSchedule_SkipsWhilePreviousRuns`
  - `TestSchedule_RunsQueuedWhileOffline` (runs are sent after reconnect)
- [ ] **Step 2:** Run `go test ./internal/agent/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement, and wire it into `Run`: `TypeDesired` calls `Apply`; `Loop` runs for the life of the process.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(agent): desired state and self-healing`.

### Task 5: Proxy: Caddy container, routes and pushed certificates

**Files:**
- Create: `internal/agent/proxy.go`, `internal/agent/proxy_test.go`

**Interfaces:**
- **Consumes:** `proto.ProxyConfig` (Task 2) and the Task 3 driver.
- **Produces:**
  - `agent.Proxy{Driver Driver; AdminURL string}` (default `http://127.0.0.1:2019`);
  - `(p *Proxy) Ensure(ctx) error`: runs the pinned `caddy` image as `stackstead-proxy` (host network, `restart=unless-stopped`, data volume), and waits for the admin API;
  - `(p *Proxy) Apply(ctx, c proto.ProxyConfig) error`: builds Caddy JSON config and loads it with `POST /load`:
    - routes reverse-proxy to the upstreams (container names on the environment network, which the proxy joins);
    - HTTP-01 automatic HTTPS for hosts without a pushed certificate;
    - pushed certificates loaded through `tls.certificates.load_pem`;
    - websockets pass through, and responses are compressed (`encode zstd gzip`); HTTP/3 stays on (Caddy's default, UDP 443);
    - `ForceHTTPS`, `WWWRedirect` and `BasicAuth` are applied;
  - `(p *Proxy) Certs(ctx) []proto.CertState` (issuer, expiry, last error per host).

- [ ] **Step 1: Write the failing tests:**
  - `TestProxyConfig_RouteToUpstreams` (pure: `buildCaddyConfig(c proto.ProxyConfig) ([]byte, error)`, checked against an expected JSON fixture)
  - `TestProxyConfig_PushedCertSkipsACMEForThoseHosts`
  - `TestProxyConfig_WWWRedirectAndForceHTTPS`
  - `TestProxy_LoadsIntoRealCaddy` (Docker integration: routes `whoami.localhost` to a test container and gets 200 over HTTP)
- [ ] **Step 2:** Run `go test ./internal/agent/ -run Proxy -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. The proxy joins every `ss-env-*` network it routes to.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(agent): Caddy proxy with routes and pushed certificates`.

### Task 6: The shared machine: apps beside the control server

**Files:**
- Modify: `internal/install/install-control.sh` (`--enable-apps`), `internal/config/config.go`, `internal/tlsx/control.go`, `tools/task/release.go` (deploy passes `ARGS` on upgrades too), `internal/install/control_script_test.go`

**Interfaces:**
- **New TLS mode `proxy` for the brain:** it listens only on `STACKSTEAD_LISTEN` (default `127.0.0.1:8080`, plain HTTP), trusts `X-Forwarded-For` from `127.0.0.1` only, and leaves certificates to the proxy. The helper port `:7443` is unchanged (still the brain's own mutual TLS).
- **`install-control.sh --enable-apps`** (with or without `--upgrade`):
  1. requires the local helper to be joined: `/var/lib/stackstead-agent` exists and is connected; otherwise "Add this server in Servers, Add server first, then run this again";
  2. sets `STACKSTEAD_TLS=proxy` in `brain.env`, keeping the old line commented;
  3. restarts the brain;
  4. the brain includes the dashboard hosts in that server's `ProxyConfig.DashboardUpstream` route;
  5. it waits up to 60 s for `https://<dashboard host>/api/v1/setup/status` to answer through the proxy with a valid certificate;
  6. on failure, it restores `brain.env`, restarts and stops `stackstead-proxy`, and fails with "Could not switch the dashboard behind the shared proxy. The dashboard is back as it was. See: journalctl -u stackstead-brain -n 50".
- **The brain** marks the server whose hostname and IP match the control server as `isControlMachine` (Hello plus `ourIPs`), so its `Desired` always includes the dashboard route.

- [ ] **Step 1: Write the failing tests:**
  - `TestConfig_ProxyModeListensLocally`
  - `TestControlScript_EnableAppsRequiresJoinedHelper`
  - `TestControlScript_EnableAppsRollsBack` (content and order checks)
  - `TestDesired_ControlMachineHasDashboardRoute`
- [ ] **Step 2:** Run `go test ./internal/config/ ./internal/install/ ./internal/fleet/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass. **Real check on the test VPS:** `make deploy HOST=2.29.115.157 VERSION=local ARGS=--enable-apps SSH_KEY=...`. Then:
  - the dashboard answers at `https://2-29-115-157.sslip.io` throughout, as continuous `curl` shows;
  - the certificate is valid;
  - server1 stays online.
- [ ] **Step 5:** Commit: `feat: apps on the control server's machine (shared proxy)`.

## Part B: Model, variables, staged changes, tokens

### Task 7: Projects, environments, services and project access

**Files:**
- Create: `internal/db/migrations/00005_projects_services.sql`, `internal/projects/{store,actions}.go`, `internal/services/{store,actions}.go`, plus tests
- Modify: `internal/actions/actions.go` (project check helper), `internal/api/router.go`, `internal/api/project_handlers.go`, `internal/api/service_handlers.go`

**Interfaces:**
- **Tables:**
  - `projects(id, workspace_id, name, created_at)`
  - `environments(id, workspace_id, project_id, name, server_id, created_at)`
  - `services(id, workspace_id, environment_id, kind text check (kind in ('app','database')), name, group_id null, image, tag, settings jsonb not null, live_settings jsonb, status text, created_at)`
  - `deploy_groups(id, workspace_id, environment_id, name, image_repo, release_command text[] null, watch_pattern text null, watch_every interval, created_at)`
  - `member_projects(workspace_id, user_id, project_id)`: no rows means all projects
  - names are unique per environment, and environments unique per project.
- **`services.Settings` (jsonb)** carries:
  - `Command []string`;
  - `Port int`;
  - `Health{Kind: http|tcp|exec|image|stays-up; Path string; Port int; Command []string; Timeout duration}`;
  - `Replicas int`, `CPU float64`, `MemoryBytes int64`;
  - `StopGrace duration`, `OneCopyAtATime bool`;
  - `Volumes []{Name, Path string}`;
  - `Ports []{Host, Container int; Proto string}`;
  - `Schedule string` (stored as 5-field cron), `RequiredVars []string`.
- **Schedules:** `services.ParseSchedule(s string) (cron string, err error)` accepts cron, or the plain forms `every N minutes`, `every hour`, `every day at HH:MM`, and `every <weekday> at HH:MM` (server time zone, shown in the UI). Anything else: "Use cron (for example 0 3 * * *) or a form like 'every day at 03:00'."
- **Required variables:** `service.set_required_vars {serviceId, names?, envExample?}` (developer). `envExample` is the text of an uploaded `.env.example`; the names are taken from it and its values are ignored.
- **Access:** `projects.Can(ctx, q, actor actions.Actor, wsID, projectID uuid.UUID) error` returns `servers.ErrNotFound`-style "not found" when a limited member asks for another project. Every store `Get` and `List` takes `actor` (or the project ids it may see).
- **Actions** (min role in brackets):
  - `project.create {name}`, `project.rename`, `project.delete` (owner; refused while services exist)
  - `environment.create {projectId, name, serverId}` (admin)
  - `service.create {environmentId, kind:"app", name, image, tag, settings}` (developer)
  - `service.rename`, `service.delete` (admin)
  - `group.create {environmentId, name, imageRepo}`, `group.set_release {groupId, command}`, `service.set_group` (developer)
  - `member.set_projects {userId, projectIds}` (admin)
- **The v1 rule:** an environment lives on one server. `service.create` takes the environment's server.

- [ ] **Step 1: Write the failing tests:**
  - `TestProjects_ScopedToWorkspace`
  - `TestProjects_LimitedMemberSeesOnlyAssigned`
  - `TestServiceCreate_DeveloperAllowedViewerForbidden`
  - `TestServiceCreate_NameUniquePerEnvironment`
  - `TestProjectDelete_RefusedWithServices` (message: "This project still has 3 services. Delete them first.")
  - `TestEnvironment_OneServerRule`
- [ ] **Step 2:** Run `go test ./internal/projects/ ./internal/services/ ./internal/api/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement the stores, actions and handlers: `GET /api/v1/workspaces/{ws}/projects` (with environments and service summaries), `GET .../services/{id}`, and `POST` routes calling the actions.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: projects, environments, services and project access`.

### Task 8: Variables and secrets in three layers

**Files:**
- Create: `internal/db/migrations/00006_variables.sql`, `internal/variables/{store,resolve,actions}.go`, plus tests

**Interfaces:**
- **Table:** `variables(id, workspace_id, environment_id, service_id null, name, value_sealed bytea, secret bool, as_file text null, limited_to uuid[] null, version int, updated_at)`. `service_id` null means environment-shared.
- **Resolution:** `variables.Resolve(ctx, q, box *secrets.Box, serviceID uuid.UUID, automatic map[string]string) (Resolved, error)`:
  - `Resolved{Env map[string]string; Files []proto.File; Sources map[string]Source}`, with `Source` one of `automatic | environment | service`;
  - precedence: service over environment over automatic;
  - `automatic` is filled by the caller (Task 11) with database URLs (Task 16) and `PUBLIC_URL`, the service's main address with `https://` (its own domain if it has one, otherwise the temporary one, Task 19);
  - `limited_to` is honoured, and `as_file` produces a file at the given path instead of an env entry.
- **Masking:** `variables.Mask(env Resolved, text string) string` replaces every secret value (length at least 4) with `••••`.
- **Actions** (developer; secrets need admin to **reveal**):
  - `variable.set {environmentId, serviceId?, name, value, secret, asFile?, limitedTo?}`
  - `variable.delete`
  - `variable.reveal {id}`: logs "Revealed secret <NAME> of <service>"
  - **set and delete create staged changes** (Task 9), not live changes.
- **API reads** return `{name, secret, set: true, source, limitedTo, asFile, version}` and never `value` for secrets.

- [ ] **Step 1: Write the failing tests:**
  - `TestResolve_Precedence`
  - `TestResolve_LimitedTo`
  - `TestResolve_AsFile`
  - `TestSecrets_SealedAtRestAndNeverReturned` (raw row is not the plaintext; GET has no value)
  - `TestMask_ReplacesEverySecretOccurrence`
  - `TestReveal_LoggedAdminOnly`
- [ ] **Step 2:** Run `go test ./internal/variables/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: variables and secrets in three layers`.

### Task 9: Staged changes, deployments and the trigger log

**Files:**
- Create: `internal/db/migrations/00007_deploys.sql`, `internal/deploys/{staged,store}.go`, plus tests

**Interfaces:**
- **Tables:**
  - `staged_changes(id, workspace_id, environment_id, service_id null, kind text, target text, before jsonb, after jsonb, created_by, created_at)`: `before` and `after` never hold secret values, only `{secret:true, version}`
  - `deployments(id, workspace_id, environment_id, group_id null, service_id null, trigger text check (trigger in ('dashboard','ci','registry','rollback','promote')), tag text, status text check (status in ('queued','running','succeeded','failed','cancelled')), failed_step text null, reason text null, snapshot jsonb, log text, started_by text, started_at, finished_at)`
  - `trigger_events(id, workspace_id, group_id null, service_id null, at, source text, outcome text, reason text, deployment_id null)`, keeping 500 per target
  - `job_runs(id, workspace_id, service_id, started_at, finished_at, exit_code int null, outcome text /* succeeded|failed|skipped|timed out */, output text)`, filled from `proto.JobRun` with the output masked, keeping 100 per service
- **Store:**
  - `deploys.Stage(ctx, tx, c StagedChange) error`
  - `deploys.Pending(ctx, q, envID) ([]StagedChange, error)`
  - `deploys.Discard(ctx, tx, envID, ids []uuid.UUID) error`
  - `deploys.ApplyStaged(ctx, tx, envID) (applied int, err error)`: writes `after` into `services.settings` and variables
  - `deploys.Snapshot(ctx, q, serviceID) (json.RawMessage, error)`: settings plus variable names and versions
  - `deploys.LogTrigger(ctx, q, e TriggerEvent) error`
- **Actions:** `staged.discard {environmentId, ids?}` (developer).

- [ ] **Step 1: Write the failing tests:**
  - `TestStaged_VariableChangeIsStagedNotLive`
  - `TestStaged_DiscardDropsOnlyChosen`
  - `TestSnapshot_HasNoSecretValues`
  - `TestTriggerLog_KeepsLast500`
- [ ] **Step 2:** Run `go test ./internal/deploys/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: staged changes, deployments and trigger log`.

### Task 10: API tokens: personal and deploy-scoped

**Files:**
- Create: `internal/db/migrations/00008_tokens.sql`, `internal/tokens/{store,actions}.go`, plus tests
- Modify: `internal/api/middleware.go` (Bearer auth)

**Interfaces:**
- **Table:** `api_tokens(id, workspace_id, user_id, name, hash bytea unique, scope text, target_id uuid null, expires_at null, last_used_at, created_at, revoked_at)`.
- **Scopes:** `personal` (acts as the user, with their role and projects) and `deploy` (may only call deploy for `target_id`, a group or service).
- **Token format:** `ss_<scope initial>_<32 random bytes base32>`, shown once and stored as SHA-256.
- **Middleware:** `Authorization: Bearer ss_…` gives the actor `actions.Actor{Kind: ActorPerson or ActorSystem, Label: "Token <name>"}`.
  - deploy tokens are rejected (404) on every route except the deploy endpoint (Task 14);
  - session-only routes (setup, password, 2FA, tokens themselves) refuse Bearer auth.
- **Actions:** `token.create {name, scope, targetId?, expiresInDays?}` (developer for deploy tokens on groups they can access; anyone for personal) and `token.revoke` (owner of the token or admin).

- [ ] **Step 1: Write the failing tests:**
  - `TestToken_ShownOnceStoredHashed`
  - `TestDeployToken_OnlyDeploysItsTarget` (other group 404, other routes 404)
  - `TestPersonalToken_ActsWithUserRole`
  - `TestRevokedTokenRejected`
- [ ] **Step 2:** Run `go test ./internal/tokens/ ./internal/api/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. Update `last_used_at` at most once a minute.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: API tokens`.

## Part C: Deploys

### Task 11: The deploy engine (brain)

**Files:**
- Create: `internal/deploys/{engine,checks,rollback}.go`, plus tests
- Modify: `internal/fleet/hub.go` (`SendJob` and await, `PushDesired`)

**Interfaces:**
- **Consumes:** Tasks 7–10, and Task 2 jobs.
- **Produces:**
  - `fleet.Hub.SendJob(ctx, serverID uuid.UUID, j proto.Job) (proto.JobResult, error)` (waits for the matching `JobResult`, or fails with "the server is not connected")
  - `fleet.Hub.PushDesired(ctx, serverID uuid.UUID, d proto.Desired) error`
  - `deploys.Engine{Hub; Store; Vars; Box; Now func() time.Time}`:
    - `(e *Engine) Deploy(ctx, req Request) (deploymentID uuid.UUID, err error)` runs asynchronously;
    - `Request{GroupID or ServiceID uuid.UUID; Tag string; Trigger Trigger; IncludeStaged bool; Actor actions.Actor}`;
    - `(e *Engine) Wait(ctx, id uuid.UUID) (Deployment, error)`;
  - `deploys.Checks(ctx, req) []Problem`, where `Problem{What, Matters, ToDo string}`. Checks cover:
    - required variables;
    - the image can be pulled and has the server's platform (registry Task 13);
    - the health path answers on the new copy (Task 12 reports this);
    - memory and disk headroom for the overlap (`MemTotal - used` against the sum of new limits; refuse when below 10%);
    - the domain points here (Task 19).
- **Order** (Global Constraints):
  - **release** runs `Job{Kind: release}`: a one-off container of the new image with the new env, failing on a non-zero exit with its output (masked) in the log;
  - **switch** pushes the new `Desired`, whose route upstreams are the new containers, then stops the old ones;
  - only one deploy per group or service runs at a time; a second is **queued** (`status=queued`) and the trigger log says so.
- **Rollback:** `deploy.rollback {serviceId or groupId, deploymentId}` redeploys that deployment's tag and snapshot, as `Trigger=rollback`. Activity says "Rolled back booking-api to v1.4.2 (deployment of 3 Nov). Database changes were not undone."
- **When the brain restarts** with a deployment `running`, it marks it failed: "the control server restarted during this deploy; nothing changed".

- [ ] **Step 1: Write the failing tests** (fake hub):
  - `TestDeploy_OrderOfSteps` (pull, release, start, health, switch, stop)
  - `TestDeploy_ReleaseFailsNothingStarts`
  - `TestDeploy_HealthFailsOldKeepsServing`
  - `TestDeploy_GroupMovesAllToSameTag`
  - `TestDeploy_CIDoesNotIncludeStaged` (the trigger log reason "2 staged changes were not included")
  - `TestDeploy_SecondDeployQueued`
  - `TestDeploy_LogMasksSecrets` (a release command prints its env)
  - `TestRollback_RedeploysSnapshot`
  - `TestRestartMarksRunningFailed`
  - `TestChecks_MissingRequiredVariable` (message lists the names)
- [ ] **Step 2:** Run `go test ./internal/deploys/ ./internal/fleet/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. `deploy.start {groupId or serviceId, tag?}` (developer) calls `Engine.Deploy` with `IncludeStaged=true` for dashboard deploys.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: deploy engine with release step, checks and rollback`.

### Task 12: Helper deploy jobs

**Files:**
- Create: `internal/agent/jobs.go`, `internal/agent/jobs_test.go`

**Interfaces:**
- **Consumes:** Task 3 `Driver`, Task 2 `Job` and `JobResult`.
- **Produces:** `(a *Agent) RunJob(ctx, j proto.Job) proto.JobResult`:
  - **pull:** pulls with registry auth from the job.
  - **release:** `Driver.Exec`, with the output returned.
  - **start:** starts `Replicas` new copies named after the deployment.
  - **health:** checks every new copy, failing on the first that misses its timeout, with a message such as "booking-api did not answer on port 3000 within 5 min. It listens on 8080: set the port to 8080."
  - **switch:** handled by the `Desired` push; the job confirms the proxy took the new upstreams.
  - **stop:** stops the `Old` containers with their grace period.
  - Scheduled job runs are not jobs; the reconciler runs them (Task 4).
- **"Listens on" detection:** after start, read the container's listening TCP ports (`/proc/net/tcp` through `exec`, or `ss`) and report them; Task 11's check message uses this.
- **`OneCopyAtATime`:** start waits until the old copies stop, and the UI warned beforehand (Task 25).

- [ ] **Step 1: Write the failing tests** (Docker integration):
  - `TestJobs_StartHealthSwitchStop_NoDowntime` (a client hitting the route during the deploy sees no failed request)
  - `TestJobs_WrongPortMessageNamesListeningPort`
  - `TestJobs_ReleaseOutputReturned`
  - `TestJobs_OneCopyAtATime`
- [ ] **Step 2:** Run `go test ./internal/agent/ -run Jobs -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat(agent): deploy step jobs`.

### Task 13: Registries: credentials, image checks and watching

**Files:**
- Create: `internal/db/migrations/00009_integrations.sql`, `internal/registry/{creds,check,watch}.go`, `internal/integrations/store.go`, plus tests

**Interfaces:**
- **Table:** `integrations(id, workspace_id, kind text check (kind in ('registry','cloudflare')), name, meta jsonb, secret_sealed bytea, created_at, last_check_at, last_error)`.
- **Registry credentials:** `kind=registry`, with `meta {server: "ghcr.io", username}` and a sealed token. Actions:
  - `integration.registry.add {server, username, token}` (admin): tests the login before saving ("Could not sign in to ghcr.io: the token needs the read:packages scope.");
  - `integration.delete`.
- **Checks:**
  - all take `auth *proto.RegistryAuth` (the same value the brain puts in `Job.Auth` for pulls); `registry.AuthFor(ctx, q, box, wsID, image string) (*proto.RegistryAuth, error)` picks the workspace's credential for the image's registry, or nil;
  - `registry.Check(ctx, ref string, auth *proto.RegistryAuth, platform string) error`: the manifest exists and has the platform ("The image ghcr.io/org/app:v2 is built for amd64 only; this server is arm64.");
  - `registry.Tags(ctx, repo string, auth *proto.RegistryAuth) ([]string, error)`;
  - `registry.Digest(ctx, ref string, auth *proto.RegistryAuth) (string, error)`.
- **Watcher:** `registry.Watcher{…}.Run(ctx)`. Per group with `watch_pattern`, every `watch_every`:
  - a fixed tag (`latest`) deploys when the digest changes;
  - a glob pattern (`v*`) deploys the highest semver matching tag that is newer than the live one;
  - every check writes a trigger event (`outcome` one of `deployed | nothing new | ignored | failed`, with a reason);
  - registry rate-limit responses back off and are logged as "registry asked us to slow down; next check at …".

- [ ] **Step 1: Write the failing tests** (an in-process registry from go-containerregistry's `registry` package):
  - `TestCheck_PlatformMismatchMessage`
  - `TestWatch_FixedTagDeploysOnDigestChange`
  - `TestWatch_PatternPicksHighestNewer`
  - `TestWatch_IgnoredReasonLogged` ("ignored: tag v1.2 does not match v2.*")
  - `TestRegistryCredential_SealedAndTested`
- [ ] **Step 2:** Run `go test ./internal/registry/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. `go get github.com/google/go-containerregistry@latest`.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: registry credentials, checks and watching`.

### Task 14: Deploy from CI: the deploy endpoint

**Files:**
- Create: `internal/api/deploy_handlers.go`, plus tests

**Interfaces:**
- **Consumes:** Task 10 tokens, Task 11 `Engine`.
- **Produces:** `POST /api/v1/deploy` with `Authorization: Bearer <deploy or personal token>` and body `{target?: groupOrServiceId, tag: string}` (the target is implied by a deploy token):
  - it waits for the result up to 30 min: **200** `{deploymentId, status:"succeeded", url}` or **422** `{error:{code:"deploy_failed", message, detail}, deploymentId, url}`;
  - after 30 min: **202** `{deploymentId, url}`;
  - `?wait=false` returns 202 at once;
  - the trigger event names the source "CI" and, if sent, `X-Stackstead-CI-Run` (for example a GitHub run URL).
- **Webhook form** (no Authorization header): `POST /hooks/deploy/{targetId}?t=<webhook token>` with the same body. The webhook token is a deploy token, rotated with `token.rotate`.

- [ ] **Step 1: Write the failing tests:**
  - `TestDeployEndpoint_WaitsAndReturnsResult`
  - `TestDeployEndpoint_FailureIs422WithReason`
  - `TestDeployEndpoint_TokenForOtherTargetIs404`
  - `TestDeployEndpoint_ChangesOnlyImage`
  - `TestWebhook_RotatedTokenStopsWorking`
- [ ] **Step 2:** Run `go test ./internal/api/ -run Deploy -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: deploy endpoint for CI (closes #32)`.

### Task 15: Environments: add by copying, and promote

**Files:**
- Modify: `internal/projects/actions.go`, `internal/deploys/engine.go`, plus tests

**Interfaces:**
- **`environment.copy {fromEnvironmentId, name, serverId}`** (admin):
  - copies services, groups and settings;
  - copies variable **names**, with values carried over only for non-secret variables (secrets are marked "set this in staging");
  - creates new, empty databases (Task 16);
  - creates new temporary addresses (Task 19).
- **`deploy.promote {fromServiceId or fromGroupId, toEnvironmentId}`** (developer): deploys the exact live **digest** of the source into the matching services by name, as `Trigger=promote`. Activity says "Promoted booking-api v2.3.1 from staging to production".

- [ ] **Step 1: Write the failing tests:**
  - `TestEnvironmentCopy_SecretsNotCopied`
  - `TestPromote_UsesDigestNotTag`
  - `TestPromote_MatchesServicesByName` (a missing match: "production has no service called media-worker")
- [ ] **Step 2:** Run `go test ./internal/projects/ ./internal/deploys/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: copy environments and promote versions`.

## Part D: Databases, tunnel, command-line tool

### Task 16: Managed PostgreSQL and Redis

**Files:**
- Create: `internal/databases/{engines,actions}.go`, plus tests

**Interfaces:**
- **Databases are `services` rows with `kind='database'`.** `settings.database` holds `{engine: postgres|redis|mariadb, version, image, extensions[], redis{maxmemoryBytes, policy, persistence: none|rdb|aof}, allowDeveloperTunnel bool}`.
- **`database.create {environmentId, name, engine, version, extensions?, redis?}`** (admin):
  - generates a 32-character password (a sealed variable of the database service);
  - creates a volume `ss-db-<shortID>`;
  - the `Desired` has one copy, `OneCopyAtATime` and no route;
  - the health check is `pg_isready` or `redis-cli ping`.
- **`database.link {databaseId, serviceIds}`:** adds **automatic** variables to the linked services:
  - `DATABASE_URL=postgresql://app:<pw>@<name>:5432/app` (or `REDIS_URL=redis://:<pw>@<name>:6379/0`);
  - with several links of the same engine, names get a suffix from the database name (`DATABASE_URL_ANALYTICS`).
- **Upgrades:** `database.upgrade {databaseId, version}` (owner) refuses a major PostgreSQL change ("Major version upgrades need a dump and restore; they come with backups in Phase 4").
- **Stretch goals** (design 7): MariaDB, and public database access (a dedicated port with TLS required, an optional IP allowlist and a reachability self-test). Each is built only after Tasks 1–27 are done; otherwise it gets its own issue in the Phase 2 milestone (status `status: deferred`).
- **Usage:** the database page shows restarts, logs (Task 23) and current CPU and memory from `Actual`.

- [ ] **Step 1: Write the failing tests:**
  - `TestDatabaseCreate_PasswordSealedAndOneCopy`
  - `TestLink_AddsAutomaticURL`
  - `TestLink_TwoPostgresGetSuffixedNames`
  - `TestRedis_PolicyAndPersistenceInCommand`
  - `TestUpgrade_RefusesMajorPostgres`
  - Docker integration: `TestPostgres_AppConnectsByName`
- [ ] **Step 2:** Run `go test ./internal/databases/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: managed PostgreSQL and Redis`.

### Task 17: Database tunnel

**Files:**
- Create: `internal/agent/tunnel.go`, `internal/fleet/tunnel.go`, `internal/api/tunnel_handlers.go`, plus tests

**Interfaces:**
- **Brain:** `GET /api/v1/workspaces/{ws}/databases/{id}/tunnel` upgrades to WebSocket. Bearer personal token or session. The permission rule is in Global Constraints.
  - The brain sends `TunnelOpen{StreamID, ServiceID, Port}` to the database's helper and relays binary frames both ways.
  - Activity on open: "Opened a database tunnel to orders-db (from 203.0.113.7)"; on close, it records the duration.
- **Helper:** on `TunnelOpen`, dials the database container on the environment network at the port, and copies bytes. On close or error, it sends `TunnelClose{Reason}`.
- **Limits:** 8 h maximum, 30 min idle, 4 open tunnels per person.

- [ ] **Step 1: Write the failing tests:**
  - `TestTunnel_DeveloperRefusedUnlessAllowed`
  - `TestTunnel_BytesRoundTrip` (a fake helper echo)
  - `TestTunnel_IdleClose`
  - `TestTunnel_LoggedInActivity`
  - Docker integration: `TestTunnel_PsqlThroughTunnel`
- [ ] **Step 2:** Run `go test ./internal/fleet/ ./internal/agent/ ./internal/api/ -run Tunnel -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: database tunnel`.

### Task 18: The `stackstead` command-line tool

**Files:**
- Create: `cmd/stackstead/{main,login,deploy,db}.go`, plus tests
- Modify: `tools/task/release.go` and `.github/workflows/release.yml` (CLI builds for linux, darwin and windows on amd64 and arm64, named `stackstead-cli-<os>-<arch>[.exe]`)

**Interfaces:**
- **`stackstead login --url https://… --token ss_p_…`:** stores the URL and token in the user config folder (`os.UserConfigDir()/stackstead/config.json`, 0600). The token is created in Settings, API tokens.
- **`stackstead deploy --target <id> --tag v2.3.1 [--no-wait]`:** calls Task 14. The exit code is 0 on success and 1 on failure, printing the message and deployment URL. It reads `STACKSTEAD_URL` and `STACKSTEAD_TOKEN` from the environment for CI.
- **`stackstead db connect <database name or id> [--port 5432]`:** opens a local listener (default: the engine's port, or the next free port) and prints:

  ```text
  Connected to orders-db (PostgreSQL 18). Use: postgresql://app:<password>@localhost:5432/app
  Press Ctrl+C to close.
  ```

  The password appears only if the person may reveal it; otherwise it prints "<ask an admin for the password>".

- [ ] **Step 1: Write the failing tests:**
  - `TestDeployCommand_ExitCodeFollowsResult` (httptest server)
  - `TestLogin_ConfigFileMode0600` (non-Windows)
  - `TestDbConnect_ListensAndRelays` (fake tunnel endpoint)
- [ ] **Step 2:** Run `go test ./cmd/stackstead/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass. Release builds include the CLI, and `SHA256SUMS` lists it.
- [ ] **Step 5:** Commit: `feat: stackstead command-line tool`.

## Part E: Domains

### Task 19: Temporary addresses, own domains and DNS checks

**Files:**
- Create: `internal/db/migrations/00010_domains.sql`, `internal/domains/{store,check,actions}.go`, plus tests

**Interfaces:**
- **Table:** `domains(id, workspace_id, service_id, host, kind text check (kind in ('temporary','own')), dns_managed bool, status text, cert jsonb, created_at)`.
- **Temporary address:** every app service with a port gets one on creation: `<service>-<env>.<ip-dashed>.sslip.io` (production drops `-production`), labelled "for testing".
- **`domain.add {serviceId, host, forceHTTPS?, wwwRedirect?, basicAuth?}`** (admin): validates the host and adds a route.
- **DNS check:** `domains.Check(ctx, host string, serverIPs []net.IP) Result`, with `Result{State: points-here|proxied-cloudflare|elsewhere|missing; Records []net.IP; Fix string}`.
  - The Cloudflare IP ranges are embedded from Cloudflare's published lists, refreshed by a test fixture.
  - `proxied-cloudflare` counts as OK for routing, and the UI explains the SSL mode: "If HTTPS fails, set Cloudflare's SSL/TLS mode to Full (strict)".
- **Certificate state** comes from the helper's `Actual.Certs` and is stored in `domains.cert`.

- [ ] **Step 1: Write the failing tests:**
  - `TestTemporaryAddress_Format`
  - `TestCheck_RecognisesCloudflareProxy`
  - `TestCheck_MissingRecordFixMessage` ("Add an A record for shop.example.com pointing to 203.0.113.7.")
  - `TestDomainAdd_RouteInDesired`
- [ ] **Step 2:** Run `go test ./internal/domains/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: temporary addresses, own domains and DNS checks`.

### Task 20: Cloudflare connector: DNS records and DNS-01 certificates

**Files:**
- Create: `internal/integrations/cloudflare.go`, `internal/domains/certs.go`, plus tests

**Interfaces:**
- **`integration.cloudflare.add {name, token}`** (admin): tests the token (`zones` read and `dns` edit) before saving ("This token cannot edit DNS for example.com. Create one with Zone, DNS, Edit.").
- **With a connected zone:**
  - `domain.add` creates or fixes the A and AAAA record (proxied state kept as the user chooses, default **not** proxied);
  - records Stackstead creates carry the comment "managed by Stackstead";
  - it never edits or deletes a record without that comment.
- **Certificates:** `domains.Issuer{…}.Obtain(ctx, hosts []string) (CertBundle, error)`:
  - certmagic with the libdns/cloudflare DNS-01 solver, in the brain;
  - stored sealed;
  - pushed in `ProxyConfig.Certs`;
  - renewed 30 days before expiry;
  - the workspace wildcard (`*.apps.example.com`) is supported through `workspace.set_app_domain {domain}`.

- [ ] **Step 1: Write the failing tests:**
  - `TestCloudflare_TokenScopeMessage` (httptest Cloudflare API)
  - `TestCloudflare_NeverTouchesUnmanagedRecords`
  - `TestCerts_IssuedViaDNS01AndPushed` (certmagic against a fake ACME with Pebble in Docker, or a fake issuer interface)
  - `TestWildcard_NewServicesUseIt`
- [ ] **Step 2:** Run `go test ./internal/integrations/ ./internal/domains/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. `go get github.com/libdns/cloudflare@latest`.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: Cloudflare connector and DNS-01 certificates`.

## Part F: Compose

### Task 21: Compose import

**Files:**
- Create: `internal/compose/{import,report,diff}.go`, plus tests and fixtures in `internal/compose/testdata/` (anonymised shapes: a web app behind nginx, WordPress with MariaDB, Redis, a cron sidecar and an init job)

**Interfaces:**
- **`compose.Plan(ctx, file []byte, files map[string][]byte, env string) (ImportPlan, error)`:**
  - `ImportPlan{Services []PlannedService; Databases []PlannedDatabase; Report []ReportLine}`, with `ReportLine{Level: info|warn|unsupported; Text string}`;
  - parsed with compose-go (`extends` resolved, `${VAR}` collected into `RequiredVars`, profiles listed);
  - well-known database images (`postgres`, `mariadb`, `mysql`, `redis`) are **offered** as managed databases (the person chooses);
  - `build:` adds an `unsupported` line: "web: builds its image from source. Build it in CI and use the image, or wait for Git builds (Phase 3).";
  - external networks are dropped with an `info` line;
  - pasted files become `as_file` variables;
  - nothing is dropped without a report line.
- **`compose.import {environmentId, file, files, choices}`** (developer): creates services and groups from the plan, and **stages** them; the first deploy creates them.
- **Re-import:** `compose.reimport {environmentId, file, files}` produces staged changes for the differences only.
- **The report never contains variable values.**

- [ ] **Step 1: Write the failing tests:**
  - `TestPlan_WordPressStack` (services, volumes shared, start order, the cron sidecar as an app)
  - `TestPlan_BuildIsUnsupportedWithMessage`
  - `TestPlan_DokployNetworkDropped`
  - `TestPlan_RequiredVarsCollected`
  - `TestPlan_ReportHasNoValues`
  - `TestReimport_OnlyDifferencesStaged`
- [ ] **Step 2:** Run `go test ./internal/compose/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. `go get github.com/compose-spec/compose-go/v2@latest`.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: Compose import`.

## Part G: Helpers and logs

### Task 22: Helpers update themselves

**Files:**
- Create: `internal/agent/update.go`, `internal/fleet/rollout.go`, plus tests

**Interfaces:**
- **The brain** knows its shipped helper version (the `downloads/agent-linux-<arch>` SHA-256, plus `version` from running the binary at start). For each connected helper with an older `AgentVersion`, it sends `Update{Version, URL: <ConnectURL host>/downloads/agent/linux/<arch>, SHA256}`.
- **Rollout:** 1 server first, then up to 25% at a time; it stops on any `UpdateResult{OK:false}`. An instance admin can pause or resume with `fleet.update.pause` and `fleet.update.resume`.
- **The helper:**
  1. downloads over its pinned TLS;
  2. checks the SHA-256;
  3. writes `stackstead-agent.new`;
  4. keeps `.previous`;
  5. renames, then exits with code 75 (systemd `Restart=on-failure` restarts it).
- **The guard:** on start, if `.previous` exists and no connection succeeds within 3 min, the helper restores `.previous` and exits 75. After the first successful connection, `.previous` is removed.
- **The Servers page** shows the helper version and "Update available / Updating / Updated". The server page also shows the Docker and Caddy versions (from `Hello` and `Actual`) and the services running there.

- [ ] **Step 1: Write the failing tests:**
  - `TestUpdate_ChecksumMismatchRefused`
  - `TestUpdate_GuardRestoresPrevious`
  - `TestRollout_StopsOnFailure`
  - `TestRollout_OneThenQuarter`
- [ ] **Step 2:** Run `go test ./internal/agent/ ./internal/fleet/ -run Update -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. The `install.sh` unit keeps `Restart=on-failure`, and exit code 75 counts as a failure for the restart.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: helpers update themselves in stages (closes #52)`.

### Task 23: Logs: deployment log and live service output

**Files:**
- Create: `internal/api/logs_handlers.go`, `internal/fleet/logs.go`, plus tests

**Interfaces:**
- **`GET /api/v1/workspaces/{ws}/deployments/{id}`** returns the deployment with its masked `log`. While it runs, `GET …/deployments/{id}/events` is Server-Sent Events of new log lines and step changes.
- **`GET /api/v1/workspaces/{ws}/services/{id}/logs/stream?since=…`** is Server-Sent Events:
  - the brain subscribes to the helper (`LogsSubscribe`) while at least one viewer is connected, and unsubscribes when none are;
  - lines are masked with `variables.Mask`;
  - the last 500 lines come first;
  - viewers need the developer role (spec 9: viewers cannot read logs).

- [ ] **Step 1: Write the failing tests:**
  - `TestLogsStream_ViewerForbidden`
  - `TestLogsStream_MasksSecrets`
  - `TestLogsStream_UnsubscribesWhenLastViewerLeaves`
- [ ] **Step 2:** Run `go test ./internal/api/ ./internal/fleet/ -run Logs -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** Commit: `feat: deployment logs and live service output`.

## Part H: Dashboard

All screens follow demo v4 (`docs/prototype/demo-v4`, decision 0007): copy them, then wire them to the API. Each table has loading, empty, failed and populated states; controls a role may not use are hidden. Tests use the existing `renderAt` and `mockApi` helpers.

### Task 24: Projects, environments and the new-service flow

**Files:**
- Create: `web/src/routes/projects/{ProjectsPage,ProjectPage}.tsx`, `web/src/routes/services/NewServiceDialog.tsx`, plus tests
- Modify: `web/src/router.tsx`, `web/src/shell/nav.ts` (the Ship group: Projects; the Data group: Databases)

**Interfaces:**
- **Routes:** `/w/$ws/projects`, `/w/$ws/projects/$id?env=<name>`.
- **New service:** image (with registry credential choice), name, port, environment; or **Import Compose** (Task 26); or a **database** (Task 26).
- **The project page** lists services by environment, with status dots, and shows the staged-changes bar (Task 25) for the environment.

- [ ] **Step 1: Write the failing tests:**
  - "limited member sees only assigned projects"
  - "new service from image creates and stages it"
  - "environment switcher keeps the address"
- [ ] **Step 2:** Run `npm --prefix web exec vitest run`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass, and `npm --prefix web run check` and `run typecheck` are clean.
- [ ] **Step 5:** Commit: `feat(web): projects, environments and new service`.

### Task 25: The service page

**Files:**
- Create: `web/src/routes/services/{ServicePage,OverviewTab,DeploymentsTab,LogsTab,SettingsTab,TriggerLog,StagedBar}.tsx`, plus tests

**Interfaces:**
- **Routes:** `/w/$ws/services/$id?tab=overview|deployments|logs|settings`.
- **Settings sections** (demo v4 `service-settings`):
  - source (image, tag, registry);
  - variables (three layers with source labels, secrets hidden, reveal for admins);
  - domains (temporary and own, DNS state, certificate state, "proxied through Cloudflare");
  - health check (the "stays up" fallback is marked weak), resources and copies, "one copy at a time" (with its downtime warning);
  - published ports, with "This port is open to the internet";
  - required variables, with "Upload .env.example";
  - for scheduled jobs: the schedule and its last 100 runs (exit status and output);
  - deploy behaviour (release step, registry watching, deploy token and webhook with Rotate, the CI snippet from the approved demo);
  - the trigger log;
  - the danger zone.
- **Deploy split button:** Deploy, Deploy a tag, Rollback.
- **Pre-deploy problems** are shown in the what / does it matter / what to do form, before confirming.

- [ ] **Step 1: Write the failing tests:**
  - "viewer sees no deploy or settings controls and no logs"
  - "secret variable shows set, never its value"
  - "staged bar counts and discards"
  - "deploy shows pre-deploy problems before confirming"
  - "trigger log shows why a deploy was ignored"
- [ ] **Step 2:** Run `npm --prefix web exec vitest run`. Expected: FAIL.
- [ ] **Step 3:** Implement. The live logs tab and deployment progress use `EventSource`.
- [ ] **Step 4:** Tests pass, and lint and types are clean.
- [ ] **Step 5:** Commit: `feat(web): service page`.

### Task 26: Databases, Compose import, integrations and API tokens

**Files:**
- Create: `web/src/routes/databases/{DatabasesPage,DatabasePage}.tsx`, `web/src/routes/services/ComposeImport.tsx`, `web/src/routes/settings/{IntegrationsSettings,TokensSettings}.tsx`, plus tests

**Interfaces:**
- **Databases:**
  - create;
  - link to services;
  - the connection details (password reveal for admins);
  - "Connect from your computer": the `stackstead db connect` command, with "Allow developers to connect".
- **Compose import:**
  - paste or upload the file, plus extra files;
  - the plan with report lines;
  - database choices;
  - Import (staged).
- **Settings, Integrations:** Cloudflare token and registry credentials, each with test results.
- **Settings, API tokens:** personal and deploy tokens, each shown once with Copy, and revoke.

- [ ] **Step 1: Write the failing tests:**
  - "compose import lists unsupported lines and never shows values"
  - "token shown once"
  - "developer cannot open tunnel unless allowed"
- [ ] **Step 2:** Run `npm --prefix web exec vitest run`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Tests pass, and lint and types are clean.
- [ ] **Step 5:** Commit: `feat(web): databases, Compose import, integrations and API tokens`.

## Part I: Guides and acceptance

### Task 27: Guides

**Files:**
- Create: `docs/site/src/content/docs/{run-an-app,deploy-from-ci,databases,domains,compose}.md`
- Modify: `docs/site/astro.config.mjs` (sidebar), `CHANGELOG.md`

**Interfaces:**
- Each guide follows the Phase 1 form: what you will do, steps, what you should see, and if it doesn't work.
- **`deploy-from-ci`** gives the GitHub Actions step (`curl` and `stackstead deploy`), with a deploy token as a secret, and explains registry watching as the alternative.
  - The official GitHub Action (design 8) needs a public repository of its own, which waits on the owner's decision about public code (decision 0008). File it as an issue in the Phase 2 milestone (status `status: deferred`) instead of building it.
- **`databases`** explains the release step and why migrations must work with the previous version, plus the tunnel for Claude Code or Cursor.

- [ ] **Step 1:** Write the pages, using exact copy from the code.
- [ ] **Step 2:** Run `make docs`. Expected: PASS with no broken links.
- [ ] **Step 3:** Commit: `docs: Phase 2 guides`.

### Task 28: Acceptance run on real servers

**Files:**
- Create: `docs/notes/phase-2-acceptance.md` (results, written as it runs)

- [ ] **Step 1:** Deploy the branch to the test VPS with `make deploy … VERSION=local`. Enable apps with Task 6. Add a second server.
- [ ] **Step 2:** Run design section 12, items 1–7, using anonymised sample apps in a scratch GitHub repository created by the owner (Claude does not create accounts). Record each result, with timings and screenshots:
  - **No-downtime measurement:** `while true; do curl -s -o /dev/null -w "%{http_code}\n" https://<app>; done` during each deploy. Zero non-2xx responses.
  - **Secrets check:** search the deployment logs, trigger log, Activity and API responses for each secret value. There must be none.
- [ ] **Step 3:** File an issue (with status label) for every failure. Fix blocking ones before closing Phase 2.
- [ ] **Step 4:** Commit: `docs: Phase 2 acceptance results`.
