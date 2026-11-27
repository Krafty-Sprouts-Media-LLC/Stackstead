# PITR task 3: the window, measured, and the disk guard

Issue: see the PR. Parent #685.

## What it does

- **What each helper reports** (`internal/agent/walguard.go`, `proto.WALState` in `Actual.WAL`, every 30 seconds). For each spool:
  - the newest file the storage confirmed, and when it was finished. `archive_command` copies with `cp -p`, so this is the WAL file's own time, when its last change was written, never the time of a late copy;
  - the last failure, and when;
  - what waits (files, bytes, and the oldest one's age in seconds, never a clock time);
  - what PostgreSQL says about copying into the spool: the size of `pg_wal`, how many WAL files wait to be copied (`.ready`) and the oldest one's age, and whether the last copy failed (`pg_stat_archiver`);
  - the disk guard's last drop.

  What it says is about one place (prefix). A new place starts afresh, so one generation never claims another's seconds.
- **Kept on the generation** (`pitr_generations`, migration 00066). `WALReport` matches each report to its generation by prefix, for a database of that server only. The newest confirmed second only moves forward (`greatest`).
- **The window** (`backups.WindowOf`), across generations:
  - **From** is where a base backup it still keeps finished: the newest at or before 7 days ago, else the oldest. It is never earlier than 7 days ago.
  - **To** is the last confirmed send. It is never "now", and there is none before the first base backup.
  - **Stopped** when any of these holds:
    - a change has waited over 5 minutes;
    - the last attempt failed with no success after it;
    - PostgreSQL cannot copy into the spool: the last copy failed, or a WAL file has waited over 5 minutes to be copied;
    - the helper reported an error with no place to send to;
    - the last report is over 5 minutes old.
  - Ages, not the helper's clock times, are turned into times on the control server, so its clock and the helper's are never compared.
- **The alert** `wal-stopped` (Action), checked every minute by the scheduler:
  - "orders-db stopped sending its changes, 12 minutes ago. You can still go back to any second up to 14:20 UTC, but not after."
  - When PostgreSQL cannot copy: "orders-db's PostgreSQL stopped copying its changes out to be sent, 3 minutes ago. …", titled "Changes piling up in PostgreSQL". It is the same alert for that database, with its own words, because the disk fills while it lasts.
  - When `pg_wal` passes 2 GB though everything is sent (a replication slot, or `wal_keep_size`), the same title says so. Nothing is dropped for it.
  - It clears when sending works again: "Changes sent again: orders-db".
- **The disk guard** (owner, 2026-11-26: keeping the database up wins). The helper removes a database's spooled files unsent when either holds:
  - 2 GB of its changes wait in its spool;
  - or the disk is 90% full and its oldest waiting change has waited over 5 minutes.

  After a drop:
  - It sends nothing more to that place: those sends would follow a gap.
  - The drop is kept in `walguard.json`, so a restart cannot lose it.
  - `pg_wal` is not counted toward a drop. While sending is down, PostgreSQL still copies into the spool, so `pg_wal` does not grow from that. It is measured, with the `.ready` files and `pg_stat_archiver`, inside the database's running container at most once a minute, over its own socket. That needs no password, and nothing is added to the container.
- **After a drop, on the control server.** Taken once, keyed on the drop's time. The generation is found by its place alone, never by comparing the helper's time with the control server's. Only a drop made before the helper had any place (`-`) falls back to the open generation. A drop no generation matches is logged once.
  - The generation ends (`disk`) and the next starts at once (`disk`), with a base backup at once.
  - Activity gets `database.pitr.dropped`: "To keep orders-db running, Stackstead stopped keeping its changes at 15:42 UTC. You can go back to any second up to 14:29 UTC, but not after, until sending works again."
  - The alert says the same, titled "Changes no longer kept".
  - The server is sent its desired state, so the helper learns the new place.
  - A send to the dropped generation after the drop is never counted.
- **New PostgreSQL databases now keep every change from their first start**, each with its own timeline. Databases made before still use Turn on.
- **API**: `GET /api/v1/workspaces/{ws}/services/{id}/pitr` returns `{on, from, to, sending, lastSentAt, stoppedAt, reason, waitingFiles, waitingBytes, copying, pgWalBytes, droppedAt, generations}`.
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
  - the guard drops past them, never for `pg_wal`;
  - PostgreSQL's copying read and reported, also with an empty spool, and its line parsed;
  - copying that fails, or waits over 5 minutes, counts as stopped, with its own words, and clears; a big `pg_wal` alerts without a drop;
  - a helper error with no place, and a stale report;
  - a drop matched across clocks by place, and one no generation has;
  - nothing more is sent to that place, also after a restart, and sending goes on at the next place.
- `internal/alerts/backups_test.go`: "Changes not sent", "Changes sent again", "Changes no longer kept".
- `internal/api/pitr_handlers_test.go`.
- `internal/databases/pitr_test.go`: a new database keeps every change, on its own timeline.

## Review fixes (local session, 27 Nov)

1. The guard decides on the spool alone; `pg_wal` is reported and alerted on, never dropped for.
2. A failing `archive_command` is caught from `pg_stat_archiver` and the `.ready` files, counts as stopped, and has its own words.
3. A helper error with no place is kept on the open generation; a stale report counts as stopped.
4. `cp -p` keeps the WAL file's own time, so the window's end is never a late copy's time.
5. A drop is matched by place alone, the open generation only for `-`, and an unmatched drop is logged once.
6. The disk check is in `walguard_unix.go`, with a stub elsewhere: `GOOS=windows go build ./internal/agent/` works.
7. The oldest waiting file is sent as an age.

Migration 00066 gained four columns for this (`pg_wal_bytes`, `archive_ready`, `archive_oldest_at`, `archive_failing`). It is not released, so it was changed in place.

## Questions for review

1. Times in the alert and Activity words are in UTC ("14:20 UTC"), because alerts go to channels with no viewer's zone. The page (task 6) shows the viewer's zone.
2. On a drop, the next generation starts at once, with a base backup at once. If that base backup fails while the storage is still away, it is tried again hourly, as in task 2.
3. `pg_wal`, `.ready` and `pg_stat_archiver` are read inside the running database container over its own socket, which needs no password. If PostgreSQL cannot be asked, the files alone are used.
4. The guard's 90%-full condition also needs the oldest change to have waited over 5 minutes, so a full disk from something else does not drop changes that are moving. 2 GB waiting drops at once.
5. The drop's time is the helper's clock. Should the helper's clock be far off, the drop is still taken once, because it is keyed on that time.
6. The plan's `bytes` field is not included. What the storage holds per generation is not known without listing it. `waitingBytes` (the spool) and `pgWalBytes` are included instead.

## Next

Task 4: named moments.
