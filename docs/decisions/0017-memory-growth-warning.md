# 0017: Warn of a memory leak before the first kill (#308)

Date: 2026-12-04. Status: proposed, revised after the owner's review (2026-12-04). This is the design only. It is built in this PR after review.

## The question

A part that leaks memory grows a little every hour until the kernel kills it. #306 alerts at the kill. #308 asks for a warning hours before it, from the part's own memory line, without firing on a part that is only warming up, filling a cache, or following its daily traffic.

What counts as growth, over which window, and why does a normal warm-up, cache or daily rise not count?

## What Stackstead already has

- **Each part's memory, every 15 seconds** (`container_samples.mem_bytes`), from Docker's stats: usage minus `inactive_file`, the same figure `docker stats` shows. File cache the kernel can drop at once is already left out.
- **Minute rows for 7 days** (`metric_rollups`, step 60, name `mem`).
- **Each copy's start time**: Docker's `State.StartedAt`, which the helper already reads for every container (`docker/driver.go:500`, sent as `ContainerState.StartedAt`).

The memory figure is **added up across a part's copies, and across servers**. A sum cannot show a leak: one copy restarting drops it, a copy added raises it, and two copies that each leak slowly look like one leaking twice as fast. So this measures each copy on its own.

## Decision

One new alert, **Memory keeps growing** (`memory-growing`, on the part, severity **Action needed**). It goes through the existing alert pipeline and Notify settings, with no new routing. The control server checks every copy every 10 minutes. The part's alert opens when any of its copies passes, and it names that copy and its server.

### Each copy's memory

