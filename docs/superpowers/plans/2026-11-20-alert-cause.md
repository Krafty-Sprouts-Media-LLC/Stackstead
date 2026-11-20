# The Cause on Every Alert Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every alert that can have one says why it happened (Cause, Likely cause, No clear cause) with up to three facts, worked out by rules from what Stackstead already records, with Investigate with AI when nothing fits.

**Architecture:** The helper reads how each copy ended from Docker's event stream (exit code and the out-of-memory flag). The alert rules work out a `Cause` when they raise an alert (`internal/alerts/cause.go`), the engine stores it with the alert, holds back alerts a known cause explains, and puts one line in the message. The API, MCP and the dashboard show it.

**Tech Stack:** Go 1.27, pgx v5, goose, moby client v0.6.2 (`Events`), React 19 with TanStack Query, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-20-alert-cause-design.md` (approved 2026-11-20; section 11 holds the settled calls, including the builder check's). Drawing: `redesign/v3/alert-cause.html` (approved).

**Issue:** #392 (one task issue per task below, milestone "Phase 8: Observe complete").

## Global Constraints

- Strengths: `known`, `likely`, `none`, or empty for kinds that take no cause (spec 7.4: `disk-filling`, `disk-full`, `cert-expiring`, `backup-late`, `storage-full`, `run-missed`, `checkin-missed`, `platform-backup`, `control-offline`, `assistant-cap`).
- Labels as people read them: "Cause", "Likely cause", "No clear cause". A likely cause from a change says "A match in time, not proof."
- "Recent" is 30 minutes before the problem began; "nothing changed" looks back 1 hour; "at its limit" is 95% of the memory limit in the 5 minutes before.
- "Ran out of memory" only with Docker's out-of-memory flag. Exit 137 alone is "was killed".
- At most three facts. Variable values never appear; names, commit titles and service names are data (`untrusted_` to the assistant and MCP).
- Only a **known** cause pointing to an open alert holds messages back. A held alert sends no "back" message when it ends. It is sent if its explaining alert ends first.
- Plain language, no em dashes, in every sentence the code writes.
- Migrations take the next free number at build time (00034 today; the own-logs plan may take one first).

## Review Focus

1. **An older helper** sends deaths without `oomKilled` and with a reset exit code: the cause falls back to check 3 (exit 137 with memory at its limit) or **none**, never "ran out of memory". Pinned in Task 4 (`TestOldHelperDeathNeverSaysOutOfMemory`).
2. **A loop of explanations** (a site caused by its service, which a later rule marks as caused by the site): `causedBy` never points to the alert itself or to an alert that is held by this one. Pinned in Task 2 (`TestCausedByNeverLoops`).
3. **Stackstead's own Activity entries** (`alert.*`, check-ins, scheduled runs, backups, restarts) are not changes: "nothing changed" stays true through them. Pinned in Task 3 (`TestOwnEntriesAreNotChanges`).
4. **A held alert whose cause ends first** is sent then, with its cause worked out again; one that ends first sends nothing. Pinned in Task 2.
5. **A variable's value** in a cause or message: never, even when the change was a variable set to a secret. Pinned in Task 3 (`TestChangeNamesNoValue`).

---

### Task 1: How a copy ended, from Docker's events

**Files:**
- Create: `internal/db/migrations/00034_alert_cause.sql`
- Modify: `proto/proto.go` (`Death`), `internal/agent/docker/driver.go`, `internal/agent/deaths.go`, `internal/agent/run.go`, `internal/metrics/ingest.go`
- Test: `internal/agent/deaths_test.go`, `internal/metrics/ingest_test.go`

**Interfaces:**
- Produces:
  - `proto.Death` gains `OOMKilled bool \`json:"oomKilled,omitempty"\``.
  - `(*docker.Driver) Exits(ctx context.Context, onExit func(Exit)) error`: it follows Docker's events for containers labelled as Stackstead's. `type Exit struct{ Container, ServiceID string; At time.Time; ExitCode int; OOMKilled bool }`. An `oom` event marks the next `die` of that container.
  - `(*Reconciler) exited(e docker.Exit)` records a death from an event. `noteRestarts` records a restart only when no event-recorded death of that container covers it (same container, within 10 seconds).
  - The migration adds `service_deaths.oom_killed boolean not null default false`, and on `alerts`: `cause_strength text not null default ''`, `cause_text text not null default ''`, `cause_short text not null default ''`, `cause_facts jsonb not null default '[]'`, `cause_todo text not null default ''`, `cause_action jsonb`, `caused_by uuid`, `held boolean not null default false`.
  - `metrics.InsertDeaths` stores `oom_killed`.

