# V7: an app's Logs (#1039)

Drawing: `redesign/v7/views/logs7.js` at `#/app/telema/logs` (styles `.l7-*` in `redesign/v7/app.css`). The content is logs-2's (#904); V7 changes the layout. Owner, 2026-12-01: the live page must be the drawing, exactly.

## What changed

- **Logs** (`web/src/routes/apps/part/AppLogs.tsx`): one rail of filters beside the lines, in place of the part picker, the level chips and the errors row. The rail holds When, Parts (Every part, then each part with its own colour, its errors in red and its line count) and Level (Every line, Errors, Warnings, with counts), then the note on time zone, secrets and stopped copies. The lines' panel fills the screen's height and scrolls inside itself: Find text, Pause or Follow (Live only, with "N new"), Ask about these, Copy, .log and .csv; the chart of 30 bars with errors in red and its three times (not in Live); the lines; and at the foot the count, At most N, Oldest/Newest first, Wrap long lines and Times.
- A line is time, part (dot and name), message, and Around and Link on hover (always on a phone). Error and warning are a tag on the message, an error line is tinted, and a stopped copy's lines keep the red edge under their heading with a clock.
- At 1100px of screen or less the rail goes over the lines (When beside the filters); at 720px or less it folds again and the message goes under its time and part.
- The tab uses the page's full width.
- New tokens in `styles.css`: the log line colours (dark in both themes), the part colours (apps in order, databases by engine), `text-log`, `text-log-tag`, `text-log-note`, `leading-log-note`, `leading-log-ctx`, `tracking-log-tag`, `tracking-log-cap`, radii 1, 3 and 9px, two breakpoints, and utilities for the grid columns, the panel's height, the chart bars and the stopped copy's edge.

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`): the live page is given the drawing's own lines (`web/e2e/v7/logs-data.mjs`), so every element is compared on its properties, words, icons and order, at 1536 and 1920, at 1024 (rail over the lines) and 700 (phone), and in the states: Live, Live paused with "3 new", Errors, Around, one part picked, Find with text, a part and Find together, wrap on, times off and newest first. Every line of each kind and every facet is compared (`all`), so the counts on the rail ("Every line" included) and under the lines are checked after the part and Find filters. The only waived words are the stopped copy's heading, on its own element; the boxes around it compare their words without it. Every element matches.
- Live keeps reading while paused, so Follow can say how many lines came since, as drawn.
- `tsc -b`, `biome check src`, `vitest run` (all 929), `npm run build`.

## Accepted by the owner (review of #1198)

1. Long lines wrap by default, as the owner asked in #1050; the drawing opens with wrapping off. The check turns it off before comparing.
2. A stopped copy's heading is #960's sentence ("From Worker's copy 2, which was replaced at 21:06:00"). The drawing's sample names the deploy that made the copy ("of the 8:42 PM deploy"); the server does not keep that.
3. When the lines span more than one day, the day is said once where it changes (the drawing shows one hour only).
4. The states the drawing does not show stay: an unknown part in the address, a server that is not connected, a part that never ran, the failed deploy's output, and the reading and error messages.
