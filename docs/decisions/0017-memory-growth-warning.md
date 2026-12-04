# 0017: Warn of a memory leak before the first kill (#308)

Date: 2026-12-04. Status: proposed. This is the design only. It is built in this PR after review.

## The question

A part that leaks memory grows a little every hour until the kernel kills it. #306 alerts at the kill. #308 asks for a warning hours before it, from the part's own memory line, without firing on a part that is only warming up or filling a cache.

What counts as growth, over which window, and why does a normal warm-up or cache not count?

## What Stackstead already has

- **Each part's memory, every 15 seconds** (`container_samples.mem_bytes`), from Docker's stats: usage minus `inactive_file`, the same figure `docker stats` shows. File cache the kernel can drop at once is already left out. Copies on one server are added up, and servers are added up.
- **Minute rows for 7 days** (`metric_rollups`, step 60, name `mem`): the average and the peak of each minute.
- **When a copy dies** (`service_deaths`), **deploys**, and **its memory limit** (`mem_limit_bytes`, the copies' limits added up; 0 when it has none).

What it does not have is **how many copies** each sample covers. A part scaled from 2 copies to 3 has a memory line that jumps by half, and a jump is not a leak. So this adds a copy count to each sample (below).

## Decision

One new alert, **Memory keeps growing** (`memory-growing`, on the part, severity **Action needed**), through the existing alert pipeline and Notify settings, with no new routing. The control server checks every part every 10 minutes, from the minute rows.

### The steady stretch: restarts reset it

The line is only read since the part last started fresh. The stretch starts at the latest of these:

- a deploy of the part ended, or it was restarted or started;
- a copy of it died (`service_deaths`, which includes out-of-memory kills from #306);
- its number of copies changed;
- its memory limit changed;
- its server's helper reconnected after more than 5 minutes away (the samples in between are missing, and the server may have rebooted).

The **first hour** of the stretch is skipped: that is warm-up. The check reads the **next 6 hours or more**, so nothing is said about a part until it has run 7 hours without a restart. A part redeployed every few hours is never checked, and that is right: it never runs long enough to leak to its limit.

### What counts as growth

Every one of these must hold over the window (the last 6 hours of the stretch, after its first hour):

1. **Enough data.** At least 90% of the window's minutes have a sample. Missing minutes are unknown, never zero.
2. **It rises steadily.** The window is cut into six one-hour pieces. Each hour's median is higher than the hour before in at least 4 of the 5 steps, and the last hour is the highest. A spike or a dip in one hour cannot make a trend; a median ignores single peaks.
3. **It is not slowing down.** The slope of the last 2 hours is at least half the slope of the first 2 hours. A cache, a JIT or a heap filling to its size climbs fast and then levels off; a leak keeps its pace.
4. **It is big enough.** It grew by at least 10% of where the window started and at least 64 MB. Small drift is not worth waking anyone.
5. **It would run out soon.** At the window's pace (a robust line through the minutes: the median of slopes between pairs of hours), it reaches its limit within **48 hours**. Its limit is its memory limit when it has one; otherwise its own use now plus the server's memory not in use now (`servers.mem_total_bytes` minus `server_metrics.mem_used_bytes`), since an uncapped part runs out when the server does.

### Why warm-up and a cache do not fire

- **Warm-up** happens in the first minutes after a start. The first hour of each stretch is never read.
- **A cache with a size** (Redis with `maxmemory`, a JVM heap up to `-Xmx`, PostgreSQL's shared buffers, PHP's opcache) fills and then stays flat. Rule 3 catches the levelling off, and rule 2 fails as soon as the hourly medians stop rising.
- **File cache** is already left out of the figure (usage minus `inactive_file`).
- **A cache with no size** (Redis with no `maxmemory`, an in-memory map that is never emptied) does grow steadily until it is killed. That is a real problem with the same ending as a leak, so the alert says "keeps growing" and not "leak", and its text names both.
- **More traffic** makes memory rise during the day and fall at night. Over 6 hours that can pass rules 2 to 4. Rule 5 only fires when the limit is under 48 hours away at that pace, and the alert clears when the pace eases (below). The test set includes a daily curve that must not fire.

### When it ends

It ends at the next restart (any of the stretch starts above), or when the last 3 hours, read the same way, no longer meet rules 2 and 5. It is not raised during a deploy, and it stays quiet while the part's Crashing or `oom-kill` alert is open: those already say it.

### What the alert says

- Title: **Memory keeps growing: web (shop)**
- What: "Its memory rose from 410 MB to 780 MB over the last 6 hours, a little every hour, since it started at 03:12. At this pace it reaches its 1 GB limit in about 9 hours."
- Matters: "When it reaches its limit, the kernel kills its processes and visitors get errors."
- To do: "Restart it to get memory back for now, then look for what grows: a leak, or a cache with no size."
- Cause: the existing recent-change cause, so a deploy just before the stretch began is named.
- Link: the part's Metrics, with memory shown over the stretch.

### The copy count

`ContainerSample` gets `copies` (how many running copies the sample adds up). The helper already counts them in the same loop. `container_samples` gets a `copies smallint` column (migration 00121; 00120 is #306's). It is folded into the minute rows as the series `copies` (its peak). An older helper sends no copy count; it is read as unknown, and a part on an older helper is not checked (the helper version is on each server, so the Server page's update notice covers it).

## Outside systems

- **Docker's stats.** Assumes `usage` and `stats.inactive_file` are there. True on cgroup v2. On cgroup v1 Docker also reports `inactive_file` for the container's own cgroup, so the figure is the same. If a figure is missing, the sample has no memory and the minute counts as missing (rule 1).
- **The kernel.** Nothing is read from it directly for this alert.
- **When the check fails** (the database query errors), nothing is raised or cleared that round, and the next round in 10 minutes tries again.

## Is it Stackstead's job

Yes. It is Stackstead's own data about parts it runs, and its alert pipeline. It reads no app's insides: it cannot say what grows, only that the part does.

## Questions for review

1. **48 hours.** Rule 5 warns when the limit is under 48 hours away. Shorter (24 hours) means fewer warnings and less lead time.
2. **Databases.** Managed databases are parts too. PostgreSQL, MySQL and Valkey fill their caches to a size and level off, so rules 2 and 3 should keep them quiet. The default built: they are checked like any part. The other choice is to leave databases out.
3. **No chart mark.** The default built marks nothing on the Metrics chart; the alert links to it.
