# Phase 5 (basic observe): what the reference platforms do

Read on 2026-11-18 across every platform in `.references/`, for charts, logs, uptime checks and alerts. Paths are under `.references/`.

## Charts (metrics)

- **ServerOS** keeps one row a minute with an **average and a peak** (`cpu`, `cpu_max`, `mem_used`, `mem_max`), 30 days, and caps a chart at 120 points (`panel-main/app/Models/MachineSample.php`). Service samples: 15 s, full detail for 1 hour, then one a minute, 24 hours.
- **Temps** uses TimescaleDB with hourly and daily roll-ups for long ranges (`crates/temps-metrics/src/store/timescale.rs`): too heavy for one small server.
- **ZaneOps** keeps per-container CPU, memory, network and disk in PostgreSQL, 30 days, with fixed ranges (`backend/zane_api/views/metrics.py`).
- **Devpush** buffers 24 hours of samples on the server and resends what the panel missed (`agent/internal/agent/metric_history.go`).
- **Dokploy** keeps 7 days in SQLite as text, returning the last N rows rather than a time range; **Coolify** asks each server over SSH per chart.

## Logs

- **ServerOS** ships lines to a table, guesses each line's level, keeps a count of errors and warnings per minute for a histogram, and has an **"around this line"** view; 3 to 30 days by plan, with a daily line cap (`app/Http/Controllers/LogController.php`, `app/Support/Logs/LogCounts.php`).
- **Peon** saves a replaced or crashed container's **last logs** so a failed deploy's output survives (`prisma/schema.prisma`, ServiceContainerLog).
- **Devpush** keeps a bounded budget and tells you once a day when lines were dropped.
- **Dokploy** and **Kamal** search with `grep` inside a shell command built from the search text: never do that; filter in Go.
- **ZaneOps** (Loki) and **HivePaaS** (VictoriaLogs) run a log database: too heavy for "basic".

## Uptime checks

- **ServerOS** probes HTTP and TCP from the panel every 30 s to 30 min, goes **down only after 2 failures in a row** with a fast re-check after the first, stores each check 7 days and a daily roll-up 90 days, and watches certificate expiry (`app/Support/Monitors/MonitorRunner.php`).
- **Temps** has **cron check-ins**: a ping URL, a schedule with a grace time, a "missed" state, and missed runs during the panel's own downtime merged into one (`crates/temps-monitoring/src/cron_monitors.rs`).
- **Dokku** and **Kamal** check health only while deploying.

## Alerts

- **ServerOS** is the model: each alert kind fires once until it clears, disk alerts at 90% and clears at 85%, memory only after 10 minutes high, a crash loop is 3 restarts in 15 minutes, recovery says how long it lasted ("Back after 12 min down"), and the wording already follows what happened / does it matter / what to do (`app/Support/Health/MachineWatcher.php`, `ServiceWatcher.php`).
- **Coolify** claims "already sent" atomically before sending and releases it if sending fails (`app/Models/NotificationThrottle.php`), reminds at most daily, and has a "backup missing" check for backups that silently stopped.
- **Temps**: alerts fire, are acknowledged, then resolved; silencing until a time; a preview of which channels an alert would reach.
- **Devpush** drops a queued failure that resolved before it was sent, and sends recoveries only to those who got the failure.
- **Dokploy** posts an alert on every sample over a threshold, with no recovery and bare wording: the thing to avoid.

## What Stackstead takes, or does better

1. Charts: one row a minute with average and peak, short raw retention, an hourly roll-up for long ranges, at most about 120 points per chart.
2. Alerts as a small state machine: open, remind at most daily, resolve with how long it lasted; thresholds that clear lower than they fire; "down" after 2 failed checks.
3. Claim before sending, through the existing outbox; drop a failure that resolved before it was sent.
4. One message template (fact with the number, why it matters, one next step with a link) for email, Telegram and the bell.
5. Uptime from the control server with 2-failure confirmation, incidents, certificate expiry; cron check-ins for scheduled jobs.
6. Logs kept on each server, searched in Go (never a shell), with a level guess, an error count per minute, and "around this line".
7. Keep the last logs of a replaced or crashed container, so deploy-failed and service-down alerts link to real output.
8. A crash-loop rule and a "backup missing" rule beside backup failed.
9. Snooze and mute per alert kind and service; maintenance quiets alerts.
10. The helper keeps unsent samples while the control server is unreachable, so charts have no gaps.
