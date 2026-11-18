# Phase 5 design: Basic observe

Status: draft for the owner's approval (2026-11-18). It builds on the platform design (`2026-11-05-stackstead-platform-design.md`, "the spec": sections 5.6 metrics and logs, 5.9 alerts, 11 item 5) and the Phase 4 design (`2026-11-17-phase-4-backups-design.md`). Where this document is different, it says so, and this document wins. What the reference platforms do is in `docs/notes/phase-5-references.md`. The screens are drawn in `redesign/v3/` (alerts.html, alerts-history.html, alert-states.html, bell.html, service-metrics.html, service-logs.html, uptime.html, uptime-check.html, uptime-states.html, metrics.html for the server charts). Anything drawn there that this document does not build is parked in an issue (section 13).

Decisions are marked **owner** (the owner chose it) or **my call** (the owner can overturn it while reading).

## 1. Intent

Phase 5 makes sure the owner hears about a broken app before a visitor does, and can then see why.

**The problem, in the owner's words:** today they find out an app is broken "when I visit the site". What they want is "an alert". Breakage takes every form: the site does not load, it loads with errors on some pages or forms, or it is very slow (**owner**: "all of the above"). Some of their apps are not websites at all: Bingegy, Telema and biobele run background workers; DokployPress runs WordPress's scheduled events from a `wp-cron` container; queue systems carry repeating jobs.

**Why now:** Phase 6 moves the owner's services off Dokploy. Once they run here, nothing tells the owner when one breaks unless this phase exists.

**Order of importance (**owner** agreed):** the alert that reaches the owner first; then the logs and charts that explain it.

**Success** is the acceptance run in section 12: a site taken down, made to fail, made slow, a worker crashing, a job that stops checking in, a full disk: each brings one email and one Telegram message within minutes, written as what happened / does it matter / what to do, with a link to the logs from that moment; and one more message when it recovers, saying how long it lasted.

## 2. Goals, non-goals, anti-goals

**Goals:**
- Alerts for the core problems (section 7), fired by Stackstead's own fixed rules: no setup needed.
- Each alert sent once when it starts, at most once a day while it lasts, and once when it ends, through the email and Telegram channels Phase 4 built, and shown in a bell and on an Alerts page.
- Snooze an alert; mute a rule for one service.
- Uptime checks of every public address, from the control server.
- Check-ins for jobs and workers that run inside an app (**owner**: "proceed" with check-ins in this phase).
- Alerts for Stackstead's own scheduled services: a run failed, a run missed.
- Charts for each service: CPU and memory, and from the web proxy: requests, errors and response times.
- Server charts that keep the peak, not only the average.
- Service logs kept 14 days on each server and searchable, with "the lines around this one".

