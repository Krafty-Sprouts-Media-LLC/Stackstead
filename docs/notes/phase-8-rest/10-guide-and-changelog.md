# Phase 8 rest, task 10: Guide, changelog and the acceptance list

Plan: `docs/superpowers/plans/2026-11-24-phase-8-rest.md`, Task 10.

## What it does

- Guide: `backups.md` (restore tests: what they do and never do, when, what skipped means), `run-an-app.md` (Logs: every part and every app; Metrics: against yesterday and Suggest an alert), `alerts-and-uptime.md` (the two new rules and "Your own limits").
- `CHANGELOG.md` under [Unreleased]: Added (restore tests, logs across parts and apps, against yesterday, limits), Fixed (#510), and "Before you update" (restore tests start on the default Every week).
- The owner's acceptance issue, "Phase 8 rest: acceptance (owner, on a real server)", with the six checks from the plan.

## Fixes found on the way

- #510: restore tests ran inside the backup tick (PR #511).

## Notes for the owner

- Tasks 1 to 6 were built by another agent (reports 01 to 06); Tasks 7 to 9 are #513, #512 and #514.
- No release was cut.
