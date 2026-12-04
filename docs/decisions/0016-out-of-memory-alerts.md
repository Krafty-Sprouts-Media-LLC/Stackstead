# 0016: Alerts on out-of-memory kills (#306)

Date: 2026-12-04. Status: proposed. This is the design only. It is built in this PR after review.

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

**For each copy**, the helper finds the copy's cgroup once, from `/proc/<pid>/cgroup` of the copy's main process (Docker's `State.Pid`). It keeps that path until the copy changes, so the same code works for both the systemd and the cgroupfs driver. With every sample (each 15 s) it reads `memory.events` and sends the rise in `oom_kill` since the last sample.

- On cgroup v1 the same counter is in `memory.oom_control` (`oom_kill`), read the same way.
- A counter that went down means the cgroup was made again (Docker restarted the copy). The new value counts as the rise.

**For the whole server**, the helper reads `/proc/vmstat`'s `oom_kill` with every sample. It also reads the new `oom-kill:` lines in the kernel log since the last sample:

- It opens `/dev/kmsg` once and seeks to its end, so old lines are not read again.
- From each line it keeps the process name and whose it was: a copy, found by matching `task_memcg` to a copy's cgroup, or outside the apps.
- It never keeps the rest of the line.

What the helper sends with each sample is a list of kills, one entry for each part, plus one for "outside the apps":

```
OOMKill{ServiceID (empty: outside the apps), Process, Kills, AtLimit bool}
```

- **AtLimit** is true when the part's own `oom` counter rose too, or the log line says `CONSTRAINT_MEMCG`. That means the part hit its own limit.
- **Otherwise** the whole server ran out of memory.

**Storage.** The control server stores each entry as a row in a new `oom_kills` table: server, part (or null), when, process, count, at limit. The table needs migration 00120. Rows exist only when something was killed, which is rare, and they are kept 30 days like `service_deaths` (`HourRetention`).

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
- **A copy that died of memory** still raises Crashing, as today. While Crashing is open for that part, the oom-kill alert stays quiet, so the same kill is not told twice.

**`server-oom`, on the server.** Severity: Outage.

- **Fires** when the whole server ran out of memory in the last 5 minutes. That covers any kill not at a part's own limit, plus any rise in `/proc/vmstat` that the parts' own kills do not explain.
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
  - **A copy removed within the same 15 s as its kill:** its cgroup is gone before the next read.
    - Docker's `oom` event for that copy, which the helper already follows, is then counted as at least one kill.
    - The server's `/proc/vmstat` count still includes the kill, so the server alert sees it.
  - **The helper restarting:** each source's first reading after a start is only a baseline, so kills while the helper was down are not counted. The server count is missed too. A copy that died of memory meanwhile is still marked by Docker's `die` event, as today.
  - **The kernel log ring overflowing:** lines are lost, and so are names, but the counts come from the counters, not the log.
  - **The control server down:** samples wait in the helper's buffer, as today, and the alert is raised when they arrive.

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
   - a copy gone before the read;
   - both alerts firing, clearing and staying quiet during a deploy;
   - Crashing taking precedence.
