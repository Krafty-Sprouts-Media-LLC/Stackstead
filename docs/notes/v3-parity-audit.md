# The dashboard against the v3 frame: a parity audit

Date: 2026-11-20. Read-only audit: `web/src` (main at a225f9f, plus the working tree) against `redesign/v3/` (including uncommitted v3 changes in the working tree: `shell.js`, `installation.html`, `platform-health.html`, `server-disk.html`, `service-reaching.html`).

**What counts as a gap.** The new-frame spec (`docs/superpowers/specs/2026-11-16-new-frame-design.md`, Non-goals) says the dashboard shows only what exists: "Their menu items and sections are **not shown** until their phase builds them." So a v3 page for a feature with no backend is **roadmap**, not drift. A gap here is one of these:

- the feature or its data exists, but the dashboard has no entry, page or block for it;
- the dashboard places, names or orders something differently from v3, with no ruling behind it;
- a built screen leaves out a v3 block whose data exists.

Where a spec decided differently from v3, the row says **spec decision** and cites it. Those are not filed as gaps.

**Roadmap, left out of the gaps** (with the line that puts each later):

| Drawn in v3 | Why it is not drift |
|---|---|
| Sidebar: Metrics, Logs (`metrics.html`, `metrics-compare.html`, `requests.html`, `logs.html`) | Phase 5 spec, Non-goals: "The metrics explorer and comparing services side by side (Phase 8)", "Searching logs of many services at once (the log explorer, Phase 8)" |
| Sidebar: Templates | README Coverage: "Put on the backlog by the owner (issue #192)" |
| Sidebar: Approvals & AI (`approvals.html`, `assistant.html` changes, "What it may do") | Platform design §11, Phase 7: approvals queue and autonomy modes; the built part is the look-only assistant (phase-7-assistant spec) |
| Alert rules (`alert-rules.html`), channel routing | Phase 5 spec, Non-goals: "a rules editor ... Phase 8", "routing by severity ... (Phase 8 and v1.x)" |
| Restore tests (`backup-tests.html`, restore-test columns) | Phase 4 spec, Non-goals: "Weekly restore tests (drills): #248, Phase 8" |
| Service and server Terminal, database Data, users, slow queries | Platform design §11, Phase 9 |
| DNS page, registries page, cloud, mail (`dns.html`, `registries.html`, `cloud.html`, `mail.html`) | Platform design §11, Phase 10 |
| Preview environments, Usage & costs, SSO | Platform design §6 scope rule: "v1.x even if the demo shows it" |
| Server Helper log (`own-log.html`) | Approved 2026-11-20; planned as #373 and #382, no backend yet |
| Status pages, planned work, visitor pages, by-hand checks | No backend; not in any phase built so far |
| Workspace General, Health & storage, access rules, account sessions and profile | No backend yet (no `workspace.rename`, no control-server disk or retention endpoints, no session list) |
| Server Disk & clean-up, Docker, Security, proxy settings | No backend: the helper reports no volumes, images, disk breakdown, firewall or SSH state |
| Per-service Notifications, database Storage, Resources, Reaching it | No data: no per-service notification settings; `update_settings` refuses databases |
| Everything on a README "Drawn but not built yet" list | Known unbuilt detail; listed here only where the data exists today |

