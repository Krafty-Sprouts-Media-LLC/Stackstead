# Phase 8, alert routing, task 4: quiet hours and the morning message

Issue #430 (part of #426). Spec section 10 (and 11's last line). Plan Task 4.

## What it does

- One window per workspace, in the workspace's time zone, off until turned on; 23:00 to 07:00 suggested. Action `notify.quiet.set` {on, from, until, zone}, owners and admins; refuses an unknown zone, a time that is not HH:MM, and a window that starts and ends at the same time.
- During the window a Tell me today message (an opening, a reminder, or "it is back") waits for its end. Wake me never waits. Just keep it is never sent anyway. The installation has no quiet hours.
- At the window's end what waited goes out as **one message per channel and per person**: "Overnight: 2 problems still going on", each with its line and link, then what ended in the night ("Slow: shop since 18:10, back at 03:02"), in the workspace's time, written 15:04.
- What opened and ended during the night sends nothing at all: the held opening is dropped because its alert resolved, and the held "back" because its opening never went out. The dashboard and Activity keep it.
- `Quiet.Next` says whether it is quiet now and when that changes (for the settings screen in tasks 6 and 7).
- Zones come from Go's own copy (`time/tzdata`), so a server without zone files still knows them.

## Storage (migration 00042)

`workspaces.time_zone` (default UTC), `quiet_on`, `quiet_from`, `quiet_until`; `notification_outbox.morning`.

## Where main differs from the plan

- Migration 00042, not 00039.
- A window within one day (13:00 to 15:00) works too.
- When nothing is still going on, the subject is "Overnight: 1 problem ended".
- The workspace's time zone starts as UTC for existing workspaces. The spec suggests the owner's browser zone: the settings screen (task 7) offers it when quiet hours are turned on.

## Tests

`internal/notify/quiet_test.go`: `TestQuietWindowAcrossMidnightAndDST` (Review Focus 2: an ordinary night, the last Sunday of March and of October, in Europe/London), `TestQuietNext`, `TestTodayHeldWakeNot`, `TestMorningMessageOnePerRecipient`, `TestOpenedAndEndedOvernightSendsNothing` (Review Focus 5), `TestQuietHoursChecked`.
