# Phase 8 rest, task 9: Suggest an alert, and limits in an app's Notifications

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 9.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md` §6.2.
Drawing: `redesign/compare-phase8-v1.html` (Metrics and Notifications dashed Added boxes).

## What it does

- `web/src/routes/apps/part/spike.ts`: the spike rule, a copy of `alerts.SuggestLimit` with the same numbers (point at least 2× the median and at least the floor: requests 20 a minute, response 500 ms, CPU 50%, memory 80% of its limit; value half-way, rounded to 10, 50 ms, 5%).
- Metrics: under the Requests, Response time, CPU and Memory charts, a spike shows "**Requests more than doubled at 11:00**, to 850 a minute, then went back." with **Suggest an alert** (developers and up). Requests are shown per minute whatever the chart's step. No spike, or one under the floor: nothing.
- Suggest an alert opens the side panel (`LimitForm.tsx`) filled in: "Tell me when Telema's requests a minute goes above 580 for 5 minutes", How loud "Tell me today". Save adds the limit; Cancel leaves nothing. The limit is for the copy the tab shows, and for CPU and memory the part it shows.
- Settings, Notifications: each limit is a line under "Where its outages go now" ("Requests above 580 a minute for 5 minutes, Tell me today") with **Change** and **Remove**, and **Add a limit** opens the same form empty. Lines use the settings engine.
- Rules page text for the new `limit` alert kind.

## Where the plan and main differed

- App Settings is developer-only today (viewers have no Settings tab), so viewers never reach the lines; the lines still hide Change, Remove and Add below developer. The Suggest an alert button is hidden from viewers on Metrics.
- On a chart with a spike the box says "and has not gone back yet" when the newest reading is still high.

## Tests

`web/src/routes/apps/part/limits.test.tsx`: the spike rule (580 for median 300 and spike 850; nothing for 5 and 15; response and memory rounding; gaps), the box and its button, none without a spike, viewers, the filled panel and its POST, Cancel, Notifications lines with Change and Remove, Add a limit empty, Change sends a PUT, Remove sends a DELETE.
