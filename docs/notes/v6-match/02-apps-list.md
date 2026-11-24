# 02 Apps list

Step 2 of the page order in `docs/notes/v6-rulings.md`. Drawing:
`redesign/v6/views/apps.js` (`VIEWS.apps`). Page: `web/src/v6/apps/AppsPage.tsx`.
Depends on #461 (the dev seed), which this branch is cut from.

Screenshots, 1440x900 light theme and a phone, are in `02-screens/`:
`drawing-apps*.png` (the drawing), `before-apps*.png` (live before),
`after-apps*.png` (live after).

## What changed

| Drawing | Before | Now |
|---|---|---|
| Each part has an icon for its job (web, worker, database, cache, search, job) | A coloured dot per part | An icon per part, read from its kind, name and image (`PartIcon`). A part in trouble is still told apart by the app's state word |
| Server with a server icon | Server name only | Icon and name |
| "x MB of y" memory per app | Not shown | Sum of the app's parts from the workspace overview; blank until a helper reports samples |
| Needs-you apps first | API order | Needs-you first, then API order |
| Filter: All / Needs you / Exceptions, with counts | All / Needs you | Exceptions added; an app's exceptions come from its notes (same source as Home) |
| "Exception" mark on an app, hover shows the first one | None | Added |
| "Running, 1 part needs you" | "One part needs you" | Same words as the drawing (`appState`, also used by the app header) |
| "No app matches. Add one" | "No app matches." | Link added for people who can add apps |

## Where

- `web/src/v6/apps/AppsPage.tsx`, `web/src/v6/apps/apps.test.tsx`.
- `appState` is shared with the app header (`AppTop.tsx`): only its words changed, to the drawing's. Step 3 should expect that.
- No address, setting or API changed. `CHANGELOG.md` has one line.

## How it was checked

- Tests added first-class in `apps.test.tsx`: needs-you order, Exceptions filter and mark, memory summed over parts. Existing wording tests updated.
- In `web/`: `npx tsc -b`, `npx biome check src`, `npx vitest run` (398 passed), `npm run build`. The full Go suite and lint are left to ci; no Go changed.
- Screenshots from the real dashboard on the dev seed.

## Left as Coming soon / left out

- **Requests a minute per app.** The server keeps traffic for the whole workspace only, not per app, so the column is left out rather than invented. See question 1.
- **Memory** shows nothing on the dev seed (no helper reports). It fills in on a real server.
- Monogram tiles show one letter; the drawing shows one or two (shared `AppTile`, not touched here).
- The drawing's seed has 36 parts, the dev seed 33 (Valkey is a Redis part, etc.), see the seed report.

## Rulings and questions

No new rulings. Questions are in the pull request description.

## For the release notes

The Apps list now shows what each part is with an icon, the server and the memory each app uses, puts apps that need you first, and can filter by Exceptions.
