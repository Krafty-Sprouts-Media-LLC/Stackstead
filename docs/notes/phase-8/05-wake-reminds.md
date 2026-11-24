# Phase 8, alert routing, task 5: Wake me reminds after an hour

Issue #431 (part of #426). Spec section 11. Plan Task 5.

## What it does

- An alert that wakes people (level `wake`) and that nobody has quieted is said again **one hour** after it opened, then every 24 hours (`WakeRemindFirst`).
- Tell me today keeps its daily reminder (`RemindAfter`); in quiet hours that reminder waits for the morning message (task 4).
- A snoozed alert says nothing, as before.
- The level is worked out afresh at each look, so an app marked "matters less" since the alert opened reminds daily from then on.

## Where main differs from the plan

- An alert that was held behind its cause and sent later counts from when it was sent, so it reminds a day after that, not an hour after it opened.
- `TestBackupsAdapterKeepsWording` (Phase 4's backup wording) now expects a failing backup, which is data at risk and so wakes, to be said again after the first hour rather than after a day. The words are unchanged.

## Tests

`internal/alerts/alerts_test.go`: `TestWakeRemindsAfterAnHour` (+59m nothing, +61m one, +2h none more, +25h02m one more; a Tell me today alert only after a day; a snoozed one never).
