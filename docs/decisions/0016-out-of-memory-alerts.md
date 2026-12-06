# 0016: Alerts on out-of-memory kills (#306)

Date: 2026-12-04. Status: approved by the owner (2026-12-05), after four rounds of review, and built in this PR.

## The question

On 2026-11-18 a part sat at its 1 GB limit, and the kernel killed its PHP-FPM workers about every 15 seconds. The part never died, so the Crashing rule, which counts copies that die, saw nothing. Another server had about 60 kills across the whole machine in two days: an uncapped Next.js app and an uncapped Redis.

Stackstead already reads Docker's `oom` and `die` events (`agent/docker/exits.go`). It marks a copy that *died* of memory (`service_deaths.oom_killed`), and the Crashing alert says so. Two kinds of kill are still missed:

- **Inside a part:** a process inside a part is killed and the copy carries on.
- **Outside the apps:** a process outside Stackstead's apps is killed when the whole server runs out of memory.

What should Stackstead watch, and how should it alert on these kills?

## Decision

Two new alerts, through the existing alert pipeline and Notify settings, with no new routing:

1. **A part lost processes to the out-of-memory killer** (`oom-kill`, on the part).
2. **The server ran out of memory** (`server-oom`, on the server).

### How each kill is seen

The helper runs as root on the server, so it can read these three sources directly:

| Source | What it gives | Since |
|---|---|---|
| The part's cgroup `memory.events` (cgroup v2) | `oom_kill`: processes in that container killed by any out-of-memory kill, its own limit's or the whole server's. `oom`: times the container hit its own limit and the killer ran. | kernel 4.19 / 5.x, cgroup v2 |
| `/proc/vmstat` `oom_kill` | every out-of-memory kill on the server, whatever the process | kernel 4.13 |
| The kernel log, `/dev/kmsg`, lines starting `oom-kill:` | for each kill: `constraint` (`CONSTRAINT_MEMCG` = a limit, `CONSTRAINT_NONE` = the whole server), `task_memcg` (whose cgroup) and `task` (the process name) | kernel 4.19 |

