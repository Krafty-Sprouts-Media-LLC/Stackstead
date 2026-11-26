# Phase 9 Terminals: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A terminal inside an app's running part and on a server, over the helper's existing connection, with every line recorded, dangerous commands stopped first, sessions that end by themselves, and a per-server off switch.

**Architecture:** The browser opens a WebSocket to the control server; the control server relays bytes to the helper as a stream on its existing connection, built like database tunnels (`internal/fleet/tunnel.go`, `internal/agent/tunnel.go`, binary frames tagged with a stream id). The helper runs `docker exec` with a TTY (app) or a PTY shell as the `stackstead` user (server). The control server records lines, checks the danger list, enforces limits and rights.

**Tech Stack:** Go 1.27, coder/websocket (already used), moby client (exec), creack/pty or an equivalent for the host shell, pgx v5, goose, React 19, xterm.js 6 with fit, web-links, search and clipboard add-ons, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-26-phase-9-terminals-design.md` (approved 2026-11-26). Drawing: `redesign/compare-phase9-terminal-v1.html` (right-hand side) on `redesign/v6`.

## Global Constraints

- Nothing opens on a server: terminals ride the helper's existing connection.
- An app terminal runs as the image's own `USER` for every role (root when the image names none). A server terminal runs as `stackstead` (docker group, no password, no sudo).
- App terminal: developers and up, in apps they can see. Server terminal: owners only. Access tokens cannot open terminals.
- 15 minutes without input closes a session; 4 hours at most; 3 open at once per person.
- Every open, close, line, "run anyway" and switch change is in Activity (flat entries; a line names its session). Output is never recorded. Lines typed while the terminal does not echo, and values of the app's secret variables, are never recorded.
- Run it anyway: on a production copy, owners and admins only; elsewhere, anyone who opened the terminal.
- No new pages, no redirects; the server switch uses the settings engine. Web type-check with `npx tsc -b`.
- Migrations take the next free number when the task starts.
- One PR per task; merge it yourself on green CI and a clean self-review (AGENTS.md). Report per task in `docs/notes/phase-9-terminals/NN-<task>.md`; screenshots in the PR description.

## Review Focus

1. A person whose role is lowered, who is removed, or whose server's terminals are switched off while a session is open: the session ends within seconds with the right sentence.
2. A password typed at a prompt (`passwd`, `psql \password`, `sudo` refusing): not in Activity.
3. A dangerous command recalled with the up arrow, or split over two SQL lines: the as-typed record still shows it, and the guide says the check can be beaten.
4. The helper or the browser drops mid-session: the exec or shell on the server ends, the stream is freed, and Activity records how it ended.
5. A helper older than this release: "Update this server's helper to use terminals", never a hang.

---

### Task 1: The helper runs a terminal stream

**Files:**
- Modify: `proto/apps.go` (messages), `internal/agent/run.go` (wire them)
- Create: `internal/agent/terminal.go`, `internal/agent/hostuser.go`
- Test: `internal/agent/terminal_test.go`, `proto/proto_v2_test.go`

**Interfaces:**
- Produces: `proto.TypeTermOpen`, `TypeTermResize`, `TypeTermClose`, `TypeTermEcho`; `proto.TermOpen{StreamID uint32; Kind string /* part, server */; ServiceID string; Copy int; Client string /* shell, psql, redis-cli */; Cols, Rows int}`; `proto.TermResize{StreamID uint32; Cols, Rows int}`; `proto.TermClose{StreamID uint32; Reason string}`; `proto.TermEcho{StreamID uint32; On bool}` (helper → brain when the terminal's echo turns on or off); `proto.TermCommand{StreamID uint32; Line string}` (helper → brain, from the bash hook). Data uses `proto.EncodeFrame`.
  `proto.HelperCaps.Terminals bool` in hello (older helpers lack it).

- [ ] **Step 1:** Failing tests with a fake exec driver: `TestTermOpenRunsAsImageUser` (exec user = image config `User`; empty → root); `TestTermPicksBashThenSh`; `TestTermNoShellSaysSo` (close reason `no-shell`); `TestTermDatabaseRunsPsql` (as the app's database user); `TestTermRedisRunsCli`; `TestTermResize`; `TestTermCloseEndsExec`; `TestTermBrainDropEndsAll` (Review Focus 4); `TestTermEchoReported` (echo off → `TermEcho{On:false}`); `TestTermBashHookSendsCommand` (`ls -la` run in bash → `TermCommand{Line:"ls -la"}`); `TestHostUserMadeOnce` (user `stackstead`, in group docker, no password, idempotent).
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement. Echo is read from the exec's terminal (`/proc/<pid>/fd/0` termios). The bash hook is a `trap '...' DEBUG` installed through `--rcfile` that writes each command to a side file descriptor the helper reads.
- [ ] **Step 4:** Run: `go test ./internal/agent/... ./proto/`. PASS.
- [ ] **Step 5:** Commit `feat(agent): run a terminal stream`.

### Task 2: The control server relays a terminal

**Files:**
- Create: `internal/terminals/terminals.go` (sessions, limits, rights), `internal/api/terminal_handlers.go`, `internal/db/migrations/000NN_terminals.sql`
- Modify: `internal/fleet` (route terminal frames and messages like tunnels), `cmd/brain/serve.go`
- Test: `internal/terminals/terminals_test.go`, `internal/api/terminal_handlers_test.go`

**Interfaces:**
- Consumes: Task 1's messages.
- Produces: `GET /api/v1/workspaces/{ws}/terminals?app={id}&part={name}&env={id}` or `?server={id}` upgraded to a WebSocket. Browser → server text messages `{"type":"input","data":"..."}`, `{"type":"resize","cols":..,"rows":..}`, `{"type":"end"}`, `{"type":"runAnyway"}`, `{"type":"leave"}`; server → browser `{"type":"output","data":"..."}`, `{"type":"opened","copy":1,"of":2,"as":"root","closesAfter":900}`, `{"type":"stopped","words":"...","canRun":true}`, `{"type":"closed","reason":"idle|limit|end|server|off|access|no-shell|old-helper","words":"..."}`.
  Table `terminal_sessions (id, workspace_id, user_id, kind, service_id, server_id, copy, opened_at, ended_at, end_reason)`; `servers.terminals_on boolean not null default true`.
  `terminals.Manager.Open(ctx, actor, target) (*Session, error)`, `Manager.EndWhere(func(*Session) bool, reason string)`.

- [ ] **Step 1:** Failing tests: `TestViewerCannotOpenApp` (403); `TestDeveloperCannotOpenServer` (403); `TestTokenCannotOpen`; `TestOriginChecked`; `TestIdleClosesAfter15Minutes` (fake clock); `TestFourHoursAtMost`; `TestThreeAtOncePerPerson` (fourth refused with words); `TestRoleLoweredEnds` and `TestRemovedEnds` within 5 seconds (Review Focus 1); `TestServerOffRefusedAndEnds`; `TestOldHelperSaysUpdate` (Review Focus 5); `TestDisconnectedServerSaysSo`; `TestOpenAndCloseInActivity` (open names part and copy; close names reason and length).
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement. Rights are checked on open and every 5 seconds while open.
- [ ] **Step 4:** Run: `go test ./internal/terminals/ ./internal/api/ ./internal/fleet/`. PASS.
- [ ] **Step 5:** Commit `feat: the control server relays a terminal`.

### Task 3: Every line in Activity

**Files:**
- Create: `internal/terminals/record.go`
- Modify: `internal/terminals/terminals.go`
- Test: `internal/terminals/record_test.go`

**Interfaces:**
- Consumes: Task 1's `TermEcho`, `TermCommand`; Task 2's sessions; the logs cleaner (`variables.CleanerFor`).
- Produces: Activity entries `terminal.line` (details: session id, `typed` or `ran`, the masked line) and `terminal.hook-stopped` ("Recording of the commands that ran stopped in this session; lines as typed are still recorded.").

- [ ] **Step 1:** Failing tests: `TestLineAsTypedRecorded` (input `ls\r` → typed "ls"); `TestBackspaceApplied` (`lsx\x7f\r` → "ls"); `TestUpArrowRecordedAsKeys` (recorded as "(recalled line)" plus any typed edits; the bash `ran` entry shows the real command); `TestNoEchoNotRecorded` (Review Focus 2: echo off, `secret\r` → nothing); `TestSecretValueMasked`; `TestRanFromHook`; `TestHookQuietNoticeOnce` (bash session, input lines arrive but no `TermCommand` for 3 lines → one `terminal.hook-stopped`); `TestFullScreenOnlyStartLine` (after `vim`, keys are not split into lines until it exits); `TestOutputNeverRecorded`.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement a small line editor over the input bytes (printable, backspace, Ctrl+U, Enter; escape sequences for arrows mark the line as recalled). Full-screen: the alternate screen switch in the output (`\x1b[?1049h`/`l`).
- [ ] **Step 4:** Run: `go test ./internal/terminals/`. PASS.
- [ ] **Step 5:** Commit `feat(terminals): every line in Activity`.

### Task 4: Dangerous commands are stopped first

**Files:**
- Create: `internal/terminals/danger.go`
- Modify: `internal/terminals/terminals.go`, `internal/agent/terminal.go` (the bash hook holds and asks)
- Test: `internal/terminals/danger_test.go`

**Interfaces:**
- Produces: `terminals.Dangerous(line string, ctx DangerContext) (words string, ok bool)` with `DangerContext{Client string; Volumes []VolumeRef /* name, path, size */; AppDir string}`; action `terminal.run-anyway` (risk high), allowed for owners and admins on a production copy, for the session's opener elsewhere.

- [ ] **Step 1:** Failing tests, a table: stopped: `rm -rf /`, `rm -rf /app/storage` (a volume's path → words name the volume and size), `rm -r /app`, `find /app/storage -delete`, `mkfs.ext4 /dev/sda1`, `dd if=x of=/dev/sda`, `reboot`, `shutdown -h now`, `docker volume rm x`, `docker system prune -a`, `docker compose down -v`, `DROP DATABASE app;`, `drop table users`, `TRUNCATE orders`, `DELETE FROM users;`, `UPDATE users SET a=1;`, `FLUSHALL`, `CONFIG SET dir /tmp`. Not stopped: `rm file.txt`, `rm -rf /tmp/x`, `DELETE FROM users WHERE id=1;`, `UPDATE users SET a=1 WHERE id=2;`, `docker ps`, `ls -la`, `SELECT 1;`. Then: `TestHeldEnterNotForwarded`; `TestRunAnywayForwardsOnceAndRecords`; `TestDeveloperCannotRunAnywayOnProduction` (box words "Only an owner or admin can run this on production.", `canRun:false`); `TestDeveloperCanRunAnywayOnStaging`; `TestBashHookHolds` (the command does not run until the answer).
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement. Patterns are plain data with their words; case-insensitive for SQL and Redis.
- [ ] **Step 4:** Run: `go test ./internal/terminals/ ./internal/agent/...`. PASS.
- [ ] **Step 5:** Commit `feat(terminals): dangerous commands are stopped first`.

### Task 5: The terminal on screen

**Files:**
- Create: `web/src/components/terminal/Terminal.tsx` (xterm with fit, web-links, search, clipboard), `web/src/components/terminal/useTerminal.ts` (the WebSocket)
- Modify: `web/src/routes/apps/AppSection.tsx` (the app Terminal tab), `web/src/routes/servers/ServerSection.tsx` (the server Terminal tab), `web/package.json` (xterm 6 and add-ons)
- Test: `web/src/components/terminal/terminal.test.tsx`, `web/src/routes/apps/terminal.test.tsx`, `web/src/routes/servers/terminal.test.tsx`

**Interfaces:**
- Consumes: Task 2's WebSocket messages; Task 4's `stopped`.

- [ ] **Step 1:** Failing tests (xterm mocked where needed): the app tab shows the part switch with running parts only and the sentence "Opens inside the running part, on apps-01. Everything typed is in Activity. Files changed here go at the next deploy." (without the last sentence for a database or Redis part); the bar "Connected · closes after 15 minutes without input" and End; End sends `end`; each `closed` reason shows its sentence from the design (section 4); a part with no shell shows "This image has no shell (common for small images). Logs and Explain still work."; no running part shows "Nothing is running, so there is nothing to open a shell in."; a `stopped` message shows the box "Stopped before it ran" with Run it anyway and Leave it, or only Leave it and the production words when `canRun` is false; the server tab shows the warning "This is the server itself, under every app on it. What you do here goes around Stackstead, and nothing undoes it. Owners only." and is not offered to non-owners; pasting more than 5 lines asks first; after a reload, "The session ended when the page closed. Open a new one."
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement to the drawing's right-hand side. Copy and paste as the design, 5.6.
- [ ] **Step 4:** Run in `web/`: `npx tsc -b && npx biome check src && npx vitest run`. PASS.
- [ ] **Step 5:** Commit `feat(web): terminals`.

### Task 6: Terminals on this server

**Files:**
- Modify: `internal/servers/actions.go` (action `server.terminals.set`, owners only), the server Settings lines (`web/src/routes/servers/`)
- Test: `internal/servers/servers_test.go`, `web/src/routes/servers/server.test.tsx`

**Interfaces:**
- Consumes: Task 2's `servers.terminals_on` and `Manager.EndWhere`.

- [ ] **Step 1:** Failing tests: only owners may change it; off ends every open session on that server (reason `off`) and new ones are refused with "Terminals are off for apps-01 (<who>, <when>)."; the Settings line "Terminals on this server" with the tip "Off closes the server's terminal and every app's terminal on it, for everyone, owners too."; Activity records the change.
- [ ] **Step 2:** Run: FAIL.
- [ ] **Step 3:** Implement on the settings engine.
- [ ] **Step 4:** Run Go and web checks. PASS.
- [ ] **Step 5:** Commit `feat: terminals can be switched off for a server`.

### Task 7: Guide, changelog and the acceptance list

**Files:**
- Create: `docs/site/src/content/docs/terminals.md`, `docs/notes/phase-9-terminals/07-guide-and-changelog.md`
- Modify: `CHANGELOG.md` under [Unreleased], the guide's index

- [ ] **Step 1:** Guide: opening one, which user it runs as, what is recorded and never recorded, the danger check (a guard, not a wall: it can be beaten, the record still shows it), Run it anyway on production, limits, switching terminals off, copy and paste keys.
- [ ] **Step 2:** CHANGELOG: Added; "Before you update": helpers update themselves; a server whose helper has not updated says so on its Terminal tab.
- [ ] **Step 3:** Open the issue "Phase 9 terminals: acceptance (owner, on a real server)": open a web part's terminal and run `ls`; see it in Activity; type a password at a prompt and see it is not there; `rm -rf` on a volume path is stopped; as a developer on production Run it anyway is not offered; leave it 15 minutes and it closes; open the server terminal as owner and see the warning; switch terminals off and see open sessions end.
- [ ] **Step 4:** Commit `docs: terminals`.
