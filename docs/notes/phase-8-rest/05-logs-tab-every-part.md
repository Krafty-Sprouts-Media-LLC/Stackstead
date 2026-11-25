# Phase 8 rest, task 5: The Logs tab: Every part, matches over time, counts

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 5.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md` §5.1.
Drawing: `redesign/compare-phase8-v1.html` (Logs dashed Added box).

## What it does

- Part switch on Logs includes **Every part** (`?part=all`); default when no part is chosen.
- Every part searches via Task 4's project logs API (`searchProjectLogs`).
- After a search: **Matches over time** (~54 px bars, red where most matches are errors; click a bar to narrow from/to) and **counts per part** ("12 errors in Worker"; click chooses that part and Errors/Warnings).
- A missing server reads "apps-02 is not connected; its lines are not here".
- Range picker keeps the five choices; last hour default.
- Address params `?part=&q=&level=&from=&to=` fill the search (for Find anything Open in Task 6). Live mode for a single part is unchanged.

## Tests

- `web/src/routes/apps/part/logs.test.tsx`: chart bars and red marking, count click, bar narrows range, missing server, five ranges, address fills search.

## Screenshots

No screenshots: this cloud session has no interactive browser walkthrough of the seeded dashboard for the Logs tab. On screen: Every part is first in the part switch; searching shows the matches chart and count buttons above the log box; a disconnected server is named above the results.
