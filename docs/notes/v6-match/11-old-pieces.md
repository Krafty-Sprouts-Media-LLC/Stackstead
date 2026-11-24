# 11 Old pieces outside `web/src/v6/`

Step 11 of the page order in `docs/notes/v6-rulings.md` (issue 460): the three
pieces still shown with pre-v6 styling, and the drift test's tokens-only check.
Screenshots (drawing, before, after) are in the pull request.

## What changed

- **The confirmation box** (`components/confirm.tsx`, on about 30 screens) is
  the drawing's `.dlg`: a 17px semibold title, the words in ink-2 at the UI size,
  the typed-name field below, then Cancel (ghost) and the action at the right
  with no grey footer strip. Its compact select (`Pick`) uses the UI size.
- **The charts** (`components/metric-chart.tsx`) follow the drawing's `chart()`:
  the first line is the brand colour over a soft fill, the grid is the faint
  line colour, labels are 11.5px ink-3, the alert line is `err`, and hover shows
  the drawing's ink chip (time, then each line's value) with a faint hairline,
  instead of shadcn's tooltip card. Gaps stay gaps, a lone sample still shows,
  and the Disk option with its 90% line (ruling 2026-11-24) is kept.
- **The Assistant panel** (`assistant/Dock.tsx`) uses tokens for every size:
  a 54px head to match the top bar, your questions as a brand bubble with a
  square corner, answers in a soft bubble, receipts without a border box. Its
  states (not set up, off, paused, refused) are unchanged in wording.
- **The drift test** now holds every file under `web/src` to tokens only (no
  `text-[13px]`, no palette colours, no old kit), except `components/ui/`
  (shadcn's blocks, used as they come) and the guard's own files. The list of
  files it covered before (the parity map's v6 screens, `v6/`, the frame) is
  gone: nothing is exempt for being old.

## Where

- `web/src/components/confirm.tsx`, `components/metric-chart.tsx`,
  `assistant/Dock.tsx`, `test/drift.test.ts`.
- `web/src/styles.css`: two tokens, `--text-head` (17px, the drawing's dialog
  title) and `--spacing-dock` (the screen below the top bar, for the panel's
  height), and the page's 14px body size as plain CSS instead of `text-[14px]`.
- No address, setting or API changed. The panel's top moved from 52px to 54px,
  the top bar's real height, and its width from 400px to the drawing's 420px.

## How it was checked

`npx tsc -b`, `npx biome check src`, `npx vitest run` (407 tests, the drift test
included) and `npm run build` in `web/`. Screenshots at 1440x900, light theme:
a server's Overview chart (CPU and Disk), the Remove server confirmation, and
the Assistant panel opened, from the drawing, `main` and this branch, with the
dev seed.

## Left as Coming soon

Nothing new. The drawing's Waiting tab and its Send icon button and suggestion
chips are not part of this piece (the Assistant's own page is issue 458).

## Rulings and questions

No new ruling. Questions are in the pull request under "Questions for review".

## For the release notes

The confirmation boxes, the charts and the Assistant panel now look like the
rest of the new dashboard. Nothing to do on your side.
