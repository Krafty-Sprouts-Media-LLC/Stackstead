# Phase 9, database tools, task 12: guide, changelog and the acceptance list

Plan: Task 12 (`docs/superpowers/plans/2026-11-26-phase-9-database-tools.md`). Builds on tasks 1 to 11 (#651 for users, #653 for the upgrade and going back). Web and docs only; no code.

## What changed

- **Guide** (`docs/site/src/content/docs/databases.md`):
  - "Change the version" now describes the try on a copy, Upgrade now, the room check, and Go back, with its 7 days and its warning. The old "major upgrades are refused" row is replaced.
  - New "Numbers and slow queries": what the panel shows, and Turn on (one restart, data kept).
  - New "Look inside": reading only, the limits, Allow changes for 15 minutes after a snapshot, End now, typing the table's name for a change to every row.
  - Plan 8's item 8 is in the guide: the newest three snapshots are shared between deploys and change windows; three windows in a row can leave no snapshot from before the last deploy, so take a backup first if it matters.
  - New "Users": each app's own user, what the panel and Settings say, Change password and what happens if the app cannot sign in.
  - Still open in the guide: the upgrade pauses the linked apps for the time the Version line gives. Plan 11's follow-ups are noted in the acceptance issue, not here.
- **CHANGELOG** under `[Unreleased]`:
  - "Before you update": each linked app moves to its own database user at its next deploy; Turn on once for slow-query tracking on existing PostgreSQL databases.
  - "Added": numbers, Look inside, per-app users with Change password, and try-then-upgrade with Go back.
- **Acceptance issue:** "Phase 9 database tools: acceptance (owner, on a real server)", in the plan's order, with #653's four follow-ups listed.

## Not done here

- Point-in-time restore: not built. The guide does not mention it, since no task has shipped it.
- The guide does not describe the upgrade's effect on deploys (#653 follow-up 1) or the Overview label (follow-up 3). The acceptance issue lists them.

## Checks

- `docs/site` renders in CI's docs job; no local build run here.
- Markdown links to `/databases/#numbers-and-slow-queries` and `/databases/#look-inside` are anchors on the guide's own headings.
