# V7: an app's Settings

Drawing: `redesign/v7/views/settings7.js` (`tabSettings7`) at `#/app/telema/settings`, with the "Copies & previews" group from `redesign/v7/views/envs7.js` (styles `.s7-*` in `redesign/v7/app.css`). It builds on the workspace's V7 Settings pane (`web/src/routes/settings/settings-pane7.tsx`, #1191).

## What changed

- **Settings** (`web/src/routes/apps/AppSettings.tsx`) uses the page's full width. The part picker is gone: one rail holds Find a setting, Only what I changed, The app and, under "Its parts", each part. The one open shows its groups under it, marked as the page scrolls.
- Every group of the open thing is on one page: each a heading and one line on the left (the drawing's words for each group), and its rows on a card on the right.
- Over the groups, the open thing's name, and for a part its icon, its state and what it does, with a link back to The app.
- A new group, **Copies**, after Code & build: how many copies the app has, and Add a copy.
- **Its parts** lists each part as drawn: its icon, name and what it does; its memory, its state and an arrow. It ends with Add a part, which also adds a database. Developers see Add a part too. A database stays for owners and admins, inside the dialog.
- Find a setting and Only what I changed look at the app and every part, each group named for whose it is. The rail dims while they are on.
- The find box's magnifier is the drawing's glyph, here and on Apps.
- New tokens: `text-s7` (the 20px title), `leading-sh` (a line under a setting's name), and `transition-tint` (a rail line's background and words).

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, `web/e2e/v7/settings.mjs`) compares the app, a part that runs code, a database, Find a setting, and the page at 800px. The rail, the heading and each group's heading and card are compared one by one.
- `tsc -b`, `biome check`, `vitest run`, `npm run build`.

## Kept different, for the owner's OK

1. The group is named **Copies** and holds only its Copies line. Previews are not built, so "A preview for each pull request" and its lines are not drawn.
2. **Deploy behaviour** keeps v6's one line, "Deploy group, release step, registry watching", which opens its side panel. The drawing lists its lines one by one.
3. **Danger zone** has only Delete. Protect from deletion and Stop (the app's and each part's) are not built.
4. A database has no Memory & CPU group, as ruled for #1032.
5. A part says what it does and its memory, not its framework, which the server does not know.
6. How it runs, Health & restarts, Visitors, Engine & version and Who reaches it keep the lines that are built, each with its own wording. Where these differ from the drawing's lines, the check names the reason for each group.
