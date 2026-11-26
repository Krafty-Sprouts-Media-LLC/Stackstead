# Phase 8 rest, task 8: Your own limits, watched by the rules

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 8.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md` §6.2.
Drawing: `redesign/compare-phase8-v1.html` (Notifications dashed Added box; the screen comes in Task 9).

## What it does

- Table `limits` (migration `00049_limits.sql`): app, copy (environment), optional part, measure, above or below, value, minutes, level, who set it. Removing the copy, part or app removes its limits.
- Actions `limit.add`, `limit.change`, `limit.remove` (developers and up, apps they can see), each in Activity. API: `GET/POST /api/v1/workspaces/{ws}/projects/{id}/limits`, `PUT/DELETE …/limits/{limitId}`. The list gives each limit with its settings line ("Requests above 580 a minute for 5 minutes, Tell me today"), the copy and who set it; any member who sees the app can read it.
- The rules tick (`Rules.limitsRule`, every 30 seconds, skipped while the gate is shut) reads the last 60 finished minutes of the measure from the chart roll-ups (`metrics.Points`). It raises an alert of kind `limit` when each of the limit's minutes is past it, and clears it after 5 minutes back under. The alert says "Telema's requests went above 400 a minute (850 for 6 minutes)": the figure is the average over the run, the time is how long it has been past.
- Measures: requests a minute and errors (% of requests, 5xx like the Errors rule) are added up over the copy's web parts; response time is the busiest web part's median; CPU and memory are per part (memory as a share of the part's limit).
- Routing: Wake me is an outage, Tell me today an action, so quiet hours, an app that matters less and quiet copies work unchanged. `serviceOf` knows a limit's app. A copy that is not production is named ("Shop's requests on staging").
- Cause line: "Cause: your limit, requests above 400 a minute for 5 minutes, set by maya@example.com on 18 Nov." Its button opens the app's Notifications.
- `alerts.SuggestLimit` is the spike rule for Task 9 (point at least 2× the median and at least the floor; value half-way, rounded).
- Review Focus 4: a requests, response-time or errors limit cannot be made on a copy with no web part (422 with what to do instead); removing a copy removes its limits and the sweep ends their open alerts; removing a limit ends its alert.

## Where the plan and main differed

- A limit is at most 60 minutes and at most 50 per app (bounds the rules tick); the plan did not say.
- Clearing counts "no reading" as settled only for response time (no requests means nothing is slow). For CPU and memory, silence is not good news, so the alert stays until readings come back; Not reporting covers the server.
- The first minute in progress is left out of every check, so a limit fires up to a minute after its last minute ended.

## Tests

- `internal/alerts/limits_test.go`: fires after its minutes (4 minutes nothing, 6 minutes the words), clears after five under, below, level and routing, non-production names the copy, no web part, removed with its copy, removal ends the alert, `TestSuggestLimit` (300 → 850 gives 580; 5 → 15 under the floor gives nothing), cause line, viewer refused.
- `internal/api/limit_handlers_test.go`: add, list for a viewer, change, remove, 403 for a viewer, 422 for a bad direction.
