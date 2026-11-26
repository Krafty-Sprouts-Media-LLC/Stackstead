# Phase 8, usual levels, task 3: when a disk will be full

Issue: #660 (part of #654). Design: section 4, rule 4. Plan: Task 3.

## What it does

- `alerts.DiskFullIn(server, now)` gives the days until the disk is full at its pace over the last 7 days.
  - The pace comes from the daily averages of its hour roll-ups.
  - A day that shrank (a cleanup) is left out of the pace rather than cancelling the growth around it, so a filling disk never looks "not filling" for a week after a cleanup (Review Focus 5).
  - It needs 3 days of history, 2 of which grew. Otherwise, or when the disk is not growing, there is no forecast.
- **Disk filling** (`disk-filling`) is now that forecast, in place of "over 85%":
  - full within 14 days: Tell me today;
  - full within 3 days: Wake me, said at once when an open alert becomes urgent;
  - it clears when the forecast is beyond 21 days (or the disk is not filling) and the disk is under 90%.
  - The words are: "edge-01 will be full in about 9 days at its pace (81% now)."
- **Disk nearly full** (`disk-full`, past 95%, Wake me) is unchanged: it fires whatever the pace.
- The server's metrics answer (`GET …/servers/{id}/metrics`) gains `fullInDays`, which is null when the disk is not filling. The disk figure uses it in task 4.

## Where main differs from the plan

- Nothing new in `internal/metrics`: the hour roll-ups already keep the disk's average.
- `TestDiskHysteresis` (85% and 80%) is replaced by `TestDiskNotFillingThenNearlyFull`: a disk at 86% that is not filling raises nothing now. This is the "Before you update" line for the changelog in task 5.

## Tests

- `internal/alerts/disk_forecast_test.go`: `TestDiskFullIn` covers 10 a day, not growing, shrinking, too little history, and a cleanup day (Review Focus 5). `TestDiskForecastRule` covers 19 days (nothing), 9 days (Tell me today, with its words), within 3 days (Wake me, said at once), 18 days (stays open) and not filling (clears).
- `internal/alerts/rules_test.go`: `TestDiskNotFillingThenNearlyFull`.
- `internal/api/server_handlers_test.go`: `fullInDays` is null without history and about 5 days at 10 GB a day.
