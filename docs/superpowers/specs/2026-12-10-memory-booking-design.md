# Servers book memory by what parts really use (#1619)

Status: written 2026-12-10, waiting for the owner's approval.

## Why

Stackstead decides whether an app fits on a server by adding up every part's memory **ceiling** (its limit), as if every part used its whole ceiling all the time. Docker sets nothing aside: a ceiling is only the most a part may take. So servers fill up on paper while their memory sits mostly unused.

The owner's cases, 2026-12-10:
- **biobele's ceilings add up to about 5 to 6.5 GB.** Its `worker-video` alone is 3 GB, held all the time though it films only now and then. On biokposerver (11.4 GB) that leaves room for one or two more apps.
- **TemeCMS's file sets aside 5.5 GB per site, or 3.2 GB with the measured limits.** A site really used about 0.5 GB idle, and about 1.45 GB at its heaviest measured moment (docs/measurements/2026-12-10-memory-teme-nextjs.md).
- **Six TemeCMS sites wouldn't fit the owner's 32 GB box** at today's limits.

What the owner wants, in their words: "if someone does not change the values, by the time they add one or two more apps everything is filled". It must work **without anyone tuning a value**.

## Goals

- A server's room is counted from what its parts really use, so it holds as many apps as its memory really allows.
- It's automatic: no setting, nothing to press.
- A new app is not blocked because it has no history yet.
- Each part keeps its ceiling, so one runaway part can't take the whole server.

## Non-goals

- **CPU is not booked.** It stays a ceiling per part. Running short of CPU slows things down; it doesn't kill them.
- **No scaling.** No copies are added and no servers are bought. This is about counting, not capacity.
- **Running apps are never touched.** The booking only changes decisions to add, move or preview an app. It never stops, moves or shrinks one that runs.

## Anti-goals

- **A server must never quietly run out.** If real use gets close to full, the owner hears about it.
- **No percentage to guess.** An "overcommit to 200%" setting was rejected (see Approaches).
- **A part's ceiling is never lowered by Stackstead.** Ceilings are the app's choice.

## How it works today

- `internal/apps/fit.go` `Fits`, used by Add app's "Where it runs", sums every running, not-paused part's `live_settings.memoryBytes` on each server. A part with no limit counts as 256 MB (`unlimitedMB`). An app fits when its parts' ceilings fit in what's left.
- Moves (`internal/movecheck/check.go`, `room`, `unlimitedBytes`) count the same way, but read `coalesce(live_settings, settings)`, so a part not yet deployed counts too.
- Preview copies count memory in `internal/previews/make.go` `serverRoom`: live parts plus preview parts not yet started, each capped at `deploys.PreviewMemoryBytes`. (`internal/previews/sync.go` `room` counts previews, not memory, and is unchanged.)
- Per-copy memory peaks are kept separately in `copy_memory` (`internal/metrics/rollup.go`): minute rows 48 hours, hourly rows 35 days.
- Each server's helper samples every container's memory every few seconds (`container_samples.mem_bytes`). The control server keeps **minute peaks for 7 days** and **hourly peaks for 30 days** (`internal/metrics/rollup.go`, `metric_rollups`, kind `container`, name `mem`, subject the service id, copies on every server summed). The Metrics charts read these.

## Approaches considered

1. **Book each part's busiest moment of the last 7 days, plus 25%.** *(Chosen by the owner, 2026-12-10.)* Safe: every part keeps room for its own real worst moment, and grows its booking as the app grows. Automatic.
2. **Book typical use, betting parts don't peak together.** More apps fit, but several sites busy at once can run a server out of memory, and the system then kills processes. Too risky for a business.
3. **Keep booking ceilings, with a per-server "fill to N%" setting.** Simple, but blind to which parts need room, and anyone who never sets it keeps today's problem.

Kubernetes works like the chosen way: a part has a *request* (what the server books) and a *limit* (its ceiling), and its vertical autoscaler suggests requests from measured use.

## The design

### What a running part books

One function decides it, used by Add app, moves and previews alike. It goes in a small package of its own, for example `internal/booking`, replacing the three separate sums.

1. **A part with at least 24 hours of samples books** its highest minute peak of the last 7 days, times 1.25, rounded up to the next 64 MB.
   - It is never more than its ceiling. A part never booked above what it may use.
   - It is never less than 64 MB.
2. **A part with less than 24 hours of samples (new) books a starting estimate:**
   - **Its known kind:** Stackstead's measured figure for that kind of part, when it has one. A small table in code, from the measurements: StacksteadPress 1.1.2 (web, worker, MariaDB, Redis), docs/measurements/2026-12-10-memory-teme-nextjs.md (TemeCMS's parts, Next.js), PostgreSQL. The table says where each number came from.
   - **Otherwise half its ceiling**, at least 128 MB.
   - **A part with no ceiling:** 256 MB, as today.
3. **A stopped or paused part books nothing**, as today.
4. **Copies.** A part with several copies books for each copy on the server that runs it. The metric sums copies on every server, so divide by the number of copies running at that minute. The builder decides how, and how to treat a minute while copies were changing.
5. **Recalculated every hour**, and at each decision. A booking only goes up or down; it never touches a running part.

### What a server can take

