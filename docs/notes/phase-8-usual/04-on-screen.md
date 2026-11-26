# Phase 8, usual levels, task 4: on screen

Issue: #662 (part of #654). Plan: Task 4. Drawing: `redesign/compare-phase8-baselines-v1.html`.

## What it does

- **Alerts, "What raises an alert".** The most-met list is now the drawing's: Site down, Deploy failed, Crashing, An app answers much slower than usual, Many more requests fail than usual, Visitors stop coming, A disk will be full soon, Backup failing. Each says when it fires and when it ends, with the real numbers from the rules (3 times, half a second, 20 requests, 5% still an outage, 60 requests an hour, 14 and 3 days, 21 days and 90%). Under the list, one line says where "usual" comes from: "“Usual” is learned from the app’s last 4 weeks, hour by hour of the week, in your time zone. Until it has two weeks of an hour, these use fixed numbers (3 seconds, 5% failing)." The toggle reads "Show the most met" since the list is no longer six.
- **A server's Disk figure.** Its note reads "130 of 160 GB, full in about 21 days" from the server metrics answer's `fullInDays` (task 3). A disk that is not growing reads ", not filling"; under a day reads ", full in less than a day"; an older control server with no answer adds nothing. The figure's hint says the pace is over the last 7 days and when the alert comes.

## Where main differs from the plan

- Stopped is no longer in the short list (the drawing leaves it out); it is under "Show every rule".

## Tests

- `web/src/routes/alerts/alerts.test.tsx`: the four rules and the usual note are on the page.
- `web/src/routes/servers/server.test.tsx`: "full in about 21 days" and "not filling".
