# The new frame: the redesign built into the dashboard (design)

Date: 2026-11-16. Owner's decisions: "New frame first" (before Phase 4), then option B, "B, dive in": the frame and every screen Phases 1 to 3 built are rebuilt to the redesign, showing only what exists. Issue #224 (the frame and Home), with #228 (search and the New menu) and the merge pass #223.

## Why

The redesign (`redesign/v3/`, drawn piece by piece and approved by the owner) replaces demo v4's look. Phase 4 onwards adds many screens. Building the frame first means every later screen goes straight into the redesign, and nothing is built twice. The dashboard today is demo v4's look on shadcn/ui (decision 0007): it looks like neither the drawings nor what Phase 4 will need.

## Goals

1. **The frame** from `redesign/v3/shell.js` and `system.css`:
   - a left sidebar with the platform's menu (Home and Activity; Apps; Infrastructure; later groups as their phases arrive), with counts in the menu;
   - inside a thing (a service, a database, a project, a server, Settings) the platform menu folds to an icon strip that slides out on hover or with the bar's button, and the thing's own sections take the sidebar, each section with its own address;
   - a slim top bar: where you are, what is deploying now, the account menu with the theme;
   - "Find anything" (Ctrl K, ⌘K on a Mac) and "New" in the sidebar.
2. **The look** from `redesign/v3/system.css`: its colour tokens (light and dark), type, spacing and radius, as the dashboard's theme. Colour only for state.
3. **Every page in the redesign's order:** a title row (kind tile, name, state pill, one sentence that says how it is); what needs attention, as short issues with one action each; numbers; then lists. Copy in plain words, no em dashes (AGENTS.md).
4. **Every built screen redrawn** to its redesign page, with the sections below.
5. **Home** in the agreed order, with only the blocks that have data now.
6. **Find anything and the New menu** with the five additions the owner agreed on #228, as far as Phases 1 to 3 have the data.
7. **The read endpoints these need:** a workspace search, the workspace's deployments, and a deployment's commit message.

## Non-goals

