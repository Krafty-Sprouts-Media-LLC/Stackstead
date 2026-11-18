# Phase 5 (basic observe): rulings, review fixes and deferred findings

The decisions made while building Phase 5 where the plan and the design were silent or in conflict, the final review's fixes, and what was left for later. Plan: `docs/superpowers/plans/2026-11-18-phase-5-basic-observe.md`. Design: `docs/superpowers/specs/2026-11-18-phase-5-basic-observe-design.md`.

## Rulings

Each says what was decided, why, and what it costs if wrong.

- T1 -> T6, T8: metrics.Points / metric_rollups. T1 says site roll-ups use subject = host; T6 and T8 want per-service request series. Ruling: kind "site" roll-ups use subject = service id (hosts of one service summed; p50/p95 request-weighted average); site_samples keeps host: rules and charts are per service, uptime is per address and separate; cost if wrong: a per-host chart later needs its own roll-up.
- Task 1: Ruling: #165 asked for a measured 30-day query; decision 0010 chooses roll-ups but no timing was measured, so #165 stays open with a comment: cost if wrong: a slow chart found later.
- Task 2: Ruling: CPU per service is a share of the whole server (100 = every core), not of a copy's limit: it lines up with the server chart and needs no limit lookup; cost if wrong: a limited app reads low; switchable in Stats.
- Task 2: Ruling: stats type lives in proto (ContainerStats) with an alias in agent: agent imports docker, so docker cannot import agent; cost if wrong: none.
- Task 3: Ruling: requests are counted from the request-duration histogram on the reverse_proxy and static_response handlers only: Caddy counts a request once per handler in the chain (seen in real 2.11.7 output), so counting all would double every request; requests_total is not used; cost if wrong: a request refused by basic auth is not counted.
- Task 3: Ruling: the first read after the helper starts only sets the baseline; a host first seen later counts from zero: cost if wrong: one interval missing after a helper restart.
- Task 3: Ruling: proto.Route gains ServiceID (set in domains.Routes) so the helper can map hosts to services: the plan's SiteReader needed a host map and routes had no service; cost if wrong: none.
- Task 3: Ruling: per-host metrics key verified with caddy:2.11.7 `caddy adapt` = apps.http.metrics.per_host; the Linux-only real-Caddy load test was not run on Windows.
- Task 4: Ruling: logs live under /var/lib/stackstead/logs (Reconciler.LogRoot overrides, as SnapshotRoot does), not under the helper's state dir /var/lib/stackstead-agent: the spec names /var/lib/stackstead/logs; cost if wrong: none.
- Task 4: Ruling: lines are buffered and each Flush appends one complete gzip member, so readers never meet a half-written member; the day's byte count and each copy's newest kept line are noted beside the files (<day>.size, last.json) so a restart keeps the cap and resumes without duplicates: cost if wrong: up to one second of output lost if the helper is killed.
- Task 4: Ruling: the cap counts the app's output bytes (line text), not the stored JSON: cost if wrong: files run a little over 500 MB uncompressed.
- Task 5: Ruling: results are newest first and the page has a Next cursor only (no Prev): searching gzip files backwards is not possible, so each page re-reads a day forward keeping the newest matches below the cursor; the dashboard keeps the cursors it has seen to go back: cost if wrong: a "newer" button needs the client to remember cursors.
- Task 5: Ruling: a search that runs out of time mid-day drops that day's matches and reports ReadUntil = the start of the next newer day (everything after it was searched): cost if wrong: a slow day shows fewer lines than it could.
- Task 5: Ruling: "around" reads only the line's own day, so a line near midnight shows fewer than 50 lines on one side: cost if wrong: minor.
- Task 5: Ruling: api.Deps gains LogJobs (an interface the deploy engine meets) so log search is testable without a helper; counts are developer-only like search: cost if wrong: none.
- Task 6: Ruling: 'has a site' means the service has a port (staged or live): routes exist only for services with a port; and the hidden-project test is another workspace's service (404), the scoping this API has; cost if wrong: none.
- Task 7: Ruling: the backups adapter lives in alerts (alerts.Backups), not notify: alerts imports notify, so notify cannot call the engine; Phase 4's backup notification tests moved to internal/alerts/backups_test.go; cost if wrong: none.
- Task 7: Ruling: added StorageHasRoom to backups.Notifier, called when a storage is under 90% after a run (hysteresis with the 95% warning): otherwise a nearly-full alert would stay open forever; cost if wrong: one more interface method.
- Task 7: Ruling: alert links are stored as dashboard paths and the address is put in front at message time: the address can change; cost if wrong: none.
- Task 7: Ruling: muting a rule resolves its open alert silently; a snoozed alert sends no recovery: cost if wrong: someone who snoozed is not told it came back.
- Task 7: Ruling: outbox rows get dropped_at (a message no longer worth saying) beside sent_at; Engine.Notice records an already-ended problem and sends one plain message (for the control server's lost connection in Task 8): cost if wrong: none.
- Task 7: Ruling: recovery words add "back after N" to Phase 4's "working again" messages: the alert engine's resolve says how long it lasted; cost if wrong: wording only.
- Task 8: Ruling: Errors and Slow read the raw site samples over their window (5 and 10 minutes) rather than minute roll-ups: raw is kept 2 hours, covers the window exactly, and has no roll-up lag; cost if wrong: none.
- Task 8: Ruling: "for 5 minutes" is read as "over the last 5 minutes" (the window's totals), not "every minute for 5 minutes": low-traffic minutes with no requests would never qualify otherwise; cost if wrong: an alert can open on a 2-minute burst that lifts the 5-minute share over 5%.
- Task 8: Ruling: the mass-silence hold applies only to workspaces with 3 or more servers: with one or two servers "more than half went silent" is always true and a lone server could never raise Server not reporting; cost if wrong: two servers dropping together because of the control server's network raise alerts (the internet probe still holds the common case).
- Task 8: Ruling: after a cut ends the gated rules wait 2 more minutes (ReconnectGrace) so helpers reconnect before Server not reporting is judged: Review Focus 1; cost if wrong: alerts 2 minutes later after a real cut.
- Task 8: Ruling: the internet probe dials 1.1.1.1:443 and 8.8.8.8:443; a control server with no internet at all keeps the gate shut, so it never raises Server not reporting, Stopped, Crashing or Site down: cost if wrong: an air-gapped install loses those four (none of the owner's setups are air-gapped).
- Task 8: Ruling: deploys gets a Watcher interface (Engine.Watch) that alerts.Rules implements, so deploys does not import alerts: cost if wrong: none.
- Task 8: Ruling: a service "should run" when its status is running, it has live settings, replicas > 0 and no schedule; Run missed counts from the last run, or the last successful deploy when it never ran, and reads the schedule in UTC: cost if wrong: a schedule meant in local time is judged an hour or more off.
- Task 9: Ruling: a check's state (next due, failures in a row) is kept in memory in the prober; after a control-server restart the count starts again: cost if wrong: one extra good-or-bad check before Site down after a restart.
- Task 9: Ruling: certificates are verified, not read with verification off (the security hook flagged InsecureSkipVerify); a broken or expired certificate fails the HTTPS check itself and raises Site down: cost if wrong: an expired certificate shows as Site down instead of Certificate ending.
- Task 9: Ruling: results for a closed gate are stored with up = null ("could not check") and leave the failure count alone: cost if wrong: none.
- Task 9 (after): Ruling: security review flagged SSRF in the prober; fixed with a dial-time public-address guard (notify.PublicIP), a blocked address recorded as 'could not check' with no alert: cost if wrong: apps on servers with private-network addresses get no uptime checks (TestPrivateAddressNotVisited).
- Task 10: Ruling: the check-in token is stored as it is and admins can see the URL again: the design says "The token is shown again on the check-in's page (it is a URL secret, not a password)", which wins over the plan's "token compared by hash, shown once"; cost if wrong: someone who reads the database can report runs for a check-in (it grants nothing else).
- Task 10: Ruling: missed and failed check-ins share one alert kind (checkin-missed) with different words: the plan lists one kind and the design one rule; cost if wrong: none.
- Task 10: Ruling: a daily check-in's call counts for a run if it comes no earlier than the grace before the run's time: cost if wrong: a job that calls very early is read as missed.
- Task 11: Ruling: installation alerts (no workspace: the platform backup, the lost connection) are not listed in a workspace's alerts; they go to the installation's channels: cost if wrong: an instance admin does not see them in the bell (they get the messages).
- Task 12: Ruling: Home keeps its Phase 1 to 4 items (server not reporting, disk, failed deploy, backups) but drops each one an open alert already says, and keeps "in one place only" from coverage (no alert raises it): the plan said backup items come from alerts only, which would lose "one place"; cost if wrong: none.
- Task 12: Ruling: the Uptime menu entry waits for Task 13 so the menu never links nowhere: cost if wrong: none.
- Task 13: Ruling: the add-a-check-in form does not ask which service the job belongs to (the API accepts one): fewer fields, and a check-in works the same without it; it only narrows who sees it; cost if wrong: a member limited to some projects sees every check-in.
- Task 14: Ruling: copies that stopped are listed under the charts rather than marked on the time line: the shared chart has no per-point markers; cost if wrong: the reader matches times by eye.
- Task 14: Ruling: the logs histogram always shows the last day (counts?range=24h), whatever range is searched; choosing a red bar searches that time for errors: cost if wrong: none.
- Final: Ruling: the rules' per-service queries each tick (finding 12) are not changed now: negligible at the owner's size (a few services); filed as #296; cost if wrong: database load at hundreds of services.
- Final: Ruling: schedules change from the server's time zone to UTC: the control server judges missed runs in UTC and most servers run UTC; the guide and the field help say UTC now; cost if wrong: a job on a server set to another zone runs at a different hour after the helper updates.
- Final: Ruling: lint found three problems in Task 14 code missed then (a clickable bar marked as an image, a missing key, a radiogroup div); fixed (buttons with aria-pressed in a fieldset): cost if wrong: none.
- Final: Ruling: test timing only: the GitHub settings test's first wait raised to 5 s (cold start under a full parallel run), and the check-in rate test uses a fixed clock; cost if wrong: none.

## Final review fixes

A fresh review of the whole change found one critical and eleven important problems. Each fix has a test that failed first.

- Site down during a cut that began between gate ticks (Critical): the prober asks Gate.Recheck before counting a failure; TestSiteDownNotRaisedWhenCutBeginsBetweenGateTicks RED→GREEN, suites green.
- every server "Not reporting" after a control-server restart: Rules.Started; silence judged from max(last report, start); TestServerSilentWaitsAfterRestart RED→GREEN.
- Errors and Crashing counting a deploy's own 502s and stopped copies after it ended: windows start at the last deploy's end; TestDeploysOwnErrorsAndDeathsDoNotCount RED→GREEN.
- the paused state not shown: /alerts/count says paused and cutOff; Home shows one "Checks are paused" item instead of servers not reporting; the bell says why; TestAlertCountSaysWhenChecksArePaused and "home says checks are paused" RED→GREEN.
- the mass-silence hold never ending: at most 10 minutes while the control server is connected; TestMassSilenceHoldEndsAfter10Minutes RED→GREEN.
- Phase 4 recoveries lost for problems carried over by 00027: a recovery is dropped only when its opening was queued for that channel and never sent; TestCarriedOverAlertStillSaysRecovery RED→GREEN.
- alerts left open when their subject is deleted: a silent sweep each tick (services, servers, checks, check-ins, storages); TestRemovedSubjectsResolveSilently RED→GREEN.
- the daily false "run missed" on servers not on UTC: the helper reads schedules in UTC; the guide and the schedule field say so; TestSchedule_ReadInUTC RED→GREEN.
- no output kept for a copy that dies at once: Heal keeps its last output before removing it; TestDyingCopyOutputKept RED→GREEN.
- check-ins judged missed while the control server is cut off: CheckinTick takes the gate; TestCheckinMissedHeldWhileCutOff RED→GREEN.
- the roll-up re-aggregating 2 hours every minute: 10 minutes each minute, the full 2 hours hourly, unchanged rows not rewritten; TestRollupEachMinuteIsShortHourlyIsFull (mutation-checked: fails with a 2-hour window).

## Deferred minor findings

- snooze scopes by workspace, not by project limits.
- a backup failing and late at once resolve with two "working again" messages.
- a check-in that keeps calling /fail turns from "failed" to "missed" words after one rhythm.
- a log search from year 1 walks ~740k missing day files; clamp from to 14 days.
- log search matches before masking, so match counts could hint at a secret's text.
- /c/<token> limits per token only; unknown tokens cost one indexed update each.
- the prober's and rules' in-memory maps never forget deleted ids; checks past 500 are never checked, silently.
- helper-sent service ids are not checked against the server that runs them.
- a resent sample doubles that minute's log counts.
- the deaths list in a service's metrics is unbounded.
- hour roll-ups average p50 and p95 unweighted.
- the outbox lease (1 min) can expire within a slow 100-message batch.
- a failed group deploy raises one Deploy failed per service.
- Stopped reopens after one good report between long stops.
