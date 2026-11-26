# Phase 9, database tools, task 6: the Look inside side panel

Issue #639 (part of #628). Drawing: `redesign/compare-phase9-database-v1.html`, piece 2. Plan: Task 6. Uses the endpoints of tasks 4 (#636) and 5 (#638).

## What it does

- A PostgreSQL part panel gets **Look inside** beside its other links (Redis has none: its Terminal opens redis-cli). Developers see the button too; the server answers whether they may (only where an admin allowed reaching the data from a computer), and the panel shows its sentence when not.
- The side panel (`web/src/routes/apps/part/database/Inside.tsx`): "Inside Telema’s PostgreSQL", "Reading only" (or "Changes allowed" while the viewer's own changes are open); the tables, largest first, with size and rows ("about …" when PostgreSQL estimated); "Ask in SQL" with Run, "Only reads. Stops after 30 seconds or 1,000 rows. Recorded in Activity.", the answer as a table (NULL shown as NULL) with "2 rows, 41 ms", or the database's own words.
- Owners: **Change data** with "Allow changes for 15 minutes" ("Taking a snapshot…" while it is taken). Too large for a snapshot: "Too large for a snapshot (12 GB). Going back would use its newest backup, from 02:00." with Go on without a snapshot or Stop. While open: "Changes allowed until 14:32 · snapshot taken 14:17" and End now; a statement is tried first and the button then reads "Change 12 rows"; a change to every row asks for the table's name before the button works. Editing the statement asks for a new try.
- The panel says it is open every 30 seconds while the viewer's changes are; closing it lets them end within 90 seconds.
- Others see "k@example.com is changing data until 14:32." and no Change data.

## Where main differs from the plan

- The drawing's sentence "last night's backup, from 02:00" is said as "its newest backup, from 02:00": the newest backup is not always last night's.
- PartPanel gained `owner` and `appName` props (AppPage passes them).

## Tests

`web/src/routes/apps/part/database/inside.test.tsx` (8): title and Reading only, tables in order with estimated rows, the limits sentence, an answer with NULL and its count, the database's refusal, no Change data for non-owners, Allow then the open line and End now, too large naming the backup then go on, try then "Change 12 rows" and what is sent, the table's name before a change to every row, others told who is changing. `npx tsc -b`, `npx biome check src`, `npx vitest run` (510 tests) pass.
