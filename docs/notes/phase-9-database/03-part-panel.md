# Phase 9, database tools, task 3: the part panel shows a database's own numbers

Issue #633 (part of #628). Design: section 4.1 and 4.4. Drawing: `redesign/compare-phase9-database-v1.html`, pieces 1 and 4 (right). Plan: Task 3. Screenshots: in the pull request.

## What it does

- `web/src/routes/apps/part/database/Numbers.tsx`, shown in the part panel (`part-panel.tsx`) for a database part:
  - PostgreSQL: **Connections** "12 of 100", **Queries a second**, **Size** with "+60 MB this week", **Answered from memory**; then **Where its time goes, last 24 hours**: the three statements with the most time, each with its share ("42% of time" on the first) and "18 ms each", or "reads the whole table" in the warning tone.
  - Statements off: **Turn on** with "Restarts the database once, for a few seconds." for admins and owners; others read "Not tracked yet. An admin or owner can turn it on." On but nothing sampled yet: "Nothing yet. Its slowest statements show within the hour."
  - Redis: **Keys**, **Memory used** "48 of 128 MB", **Found when asked**, **Pushed out today**. No statements.
  - Nothing read in the last 5 minutes: "Its numbers show once it is running." and no numbers, never zeros.
- `web/src/api/observe.ts`: `engine` on the service metrics, `statementsQuery`, `turnOnStatements`. `web/src/lib/format.ts`: `size()` for bytes.
- The numbers refresh every minute (they are read once a minute); statements every 5 minutes.

## Who may see it, what is never recorded, what a failure leaves

- Every member who sees the project sees the numbers and statements; only admins and owners get Turn on (the control server refuses others too).
- Nothing is recorded by showing; Turn on is recorded in Activity by task 2's action.
- A failed Turn on shows the control server's words in a toast and changes nothing on screen.

## Where main differs from the plan and the drawing

- **Look inside** is not on the panel yet: it opens the side panel, which comes in task 6, so the button comes with it rather than doing nothing until then.
- The drawing's panel also has Terminal and Restart for a database, and "Telema signs in as telema_app" under the address. Terminal and Restart are not part of this task (left as main has them); the sign-in line comes with per-app users (task 9).
- The drawing's Disk column ("3.1 GB, backed up last night") is not in main's panel and not in this task.

## Tests

`web/src/routes/apps/database-panel.test.tsx`: the four numbers and three statements as drawn; Turn on for an admin, with its sentence, calling the action; no Turn on for a developer; "Its numbers show once it is running." with no zeros; Redis's four numbers and no statements request.
