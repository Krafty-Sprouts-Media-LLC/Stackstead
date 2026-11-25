# Phase 8 rest, task 3: Restore tests run by themselves, and say how it went

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 3.
Spec: `docs/superpowers/specs/2026-11-24-phase-8-rest-design.md`.
Drawing: `redesign/compare-phase8-v1.html` (restore tests section).

## What it does

- Workspace setting `restore_tests` (`week` default, `month`, `never`) via action `backups.tests.set` (owners and admins).
- Schedule: two hours after the latest daily policy's `at` in `workspaces.time_zone`, or 04:00 when only hourly / none. Weekly or monthly batches test every backed-up database and volume, smallest newest-backup first. Parts over 20 GiB are monthly even on `week`.
- `GET /api/v1/workspaces/{ws}/backups/tests` → `{setting, next, last}`.
- Alerts: `restore-test-failed` (data at risk → Wake, cause line is the reason), `restore-test-skipped` (advisory → Keep), `restore-test-none` (no pass in 35 days while tests on → Today).
- Settings, Backups: "Test a restore" is live (no Coming soon). Backups page shows the last result box (pass / fail / skip) with counts and "Next in N days".

## Storage (migration 00048)

- `workspaces.restore_tests text not null default 'week' check (in week|month|never)`

## Tests

Go: `internal/backups/testschedule_test.go` (slot time, week order, 20 GiB monthly, never, alert levels / cause). `internal/alerts/route_test.go` LevelOf cases.
Web: `backups.test.tsx` — passed box with counts and next; failed reason; Settings line not Coming soon.
Web checks: `npx tsc -b && npx biome check src && npx vitest run` (432 passed).

## Screenshots

No screenshots: this cloud run has no Docker, so the dashboard cannot be started against a real control server here. Vitest covers the Backups restore-test box and the Settings "Test a restore" line. On screen: Coming soon is gone; the Backups page shows a soft-tone result box (ok / err / idle) with title, sentence, and next; Settings shows Every week / month / Never as a live pick.
