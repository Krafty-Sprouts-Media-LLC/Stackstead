# G8 item 26: Backups' Restore

Gap audit item 26: the restore opened as an older panel, and v6 opens "Restore X from last night?" with "Restore into a test copy".

## What changed

- The restore dialog's title now reads "Restore <app> from last night?" when the point is from the last 36 hours, and "from <day and time>" for an older point.
- Its text leads with the v6 wording: "Last night's backup, in <storage>. Into a test copy first: it opens beside the live one, on its own network, so you can look before anything live changes. Replacing the live data is one more step from there, after an undo point is taken." For an older point it says "The backup from <day and time>".
- The footer buttons are unchanged: "Restore into a test copy" and "Replace the live data directly…".

## Not built

- "Back up now has no inline meter". The run list has a status per run, but no progress figure, so there is nothing honest to draw. The button stays as it is. It starts a run and reports through a toast, as before.

## Checks

- `tsc -b` passes.
- `vitest run src/routes/backups` passes (20 tests, including a new one for the v6 restore wording).
- `biome check` is clean on the backups folder.
