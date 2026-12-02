# V7: an app's Metrics

Drawing: `redesign/v7/views/metrics7.js` at `#/app/telema/metrics` (chart styles `.chart` in `redesign/v7/app.css`). Owner, 2026-12-01: the live page must be the drawing, exactly.

## What changed

- **Metrics** (`web/src/routes/apps/AppMetrics.tsx`): the range (Live, 24 hours, 7 days) and the comparison (Just today, Against yesterday; the week options on 7 days) side by side, Ask about these charts, and the hint "Point at a line for its value", with the time zone.
- "What visitors feel": three cards, Requests a minute, Failed (red once 1% or more fail, its line light grey when well) and How long answers take (typical, with the slowest 5% dashed), each with the deploys marked and a legend. A spike gets a strip, "Requests more than doubled at HH:MM, to N a minute, then went back." (only the first part while it has not gone back), with Suggest an alert. A chart with no points yet keeps its frame and axis.
- "What each part uses": a table of each part with what it does, its state, CPU of the server's CPUs, memory against its limit (GB from 1000 MB, as drawn), restarts today, and a link to its logs when it fails.
- The note on how long points are kept.
- New shared chart `web/src/components/chart7.tsx` (the drawing's `chart()`), with the hover reading.
- New tokens: `text-fine`, `text-h3`, three container sizes, the table's columns and the deploy marks.

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, `web/e2e/v7/metrics.mjs`): every element matches in Live, 24 hours, 7 days, Against yesterday and at 1024px, including the failing Failed card, the spike strip and its button, the failing part's row (red memory and its line, the limit, red restarts, Its logs) and the deploy marks in every range. Only digits are waived (`numbers`): words, icons (by shape), sizes, colours and order are compared, and each drawn line's fill and stroke by its own element.
- `tsc -b`, `biome check src`, `vitest run` (all 929), `npm run build`.

## Kept different, for the owner's OK

1. Live is the last hour, not the last 2 minutes (the axis says "1 hour ago"): the server keeps one point a minute.
2. A part's words say what it does, not its framework, which the server does not know.
3. The note says the true retention: 7 days at one point a minute, then 30 days at one an hour.
4. Failed turns red at 1% or more.

## Accepted by the owner (review of #1200)

- The Failed note stays general when failing: the server keeps no per-route numbers ("All on /api/clusters").
- Suggest an alert and Ask about these charts show only to people allowed to use them, or when an assistant is set up.
- A part's name opens that part's own charts.
- Restarts are red only when there were any.
- The deploy tooltip names the version.
