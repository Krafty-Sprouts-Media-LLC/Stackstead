# Phase 9, terminals, task 2: the control server relays a terminal

Issue #520 (part of #518). Design: `docs/superpowers/specs/2026-11-26-phase-9-terminals-design.md`, sections 4, 5.1 and 5.2. Plan: `docs/superpowers/plans/2026-11-26-phase-9-terminals.md`, Task 2.

## What it does

- `GET /api/v1/workspaces/{ws}/terminals?app={project}&env={environment}&part={name}` (or `?server={id}`), plus optional `copy`, `cols`, `rows`, upgraded to a WebSocket. The browser sends `input`, `resize` and `end`; it gets `opened` (copy, of, as, closesAfter), `output`, and last `closed` (reason and words).
- `internal/terminals`: the sessions. `Manager.Open` checks the person, records the action `terminal.open`, asks the helper on its existing connection (task 1's `termOpen`) and waits up to 20 seconds for `termOpened` or the helper's reason. Output is passed on whole characters only (a character split across frames waits for its other half).
- Limits: 15 minutes without input, 4 hours at most, 3 open at once per person.
- Every 5 seconds, each open session is checked again as things are now: the person's role (lowered or removed), whether they can still see the app, the server's switch, whether the server was removed, and whether its helper is connected. One that fails ends with the matching sentence.
- When a helper's connection ends, the hub says so (`fleet.Deps.OnGone`) and every session on that server ends at once (Review Focus 4).
- Storage (migration 00050): table `terminal_sessions (id, workspace_id, user_id, kind, service_id, server_id, copy, opened_at, ended_at, end_reason)`; `servers.terminals_on` (default on), with `terminals_changed_by` and `terminals_changed_at` for the "who, when" of task 6.

## How it keeps the design's rules

- **Who may open:** an app terminal needs developer or above and an app the person can see (`services.Get`, which applies project access); a server terminal needs owner. Checked when it opens and every 5 seconds after. Only a person signed in to the dashboard opens one: the route takes a session cookie only (an `Authorization` header is ignored, so access tokens get 401), and `Open` also refuses any call with a key scope or from the assistant or MCP. The WebSocket's Origin must be the dashboard's own.
- **Which user it runs as:** decided on the server by the helper (task 1); the control server never sends a user.
- **What is never recorded:** output is never stored. Only the open and the close are recorded here (lines come in task 3). The session row has no input or output.
- **Who may run a stopped command anyway:** not part of this task (task 4).

## Where main differs from the plan

- The plan has the refusals as HTTP errors (`TestViewerCannotOpenApp` 403). A browser cannot read the body of a refused WebSocket handshake, so it could not show the design's sentence. So a request that is signed in and names a real target upgrades, then answers `{"type":"closed","reason":...,"words":...}`. A missing session is still 401, an unknown target 404, and a foreign Origin 403 before the upgrade.
- Close reasons, besides the plan's `idle|limit|end|server|off|access|no-shell|old-helper`: `exited` (the shell exited), `stopped` (nothing running), `failed` (the helper could not start it), `too-many` (a fourth terminal) and `page` (the page closed). Each has the design's sentence where the design gives one.
- "Every close goes through an action": the close cannot be an action of its own, because a session whose person was removed or lowered must still be closed and recorded. It is recorded as a follow-up of `terminal.open` (`actions.Followup`, as clearing a build cache is), with the session id, reason and length in its details, and its row in `terminal_sessions` is updated by the terminals package.
- The hub had no "connection ended" callback; added `fleet.Deps.OnGone`.
- `Manager.Open` takes the action registry and the call, not an actor alone, so the open is an action with the person's own Activity record.

## Tests

- `internal/terminals/terminals_test.go` (fake helper, fake clock): `TestViewerCannotOpenApp`, `TestDeveloperCannotOpenServer`, `TestTokenCannotOpen`, `TestIdleClosesAfter15Minutes`, `TestFourHoursAtMost`, `TestThreeAtOncePerPerson`, `TestRoleLoweredEnds`, `TestRemovedEnds`, `TestRightsCheckedOnTheirOwn`, `TestServerOffRefusedAndEnds`, `TestOldHelperSaysUpdate`, `TestDisconnectedServerSaysSo`, `TestServerGoneEnds`, `TestHelperReasonsBecomeWords`, `TestOpenAndCloseInActivity`, `TestOutputKeepsCharactersWhole`.
- `internal/api/terminal_handlers_test.go`: `TestTerminal_OpensAndRelays`, `TestTerminal_ViewerRefusedWithWords`, `TestTerminal_TokenCannotOpen`, `TestTerminal_OriginChecked`.
- `internal/fleet/hub_test.go`: `TestConnect_OnGoneWhenTheConnectionEnds`.
