# Phase 8, alert routing, task 1: the level of an alert

Issue #427 (part of #426). Spec: `docs/superpowers/specs/2026-11-21-alert-routing-design.md`, section 6. Plan: `docs/superpowers/plans/2026-11-21-alert-routing.md`, Task 1.

## What it does

- Every alert now has a level: `wake` (Wake me), `today` (Tell me today) or `keep` (Just keep it). `alerts.LevelOf` works it out from the kind, the severity, whether it is about a database, and whether its app is quiet.
- Data at risk always wakes: `backup-failing`, `backup-late`, `storage-full`, `platform-backup`, `disk-full`, and a database that stopped or is crashing.
- An app that matters less, and a copy that is not production (unless marked as loud), turn a wake into today. Data at risk is never quieted.
- Each queued message keeps its level (`notification_outbox.level`). Nothing about who gets what changes yet: every channel that is on still gets every message until task 2.
- New kind `channel-failing`, used in task 2.

## Storage (migration 00039)

- `projects.matters_less`, `projects.production_env_id` (filled: the environment named production, else the first made), `environments.loud`, table `project_people`, `notification_outbox.level`. The Down migration removes them.
- A project made later has no production mark until the owner sets one; until then the route falls back to the same rule (named production, else the first made), so new apps behave the same as old ones.

## Where main differs from the plan

The plan was written before v6 and the names in addresses. Followed main, no behaviour changed:

- Migrations are numbered from 00039, not 00036 (00036 to 00038 were taken since). The later tasks shift too: 00040 channel levels, 00041 mail and people, 00042 quiet hours.
- `notify.Deps` is built in `cmd/brain/serve.go`, not `cmd/stackstead/...` (task 2).
- The dashboard (task 7) follows `redesign/v6`, not the v3 drawings: workspace settings in "Where alerts go", the person's choice in "Your account", and an app's in its Settings, Notifications (`web/src/routes/apps/AppSettings.tsx`; there is no `ProjectPage.tsx`). Home's test is `web/src/routes/home/home.test.tsx`.
- `notify.Enqueue` (used only for the control server's own "was offline" notice) now takes a level too, so that message is queued as `wake`.
- The plan's `route` also resolves a `checkin` subject through `checkins.service_id`, besides `check`; check-ins are newer than the plan.

## Tests

`internal/alerts/route_test.go`: `TestLevelOf`, `TestRouteQuietsNonProduction` (also: a database in a quiet copy still wakes; moving the production mark quiets the old one), `TestRouteMattersLess`, `TestRouteForServerAlert`, `TestOutboxKeepsTheLevel` (an opening and its "back" keep the problem's level).
