# The Stackstead way: from a tab to Overview's card (issue #1033)

Drawing: `redesign/v6/views/way2.js`, at `#/app/<app>/overview-3` and `#/app/<app>/way-2`. Verdict: approved by the owner on 2026-11-30 ("approved").

## What changed

- **The tab leaves the app's tab row.** `app-header.tsx` no longer lists "Stackstead way", and no longer counts To do or flags exceptions on a tab.
- **Overview's card gains a line.** The existing "The Stackstead way" card on Overview (`overview-blocks.tsx`, `WayBlock`) shows "Next: <the first To do not done>", or "Kept on purpose: <the first exception>" when nothing is left to do. A hint (ⓘ) says what the card is for. Open still goes to the page.
- **The page keeps its content** and gains a link back to Overview and the one-line purpose from the drawing ("How <app> fits what Stackstead expects of an app. Each To do done is one less thing that can break on a deploy.").

## Where

- `web/src/routes/apps/app-header.tsx`: tab removed; the `todo` and `exceptions` props removed.
- `web/src/routes/apps/AppTop.tsx`: stops passing those props; the notes query moved to Overview.
- `web/src/routes/apps/overview-blocks.tsx`: `WayBlock` takes `appName`, `next` and `keep`; `SideBlock` takes a node as its label.
- `web/src/routes/apps/AppPage.tsx`: finds the next To do and the first exception.
- `web/src/routes/apps/ProjectStandard.tsx`: the page header, with `overviewHref`.
- `web/src/routes/apps/AppSection.tsx`: passes `overviewHref` (keeps `?env=` when the app has more than one environment).

Addresses: unchanged. `/$ws/apps/<app>/way` still opens the page, with no redirect. `/way` is still in `APP_SECTIONS`.

## How it was checked

- `tsc -b`, `biome check src` (two warnings already in files this change does not touch), `vitest run` (all suites, including `drift.test.ts` and the parity list), `npm run build`.
- Tests changed: the tab count test became a check that Overview's card shows "Next: One" and the tab row has no Stackstead way link; the page test now checks the count and the Overview link; the tab list test no longer expects the tab.
- Screenshots: see the pull request description.

## Left as Coming soon

Nothing. The card and page need only data the server already keeps.

## Rulings and questions

- Ruling (owner, 2026-11-30): the Stackstead way leaves the tab row for a card on Overview ("approved" on the drawing).
- Question for review (default built): the card says "Kept on purpose: <exception>" when nothing is left to do, as the drawing does; the issue text said "the first exception". The drawing's wording is used.

## For the release notes

The Stackstead way is no longer a tab. Its next To do shows on the app's Overview, and the page it opens says what it is for.
