# Phase 8 rest, task 4: Search every part, with counts over time and per part

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 4.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md` §5.1.

## What it does

- Proto: `LogQuery.Buckets`; `LogPage.Buckets` / `Counts`; `LogBucket`, `LogCountByPart`; `LogLine.ServiceID` on multi-part results.
- Helper `LogStore.Search`: when `Buckets > 0`, counts matches and errors into equal slices over `[From, To)` and per-part totals in the same pass as the line page.
- `logs.SearchParts`: one goroutine per server, merge lines newest first, sum buckets, collect counts, list offline servers as `Missing`.
- `GET /api/v1/workspaces/{ws}/projects/{id}/logs?env=&q=&level=&from=&to=&cursor=` → `{lines, buckets, counts, missing, next}` (developers+; viewers 403; other workspace 404).

## Tests

- `internal/logs/search_test.go`: merge by time, missing server, parallel (&lt;1.5s for two 1s servers), bucket sum, counts per part.
- `internal/agent/logsearch_test.go`: `TestBucketsCoverRange` (30 buckets of 2 minutes over an hour; errors counted).
- `internal/api/logsearch_handlers_test.go`: `TestViewerCannotSearchApp`, `TestOtherWorkspaceCannotSearch`.

## Screenshots

No screenshots: Task 4 is backend / API only. The Logs tab UI is Task 5.
