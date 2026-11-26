# Phase 8 rest, task 7: Metrics against yesterday

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 7.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md` §6.1.
Drawing: `redesign/compare-phase8-v1.html` (Metrics dashed Added box).

## What it does

- `GET /api/v1/workspaces/{ws}/services/{id}/metrics?compare=day|week`: every series gains `before`, the same measure read with `now` shifted 24 hours (day) or 7 days (week), on the same points. For a series with average and peak (CPU, memory, 95th-percentile time) `before` is the average. Any other `compare` is a 422 with what to choose.
- Metrics tab: beside the time range, a switch. On **24 hours**: "Just today / Against yesterday". On **7 days**: "Just this week / Against the week before". Other ranges show no switch.
- On, every chart on the tab (Requests, Errors, Response time, CPU, Memory) gets a dashed quiet-ink line, and a legend under it: "Today" and "Yesterday, same hours" (on 7 days: "The week before, same days"). Errors compares server errors, Response time the median.
- `MetricChart` series may be `dashed`: a plain dashed line with no fill, drawn under today's.

## Where the plan and main differed

- The tab has no Live range today (v6's `RANGES` are 1 hour to 30 days), so "off on Live" became "off on every range but 24 hours and 7 days".

## Tests

- `internal/api/service_metrics_handlers_test.go`: `TestServiceMetricsCompareDay` (`before` equals a query a day earlier; today unchanged; week; 422 for another value; no `before` without `compare`).
- `web/src/routes/apps/part/metrics.test.tsx`: the day and week wording, `compare=day` is asked for and five legends appear, no switch on 1 hour. The dashed stroke itself is drawn by Recharts, which jsdom cannot lay out; it is shown in the PR's screenshots instead.
