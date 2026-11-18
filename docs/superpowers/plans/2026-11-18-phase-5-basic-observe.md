# Phase 5 Basic Observe Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The owner hears about a broken app (down, erroring, slow, crashing, stopped, a silent job, a full disk, a failed deploy or backup) by email, Telegram and a bell before a visitor does, once per problem and once when it recovers, and can open that service's charts and searchable logs from the moment it started.

**Architecture:**
- **Helpers report more.** Each 15-second report gains per-container figures, per-site figures read from Caddy's own per-host metrics, error and warning counts from the logs, and an event for each copy that died. Helpers keep each service's output in compressed day files and answer search jobs over them.
- **The control server keeps and judges.** Raw samples are rolled up into minute and hour rows (average, peak, sum) in PostgreSQL (decision 0010); a new `internal/alerts` package keeps one row per open problem and evaluates fixed rules; a new `internal/uptime` package probes every public address and takes check-ins. Messages go through the Phase 4 outbox, which gains a lease and a link to its alert.
- **The dashboard** gains Alerts (with the bell), Uptime, and a service's Metrics and searchable Logs.

**Tech Stack:** Go 1.27, PostgreSQL 18 (pgx v5, goose, next migration `00024`), Docker Engine API, Caddy 2.11.7 admin metrics (Prometheus text), `compress/gzip`, `robfig/cron/v3`; React 19, TanStack Router and Query, shadcn/ui on Base UI, Tailwind 4, vitest with Testing Library (`web/src/test/app.tsx`: `mockApi`, `renderAt`, `ME`), the existing chart parts (`web/src/components/ui/chart.tsx`).

**Spec:** `docs/superpowers/specs/2026-11-18-phase-5-basic-observe-design.md` ("the design"), on top of the platform spec sections 5.6 and 5.9. References: `docs/notes/phase-5-references.md`. Drawings: `redesign/v3/alerts.html`, `alerts-history.html`, `alert-states.html`, `bell.html`, `service-metrics.html`, `service-logs.html`, `uptime.html`, `uptime-check.html`, `uptime-states.html`, `metrics.html` (server charts only). Executors read the design, and open each named drawing before its task.

## Global Constraints

- Phase 1 to 4 constraints apply: one write path through `actions.Registry.Execute`; workspace and project scoping, "not found" across them; `message` and `detail` on errors; source comments on every file and export; Conventional Commits; no em dashes anywhere a person reads; show only what exists.
- **Rules and trigger points are fixed** (design section 7), copied exactly:
  - Site down: 2 failed checks in a row, the second a re-check 30 s after the first; clears on 1 good check; Outage.
  - Errors: over 5% of requests 5xx for 5 minutes with at least 20 requests; clears under 2% for 5 minutes; Outage.
  - Slow: median over 3 s for 10 minutes with at least 20 requests; clears under 1.5 s for 10 minutes; Action needed.
  - Crashing: 3 deaths of a service's copies in 15 minutes; clears after 15 minutes without one; Outage.
  - Stopped: no running copy for 3 minutes, outside a deploy; clears when one runs; Outage.
  - Server not reporting: no report for 5 minutes; Outage.
  - Disk filling: over 85%, clears under 80%, Action needed. Disk nearly full: over 95%, clears under 90%, Outage.
  - Deploy failed (clears with the next success), scheduled run failed or missed (schedule plus 10 minutes), check-in missed or failed: Action needed. Certificate under 14 days: Advisory. Backups (Phase 4 rules): Action needed.
