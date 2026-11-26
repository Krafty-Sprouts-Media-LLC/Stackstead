# Phase 9, terminals, task 6: terminals can be switched off for a server

Issue #524 (part of #518). Design: `docs/superpowers/specs/2026-11-26-phase-9-terminals-design.md`, Server Settings. Plan: `docs/superpowers/plans/2026-11-26-phase-9-terminals.md`, Task 6.

## What it does

- **The action `server.terminals.set`** (owners only, risk high) saves `servers.terminals_on`, who switched it (`terminals_changed_by`) and when (`terminals_changed_at`). These columns came with task 2's migration 00050, so this task adds no migration.
- Activity says "Switched terminals off for apps-01. Its terminal and every app's terminal on it closed." or "Switched terminals on for apps-01."
- **Off ends every open session on the server** once the change is saved. This covers the server's own terminal and each app's terminal, for everyone, owners too. The new hook `ActionDeps.OnTerminalsOff` calls `terminals.Manager.ServerOff`, which ends them with reason `off`. The browser shows "Terminals were switched off for apps-01, so the session ended."
- **New terminals are refused** by task 2's check: "Terminals are off for apps-01 (owner@example.com, 26 Nov 2026 08:00 UTC). An owner can switch them on in the server's Settings."
- **The API:** `PUT /api/v1/workspaces/{ws}/servers/{id}/terminals` takes `{"on": false}`. A missing `on` is a 422. The server's JSON gains `terminalsOn`, plus `terminalsChangedBy` and `terminalsChangedAt` once someone has switched it.
- **Settings, Security:** "Terminals on this server", a switch, with the drawn tip "Off closes the server's terminal and every app's terminal on it, for everyone, owners too." Anyone below owner sees On or Off and the reason "Only owners switch terminals." The line is in Security, the section beside the firewall and SSH sign-in. The drawing shows it only as "server's Settings".

## How it keeps the design's rules

- **Who may open:** owners only may switch it (`MinRole: owner`, checked by the registry). With terminals off, no one may open a terminal on the server or its apps, owners included. Switching off ends open sessions after the commit, so a refused change ends nothing.
- **Which user it runs as:** unchanged.
- **What is never recorded:** unchanged. The switch records only the server's name, who switched it and when.
- **Who may run a stopped command anyway:** unchanged. A session ended by the switch has no held line left to run.

## Where main and the plan differ

- The plan names `web/src/routes/servers/server.test.tsx` for the web test. On main, the server's Settings tests are in `builds.test.tsx`, so the new tests are there.

## Tests

- `internal/servers/terminals_test.go`:
  - Viewer, developer and admin are refused.
  - Off saves who switched it and when, calls the hook once, and records Activity.
  - On again ends nothing.
  - Another workspace's server is not found, and a missing answer is refused.
- `internal/terminals/terminals_test.go`, `TestServerOffEnds`: an owner's session ends with reason `off` and the design's sentence.
- `internal/api/server_handlers_test.go`, `TestServerAPI_Terminals`:
  - The server says terminals are on, then off with who switched them.
  - A missing `on` is a 422, and an admin gets a 403.
- `web/src/routes/servers/builds.test.tsx`:
  - An owner switches terminals off, with the tip.
  - An admin sees the line read-only.
