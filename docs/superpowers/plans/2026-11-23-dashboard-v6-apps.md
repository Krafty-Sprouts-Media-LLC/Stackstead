# The v6 dashboard, part 3: Apps and one app's Overview — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The Apps list and one app's page (its header, tabs and Overview, with each part opening in place) become v6's; the old projects list and project page are deleted in the same change.

**Architecture:** One new read, `GET /api/v1/workspaces/{ws}/projects/{id}/map`, serves what nothing serves yet: an app's parts in one environment with their state, port, whether visitors reach them, memory and CPU now, and which part reaches which (from `database_links`). The pages are assembled from the v6 pieces (Section, Problem, Figures, Meter, Go, appHue) plus three new ones: the parts map, the part panel that opens in place, and the app header with its tabs. Tabs whose v6 version is not built yet link to today's sections of the service or project (Deployments, Logs, Metrics, Terminal, Variables, Domains, Settings), and turn v6 one release at a time after this.

**Tech Stack:** Go, React 19, TanStack Query and Router, Tailwind 4, vitest.

**Spec:** `docs/superpowers/specs/2026-11-23-dashboard-v6-design.md` (section 4, the model). The look: `redesign/v6/views/apps.js` (`VIEWS.apps`, `VIEWS.app`, `partsMap`, `partDetail`, `tabOverview`), and `redesign/v6/views/environments.js` for the switcher (drawn; built when environments' tab lands).

## Global Constraints

- On screen: **app** (a project) and **part** (a service or a database). Addresses stay `/w/$ws/projects/...` until every tab is v6; then `/apps/...` with redirects (spec 4).
- v6 files: tokens only, no `components/kit`, no arbitrary values, no palette colours (the drift guard).
- No made-up numbers or wires: a part with no sample says so; a wire is drawn only for a real link (a `database_links` row, or a part reached by visitors through a domain).
- The old screens this replaces are deleted in the same commit their v6 version lands: `routes/projects/ProjectsPage.tsx`, the Services section of `routes/projects/ProjectPage.tsx` (its other sections stay until their tabs land). Parity: `/w/$ws/projects` and `/w/$ws/projects/$id` turn `v6`.

## Review Focus

1. **An app with several environments:** the page shows production (or the first) and says which; it must not mix parts of two environments in one map.
2. **A part never deployed** (status `new`): drawn, marked "Not deployed yet", no wires from samples it does not have.
3. **A developer limited to some apps** sees only theirs in the list, and gets "not found" for others' maps (the read's scoping).
4. **An app with ten or more parts:** the map stays readable (layers wrap; on a phone the map becomes the list below it).
5. **A database linked to an app in another environment** (should not happen, but rows exist): drawn only when both ends are in the environment shown.

---

### Task 1: The app map read

**Files:** Create `internal/api/app_map_handlers.go`, `internal/api/app_map_handlers_test.go`; modify `internal/api/router.go`.

- Produces `GET /api/v1/workspaces/{ws}/projects/{id}/map?env=<environmentId>` (any member who sees the project; 404 otherwise; env defaults to the environment named production, else the oldest):
  `{ environment: {id, name, serverId, serverName}, environments: [{id, name}], parts: [{ id, name, kind: 'app'|'database', status, port, public, domains: [string], memBytes, limitBytes, cpuPct, reaches: [partId] }] }`
  - `public`: the part has at least one domain (the table the Domains section reads).
  - `memBytes`/`limitBytes`/`cpuPct`: the newest container sample of the last 5 minutes, else 0 and `cpuPct` null.
  - `reaches`: the database ids linked to this part in `database_links`, both ends in this environment.
- [ ] Tests first: `TestAppMapParts` (two parts, one linked database: shape, reaches, public from a domain), `TestAppMapDefaultEnvironment` (production chosen over an older staging), `TestAppMapNoSamples` (status new: zeros, cpu null), `TestAppMapHiddenProject` (developer on another project: 404), `TestAppMapLinkAcrossEnvironments` (a link to a database in another environment is not drawn). Run, see them fail, implement, see them pass; `go test ./internal/api -run TestAppMap -p 1`; golangci-lint.
- [ ] Commit `feat(api): an app's map: its parts, their state and what reaches what`.

