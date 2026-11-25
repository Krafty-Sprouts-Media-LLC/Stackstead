# Phase 8 rest, task 6: Find anything searches every app's logs

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 6.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md` §5.2.
Drawing: `redesign/compare-phase8-v1.html` (Find anything dashed Added box).

## What it does

- `GET /api/v1/workspaces/{ws}/logs?q=` (developers+; viewers 403; fewer than 3 characters → 422): last 24 hours, every visible app's parts, `Buckets` 0 / `CountParts` true → `{hits: [{appId, appSlug, app, partName, part, matches, newestAt}], missing}`.
- Helper fills `Counts` and `NewestAt` when `CountParts` is set, without buckets.
- Find anything: Logs group from 3 characters; choosing "Search logs in every app for …" runs one request (not while typing); rows "Telema, Worker: 14 lines" / "newest 3 min ago" / Open → `/$ws/apps/telema/logs?part=Worker&q=&from=`; missing server named; closing cancels the request.

## Tests

- `internal/api/logsearch_handlers_test.go`: viewer 403, short q 422, hits per app/part with Buckets 0.
- `internal/agent/logsearch_test.go`: `TestCountPartsWithoutBuckets`.
- `web/src/shell/search/search.test.tsx`: Logs group from 3 chars, one request on choose, Open address, abort on close.

## Screenshots

No screenshots: this cloud session has no interactive browser walkthrough of Find anything against a live control server. On screen: from three characters a Logs group appears above other results; choosing the first row fills hit rows with Open; a disconnected server is named under the group.
