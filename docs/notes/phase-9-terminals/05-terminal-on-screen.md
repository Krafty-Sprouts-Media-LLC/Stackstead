# Phase 9, terminals, task 5: the terminal on screen

Issue #523 (part of #518). Design: `docs/superpowers/specs/2026-11-26-phase-9-terminals-design.md`, sections 4 and 5.6. Plan: `docs/superpowers/plans/2026-11-26-phase-9-terminals.md`, Task 5. Drawing: `redesign/compare-phase9-terminal-v1.html`, right-hand side.

## What it does

- `web/src/components/terminal/`:
  - `useTerminal.ts` is the WebSocket. It handles `opened`, `output`, `stopped`, `refused` and `closed`, and sends `input`, `resize`, `end`, `runAnyway` and `leave`.
  - `Terminal.tsx` is the box:
    - The bar: "● Connected · closes after 15 minutes without input" with End.
    - The terminal, using xterm.js 6 with its fit, web-links, search and clipboard add-ons. It is loaded only when a terminal opens, as its own 95 kB (gzip) chunk.
    - The "Stopped before it ran" box, with Run it anyway and Leave it. A developer on production gets only Leave it and the reason.
    - The question before a paste. Each closing sentence comes from the control server.
  - `xterm.ts` is a small wrapper around xterm.js, so tests use a stand-in.
- **The app's Terminal tab** (`routes/apps/part/Terminal.tsx`):
  - The part switch, with running parts only.
  - The sentence "Opens inside the running part, on apps-01. Everything typed is in Activity. Files changed here go at the next deploy." A database part leaves out the last sentence.
  - The terminal opens in the first running copy. With nothing running, it shows "Nothing is running, so there is nothing to open a shell in."
- **The server's Terminal tab:** the warning, the terminal, and "Everything typed here is written to Activity."
- **Copy and paste (design 5.6):**
  - Select to copy. Ctrl+Shift+C/V, or Cmd+C/V on a Mac.
  - Ctrl+C copies when text is selected, and interrupts otherwise.
  - A right-click menu with Copy, Paste and Select all.
  - Bracketed paste, through xterm.
  - A question before pasting more than 5 lines, or a line that looks like the danger list. The control server still checks every line.
  - Links can be clicked. Ctrl+Shift+F finds text. The terminal fits its box and sends its size.
- **After a reload:** this tab remembers that a session was open (sessionStorage). It then shows "The session ended when the page closed. Open a new one." instead of opening a new session by itself.

## How it keeps the design's rules

- **Who may open:**
  - The server's Terminal tab, its header button and its address are now owners only (`things.ts` minRole owner). Before this, any developer saw a "coming soon" placeholder.
  - The app tab stays developers and up.
  - The control server still decides every time; the page only hides what it would refuse.
- **Which user it runs as:** shown, never chosen. The first, dim line says "A shell inside web (copy 1 of 2), as root." or "A shell on apps-01 as the stackstead user."
- **What is never recorded:** the browser keeps nothing. It stores no output, and the reload flag holds no text.
- **Who may run a stopped command anyway:** the box shows Run it anyway only when the control server says `canRun`. A Run it anyway that is refused later (the role changed) brings the box back with Leave it.

## Where main differs from the plan

1. **New files.** The app tab is `routes/apps/part/Terminal.tsx`, which keeps `AppSection.tsx` to one line, as the other tabs do. Test stand-ins are in `src/test/terminal.ts`.
2. **No-shell.** A part with no shell is known only once the helper looks, so the sentence comes back from the control server as the close reason (`no-shell`), shown in place of the terminal.
3. **`refused`** is a new message from the control server, for a Run it anyway the role no longer allows.
4. **A server tab test changed:** `routes/servers/builds.test.tsx` now checks the tabs as an owner, since an admin no longer sees Terminal.

## Tests

- `components/terminal/terminal.test.tsx` covers:
  - The address and the live bar, and End.
  - The first line, output, input and size.
  - Six end sentences, and six that-cannot-open sentences (no terminal is drawn).
  - A dropped connection, and opening a new session.
  - The stopped box: Run it anyway, Leave it, a developer on production, and a refused run.
  - Pasting more than 5 lines.
  - After a reload.
  - `pasteQuestion`.
- `routes/apps/terminal.test.tsx` covers:
  - Running parts only.
  - The sentence with and without the files part.
  - Switching part.
  - Nothing running.
- `routes/servers/terminal.test.tsx`: the owner's warning and terminal; not offered to an admin.
- `npx tsc -b`, `npx biome check src`, `npx vitest run` (488 tests) and `npm run build` pass. The one Biome warning, in `settings/engine.tsx`, was there before.

Screenshots are in the PR description.
