# Phase 8, the rest: restore tests, logs across parts and apps, metrics compare and your own limits

Status: approved by the owner, 2026-11-24.
Drawing: `redesign/compare-phase8-v1.html` (owner's verdict 2026-11-24: "proposed", the extras included). Base drawing: `redesign/v6`.
Parent spec: `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md`, section 5.8 (restore drills) and phase 8 in section 11.

## 1. Why

Phase 8 is "observe complete". Routing (who hears which alert) and the cause on every alert are built. What is left from the parent spec is: restore drills, a log explorer, a metrics explorer and baseline alert rules.

The owner's direction since v6 is "less on screen": no new pages where an existing place can carry it. So the explorers are not pages. Their useful parts go into places the owner already uses: an app's Logs tab, an app's Metrics tab, and Find anything (Ctrl K). Restore tests are already drawn in v6 and only need building.

- **Restore tests** answer "will my backups actually restore?". A backup never tested is a hope (v6's own words).
- **Logs across parts and apps** answer "where is this error coming from, and when did it start?" without opening each part.
- **Metrics compare** answers "is this normal?" by showing yesterday under today.
- **Your own limit** turns "that spike worries me" into an alert, in one click, with numbers the person can see and change.

## 2. Goals, non-goals, anti-goals

Goals:
- Restore tests run by themselves, as v6 draws them, and a failure reaches people through routing.
- An app's Logs tab, on "Every part", searches every part on every server the app runs on, and shows when matches happened and which part they came from.
- Find anything can search the logs of every app the person may read.
- An app's Metrics tab can show yesterday's line under today's.
- A person can set their own limit on an app's measure, starting from a suggestion on a spike.

Non-goals (now):
- Baseline rules that learn what is normal (option B). Later, if limits are not enough.
- Saved searches, a separate log or metrics page, comparing two apps on one chart.
- Limits on servers or the control server. Apps only.

Anti-goals (a failure even if it works):
- A new page, or a screen fuller than the drawing. Every addition is the dashed-box content of `compare-phase8-v1.html`, nothing more.
- A restore test that touches live data, a live address, or slows a live app noticeably.
- Logs leaking to someone who may not read them (viewers cannot read logs today; that stays true across apps).
- A limit alert nobody can explain. The alert says the number the person set and the value seen.
- A suggestion box on every chart. It appears only on a real spike.

## 3. Approaches considered

- **Explorer pages** (the parent spec's Observe section: metrics explorer, log explorer with facets and saved searches). Rejected: the v6 drawing has none, and the owner wants less on screen.
- **Only what v6 draws** (restore tests, and Every part search). Recommended first by the local session. Not chosen: the owner saw both side by side and chose the proposed version.
- **The proposed version** (chosen): v6, plus the four dashed-box additions in `compare-phase8-v1.html`.

For "Suggest an alert":
- **A. Your own limit, filled in from the spike** (chosen by the owner, 2026-11-24).
- B. Stackstead learns what is normal for each hour and weekday. Not now: needs a week of history, can be noisy, and harder to explain when it fires.

## 4. Restore tests

As drawn in v6: Settings, Backups has **Test a restore**: Every week (default), Every month, Never. Its tip: "Restores the newest backup into a throwaway copy and checks it opens. A backup never tested is a hope." The Backups page shows the last result as a box: "Restore test passed, 3 days ago. Telema's PostgreSQL was restored into a throwaway copy, opened, and its 4 tables counted. Next in 4 days." Today the setting is greyed, marked Coming soon (issue 248); this makes it real.

What a test is:
- It is a **test mode of the existing restore** (`internal/backups/restore.go`), recorded in the same table and marked as a test: one part at a time, a hidden copy on a network of its own, **no temporary address**, never the live addresses, never applied, and removed as soon as it is checked (not after 24 hours). Tests do not appear among the person's own restores; they show on the Backups page as restore tests. (My call.)
- It restores the **newest successful backup** of a part.
- **Checks**, by kind:
  - PostgreSQL: it starts, accepts a connection, and its tables are counted.
  - Redis: it starts and answers, and its key count is read.
  - volumes: the restore finishes and the files are counted.
- **What it is compared with:** from now on each backup run records what it saved (PostgreSQL tables, Redis keys, volume files), a helper change and a migration. A test fails when the copy does not start or open, or has none where its backup recorded some. A backup made before this records nothing; its test only checks that the copy starts and opens. Live data is never read for a test. (My call.)
- It records pass or fail with what it found, in Activity on the app, and on the Backups page. The copy is removed right after, pass or fail.

When and what:
- The workspace's setting decides how often (week or month). Each run tests **every backed-up database, Redis and volume** in the workspace, one at a time, smallest first. (My call: v6's "Next in 4 days" and the parent spec's "rotate" both fit; testing all of them weekly is simpler to explain and complete. A builder may spread them across the week if one night is too long.)
- A part whose newest backup is over 20 GB is tested monthly even when the setting says weekly (parent spec).
- Runs start two hours after the latest daily backup policy's time in the workspace; when every policy is hourly or there is none daily, at 04:00. In the workspace's time zone (`workspaces.time_zone`, added by routing). No new setting. (My call: there is no maintenance window or single backup time in Stackstead; after the backups is quiet and the backup is fresh.) "Next in 4 days" is worked out from this.
- Where: on the part's own server. (My call: Stackstead has no builds role for servers, and a backup kept on the server's own disk exists only there.) Hard CPU and memory caps on the copy. Free disk is checked first: the restored size plus 20%. Without room the test is **skipped, not forced**, and says so (an advisory alert: "Restore test for Telema's PostgreSQL skipped: apps-01 needs 6 GB free, has 4 GB. Free space on apps-01.").

Alerts (through routing):
- **A failed restore test** is data at risk: it wakes (`LevelOf` treats it as data at risk). Its cause line says what failed ("restored, but 0 tables; the live database has 4").
- **A skipped test** is Just keep it (an advisory).
- **No test passed in 35 days** for a backed-up part, while tests are on: Tell me today.

Who: owners and admins change the setting. A test needs no person; it runs as Stackstead, and Activity says so.

## 5. Logs

### 5.1 An app's Logs tab

As v6 draws it: the part switch (Every part, then each part), All / Warnings / Errors, "Find in the logs", Pause/Follow, the dark log box with Explain on warnings and errors.

What changes:
- **Every part** searches every part of the app, on every server they run on, at once, and merges the lines by time. Today search ("Search kept output") runs one part at a time.
- The search keeps its existing range choices (the last hour, 6 hours, day, 7 days, 14 days; the last hour by default) and takes `from`/`to` in its address, which Find anything's Open uses. No new control: the range picker is already in the live app's search.
- **Added** (dashed box in the drawing), above the log box when a search or a level is chosen, or always on Every part:
  - **Matches over time**: about 30 bars across the chosen range, red where most matches are errors. Hover shows the count and time. Clicking a bar narrows to it. The live app's search already draws errors per time over the last day for one part (`logCountsQuery`); this extends it to every part, to the chosen range, and to matches of the search, not only errors.
  - **Counts per part**: "12 errors in Worker", "3 warnings in Redis", "0 in Web". Clicking one chooses that part and level.
- Live mode (following new lines) is unchanged. The chart and counts are for kept output.

### 5.2 Find anything

**Added**: a **Logs** group, shown once the person has typed at least 3 characters:
- First row: **Search logs in every app for "timeout"**, "Last 24 hours". Choosing it runs the search; the palette stays open and fills the rows below.
- Then one row per app and part with matches, counted over the last 24 hours: "Telema, Worker: 14 lines", with when the newest was ("newest 3 minutes ago"), **Open**. Open goes to that app's Logs tab, that part, with the search filled in and the time of the newest match.
- Typing does not run a search on every key. Only choosing the first row does.
- Only apps whose logs the person may read are searched (viewers cannot). Every line is masked as today.
- A server that is not connected is named in a row ("apps-02 is not connected; its apps were not searched").

## 6. Metrics

### 6.1 Against yesterday

**Added**: beside the range (Live, 24 hours, 7 days), a switch **Just today / Against yesterday**. On "Against yesterday" every chart on the tab gets a dashed line: the same measure one day earlier (on 7 days: one week earlier, and the switch reads "Against the week before"). A legend under each chart says which line is which. Off on Live.

### 6.2 Suggest an alert, and your own limits

A **spike** is a point at least twice the median of the chosen range, and at least the measure's floor (20 requests a minute, 500 ms, 50% CPU, 80% of a memory limit), so a quiet app does not trigger it. When the visible range has one, a box appears under that chart (dashed in the drawing):

"**Requests more than doubled at 11:00**, to 850 a minute, then went back." **Suggest an alert**

Suggest an alert opens the side panel with a limit already filled in:
- **Tell me when** [Telema's requests a minute] goes [above] [400] for [5] minutes.
- The value: half-way between the median and the spike, rounded. The measure: the chart's. Above or below: above for a spike.
- **How loud**: Tell me today (default), or Wake me. Uses routing's levels.
- Save creates it; Cancel leaves nothing.

Limits live in the app's **Settings, Notifications**, as lines under "Where its outages go now": one line per limit ("Requests above 400 a minute for 5 minutes, Tell me today"), with Change and Remove, and **Add a limit** to make one without a spike.

Which copy: a limit belongs to the copy (environment) the Metrics tab showed when it was made, production by default, and its line and alert name that copy when it is not production. Requests and errors are added up over the app's web parts on that copy; response time is the busiest web part's. (My call.)

Measures a limit can use: requests a minute, response time (half answer within, ms), errors (% of requests), CPU (% of the part's share), memory (% of the part's limit). Per app for requests, response time and errors; per part for CPU and memory.

The alert: "Telema's requests went above 400 a minute (850 for 6 minutes)". It clears when the value is back under the limit for 5 minutes. Its cause line says the limit and who set it. It follows routing (its level, quiet hours, the app's "matters less" and quiet copies) and the cause line rules.

Who: developers and up may add, change and remove limits on apps they can see. Each change is an action, in Activity.

## 7. Constraints

- Every change of state goes through an action (Activity), as today.
- Helpers keep doing the work on servers: restore tests and log searches are helper jobs. The control server only asks and merges.
- Log searches across servers run in parallel, each with the current per-search timeout; one slow server does not hold the others, and is named when it gives nothing.
- Restore test copies never get a public address and never reach live parts.
- The settings engine (`Line`, `SettingsPane`) for every new setting line. No redirects. Pages in `web/src/routes/<area>/`.
- Tests: Go unit and integration tests as today, vitest for the web. CI runs them.

## 8. Decided by the owner

- 2026-11-24: build the proposed version, with the extras (`compare-phase8-v1.html`).
- 2026-11-24: "Suggest an alert" makes your own limit, filled in from the spike (option A).
- Earlier: less on screen; no new pages for this; v6 is the drawing.

## 9. Settled after the builder check (2026-11-24)

A reviewer read this as a builder would and asked six questions; each was settled from the code or as the local session's call, and is written into the sections above: when tests run (4), where (4, no builds role exists), what a test compares with (4), test mode of the restore without an address (4), which copy a limit watches (6.2), and log ranges (5.1, 5.2). MySQL/MariaDB was dropped: Stackstead runs PostgreSQL and Redis only.

## 10. Left to the builder

- How the helper computes bucket counts and per-part counts (in the same search job, or a second job).
- The exact bucket sizes for other ranges, as long as there are about 30 bars.
- Storage for limits and restore test results, and their migrations.
- How the palette's search is cancelled when the palette closes.
- How limits are evaluated (the existing 30-second rules tick is the natural place).
- Whether one week's tests run in one night or are spread across the week, if one night is too long (say why in the report).