- The helper already reads each copy's stats to add them up. It now also sends each copy's own figure with each sample: `ContainerSample.Copies []CopyMem{Name, StartedAt, MemBytes, MemLimitBytes}`.
- The control server folds these into minute rows per copy, in a new table `copy_memory (service_id, server_id, container, started_at, minute, avg_bytes, peak_bytes, limit_bytes)`, made by migration 00121 (00120 is #306's).
- Rows are kept 48 hours, which is what the check needs. One part with 3 copies is about 4,300 rows a day.
- An older helper sends no copies. Its parts are not checked, and the server's update notice covers it.

### Where a copy's line starts: the event source for a restart

A copy's line starts at its **`StartedAt`**, which Docker sets each time the container's process starts:

- a new copy from a deploy;
- a restart by the person, by the reconciler, or by Docker's restart policy;
- a reboot of the server.

A new `StartedAt` is a new line, so any restart resets it, with no need to read deploys or deaths.

A gap in a copy's samples of more than 5 minutes (the helper away) also starts a new line, because the minutes in between are unknown.

The **first hour** of each line is skipped: that is warm-up. The check reads the **6 hours after it**, so nothing is said about a copy until it has run 7 hours.

### What counts as growth

For a copy, every one of these must hold over its window (the last 6 hours of its line, after the first hour):

1. **Enough data.** At least 90% of the window's minutes have a sample. Missing minutes are unknown, never zero.
2. **It rises steadily.** The window is cut into six one-hour pieces. Each hour's median is higher than the hour before in at least 4 of the 5 steps, and the last hour is the highest. A median ignores single peaks.
3. **It is not slowing down.** The slope of the last 2 hours is at least half the slope of the first 2 hours. A cache, a JIT or a heap filling to its size climbs fast and then levels off. A leak keeps its pace.
4. **It is big enough.** It grew by at least 10% of where the window started and at least 64 MB.
5. **It would run out soon.** At the window's pace, it reaches its ceiling within **48 hours**. The pace is a robust line: the median of the slopes between pairs of hours.
   - The ceiling is the copy's own memory limit when it has one.
   - With no limit, it is the copy's own use now plus **its own server's** memory not in use now: `servers.mem_total_bytes` minus the latest `server_metrics.mem_used_bytes` of the server it runs on. A part spread over several servers has each copy judged against its own server, never a total.
6. **It is not yesterday's shape again.** The part's memory over the same 6 hours of the clock yesterday (from the 7-day minute rows) must not have risen by half as much or more, in proportion to where it started. A part that climbs every morning and falls back every evening rose yesterday too. A leak does not repeat. With no yesterday (a part under a day old), this rule cannot pass, so a new part waits until it has one.
7. **It holds twice.** Rules 1 to 6 must pass on two checks an hour apart. The second check has a fresh hour of data, so a rise that ends within the hour does not fire.

### Why warm-up, a cache and a daily rise do not fire

- **Warm-up** happens in the first minutes after a start. The first hour of each line is never read.
- **A cache with a size** fills and then stays flat. Examples: Redis with `maxmemory`, a JVM heap up to `-Xmx`, PostgreSQL's shared buffers, PHP's opcache. Rule 3 catches the levelling off, and rule 2 fails as soon as the hourly medians stop rising.
- **File cache** is already left out of the figure.
- **A daily traffic curve**, such as a 6-hour morning rise, can pass rules 1 to 5. It fails rule 6, because it did the same yesterday, and rule 7 holds it for an hour more.
- **A cache with no size** grows steadily until it is killed. Examples: Redis with no `maxmemory`, or an in-memory map that is never emptied. That is a real problem with the same ending as a leak. So the alert says "keeps growing", not "leak", and its text names both.

### Tests

Each case uses a real-shaped curve over 3 days of minute rows:

- **A daily ramp:** 400 MB at night, a climb to 800 MB from 06:00 to 12:00, back down by 20:00, the same each day, with noise. It must never fire.
- **A cache:** a fast climb to its size in 2 hours, then flat. It must never fire.
- **A leak:** a steady 60 MB an hour toward a 1 GB limit. It must fire on the second check after the copy has run 7 hours.
- **A restart:** a leak whose copy restarts. The line starts again, and the alert ends.
- **Two copies:** two copies, one leaking and one flat. The alert names the leaking one.
- **A server's free memory:** two copies with no limit on two servers. Each copy is judged against its own server.

### When it ends

It ends when the copy that raised it restarts (a new `StartedAt`), or when the last 3 hours, read the same way, no longer meet rules 2 and 5.

It is not raised during a deploy. It stays quiet while the part's Crashing or `oom-kill` alert is open, because those already say it.

### What the alert says

- **Title:** "Memory keeps growing: web (shop)"
- **What:** "Copy 2 of web, on edge-01, grew from 410 MB to 780 MB over the last 6 hours, a little every hour, since it started at 03:12. At this pace it reaches its 1 GB limit in about 9 hours. Yesterday at these hours it stayed flat."
- **Matters:** "When it reaches its limit, the kernel kills its processes and visitors get errors."
- **To do:** "Restart it to get memory back for now, then look for what grows: a leak, or a cache with no size."
- **Cause:** the existing recent-change cause, so a deploy just before the line began is named.
- **Link:** the part's Metrics, showing memory over the line.

## Outside systems

- **Docker's stats.** Assumes `usage` and `stats.inactive_file` are there. That is true on cgroup v2, and on cgroup v1, where Docker reports `inactive_file` for the container's own cgroup. If a figure is missing, the minute counts as missing (rule 1).
- **Docker's `State.StartedAt`.** Assumes Docker sets it at each start of the process. That is true for docker run, restarts and the restart policy. A copy whose start time cannot be read is not checked.
- **When the check fails** (the database query errors), nothing is raised or cleared that round. The next round, 10 minutes later, tries again.

## Is it Stackstead's job

Yes. It is Stackstead's own data about parts it runs, and its own alert pipeline. It reads nothing inside an app. It cannot say what grows, only that the copy does.

## Questions for review

1. **48 hours.** Rule 5 warns when the limit is under 48 hours away. Shorter (24 hours) means fewer warnings and less lead time.
2. **Databases.** Managed databases are parts too. PostgreSQL, MySQL and Valkey fill their caches to a size and then level off, so rules 2 and 3 should keep them quiet. The default built checks them like any part. The other choice is to leave databases out.
3. **No chart mark.** The default built marks nothing on the Metrics chart, and the alert links to it.
4. **A part under a day old** waits for a yesterday before rule 6 can pass (default). The other choice is to skip rule 6 until then and rely on rule 7 alone.