- **A margin stays unbooked** for the system, the helper and builds (builds run on the same server): 1 GB or 10% of the server's memory, whichever is larger.
- **An app fits** when its parts' bookings fit in the server's memory, less the margin, less what's already booked.
- **A single part's ceiling must still fit in the server's memory less the margin.** Otherwise it could never reach its ceiling there. Today's check of "the app's parts' ceilings fit at all" stays, against the server's total.

### What people see

- **Add app's parts:** the Memory picker still sets the **ceiling**. Under it: "Books about 300 MB: Stackstead's measured figure for a WordPress site", or "half its ceiling, until it has run a day".
- **Add app's Summary:**
  ```
  Memory     1.5 GB ceilings · books about 700 MB
  Server     biokposerver · 7.2 GB left after
  ```
- **A part's Parts & resources:** "Books 420 MB: its busiest moment this week, 336 MB, plus 25%."
- **A server's page:** "Booked 6.1 of 11.4 GB · in use 3.8 GB", with the margin shown as "kept free for the system and builds".
- **Words** follow AGENTS.md's message style: no jargon such as "request" or "overcommit".

### Safety

- **Ceilings stay:** a part that passes its own is stopped by Docker, not the server.
- **The out-of-memory alert stays as it is** (`internal/alerts/rules_oom.go`): it says when a part was killed for memory.
- **A server running short:** if a server's real memory use stays above 90% of its total for 10 minutes, an alert says so, names the parts using the most, and says what to do (move an app, or give the server more memory). The builder checks whether an alert of this kind exists, and adds or adjusts it.
- **The booking never makes a decision on stale data:**
  - a part whose samples stopped (its server offline) keeps its last booking;
  - a server offline is handled as today (#1617).

## What this means for people and agents who write apps for Stackstead

The docs page *Make your app ready* gets a section saying this:

- **Set honest ceilings:** the most a part may ever need, such as a video render. Don't shrink them to "fit", and don't inflate them "to be safe". A ceiling no longer fills the server on paper.
- **Shared memory counts inside the ceiling.** Keep it small: Chrome needs 256 MB or less headless, or none with `--disable-dev-shm-usage` (#1719).
- **Heavy work that's rare belongs in its own part,** such as a video worker, so its ceiling doesn't bloat the parts that run all the time.
- **Stackstead learns the rest:** after a day, each part books what it really uses.

## Out of scope (separate issues)

- Starting a heavy worker only while it has work (on-demand parts): later.
- #1719 (shared memory warning in Add app), #1720 (the picker's 2 GB top size).
- Booking CPU.

## Outside assumptions (owner's rule)

- **Docker reserves nothing for a limit.** True: a limit is a ceiling, enforced by the kernel's cgroup.
- **The helper's samples reflect real use.** They are read from the container's cgroup. A spike shorter than the sampling interval can be missed. The 25% headroom and the ceiling cover it, and the OOM alert reports a miss.
- **If total use passes the server's memory, the kernel kills a process.** True on Linux without swap. That's why the margin and the "server running short" alert exist.
- **Metric history lasts 7 days at minute resolution.** True today (`MinuteRetention`). If it's ever shortened, the booking must use the hourly peaks (30 days) instead.

## Tests the builder must include

- A part with 7 days of samples books its peak × 1.25, rounded to 64 MB, capped at its ceiling.
- A new part books its kind's figure, else half its ceiling (at least 128 MB). After 24 hours of samples it books from them.
- A paused part books nothing. A part with no ceiling books 256 MB without history.
- A part with two copies books for one copy on the server.
- Add app, moves and previews all agree, through the one function.
- The margin is kept: an app that would use the last of it doesn't fit.
- A part whose ceiling exceeds the server's memory less the margin never fits there, whatever it books.
- biobele's and TemeCMS's measured numbers as fixtures: with real history, both fit together on an 11.4 GB server.
- The "server running short" alert fires at 90% for 10 minutes and clears below it.

## Calls made after the builder check (mine, for the owner to check)

1. **One ceiling rule:** a part counts by `coalesce(live_settings, settings)`, as moves do today. A part added or queued but not yet running books on its server, so two apps added back to back can never both take the last room.
2. **Previews** book through the same function. With no history, a preview part books half its preview ceiling (at least 128 MB), then its own use after 24 hours.
3. **Copies** read per-copy hourly peaks from `copy_memory` (35 days), not the summed `metric_rollups` row divided by copies.
4. **The "server running short" alert is a new kind** beside `KindServerOOM` (which fires on kills, not on use), severity warning. It names the three parts using the most memory and links to the move check.
5. **Bookings are stored** (a column or small table per service), recalculated hourly; a decision reads the stored value and computes on the spot only for a part with none yet.
6. **No reset on a ceiling or image change:** the peak stays, capped at the new ceiling. A release that needs much more memory shows within a day; the ceiling and the OOM alert cover that day.
7. **Databases use the same rule.** A database that fills its ceiling with cache really does use it, so it books near its ceiling. That is honest, not a bug.

## Left to the builder

- Where the starting-estimate table lives, and how a part's kind is recognised (image name, Compose service name, the stack's own label).
- How copies are counted at a minute when their number changed.
- The exact wording, following AGENTS.md.
