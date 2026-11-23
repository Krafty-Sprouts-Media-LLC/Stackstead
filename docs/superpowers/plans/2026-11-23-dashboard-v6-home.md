# The v6 dashboard, part 2: Home — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Home becomes v6's Home, built from real data, and the old Home is deleted in the same change.

**Architecture:** One new read on the control server, `GET /api/v1/workspaces/{ws}/overview`, serves the two things nothing serves yet: traffic summed across every site the person can see, and memory per app part on each server. The page is assembled from v6 pieces in `web/src/v6/` (figures, a problem row, the server lane), each used again by later screens. Everything else comes from reads that exist.

**Tech Stack:** Go (net/http, pgx, testcontainers), React 19, TanStack Query and Router, Tailwind 4, vitest.

**Spec:** `docs/superpowers/specs/2026-11-23-dashboard-v6-design.md`. The look: `redesign/v6/views/home.js` (`VIEWS.home`), `redesign/v6/app.css` (`.figs`, `.fig`, `.prob`, `.cols`, `.now-run`, `.ev`, `.fleet`, `.host`, `.lane`, `.way-score`, `.nights`). The foundation: `docs/superpowers/plans/2026-11-23-dashboard-v6-foundation.md`.

## Global Constraints

- On screen: **app** and **part**; the API keeps project and service.
- v6 files: tokens only, no `components/kit`, no arbitrary values, no palette colours (the drift guard).
- Times in the viewer's time zone (`toLocaleTimeString` without a zone).
- No made-up numbers: a figure with no data says so ("No traffic yet"), never a sample value.
- Home's route entry in `web/src/v6/parity.ts` turns `v6` with its files; `routes/HomePage.tsx` is deleted.

## Review Focus

