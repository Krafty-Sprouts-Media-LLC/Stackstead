# 0017: Warn of a memory leak before the first kill (#308)

Date: 2026-12-04. Status: approved by the owner (2026-12-05, "Approve with the fixes"), after six rounds of review. It is built in this PR, into release/1.8.0.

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
- The control server folds these into minute rows per copy, in a new table `copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes)`, made by migration 00121 (00120 is #306's).
- Minute rows are kept 48 hours: about 4,300 rows a day for a part with 3 copies.
- They are also folded into hour rows per copy (the same table, `step` 3600), kept 35 days: about 2,500 rows for a part with 3 copies. Rule 6 reads these to compare with last week and last month.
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
4. **It is big enough.** It grew by at least the smaller of these two over the window:
   - 10% of the **room it had left** at the window's start (its ceiling, rule 5, minus where it started);
   - 64 MB.

   It must also grow by at least 16 MB, so noise on a part with plenty of room does not count. The test is measured against the room left, not the level, so a slow leak close to its limit still counts.

   On paper, for the 3-day slow leak below: when it first passes, its window starts at about 1,529 MB of a 2 GB limit, so the room left is about 519 MB. 10% of that is 52 MB. Six hours at 12 MB an hour add 72 MB, which passes.

5. **It would run out soon.** At the window's pace, it reaches its ceiling within **48 hours**. The pace is a robust line: the median of the slopes between pairs of hours.
   - The ceiling is the copy's own memory limit when it has one.
   - With no limit, the copy runs out when **its own server** does. Copies with no limit on one server share that server's free memory, so none is given all of it. The server's memory not in use now (`servers.mem_total_bytes` minus the latest `server_metrics.mem_used_bytes`) is divided by the combined pace of every rising copy with no limit on that server, in any part. That is when the server runs out, and it is this copy's time. A part spread over several servers has each copy judged on its own server, never against a total.
6. **It is not a repeat of an earlier day.** A daily, weekly or monthly curve rises and then comes back down. A leak rises and stays up. The window is compared with the same 6 hours on earlier days:
   - **each of the last 7 days**, yesterday among them;
   - **the same weekday a week earlier** (the 7th day back), for a Monday ramp after a flat Sunday;
   - **the same day a month earlier**, counted from the month's end, for a month-end batch. For example, the last day of the month is compared with the last day of the month before.

   The window is a repeat only when both of these hold:
   - **The shape matches one day.** On at least one of those days, memory rose over those 6 hours by half as much as today or more, in proportion to where it started. Call that day the match, and a quarter of the match's rise the tolerance.
   - **The start matches every matching day.** Today's window starts within the tolerance (at most that far, either way) of where the window started on **every** day whose shape matches, not only the one with the largest rise. A day that did not rise like this, such as the flat Sunday before a Monday ramp, says nothing about where a climb starts, so it is left out. (Changed in the build: comparing with every day that has data made a Monday ramp or month-end batch fire once its window started part way up the climb, because the flat days between started lower. Its own tests showed it.)

   The tolerance follows the match's own rise, so it works at any size:
   - **A daily curve that rose 320 MB** gives a tolerance of 80 MB. A curve that comes back down each night starts within 80 MB of every earlier day, even with some drift, so it is a repeat.
   - **A leak of 12 MB an hour** rose 72 MB in yesterday's window, which gives a tolerance of 18 MB. It starts today 288 MB above yesterday, so it is not a repeat, at 1.5 GB of 2 GB or at 3.5 GB of 4 GB alike.
   - **A slow leak under a daily curve** is caught by the older days. Take a 50 MB-a-day leak under a 400 MB daily curve. The check runs every 10 minutes on a sliding window, so the window that first passes is part way up the morning climb, not the whole of it. The 03:00 to 09:00 window rises about 212 MB (200 MB of curve and 12 MB of leak), which gives a tolerance of about 53 MB. On day 2 its start is within that of yesterday's (50 MB) but not of day 0's (100 MB), so it stops being a repeat once the copy has two days behind it, however slow the leak is next to the curve. The slower the leak, the more days that takes, up to the month.

   If it is a repeat, it does not fire. A part that climbs every morning, every Monday or every month-end, and falls back after, starts each time near the same level, so it is a repeat.

   **Where each day comes from:**
   - Yesterday is read from the copy's own minute rows when the copy ran then, past its first hour (warm-up is never read, rule 1).
   - The days before yesterday, last week and last month are read from the copy's own hour rows when it ran then. The rule compares only where each window started and how much it rose, so hourly figures are enough.
   - When the copy started since, the figures come from the average per copy of the part's other copies that ran then on the same server, and only when their hour rows cover the window from its start.
   - A day with no data is skipped. With no yesterday at all (a part under a day old), this rule cannot pass, so a new part waits until it has one. Any other day with no data is left out of both conditions.
7. **It holds twice.** Rules 1 to 6 must pass on two checks an hour apart. The second check has a fresh hour of data, so a rise that ends within the hour does not fire.

### Why warm-up, a cache and a daily rise do not fire

- **Warm-up** happens in the first minutes after a start. The first hour of each line is never read.
- **A cache with a size** fills and then stays flat. Examples: Redis with `maxmemory`, a JVM heap up to `-Xmx`, PostgreSQL's shared buffers, PHP's opcache. Rule 3 catches the levelling off, and rule 2 fails as soon as the hourly medians stop rising.
- **File cache** is already left out of the figure.
- **A daily traffic curve**, such as a 6-hour morning rise, can pass rules 1 to 5. It fails rule 6, because it rose the same way yesterday (or a week or a month earlier) and came back down, and rule 7 holds it for an hour more.
- **A cache with no size** grows steadily until it is killed. Examples: Redis with no `maxmemory`, or an in-memory map that is never emptied. That is a real problem with the same ending as a leak. So the alert says "keeps growing", not "leak", and its text names both.

### Tests

Each case uses a real-shaped curve. The daily cases use per-copy minute rows over 3 days. The weekly and month-end cases use per-copy hour rows over 5 weeks, the rows rule 6 reads for them:

- **A daily ramp:** 400 MB at night, a climb to 800 MB from 06:00 to 12:00, back down by 20:00, the same each day, with noise. It must never fire.
- **A cache:** a fast climb to its size in 2 hours, then flat. It must never fire.
- **A leak after a deploy:** the part ran flat at 300 MB the day before. A new copy then leaks a steady 60 MB an hour toward a 1 GB limit. Rule 6 reads yesterday from the earlier copy, which stayed flat, so it is not a repeat. It must fire on the second check after the copy has run 7 hours, at about 780 MB, some 4 hours from the limit.
- **A slow leak over 3 days:** a steady 12 MB an hour (noise under 5 MB) from 1.2 GB toward a 2 GB limit, with no restart, on a part with no earlier copy. It rises the same way every day but never comes back down. It must never be read as a daily repeat.
  - **When it can first pass.** The limit comes under 48 hours away after about 20 hours. Rule 6 needs a full yesterday for the window's hours, and the copy started at hour 0, so the first window with one is hours 25 to 31, compared with yesterday's hours 1 to 7.
  - **When it fires.** It passes first at hour 31 and fires on the second check, at hour 32 (rule 7). It stays open through day 3.
  - **On paper, at hour 31:** the window runs from about 1,529 MB to 1,601 MB.
    - Rule 4: it grew 72 MB. The room left at the window's start is about 519 MB, and 10% of that is 52 MB.
    - Rule 5: about 37 hours to the limit.
    - Rule 6: yesterday's window rose 72 MB, which gives a tolerance of 18 MB. Today starts about 288 MB above yesterday's start.
- **A weekly shape:** flat on Sunday, then a ramp on Monday that falls back by Tuesday. It must not fire on the second Monday, because it repeats the Monday a week earlier.
- **A month-end batch:** a rise on the last day of each month that falls back the next day. It must not fire on the second month-end, because it repeats the month before.
- **A daily ramp on top of a leak:** the morning rise each day, plus a steady leak. It must fire, because each morning starts higher than the one before.
- **A slow leak under a daily curve.** These are hour rows for the older days and minute rows for the last two, over 5 days, for a copy started at 00:00 on day 0, with a 2 GB limit, checked every 10 minutes.
  - **The memory:** 600 MB at night, and a climb of 400 MB from 06:00 to 12:00 that is back down by 20:00. Under that, a steady leak of 50 MB a day, an eighth of the daily rise.
  - **Rules 1 to 5** pass on the morning checks whose window has enough of the climb in it: from about 09:00, when rule 5's pace puts the limit some 32 hours away. Rule 6 then decides.
  - **Day 1:** day 0 is the only earlier day. The windows that pass rules 1 to 5 for an hour rise more than 200 MB, so their tolerance is over 50 MB and today's start is within it: a repeat, and it does not fire.
  - **Day 2:** the 03:00 to 09:00 window rises about 212 MB, a tolerance of about 53 MB. Today starts 50 MB above yesterday but 100 MB above day 0, outside it, so it is not a repeat. It first passes at about 09:00 and passes again on the check an hour later, so it must fire on **day 2, at about 09:30 to 10:00** (rule 7), and never on day 0 or day 1. The test asserts that window, with the exact minute the 10-minute checks give.
  - **The evening of day 2:** the curve is back down, but a check passed less than 24 hours before, so the alert stays open. Each later morning passes again, so it stays open until the copy restarts.
- **Copies with no limit sharing a server:** three rising copies on one server with 1.5 GB free. Each copy's time is the server's, at their combined pace, not 1.5 GB each.
- **A restart:** a leak whose copy restarts. The line starts again, and the alert ends.
- **Two copies:** two copies, one leaking and one flat. The alert names the leaking one.
- **A server's free memory:** two copies with no limit on two different servers. Each copy is judged on its own server.

### When it ends

It ends when the copy that raised it restarts (a new `StartedAt`). It also ends when both of these hold:
- **The last 3 hours no longer meet one of these:**
  - **Rule 2 for 3 hours.** The 3 hours are cut into one-hour pieces, and each hour's median must be higher than the hour before in both steps.
  - **Rule 5.** At the pace of those 3 hours, it still reaches its ceiling within 48 hours.
- **No check in the last 24 hours passed rules 1 to 6.**

So a copy that levels off, or slows enough that its ceiling is more than 48 hours away, ends the alert a day after it last grew. A slow leak under a daily curve passes every morning, so its alert stays open through the evenings when the curve comes back down. It is not closed and opened again each day.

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