**For each copy, each of Stackstead's own jobs and its builder**, the helper finds the container's cgroup once, from `/proc/<pid>/cgroup` of its main process (Docker's `State.Pid`). It keeps that path until the container changes, so the same code works for both the systemd and the cgroupfs driver. Stackstead's own jobs are the one-off containers (`stackstead.oneoff`) it starts with a memory cap and no part, plus the image builder, which runs all the time under its own cap. A release step or a scheduled run is also a one-off, but it carries its part's label, so its kills are that part's.

| Job | Where | Cap |
|---|---|---|
| backup (restic) | `restic.go:106` | 512 MB |
| database archive base backup (wal-g) | `walgbase.go:177` | 1 GB |
| database restore (wal-g) | `walgrestore.go:347`, `:363` | 2 GB |
| file jobs | `files.go:155`, `:208` | 256 MB |
| the image builder (BuildKit) | `docker/builder.go:61`, `OOMKilled` read at `:88` | its set memory |

With every sample (each 15 s) the helper reads two counters from each tracked cgroup's `memory.events`. It sends how much each rose since the last sample:

- `oom`: the container reached **its own cap** and the killer ran.
- `oom_kill`: processes in it were killed, by **any** out-of-memory kill, its own cap's or the whole server's.

A counter that went down means the cgroup was made again (Docker restarted the copy), and the new value counts as the rise. A container that started since the last sample (a new copy, or one Docker restarted in place) counts from 0, so a kill before its first read is still its own. A main process in a child cgroup (`.../docker-<id>.scope/init`, as BuildKit does) is counted at the container's own cgroup, where its cap is. The server's count is read before the containers' counters, and a kill the counters show a sample before the count is taken off the next sample's leftover, so it is never counted twice.

**On cgroup v1** there is no `oom` counter. `memory.oom_control` has only `oom_kill`, `under_oom` and `oom_kill_disable`, so on v1 the counters tell that a container lost processes, but not whether to its own cap or to the whole server. On v1, each kill is placed the way step 2 and step 3 below place a kill whose cgroup is gone:
- **The kernel log line decides when there is one.**
- **Otherwise the near-full test decides.** A kill counts as server-wide only when the server was near full in that sample. Otherwise it is at the container's cap, or, for a part with no cap, server-wide.
- **Stackstead's own jobs and the builder** are always at their cap.

Ubuntu 22.04 and later and Debian 12 use cgroup v2 by default, so v1 is the uncommon case.

**How a cap kill is told from a server-wide kill, without the kernel log (cgroup v2).** A kill in a container whose `oom` rose in the same read is a kill at its cap. A kill where only `oom_kill` rose is a server-wide kill that landed in it. The kernel log, when readable, confirms it per kill (`CONSTRAINT_MEMCG` or `CONSTRAINT_NONE`), but the counters decide alone when it is not. **A kill at a cap is never counted as server-wide**, whoever's cap it is. That includes caps Stackstead does not track: another program's container with a memory limit, or a systemd service with `MemoryMax`. A kernel line with `CONSTRAINT_MEMCG` is never server-wide, whichever cgroup it names.

**The server's own memory in each sample.** With every sample the helper also reads `MemAvailable` and `MemTotal` from `/proc/meminfo`. The server counts as **near full** in a sample when `MemAvailable` is under 5% of `MemTotal` in that sample or the one before. The kernel's server-wide killer runs only when memory is that short, so this is the test used wherever the kernel log is missing.

**Kills in Stackstead's own jobs** never raise a part's alert. At its cap, the job fails as today. Its failure, such as the backup failing alert or the file job's error, now says why: "The backup ran out of memory at its 512 MB cap." It raises no server alert.

How the job's failure knows it was memory: a one-off is removed as soon as it ends (`oneshot.go:121-123`), so the helper reads it first. Before that remove, `RunOnce` inspects the container, and `State.OOMKilled` set means its main process was killed for memory. When the container is already gone, the job's own paired `oom` and `die` events say the same. Either one makes the job's error "ran out of memory at its cap". A server-wide kill that lands in a job is counted in the server alert below, named as Stackstead's own: "Stackstead's backup job".

**A copy that is gone before the next read.** A copy killed at its own cap usually dies. The reconciler then removes it at once (`reconcile.go:430-439`), and its cgroup is gone before the next 15-second read. Docker's `oom` event does not say whether the kill was at its cap or server-wide. So kills are attributed in this order before the server count is looked at:

1. **The counters at the moment of the event.** On Docker's `oom` event, the helper reads that container's `memory.events` at once, before handling the `die` that follows. When the cgroup is still there, the counters decide as above on cgroup v2 (on v1, see above).
2. **The kernel log.** When the cgroup is already gone, the kernel log line for that kill decides, if it was read: `CONSTRAINT_MEMCG` for that container's cgroup (its `task_memcg`, and `oom_memcg` where the kernel prints it) is a kill at its cap, and `CONSTRAINT_NONE` is server-wide.
3. **The paired events, and a guess only without the log.** With neither the counters nor the log line, the `oom` and `die` pair that `exits.go` already makes places the kill:
   - **In one of Stackstead's own jobs or the builder:** always at its cap. (The web proxy has no cap, and is placed like a part.) A job is a short task under a tight cap, removed at once, so its kill must never be left over to fire the server alert.
   - **In a part:** server-wide when the server was near full in that sample; otherwise at its cap if it has one. A part with no cap can only be killed server-wide. This is the only place a guess is made.

   Either way the kill is that part's or that job's. A part's is told by Crashing, as today, and not again.
   A container that is gone takes every kernel line of its own, so a copy that lost several processes before it died leaves none over.
4. **What is left over.** A kernel line of a tracked container that nothing took (its first read was only a baseline) is that container's, with its own constraint. The server's own count is `/proc/vmstat`'s `oom_kill`. A rise there that steps 1 to 3 do not explain is a kill outside every tracked container. Its kernel line decides it when there is one: `CONSTRAINT_NONE` is server-wide, and `CONSTRAINT_MEMCG` is another program at its own cap, recorded but never alerted. With no kernel line, the leftover counts as server-wide **only when the server was near full** in that sample; otherwise it was another program at its own cap. Only server-wide kills, from steps 2 to 4, feed the server alert.

**Timing.** Attribution waits for the kernel log:
- The helper reads `/dev/kmsg` as soon as Docker's `oom` event arrives, as well as with each sample.
- Each kill, and each sample's server count, is settled one sample (15 s) late. By then the kill's kernel line and its paired events have arrived before steps 2 to 4 look for them.

**The kernel log.** With every sample the helper also reads the new `oom-kill:` lines in `/dev/kmsg`:

- It opens it once and seeks to its end, so old lines are not read again.
- From each line it keeps only the process name, the constraint (`CONSTRAINT_MEMCG` or `CONSTRAINT_NONE`), and whose it was: a copy, a job (matching `task_memcg` to a tracked cgroup), or outside the apps. It keeps the cgroup paths of copies and jobs removed in the last minute, so a line read just after a remove still finds its owner.
- **Overruns.** When the ring wrapped before the helper read it, the read returns `EPIPE`. The helper takes that as "some lines were lost", carries on with the next line, and leaves those kills unnamed. The counts still come from the counters.

What the helper sends with each sample is a list of kills, one entry for each part or job, plus one for "outside the apps":

```
OOMKill{ServiceID (empty: not a part), Job ("backup", "base-backup", "restore", "files", or empty), Process, Kills, AtLimit bool}
```

**Storage.** The control server stores each entry as a row in a new `oom_kills` table: server, part (or null), job (or null), when, process, count, at limit. The table needs migration 00120. Rows exist only when something was killed, which is rare, and they are kept 30 days like `service_deaths` (`HourRetention`).

### The alerts

**`oom-kill`, on the part.** Severity: Action.

- **Fires** when the part lost at least one process in the last 5 minutes.
- **Clears** after 30 minutes with none.
- **Waits** while the part deploys, like Crashing.
- **Words**, naming the part and its limit:
  - at its limit: "shop-web hit its 1 GB memory limit and lost 23 processes to the out-of-memory killer in 5 minutes."
  - with no limit: "shop-web lost 2 processes when edge-01 ran out of memory. It has no memory limit."
  - The process names follow when the log gave them: "(php-fpm ×23)".
- **Fix:** the alert links to the part's memory limit. It suggests nothing automatic.
- **A copy that died of memory** still raises Crashing, as today. While Crashing is open for that part, the oom-kill alert stays quiet, so the same kill is not told twice. Before Crashing opens, a kill that ended a copy (a death marked out of memory in the same 5 minutes) is not counted here either: it is Crashing's, as step 3 says.

**`server-oom`, on the server.** Severity: Outage.

- **Fires** when the whole server ran out of memory in the last 5 minutes: a server-wide kill in a part or a job, or a kill outside every tracked container that is server-wide by its kernel line or, without one, while the server was near full (steps 1 to 4 above). A kill at any cap, a part's, a job's, the builder's or another program's, never fires it.
- **Stays quiet** when every kill in those 5 minutes is explained by parts whose Crashing alert is open: Crashing already says it.
- **Clears** after 30 minutes with none.
- **Words**: "edge-01 ran out of memory: the kernel killed 3 processes in 5 minutes: shop-web's node ×2 (no memory limit), redis-server ×1 outside Stackstead's apps." With no kernel log, the list is left out and the count stays.
- **Why Outage:** when the whole server runs out, every app on it slows or stops, as on 2026-11-18. A part at its own limit is contained, so it is Action.
- **Fix:** it links to the server page's memory sentence, where each app's limit, what is set aside and Stackstead's own use show (#1324).

**Notify and routing.** Both kinds are added to the alert kinds, to the messages and to the Notify settings' list, like the other kinds. They follow quiet hours and an app that matters less (`notify`), with no new routing.

**The chart.** Kills are not marked on the Metrics chart in this PR. That chart is a drawn screen, and the drawing has no mark for them, so nothing is drawn that is not built. The rows keep the times, so a later PR can mark them.

## What it assumes, is it true, is it Stackstead's job, what happens when it fails

- **The kernel's counters exist.**
  - *True?* `memory.events` `oom_kill` and `/proc/vmstat` `oom_kill` are in every kernel Stackstead supports (Ubuntu 22.04 and later, Debian 12: 5.15 and later, cgroup v2 by default).
  - *On failure:* if a file is missing, that source is skipped and the helper logs it once. The other sources still work. With none, no kill is seen and nothing is sent as zero; the Crashing rule still works as today.
- **The helper can read the cgroup and the kernel log.**
  - *True?* It runs as root (the systemd unit sets no user), and `/dev/kmsg` is readable by root.
  - *On failure:* if a host locks down `/dev/kmsg` (`kernel.dmesg_restrict` does not stop root, but a container runtime might), the process names are left out and the counts still come.
- **Is it Stackstead's job?** Yes for its parts: it set their limits and runs them. For processes outside the apps, it only says that the server ran out and names the process. It never acts on processes it doesn't run.
- **What is missed, and when:**
  - **A copy removed within the same 15 s as its kill:** its cgroup is gone before the next read. Its paired `oom` and `die` events place the kill in that part (step 3), after the kernel log line if one was read (step 2), so the server count does not turn it into a server alert.
  - **The helper restarting:** each source's first reading after a start is only a baseline, so kills while the helper was down are not counted. The server count is missed too. A copy that died of memory meanwhile is still marked by Docker's `die` event, as today.
  - **The kernel log ring overflowing:** the read returns `EPIPE`, and the helper carries on from the next line. Names are lost, but the counts come from the counters, not the log.
  - **The control server down:** samples wait in the helper's buffer, as today, and the alert is raised when they arrive: a kill counts from the later of when it happened and when it arrived (`received_at`).

## Not chosen

- **Reading only Docker's `oom` events.**
  - One event can stand for several kills, it carries no process name, and a kill of the whole server is not always reported.
  - The counters are exact. The events stay as the backstop for a copy that is gone.
- **Alerting on the `max` counter (hits of the limit without a kill).** The kernel reclaims file cache at the limit as normal work, so `max` rises on healthy apps that read files. Memory pressure (`memory.pressure`) is #297's.
- **Stopping or restarting anything.** The alert says what happened and links to the limit. The person decides.

## Order of work

One PR, this one, after review:

1. helper (cgroup path, counters, kernel log), `proto.OOMKill`;
2. control server (migration 00120, store, keep 30 days);
3. the two rules, their messages and Notify entries;
4. tests:
   - the counters, with a fake `/sys/fs/cgroup`, `/proc/vmstat` and kernel log;
   - a counter reset;
   - cgroup v1: a kill decided by the kernel log line, and without it by the near-full test;
   - a copy gone before the read, attributed through its paired events, with no server alert;
   - a job at its cap, with its container still there (`OOMKilled`) and already gone (paired events): the job's failure names memory, and no alert is raised;
   - a part's kill told apart by the kernel log line before any guess;
   - the builder killed at its cap: no server alert;
   - another program's capped container, or a systemd `MemoryMax` service, killed at its cap, with and without the kernel log: no server alert while the server has memory;
   - a part with no kernel line, decided by whether the server was near full in that sample;
   - `EPIPE` from the kernel log;
   - both alerts firing, clearing and staying quiet during a deploy;
   - Crashing taking precedence.
