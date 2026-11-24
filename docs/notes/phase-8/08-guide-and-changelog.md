# Phase 8, alert routing, task 8: guide, changelog and the acceptance list

Issue #434 (part of #426). Plan Task 8.

- `docs/site/src/content/docs/alerts-and-uptime.md`: a new section **Who hears about it** (the three levels and what falls in each, data at risk, channels and pausing, the mail service and each person's choice, quiet hours, an app's matters less, also tell and its quiet copies, the sentence and Home), reminders after an hour for Wake me, and four new lines under **If it doesn't work**. "Settings, Notifications" is now "Settings, Where alerts go", as on main since v6.
- `CHANGELOG.md`, `[Unreleased]`: Before you update (email channels became one mail service), Changed (a slow site no longer reaches Telegram at night; wake reminds after an hour; a channel pauses itself), Added (quiet hours, each person's email, per app, the sentence).
- The acceptance list stays in #426 for the owner to tick on a real server; nothing is ticked here.

## Where main differs from the plan

- None beyond the page names above.