- [ ] **Step 1: Write the failing tests:**
  - `TestDeathFromEventsKeepsExitCodeAndOOM`: a fake exit source sends `oom` then `die` with exit 137; the death has `ExitCode 137, OOMKilled true`. A later restart-count rise for the same container does not add a second death.
  - `TestRestartWithoutEventStillCounts`: with no events, a restart-count rise still records one death.
  - `TestInsertDeathsStoresOOM` (metrics): `oom_killed` is true for the flagged death.
- [ ] **Step 2: Run** `go test ./internal/agent/ ./internal/metrics/ -run 'Death|OOM|Restart'`. Expected: FAIL.
- [ ] **Step 3: Implement.** Use `client.Events` with filters `type=container`, `event=die`, `event=oom` and the managed label. Read `exitCode` from the event's attributes. The run loop (`run.go`) starts `Exits` beside the reconciler and restarts it after an error with a 5 second wait.
- [ ] **Step 4: Run** the same, plus `go test ./internal/agent/... ./internal/metrics/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): how a copy ended, from Docker's events`.

### Task 2: The cause on an alert, stored, sent and held back

**Files:**
- Create: `internal/alerts/cause.go` (types only in this task)
- Modify: `internal/alerts/alerts.go` (`Alert`, `Raise`, `say`, `Clear`), `internal/notify/senders.go` (`Message`, `Text`, the webhook body), `internal/alerts/messages.go`
- Test: `internal/alerts/cause_test.go`, `internal/notify/senders_test.go`

**Interfaces:**
- Produces:
  - `type Cause struct{ Strength, Text, Short, Todo string; Facts []Fact; Action *Action; CausedBy *uuid.UUID }`
  - `type Fact struct{ At *time.Time \`json:"at,omitempty"\`; Text string \`json:"text"\` }`
  - `type Action struct{ Label, Link string }`
  - Strength constants `Known = "known"`, `Likely = "likely"`, `NoClear = "none"`.
  - `Alert` gains `Cause *Cause`. When `Cause.Todo != ""` it replaces `Todo` in what is stored and sent.
  - `notify.Message` gains `CauseLine string`. `Text()` puts it after What happened, as "Cause: …" or "Likely cause: …". Nothing is sent for `none`. The webhook body gains `cause: {strength, text}`.
  - `Raise`:
    - It stores the cause on insert and on update.
    - When the cause is **known** and `CausedBy` is an open alert, it sets `held = true`, sends nothing, and writes Activity `alert.held` ("Not sent: covered by {name}'s alert").
    - It refuses a `CausedBy` equal to the alert's own id, or to an alert held by this one. The cause is kept without `CausedBy` and the alert is sent.
  - `Clear` sends no "back" message for an alert with `held = true` that was never sent.
  - `ReleaseHeld(ctx, causeID uuid.UUID)` sends each still-open alert held by `causeID` as if newly opened. `Clear` calls it when the cleared alert explains others.

- [ ] **Step 1: Write the failing tests:**
  - `TestCauseStoredAndInMessage`: the outbox text contains "Cause: it ran out of memory (1 GB limit)." after What happened, and `alerts.cause_short` = "out of memory".
  - `TestNoClearCauseSendsNoCauseLine`
  - `TestKnownCauseHoldsAlert`: a server-silent alert is open; a site-down alert raised with a known cause pointing at it sends nothing and writes `alert.held`; the server's alert clears; the site's is sent then.
  - `TestLikelyCauseNeverHolds`
  - `TestHeldAlertEndingFirstSendsNothing`
  - `TestCausedByNeverLoops`
- [ ] **Step 2: Run** `go test ./internal/alerts/ ./internal/notify/ -run 'Cause|Held|Loops'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/alerts/ ./internal/notify/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(alerts): an alert's cause, stored, sent and held back`.

### Task 3: What changed before a problem

**Files:**
- Modify: `internal/alerts/cause.go`, `internal/fleet/rollout.go` (an Activity entry when a helper update is sent)
- Test: `internal/alerts/cause_test.go`, `internal/fleet/rollout_test.go`

**Interfaces:**
- Produces:
  - `type Change struct{ At time.Time; Who, What, Action, Link string }`
  - `recentChange(ctx, q db.Querier, ws, svc uuid.UUID, began time.Time) (*Change, error)`: the newest change in the 30 minutes before `began`. It uses the same targets as `recent_changes` (`internal/investigate/services.go`), and only entries whose actor is a person or a token, plus the actions `deploy.*` and `deployment.rollback`.
  - `changedWithin(ctx, q, ws, svc, began, time.Hour) (bool, error)`.
  - The rollout writes Activity `helper.update` against the server ("Updated the helper to {version}") when it sends an update.
- Wording:
  - for a deploy: "Began {n} minutes after the deploy of {short commit}, \"{title}\"";
  - for a variable: "{n} minutes after {who} changed {NAME} (value not shown)";
  - for a setting: "{n} minutes after {who} changed its settings".

