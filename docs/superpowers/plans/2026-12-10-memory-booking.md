# Memory booking by real use Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A server's room is counted from what its parts really use (busiest moment of 7 days + 25%), not from their memory ceilings, for Add app, moves and previews alike (#1619).

**Architecture:** A new package `internal/booking` owns the rule: a pure function for one part, an hourly refresh that stores each service's booking, and one SQL fragment every "what's booked on this server" query uses. `apps.Fits`, `movecheck` and `previews.serverRoom` switch to it and keep a margin free. A new alert says when a server's real use stays high. The web shows ceiling and booking side by side.

**Tech Stack:** Go 1.27, PostgreSQL (goose migrations), pgx; React + TypeScript (Vite, Tailwind, shadcn), Vitest; Biome.

**Spec:** `docs/superpowers/specs/2026-12-10-memory-booking-design.md` (approved 2026-12-10). Read it whole before Task 1; its "Calls made after the builder check" are binding.

## Global Constraints

- Booking with ≥24 h of history: highest peak of the last 7 days × 1.25, rounded **up** to the next 64 MB, at most the ceiling, at least 64 MB.
- New part (<24 h of history): its kind's measured figure when known; else half its ceiling, at least 128 MB; no ceiling → 256 MB.
- Stopped or paused parts book nothing.
- Ceiling = `coalesce(live_settings, settings) ->> 'memoryBytes'`; a part added or queued but not running books (spec call 1).
- Server margin never booked: `max(1 GB, 10% of mem_total_bytes)`.
- An app fits when its bookings fit in total − margin − booked; and every one of its parts' ceilings ≤ total − margin.
- Bookings are stored and recalculated hourly; a decision computes on the spot only for a part with no stored booking.
- No reset on ceiling or image change; the stored peak is capped at the new ceiling.
- Booking never stops, moves or resizes a running part.
- CPU is not booked.
- Words follow AGENTS.md's message style: no "request", "overcommit", "reservation" in anything a person reads. Say "books".
- Release flow and branch rules per AGENTS.md; this work goes on a release branch for the next minor version (new feature → new minor, per the owner's rule).

## Review Focus

1. **A server whose helper is offline** keeps its parts' last bookings. A missing sample must never drop a part to 0 or to its starting estimate. Test in Task 2.
2. **A part whose peak exceeds a newly lowered ceiling** books the ceiling, not the old peak. Test in Task 1.
3. **Two apps added back to back while the first is still deploying:** the second sees the first's bookings. Test in Task 3.
4. **A server with `mem_total_bytes` unknown (never reported)** is "Waiting", as today, never "fits" with margin math on 0. Test in Task 3.
5. **A one-off job or scheduled part** (`schedule` set): it books only while it runs, which is today's rule for `live_settings` paused/stopped parts. Keep scheduled parts out of the booking as previews already do. Test in Task 2.

---

### Task 1: The rule for one part

**Files:**
- Create: `internal/booking/booking.go`, `internal/booking/estimates.go`
- Test: `internal/booking/booking_test.go`

**Interfaces:**
- Produces:
  - `type History struct { PeakBytes int64; Span time.Duration }` (Span = time since the first sample of the 7-day window)
  - `func Book(ceiling int64, h *History, estimate int64) (bytes int64, why string)`: `h == nil` or `h.Span < 24*time.Hour` → starting estimate; `estimate == 0` → half the ceiling rule. `why` is one of `"measured"`, `"kind"`, `"half"`, `"no-ceiling"`.
  - `func Estimate(image, engine string) int64`: 0 when unknown.
  - `func Margin(totalBytes int64) int64`
  - `const MinBytes = 64 << 20`, `NewMinBytes = 128 << 20`, `NoCeilingBytes = 256 << 20`, `Headroom = 1.25`, `Window = 7 * 24 * time.Hour`, `Learning = 24 * time.Hour`.

- [ ] **Step 1: Write failing table test `TestBook`**, cases (ceiling, history, estimate → bytes, why):
  - 1 GiB, {Peak 336 MiB, Span 7d}, 0 → 448 MiB (336×1.25=420 → up to 448), "measured"
  - 384 MiB, {Peak 380 MiB, Span 3d}, 0 → 384 MiB (capped), "measured"
  - 512 MiB, {Peak 1 MiB, Span 3d}, 0 → 64 MiB, "measured"
  - 1 GiB, {Peak 100 MiB, Span 2h}, 300 MiB → 300 MiB, "kind"
  - 1 GiB, nil, 0 → 512 MiB, "half"
  - 128 MiB, nil, 0 → 128 MiB, "half" (half is 64, floor 128, cap ceiling 128)
  - 0, nil, 0 → 256 MiB, "no-ceiling"
  - 0, {Peak 900 MiB, Span 7d}, 0 → 1152 MiB, "measured" (no ceiling: no cap)
- [ ] **Step 2:** `TestMargin`: 4 GiB → 1 GiB; 11.4 GiB (12240000000) → 1224000000; 32 GiB → 3.2 GiB.
- [ ] **Step 3:** `TestEstimate`: `Estimate("wordpress:6-php8.3-apache","")` > 0; `Estimate("","postgres")` > 0; `Estimate("ghcr.io/x/y","")` == 0.
- [ ] **Step 4:** Run `go test ./internal/booking/` (in the golang:1.27 container per AGENTS.md). Expected: FAIL, package missing.
- [ ] **Step 5: Implement.** `estimates.go` is a small table keyed by image repository (last path element, tag stripped) and by Stackstead engine name. Each entry carries a comment naming its source. Take the numbers from `docs/measurements/2026-12-10-memory-teme-nextjs.md` (TemeCMS parts, Next.js) and the StacksteadPress 1.1.2 measurement (WordPress web/worker, MariaDB, Redis). An entry is the measured *heaviest* figure, not idle. Don't invent numbers that aren't in a measurement.
- [ ] **Step 6:** Run tests. Expected: PASS.
- [ ] **Step 7: Commit** `feat(booking): the rule for what a part books (#1619)`.

### Task 2: Stored bookings, refreshed hourly

**Files:**
- Create: `internal/db/migrations/00179_service_booking.sql` (use the next free number), `internal/booking/refresh.go`
- Modify: `cmd/brain/serve.go` (hourly block near `metrics.RollupAll`, ~line 924)
- Test: `internal/booking/refresh_test.go` (dbtest.New)

**Interfaces:**
- Consumes: `Book`, `Estimate`, `History` (Task 1).
- Produces:
  - Columns on `services`: `booked_bytes bigint`, `booked_why text`, `booked_peak_bytes bigint`, `booked_at timestamptz` (all null until first refresh).
  - `func Refresh(ctx context.Context, q db.Querier, now time.Time) error`: recomputes every non-removed service.
  - `func ForService(ctx context.Context, q db.Querier, id uuid.UUID, now time.Time) (int64, error)`: one service, stores and returns it.
  - `const ServerSQL`: a SQL expression, with `$S` placeholder text replaced by the caller's server-id expression via `booking.OnServer(expr string) string`, giving the bytes booked on that server: sum over services `s` in environments on that server, not removed, not scheduled (`coalesce(settings->>'schedule','') = ''`), not paused (`coalesce(coalesce(live_settings,settings)->>'paused','false') = false`), of `coalesce(s.booked_bytes, <starting estimate from ceiling>) × copies on that server`.

- [ ] **Step 1: Write failing tests** in `refresh_test.go`:
  - `TestRefreshBooksTheWeeksPeak`: service with `copy_memory` step-3600 rows over 3 days peaking at 336 MiB, ceiling 1 GiB → `booked_bytes` 448 MiB, `booked_why` "measured", `booked_peak_bytes` 336 MiB.
  - `TestRefreshUsesPerCopyPeaks`: two copies each peaking 200 MiB → booking per copy = 256 MiB (not 400×1.25).
  - `TestRefreshIgnoresOlderThanAWeek`: an 800 MiB peak 8 days ago and 100 MiB since → 128 MiB.
  - `TestRefreshKeepsBookingWhenSamplesStop` (Review Focus 1): booked 448 MiB yesterday, no samples in the last 30 hours, but older ones within 7 days → stays ≥ 448 MiB; with no rows at all in 7 days → keeps its stored value, never drops to estimate.
  - `TestServerSQLCountsQueuedAndCopies`: a deployed part (booked 448 MiB, 2 copies) + a queued part (`live_settings` null, ceiling 512 MiB, no booking) + a paused part + a scheduled part on one server → 2×448 + 256 MiB.
- [ ] **Step 2:** Run; expected FAIL.
- [ ] **Step 3: Implement.** History comes from `copy_memory` where `step = 3600 and at >= now - Window`: per service, the max of `peak_bytes` per copy; Span = now − min(at). Copies = the number of copies of the service on that server (from its settings' replicas, default 1). Migration adds the four columns, with a `-- +goose Down` that drops them.
- [ ] **Step 4:** Call `booking.Refresh` hourly after `metrics.RollupAll` in `serve.go`, logging "Could not work out what parts book: %v" on error.
- [ ] **Step 5:** Run tests; expected PASS.
- [ ] **Step 6: Commit** `feat(booking): store each part's booking, refreshed hourly (#1619)`.

### Task 3: Add app, moves and previews count bookings

**Files:**
- Modify: `internal/apps/fit.go` (query ~line 59, `FreeMB`/`Fits`/`Why` ~line 86), `internal/apps/proposal.go` (`NeedMB`, add `CeilingMB`), `internal/movecheck/check.go` (~line 286), `internal/previews/make.go` (`serverRoom`)
- Test: `internal/apps/fit_test.go`, `internal/movecheck/*_test.go`, `internal/previews/*_test.go`

**Interfaces:**
- Consumes: `booking.OnServer`, `booking.Margin`, `booking.Book`, `booking.Estimate`.
- Produces: `ServerFit` gains `BookedMB int json:"bookedMb"`, `MarginMB int json:"marginMb"`, `CeilingMB int json:"ceilingMb"`; `NeedMB` now means what the new app books. `func (p Proposal) BookMB() int` (sum of each part's `Book(ceiling, nil, Estimate(image, engine))`) replaces `NeedMB` in `Fits`; `func (p Proposal) LargestCeilingMB() int`.

- [ ] **Step 1: Write failing tests:**
  - `TestFitsCountsBookingsNotCeilings` (apps): an 11.4 GB server holding a deployed biobele-like app (six parts, ceilings totalling 6.5 GB, bookings totalling 1.9 GB). A TemeCMS-like proposal (seven parts, ceilings 3.2 GB) → `Fits` true; `FreeMB` = total − margin − 1.9 GB.
  - `TestFitsKeepsTheMargin`: a proposal booking exactly free + 1 MB → does not fit; `Why` names the server and "kept free for the system and builds".
  - `TestFitsRefusesACeilingLargerThanTheServer`: one part with a 12 GB ceiling on an 11.4 GB server → does not fit, whatever it books. `Why`: "Does not fit: <part> may use up to 12 GB, more than <server> can give."
  - `TestFitsSeesAnAppStillDeploying` (Review Focus 3): first app created (settings only, no live_settings) → second proposal's `FreeMB` is lower by the first's bookings.
  - `TestFitsWaitsForAServerThatNeverReported` (Review Focus 4): `mem_total_bytes` null → `Fits` false, `Why` unchanged from today's offline or waiting words.
  - movecheck `TestMoveRoomCountsBookings`, previews `TestServerRoomCountsBookings`: same server, bookings instead of ceilings, margin kept.
- [ ] **Step 2:** Run the three packages; expected FAIL.
- [ ] **Step 3: Implement.** Replace each of the three hand-written `sum(coalesce(nullif(... 'memoryBytes' ...)))` sub-selects with `booking.OnServer("v.id")`. Previews: a not-yet-started preview part books `Book(min(ceiling, PreviewMemoryBytes), nil, 0)`, its `need` likewise. Delete `unlimitedMB`/`unlimitedBytes` once unused.
- [ ] **Step 4:** Run; expected PASS. Then run `go test ./internal/apps/ ./internal/movecheck/ ./internal/previews/ ./internal/deploys/` and expect PASS, apart from the known Windows-only failures AGENTS.md lists.
- [ ] **Step 5: Commit** `feat(booking): servers fit apps by what their parts book (#1619)`.

### Task 4: "Server memory running short" alert

**Files:**
- Create: `internal/alerts/rules_short.go`
- Modify: `internal/alerts/alerts.go` (kinds list ~line 110), `internal/alerts/messages.go`, `internal/alerts/rules.go` (`serverRules`, ~line 565)
- Test: `internal/alerts/short_test.go`

**Interfaces:**
- Produces: `const KindServerMemoryShort = "server-memory-short"`; severity `Action`; subject the server.

- [ ] **Step 1: Write failing tests:**
  - `TestShortRaisesAfterTenMinutesAbove90`: 10 minutes of `server_metrics` at 92% → raised. The alert's `What` names the three parts using the most (from latest `container_samples`), and its `Link` is the server's page.
  - `TestShortWaitsUnderTenMinutes`: 9 minutes at 95% → not raised.
  - `TestShortClearsBelow90`: raised, then 5 minutes at 80% → cleared.
  - `TestShortIsNotServerOOM`: raising it leaves `KindServerOOM` untouched.
- [ ] **Step 2:** Run; expected FAIL.
- [ ] **Step 3: Implement** in the style of `serverOOMRule`. Use these exact words:
  - Title: "<server>'s memory is nearly full".
  - What: "It has used more than 90% of its <N GB> for 10 minutes. Using the most: <a> (<x MB>), <b> (<y MB>), <c> (<z MB>)."
  - Todo: "Move an app to another server, or give <server> more memory."
- [ ] **Step 4:** Run; expected PASS.
- [ ] **Step 5: Commit** `feat(alerts): say when a server's memory stays nearly full (#1619)`.

### Task 5: The API and the pages show bookings

**Files:**
- Modify: the service JSON the API returns for parts (find where `live_settings` memory is serialised for `/services/{id}`; add `bookedBytes`, `bookedWhy`, `bookedPeakBytes`), the server overview the server page reads (`apps[].parts[]`: add `bookedBytes`)
- Modify: `web/src/routes/apps/AddAppParts.tsx`, `web/src/routes/apps/AddAppPage.tsx` (Summary), the part's Parts & resources view, `web/src/routes/servers/ServerPage.tsx` (~line 78, `setAside`)
- Test: `web/src/routes/apps/add-app.test.tsx`, server page test, and the Go API tests for the new fields

**Interfaces:**
- Consumes: `ServerFit.BookedMB`, `MarginMB`, `CeilingMB` (Task 3); service columns (Task 2).

- [ ] **Step 1: Write failing tests** for these exact strings:
  - Add app part, under Memory: "Books about 300 MB: Stackstead's measured figure for this kind of part." / "Books about 512 MB: half its ceiling, until it has run a day."
  - Add app Summary: "Memory  1.5 GB ceilings · books about 700 MB" and "Server  biokposerver · 7.2 GB left after".
  - Part's resources: "Books 448 MB: its busiest moment this week, 336 MB, plus 25%."
  - Server page: "Booked 6.1 of 11.4 GB · in use 3.8 GB", and under it "1.1 GB kept free for the system and builds". `setAside` uses `bookedBytes`, falling back to `limitBytes || memBytes` when null.
- [ ] **Step 2:** Run `npx vitest run <files>`; expected FAIL.
- [ ] **Step 3: Implement.** Match redesign/v7's drawings for these pages. Add no new component styles; use the existing row and muted-text tokens. The v7-match check must stay green.
- [ ] **Step 4:** Run `npx biome check --write`, `npx tsc -b`, `npx vitest run`. Expected: PASS, apart from the known Windows-only failures.
- [ ] **Step 5: Commit** `feat(web): show what parts book beside their ceilings (#1619)`.

### Task 6: Docs and changelog

**Files:**
- Modify: `docs/site/src/content/docs/make-your-app-ready.md`, the docs page that explains Add app's "Where it runs" (find it by grepping for "left after"), `CHANGELOG.md` (Unreleased)

- [ ] **Step 1:** Add the "Memory: ceilings and bookings" section to *Make your app ready*, with the four points from the spec section "What this means for people and agents who write apps for Stackstead". Shared memory points to #1719.
- [ ] **Step 2:** Add a CHANGELOG line in plain words: "Servers now count each part by what it really uses (its busiest moment this week, plus a quarter), not by its memory ceiling, so far more apps fit (#1619)." Add a line for the new alert.
- [ ] **Step 3:** Run the docs site build per AGENTS.md. Expected: success.
- [ ] **Step 4: Commit** `docs: memory ceilings and bookings (#1619)`.

### Finish

- [ ] An independent review on Opus of the whole branch (owner's rule: max 3 rounds, non-blockers filed as issues, security findings private).
- [ ] PR into the release branch; CI green, v7-match included.
- [ ] Release only on the owner's word. #1619 stays open until the TemeCMS limits (option 2) and the Next.js response-time check are done.
