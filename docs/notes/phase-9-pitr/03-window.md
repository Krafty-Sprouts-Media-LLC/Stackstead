# PITR task 3: the window, measured, and the disk guard

Issue: see the PR. Parent #685.

## What it does

- **What each helper reports** (`internal/agent/walguard.go`, `proto.WALState` in `Actual.WAL`, every 30 seconds). For each spool:
  - the newest file the storage confirmed, and when it was finished (its time in the spool);
  - the last failure, and when;
  - what waits (files, bytes, oldest);
  - the size of `pg_wal`;
  - the disk guard's last drop.

  What it says is about one place (prefix). A new place starts afresh, so one generation never claims another's seconds.
- **Kept on the generation** (`pitr_generations`, migration 00066). `WALReport` matches each report to its generation by prefix, for a database of that server only. The newest confirmed second only moves forward (`greatest`).
- **The window** (`backups.WindowOf`), across generations:
  - **From** is where a base backup it still keeps finished: the newest at or before 7 days ago, else the oldest. It is never earlier than 7 days ago.
  - **To** is the last confirmed send. It is never "now", and there is none before the first base backup.
  - **Stopped**: a change has waited over 5 minutes, or the last attempt failed with no success after it. A report older than 5 minutes counts neither way, because not reporting has its own alert.
- **The alert** `wal-stopped` (Action), checked every minute by the scheduler:
  - "orders-db stopped sending its changes, 12 minutes ago. You can still go back to any second up to 14:20 UTC, but not after."
  - It clears when sending works again: "Changes sent again: orders-db".
- **The disk guard** (owner, 2026-11-26: keeping the database up wins). The helper removes a database's spooled files unsent when either holds:
  - 2 GB of its changes wait, its spool and `pg_wal` together;
  - or the disk is 90% full and its oldest waiting change has waited over 5 minutes.

  After a drop:
  - It sends nothing more to that place: those sends would follow a gap.
  - The drop is kept in `walguard.json`, so a restart cannot lose it.
  - `pg_wal` is measured with `du` inside the database's running container, at most once a minute. It needs no sign-in, and nothing is added to the container.
- **After a drop, on the control server.** Taken once, keyed on the drop's time:
  - The generation ends (`disk`) and the next starts at once (`disk`), with a base backup at once.
  - Activity gets `database.pitr.dropped`: "To keep orders-db running, Stackstead stopped keeping its changes at 15:42 UTC. You can go back to any second up to 14:29 UTC, but not after, until sending works again."
  - The alert says the same, titled "Changes no longer kept".
  - The server is sent its desired state, so the helper learns the new place.
  - A send to the dropped generation after the drop is never counted.
- **New PostgreSQL databases now keep every change from their first start**, each with its own timeline. Databases made before still use Turn on.
- **API**: `GET /api/v1/workspaces/{ws}/services/{id}/pitr` returns `{on, from, to, sending, lastSentAt, stoppedAt, reason, waitingFiles, waitingBytes, droppedAt, generations}`.
- **Web**: the rule's words for `wal-stopped` on Alerts.

## Who may do it, what is never recorded, how a failure leaves things

- **Who.** Reading the window needs any member who sees the project. Nobody acts directly: the helper and the scheduler do.
- **Never recorded.**
  - Reports carry places, times, counts and the last line of an error. They carry no key and no storage secret.
  - Activity says only what was dropped and when.
- **A failure.**
  - The database is never stopped or restarted by the guard. Only spooled files are removed, and only past the limits.
  - A report the control server cannot keep leaves the window where it was. The window can only claim less, never more.

## Tests

- `internal/backups/window_test.go`:
  - the newest second is the last confirmed send, never now, and never moves back;
  - another database's report is not taken;
  - the window starts no earlier than 7 days ago;
  - stopped after 5 minutes waiting, or a failed last attempt;
  - the alert's words and its clearing;
  - a stale report;
  - the drop: the next generation with a base at once, Activity once, the alert, the push, recovery, and the window across both generations;
  - a send after a drop is not counted.
- `internal/agent/walguard_test.go`:
  - sends per place;
  - the error line;
  - a new place starts afresh;
  - the guard keeps under the limits (half-full disk, a full disk under 5 minutes, room on the disk, under 2 GB);
  - the guard drops past them, counting `pg_wal`;
  - nothing more is sent to that place, also after a restart, and sending goes on at the next place.
- `internal/alerts/backups_test.go`: "Changes not sent", "Changes sent again", "Changes no longer kept".
- `internal/api/pitr_handlers_test.go`.
- `internal/databases/pitr_test.go`: a new database keeps every change, on its own timeline.

## Questions for review

1. Times in the alert and Activity words are in UTC ("14:20 UTC"), because alerts go to channels with no viewer's zone. The page (task 6) shows the viewer's zone.
2. On a drop, the next generation starts at once, with a base backup at once. If that base backup fails while the storage is still away, it is tried again hourly, as in task 2.
3. `pg_wal` is measured with `du` inside the running database container (read only, no sign-in) rather than through a sign-in to `pg_ls_waldir()`. If the database is not running, it counts 0 and only the spool counts.
4. The guard's 90%-full condition also needs the oldest change to have waited over 5 minutes, so a full disk from something else does not drop changes that are moving. 2 GB waiting drops at once.
5. The drop's time is the helper's clock. Should the helper's clock be far off, the drop is still taken once, because it is keyed on that time.
6. The plan's `bytes` field is not included. What the storage holds per generation is not known without listing it. `waitingBytes` (spool plus `pg_wal`) is included instead.

## Next

Task 4: named moments.