- **Messages:** once on opening, at most once a day while open, once on resolving with how long it lasted. An opening message not yet sent when the alert resolves is dropped, and so is its recovery.
- **The control-server gate:** while the control server cannot reach the internet (checked every minute against two well-known addresses), or more than half of a workspace's servers stopped reporting in the same minute, Site down, Server not reporting, Stopped and Crashing wait, and services show as unknown. A cut over 10 minutes sends one "lost its connection" message to the installation's channels afterwards.
- **During a deploy**, a service's Stopped, Crashing and Errors rules wait until it ends.
- Charts: raw 15 s samples 2 hours; minute rows 7 days; hour rows 30 days; at most 120 points per chart; gaps stay gaps.
- Logs: per service per day gzip files under `/var/lib/stackstead/logs/<service id>/`, 14 days, 500 MB uncompressed a day per service (then one notice line and drop until midnight); search needs a time range, returns at most 500 lines a page, stops after 10 s saying how far it got; "around" is 50 lines each side. Search text never reaches a command line.
- Uptime: every 60 s from the control server, `GET /` (or the admin's path) with a 10 s limit, redirects not followed; up is any answer below 500 (and the expected word, when set); results 7 days, daily rows 90 days; certificates read daily; at most 500 addresses a minute.
- Check-ins: URL `https://<control>/c/<token>`, `/fail` reports failure; rhythm every N minutes or a daily time with a time zone; grace default 10% of the rhythm, at least 5 minutes; missed runs while the control server was down count as one.
- Who: everyone sees alerts, uptime and charts; developers and above read logs and snooze; admins mute, edit a check's path and word, and make check-ins.
- Commit every task on main; push only when the owner asks. One GitHub issue per task (`task` label, `status:` label, milestone "Phase 5: Basic observe"); close it with the commit.

## Review Focus

1. **The control server loses the internet for 5 minutes, then 12:** no Site down, Server not reporting, Stopped or Crashing alerts; one "lost its connection" message after the 12-minute cut; charts have no gap. Pinned in Task 8.
2. **A worker that exits at once, replaced again and again by the helper:** one "Crashing" alert though each copy is new and Docker's restart count stays low. Pinned in Tasks 2 and 8.
3. **A deploy that restarts a service:** no Stopped, Crashing or Errors alert during it; a deploy that fails raises "Deploy failed" once. Pinned in Task 8.
4. **A problem that clears before its message is sent, or flaps around a threshold:** no message for it; a value hovering between the fire and clear points does not reopen. Pinned in Tasks 7 and 8.
5. **A log search for text with shell or regex characters (`'; rm -rf /`, `.*`, `$(x)`):** matched literally, never run, never a regex. Pinned in Task 5.

---

### Task 1: Metric roll-ups and decision 0010

**Files:**
- Create: `internal/db/migrations/00024_observe_metrics.sql`, `internal/metrics/rollup.go`, `internal/metrics/rollup_test.go`, `docs/decisions/0010-metrics-storage.md`
- Modify: `internal/metrics/query.go`, `internal/metrics/ingest.go`, `cmd/brain/serve.go` (`prune`)

**Interfaces:**
- Produces:
  - Tables: `container_samples(service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes, net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps, pk(service_id, at, server_id))`, `site_samples(host, service_id, server_id, at, requests, r2xx, r3xx, r4xx, r5xx, p50_ms, p95_ms, pk(host, server_id, at))`, `metric_rollups(step int /* 60 or 3600 */, kind text /* server|container|site */, subject text /* server or service id, or host */, name text, at timestamptz, avg double precision, peak double precision, sum double precision, pk(step, kind, subject, name, at))`.
  - `metrics.Names`: server `cpu`, `mem`, `disk`, `load1`, `net_rx`, `net_tx`; container `cpu`, `mem`, `net_rx`, `net_tx`, `disk_read`, `disk_write`; site `requests`, `r4xx`, `r5xx`, `p50_ms`, `p95_ms`.
  - `metrics.Rollup(ctx, q, now time.Time) error`: folds finished minutes of raw rows into step-60 rows and finished hours of step-60 into step-3600; idempotent (upsert).
  - `metrics.Points(ctx, q, kind, subject string, names []string, r Range, now time.Time) (Chart, error)`; `Chart{Times []time.Time; Avg, Peak, Sum map[string][]*float64}`; picks step 60 for 1 h, 6 h, 24 h and 3600 for 7 d, 30 d, at most 120 buckets.
  - Retention: raw 2 h, step 60 7 days, step 3600 30 days (`metrics.Prune`).
  - The migration backfills `metric_rollups` from existing `server_metrics` (minute and hour rows) before raw retention shortens.

- [ ] **Step 1: Write the failing tests** (testcontainers): `TestRollupKeepsPeak` (four 15 s server samples 10, 90, 20, 30 in one minute give avg 37.5, peak 90); `TestRollupSumsCounts` (site requests 5, 7 give sum 12); `TestRollupIsIdempotent`; `TestPointsAtMost120` (each range); `TestPointsLongRangeUsesHours`; `TestGapStaysGap` (a missing minute is nil); `TestBackfillFromServerMetrics` (rows inserted before the migration's Up appear as roll-ups: run the migration on a database seeded at 00023).
- [ ] **Step 2: Run** `go test ./internal/metrics/`. Expected: FAIL, missing.
- [ ] **Step 3: Implement**, rewrite `Query` and the server chart handler to read roll-ups (the handler's JSON gains `peak` per series), write decision 0010 (PostgreSQL with minute and hour roll-ups; why not a time-series database; numbers).
- [ ] **Step 4: Run** `go test ./internal/metrics/ ./internal/api/ ./cmd/brain/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(metrics): minute and hour roll-ups with the peak (decision 0010)`.

### Task 2: Container figures and deaths from the helper

**Files:**
- Modify: `proto/proto.go` (`Metrics`), `internal/agent/collector.go`, `internal/agent/run.go`, `internal/agent/reconcile.go` (`Heal`), `internal/agent/docker/driver.go` (`Usage` or a new stats call, `ExitCode`), `internal/fleet/hub.go`, `internal/metrics/ingest.go`
- Test: `internal/agent/collector_test.go`, `internal/agent/reconcile_test.go`, `internal/fleet/hub_test.go`, `internal/metrics/metrics_test.go`

**Interfaces:**
- Produces:
  - `proto.Metrics` gains `Containers []ContainerSample`, `Sites []SiteSample` (Task 3), `Deaths []Death`, `LogCounts []LogCount` (Task 4), all `omitempty`.
  - `proto.ContainerSample{ServiceID string; CPUPct float64; MemBytes, MemLimitBytes int64; NetRxBps, NetTxBps, DiskReadBps, DiskWriteBps uint64}`: one per service (its copies summed).
  - `proto.Death{ServiceID, Container string; At time.Time; ExitCode int}`.
  - The reconciler records a death when it replaces a stopped copy (exit code from inspect) and when a copy's `RestartCount` rose since the last look; `Reconciler.TakeDeaths() []proto.Death` drains them into the next report.
  - The brain's hub stores container samples in `container_samples` and deaths in a new table `service_deaths(service_id, server_id, at, exit_code, container)` (in 00025).

- [ ] **Step 1: Write the failing tests:** `TestHealRecordsDeathWithExitCode` (fake driver: a stopped current copy is replaced; one death with its exit code); `TestRestartCountRiseIsADeath` (restarts 2 then 4: two deaths); `TestSampleCarriesContainers` (two copies of a service summed); `TestHubStoresContainerSamplesAndDeaths`.
- [ ] **Step 2: Run** `go test ./internal/agent/ ./internal/fleet/`. Expected: FAIL.
- [ ] **Step 3: Implement** (migration `00025_observe_deaths.sql`); container figures from the Docker stats API (one-shot per running copy, CPU % against its limit or the server's cores).
- [ ] **Step 4: Run** `go test ./internal/agent/... ./internal/fleet/ ./internal/metrics/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): container figures and each copy that died, in every report`.

### Task 3: Site figures from Caddy

**Files:**
- Create: `internal/agent/sitemetrics.go`, `internal/agent/sitemetrics_test.go`, `internal/agent/testdata/caddy-metrics.txt`
- Modify: `internal/agent/proxy.go` (`buildCaddyConfig`: per-host metrics on both servers), `internal/agent/run.go`, `internal/fleet/hub.go`

**Interfaces:**
- Produces: `agent.SiteReader{Fetch func(ctx) (io.ReadCloser, error)}` (default: GET `http://127.0.0.1:2019/metrics`); `(s *SiteReader) Read(ctx, hostToService map[string]string) ([]proto.SiteSample, error)`: parses the Prometheus text for `caddy_http_requests_total`, `caddy_http_request_duration_seconds` (histogram) per `host` and `code`, turns counters into deltas since the last read (a counter that fell is a Caddy restart: that interval is skipped), and estimates p50 and p95 from the histogram buckets of the interval; hosts not in the map are dropped. `proto.SiteSample{Host, ServiceID string; Requests, R2xx, R3xx, R4xx, R5xx int64; P50Ms, P95Ms float64}`.

- [ ] **Step 1: Write the failing tests:** `TestCaddyConfigEnablesPerHostMetrics`; `TestSiteReaderDeltas` (two reads of the fixture with counts raised: the deltas); `TestSiteReaderCounterResetSkipsInterval`; `TestSiteReaderPercentiles` (a histogram with all requests under 0.1 s gives p50 under 100 ms); `TestSiteReaderDropsUnknownHosts`.
- [ ] **Step 2: Run** `go test ./internal/agent/ -run 'Site|CaddyConfig'`. Expected: FAIL.
- [ ] **Step 3: Implement**; the fixture is real Caddy 2.11 output (copy one from a running Caddy with per-host metrics, trimmed).
- [ ] **Step 4: Run** `go test ./internal/agent/... ./internal/fleet/ ./internal/metrics/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): requests, errors and response times per site, from Caddy`.

### Task 4: Logs kept on each server

**Files:**
- Create: `internal/agent/logstore.go`, `internal/agent/logstore_test.go`, `internal/agent/loglevel.go`, `internal/agent/loglevel_test.go`
- Modify: `internal/agent/logs.go`, `internal/agent/run.go`

**Interfaces:**
- Produces: `agent.LogStore{Root string; Now func() time.Time; DailyCap int64}`; `(s *LogStore) Write(serviceID string, l proto.LogLine) error` (appends to `<root>/<service>/<YYYY-MM-DD>.log.gz` as one JSON line `{"t","c","s","x"}` per log line; past the cap writes one notice line once and drops until midnight); `(s *LogStore) Prune(keep time.Duration)`; `(s *LogStore) Counts() []proto.LogCount` (errors and warnings per service per minute since the last call); `agent.Level(text string) string` ("error", "warn" or ""), matching `ERROR`, `ERR `, `level=error`, `"level":"error"`, `Exception`, `panic:`, `Traceback`, `FATAL` for error and `WARN`, `WARNING`, `level=warn` for warn, case-insensitive word matches. A follower per running service (reusing `FollowLogs`' scan) writes every line, resuming from the newest stored time after a helper restart. `proto.LogCount{ServiceID string; Minute time.Time; Errors, Warns int}`.

- [ ] **Step 1: Write the failing tests:** `TestLevelGuess` (table of 12 lines); `TestLogStoreWritesDayFiles` (two days, two files, readable gzip); `TestLogStoreDailyCap` (one notice line, then drops until the next day); `TestLogStorePrune14Days`; `TestCountsPerMinute`; `TestFollowerResumesWithoutDuplicates` (restart: lines after the last stored time only).
- [ ] **Step 2: Run** `go test ./internal/agent/ -run 'Level|LogStore|Counts|Follower'`. Expected: FAIL.
- [ ] **Step 3: Implement** (gzip members appended per flush, flushed every second; a reader handles a file still being written).
- [ ] **Step 4: Run** `go test ./internal/agent/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): keep each service's output 14 days on its server`.

### Task 5: Log search and "around" on the helper and the control server

**Files:**
- Create: `internal/agent/logsearch.go`, `internal/agent/logsearch_test.go`, `internal/api/logsearch_handlers.go`, `internal/api/logsearch_handlers_test.go`
- Create: `internal/db/migrations/00026_log_counts.sql`
- Modify: `proto/apps.go` (job kinds), `internal/agent/jobs.go`, `internal/fleet/hub.go` (log counts)

**Interfaces:**
- Produces: `proto.JobLogSearch = "logSearch"`, `proto.JobLogAround = "logAround"`; `Job.Logs *LogQuery{ServiceID string; From, To time.Time; Text, Level string; Cursor string; Limit int; Around string /* a line's cursor */}`; `JobResult.Logs *LogPage{Lines []proto.LogLine (with Level and Cursor); Next, Prev string; Partial bool; ReadUntil time.Time}`. Text is matched with `strings.Contains` on lower-cased text: never a regex, never a shell. The brain stores `LogCounts` in `log_counts(service_id, minute, errors, warns)` (kept 14 days).
- API (developers and above, viewers refused as today): `GET /api/v1/workspaces/{ws}/services/{id}/logs?from=&to=&q=&level=&cursor=`, `GET .../logs/around?cursor=`, `GET .../logs/counts?range=`.

- [ ] **Step 1: Write the failing tests:** `TestSearchTextIsLiteral` (lines containing `.*`, `$(x)`, `'; rm -rf /` found only by that exact text; `.*` does not match everything); `TestSearchNeedsRange`; `TestSearchPagesAt500`; `TestSearchStopsAfter10Seconds` (a slow reader: `Partial` and `ReadUntil`); `TestAround50EachSide`; API: `TestLogsRefusedForViewer`, `TestLogCountsHistogram`.
- [ ] **Step 2: Run** `go test ./internal/agent/ -run Search ./internal/api/ -run Logs`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/agent/... ./internal/api/ ./internal/fleet/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(logs): search a service's logs and read the lines around one`.

### Task 6: Service charts API

**Files:**
- Create: `internal/api/service_metrics_handlers.go`, `internal/api/service_metrics_handlers_test.go`

**Interfaces:**
- Consumes: `metrics.Points` (Task 1).
- Produces: `GET /api/v1/workspaces/{ws}/services/{id}/metrics?range=` (any member who sees the project): `{range, stepSeconds, times, cpu{avg,peak}, mem{avg,peak}, memLimitBytes, requests{sum}, r4xx{sum}, r5xx{sum}, p50Ms{avg}, p95Ms{avg,peak}, deaths[{at, exitCode}]}`; a service with no site has no request series.

- [ ] **Step 1: Write the failing tests:** `TestServiceMetricsShape`; `TestServiceMetricsHiddenProject` (not found); `TestServiceMetricsDeaths`.
- [ ] **Step 2: Run** `go test ./internal/api/ -run ServiceMetrics`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): a service's charts`.

### Task 7: The alerts engine and the outbox lease

**Files:**
- Create: `internal/db/migrations/00027_alerts.sql`, `internal/alerts/alerts.go`, `internal/alerts/messages.go`, `internal/alerts/alerts_test.go`, `internal/alerts/actions.go`
- Modify: `internal/notify/outbox.go`, `internal/notify/backups.go`, `internal/notify/channels_test.go`

**Interfaces:**
- Produces:
  - Tables: `alerts(id, workspace_id null, kind, subject_kind, subject_id, severity, state /* open|resolved */, opened_at, last_sent_at, resolved_at, snoozed_until, what, matters, todo, detail, link, unique open per (workspace_id, kind, subject_id))`, `alert_mutes(workspace_id, kind, subject_id)`; `notification_outbox` gains `alert_id null`, `role text /* opened|reminder|resolved */`, `lease_until timestamptz`.
  - `alerts.Engine{Pool; Notify *notify.Deps; Now func() time.Time; Logf}`; `(e *Engine) Raise(ctx, a Alert) error` (opens, or reminds once a day, or does nothing while snoozed or muted); `(e *Engine) Clear(ctx, ws *uuid.UUID, kind string, subject uuid.UUID) error` (resolves with "back after N"); `Alert{WorkspaceID *uuid.UUID; Kind, SubjectKind string; SubjectID uuid.UUID; Name string; Severity string; What, Matters, Todo, Detail, Link string}`; kinds as constants (`KindSiteDown`, `KindErrors`, `KindSlow`, `KindCrashing`, `KindStopped`, `KindServerSilent`, `KindDiskFilling`, `KindDiskFull`, `KindDeployFailed`, `KindRunFailed`, `KindRunMissed`, `KindCheckinMissed`, `KindCertExpiring`, `KindBackupFailing`, `KindBackupLate`, `KindStorageFull`, `KindPlatformBackup`, `KindControlOffline`).
  - `notify.Deps.EnqueueFor(ctx, q, ws *uuid.UUID, m Message, alertID uuid.UUID, role string) error`; `Deliver` takes a lease (`update ... set lease_until = now()+1m where id = (select ... for update skip locked)`), skips an `opened` or `reminder` row whose alert has resolved, and a `resolved` row whose `opened` row was skipped or never sent; retries stay as Phase 4.
  - Actions: `alert.snooze` (developer; `{id, until: "1h"|"1d"|"resolved"}`), `alert.mute` and `alert.unmute` (admin; `{kind, subjectId}`).
  - `notify.Backups` becomes a thin adapter onto `Engine.Raise` and `Clear` (same wording); 00027 copies each open backup problem in `notification_state` into an open alert, then drops `notification_state`.

- [ ] **Step 1: Write the failing tests:** `TestRaiseOpensOnce`; `TestReminderAtMostDaily`; `TestClearSaysHowLong` ("back after 12 minutes"); `TestResolvedBeforeSentSendsNothing`; `TestSnoozeStopsMessagesNotTheAlert`; `TestMuteStopsTheRuleForOneService`; `TestLeasePreventsDoubleSend` (two `Deliver` at once, one send); `TestDeliverRetriesKept`; `TestBackupsAdapterKeepsWording` (the Phase 4 notify tests pass against the adapter).
- [ ] **Step 2: Run** `go test ./internal/alerts/ ./internal/notify/`. Expected: FAIL.
- [ ] **Step 3: Implement**; wire `alerts.Engine` in `cmd/brain/serve.go`, and the backups and platform notifiers through it.
- [ ] **Step 4: Run** `go test ./internal/alerts/ ./internal/notify/ ./internal/backups/ ./cmd/brain/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(alerts): one alert per problem, reminded daily, resolved with how long`.

### Task 8: The rules

**Files:**
- Create: `internal/alerts/rules.go`, `internal/alerts/rules_test.go`, `internal/alerts/gate.go`, `internal/alerts/gate_test.go`
- Modify: `internal/deploys/engine.go` (a deploy-failed and deploy-succeeded hook; a "deploying now" query), `internal/deploys/engine.go` `recordRun` (run failed hook), `cmd/brain/serve.go`

**Interfaces:**
- Consumes: Tasks 1, 2, 3, 7; `deploys.Engine.Actual`.
- Produces:
  - `alerts.Rules{E *Engine; Actual func(server uuid.UUID) (proto.Actual, bool); Deploying func(ctx, service uuid.UUID) bool; Gate *Gate; Now func() time.Time}`; `(r *Rules) Tick(ctx) error` every 30 s evaluating Errors and Slow (step-60 site roll-ups over the window), Crashing (`service_deaths` in 15 minutes), Stopped (no running copy in `Actual` for 3 minutes, tracked per service), Server not reporting (`servers.last_seen_at`), Disk filling and nearly full (latest server sample), Scheduled run missed (each scheduled service's last run against its cron plus 10 minutes), each with the fire and clear points of Global Constraints.
  - Hooks: `alerts.OnDeployFailed(ws, service, deployment, step, reason)`, `OnDeploySucceeded(ws, service)`, `OnRunFinished(ws, service, outcome, exitCode)`.
  - `alerts.Gate{Probe func(ctx) bool /* reaches two well-known addresses */}`; `(g *Gate) Tick(ctx)` every minute; `(g *Gate) Open(ws uuid.UUID) bool` (false while the control server is cut off, or over half the workspace's servers went silent in the same minute); on reconnect after a cut over 10 minutes, raises and at once clears `KindControlOffline` to the installation's channels.
  - Messages in the design's form for every kind (exact words in `messages.go`, each with a link: logs at the moment it started for Errors, Crashing, Stopped and Deploy failed).

- [ ] **Step 1: Write the failing tests** (fake clock, seeded roll-ups and states): `TestErrorsFiresAfter5Minutes`; `TestErrorsNeeds20Requests`; `TestErrorsClearsUnder2Percent` and `TestHoveringDoesNotReopen` (4%, 6%, 4%: one alert, no flap); `TestSlowFiresAndClears`; `TestCrashingCountsDeathsNotRestarts` (3 deaths of fresh copies; Review Focus 2); `TestStoppedAfter3Minutes`; `TestNoStoppedCrashingErrorsDuringDeploy` (Review Focus 3); `TestDeployFailedOnceThenClears`; `TestServerSilentAfter5Minutes`; `TestDiskHysteresis` (86, 82, 86: one alert; 79: clears); `TestRunMissed`; `TestGateHoldsDuringCut` and `TestGateHoldsWhenHalfGoSilent` and `TestControlOfflineMessageAfter10Minutes` (Review Focus 1).
- [ ] **Step 2: Run** `go test ./internal/alerts/`. Expected: FAIL.
- [ ] **Step 3: Implement** and wire `Rules` and `Gate` in serve.go.
- [ ] **Step 4: Run** `go test ./internal/alerts/ ./internal/deploys/ ./cmd/brain/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(alerts): the core rules, held while the control server is cut off`.

### Task 9: Uptime checks

**Files:**
- Create: `internal/uptime/checks.go`, `internal/uptime/prober.go`, `internal/uptime/certs.go`, tests beside them; migration `00028_uptime.sql` for `uptime_checks(id, workspace_id, service_id, address, path, word, created_at)`, `uptime_results(check_id, at, up, status, ms, error)`, `uptime_days(check_id, day, up_share, slowest_ms)`, `uptime_incidents(check_id, started_at, ended_at, cause)`

**Interfaces:**
- Consumes: `domains.OfService`, `domains.Temporary`; `alerts.Engine`, `alerts.Gate`.
- Produces: `uptime.Sync(ctx, q) error` (one check per own domain of every app, or its temporary address when it has none; added and removed with addresses; path and word kept); `uptime.Prober{Pool; Client *http.Client; Gate; Alerts; Now}`; `(p *Prober) Tick(ctx)` (every 60 s, at most 500 checks, concurrency 20; a first failure schedules a re-check 30 s later; 2 in a row open Site down; 1 good closes it; skipped entirely while the gate is closed, recording "could not check"); `uptime.CertCheck(ctx)` daily (Advisory under 14 days); roll-up to `uptime_days` and pruning (7 days of results, 90 days of days). Action `uptime.check.set` (admin; `{id, path, word}`).

- [ ] **Step 1: Write the failing tests** (httptest servers): `TestSyncFollowsAddresses`; `TestUpBelow500`; `TestDownNeedsTwoFailures` (re-check after 30 s); `TestRedirectNotFollowed` (a 301 is up); `TestWordMissingIsDown`; `TestTimeoutIsDown` (10 s, fake slow server with a short test limit); `TestGateClosedChecksNothing`; `TestDailyRollup`; `TestCertUnder14DaysIsAdvisory` (a test server with a 10-day certificate).
- [ ] **Step 2: Run** `go test ./internal/uptime/`. Expected: FAIL.
- [ ] **Step 3: Implement** and start the prober in serve.go.
- [ ] **Step 4: Run** `go test ./internal/uptime/ ./cmd/brain/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(uptime): every public address checked every minute`.

### Task 10: Check-ins and scheduled runs

**Files:**
- Create: `internal/uptime/checkins.go`, `internal/uptime/checkins_test.go`, `internal/api/checkin_handlers.go`; migration `00029_checkins.sql` for `checkins(id, workspace_id, service_id, name, every_minutes, daily_at, time_zone, grace_minutes, token_hash, last_ok_at, last_fail_at, created_at)`, `checkin_events(checkin_id, at, ok)`

**Interfaces:**
- Produces: actions `checkin.save` (admin; returns the URL with a new token once and on renew), `checkin.renew`, `checkin.delete`; public route `GET|POST /c/{token}` and `/c/{token}/fail` (no session; token compared by hash; rate-limited per token to 1 a second); `uptime.CheckinTick(ctx)` every minute: missed when no good call within rhythm plus grace (grace default `max(10% of rhythm, 5 min)`), failed on `/fail`; resolved by the next good call; missed periods while the control server was down merged into one. The token is a 32-byte random value, shown as base64url.

- [ ] **Step 1: Write the failing tests:** `TestCheckinGoodCallResolves`; `TestCheckinMissedAfterGrace`; `TestCheckinGraceDefault`; `TestCheckinDailyWithTimeZone`; `TestCheckinFailCall`; `TestMissedDuringDowntimeCountsOnce`; `TestCheckinWrongTokenNotFound`; `TestCheckinRateLimited`.
- [ ] **Step 2: Run** `go test ./internal/uptime/ -run Checkin ./internal/api/ -run Checkin`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same and `go test ./internal/alerts/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(uptime): check-ins for jobs that run inside an app`.

### Task 11: Alerts, uptime and check-ins API

**Files:**
- Create: `internal/api/alert_handlers.go`, `internal/api/uptime_handlers.go`, tests beside them
- Modify: `internal/api/router.go`

**Interfaces:**
- Produces: `GET .../alerts?state=open|resolved&limit=` (visible projects only; server alerts for everyone in the workspace), `POST .../alerts/{id}/snooze`, `POST .../alerts/mute`, `DELETE .../alerts/mute`, `GET .../alerts/count` (for the bell); `GET .../uptime` (checks with state and 90 daily rows), `GET .../uptime/{id}` (results, incidents), `PUT .../uptime/{id}`; `GET|POST .../checkins`, `POST .../checkins/{id}/renew`, `DELETE .../checkins/{id}`.

- [ ] **Step 1: Write the failing tests:** `TestAlertsHideOtherProjects`; `TestSnoozeNeedsDeveloper`; `TestMuteNeedsAdmin`; `TestUptimeList`; `TestCheckinTokenShownOnce`.
- [ ] **Step 2: Run** `go test ./internal/api/ -run 'Alert|Uptime|Checkin'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): alerts, uptime and check-ins`.

### Task 12: Alerts and the bell

**Files:**
- Create: `web/src/api/alerts.ts`, `web/src/routes/alerts/AlertsPage.tsx`, `web/src/shell/Bell.tsx`, tests beside them
- Modify: `web/src/shell/nav.ts` (a Monitoring group: Alerts, Uptime), `web/src/shell/shell.tsx` (the bell in `TopBar` before `AccountMenu`), `web/src/router.tsx`, `web/src/routes/home/attention.ts`, `web/src/routes/HomePage.tsx`

**Interfaces:**
- Produces: `/w/$ws/alerts` (open) and `/w/$ws/alerts/history`; the bell shows the open count (Outage in the error tone) and the latest five, polling every 30 s; Home's "needs attention" lists open alerts first (backup items now come from alerts, not coverage).

- [ ] **Step 1: Write the failing tests:** `open alerts show what, matters and todo with a link`; `snooze is offered to developers, not viewers`; `mute is offered to admins only`; `the bell counts open alerts`; `home lists open alerts first`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/routes/alerts src/shell src/routes/home.test.tsx`. Expected: FAIL.
- [ ] **Step 3: Implement** from `alerts.html`, `alerts-history.html`, `alert-states.html`, `bell.html`.
- [ ] **Step 4: Run** the web suite (`--testTimeout=30000`), typecheck and check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): alerts and the bell`.

### Task 13: Uptime and check-ins screens

**Files:**
- Create: `web/src/api/uptime.ts`, `web/src/routes/uptime/UptimePage.tsx`, `web/src/routes/uptime/CheckPage.tsx`, `web/src/routes/uptime/Checkins.tsx`, tests beside them
- Modify: `web/src/router.tsx`

**Interfaces:**
- Produces: `/w/$ws/uptime` (every check, its state, 90 daily bars), `/w/$ws/uptime/$id` (results, incidents, path and word for admins), check-ins (list, add with rhythm and grace, the URL shown once with a copy button and a `curl` example, renew, delete).

- [ ] **Step 1: Write the failing tests:** `uptime lists checks with 90 bars`; `a check's path and word are for admins`; `a new check-in shows its URL once`; `a missed check-in shows as missed`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/routes/uptime`. Expected: FAIL.
- [ ] **Step 3: Implement** from `uptime.html`, `uptime-check.html`, `uptime-states.html`.
- [ ] **Step 4: Run** the web suite, typecheck and check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): uptime checks and check-ins`.

### Task 14: A service's Metrics and Logs, and server peaks

**Files:**
- Create: `web/src/routes/services/MetricsTab.tsx`, `web/src/routes/services/metrics.test.tsx`, `web/src/routes/services/logs.test.tsx`
- Modify: `web/src/routes/services/LogsTab.tsx`, `web/src/routes/services/ServicePage.tsx`, `web/src/shell/things.ts` (service `metrics` section after Overview), `web/src/router.tsx`, the server overview charts (`web/src/routes/servers/`)

**Interfaces:**
- Produces: Metrics section (CPU and memory with peak, requests with 4xx and 5xx, response time p50 and p95, deaths marked on the time line, the range picker); Logs section (time range, search box, level filter, the per-minute histogram, results with "around this line", the live tail as now, the dropped-lines notice); server charts draw the peak line.

- [ ] **Step 1: Write the failing tests:** `metrics shows requests and errors for a site`; `a service without a site has no request charts`; `a log search sends the range and text`; `around this line shows the neighbours`; `the histogram marks error minutes`; `server charts draw the peak`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/routes/services src/routes/servers`. Expected: FAIL.
- [ ] **Step 3: Implement** from `service-metrics.html` and `service-logs.html`.
- [ ] **Step 4: Run** the web suite, typecheck and check; look in the browser beside the drawings. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): a service's charts and searchable logs`.

### Task 15: Docs, parked issues and the acceptance run

**Files:**
- Modify: `CHANGELOG.md`, `docs/site` (an Alerts and uptime guide; the Logs and Metrics parts of the run-an-app guide), `docs/site/astro.config.mjs`

- [ ] **Step 1: File the parked issues** (design section 13): the rules editor and baselines; routing by severity and webhooks; the metrics explorer and compare; the logs explorer; probes from other places; memory and CPU alerts; acknowledging alerts; maintenance windows. Close #272 with the bell's commit.
- [ ] **Step 2: Write the guides** in plain words; build the site (`npm --prefix docs/site run build`).
- [ ] **Step 3: Post the acceptance run** (design section 12) as a checklist on this task's issue for the owner.
- [ ] **Step 4: Run** `go test -p 4 ./...` and the web suite. Expected: PASS.
- [ ] **Step 5: Commit** `docs: alerts, uptime, charts and logs guides; Phase 5 changelog`.
