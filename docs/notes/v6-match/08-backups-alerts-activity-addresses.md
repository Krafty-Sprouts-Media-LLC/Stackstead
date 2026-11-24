# 08 Backups, Alerts, Activity, Addresses

Step 8 of the page order in `docs/notes/v6-rulings.md`. Drawings:
`redesign/v6/views/more.js` (`VIEWS.alerts`, `VIEWS.backups`, `VIEWS.activity`) and
`redesign/v6/views/addresses.js`. Pages: `web/src/v6/{backups,alerts,activity,addresses}/`.
Branched from main (Home and Apps list merged).

Screenshots, 1440x900 light theme and a phone, drawing beside the live page, are in the description of the pull request (not left in the tree).

## What changed

| Page | Drawing | Before | Now |
|---|---|---|---|
| Backups | Dev data had no storage, policy or runs, so the page showed "Nothing is backed up yet" | Empty state only | The dev seed now has a storage, the default policy, every database attached and 14 nights of runs (see Where), so the sentence, the 14 bars, the sizes and the lines can be compared |
| Backups | A line per app lists only what it keeps ("PostgreSQL 18 3.1 GB, Redis 8 0.2 GB") | Every part listed, and a web part showed "Not backed up: it follows no backup policy" | Only parts that keep data are listed, each with its last backup size; apps with no data are named below, as drawn. The false "not backed up" mark on web parts is gone |
| Backups | "What is backed up: 9 apps, 66.3 GB" | Count only | "8 apps, 1.9 GB" (sum of each part's latest successful run) |
| Backups | Download a dump icon on apps with a database | Not shown | Shown greyed, marked Coming soon (the server has no dump download) |
| Alerts | One divider between problems | No dividers (each problem sat in its own wrapper, so the "not first" rule never applied) | Divider between problems |
| Activity | Stackstead's own mark for what it does by itself | A clock icon | The mark |
| Activity | "today 11:37", "yesterday 06:50" | "Nov 24, 11:33 AM" | `whenDay` in `lib/format.ts` |
| Addresses | "90 days, newest on the right. Times in UTC+0." | No time zone | Time zone added (`zoneName`, moved from Activity to `lib/format.ts`) |

Already matching, no change: the Alerts structure (Open, Waiting for your OK, Ended, What raises an alert), Activity with no filter and Show older, Addresses grouped by app with All and Needs you and the in-place detail.

## Where

- `web/src/v6/backups/BackupsPage.tsx`, `web/src/v6/alerts/AlertsPage.tsx`, `web/src/v6/activity/ActivityPage.tsx`, `web/src/v6/addresses/AddressesPage.tsx`.
- `web/src/lib/format.ts` (`whenDay`, `zoneName`) and `web/src/lib/format.test.ts`.
- `internal/devseed/history.go` (`addBackups`), `seed.go`, `seed_test.go`. The seed writes through the backups package's own store functions, the way `addAlerts` uses the alert engine. Shared with the dev seed (step 0): flagged.
- No address, setting or API changed.

## How it was checked

- In `web/`: `npx tsc -b`, `npx biome check src`, `npx vitest run src/v6 src/lib` here; the full vitest run, `npm run build` and the Go suite are left to ci.
- `go test ./internal/devseed/` (new counts: 1 storage, 1 default policy, 13 attached databases, 182 runs).
- Screenshots from the real dashboard on the dev seed, beside the drawing.

## Left as Coming soon / left out

- **Restore test result** ("Restore test passed, Sat 03:15"): the server has no restore tests yet (#248). The Coming soon card stays.
- **Download a dump**: greyed, Coming soon.
- **Activity "Kept 90 days"**: nothing prunes Activity, so the line is not claimed. See question 1.
- **Addresses: redirects, previews, DNS "not pointing here yet"**: not in the server's data, so not shown.
- **Alerts: Waiting for your OK** stays Coming soon until the assistant's proposed changes exist.
- Dev seed times: all activity and alerts are stamped "today 11:40" (the seed runs now), so Activity cannot show the drawing's spread of days.

## Rulings and questions

No new rulings. Questions are in the pull request description.

## For the release notes

Backups lists only what each app keeps, with its last backup size, and shows a greyed Download a dump. Alerts separate problems with a line, Activity shows Stackstead's own mark and says "today" and "yesterday", and Addresses names the time zone.