- [ ] **Step 1: Write the failing tests:**
  - `TestRecentChangeNamesDeploy`
  - `TestOwnEntriesAreNotChanges`: `alert.opened`, a check-in, a scheduled run and a backup in the window. `recentChange` is nil and `changedWithin` is false.
  - `TestChangeNamesNoValue`: a secret variable set to `sk_live_X`. The change text names the variable and not the value.
  - `TestChangeOlderThan30MinutesIgnored`
  - `TestHelperUpdateWritesActivity`
- [ ] **Step 2: Run, implement, run.** Expected: FAIL, then PASS.
- [ ] **Step 3: Commit** `feat(alerts): what changed before a problem`.

### Task 4: The cause of a crash, a stop or a failed run

**Files:**
- Modify: `internal/alerts/cause.go`, `internal/alerts/rules.go` (`crashingRule`, `stoppedRule`, `RunFinished`)
- Test: `internal/alerts/cause_test.go`

**Interfaces:**
- Produces: `(*Rules) serviceCause(ctx, ws, svc uuid.UUID, kind string, began time.Time) *Cause`, which runs spec 7.3's checks 1 to 7 in order:
  1. server silent: known, `CausedBy` the server alert;
  2. the out-of-memory flag: known, with the memory limit from `container_samples`;
  3. 137 with memory at 95% or more: likely;
  4. 127 or 126: known;
  5. a linked database with an open `stopped` or `crashing` alert: likely, `CausedBy` it;
  6. a recent change: likely;
  7. none.