- Anything a later phase brings: backups, alerts and the bell, uptime, metrics and logs for everything, the assistant and approvals, terminals, templates, connections beyond GitHub, service metrics, storage and workers pages. Their menu items and sections are **not shown** until their phase builds them (the dashboard's rule: an entry that leads nowhere is a broken state).
- No sample data, no placeholders for missing data, no "coming soon".
- No change to how deploys, builds or the helper work. The Go changes are read endpoints and one stored field.
- The phone pass (it follows the redesign's own phone pass).

## Anti-goals

- A dashboard that looks like the drawings but says less than today: every fact a built screen shows today stays reachable, in its redesign place.
- Tabs inside a thing. The thing's sections are in the sidebar.
- Hidden behaviour: a risky act from search or New opens the same dialog it has on its page.

## Constraints

- Stack stays: React 19, TanStack Router and Query, shadcn/ui on Base UI, Tailwind 4, Vite, Biome, vitest with Testing Library and `test/app.tsx`'s `mockApi`/`renderAt` (decision 0007). Lucide icons, as the drawings use.
- Phase 1 to 3 Global Constraints apply (one write path through `actions.Registry.Execute`; workspace and project scoping with "not found" across them; `message` and `detail`; source comments on every file and export).
- Roles: viewer, developer, admin, owner (`workspace.ts` `atLeast`); instance admin from `useMe`.
- Search never returns a variable's value or a secret, and returns only what the person may see.
- Commit every task on main; push only when the owner asks; one GitHub issue per task with a `status:` label.

## Approaches

- **A. Re-house the screens** in the new frame, keeping their content and layout: about half the work, but the dashboard looks like neither design until each phase touches it. Not chosen.
- **B. Redraw every built screen to the redesign** (chosen by the owner): the frame plus each screen in the redesign's order, showing only what exists.
- **Theme:** chosen: put `system.css`'s tokens into the existing Tailwind and shadcn theme (`styles.css`), and rebuild `components/kit.tsx`'s parts to the redesign's parts. Not chosen: importing `system.css` as a second stylesheet (two systems, class clashes such as `.hint` and `.svc` met in the drawings).

## The frame

**Platform menu** (from `redesign/v3/shell.js` AREAS, only what exists):
- Home; Activity.
- Apps: Projects; Deployments (new: every deployment in the workspace), with the number running.
- Infrastructure: Servers.
- Settings and the person at the foot; the control server's state above them ("control-01 healthy").
- No Databases item: the redesign puts databases in their project. `/databases` keeps working as a list reached from search and New.

**A thing's sections** (from shell.js THINGS after the merge pass, only what exists), each its own route:

| Thing | Sections now | Built from |
|---|---|---|
| Service | Overview, Deployments, Logs, Runs (scheduled only, shown as "Scheduled runs"); Setup: Source & build, Environment variables, Domains & routing, Reaching it (health check, port, internal address, published ports), Resources & copies, Deploy behaviour, Danger zone | `ServicePage` tabs and `SettingsTab` sections |
| Database | Overview (with Connect), Settings (version and upgrade as a panel, tunnel access, Redis) | `DatabasePage` tabs |
| Project | Services, Shared variables, Settings (environments as a panel, the environment's branch) | `ProjectPage` |
| Server | Overview, Builds (build servers), Settings | `ServerPage` tabs |
| Settings | Workspace: Members & roles, API tokens; Integrations: Git (GitHub), All connections; Platform (instance admins): Control server, This installation (people and workspaces); You: Your account (two-step) | `SettingsPage` sections |

Inside a thing the sidebar also shows its siblings ("Also in production"), as the drawings do. Roles hide what a person may not open (Logs and Setup for viewers, Platform for non-admins), as today.

**Routes:** each section is a path segment: `/w/$ws/services/$id/$section`, `/w/$ws/databases/$id/$section`, `/w/$ws/projects/$id/$section`, `/w/$ws/servers/$id/$section`, `/w/$ws/settings/$section`. Old `?tab=` addresses redirect to the new ones, so links in Activity and mail keep working. A project's environment stays `?env=`.

**Top bar:** breadcrumbs that start at the project or are just the page name (the workspace name is in the sidebar, not repeated); "1 deploying" when something deploys, linking to it; the account menu with the theme. No bell and no assistant button until Phases 5 and 7.

## Home

In the agreed order, only with data that exists now:
1. A greeting and one sentence that says how things are.
2. Numbers: servers (and how many are fine), services running, deployments today, anything failing.
3. Needs attention: a server not reporting or nearly full; a latest deployment that failed; staged changes waiting to deploy. Beside it, the running deployment's steps.
4. Your projects: one row each, every service as a chip with its state, its server.
5. Servers with CPU, memory and disk meters.
6. Recent deployments.

Not shown until their phase: approvals (7), the traffic chart (5 or 8), the backup summary (4). A workspace with nothing yet shows the first-run guide from `redesign/v3/home-first.html` in place of everything after the numbers, ticking itself from real data.

## Find anything

From `redesign/v3/search.html`, within what exists:
- Opens from the sidebar or Ctrl K / ⌘K, with the shortcut shown for the computer.
- Nothing typed: "Waiting for you" (staged changes waiting, failed latest deployments, servers not reporting), then the last 5 places (kept in the browser).
- Typing, from 2 letters after a short pause: grouped results, five of each, "more" in the same box: services and databases (with state), projects, servers (by name or IP), addresses, deployments (by commit SHA or message), people, variable **names**, and the dashboard's own pages and settings.
- A commit, an IP or an address typed in full opens its thing at once.
- Tab on a service shows what you can do: go to its sections; Deploy and Restart open the dialogs they have on the service page; never delete.
- Nothing found: says what was looked through. "Search logs" and "Ask the assistant" are left out until Phases 8 and 7.
- Results come from a new endpoint, scoped by workspace, project membership and role.

## The New menu

From `redesign/v3/new-menu.html`: Service, Database, Project, Server, Person, Compose import (into a project). What fits the page comes first (inside a project: Service with the project chosen). An item the person may not use is greyed with who can. Each item opens the dialog that exists today (`NewServiceDialog`, `NewDatabaseDialog`, project creation, `AddServerDialog`, invite, `ComposeImportDialog`). The Dokploy import and taking over what runs come with Phase 6.

## The screens

Each screen follows its redesign page, with today's facts in the redesign's places:

| Screen | Redesign page |
|---|---|
| Home | `index.html` (and `home-first.html`) |
| Projects, a project | `projects.html`, `project.html`, `project-variables.html`, `project-settings.html` |
| A service | `service.html`, `service-deployments.html`, `service-logs.html`, `service-source.html`, `service-variables.html`, `service-domains.html`, the merged "Reaching it", `service-resources.html`, `service-deploy-behaviour.html`, `service-danger.html`, `staged.html` (the staged bar), `deploy.html` |
| A deployment | `deployment.html` |
| Every deployment (new) | `deployments.html` |
| Servers, a server | `servers.html`, `server.html`, `server-builds.html`, `server-settings.html`, `add-server.html` |
| A database | `database.html`, `database-connect.html`, the merged database settings |
| Activity | `activity.html` |
| Settings | `members.html`, `invite.html`, `tokens.html`, `git.html`, `connections.html`, `server-control.html`, the merged "This installation", `account.html` |
| Signing in | `signing-in.html` |

Where a redesign page shows something not built (a metric, a backup, an alert), that part is left out, and the page still reads whole.

## Read endpoints

- `GET /api/v1/workspaces/{ws}/search?q=`: grouped results as above; at most 5 of each with a total; only what the caller may see; variable names, never values.
- `GET /api/v1/workspaces/{ws}/deployments?limit=&before=&status=`: every deployment in the workspace, newest first, scoped to the projects the caller is in.
- A deployment's **commit message**: stored when a deployment is made from a GitHub push (the push carries it) and returned with the deployment; empty for image deploys.

## Left to the builder

The order of tasks; component names; how the sidebar's fold is animated; how Home's sentence is worded from the data (in the redesign's voice); the exact grouping of search results in the endpoint; which existing tests are rewritten and which kept. Each screen is checked in the browser against its redesign picture before its task is done.
