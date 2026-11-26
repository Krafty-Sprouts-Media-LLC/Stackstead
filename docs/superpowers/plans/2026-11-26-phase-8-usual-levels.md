# Phase 8 Usual Levels and Disk Forecasts: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Built-in alert rules that compare each web part with its usual level for this hour of the week (much slower, many more failing, visitors stop coming), and the disk rule as a forecast, with nothing to set up.

**Architecture:** A "usual" table computed hourly from the existing hourly rollups (4 weeks, workspace time zone, bad hours left out). The rules in the existing 30-second tick read it, with today's fixed numbers as the fallback and floor. The disk forecast is a 7-day slope of daily averages.

**Tech Stack:** Go 1.27, pgx v5, goose, React 19, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-26-phase-8-usual-levels-design.md` (approved 2026-11-26). Drawing: `redesign/compare-phase8-baselines-v1.html` (right-hand side).

## Global Constraints

- No settings, no new pages. Per web part (keyed by service), as today's slow and errors rules.
- Hour of the week in the workspace's time zone. Usual = median over the last 4 weeks of the same hour; at least 2 good values, else no usual for that hour. Hours with any open alert for the part, a deploy, the part stopped, or its server not reporting are left out.
- Nothing gets quieter than today: 5% or more failing stays an outage (Wake me); the slow fallback stays 3 s.
- Missing samples are unknown, never zero.
- Routing turns quiet copies down as today (they are evaluated, not skipped).
- Migrations take the next free number when the task starts. One PR per task; merge it yourself on green CI and a clean self-review. Report per task in `docs/notes/phase-8-usual/NN-<task>.md`; screenshots in the PR description.

## Review Focus

1. A weekly rhythm (busy weekdays 09:00-18:00, quiet nights and weekends) over 4 weeks: no rule fires on a normal Monday 09:00 or a normal Saturday night.
2. A control server restart, a deploy, a stopped part, a silent helper: "Visitors stop coming" stays quiet; nothing wakes twice for one cause.
3. A clock change week in Europe/London: no false "visitors stopped" at the shifted busy hour.
4. A slow week that never crossed 3 s (2.5 s): it does not become the usual (only 1 of 4 values), and after it a 3× jump still fires.
5. A disk cleaned up on one day (usage drops): the forecast does not say "not filling" for a week when it is filling.

---

### Task 1: The usual, per web part and hour of the week

**Files:**
- Create: `internal/alerts/usual.go`, `internal/db/migrations/000NN_usual_levels.sql`
- Test: `internal/alerts/usual_test.go`

**Interfaces:**
- Produces: table `usual_levels (service_id, how int /* 0..167, Monday 00:00 local = 0 */, p50_ms float8 null, fail_pct float8 null, requests_15m float8 null, values int, computed_at)`; `alerts.ComputeUsual(ctx, q, now time.Time) error` (hourly, from the hourly rollups); `alerts.UsualAt(ctx, q, service uuid.UUID, at time.Time, tz *time.Location) (Usual, bool, error)` with `Usual{P50Ms, FailPct, Requests15m float64}`.

- [ ] **Step 1:** Failing tests: median of 4 weeks; 2 good values minimum; hours with an open alert, a deploy, a stopped part or a silent server left out; the workspace's time zone decides the hour (Review Focus 3 with a London clock change); Review Focus 4.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run: `go test ./internal/alerts/ -run Usual`. PASS.
- [ ] **Step 5:** Commit `feat(alerts): learn each part's usual levels`.

### Task 2: The three rules

**Files:**
- Modify: `internal/alerts/rules.go` (slowRule, errorsRule, a new visitorsRule), `internal/alerts/messages.go`
- Test: `internal/alerts/usual_rules_test.go`

**Interfaces:**
- Consumes: Task 1's `UsualAt`.
- Produces: alert kind `visitors-stopped`; the slow and errors alerts' words with the usual.

- [ ] **Step 1:** Failing tests, as the design section 4: slow fires at 3× usual and 500 ms and 20 requests for 10 minutes, clears under 1.5×; without a usual, today's 3 s; errors fires at 3× usual and 2% with 20 requests (Tell me today), and 5% or more stays today's outage; visitors-stopped at under a third for 15 minutes when this hour usually has 60 or more, clears at half; it holds off while deploying, stopped, crashing, server silent, gate shut, or a Down alert open (Review Focus 2); missing samples are unknown; Review Focus 1; the words: "Telema answers 4 times slower than usual. Half its requests take over 1.2 s, for 12 minutes; on a Tuesday afternoon it is usually 300 ms.", "Many more of Telema's requests fail than usual: 18% for 6 minutes; usually 0.4% at this hour.", "Visitors stopped coming to Telema: 40 requests in 15 minutes; usually 900 at this hour."
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run: `go test ./internal/alerts/`. PASS.
- [ ] **Step 5:** Commit `feat(alerts): slower, failing or quieter than usual`.

### Task 3: The disk forecast

**Files:**
- Modify: `internal/alerts/rules.go` (the disk rule), `internal/metrics` (daily averages if needed), the server endpoint (`fullInDays`)
- Test: `internal/alerts/disk_forecast_test.go`

**Interfaces:**
- Produces: `alerts.DiskFullIn(ctx, q, server uuid.UUID, now time.Time) (days float64, growing bool, err error)`; the server's metrics answer gains `fullInDays` (null when not growing); kind `disk-filling` now means a forecast.

- [ ] **Step 1:** Failing tests: 7 days of growth → days; full within 14 days: Tell me today; within 3 days or past 95%: Wake me (data at risk); not growing: no forecast; clears beyond 21 days and under 90%; Review Focus 5; the words "apps-01 will be full in about 9 days at its pace (81% now)."
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run: `go test ./internal/alerts/ ./internal/metrics/ ./internal/api/`. PASS.
- [ ] **Step 5:** Commit `feat(alerts): when a disk will be full`.

### Task 4: On screen

**Files:**
- Modify: `web/src/api/alerts.ts` (RULES), `web/src/routes/alerts/AlertsPage.tsx`, the server disk figure (`web/src/routes/servers/`)
- Test: `web/src/routes/alerts/alerts.test.tsx`, `web/src/routes/servers/server.test.tsx`

- [ ] **Step 1:** Failing tests: "What raises an alert" has the four rows with their how-fast words from the drawing and the note "“Usual” is learned from the app’s last 4 weeks, hour by hour of the week, in your time zone. Until it has two weeks of an hour, these use fixed numbers (3 seconds, 5% failing)."; the disk figure reads "130 of 160 GB, full in about 21 days" with the tip "At its pace over the last 7 days.", or "Not filling".
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run web checks. PASS.
- [ ] **Step 5:** Commit `feat(web): usual levels and the disk forecast`.

### Task 5: Guide, changelog and the acceptance list

- [ ] **Step 1:** Guide (alerts page): what "usual" means, the floors, the fallback, why nothing got quieter, the disk forecast.
- [ ] **Step 2:** CHANGELOG under [Unreleased]: Added; "Before you update": the disk alert is now a forecast (no alert at 85% on a disk that is not filling).
- [ ] **Step 3:** Open "Phase 8 usual levels: acceptance (owner, on a real server)": a slowdown on a busy app raises "slower than usual" with the usual in its words; a normal busy morning raises nothing; a disk filling fast shows "full in about N days"; stopping an app wakes once (Down), not twice.
- [ ] **Step 4:** Commit `docs: usual levels and disk forecasts`.