### Task 2: v6 pieces for an app

**Files:** Create `web/src/v6/app/parts-map.tsx`, `web/src/v6/app/part-panel.tsx`, `web/src/v6/app/app-header.tsx`, `web/src/v6/app/pieces.test.tsx`; `web/src/api/app-map.ts` (`AppMap` type, `appMapQuery(ws, id, env?)`, refetch 15 s).

- `PartsMap({ map, selected, onSelect })`: v6 `partsMap`: zones (Internet, Runs its code, Keeps its data), a node per part with its icon, name, state dot and "412 MB of 512 MB, 7% CPU" (or "Not deployed yet"), wires as SVG curves from Visitors to public parts and from each part to what it reaches; a failing part's wires red; selecting a node dims what it does not touch. Below 760 px it renders only the list (the same nodes as rows). Nodes are buttons (`aria-pressed`).
- `PartPanel({ ws, part, app })`: v6 `partDetail`: the part's name, tech, state; CPU and memory now with a meter; its internal address `name:port` with Copy; links "Logs", "Terminal", "Settings" to today's service or database section pages; close.
- `AppHeader({ ws, app, tab })`: the app tile (appHue), name, state ("Running, 1 part needs you"), its address (first domain of a public part), the server, the last deploy; Deploy (today's deploy dialog) and More; the tabs Overview, Deployments, Metrics, Logs, Terminal, Variables, Domains, Settings, Stackstead way — Overview is v6; the rest link to today's pages for its first public part (or the project's section where one exists).
- [ ] Tests first (`pieces.test.tsx`): the map draws a wire Web→PostgreSQL for a `reaches`, none without; a public part gets the Visitors wire; a `new` part reads "Not deployed yet"; selecting a node sets `aria-pressed`; the header's Deployments tab links to `/w/w1/services/<web>/deployments`; the panel's Copy button carries `name:port`.
- [ ] Commit `feat(web): v6 pieces for an app: the parts map, a part in place, the header`.

### Task 3: Apps and one app's Overview

**Files:** Create `web/src/v6/apps/AppsPage.tsx`, `web/src/v6/apps/AppPage.tsx`, `web/src/v6/apps/apps.test.tsx`. Modify `web/src/router.tsx` (`/w/$ws/projects` → AppsPage; `/w/$ws/projects/$id` → AppPage), `web/src/v6/parity.ts`. Delete `web/src/routes/projects/ProjectsPage.tsx` (keep `NewProjectDialog` by moving it to `routes/projects/NewProjectDialog.tsx`, still used by the New menu) and the services part of `ProjectPage.tsx` (the page stays for `/$section` until its tabs land); move their still-valid tests.

- **Apps** (v6 `VIEWS.apps`): "N apps, M parts. Each app is everything it needs to run."; Add an app; a search box; filters All / Needs you (from today's attention rules per app); one line per app: tile, name, state, its parts with dots, server, last deploy.
- **One app, Overview** (v6 `tabOverview`): what needs you for this app (Problem rows), the parts map with the part panel in place, and a facts column: its address (with "Add your own domain" → today's Domains), code (repository, deploy on push), server and memory set aside, backups (last run from `runsQuery` filtered to its parts), variables count, the Stackstead way (its notes) with a link.
- An empty app (no parts): "Nothing in this app yet" with Add a part (today's New service dialog) and Add an app from a repository.
- [ ] Tests first: the list's sentence and lines; Needs you filters; the Overview shows the map and opens a part in place; an app with two environments shows production and names it; a developer gets "not found" for an app they cannot see; the empty app.
- [ ] `npm run check && npm run typecheck && npm test`; the browser in light, dark and 390 px; pictures `redesign/shots/web-v6-apps*.png`, `web-v6-app*.png`.
- [ ] Commit `feat(web): Apps and one app's Overview are v6's`; CHANGELOG Unreleased.
- [ ] Final review (fresh reviewer); critical and important fixed with tests; minors filed as one issue.