**Non-goals (later, filed):**
- Changing the trigger points of rules, or a rules editor (**owner**: Stackstead chooses; Phase 8 adds rules that learn each site's normal).
- Sending some alerts to some channels (routing by severity), webhooks, Slack and the like (Phase 8 and v1.x).
- The metrics explorer and comparing services side by side (Phase 8).
- Searching logs of many services at once (the log explorer, Phase 8).
- Probes from other regions (the future hosted service).
- Memory and CPU alerts for servers; high-memory alerts for services (Phase 8, with baselines).

**Anti-goals:**
- **An alert on every sample.** Every rule needs the problem to last before it fires, and clears lower than it fires, so a value hovering on the line does not flap.
- **Silence that looks like health.** When the control server cannot see a server, its services show as unknown, not as up; an uptime check that cannot run says so.
- **Searching logs through a shell.** Search text never reaches a command line; it is matched in Go.
- **A heavy stack.** No new database programs on the control server.

## 3. Words on screen

- **Alert:** something wrong, open until it is fixed. It has a severity: **Outage** (visitors are affected now), **Action needed** (will become a problem), **Advisory** (worth knowing), as in spec 5.9.
- **Check:** an uptime check of one address.
- **Check-in:** a job's call to Stackstead saying "I ran".
- **Snooze:** quiet one alert for a while. **Mute:** turn one rule off for one service.

## 4. Charts (spec 5.6)

**Where the data lives (**owner**: option A): PostgreSQL**, as Phase 1 does, recorded in a new decision record `docs/decisions/0010-metrics-storage.md` (the spec requires one).

- **What is collected, every 15 seconds, by each helper:**
  - the server, as now: CPU, memory, disk, network, load;
  - each container: CPU (as % of its limit, or of the server when it has none), memory (and its limit), network in and out, disk read and write, restarts;
  - each site, from the web proxy (**owner**: option A): requests, responses by class (2xx, 3xx, 4xx, 5xx), and response time at the 50th and 95th percentile.
- **The web proxy's counters.** Caddy counts requests and response times per host when its metrics are switched on per host. The helper reads Caddy's admin metrics every 15 seconds and turns the counters into figures for that interval (my call: the counters, not the access log, which costs more disk and parsing for the same figures).
- **How it is kept (my call, from ServerOS):**
  - raw 15-second samples, 2 hours (for the live hour). Servers keep using the existing `server_metrics` table for this; its retention drops from 30 days to 2 hours once the roll-ups exist;
  - one row a minute with the **average and the peak**, 7 days;
  - one row an hour with the average and the peak, 30 days (the spec's default retention).
  - A chart asks for a range (1 h, 6 h, 24 h, 7 d, 30 d) and gets at most 120 points, from the finest table that covers it; a gap stays a gap.
  - **The history already kept is not lost** (my call): the migration rolls the existing 15-second server rows into minute and hour rows before the raw retention shortens, and server charts read the roll-ups from then on.
- **Server charts** gain the peak line (a short spike that crashed an app no longer vanishes).
- **When the control server is unreachable**, helpers keep their samples and send them later (Phase 1 already buffers server samples; container and site samples join that buffer).

## 5. Logs (spec 5.6)

**Kept on each server (**owner**: option A).**

- The helper writes each service's output (every container of it, stdout and stderr, with the time and the container's name) to a compressed file per service per day, under `/var/lib/stackstead/logs/<service id>/`, kept **14 days**.
- **A daily cap per service** (my call: 500 MB uncompressed). Past it, lines are dropped until midnight and one line says so, and the service's Logs section shows a notice.
- **Each line's level is guessed** (error, warning, info) from common forms (`ERROR`, `level=error`, `"level":"error"`, `Exception`, `panic:` and the like). The helper counts errors and warnings per minute per service and sends the counts with its samples: they draw a small histogram above the logs, and an alert can quote them.
- **Search** goes to the service's server as a helper job: a time range (required), text (plain words, matched case-insensitively in Go), a level, and a cursor to page back or forward. The helper scans the day files in that range and returns at most 500 lines a page.
- **"Around this line"** returns 50 lines before and after one line.
- **Live tail stays** as it is, and joins the same view.
- **Nothing is lost when a container is replaced or crashes:** its output is already in the service's files. A "deploy failed" or "service down" alert links to the service's logs at the moment it started.
- **Who:** developers and above, as now (viewers cannot read an app's output: it can hold personal data).

## 6. Uptime checks and check-ins

**Uptime checks (spec 5.6):**
- **Every public address gets a check, with no setup** (my call): each domain of every app, plus its temporary address when it has no domain. Checks come and go with the addresses.
- **From the control server, every 60 seconds** (my call), an HTTP request to `/` with a 10-second limit, redirects not followed.
- **Up** is any answer below 500. **Down** is no answer, a timeout, or a 5xx.
- **Down is confirmed** only after 2 failures in a row, the second a re-check 30 seconds after the first (from ServerOS).
- **On a check's page, an admin can set the path** (for example `/health`) and **one expected word** that must be in the page. That is the check's setup, not a trigger point.
- **Kept:** each result 7 days; one row a day (share up, slowest answer) 90 days, for the 90-day bars.
- **Certificates:** the certificate of each HTTPS address is read once a day; 14 days before it expires, an Advisory (Caddy renews well before, so this means renewal is failing).
- If the control server itself cannot reach the internet, checks report "could not check", and no Down alert is sent.

**Check-ins (owner: in this phase):**
- An admin makes a check-in on a service: a name ("nightly import"), an expected rhythm (every N minutes, or a daily time with a time zone), and a grace time (default: 10% of the rhythm, at least 5 minutes).
- Stackstead shows a URL with a secret token: `https://<control>/c/<token>`. A job calls it when it finishes (`curl -fsS <url>`); calling `<url>/fail` reports a failure.
- **Missed:** no call within rhythm plus grace. **Failed:** a `/fail` call. Both alert; the next good call resolves.
- Missed check-ins while the control server itself was down count as one, not one per rhythm.
- The token is shown again on the check-in's page (it is a URL secret, not a password); it can be renewed.

**Stackstead's own scheduled services** (Phase 2): a run that fails, or a run that does not happen within its schedule plus 10 minutes, alerts, with no setup.

## 7. Alerts

**Fixed rules (owner: Stackstead chooses them; my call on the numbers, from the references):**

| Rule | Fires when | Clears when | Severity |
|---|---|---|---|
| Site down | 2 failed checks in a row | 1 good check | Outage |
| Errors | over 5% of a site's requests are 5xx for 5 minutes, with at least 20 requests | under 2% for 5 minutes | Outage |
| Slow | half its requests take over 3 s for 10 minutes, with at least 20 requests | under 1.5 s for 10 minutes | Action needed |
| Crashing | a service's copies died 3 times in 15 minutes | 15 minutes without a death | Outage |
| Stopped | a service that should run has no running copy for 3 minutes, outside a deploy | it runs | Outage |
| Server not reporting | no report for 5 minutes | it reports | Outage |
| Disk filling | a server's disk over 85% | under 80% | Action needed |
| Disk nearly full | over 95% | under 90% | Outage |
| Deploy failed | a deployment fails | the next one succeeds | Action needed |
| Scheduled run failed or missed | as section 6 | the next run succeeds | Action needed |
| Check-in missed or failed | as section 6 | the next good call | Action needed |
| Certificate expiring | under 14 days | renewed | Advisory |
| Backups | failing, late, in one place only, storage nearly full (Phase 4) | as Phase 4 | Action needed |

**Deaths and Stopped (my call).** The helper restarts a dead copy within about 10 seconds, so a copy that dies is noticed as a **death**, not as a stop: the helper reports each copy that exited (Docker restarting it, or the helper replacing it) as an event with its exit code, and "Crashing" counts deaths per service, not Docker's restart count per container (which starts again at zero with each replacement). "Stopped" is what remains: the helper cannot get any copy running (a bad image, a port taken, Docker down).

**When the control server is the one cut off (my call).** The control server checks its own reach to the internet every minute (two well-known addresses). While it can't reach them, and also whenever more than half of a workspace's servers stop reporting in the same minute, **Site down, Server not reporting, Stopped and Crashing wait**: services show as unknown, not as up or down. If the cut lasts over 10 minutes, the installation's channels get one "Stackstead's control server lost its connection" message when it can send again. Helpers keep their samples and send them later, so charts have no gap.

**How an alert lives (from ServerOS and Coolify):**
- An alert is one row per rule and subject (a service, a server, a check). It **opens** once, is **reminded** at most once a day while open, and **resolves** with how long it lasted ("shop-web is back after 12 minutes down").
- **Every alert stores** what happened, does it matter, what to do, a technical line, and a link (spec 5.9): one template for email, Telegram, the bell and the Alerts page.
- **Sent through the Phase 4 outbox, which keeps its retries** (my call). A sender **takes a lease** on a row before sending, so two senders never send the same message; a row is marked sent only after its channel took it, as now. Each row can name its alert: at send time, an "it started" message for an alert that has already resolved is dropped, and so is its recovery message.
- **Snooze** (developers and above): 1 hour, 1 day, or until it resolves; the alert stays visible, only its messages stop.
- **Mute** (admins): one rule off for one service or server, until turned back on. A muted rule still shows its state, greyed, on the service.
- During a deploy, a service's Stopped, Crashing and Errors rules wait until the deploy ends (my call: a deploy restarts things on purpose).
- **Phase 4's backup messages move onto this engine** (same rules and wording), so the bell and Alerts page show them too. #272 closes with this.
- All alerts go to all of the workspace's channels that are on (routing is Phase 8). Problems with the control server itself go to the installation's channels.

## 8. Screens

From the drawings in `redesign/v3/`, showing only what exists:
- **Alerts** in the platform menu (Monitoring): open alerts, newest Outage first, each with its three fields, Snooze, and a link; **History** (resolved alerts, 90 days). alerts.html, alerts-history.html, alert-states.html.
- **The bell** in the frame: the open count and the latest few. bell.html.
- **Uptime** in the platform menu: every check with its 90-day bars and state; a check's page (results, incidents, path and word for admins); **Check-ins** with their URLs. uptime.html, uptime-check.html, uptime-states.html.
- **Service, Metrics** (new section): CPU, memory, requests, errors, response time, restarts, with the range picker. service-metrics.html.
- **Service, Logs** (the existing section, extended): time range, search, level filter, the histogram, "around this line", live tail. service-logs.html.
- **Server overview:** charts with the peak line.
- **Home:** open alerts join "needs attention".
- Drawn but not built now: the alert rules editor, channel routing, the metrics explorer and compare, the logs explorer (alert-rules.html, alert-channels.html routing parts, metrics-compare.html, logs.html): each parked (section 13).

**Who can do what:** everyone sees alerts, uptime and charts; developers and above read logs and snooze; admins mute rules, edit a check's path and word, and make check-ins.

## 9. Data (new tables; migrations from 00024)

`container_samples` (raw), `metric_minutes` and `metric_hours` (server, container and site rows, average and peak), `log_counts` (per service per minute), `uptime_checks`, `uptime_results`, `uptime_days`, `checkins`, `checkin_events`, `alerts`, `alert_mutes`. The Phase 4 `notification_state` table gives way to `alerts`. Exact columns are the builder's.

## 10. Helper jobs and messages

New: a log search job and an "around" job (answering with lines); site and container figures in the helper's 15-second report; error and warning counts per minute in the same report; an event for each copy that died (service, exit code, time), kept in the helper's buffer like samples. The helper reads Caddy's metrics from its admin endpoint on the server itself.

## 11. Limits that keep it light

- A chart answers from at most 120 rows.
- The control server probes at most 500 addresses a minute (more is a hosted-service problem).
- Log search reads at most 14 day files and returns at most 500 lines a page; it stops after 10 seconds and says how far it got.

## 12. Acceptance run

On the test server (or a local one), with an app with a domain, a worker, a scheduled service and a check-in:
1. Stop Docker on the app's server (the helper keeps reporting, but no copy can run): within 3 minutes, one "Stopped" message (email and Telegram) and the bell shows it; start Docker: one "back after N minutes" message.
2. Make the app answer 500 for 6 minutes: one "Errors" message; fix it: one recovery.
3. Make it answer in 4 seconds for 11 minutes: one "Slow" message.
4. Make the worker exit at once, so it keeps being restarted: one "Crashing" message, even though each restart is a fresh copy.
5. Let a check-in go uncalled past its grace: one "missed" message; call it: recovery.
6. Make the scheduled service exit 1: one "run failed" message.
7. Fill the server's disk past 85%: one "Disk filling" message, and none more the same day.
8. Snooze an open alert for 1 hour: no reminder; mute "Slow" for the app, make it slow: no message.
9. Open the app's Logs at the moment of the error: the lines are there, searchable by a word, with "around this line"; restart the helper: still there.
10. The app's Metrics show requests, errors and response times for the last hour and the last day; the server chart shows the disk peak.
11. Take the control server's internet away for 5 minutes: no "Site down", "Server not reporting", "Stopped" or "Crashing" alerts; charts have no gap afterwards. Take it away for 12 minutes: one "lost its connection" message to the installation's channels afterwards.

## 13. Parked (issues to file with the plan)

The rules editor and trigger points that learn each site's normal; routing by severity and webhooks; the metrics explorer and compare; the logs explorer across services; probes from other servers or regions; memory and CPU alerts; acknowledging alerts (resolve by hand); maintenance windows that quiet alerts.
