# 0025: An AI asks, and a person decides

Date: 2026-12-26. Issues: #2452, #333, #334. Built for 3.2.0.

Status: decided by the owner on 2026-12-26, on the drawing `redesign/3-2-0-ai`.

## What was decided

The assistant and AI clients (MCP) may ask for almost everything a person can do. **Every change waits for a person**, whatever its risk. The design (section 5.10) has three autonomy modes, with "Fix safe things, ask for the rest" as the default. 3.2.0 has only "Always ask first"; the others can come once asking has proved itself.

## How it works

- `internal/airequests` holds a **catalogue** of changes in an AI's own terms (app and part names, not ids). What an AI may never do is not in it. `minRole` refuses a plan that reaches an action marked `RiskNeverAI`, an instance-level one or a person's own, so a mistake in the catalogue fails instead of running.
- A request is worked out by Stackstead into rows (from, to), effects, warnings, undo and **steps**, each an ordinary action. The AI's own words are shown only as "why".
- Approving runs the steps **as the person who approves**, through `actions.Registry.Execute`. Their role is checked again and Activity is written by the same code as for the dashboard. Asking is checked as the person the AI acts for, so an AI cannot ask for more than its person may do.
- **What was shown is what runs.** On approval the plan is worked out again. If it differs, the new one is saved and shown, and nothing runs.
- **Undo** runs each step's own undo. It first works the request out again and goes on only when everything is still as the request left it.
- When a step fails, the steps before it are undone where they can be, and the request names those that stay.

## Secrets and values

A request can hold variable values, so what it asks, its plan and its undo are sealed with the master key. A secret the person types goes from the approval into the action and is never stored with the request. The AI is told a request's rows without the present value of a variable: it may read names, not values.

## One set of tools

MCP and the assistant share four tools: `list_changes`, `request_changes`, `get_request` and `withdraw_request`. One tool per change would add over thirty to every client's list, and a plan of several changes would need another tool anyway. The assistant's earlier suggestions (memory, restart, roll back) are gone: they are requests like any other.

## Commands and questions

Running a command inside an app and reading a database are off until an admin turns them on. A command opens a terminal session of the person who approved it, and is refused when `internal/danger` says nothing undoes it. The rule that an AI opens no terminal stands: it can only ask for one exact command.

## Signing in with the browser

OAuth 2.1 as the Model Context Protocol asks: metadata at `/.well-known/oauth-protected-resource/mcp` and `/.well-known/oauth-authorization-server`, dynamic registration of public clients, PKCE with S256 required, codes that work once for five minutes, access tokens of an hour, and refresh tokens that change at each use. A connection is a row of `api_tokens`, so it is listed, narrowed and cut off like a key.

- An old refresh token used more than a minute after its successor was given ends the connection: it was copied. Within the minute it still works, so a lost answer does not disconnect anyone.
- Client ID Metadata Documents are not supported: they would have the control server fetch an address a stranger names. Registration covers today's clients.