1. **A new workspace:** no server, no app. Home must show the first-run guide (today's `FirstRun`, restyled), not empty figures. Test: Task 3 `a new workspace gets the guide`.
2. **No traffic data** (helpers not reporting, or no app with a port): the figures say "No traffic yet", the chart is not drawn. Test: Task 3 `no traffic says so`.
3. **A developer limited to some projects** must not see others' traffic or blocks. Test: Task 1 `the overview counts only projects the person sees`.
4. **A source that fails to answer** must not read as "everything is running". Test: Task 3 `an unread source is named`.
5. **A container with no memory limit** (`mem_limit_bytes` 0) must still draw a block (sized by what it uses). Test: Task 1 `a part with no limit is sized by its use`.

---

### Task 1: The overview read

**Files:**
- Create: `internal/api/overview_handlers.go`, `internal/api/overview_handlers_test.go`
- Modify: `internal/api/router.go` (mount it beside `mountServiceMetrics`)

**Interfaces:**
- Produces `GET /api/v1/workspaces/{ws}/overview?range=1h|24h|7d` (any member; `projects.Visible` filters):

```json
{
  "range": "1h", "stepSeconds": 60, "times": ["..."],
  "traffic": { "requests": [n|null], "r5xx": [n|null], "p50Ms": [n|null] },
  "lastMinute": { "requests": 0, "failedPct": 0, "p50Ms": null },
  "servers": [ { "id": "uuid", "apps": [ { "projectId": "uuid", "name": "Telema",
      "parts": [ { "serviceId": "uuid", "name": "web", "kind": "app|database", "status": "running",
                   "memBytes": 0, "limitBytes": 0 } ] } ] } ]
}
```

- `traffic.requests`/`r5xx` are sums over every visible service with a port (via `metrics.Points(..., metrics.KindSite, id, ...)`, summed per bucket; a bucket is null only when every service's is null). `p50Ms` is the request-weighted mean of the services' `p50_ms` (null when no requests).
- `lastMinute` comes from the last complete minute of the `1h` series whatever `range` is asked.
- `servers[].apps[].parts[]`: every visible service, grouped by its environment's server and its project, with the latest `container_samples` row of the last 5 minutes (`memBytes`, `limitBytes`; both 0 when none).

- [ ] **Step 1: Write the failing tests** in `overview_handlers_test.go` (pattern: `service_metrics_handlers_test.go`):
  - `TestOverviewSumsTraffic`: two services with ports, site samples now of 20 requests/3 r5xx/p50 40 and 30/0/p50 60 → last bucket `requests` 50, `r5xx` 3, `p50Ms` 52 (weighted), `lastMinute.failedPct` 6 (3 of 50, rounded to 2 decimals).
  - `TestOverviewNoTraffic`: no samples → `traffic.requests` all null and `lastMinute.requests` 0.
  - `TestOverviewGroupsPartsByServer`: a container sample (mem 300, limit 1000) → that service appears under its server and project with `memBytes` 300, `limitBytes` 1000.
  - `TestOverviewNoLimitPart`: a sample with `mem_limit_bytes` 0 → `limitBytes` 0, `memBytes` kept (the page sizes it by use).
  - `TestOverviewOnlyVisibleProjects`: a developer assigned to project A only does not see project B's part or its traffic.
  - `TestOverviewBadRange`: `range=2h` → 400 with "Choose a time range: 1h, 24h or 7d."
- [ ] **Step 2: Run** `go test ./internal/api -run TestOverview -p 1` — FAIL (404).
- [ ] **Step 3: Implement** `func (s *server) overview(w http.ResponseWriter, r *http.Request)` and `mountOverview`. Header comment and doc comments per AGENTS.md.
- [ ] **Step 4: Run** the same — PASS; then `go test ./internal/api -p 1` and `golangci-lint run ./internal/api/...`.
- [ ] **Step 5: Commit** `feat(api): the workspace overview: traffic summed and memory per part`.

### Task 2: v6 pieces for Home

**Files:**
- Create: `web/src/v6/figures.tsx`, `web/src/v6/problem.tsx`, `web/src/v6/lane.tsx`, `web/src/v6/section.tsx`, `web/src/v6/pieces.test.tsx`; `web/src/api/overview.ts`

**Interfaces:**
- `api/overview.ts`: `type Overview` (the JSON above) and `overviewQuery(ws: string, range: '1h' | '24h' | '7d')`, refetch every 30 s.
- `figures.tsx`: `Figures({ items }: { items: { label: string; value: ReactNode; unit?: string; note?: ReactNode; hint?: string; live?: boolean }[] })` — v6 `.figs`: a row of up to four, label (with the ⓘ hint and the live dot), a large tabular value with a small unit, a note.
- `problem.tsx`: `Problem({ tone, title, cause, children }: { tone: 'err' | 'warn' | 'idea'; title: ReactNode; cause: ReactNode; children?: ReactNode })` — v6 `.prob`: icon by tone, a bold title, the cause under it, the actions (children) below. `ProblemList({ children })` puts a rule between rows.
- `lane.tsx`: `Lane({ totalBytes, systemBytes, apps }: { totalBytes: number; systemBytes: number; apps: { id: string; name: string; href: string; hue: number; parts: { name: string; bytes: number; data: boolean; bad: boolean; live: boolean }[] }[] })` — v6 `.lane`: a bar the width of the server's memory; system first, then a block per app (width = its parts' bytes), stripes per part (databases darker), the name inside when wider than 9%, free space after. Each block is a link with `aria-label` = the app's name. A part's bytes are its limit when set, else its use.
- `section.tsx`: `Section({ title, hint, count, action, children })` — v6 `.sec` with `.sec-h` and `.h2`.
- `appHue(name: string): number` in `lane.tsx`: a stable hue from the name (sum of char codes × 37 mod 360), used for app tiles everywhere.

- [ ] **Step 1: Write the failing tests** `pieces.test.tsx`:
  - `Figures` renders each label, value and unit; a `live` item has an element with `aria-hidden` dot.
  - `Problem` with tone `err` shows the title and cause, and its children.
  - `Lane`: total 1000, system 100, one app with parts 300 (data) and 200 → the app link `Telema` has width 50% (`style.flexBasis` or `width`), two stripes, the second marked data; a part `bad` gets the err colour class.
  - `appHue('Telema')` is the same twice and within 0–359.
- [ ] **Step 2: Run** `npx vitest run src/v6/pieces.test.tsx` — FAIL.
- [ ] **Step 3: Implement.** Hue colours: `style={{ '--h': hue }}` is allowed (a number, not a colour); the block's colour comes from a token rule in `styles.css` (`.lane-app { background: oklch(from var(--brand) l c var(--h)) }` is not available in all browsers, so use `hsl(var(--h) 55% 92%)`-style classes defined once in `styles.css` under a `/* v6 pieces */` block, where raw colour functions are allowed).
- [ ] **Step 4: Run** — PASS; `npm run check`; the drift test passes (the pieces are under `v6/`).
- [ ] **Step 5: Commit** `feat(web): v6 pieces: figures, problem rows, the server lane, sections`.

### Task 3: Home

**Files:**
- Create: `web/src/v6/home/HomePage.tsx` (the screen), `web/src/v6/home/home.test.tsx`
- Move and restyle: `web/src/routes/home/FirstRun.tsx` → `web/src/v6/home/FirstRun.tsx`; `routes/home/attention.ts` → `web/src/v6/home/attention.ts` (unchanged logic)
- Delete: `web/src/routes/HomePage.tsx`, `web/src/routes/home/` (after the move); old tests that target them move into `home.test.tsx` where they still apply
- Modify: `web/src/router.tsx` (Home's component), `web/src/v6/parity.ts` (`/w/$ws` → `v6`, files listed)

The screen, top to bottom (v6 `VIEWS.home`):
1. **Headline:** an ok or warn mark and "Everything is running." / "Running. One thing needs you." / "Running. N things need you."; the lead: "N apps with M parts on K servers answered X requests in the last minute." (the request clause only when there is traffic). The range switch Live (1h) / 24 hours / 7 days at the right.
2. **Figures:** Requests, last minute (live dot); Failed (%, hint "Answers of 500 and above, across every app."); Half answer within (ms); Up, last 30 days (from `uptimeQuery`: the mean of the checked days of the last 30, with the last down day named when there is one). Then the traffic chart (`metric-chart.tsx` restyled by tokens, or a small SVG line in `v6/`): requests a minute over the range. With no traffic: the figures read "No traffic yet" and the chart is not drawn.
3. **Two columns:** **For you** (count): today's `attention()` items as `Problem` rows, each with its action button; an empty state "Nothing needs you." **Now:** the running deployment(s) with their step ("Build, step 2 of 6") and a link; then the last 6 activity entries with their time (`clock`) and who did what.
4. **Where everything runs** (hint as v6), a "+ Server" button: the control server line when the person is an instance admin (from `updatesQuery`: "Runs Stackstead", version); then each server: name with status dot, region-free facts (`cpuCount` vCPU, memory), its `Lane` from the overview, the app names under it with their part counts and "N GB free", and CPU / memory / disk meters from `server.latest`.
5. **Three blocks:** **The Stackstead way** (how many apps have no open To do and no exception, from each project's notes; the exceptions listed); **Backups** (last 14 nights from `runsQuery` grouped by night: all finished / something failed / none, with the sentence of last night); **Stackstead** (version from `updatesQuery`, "Update now" link to Settings when an update is ready; instance admins only, else hidden).
6. A workspace with no server and no app shows only the headline and `FirstRun` (Review Focus 1).

- [ ] **Step 1: Write the failing tests** `home.test.tsx` (mockApi as today's home tests):
  - `the headline says what needs you` (two attention items → "Running. 2 things need you.").
  - `the figures come from the overview` (lastMinute 120 requests, failedPct 0.5, p50 84 → "120", "0.5", "84").
  - `no traffic says so` (empty overview → "No traffic yet", no chart).
  - `a server shows its apps as blocks` (overview with Telema's parts on edge-01 → link "Telema" inside the lane of edge-01).
  - `a new workspace gets the guide` (no servers, no projects → FirstRun's first step, no figures).
  - `an unread source is named` (servers 500 → the For you block says the servers could not be read).
  - `the Stackstead way counts apps that follow it` (two projects, one with an open todo note → "1 of 2 apps follow it fully").
  - carry over every assertion of the deleted `home.test.tsx` that still describes Home.
- [ ] **Step 2: Run** `npx vitest run src/v6/home` — FAIL.
- [ ] **Step 3: Implement** the screen; route it; delete the old files; mark parity.
- [ ] **Step 4: Run** `npm run check && npm run typecheck && npm test` — PASS (the drift test now holds Home's files).
- [ ] **Step 5: Check in the browser** against the dev server: light, dark, 390 px; save `redesign/shots/web-v6-home{,-dark,-phone}.png`; compare with `redesign/v6/index.html#/`.
- [ ] **Step 6: Commit** `feat(web): Home is v6's`; CHANGELOG Unreleased gets one line.
