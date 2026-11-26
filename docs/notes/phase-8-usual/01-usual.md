# Phase 8, usual levels, task 1: each part's usual, hour by hour of the week

Issue: #655 (part of #654). Design: section 4 ("What counts as usual"). Plan: Task 1.

## What it does

- Table `usual_levels` (migration `00060_usual_levels.sql`): for each web part and each hour of the week (`how`, Monday 00:00 is 0, Sunday 23:00 is 167, in the workspace's time zone), the usual median response time (`p50_ms`), share failing (`fail_pct`, 5xx of all requests) and requests in 15 minutes (`requests_15m`), with the number of weeks it was learned from.
- `alerts.ComputeUsual` recomputes it for every workspace from the hour roll-ups of the last 4 weeks (`metric_rollups`, step 3600, kind `site`). It runs at start and hourly, after the late roll-up pass in `cmd/brain/serve.go`.
  - Each value is the median of that hour over the 4 weeks, so one bad week cannot move it.
  - An hour is left out when the part had any alert open in it (including a Down alert, which is raised on its check), was being deployed (not counting cancelled deploys), or its server had a "not reporting" alert open in it.
  - A measure needs at least 2 weeks with a good value. Otherwise that hour has no usual for it, and the stored measure is null. Share failing needs requests in the hour.
  - A clock change gives a week two hours with the same label, or none. Such a week's two hours are averaged into one value.
  - Hours that lose their usual are removed.
  - Missing samples are unknown, never zero: an hour with no roll-up row is not counted.
- `alerts.UsualAt(service, at, tz)` reads the usual for the hour of the week that `at` falls in. `alerts.HourOfWeek` and `alerts.WorkspaceZone` are helpers; an unknown zone counts as UTC.

Nothing alerts on it yet: the rules come in task 2.

## Where main differs from the plan

- The column the plan calls `values` is `weeks`, because `values` is a reserved word in PostgreSQL.
- `Usual`'s three measures are pointers (nil: no usual for that measure in that hour), and it carries `Weeks`.
- "The part stopped" is left out through its alerts (Stopped, Crashing and Down are alerts on the part). A part that someone stopped on purpose raises no alert. Its hours have no requests, or no rows at all if the helper sends nothing, and the median keeps one such week from counting.

## Tests

`internal/alerts/usual_test.go`:
- `TestUsualIsTheMedianOf4Weeks`: a 2.5 s week is 1 of 4 values and does not become the usual (Review Focus 4). Older than 4 weeks is not counted.
- `TestUsualNeedsTwoWeeks`: a quiet week counts for response time and requests but not share failing. A usual goes when its weeks go.
- `TestUsualLeavesOutHoursOfTrouble`: an alert, a deploy, a server not reporting and a Down check are each left out. An alert on another part, or one that ended before the hour, is not.
- `TestUsualFollowsTheWorkspaceZone`: London, across the 25 October 2026 clock change, with 3 of the 4 weeks before it. Thursday 08:00 local stays quiet and 09:00 stays busy (Review Focus 3), and the doubled Sunday 01:00 counts once.
- `TestWorkspaceZone`.
