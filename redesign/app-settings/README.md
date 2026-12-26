# App settings, by what you want to do (#2463)

A clickable drawing on the v10 drawing. Sample data only. Approved by the owner on 2026-12-26: Settings and Database (#2467) for 3.3.0; outside storage on Files (#2468) for 3.4.0.

Open `index.html`. Change `settings.js` or `settings.css`, then run `node redesign/app-settings/build.cjs`.

- The part is chosen in one place, at the top, on Settings, Logs, Metrics and Terminal, and stays chosen between them.
- What it changes sits under it. The menu never swaps, and has no list of parts.
- Every setting of the live app (3.2.1) is here once, or on Addresses, Variables, Environments, Backups or Files.
- Tasks first (more memory, an address, a password, an earlier version, stop), then settings in plain words, then the rest for experts.
- A change that restarts something waits in one bar that says what changes and what it does. Every change ends with Undo.
- Each thing has one home: addresses on Addresses, passwords and keys on Variables, copies on Environments. Settings links to them and never repeats them. What belongs to one part (memory, version, how it runs) is only under that part; what the app shares (name, backups, new versions, alerts) is only under All.
- Metrics has charts only; logs are on Logs.
- Database: every database of the app is chosen at the top, ClickHouse too. Read only.
- Files: folders on the server and storage outside it (R2, S3) side by side. Outside storage is look and download only, opened with the keys the app has.