Cause on every alert (`alert-cause.html`, #392) is being built by another session and is not judged here.

**Issues filed, one per area:** frame #403, first run and Home #404, Projects #405, a service #406, a database #407, Servers #408, Domains #409, Backups #410, Deployments and Activity #411, Settings #412, Alerts and Uptime #413. Assistant has no gap of its own; where its settings go is part of #412.

## The frame

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Sidebar groups | Home, Activity; Apps; **Infrastructure**; **Monitoring**; Assistant (`shell.js` AREAS) | Apps, **Monitoring, Infrastructure** (`web/src/shell/nav.ts`) | Order swapped (came in with f801de2, no ruling) |
| Area icons | Alerts `bell-ring`, Uptime `heart-pulse` | `bell`, `activity` | Different icons |
| Menu counts | Deployments (running), Alerts (open, warn), Approvals | Deployments only (`shell.tsx` `count=`) | Alerts count missing; `alertCountQuery` exists |
| Sidebar: Domains | Infrastructure: Servers, Domains, Backups | none | See Domains |
| Sidebar foot | "control-01 healthy", Settings, you | Settings only | Control-server state missing; the frame spec asks for it ("the control server's state above them") |
| Breadcrumbs | a path: Settings / Control server, Alerts / Ended, project / service | one word from `pageLabel()` (`nav.ts`) | Not a path; the frame spec says crumbs "start at the project" |
| "1 deploying" pill, Find anything, Assistant button | yes | yes | none |
| Theme switch | button in the bar | in the account menu | spec decision (frame spec Goals 1: "the account menu with the theme") |
| Search, "Waiting for you" (`search.html`) | approvals and open alerts | `attention(servers, deps, [])` in `SearchDialog.tsx:149` (Home passes open alerts) | Open alerts missing from search |
| Search, pages and settings | a group of the dashboard's own pages and settings | none | Missing; the frame spec lists "the dashboard's own pages and settings" |
| Search, "Ask the assistant" | a row when nothing is found, and on Tab | none | Missing; the assistant is built (Phase 7) and the frame spec held it back only "until Phase 7" |
| New menu (`new-menu.html`) | grouped: Run something, Around it, The platform, Bring in; Address, Connection, Shared variable (in a project) | a flat list (`new-menu.tsx`) | No groups; Address (`domain.add`), Connection and Shared variable missing although they exist |
| Bell (`bell.html`) | count, latest, an outage notice on any page with the tab title "Outage" | count (red in an outage), newest 5 (`Bell.tsx`) | Outage notice and tab title missing; the outage data exists |

## First run and Home

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Install and setup (`install-flow.html`, `signing-in.html`) | the set-up link, first account and workspace, "Two-step sign-in is offered next" | `SetupPage.tsx`: the same, "Two-step sign-in is optional", then Home | Two-step is not offered after setup (minor) |
| The guide (`home-first.html`) | 7 steps that tick from real data and stay until hidden: account, a server, your code (GitHub), a first deploy (with Watch it), backups, a restore test, a second person; "N of 7 done"; Hide the guide | `FirstRun.tsx`: 3 steps (server, project, deploy) | **Bug:** `HomePage.tsx:119` shows the guide only while there are no servers **and** no projects, and passes `hasServer={false}` `hasProject={false}`. The moment the first server joins, the guide is gone, so it never ticks and never leads to the next step |
| Guide steps | GitHub, backups, invite steps | none | Missing; GitHub, backup storage and invitations are all built. The restore-test step is roadmap (Phase 8); the sample app is on the not-built list |
| Leading with a server | the guide's first open step is the server; a project needs one | guide step 1 is the server, but Projects' empty state (`ProjectsPage.tsx:76`) says only "No projects yet" and offers New project | Projects' empty state does not say a server comes first or link to adding one; the "no servers" note appears only inside the new-project dialog's second step |
| New project (`new-project.html`) | a name; production is made for you on the server; straight on to the first service | name, then an environment name and server, then the project page | Built but different: two steps, and does not go on to the first service |
| `index.html` (Home with data) | as the frame spec's order | `HomePage.tsx` | none beyond spec-allowed omissions |

## Projects

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Menu order | Services, Shared variables, Preview environments, Backups, Settings | Services, Backups, Shared variables, Settings (`things.ts`) | Backups before Shared variables |
| `projects.html` | project list | `ProjectsPage.tsx` cards | none |
| `project.html` | Needs attention, Services, How these connect, Domains, Shared variables, Storage | environment switcher and services table only (`ProjectPage.tsx`) | Needs attention (open alerts) and the summary blocks missing although their data exists |
| `project-variables.html` | shared values, and which value each app gets | `SharedVariables.tsx`: shared values only | Per-app column on the not-built list; not filed |
| `project-environments.html`, `environment-flows.html` | own piece | panel in Settings, Copy and Promote dialogs | spec decision (frame spec, "Settings (environments as a panel, the environment's branch)") |
| `project-backups.html` | covered, default for new services | `ProjectBackups.tsx` | none |
| `project-settings.html` | Environments, About, **Who has access**, defaults, Stop or remove | Environments, Git branch, rename and delete | **Who has access** missing: `PUT members/{id}/projects` (`member.set_projects`, `internal/api/project_handlers.go:34`) has no UI anywhere |

## Service

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Menu order | Overview, Deployments, Logs, Metrics, Terminal, Backups | Overview, **Metrics**, Deployments, Scheduled runs, Logs, Backups | Metrics second instead of after Logs |
| Storage (`service-storage.html`) | Setup section | read-only panel on Overview (`OverviewTab.tsx:156`) | Volumes are built (`internal/services/settings.go`, mounted in `deploys/desired.go`) but can be set only by Compose import or the API: no section to add or remove one |
| Workers & scheduled jobs (`service-workers.html`) | Setup section | Schedule inside Resources & copies (`SettingsTab.tsx:110`) | Placed elsewhere; the frame spec deferred "workers pages", so an owner's call |
| "Resources & scaling" | v3 label | "Resources & copies" | spec decision (frame spec table) |
| Reaching it | merged health and networking | `SettingsTab` reaching | spec decision ("the merged Reaching it") |
| `service.html` | Needs attention first | no Needs attention | Missing: service alerts exist (Phase 5) but the page shows none |
| `service-resources.html` | limits, what the limits did, room on the server | sizes and copies | Copies that stopped (in Metrics) and the server's room (server metrics) not shown here |
| `new-service.html` | Git repository, image, review | image, Compose, database (`NewServiceDialog.tsx`) | **From a Git repository** missing although Git source is built (set afterwards in Source & build) |
| `service-deployments.html`, `service-logs.html`, `service-metrics.html`, `service-variables.html`, `staged.html`, `deploy.html` | | built | none |
| `service-source.html`, `service-domains.html`, `service-deploy-behaviour.html`, `service-danger.html`, `rollback.html` | | built, simpler | the extras are on README not-built lists |

## Database

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Menu | Overview, Connect, Data, Logs, Metrics, Backups; Setup: Import & export, Settings & version, Storage, Resources, Reaching it, Notifications, Danger zone | Overview, Backups, Settings | see below |
| Connect | own section | on Overview | spec decision ("Overview (with Connect)") |
| Logs, Metrics | sections | none; `ServicePage.tsx:112` turns databases away | **Unreachable:** the logs and metrics endpoints work for any service kind |
| Danger zone | section | none | **Missing:** `service.rename` and `service.delete` accept databases, but the dashboard cannot rename or delete one |
| `database.html`, going back | named moments and going back | none on the page | Pre-release snapshots (`GET databases/{id}/snapshots`, restore) show only in deployment banners (`deployments/Banners.tsx`) |
| Settings & version | | Version panel, Tunnel, Redis | spec decision ("version and upgrade as a panel") |
| `database.html`, Needs attention | yes | none | Same as service: alerts exist |
| `new-database.html`, `database-upgrade.html` | steps | one dialog, one-click upgrade | simpler; extras on the not-built list |
| Data, users, slow queries; Import & export | | none | roadmap (Phase 9) / no backend |

## Servers

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Menu | Overview, Services, Disk & clean-up, Proxy & certificates, Security, Builds, Terminal, Settings | Overview, Builds, Settings | Services and Proxy & certificates have data; the rest are roadmap or no backend |
| `servers.html` | columns incl. Services and Address | Status, Size, CPU/Mem/Disk, Helper, Last seen | Services count and Address missing; `public_ip` and the env-to-server link exist but are not in the server JSON (`internal/api/server_handlers.go:42`) |
| `server.html` "What runs here" | the services on this server, with state, CPU, memory, limit; a Builds block | the same title lists software versions (`parts.tsx:98`); no Builds block | Same title, different content; the services list has data (environments' server, container samples) |
| `server-services.html` | section | none | Missing although the data exists |
| `server-proxy.html` | certificate per address | per service only | Server-level certificate list possible from `domains.cert` (issuer, ends, last error) |
| `server-builds.html` | builds running now, cache | `Builds.tsx` | `buildsJSON` always returns `"running": []` (`server_handlers.go`), so "running now" never fills |
| `server-settings.html` | About, **Its address**, The helper, Stop using | rename, Danger zone | Address and helper block missing; data exists |
| `remove-server.html` | three cases, naming what still runs there | typed-name confirm | No warning or list of the environments still on it (`server.remove`, `internal/servers/actions.go:139`); data exists. Also on README's attempt-3 not-built list (issue #194) |
| `add-server.html` | three steps | `AddServerDialog.tsx` | none |
| `server-control.html` | | Settings, Control server | spec decision (frame spec Screens) |

## Domains

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Sidebar "Domains", `domains.html` | every address: service, DNS, HTTPS, the app domain, needs attention | none; domains only per service (`services/settings/Domains.tsx`) | **Missing.** The frame spec put only Servers in Infrastructure, but domains, their DNS check (`domains.Check`) and certificate state all exist. Needs a workspace-wide domains read endpoint, and an owner's ruling against the frame spec |
| `dns.html` | Settings, DNS | Cloudflare token in All connections | Phase 10 beyond the connection |

## Backups

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Menu | Coverage, Runs, Policies, Storage, Restore tests, Recovery key | the same without Restore tests | none (Restore tests: Phase 8) |
| `backups.html` | coverage, storage, a recovery-key block | `CoverageSection.tsx` | Recovery-key summary block missing |
| `backup-runs.html` | a **Took** column | `RunsSection.tsx` | Took missing although `startedAt`/`finishedAt` exist |
| `backup-policies.html` | policies, **Kept for good** | `PoliciesSection.tsx` | Kept-for-good list missing (data: runs kept) |
| `backup-storage.html`, `backup-key.html`, `restore.html` | | built | none (growth, proof and rotation not built) |
| `rebuild.html` | guided rebuild | the kit text | not built; #252 deferred |

## Deployments and Activity

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| `deployments.html` | Now (running and waiting, with why); Before with How it ended and why, **Took**, Started by; Go back and Try again on a row; filters by project and starter | Running now, every deployment, a state filter (`DeploymentsPage.tsx`) | Took, failed step and reason, queued under Now, row actions (`/retry` and `/rollback` exist), project and starter filters missing |
| `deployment.html` | | `DeploymentPage.tsx` | none |
| `activity.html` | grouped by day; marks and chips for people, GitHub, the assistant, AI clients, scheduled | a table; filter Everything, People, Scheduled (`ActivityPage.tsx:19`) | GitHub, assistant and AI-client filters missing although those actor kinds are recorded; no grouping by day |

## Settings

| Page or menu item | v3 (`shell.js` settings) | Dashboard (`things.ts`) | Gap |
|---|---|---|---|
| Workspace | General, Members & roles, API tokens, Usage & costs | Members & roles, API tokens, **AI clients, AI assistant, Notifications** | General: no backend; Usage: v1.x. The three extra items belong to Integrations in v3 |
| Integrations | All connections, Git, Notifications, AI provider, AI clients | Git, All connections | Order swapped; Notifications, AI provider and AI clients sit in Workspace instead |
| AI assistant and AI clients | Integrations | Workspace | **Owner's call:** phase-7-assistant spec says "Settings, Workspace, AI assistant"; the MCP spec says "Settings, You, MCP connections"; v3 says Integrations; the `-2` pages' verdicts are waiting |
| Platform | Control server, Updates, Rules & address, Health & storage, This installation | Control server, This installation | Updates inside Control server matches the newer approved `control-updates.html`. **Rules & address**: the address and HTTPS exist but sit in Control server; access rules are not built. Health & storage: no backend |
| Control server (`server-control.html`) | control-01 as a server, its own backup, versions | address and HTTPS, Updates (`ControlSettings`, `ControlUpdates`) | Content differs: Stackstead's own backup sits in This installation |
| This installation (`installation.html`) | workspaces, people, new workspace | people, workspaces, own backup, installation channels, MCP and assistant switches | Holds pieces v3 puts elsewhere (own backup in Control server, the assistant switch in AI assistant, the MCP switch with AI clients) |
| Section counts | Members 3, API tokens 4, connections 7, Git 2, Notifications 3, AI clients 2 | none | Missing |
| Members, API tokens, Your account | | built | simpler; sessions and profile have no backend |

## Alerts and Uptime

| Page or menu item | v3 | Dashboard | Gap |
|---|---|---|---|
| Alerts menu | Open and ended, Rules, Where alerts go | no section menu; Open and Ended as segments | Open and Ended: spec decision (Phase 5 §8). Rules: Phase 8. **Where alerts go** has data (channels) but is reached only through Settings, Workspace, Notifications |
| `alerts.html`, `alerts-history.html` | | `AlertsPage.tsx` | none (cause: in progress, #392) |
| Uptime menu | Checks, Status pages, Planned work | no section menu | none: status pages and planned work have no backend |
| `uptime.html` | Your addresses, Where the checks run from, Jobs that report in | addresses and check-ins on one page | "Where the checks run from" block missing (static facts) |
| `uptime-check.html` | | `CheckPage.tsx` | none (check by hand: no backend) |

## Housekeeping in v3 itself (not dashboard drift)

- `shell.js` still links Settings, Updates to `updates.html`; the approved `control-updates.html` puts updates inside Control server.
- `platform-health.html`, `installation.html`, `server-disk.html` and `service-reaching.html` are uncommitted and not yet in the README log; the README's attempt-3 verdict row still says "Waiting (2026-11-10)" although the frame spec calls v3 "approved by the owner".
