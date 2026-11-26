# Phase 9, terminals, task 3: every line in Activity

Issue #521 (part of #518). Design: `docs/superpowers/specs/2026-11-26-phase-9-terminals-design.md`, section 5.4. Plan: `docs/superpowers/plans/2026-11-26-phase-9-terminals.md`, Task 3.

## What it does

- `internal/terminals/record.go`: each session has a recorder that keeps two records side by side, as flat Activity entries naming their session (`detail.session`):
  - `terminal.line` with `how: typed`: every line as typed, from every session. A small line editor reads the keys: printable keys, Backspace, Ctrl+U (clear), Ctrl+W (last word), Ctrl+C (gives the line up), Enter. An arrow up or down marks the line as recalled, recorded as "(recalled line)" plus any keys typed after it, because the line it brings back is on the server, not in the keys. Empty lines are not recorded.
  - `terminal.line` with `how: ran`: in bash, the command bash is about to run, from the hook (task 1's `termCommand`).
  - `terminal.hook-stopped`: in a bash session, 3 typed lines with no command from the hook give "Recording of the commands that ran stopped in this session; lines as typed are still recorded.", once.
- Full-screen programs: the output is watched (never kept) for the switch to the other screen (`ESC[?1049h`, also `1047h` and `47h`, even when split across frames). While it is up, keys are not split into lines; the line that started the program is the record.
- Lines are written in order by one writer per session, so typing never waits on the database.

## How it keeps the design's rules

- **Who may open:** unchanged (task 2).
- **Which user it runs as:** unchanged (task 1).
- **What is never recorded:**
  - Output: the recorder only looks for the screen switch and keeps the last 8 bytes for a split one. Nothing else of the output is kept anywhere.
  - Keys typed while the terminal does not echo: the helper reports echo off before the prompt's output reaches the person, and any line with a key typed while echo is off is dropped whole, Enter included.
  - Secret values: every line, typed or ran, goes through the logs cleaner (`variables.CleanerFor`). That covers the part's own secret values and those of its linked databases (in their encoded forms) plus common secret shapes such as `PASSWORD=...`. A server terminal uses the secrets of every part on that server. If the secrets cannot be loaded, the line is recorded without its text ("[line not shown: ...]"), never unmasked.
- **Who may run a stopped command anyway:** not part of this task (task 4).

## Where main differs from the plan

- The plan's `TestUpArrowRecordedAsKeys` expects "(recalled line)" plus typed edits; the recorder also clears what was typed before the arrow, since the recalled line replaces it on screen.
- Ctrl+W and Ctrl+C are handled too (the plan names printable, Backspace, Ctrl+U and Enter).
- The hook-stopped notice is its own action name, `terminal.hook-stopped`, so it is easy to find in Activity.
- The control server's `Manager` takes the secrets box (`Manager.Box`) to load the cleaner.

## Tests

`internal/terminals/record_test.go`: `TestLineAsTypedRecorded`, `TestBackspaceApplied` (Backspace, Ctrl+U, Ctrl+W, Ctrl+C), `TestUpArrowRecordedAsKeys` (Review Focus 3), `TestNoEchoNotRecorded` (Review Focus 2: `passwd`), `TestSecretValueMasked` (both records), `TestRanFromHook`, `TestHookQuietNoticeOnce` (and never in sh), `TestFullScreenOnlyStartLine` (switch split across frames), `TestOutputNeverRecorded`, `TestServerTerminalHidesEveryPartsSecrets`.
