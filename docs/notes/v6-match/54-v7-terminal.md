# V7: an app's Terminal

Drawing: `redesign/v7/views/tools7.js` `tabTerminal7` at `#/app/telema/terminal` (styles `.l7-*`, `.t7-*` in `redesign/v7/app.css`). Owner, 2026-12-01: the live page must be the drawing, exactly. It reuses the server Terminal's pieces from #1192 (`TerminalLayout`, `TerminalBox`), extended, not forked.

## What changed

- **The rail** (`web/src/routes/apps/part/Terminal.tsx`): "Open a terminal in" lists the app's parts on its server with their state dot and what opens in each (shell, psql, redis-cli); a stopped part (or one never deployed) is listed but cannot be chosen; parts off the server are not listed. "Try" gives commands for that kind of part, one click typing one at the prompt (not running it): a database's `\dt`, `\l` and the rows of its first table; a cache's `info memory`, `keys *`, `ping`; otherwise `ps`, `free -m`, `df -h`, `env`, and `curl localhost:<port><path>` when the web part answers an HTTP health check. The note says where it opens, that a deleting command asks first, and (for a part that is not a database) that files changed are gone at the next deploy.
- **The panel**: the part's icon and name, Copy 1 / Copy 2 for a part with two copies (the terminal opens in the copy chosen, `&copy=`), the state, Clear and End; the terminal fills the height.
- **Ended or refused**: the bar says Session ended; the sentence is the box's last, quiet line (under what was on screen), or alone in the box when nothing opened (for example a viewer: "Opening a terminal in an app needs the developer role or higher."). As drawn, Enter opens a new one.
- Shared pieces: `web/src/components/rail.tsx` (`RailGroup`, `RailItem`, `RailNote`, the drawing's `.l7-fs`, `.l7-f`, `.l7-note`, also for Files); `TerminalLayout` takes the rail's parts (`where`) and folds below 1100px as drawn; `Seg` has the terminal's dark look (`dark`); `Dot` has the drawing's 99px corners.
- Fixes found on the way, for both terminals: xterm's words took the panel's inherited ink (dark on dark in the light theme), now the box's own colour; xterm's rows were about 28px apart, now the drawing's 13px × 1.7; the panel's shadow is the drawing's alone.
- New tokens: `--term-seg`, `--term-seg-ink`, `--term-seg-on`, `--term-seg-on-ink`, `--term-quiet` (both themes); breakpoints `rail` (1101px) and `rail-s` (721px); utilities `grid-cols-rail`, `transition-rail`, `transition-try`, `shadow-term`.

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, `web/e2e/v7/terminal.mjs`) at 1536 and 1920: open, connecting, ended and not allowed. The live page is given the drawing's part names, the failing worker and the web part's health check, and a shell that answers as the helper would. Every element of the rail and the bar is compared, words and icons included; only the box's own lines (the real shell's prompt and output) are waived.
- `web/visual/compare.mjs terminal7 --v7 --strict` (the server's Terminal) still has no differences.
- `tsc -b`, `biome check .`, `vitest run` (all 958), `npm run build`.

## Kept different, for the owner's OK

1. Before the shell answers, the state says "Connecting…", End is greyed and the box is empty: the drawing shows only an open or ended session.
2. What was on screen stays after the end, with the control server's sentence under it, so it can still be copied (the drawing clears it). As drawn, the ended bar has Clear alone and Enter opens a new session.
3. The first quiet line names the part, its version from the image tag and the user it runs as ("psql (18). Connected to pg as app. Type help."); the drawing's names the app's database, which the dashboard does not know.
4. Refused before it opened, the box holds only the control server's sentence (no prompt: there is no shell).
5. "Looking at its parts…" while the map loads, and "Nothing is running, so there is nothing to open a shell in." when no part can open one (the drawing has neither moment).
6. A never-deployed part (status new) cannot be chosen, like a stopped one; the curl line uses the real health-check port and path, and is left out without an HTTP check; "Rows in <table>" is left out when there is no table.

Review fixes, 2026-12-02: the quiet lines take --term-quiet from the theme, xterm's type comes from the box's tokens, shadow-term and the rail's 200px are tokens; the check compares the whole tab with no data waivers, a bar except its state, not allowed on its own, and below 1100px.

## For the release notes

An app's Terminal has the V7 layout: its parts listed with what opens in each, commands to try, and a choice of copy for a part that runs two.
