# PITR task 6: on screen

Parent #685. Builds on task 5 (#702), which builds on #700 and #695.

## What it does

As drawn on the right of `redesign/compare-phase9-pitr-v1.html`, with the design's words (section 4). Times are in the viewer's zone.

- **Backups, an app's line.** Under the parts, each PostgreSQL that keeps every change gets a line:
  - green: "● PostgreSQL: any second since Thu 19 Nov 02:00 · last sent 40 seconds ago";
  - amber: "● PostgreSQL: any second from Thu 19 Nov 02:00 to 14:20 · sending stopped 12 minutes ago";
  - after a drop: "… · changes not kept since 15:42";
  - before the first base backup: "Going back to any second starts after tonight's backup.";
  - on no policy: "No backup policy covers it, so it cannot go back to any second."

  Coverage now carries a database's `engine`, so only PostgreSQL parts ask for their window.
- **Restore, choosing when.** A PostgreSQL database that keeps every change gets a "When" choice in the Restore dialog:
  - **This backup, from …** is the default, as before.
  - **A moment you choose** shows "Any second from Thu 19 Nov 02:00 to 40 seconds ago, in your time zone (UTC+1).", then a date and a time to the second. Under it: "That is 13:31:58 UTC. The copy holds the data as of then, not what was written after it." A second outside the window is refused before anything starts: "That is before the oldest second you can reach (…)." or "That is after the newest second sent (…)." Restore stays off while it is refused.
  - **A named moment** lists the reachable moments, each with its time.

  It still goes into a test copy first. Replacing directly stays for nightly backups only.
- **The database's part panel, Going back.**
  - The window line.
  - **Name this moment** (developers and up). It asks for a name, says "Waiting until it is safely sent…" until the moment is stored, then shows "Named: Before the import".
  - The moments, each with its name and time, "by Stackstead" for automatic ones, and "reachable until Tue 1 Dec" or "No longer reachable".
  - A database that does not keep every change says so. For admins it offers **Turn on**, whose confirm says: "It restarts once, for a few seconds; its data stays as it is. Going back to any second starts after tonight's base backup." This uses a new route, `POST …/databases/{id}/pitr/on`, for the existing `database.pitr.on` action.
- **The alert's words** on Alerts were added in task 3. The new "Changes piling up in PostgreSQL" variant is the same kind, so it needs nothing new on screen.

## Tests

- `web/src/routes/backups/pitr.test.tsx`:
  - the line: green, amber, before the first base backup, on no policy, off;
  - the refusals and the UTC echo;
  - the Backups page line, green and amber;
  - Restore to a second: the window sentence in the viewer's zone; a second before the window refused with Restore off; one in it echoed in UTC and sent as `{point: "second", at}`;
  - a named moment, sent as `{point: "moment", moment}`;
  - no choice shown when the database does not keep every change.
- `web/src/routes/apps/moments.test.tsx`:
  - the block's window line and moments ("by Stackstead", "reachable until", "No longer reachable");
  - Name this moment waiting until it is sent;
  - viewers get no Name;
  - Turn on for admins, with its restart sentence.
- Web checks pass: `npx tsc -b`, `npx biome check src` (one warning, from before this change) and `npx vitest run` (561 tests).

## Questions for review

1. **Which restore gets the choice.** It is on a PostgreSQL database's own Restore. An app's Restore still offers its nightly backups only. The control server already takes a second for an app (task 5), but the app's dialog does not know its linked databases' windows yet.
2. **No time before the first base backup.** The line says "after tonight's backup" without the policy's time (02:00), because the window does not carry the policy.
3. **No "Its files and Redis come from last night's backup" note.** A database's own restore has no files or Redis, so the note waits for the app's choice (question 1).
4. **No screenshots.** None are in this PR; the drawing's words are checked in the tests.

## Next

Task 7: guide, changelog and the acceptance list.