- Exit meanings for none: 0 "it finished", 1 "the app stopped with an error", 137 "it was killed", 139 "it crashed (segmentation fault)", 143 "it was asked to stop", other "it stopped with exit code {n}".
- Todo and action per check:
  - out of memory: "Give it more memory in its settings, or roll back the deploy of {commit}." with the action "Change its memory" (the service's resources);
  - change: the action "See that change" (the deploy or the variables);
  - database: "Open {db}'s alert";
  - none: the action "See its last log lines" (`logsAt`), and Investigate with AI first on the screen (Task 7).

- [ ] **Step 1: Write the failing tests:**
  - one per check: `TestCauseOOMFlagKnown`, `TestCauseKilledAtLimitLikely`, `TestCauseCommandNotFound`, `TestCauseDatabaseDownLikely`, `TestCauseRecentDeployLikely`, `TestCauseNoneSaysWhatWasSeen` (exit 1, "Nothing changed in the hour before", memory 31%);
  - `TestOldHelperDeathNeverSaysOutOfMemory`: exit 137, not flagged, memory 40%. None, with "it was killed";
  - `TestCrashingAlertCarriesCause`: through `Tick`, the raised alert has the cause.
- [ ] **Step 2: Run, implement, run.** Expected: FAIL, then PASS.
- [ ] **Step 3: Commit** `feat(alerts): the cause of a crash, a stop or a failed run`.

### Task 5: The cause of a site failing, slow or down, and of a server going silent

**Files:**
- Modify: `internal/alerts/cause.go`, `internal/alerts/rules.go` (`errorsRule`, `slowRule`, `serverRules`), `internal/uptime/prober.go` (`Prober.Cause func(ctx context.Context, ws, svc uuid.UUID, began time.Time, address string) *alerts.Cause`, set from the brain), `cmd/brain/serve.go`
- Test: `internal/alerts/cause_test.go`, `internal/uptime/prober_test.go`

**Interfaces:**
- Produces:
  - `(*Rules) siteCause(ctx, ws, svc uuid.UUID, kind string, began time.Time, address string) *Cause`, spec 7.3 site checks 1 to 8:
    1. server silent: known, `CausedBy`;
    2. its service crashing or stopped: known, `CausedBy`;
    3. site-down with the certificate expired (`certificates`): known;
    4. a database down: likely;
    5. slow with memory at 95% or more, or CPU at its limit: likely;
    6. a recent change: likely;
    7. error lines rising (`log_counts`): none, with the count;
    8. none.
  - `(*Rules) serverCause(ctx, ws, server uuid.UUID, began time.Time) *Cause`: a `helper.update` in Activity in the 10 minutes before gives likely; otherwise none with "Stackstead cannot see inside it; its provider's console shows whether it is running."
  - A server-silent alert's What names the services on it that have open alerts ("booking-api, shop-web and 2 more are down with it").

- [ ] **Step 1: Write the failing tests:**
  - `TestSiteCauseServerSilentHolds` (pins acceptance 3: a site-down raised after the server's alert is held);
  - `TestSiteDownBeforeServerAlertIsSent`;
  - `TestSiteCauseServiceCrashing`;
  - `TestSiteCauseCertExpired`;
  - `TestSlowAtLimitLikely`;
  - `TestServerCauseHelperUpdate`;
  - `TestServerAlertNamesItsDownServices`.
- [ ] **Step 2: Run, implement, run.** Expected: FAIL, then PASS.
- [ ] **Step 3: Commit** `feat(alerts): the cause of a site problem and a silent server`.

### Task 6: The cause of a failed deploy

**Files:**
- Modify: `internal/alerts/cause.go`, `internal/alerts/rules.go` (`DeployFailed` reads the failed step's `log_tail` and `message` from `deployment_steps`)
- Test: `internal/alerts/cause_test.go`

**Interfaces:**
- Produces: `deployCause(step, output string, disk func() (pct float64, ok bool)) *Cause`, a pure function over the newest 200 lines. The rules come from spec 7.3, in order, matching case-insensitively:

| Match | Strength | Sentence |
|---|---|---|
| `no space left on device` | known | "{server}'s disk is full, so the build had no room." (fact: disk %) |
| `address already in use`, `EADDRINUSE` | known | "Another program already uses port {port}." (port from the line when present) |
| `toomanyrequests`, `pull rate limit` | known | "Docker Hub refused: too many image downloads. Sign in to a registry or wait an hour." |
| `manifest unknown`, `not found` on a pull line | known | "The image {image} was not found." |
| `unauthorized`, `denied` on a pull or fetch line | known | "The registry or Git refused the sign-in." |
| exit 137 or `killed` in a build step | likely | "The build ran out of memory." |
| health step `connection refused` | likely | "The new version never listened on port {port}. The old one keeps running." |
| health step status 5xx | likely | "The new version answered {status} on {path}. The old one keeps running." |
| otherwise | none | the step and the last output line (cleaned of secrets as deploy output is today) |

- [ ] **Step 1: Write the failing tests:** `TestDeployCause` as a table, with one row per line above, plus `TestDeployFailedAlertCarriesCause`.
- [ ] **Step 2: Run, implement, run.** Expected: FAIL, then PASS.
- [ ] **Step 3: Commit** `feat(alerts): the cause of a failed deploy`.

### Task 7: The API, MCP and the dashboard

**Files:**
- Modify:
  - `internal/api/alert_handlers.go` (the alert JSON gains `cause`);
  - `internal/investigate/` (`list_alerts` gains `cause_strength` and `untrusted_cause`);
  - `web/src/api/alerts.ts` (`Alert.cause?: { strength: 'known' | 'likely' | 'none'; text: string; short: string; facts: { at?: string; text: string }[]; action?: { label: string; link: string }; causedBy?: string }`);
  - `web/src/routes/alerts/AlertsPage.tsx`.
- Test: `internal/api/alert_handlers_test.go`, `internal/investigate/services_test.go`, `web/src/routes/alerts/alerts.test.tsx`

**Interfaces:**
- Consumes: Task 2's stored columns.
- Produces the screen from the drawing:
  - the grey block under What happened, with the tag, the sentence, the facts and "A match in time, not proof." for a likely change;
  - the list's short cause ("Cause: out of memory", "Likely: a settings change", "No clear cause");
  - the cause's action as the first button;
  - for none, Investigate with AI first;
  - for causedBy, "Open {name}'s alert".

- [ ] **Step 1: Write the failing tests:**
  - Go: `TestAlertAPIReturnsCause`, `TestListAlertsCauseIsUntrusted`;
  - web:
    - `an alert shows its cause and facts`;
    - `a likely cause says it is a match in time`;
    - `no clear cause puts Investigate with AI first`;
    - `the list shows each cause in a few words`;
    - `a held alert links to the alert that explains it`.
- [ ] **Step 2: Run** `go test ./internal/api/ ./internal/investigate/ -run Cause` and `cd web && npx vitest run src/routes/alerts/`. Expected: FAIL.
- [ ] **Step 3: Implement from the drawing,** then lint (`golangci-lint`, `npx biome check`, `npx tsc -b --noEmit`), and look in the browser beside `redesign/v3/alert-cause.html`.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): the cause on every alert`.

### Task 8: Guide, changelog and the acceptance run

**Files:**
- Modify: `docs/site/src/content/docs/alerts-and-uptime.md` (a "Why it happened" section), `CHANGELOG.md` (Unreleased)

- [ ] **Step 1:** Write the section in plain words:
  - the three labels and what each promises;
  - that a likely cause is timing, not proof;
  - which alerts take no cause;
  - that alerts a known cause explains are not sent separately, and that a site down before its server's alert is still sent;
  - Investigate with AI when nothing fits;
  - that an older helper cannot say "out of memory" until it is updated.

  Then build the site.
- [ ] **Step 2:** Post the acceptance run (spec section 10) on #392 as a checklist.
- [ ] **Step 3: Commit** `docs: why an alert happened`.
