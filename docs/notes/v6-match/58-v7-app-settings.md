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
- New tokens: `text-s7` (the 20px title), `leading-sh` (a line under a setting's name), `transition-tint` (a rail line's background and words), `transition-sw` (the switch's background) and `w-find` (the find box, 280px at most).

### After the owner's review (2026-12-03)

- **Deploy behaviour** shows its lines on the page: Release command (changed in place once the part is in a deploy group; until then Change opens the group's panel) and No downtime (the build part's; other parts keep it under Health & restarts). Deploy group stays as one line for joining, leaving and registry watching. Back up first, going back by itself, versions kept, a newer push replacing an older one and holding deploys are not built, so not drawn.
- **Only what I changed** is a button with its switch, as drawn (`.s7-only`).
- With Find a setting or Only what I changed on, the heading says "Settings matching “…”" or "What you changed", and "In Telema and all its parts."; each group's heading names whose it is, muted, as drawn.
- A line can carry a second line under its name (`.sh`): Copies (how many and which), Follows (the plan) and Its outages go to (From the workspace).
- Words brought to the drawing: "Delete the app and its parts", "Its outages go to", "The image’s own"; Listens on is in mono; Memory, CPU limit and Copies in the drawn order; 30 min is no longer offered for "Wait for a new version at most"; that line and a part's Delete have no ⓘ (the drawing gives them none). A line without words of its own shows no ⓘ unless it says why it cannot be changed.
- The shared line row is the drawing's `.sline`: no wrapping above 760px, its value's pieces 10px apart. The stepper uses the drawn glyphs, 2px apart, its number 34px wide. The find box's outline is `shadow-edge` like `.input`.

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, `web/e2e/v7/settings.mjs`) compares the app, a part that runs code, a database, one changed setting (its dot on the line and the rail, the counts), Only what I changed, both empty states (nothing changed, nothing found), Find a setting, and the page at 800px.
- Piece by piece: the find box and its field, Only what I changed and its switch, the things, the groups and the caption; the heading's title, state and line; each group's frame, card, heading and line; then every line the page shares with the drawing, its name and ⓘ on their own, its second line and its value each on their own. Only a value that is the seed's own data is waived, by name (`DATA`). Drawn lines that are not built and built lines the drawing lacks are listed in `NOT_BUILT` and `EXTRA`.
- `web/e2e/v7/settings-shared.mjs` checks the shared pane on the workspace's Settings, a server's, the control server's, and the find box on Apps.
- `tsc -b`, `biome check`, `vitest run`, `npm run build`.

## Kept different, for the owner's OK

1. The group is named **Copies** and holds only its Copies line. Previews are not built, so "A preview for each pull request" and its lines are not drawn.
2. **Deploy behaviour** has the drawn lines that are built (Release command, No downtime) and one more, **Deploy group**, which opens the group's panel (join or leave, before and after commands, registry watching). The drawing has no such line.
3. **Danger zone** has only Delete. Protect from deletion and Stop (the app's and each part's) are not built.
4. A database has no Memory & CPU group, as ruled for #1032.
5. A part says what it does and its memory, not its framework, which the server does not know.
6. How it runs, Health & restarts, Visitors, Engine & version and Who reaches it keep the lines that are built, each with its own wording. Where these differ from the drawing's lines, the check names the reason for each group.
