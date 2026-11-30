# redesign

The new Stackstead UI/UX: one design that every area of the platform builds on. Nothing here is product code. Until an attempt is approved, the design in use is still `docs/prototype/demo-v4`.

**Rules for this folder:**

- Every attempt gets a new numbered folder (`v1`, `v2`, ...). A screen the owner has given a verdict on is never redrawn in place or deleted; new screens are added beside it.
- One piece at a time. Each piece (the sidebar, the dashboard, a service page) gets its own page, so it can be judged by itself. They are merged when the real dashboard is built.
- Before a piece is drawn, what the references do for that piece is compared here first, with how Stackstead will do better.
- The whole study comes first: every reference is read before a piece is proposed or drawn, not Dokploy and Coolify alone. The owner pointed out (2026-11-10) that this was not done for many pieces. Drawn before their whole study had been read: projects and creating a service (study in issue #191), servers (#195), backups (#196), variables and source (#197), deployments (#198, whose study was cut short). The owner asked for them to be gone over first ("Yes, go back first"); that is attempt 3. The sidebar and Home were compared from every reference's pictures, not their code.
- The mock-ups are plain HTML and CSS, so they open by double-click with no server, no build and no internet. The real dashboard uses Tailwind CSS 4, whose theme is made of the same CSS variables as `system.css`, so the values carry over as they are.

## Attempts

| Attempt | Files | What it tries | Owner's verdict |
|---|---|---|---|
| 1 | `v1/service.html` | The service page (booking-api). Everything demo v4's service page shows, in a fixed frame with far fewer sentences. The platform's areas sit across the top. | The page was approved as a direction ("Yes, do the rest"). The owner then questioned the top menu and the Databases link, and asked for a sidebar version (2026-11-10). |
| 2 | `v2/sidebar.html`, `v2/index.html` (Home), `v2/projects.html`, `v2/project.html`, `v2/new-service.html`, `v2/service.html`, `v2/servers.html`, `v2/server.html`, `v2/add-server.html`, `v2/backups.html`, `v2/service-backups.html`, `v2/restore.html`, `v2/service-variables.html`, `v2/service-source.html`, `v2/staged.html`, `v2/service-deployments.html`, `v2/deployment.html`, `v2/rollback.html`, `v2/service-domains.html`, `v2/add-domain.html`, `v2/domains.html` | The same service page with a left sidebar, as the full-range references have. The menu holds demo v4's links without Databases. Inside a service it folds to its icons and the service's sections take its place. Also live: charts you can point at, a time range that redraws them, log lines that arrive, a light and dark switch. | Waiting (2026-11-10). |
| 3 | `v3/`, every page of attempt 2 copied forward. Changed: `server.html`, `add-server.html`, `backups.html`, `service-variables.html`, `service-source.html`, `deployment.html`, `service-deployments.html`. New: `remove-server.html`, `service-source-image.html`, `deploy.html`, `new-project.html`. Then new pieces: `service-logs.html`, `service-metrics.html`, `service-terminal.html`, `watch-states.html`, `service-health.html`, `service-resources.html`, `health-resources-states.html`, `service-storage.html`, `service-workers.html`, `storage-workers-states.html`, `service-networking.html`, `service-deploy-behaviour.html`, `service-notifications.html`, `service-danger.html`, `setup-states.html`, `alerts.html`, `alerts-history.html`, `alert-rules.html`, `alert-channels.html`, `add-channel.html`, `bell.html`, `alert-states.html`, `uptime.html`, `uptime-check.html`, `add-check.html`, `status-page.html`, `status-public.html`, `visitor-pages.html`, `uptime-states.html`, `metrics.html`, `metrics-compare.html`, `requests.html`, `logs.html`, `watch-all-states.html`, `deployments.html`, `activity.html`, `deploys-activity-states.html`, `database.html`, `database-connect.html`, `database-data.html`, `database-version.html`, `database-upgrade.html`, `database-import.html`, `database-settings.html`, `new-database.html`, `database-states.html`, `project-variables.html`, `project-environments.html`, `environment-flows.html`, `project-previews.html`, `project-backups.html`, `project-settings.html`, `project-states.html`, `server-services.html`, `server-docker.html`, `server-proxy.html`, `server-security.html`, `server-maintenance.html`, `server-builds.html`, `server-terminal.html`, `server-settings.html`, `server-control.html`, `server-states.html`, `backup-runs.html`, `backup-policies.html`, `backup-storage.html`, `add-storage.html`, `backup-tests.html`, `backup-key.html`, `rebuild.html`, `backup-states.html`, `members.html`, `invite.html`, `person.html`, `account.html`, `installation-people.html`, `workspaces.html`, `people-states.html`, `connections.html`, `git.html`, `connect-git.html`, `registries.html`, `dns.html`, `cloud.html`, `mail.html`, `tokens.html`, `connections-states.html`, `updates.html`, `update-flow.html`, `platform-rules.html`, `retention.html`, `health.html`, `workspace-general.html`, `platform-states.html`, `signing-in.html`, `install-flow.html`, `home-first.html`, `getting-in-states.html`, `approvals.html`, `assistant.html`, `ai-settings.html`, `ai-clients.html`, `assistant-states.html`, `search.html`, `new-menu.html`, `import-compose.html`, `import-dokploy.html`, `adopt.html` | Attempt 2 gone over again, piece by piece, now that every reference has been read. The same frame and the same pages; only what a study changed is different. `v2/` is kept as it was, so the two can be opened side by side. New pieces are drawn here from now on. | Waiting (2026-11-10). |
| 4 | `v4/home.html` (so far), with `v4/system.css`, `v4/shell.js`, `v4/icons.js` | A full redesign, asked for by the owner on 2026-11-21 after trying the live dashboard on a test server: flow (the dashboard leads), icons, defaults and choices already made, interactivity, beauty, responsive; "a sophisticated interface that is still simple", neither bare nor too much. Drawn with the owner's real apps and servers (`real-inventory.md`), not the invented company. The look first, on Home: shape learned from Openship, colour from emdash and Ghost, version 3's sidebar structure kept. `v3/` is kept as it was. | Rejected (2026-11-21): "none of them" (neither colour), "too cardy", "not interactive", and Home should not be built around the apps. The owner also objected to the floating sidebar: version 3's sidebar and its structure are better and stay. Kept as drawn. |
| 5 | `v5/home.html`, `v5/add-app.html`, `v5/app.html`, `v5/add-server.html`, with `v5/home.css`, `v5/add-app.css`, `v5/app.css`, `v5/phone.css`, `v5/phone.js`; `v5/frame.css`, `v5/shell.js` and `v5/icons.js` are version 3's frame, copied | The redesign again, in a new folder, with the design calls left to Claude by the owner. Version 3's sidebar and frame unchanged; only the page beside it is new. No boxes; live data; things done where you stand; motion that answers you. Home is about the whole installation, not a list of apps. | Home: the direction approved (2026-11-21, "great", "i like it": it reads as a control system for the owner). Adding an app: "Yes, next screen" (2026-11-21). An app's page: "Yes, next screen" (2026-11-21). Adding a server: waiting. |
| 6 | `v6/` (one folder: `index.html`, `app.css`, `app.js`, `data.js`, `settings.js`, `ai.js`, `icons.js`, `views/*.js`) | A whole clickable dashboard drawn to beat `PAAS/v3`: version 5's control-system look with PAAS v3's settings, hints, assistant, palette and terminal, built around **the app as the unit** (an app owns its parts, shown as a live map of what reaches what) and **the Stackstead way** (each app's To do and exceptions; Add an app shows what was left out and where each of its jobs goes now). No library: opens by double-click and works offline. | Chosen (2026-11-22): "guess we are going with V6 then". The live dashboard is reshaped to it. |

Pictures of each attempt are in `shots/`, taken at 1440 wide. `compare-v1.html` shows demo v4's service page beside attempt 1, and `compare-v2.html` shows attempt 1 beside attempt 2.
`compare-phase8-v1.html` (2026-11-24): the rest of Phase 8, the v6 drawing beside what was proposed (Logs counts and chart, logs in Find anything, Metrics compare; restore tests unchanged). Verdict: the proposed version, extras included (owner, 2026-11-24).

`compare-phase9-terminal-v1.html` (2026-11-26): Phase 9's terminals, v6 beside the proposal (v6 plus the spec's safety: a live bar with the idle close and End, a dangerous command stopped, the server warning, terminals off per server; v3's heavier page left out). The study is the 2026-11-10 one below (all references, ServerOS added later). Verdict: proposed (owner, 2026-11-26).

`compare-phase9-database-v1.html` (2026-11-26): Phase 9's database tools, v6 beside the proposal (engine numbers and where the time goes in the part panel; Look inside, a side panel with the tables and a query box that only reads, changes for 15 minutes for owners after a snapshot; each app's own user with Change password and the sign-in proof; an upgrade rehearsed on a copy; Redis numbers). From the 2026-11-10 database study and the five recommendations approved that day. Verdict: proposed (owner, 2026-11-26).

`compare-phase9-pitr-v1.html` (2026-11-26): Phase 9's going back to any second, v6 beside the proposal (the window on the Backups line, measured; Restore with a moment you choose or a named moment, into a test copy as before; Name this moment and Stackstead's moment before each deploy, with reachable until; an alert when sending stops). From the study "going back to any second" below. Verdict: proposed (owner, 2026-11-26).

`compare-phase8-baselines-v1.html` (2026-11-26): Phase 8's usual levels and disk forecasts, v6 beside the proposal (slower than usual, more failing than usual, visitors stop coming, all learned per hour of the week from 2 weeks; the disk rule as a forecast; the alert says the usual beside the now). From the alerts study (2026-11-10, every reference: only temps has a baseline) and ServerOS's disk forecast (checked 2026-11-26: it changes "nobody forecasts"; ServerOS forecasts disks from 24 hours of growth). Verdict: proposed (owner, 2026-11-26).

`compare-phase10-mail-v1.html` (2026-11-26): Phase 10's mail for apps, v6 beside the proposal (a Mail section with the provider, the sending domain's SPF, DKIM, return path and DMARC added through Cloudflare, and which apps send; "Send email through the workspace's mail" in an app's Variables, filling framework-aware names; the Stackstead way offering it to an app that keeps its own mail key). From the connections study ("The mail service", every reference: none lets apps use the platform's mail; only temps manages the records, with SES). Verdict: replaced by v2 (owner, 2026-11-26: the records are not Stackstead's work when a provider sends; Stackstead's own mail should cover more than alerts).

`compare-phase10-mail-v2.html` (2026-11-26): mail for apps, second version: the sending domain's records only checked (no Add buttons; DMARC never added by Stackstead), "What Stackstead sends" (alerts, invitations, password resets; links without a mail service), and a mail variable the app sets itself winning and saying so. Verdict: approved by the owner 2026-11-26 ("design approved"; the written design and its four builder-check additions approved the same day).

`compare-changes-bar-v1.html` (2026-11-27): the changes bar, from the owner's ask ("why is it everywhere blocking views?? why not an alert at the top where necessary and dismissable??"): a banner at the top of that app's own pages with Review, Deploy and a close (×) that holds until the next change; no bar on other pages; a "1 change waiting" mark on the app's row in Apps and Home and in its header when closed. Replaces v6's floating bar on every page (ruling 2026-11-26) and 1.0.1's fold chip. Verdict: approved by the owner 2026-11-27 ("Approve").

`compare-db-minor-updates-v1.html` (2026-11-27): database updates within a version (issue #710), v6 beside the proposal: one line on the part panel while a newer minor is out ("PostgreSQL 18.2 is out (12 Nov). This runs 18.1." with Not now and Update…); an Update dialog with the steps in order (snapshot first, download while running, restart, back to the old image if the new one does not start); three plain endings in Activity; the exact version and the last look in Settings; Redis the same. Suggested, never automatic; majors stay "Change version"; no alert; no "security fix" label. From the 2026-11-10 database study (nobody tells you a newer minor exists; temps alone has an update you can follow) and the 2026-11-15 updates study (ServerOS backs up first; ServerAvatar's plain endings). Verdict: approved by the owner 2026-11-27 ("Approve").

## Attempt 3: what going back over the studies changed

Each of the five pieces was compared again with its whole study. Only what a study changed was redrawn, in `v3/`. Where a study's idea would add weight without earning it, it stays in the study's issue.

**Projects and creating a service** (study: a comment on issue #191). The New service flow already had seven of the study's eight points in it. Added:

- `v3/new-project.html`: a project is a name and nothing else; a taken name is said and the next free one offered, never changed for you; creating goes straight on to the first service.
- What blocks a deploy is said in one line with the way out. It is drawn in `v3/deploy.html`.

**Servers** (issue #195):

- `v3/add-server.html`: the last step now makes the checks Coolify, devpush and temps make (firewall, room, clock), and one nobody makes: ports 80 and 443 tried from outside.
- `v3/server.html`: the server's one state is shown part by part (helper, Docker, proxy, disk, updates, firewall and SSH), each with its why, as Coolify and Zeabur do. Its proxy line now agrees with the Domains page.
- `v3/remove-server.html`, new: one dialog in three situations. Services still run on it (named, with what each holds; nothing is deleted for you); nothing runs on it (what stays on the machine, and that the machine keeps running at the provider); it cannot be reached (what cannot be done, and the one command to clean it later). The product removes a server without looking today (issue #194).

**Backups** (issue #196). Six of the study's eight points were drawn. Added the other two in `v3/backups.html`:

- A tick only on evidence. Each service shows its last good copy, that it is kept off its server, and when a restore of it was last tested, or "Not yet". The policy column and the Restore link on every row went to make room.
- The recovery kit is "Proved", by typing two words from it, and asked about again. Downloading it is not proof.

**Variables and source** (issue #197):

- `v3/service-variables.html`: one switch, "By source" or "What the app gets". The second is one list of the final values with where each comes from, what it replaced, and whether it reaches the running app or only the build. HivePaaS and temps each have part of this.
- `v3/service-source-image.html`, new: Source & build for a service that runs an image, which was not drawn and is the owner's own case. The saved login is matched and never asked for again; stay on exactly one version or follow a tag; what the registry has now, with a newer version one click away.
- `v3/deploy.html`, new: what the Deploy button opens. One question, what to deploy. From Openship: "only the saved changes", with nothing built. From ZaneOps: "build without the cache, this time only".

**Deployments** (issue #198). Its study was finished first: Zeabur, HivePaaS, the rest of Openship, Stormkit, CapRover, Dokku, seelf and Kamal. Added in `v3/deployment.html` and `v3/service-deployments.html`:

- The notice that a newer push will replace this deployment. It was in the approved pipeline page and left out of attempt 2; only Openship shows a push that was replaced.
- A "Stopping" state. The page says so until the build has really stopped, and that a new deploy can start then. Openship does this; HivePaaS's cancel dialog has the buttons "Cancel deployment" and "Cancel".
- One more kind of push that did not deploy: one to a branch the environment does not follow.

Left in the issues, on purpose:

- Checking that a provider's token still works: it means sending a secret to its provider, which is the owner's call.
- Undo for a secret, a review of a pasted .env, a warning when a Dockerfile keeps a secret as a build argument, skipping on `[skip ci]`.
- Pinning a version so its image is kept beyond the last five (Openship).
- Clean-up that shows what it frees first; alerts that wait five minutes before telling you a server is offline.
- Notifications that carry the reason, the end of the log and a link back, with a "Send test" button (Openship, HivePaaS, Zeabur): for when Notifications is drawn.

Drawn in attempt 3 but not built yet: removing a server with a look first, and the helper's uninstall command; the checks after a server joins beyond Docker and the proxy; the restore-tested and kept-off-server columns; proving the recovery kit; the "What the app gets" list; "stay on exactly this version" and "what the registry has now"; "only the saved changes" and "without the cache, this time only"; the Stopping state; a taken project name offered as the next free one.

## Coverage: every screen and process, against the references

The owner asked on 2026-11-10: "so have we covered every screen/processes like the references??" The answer then was no. This table is the list to finish. It was made by listing every page of Dokploy (`apps/dokploy/pages`, 45 pages and the 11 tabs of an application) and every page route of Coolify (`routes/web.php`, about 150 different paths), then the menus of the other references from the navigation study below, and setting each against the pages in `v3/`. Keep it up to date as pieces are drawn.

| Area | What the references have | In the redesign | State |
|---|---|---|---|
| **Getting in** | Sign in, register, reset a password, accept an invitation (Dokploy). Verify an email, a forced new password, two-step sign-in, passkeys (Coolify) | `signing-in.html`, `getting-in-states.html`; the invited person's page in `invite.html` | **Drawn** |
| **First run** | An onboarding flow (Coolify, Dokploy) | `install-flow.html`, `home-first.html`, `getting-in-states.html` | **Drawn** |
| **The frame** | Sidebar, account, workspace switcher, a bell | `sidebar.html`, `bell.html` | Drawn |
| | Search across everything (Coolify, Dokploy, ZaneOps), and a New menu (a button on each page everywhere) | `search.html`, `new-menu.html`; the sidebar's "Find anything" and "New" open them | **Drawn** |
| | What the New button opens | `new-project.html`, `new-service.html`; the menu itself is not | Partly |
| **Home** | A dashboard (all) | `index.html` | Drawn |
| **Projects** | The list, one project, a new one | `projects.html`, `project.html`, `new-project.html` | Drawn |
| | Environments: make, copy, move between (Dokploy, Coolify) | `project-environments.html`, `environment-flows.html` | Drawn |
| | Shared variables (Dokploy, Coolify) | `project-variables.html` | Drawn |
| | Preview environments (Dokploy, Coolify) | `project-previews.html` | Drawn |
| | A project's settings, its backups, access to it, deleting it | `project-settings.html`, `project-backups.html` | Drawn |
| **Creating a service** | From a repository or an image | `new-service.html` | Drawn |
| | From a Compose file, from a template, a database (Dokploy, Coolify) | The choice is drawn, and the database path: `new-database.html`. Compose and templates are not | Partly |
| **An app** | 11 tabs (Dokploy); about 20 pages (Coolify) | `service.html` and all 16 sections, with `staged.html`, `deploy.html`, `deployment.html`, `rollback.html`, `add-domain.html` and five sheets of states | **Drawn, all of it** |
| **A database** | Six kinds, each with general, variables, logs, monitoring, backups, advanced (Dokploy). Connection, import, public access, backups and their runs (Coolify) | `database.html`, `database-connect.html`, `database-data.html`, `database-version.html` with `database-upgrade.html`, `database-import.html`, `database-settings.html`, `database-states.html`. Its logs, metrics, backups, storage, resources, networking, notifications and danger zone are the service's pages | Drawn |
| **A Compose stack** | Its own page (Dokploy, Coolify) | Stackstead turns each Compose service into a service, so only the import is needed | **Not drawn** |
| **Deployments** | One deployment, a service's list | `deployment.html`, `service-deployments.html` | Drawn |
| | Every deployment in one list (Dokploy, Openship) | `deployments.html` | Drawn |
| **Servers** | The list, one server, add, remove | `servers.html`, `server.html`, `add-server.html`, `remove-server.html` | Drawn |
| | Inside a server: containers, images and volumes (Dokploy "Docker"; Coolify "Resources"); proxy, certificates and its logs (both); patches and terminal access (Coolify); clean-up (Coolify); its terminal; its metrics; log drains; a tunnel | `server-services.html`, `server-docker.html`, `server-proxy.html`, `server-security.html`, `server-maintenance.html`, `server-builds.html`, `server-terminal.html`, `server-settings.html`. Its metrics are on the overview; sending logs elsewhere and a tunnel are left out | Drawn |
| | The control server itself (Dokploy "Web Server"; Coolify settings) | `server-control.html`. Updating Stackstead itself comes with the platform's settings | Drawn |
| **Domains** | A service's domains; every domain | `service-domains.html`, `add-domain.html`, `domains.html` | Drawn |
| | Certificates of your own (Dokploy, Coolify) | Nothing | **Not drawn** |
| **Backups** | Coverage, a service's backups, restore | `backups.html`, `service-backups.html`, `restore.html` | Drawn |
| | Runs, policies, where they are kept (Dokploy "S3 Destinations"; Coolify "Storages"), restore tests, the recovery key, rebuilding on a new machine | `backup-runs.html`, `backup-policies.html`, `backup-storage.html` with `add-storage.html`, `backup-tests.html`, `backup-key.html`, `rebuild.html`, `backup-states.html` | Drawn |
| **Watching** | Alerts and channels (Dokploy and Coolify: channels only) | Seven pages, from `alerts.html` to `alert-states.html` | Drawn |
| | Uptime checks and a status page (temps); maintenance and error pages for visitors (Coolify, Zeabur, Openship) | Seven pages, from `uptime.html` to `uptime-states.html` | Drawn |
| | Metrics for everything (Dokploy "Monitoring"; Coolify "Fleet metrics") | `metrics.html`, `metrics-compare.html` | Drawn |
| | Logs for everything (temps) | `logs.html`, with builds, requests and Stackstead's own log behind one switch | Drawn |
| | Requests and visitors (Dokploy "Requests"; Coolify "Analytics"; temps) | `requests.html`: requests and paths. Visitors are left out on purpose | Drawn |
| | Every scheduled job in one list (Dokploy "Schedules"; Coolify) | Nothing | **Not drawn** |
| **Activity** | An audit log (Dokploy as a paid feature, Coolify, Openship) | `activity.html` | Drawn |
| **Templates** | A catalogue (Dokploy, Coolify) | Put on the backlog by the owner (issue #192) | Later |
| **Assistant** | AI settings (Dokploy); chat and MCP (Peon) | `approvals.html`, `assistant.html`, `ai-settings.html`, `ai-clients.html`, `assistant-states.html` | **Drawn** |
| **Settings: people** | Users and roles (Dokploy); team and members (Coolify); profile, sessions (both) | `members.html`, `invite.html`, `person.html`, `account.html`, `installation-people.html`, `workspaces.html`, `people-states.html` | **Drawn**. Five additions wait for later (issues #214 to #218) |
| **Settings: connections** | Git (both), registries (both), DNS providers (Dokploy), cloud providers (Coolify), a mail server (Coolify), sign-in with another provider (both), API tokens (Coolify), an AI provider (Dokploy) | `connections.html`, `git.html`, `connect-git.html`, `registries.html`, `dns.html`, `cloud.html`, `mail.html`, `tokens.html`, `connections-states.html` | **Drawn**. Sign-in providers wait for getting in; the AI provider for the assistant |
| **Settings: the platform** | Updates, its own backup, advanced (Coolify); logs and metrics (Dokploy); tags (both); secrets (Dokploy) | `updates.html`, `update-flow.html`, `platform-rules.html`, `retention.html`, `health.html`, `workspace-general.html`, `platform-states.html`; the control server and its backup earlier | **Drawn**. Tags left out; usage and costs later |
| **Moving in** | Nobody among the first references. ServerOS finds what already runs on a server and adopts it one thing at a time, with no restart; ServerAvatar scans its server for what was made outside the panel and adds it | `import-compose.html` (with writing a project out as a Compose file), `import-dokploy.html`, `adopt.html` | **Drawn** |
| **On a phone, and in the dark** | | Every page has a dark mode; no page has been checked on a phone | **Not checked** |
| **Left out on purpose** | Docker Swarm (both); a Traefik file editor (Dokploy); billing, a licence, white-labelling (hosted products); SSH keys (both), which Stackstead does not need because a server joins by one command | | Left out |

In short: an app is covered completely, and more deeply than in any reference. The lists around it (projects, servers, domains, backups, alerts) have their first page. Still to draw, in the order proposed: a pass on a phone, after the merge pass (#223).

## What the eleven references do for navigation

All eleven were opened and compared on 2026-11-10, after attempt 1 was drawn. The screenshots are in `fable/references/`.

| Product | Where the menu is | What is in it | When you open one service |
|---|---|---|---|
| openship | Left sidebar | Home, Projects, Deployments, Settings, Servers, Monitoring, Domains. One strong New Project button and the account at the bottom. | Not in the screenshots. |
| Dokploy | Left sidebar | 8 links (Home, Projects, Overview, Monitoring, Schedules, Traefik File System, Docker, Requests), then about 15 more under Settings. | A row of 10 tabs that scrolls sideways. |
| Coolify | Left sidebar | Dashboard, Projects, Monitoring, Terminal; Servers, Integrations, Shared Variables; Team, Notifications, Keys & Tokens, Tags, Settings. Search at the top. | Not in the screenshots. |
| Peon | Left sidebar | Dashboard, Chat, Projects; Servers, Storages, MCP & SSH Keys, Git Sources, Notifications, Settings. | The sidebar becomes the service's own 11 sections, with the project's links under them. No tabs. |
| HivePaaS | Left sidebar | Home, Projects, Integrations, Settings, Cluster, System, Operations, User Management, Your Account. Most open a sub-menu. | Not checked. |
| temps | Left rail of about 15 icons, no words | Not readable from the picture. | Not in the screenshots. |
| devpush | Across the top | Overview, Projects, Servers, Settings. | Not checked. |
| ZaneOps | Top bar only | No menu: a logo, Create project, search and the account. | Not in the screenshots. |
| Stormkit | Across the top | Per app: Environments, Activity Feed, Settings, then a second row of 7 tabs. | The same two rows. |
| seelf | Across the top | Applications, Targets, Registries, Jobs. | Not in the screenshots. |
| Zeabur | No sidebar on the service page | Not seen. | A row of 8 tabs. |

What this shows:

- **Every product with Stackstead's range uses a left sidebar** (openship, Dokploy, Coolify, Peon, HivePaaS). The ones with a menu across the top have four words in it.
- **None has a Databases menu.** A database is always made inside a project, like any other service.
- **Positions repeat:** the workspace switcher at the top left, the account at the bottom of the sidebar, a bell at the top right, one strong New button, daily links first and admin links last.
- **Where they are weak:** Dokploy mixes 20 or more links with settings; HivePaaS hides most things in sub-menus; temps has icons with no words; three of them put a service's sections in a tab row that overflows. Only Peon avoids the tab row.

Attempt 1 put the areas across the top. That goes against the first point, and its Databases link against the second. Both are open questions for the next attempt.

## What the references show on their dashboard

Compared on 2026-11-10, before Home is drawn. Screenshots are in `fable/references/`; openship's Home was read from its code.

| Product | Opens with | Numbers | What is wrong | Projects | Servers | Recent work |
|---|---|---|---|---|---|---|
| Dokploy | "Welcome back, Demo" and Go to projects | 4 tiles: projects, services (apps, compose, databases), deploys in 7 days, status counts | Only the status tile (9 running, 1 errored, 2 idle) | Not on Home | Not on Home | Recent deployments: service, project and environment, server, state, when, logs |
| Coolify | Nothing; straight to content | None | Nothing | A table: name, what it holds, description, add and settings | A table with CPU and memory meters and a reachable state | Recent deployments down the right |
| Peon | "Overview" and Add server | 4 tiles: projects, services, servers, SSH keys | Nothing | Not on Home | A list with a state each | A "deployment running" notice |
| HivePaaS | "Welcome back" and one line | 4 tiles: needs attention, projects, nodes, users | A list: one bold line, one detail line, one action, when | Not on Home | Nodes on the right | Recent activity, one line each |
| Zeabur | "Home" and one sentence: 9 problems need attention, 1 service is rolling out | None | The whole page: problems grouped by cause, each one sentence and one or two buttons | Not on Home | Node problems only | An "In progress" row |
| devpush | The workspace name | None | One notice with one button | Cards: name, address, repository | Not on Home | Latest deployments, one line each |
| ZaneOps | "Dashboard" | None | Nothing | Cards with one pill: 3/3 services healthy | Not on Home | Recent deployments as small cards |
| temps | "Projects" with New project and Create service | None | Nothing | Cards listing each service with a state dot, a trend line and a count | Not on Home | The latest deployment on each card |
| openship | A greeting | None | Nothing | "Your projects" is the main block; a welcome guide when there are none | Not on Home | An activity column |
| seelf | "Applications" | None | Nothing | A card per app with its environments and last result | Not on Home | On each card |
| Stormkit | Not checked | | | | | |

What this shows:

- **A dashboard is made of the same five things in some order:** a few numbers, what is wrong, your projects, your servers, recent work. Nobody shows all five.
- **Projects are on seven of the ten.** Demo v4's Home has none, although opening a project is the most common thing to do.
- **Only Zeabur and HivePaaS say what is wrong, and both do it in one or two lines per problem.** Demo v4 uses three labelled paragraphs.
- **Peon and openship guide a first-time user** with a checklist or a welcome block where the content would be.
- **Nobody shows these, and demo v4 does:** a backup summary, changes waiting for approval, a traffic and errors chart across all apps, and server meters with a trend.

So Stackstead's Home can be the only one with all five, plus the four things only v4 has. The owner agreed to that list ("begin", 2026-11-10) and `v2/index.html` is drawn from it, in this order: a greeting and one sentence; six numbers; needs attention, with approvals and the running deployment beside it; your projects; servers; the traffic chart with the backup summary; recent deployments. A new workspace would show a setup checklist in place of everything after the numbers; that state is not drawn yet.

## What the references do for projects and for creating an application

Compared on 2026-11-10 from their screens, before these pieces are drawn. A study of their code (what each asks for and what it works out by itself) is logged separately when it finishes.

### The list of projects

| Product | Shape | Each project shows |
|---|---|---|
| Dokploy | Cards, three across; filter, tags, sort | Name, description, when it was made, how many services |
| Coolify | Table or cards | Name, counts of what it holds, description |
| devpush | Cards | Name, address, repository |
| ZaneOps | Cards; search, sort | Name, description, one pill: 3/3 services healthy |
| temps | Cards; filter | Every service with a state dot, a trend line and a count; the latest deployment |
| demo v4 | Cards | Name, state, description, each service with a state dot, environments, tags |

### One project's page

| Product | Services shown as | Around them |
|---|---|---|
| Dokploy | Cards with a state dot in the corner: name, description, kind, server | Environment switcher, shared variables, bulk actions, filters by kind and server |
| Coolify | A table: name, kind, state, domain, server, tags | Search, filter, shared variables, a canvas view |
| Peon | A table: name, kind, state, created | The sidebar becomes the project's: Services, Members, Settings |
| HivePaaS | A table: environment, state, last updated | Seven tabs across the top |
| Zeabur | A table with live figures: copies, restarts, CPU, memory, domain | The project's state and its problems first; then activity; a side column of domains, storage, databases and backups |
| demo v4 | A table with bulk actions | Five tabs: Services, Variables, Previews, Backups, Settings; "how these services connect" |

### Creating an application

| Product | What you do | What it works out for you |
|---|---|---|
| Dokploy | Pick a kind from a menu, then a dialog: name, server, app name, description. The source, variables and domain are set afterwards on the app's tabs, then Deploy. | The app name. Nothing runs until you have visited the tabs. |
| HivePaaS | A dialog: name, environment, note, tags. Everything else afterwards. | Nothing |
| Peon | One dialog with about nine fields: type, name, server, port, folder, build pack, Git source, connection, repository, branch | Nothing; the port is a placeholder |
| devpush | Pick a repository, then confirm the defaults | The defaults for a first deployment |
| openship | One long form: framework, build and start commands, port, build location, domain, with a summary beside it and one Deploy button | The framework, and from it the commands and the port |
| Zeabur | Type the image. Name, port and a public address are filled in. More settings stay folded. Then a review in plain words, then Create. | The port (read from the image), a generated address with HTTPS, and whether it fits on the server |
| Stackstead today | New service offers an image, a Compose file or a database. Building from Git is chosen afterwards in the service's settings. | The registry login, matched to the image by itself |
| demo v4 | New service offers six sources: Git repository, Docker image, Compose, template, database, import | Not shown |

What this shows:

- **There are two schools.** Dokploy and HivePaaS ask for a name and leave an empty shell to fill in over several tabs. Zeabur, openship and devpush ask what to run, fill in the rest, and get it running in one go.
- **The second school is where the owner's pain was:** after creating in Dokploy the next visits were for "env, images", and a saved registry was asked for again.
- **The best single ideas:** Zeabur's review in plain words with a fit check, and its port read from the image; openship's detected framework with one Deploy button; devpush starting from the repository; Zeabur's project page that opens with what is wrong.
- **Stackstead already does one thing none of them does:** it matches a saved registry login to the image, so it is never typed twice.
- **Stackstead's gap:** you cannot start from a Git repository when creating; you make the service first and switch its source afterwards.

The study of their code finished the same day and is logged on GitHub issue #191. It corrects two rows above: Coolify does start from the source and scans the repository (Dockerfile, port, `.env.example`), and ZaneOps checks the image and the repository live. It also confirms from Dokploy's code that its Docker source has its own registry URL, username and password fields and ignores the registries saved in settings.

The owner agreed to the proposal ("Yes, draw them", 2026-11-10). Three pieces are drawn from it:

- `v2/projects.html`: the list, as cards that show every service and its state, with a switch to rows.
- `v2/project.html`: one project. Its sidebar lists the project's five sections and its services. The page opens with what is wrong, then the services with live figures and ticks for acting on several, then how they connect, then activity beside domains, shared variables, storage and previews.
- `v2/new-service.html`: the New service flow, its steps side by side: say what to run; one thing to pick or type and the rest read for you; a review in plain words with checks; then Create and deploy.

## What the references do for servers

Compared on 2026-11-10 from their screens, before this piece is drawn. A study of their code (how each adds a server and what it lets you do to one) is logged separately when it finishes.

| Product | The list shows | One server's page | Adding one |
|---|---|---|---|
| Dokploy | Cards: name, a build or deploy tag, IP, port, user, whether an SSH key is set. Buttons for setup, terminal, security, edit, monitoring, delete. No state and no usage. | Not a page: dialogs behind the card's buttons | SSH details first, then a Setup Server button |
| Coolify | A table on its dashboard: name, description, CPU and memory meters, reachable or not | Not in the screenshots | Not in the screenshots |
| Peon | Name, IP, a state pill | Six tabs. Four tiles for CPU, memory and disk. A connection panel in three plain stages (SSH online, setup ready, agent waiting) with a Reconnect button. A settings form. | An SSH key and the server's address |
| devpush | State, name, IP, when it was last seen. A notice across the top when one is disconnected, with a button to it. | One page with four sections listed beside it: general, host (system, cores, memory, kernel, agent version), metrics for 24 hours with gaps left visible, and a danger section | A name, then an install command to run on the server |
| HivePaaS | Name, role, size, ready or not | Not checked | Not checked |
| demo v4 | The control server on its own strip; then a table: purpose, state with its reason, provider and plan, size, three meters, role, IP | A two-line verdict; six facts; eight tabs; three large meters with a sentence each; six charts with a disk forecast and a note where samples are missing; Review clean-up, Terminal, Reboot | A dialog: a join command, or create one at a provider |

What this shows:

- **Demo v4 is ahead of every reference here.** None of them shows state, usage and what runs on a server in one list, and none forecasts a full disk. This piece is mostly v4's content arranged in the new frame.
- **Ideas worth taking:** Peon's three plain stages for a server that will not connect; devpush's notice when one is disconnected and its host facts; Dokploy's role tag.
- **Where v4 is heavy:** a row of eight tabs, three large cards before six charts, and a two-line verdict.

The owner agreed to the proposal ("Yes, draw them", 2026-11-10). Three pieces are drawn from it:

- `v2/servers.html`: what needs attention first, the control server on its own strip, then one table with state and its reason, provider and size, three meters, services, role and address. An offline server shows no numbers rather than zeros.
- `v2/server.html`: one server. Its sidebar lists v4's eight sections plus Builds, and the other servers. The page: state, what needs attention, room on the server in one strip, six charts that leave a gap where samples are missing, what runs here with each service's share and limit, and the host's facts.
- `v2/add-server.html`: the Add server flow, its steps side by side: name it and say what it is for; run one command; watch it arrive stage by stage; and what the dialog says when it does not arrive.

## What the references do for backups

Compared on 2026-11-10, before this piece is drawn. Dokploy's and Coolify's backup code was read directly; none of the reference screenshots shows a backups screen except Zeabur's project page. A wider study of the other references is logged separately when it finishes.

| Product | What is backed up | Where you set it and see it | Where it goes | Restore |
|---|---|---|---|---|
| Dokploy | Databases as dumps, volumes as archives, and the panel itself | Five places: each database's Backups tab; a Compose service's backups, where the database user and password are typed again; each app's Volume Backups tab; the panel's own under settings; and a list under Overview. Each backup is a cron line, a file-name prefix and "keep the latest N". | S3-compatible storage, with a test button | A dialog: choose the storage, type the database's name and kind, pick the file. It restores over that database. No test first. |
| Coolify | Databases, volumes, and Coolify's own database | On each database: how often; keep by count, by days or by size; a list of runs. Volume backups on each storage. Its own under Settings. No single page for everything, only a daily email. | The server's disk, S3-compatible storage, or both | An Import page on the database, which must be running. It restores in place. Some database kinds are not supported. |
| Zeabur | Volumes and databases | A side column on the project page: each volume's last backup and state, a "Not backed up" tag, "3/4 scheduled" | Not seen | Not seen |
| demo v4 | Each service as a whole (database, volumes and settings), and the platform itself | One hub: six numbers, what is failing, then one table of every service against database, volumes and settings, with its policy and last good backup, and the platform as its own row. Tabs for runs, policies, storage and restore tests. | Several storages, each with usage against its limit | A wizard: choose the point and the parts, restore into a test copy, check it, then swap it in. Weekly restore tests. |

What this shows:

- **Dokploy really is five places,** and its restore writes over the database with no test. This is the owner's reason for leaving, confirmed in its code.
- **Coolify is better per database** but still has no one page that says what is and is not protected.
- **Nobody has all of what demo v4 and the platform design have:** the service as the unit, one coverage table, and restore tests. Restoring into a copy first is not unique: the wider study (GitHub issue #196) found that Zeabur restores into a new database and temps can clone into a new service. No reference checks the restored copy for you or tests restores.
- **Ideas worth taking from Coolify:** a notice when a backup that should have run did not; a warning when the backup was made but the upload failed; keeping by size as well as by count and age; and backing up the panel before an update, with the update not installed if that backup fails.
- **Where v4 is heavy:** a row of five tabs and the three-paragraph problem card.

The owner agreed to the proposal ("Yes, draw them", 2026-11-10). Three pieces are drawn from it:

- `v2/backups.html`: the Backups page. Its sidebar lists Coverage, Runs, Policies, Storage, Restore tests and Recovery key. The page: one sentence, six numbers, what is failing, the coverage table with the platform as its own row, where backups are kept and how full each is, restore tests and the recovery kit.
- `v2/service-backups.html`: a service's Backups section: the three parts a backup holds, the moments you can go back to and why each was taken, its policy, where it is kept, and its restore tests.
- `v2/restore.html`: the restore flow, its steps side by side: choose the moment and the parts; a test copy is made away from the live service; it is checked for you, then swapped in with an undo point; and the direct replace, kept apart and marked high risk.

## What the references do for a service's variables and its source

Compared on 2026-11-10, before these pieces are drawn. Dokploy's and Coolify's code was read directly, and Zeabur's variables screen is in the screenshots. A wider study of the other references is logged separately when it finishes.

### Environment variables

| Product | How you edit them | Secrets | Where a value comes from |
|---|---|---|---|
| Dokploy | One text box in .env form, with one switch to show or hide the whole box. Two more boxes for build arguments and build secrets. Save, then redeploy by hand. | The whole box is hidden or shown together. Stored encrypted. | Project values are written as `${{project.NAME}}`. The screen does not show where a value came from. |
| Coolify | A row per variable with switches for build time, run time, literal, several lines, required and "shown once"; a note on each; an order; a second view of the whole list as text; separate lists for production and previews. | "Shown once": a locked value can never be shown again. | Shared values at team, project and environment; a "resolved value" view. |
| Zeabur | A list or a .env view. A button to add a database connection. | From config files and secrets, shown as "2 keys". | Grouped by source: set directly, from config files and secrets, filled in by the platform. An arrow shows which service a value points at. |
| Stackstead today | Rows in three layers; changes are staged until the next deploy; required variables, with an upload of `.env.example`. | Show only "set". An owner or admin can reveal one, and that is recorded in Activity. | Each value says its layer: made by Stackstead, shared by the environment, or the service's own. |
| demo v4 | The same three layers, plus "Edit as .env" and a secret mounted as a file. | As today. | As today. |

### Source and build

| Product | What you set |
|---|---|
| Dokploy | After creating, on the General tab: seven provider tabs (GitHub, GitLab, Bitbucket, Gitea, Docker, Git, Drop); repository, branch, build path, watch paths, submodules; an Autodeploy switch; then six build methods with their own fields. The Docker tab asks for the image, registry address, username and password each time. |
| Coolify | One long General form of about forty fields: build pack, install, build and start commands with a preview of the final command, folders, Dockerfile, build stage, watch paths, commands before and after a deployment, custom Docker options, ports, labels. |
| Stackstead today | A registry image or build from Git. For Git: the repository from the connected GitHub accounts, how to build (a Dockerfile, or Railpack with none), the Dockerfile's path, the build folder, watch paths, build arguments, secret build arguments, and waiting for GitHub checks. Switching the source keeps the other one's settings. |
| demo v4 | Source, build method, build command, release command, watch paths, build server. |

What this shows:

- **Stackstead already does the hard part of variables:** every value says where it comes from, a secret is never shown by accident, and revealing one is recorded. Dokploy shows one text box; Coolify shows many switches.
- **Ideas worth taking:** Zeabur's grouping by source, its arrow to the service a value points at, and its "add a database connection"; Coolify's note on each variable and its split between build time and run time; Dokploy's plain paste of a whole .env.
- **For source and build, less is the improvement.** Coolify's forty fields and Dokploy's seven tabs are the heaviness to avoid. Stackstead's ten fields cover the same ground because the builder works the rest out.
- **Missing from Dokploy, Coolify and Stackstead's own Source screen:** a plain sentence of what will trigger a deploy ("every push to main that touches these folders").

The owner agreed to the proposal ("Yes, draw them", 2026-11-10). Three pieces are drawn from it:

- `v2/service-variables.html`: one list in three groups by where a value comes from (set on this service, shared by production, made by Stackstead). A secret shows "Set" with Reveal; a value that points at another service links to it; a change that is not live is marked on its row. Above it, what needs attention: a required variable with no value, and a secret-looking name in plain text.
- `v2/service-source.html`: a strip of how it is built now, then about ten fields in three groups (where the code is, how it is built, when it deploys), ending with a plain-words summary of what triggers a deploy. Beside it: recent builds, the build cache, and where builds run.
- `v2/staged.html`: changes that are saved but not live. The bar in its four states (waiting, going live, done with Undo, failed with the old version still running), the marks on a row, and the review that lists each change as before and after, says what deploying does, and runs checks.

## What the references do for deployments

Compared on 2026-11-10, before this piece is drawn, from their screens and from Dokploy's and Coolify's code. Stackstead's own pipeline page, approved in Phase 3 (`demo/pipeline-v2.html`), was looked at again; a picture of it is in `shots/_ref/`. A wider study of the other references is logged separately when it finishes.

| Product | The list | One deployment | What you can do |
|---|---|---|---|
| Dokploy | "The last 10 deployments": a card each with Done or Error, the commit message, the commit, how long ago and how long it took, View and Delete | A dialog with one raw log | Kill Build, Cancel Queues, Clear deployments, and a rollback setting |
| Coolify | "Deployment history", filtered by state, source and server, with pull requests marked | One raw log: timestamps, find, follow, extra debug lines on demand, copy and download with secrets hidden | Cancel; roll back to one of the images it kept |
| devpush | Rows with a state, an id, the environment, when, branch and commit message | State, time taken, environment, server, branch, commit; a red banner with one sentence ("Service web exited with code 1 during release"); then one raw log | Visit |
| Zeabur | Not seen | On the service's page: "Rolling out 2/3" and a bar, "2 of 3 replicas ready" | Not seen |
| demo v4 | Every deployment of every service: filters by state, a number, service and environment, the change with commit and branch, what started it and who, when, how long; a Queue button | Stages, the build log, the settings it ran with and what changed, roll back, "Debug with AI" | Roll back |
| Stackstead today | A service's deployments, and a trigger log of every request to deploy with what happened and why | Every step on a time line, with waiting drawn apart from running; each step has its own log; banners offer what the state allows | Cancel (the build really stops); retry from the step that failed, reusing what was built; go live without waiting for checks; restore the database snapshot; roll back; promote |

What this shows:

- **Every reference shows one raw log.** None splits a deployment into named steps with their own logs, shows waiting apart from running, or retries from the step that failed. Stackstead's Phase 3 page already does all three.
- **Ideas worth taking:** Coolify's log tools (find, follow, timestamps, copy and download with secrets hidden); devpush's one sentence in a red banner saying what failed; Zeabur's "2 of 3 copies ready" while new copies start.
- **So this piece is the approved pipeline page in the new frame,** plus the list and rolling back, which have no drawn form in the new design yet.

The wider study came back cut short. It read ZaneOps, Peon, temps and devpush in code, and Openship in part; the other references were not reached. What it adds:

- **Only temps shows named steps with a log each.** The other four show one raw log, most often fetched again every 2 seconds.
- **Only temps says why a deployment failed in plain words,** with a way to fix it and a button to the right setting. Nobody marks the log line that caused the failure.
- **"Rollback" means three things.** Peon and devpush build the old commit again. temps and Openship start the image they kept and build only when it is gone. ZaneOps deploys an old deployment again. Only Openship says which, before you confirm, and it says the data is left alone.
- **Dokploy's rollbacks are off until you switch them on and choose a registry;** its confirmation asks only "Are you sure?". Coolify lists the images it kept by commit code and starts at once. Both were read in their code.
- **A second push splits them.** ZaneOps and Peon queue it. temps and devpush let the newest win and stop the older one.
- **Nobody lists the pushes that did not deploy.** Stackstead's trigger log already does.

The rest of the references were read afterwards, when the owner asked for the earlier pieces to be gone over (Zeabur, HivePaaS and the rest of Openship in code; Stormkit, Dokku, seelf and Kamal in part; CapRover's server only):

- **Named steps with a log each are rare:** only Stormkit, and Zeabur per build container. Openship has six named phases above one log. The others show one raw log, fetched again about every 5 seconds.
- **A reason with a fix is rare:** Zeabur for every build failure ("The build ran out of memory. Raise this project's build memory, or make the build smaller", with a link), Openship for a few named cases. The other six show the log or a code.
- **Cancel really stops the work in four** (Openship, HivePaaS, Dokku, Stormkit). Nobody retries from a step.
- **A second push gets three answers:** refused (Dokku, Kamal), queued (HivePaaS, Stormkit, seelf, CapRover), or the newest wins (Zeabur, Openship for pushes). Only Openship tells you a push was replaced.
- **Rollback rarely says what it leaves alone:** Openship ("code only, data is unchanged") and Zeabur (later settings are undone; config files and secrets stay). HivePaaS has no rollback; seelf's is a rebuild with today's variables; Kamal refuses when the version is not kept.
- **Nobody keeps a full record of pushes that did not deploy.** Stackstead's trigger log does.

The owner agreed to the proposal ("Yes, draw them", 2026-11-10), and asked whether the pipeline page was the approved `demo/pipeline-v2.html` or something else. It is that page, moved into the new frame. Three pieces are drawn:

- `v2/service-deployments.html`: a service's Deployments section. What is live now and since when; the deployment that is running, with its nine steps; every deployment with its state and one reason, the change, what started it, when and how long, with "Go back to this" on the versions that ran; then every request to deploy and what happened to it, with why.
- `v2/deployment.html`: the pipeline page for one deployment, in four states (Building, Waiting for checks, Failed, Live; the switch at the top right, or `?state=`). The state and one sentence, six facts, then the steps on a time line beside the chosen step's log, which can be searched and downloaded. Waiting is drawn hatched and grey, apart from running. When it fails, the cause and the fix come first in plain words with "Retry from the release step" and "Restore the snapshot", and the log line that caused it is marked.
- `v2/rollback.html`: going back to an earlier version, its steps side by side: choose the version by what it changed; see what comes back and what does not, with what the database went through since and the choice to restore the snapshot too; confirm, with a note for the team. And what is asked when the image is no longer on the server: copy the exact image from another server, or build it again, marked as a rebuild.

What changed from the approved page, and what is not drawn:

- **The banners became the sentence under the title.** Only a failure gets its own block, as the page order says.
- **Waiting is grey, not amber.** In this design amber means something needs attention, and waiting for GitHub's tests does not.
- **GitHub checks is drawn as waiting,** with each check under it running or done. The approved page drew it as running.
- **One service is shown, not a group of four,** so parent steps do not fold. Folding stays for groups.
- **Not drawn:** the notice that a newer push will replace this deployment; a failed deployment that a later one has already overtaken, where "Retry" would be wrong and "Deploy this commit again" takes its place; the pipeline page of a roll-back itself.
- **Drawn but not built yet:** "usually 2m 40s" beside the running time; "with no alerts" on a version you can go back to; the note for the team; the count of release steps run since a version; the marked log line; the plain-words cause of a failure.

## What the references do for domains and routing

Compared on 2026-11-10, before this piece is drawn, from Dokploy's and Coolify's code; no pictures of their domains screens are in the folder. Stackstead's own guide (`docs/site/src/content/docs/domains.md`), what the dashboard has today, and demo v4's Domains page were looked at again. A wider study of the other references is logged separately when it finishes.

| Product | Adding a domain | Help with DNS | The HTTPS certificate | Redirects, passwords and the rest | Every domain in one place |
|---|---|---|---|---|---|
| Dokploy | A dialog of about eleven fields: host, path, internal path, strip path, container port, custom entrypoint, HTTPS, certificate provider (None, Let's Encrypt, Custom), custom resolver, and middlewares typed by their Traefik names. A button makes a free sslip.io address, which has no HTTPS | A "Validate DNS" badge to click on each domain: "DNS Valid", "Behind Cloudflare", or "resolves to X but should point to Y". A help dialog: add an A record, wait 15 to 30 minutes | A badge "Cert: letsencrypt". Whether it was issued, or why not, is not shown. Uploaded certificates have their own page with expiry | Redirects sit on the Advanced tab as a pattern and a replacement, with two presets (to www, to non-www). A password sits under Advanced, Security. The proxy's raw file can be edited. A domain can be switched off. Compose domains need a redeploy | A table: service, host, path, port, entrypoint, protocol, certificate, created, status, with filters |
| Coolify | A dialog with the address in parts, and "Generate domain" from the server's wildcard domain. Saving checks DNS and asks "add it anyway?" when it does not point to the server | A DNS state per domain, checked in the background. "Check all DNS". A list of the records still missing as Type, Name, Value, with a copy as a zone file. A Cloudflare button in the hosted version | Automatic. No state on this screen | Per domain: protocol redirect, www redirect, internal port, and whether search engines may index it. For the service: HTTP to HTTPS, and permanent or temporary redirects | Not found |
| demo v4 | Not drawn | "Fix DNS" on the row, "Connect DNS provider" | Issuer, "renews automatically", days left; "Waiting for DNS" | A redirect column | The Domains & HTTPS page: one sentence, four numbers, every address with its service, DNS state, certificate and redirect |
| Stackstead today | One field, and a tick for www. More options: http to https, only this path, a password. Every app has a temporary address with HTTPS from the start | Four DNS states, each with the exact record to fix. With Cloudflare connected it makes the record itself | Five states, with days left, and the reason when issuing fails. Certificates through DNS and one wildcard for all apps, with Cloudflare | www, http to https, a path, a password. Changes apply at once, with no deploy | On each service only. No page of all domains yet |

What this shows:

- **Dokploy shows its proxy's own words:** entrypoint, resolver, middleware, strip path. Stackstead's one field is the improvement to keep.
- **Coolify's newest screen is the reference to beat:** a DNS state per domain, one button to check them all, and the missing records listed ready to copy.
- **Neither says whether an automatic certificate was issued, or why not.** Stackstead already does.
- **Nobody checks the whole way in:** DNS, the open ports, the certificate, the proxy and the app answering. Each checks DNS only. And nobody says what a domain points at now, before you take it over.
- **What they have and Stackstead does not:** redirects you write yourself (Dokploy), a switch for search engines and permanent or temporary redirects (Coolify), switching a domain off without removing it (Dokploy), and a page of every domain (Dokploy, demo v4).

### The other references, read before drawing

The owner asked, when drawing began from Dokploy and Coolify alone: "is your drawing not waiting for the others?? openship and the rest??" It was not, and it should have been. Drawing stopped until the rest were read. From here on the whole study comes first for every piece.

Read in code: Zeabur, temps, Openship, Peon, HivePaaS, ZaneOps and devpush. In part: Stormkit (its screen's words) and CapRover (its server; its dashboard is not in the folder). From their documents, because they have no domains screen: Dokku, seelf and Kamal. Fourteen of the claims below were checked again in the code.

| Product | Adding a domain | Help with DNS | The HTTPS certificate | The rest | When it takes effect | Every domain in one place |
|---|---|---|---|---|---|---|
| Zeabur | The host name only; the port shows as "Sends to" in the review | The record as Type, Name, Value **under the field before you add it**, and again on the row. Checked for you, with "Check again". States in words: "Valid configuration", "Points elsewhere", "Not confirmed". "Points elsewhere" adds "That's expected behind a CDN or proxy" | "Certificate valid until", or "Certificate failed" with "retries on its own" and the issuer's own words folded away. A separate sentence for Let's Encrypt's limits, and for the limit sslip.io shares | Small named panels per domain: "Redirect or password" ("When someone opens it: show the service, or send them to another domain"), "Maintenance and error pages". IP limits per service | A draft you review and apply, and the screen says so | Per project, with "N without HTTPS". It notices when a server's address changed |
| temps | Two levels: the platform's domains with "How it gets HTTPS", then a project picks one | "DNS A record required" with the record; links to outside checkers | Through the web or through DNS, or uploaded ("not renewed automatically"). Expiry, renewal history, "Order error" with its kind | Redirect in the form; security headers, rate limits and IP lists in the project's security settings | Not said | **A real page:** "Every domain this install serves, and how each gets HTTPS", with status, HTTPS source and expiry |
| Openship | Custom domain, "Maps to port", "Include www"; one domain is the main one | The records before you add, "so propagation starts now". **Checks on a schedule and says so:** last check, next check, failed attempts, "Retry now". Also tries the app's port: "Nothing responded on port 3000, requests may 502" | A state you can press for the reason; "Renew SSL"; an upload | www choices (apex, www or both); an editor for redirects, rewrites and headers | Mixed, and said: "takes effect on your next deploy" | An empty page |
| Peon | A list of addresses and three switches | The record with copy buttons, and a line to run yourself: `dig +short` "should print" the IP. No check | Automatic "on the first request". No state | Force HTTPS, compression, strip prefix | "Redeploy to apply changes" | Not found |
| HivePaaS | Domains with a protocol, a certificate picked from a list, a redirect and a port each | None found | Certificates are things of their own: five issuers, a table with status and expiry | The most: password, allowed IPs, headers, rewrites, rate limit, per-path rules. A long technical form | Not read | A certificate table only. Preview addresses sit beside the app's (`pr-42-shop.example.com`), so one wildcard covers them |
| ZaneOps | Domain, base path, strip prefix, port, "Is redirect?" | A link to its documents | Not found | Redirect and strip prefix | Staged, applied on the next deploy | Not found |
| devpush | Routes apart from domains | The record, a "Verify" button, "DNS resolves to X; expected Y". Tells you to turn a CDN's proxy off | Automatic. No state | Strip prefix | "Deploy again to apply the verified domain" | Not found |
| CapRover, Stormkit | A domain and a few switches | A check that answers only "Verification Failed.", or a TXT record to prove ownership | Automatic or custom. No state | Password, redirect, raw proxy file (CapRover); redirects with a try-it box (Stormkit) | Not read | Not found |
| Dokku, seelf, Kamal | Commands or a settings file | None | A command or a setting | Little | On the command or the deploy | A text report (Dokku) |

What the others add:

- **The record block is common** (Zeabur, temps, Openship, Peon, devpush), but only Zeabur and Openship show it before you save.
- **A check you must press, with yes or no for an answer, is the norm.** Only Openship says when it last checked and when it will check again.
- **Only three say why a certificate failed** (Zeabur, temps, Openship). Zeabur's shape is the one to take: plain words, the issuer's own words folded away, and a sentence of its own for rate limits.
- **Only temps has a real page of every domain.** Openship left its page empty; Zeabur stops at the project.
- **Changes need a deploy almost everywhere.** Stackstead's apply at once, and no reference can say "live in a few seconds, no deploy" next to the button.
- **The extras come two ways:** HivePaaS has nearly everything as one long technical form; Zeabur has few, each in a small panel named for what it does. Nobody has both the range and the plain names.
- **Nobody joins DNS, the certificate and the app's port in one answer.** Openship's port check comes closest.

What this changed in the proposal the owner had approved ("Yes, draw them"):

1. **The record appears while you type,** before the domain is added (Zeabur, Openship).
2. **Checks run on a schedule and the row says so:** last check, next check, "Check now" (Openship).
3. **A failed certificate reads Zeabur's way:** plain words, what to do, the issuer's own words folded away, and a line of its own when Let's Encrypt says wait.
4. **"Behind Cloudflare" stays a calm state,** not a warning (Zeabur's wording; Stackstead already tells Cloudflare apart by name, as Dokploy does).
5. **Each address says what it does in a sentence:** "shows booking-api" or "sends visitors to another address", with permanent or temporary and "use temporary until you are sure" (Zeabur).
6. **One address is the main one** and can be changed (Openship).
7. **The way-in check includes the app's port** (Openship's port check), after DNS, the server's ports and the certificate.
8. **"Live in a few seconds. No deploy." sits beside the button.**
9. **The Domains page gains "how it gets HTTPS"** (temps), a "without HTTPS" count (Zeabur) and where each server's records should point.
10. **A line to check it yourself** (`dig +short`) is offered with the record (Peon).

Left for later and logged with the study: headers, rate limits and limits by IP address as small named panels; maintenance and error pages; noticing that a server's address changed; preview addresses beside the app's name; uploading a certificate.

Three pieces are drawn from it:

- `v2/service-domains.html`: a service's Domains & routing section. What needs attention with the record to change; six facts; every address with what it does, its DNS and its HTTPS; pick an address to see its way in (DNS, ports, certificate, proxy, the app) and what happens when someone opens it; redirects inside the site. `?pick=` chooses an address.
- `v2/add-domain.html`: adding a domain, its steps side by side: type it and see what it points at now and the record to change; the same with Cloudflare connected, where there is nothing to copy; watching it arrive step by step; and what it says when it does not arrive, each case with its one fix.
- `v2/domains.html`: the Domains page for the whole platform. One sentence, six numbers, what needs attention, every address grouped by project with where its records should point, how each gets HTTPS, where your DNS is kept, and what address a new app gets.

Drawn but not built yet:

- the page of every domain itself;
- the way-in check beyond DNS and the certificate: the server's ports, the proxy, and the app answering on its port;
- what a domain points at now and who keeps its DNS, said before you add it, and the record while you type;
- "checked 40 seconds ago, next check in 20" and "Check now";
- an address that sends visitors to another address (only www does today), with permanent or temporary;
- redirects inside the site; the switch for search engines; switching an address off; choosing the main address.

## What the references do for a service's logs, metrics and terminal

Compared on 2026-11-10, before anything was proposed or drawn. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit in code; CapRover's server (its dashboard is not in the folder); Dokku and Kamal, which are command-line tools; and a pass over the other ten folders (seelf, Reguant, RootPanel, shokku, peas, piku, flynn, deis, rack, capistrano, windmill), most of which have no screen for these. I checked twenty of the studies' quoted lines in the code. Stackstead's own Logs tab, its platform design and demo v4's Logs page were looked at again.

### Logs

| Product | Where, and several copies | How far back | Finding things | Reading and taking out | What it says when there is nothing |
|---|---|---|---|---|---|
| Dokploy | One container at a time, picked from a list | Docker's own, so gone when the container is replaced. Lines 100 to 5,000; since 1 hour to 30 days | Search; a level filter guessed from the text | Timestamps, pause, copy, download; "Analyze logs with AI" | "No logs found" |
| Coolify | One container at a time. "Hidden (only admins can view)" | Docker's own. Up to 50,000 lines or all | "Find in logs"; levels | Timestamps, colour by level, follow, fullscreen. **Copies and downloads hide secrets; "the live view shows the raw output"** | "Runtime logs unavailable. No containers are running" |
| Zeabur | One copy at a time (the picker shows its restart count), or History, which merges all | Live, "Previous" (the run before the last restart), and a store: hour to week | Text, and "Start with - to leave lines out". Level chips with counts and a small time line | Wrap, timestamps, follow that pauses when you scroll, "Jump to latest". Download only | **A sentence for every state:** "No previous run: the container has not restarted.", "web-abc was replaced. Showing web-xyz.", "Stream ended" |
| temps | "All containers" merges up to 20 with a label; also a page for all services | Its own store, 30 days, survives redeploys | Text, level, service, container, **deployment (sets the time range to its lifespan)**, and lines of context around a match | JSON laid out; local time; follow pauses only on a real scroll. "Copy search link" | "Connected. Waiting for this container to write a log line."; "Not showing logs from X: could not connect. Other containers keep streaming." |
| Openship | One target at a time | Docker's own; the last 100 lines, then live after you press Start | Search with next and previous | Copy, download, clear | "Container exited with code 137" |
| HivePaaS | Tabs "Aggregation", "I1", "I2", "History" | A store, off until switched on | Match case and patterns; in History, levels and normal or error output | Wrap, timestamps, text size, 19 themes, three "full" buttons. Copy, download | Five exact reasons why History is unavailable |
| ZaneOps | Under a deployment, not the service. All copies in one list, **"Filter by replica" on a line** | A store, 14 days | Text, level, dates, **"View in context"** on any line. All in the address | Colour; long lines cut with "see more" | "No logs maching the selected filters" (its typo) |
| Peon | One container | Old containers' logs kept in outside storage and **shown above the live ones with a divider** | None | Download | "No log output. Is the container running?" |
| devpush | One project page mixing deployment and runtime lines, each with a badge | A file store; runtime lines deleted after 24 hours, though the filter offers 30 days | A word; deployment, environment, date, branch | Local time, full detail on hover | "No logs yet. Deploy the project or reconnect the server" |
| Stormkit | Under a deployment | A store, 30 days, no live stream | None | Nothing | "It's quite empty in here." |
| CapRover, Dokku, Kamal, the rest | One blob of 500 lines, or a command with follow, lines, since and a search | Docker's own | A search option | Not applicable | Not applicable |
| Stackstead today | The service's Logs tab; the copy's name on each line | The last 500 lines, then live. The design keeps 14 days on each server | "Search output"; All output or Errors | **Secret values are masked before they leave the control server.** Viewers cannot open it | "No output yet. New lines from booking-api appear here as it writes them." |

### Metrics

| Product | What is measured for one service | How it is shown | Kept | Does it say what a number means |
|---|---|---|---|---|
| Dokploy | CPU, memory against its limit, disk, block and network, live only | Charts that exist while the page is open | Nothing, unless paid | No |
| Coolify | CPU and memory | Two charts; 5 minutes to 30 days | By its agent | A note that 100% means one core. "Metrics are not enabled" |
| Zeabur | CPU and memory per copy against reserved and maximum; out-of-memory and restart marks | "Current usage" with a meter, then History: 1h, 6h, 24h, 7d; per copy or total; **limit lines; replaced copies faded** | An outside store | **Yes, the only one:** "is close to its memory maximum. Going over restarts it."; "Held at its CPU limit (throttled): slower, but not restarted." |
| temps | CPU, memory, network; and from its proxy: requests, errors, response times | Three charts, a line per container; **"N running · M replaced by earlier redeploys, show"**; gaps left as gaps | 30 days raw, 90 hourly, a year daily | Alerts on another page; "No deploys in this window, rules out a release" |
| Openship | CPU, memory, network, disk; proxy counts | Live and history joined in one card | 30 days in 5-minute steps | No. Honest labels: "Current hour · still counting" |
| HivePaaS | From the proxy's log: requests, 4xx, 5xx, p95; per route by a probe; CPU, memory, out-of-memory kills | Tabs HTTP, Routes, Dependencies, Resources; a "Limit" line; top 20 paths | As long as its logs | No verdicts. **A footnote under each view saying where the numbers come from and how exact they are** |
| ZaneOps | CPU, memory, network, disk | Four cards, an average line; 1 hour to 30 days | 30 days | No |
| Peon, devpush, Stormkit, CapRover, the rest | Nothing per service (servers only, or visitor counts) | | | |
| Stackstead today | Not built for a service; servers have charts. The design: CPU against its limit, memory against its limit, network, disk; from the proxy: requests, status classes, p50, p95, p99; every 15 s, 30 days | The redesign's overview already draws four health charts with a time range | | The overview's "needs attention" says it in words |

### Terminal

| Product | Is there one, and the choices | Safety | When it cannot open |
|---|---|---|---|
| Dokploy | A dialog on one container; Bash or sh | Closing asks "Are you sure?". Nothing else found | Nothing found |
| Coolify | A page; choose a container; **a Shell mode and an Attach mode onto the app's own console** | A permission; **can be switched off per server**. Reconnects by itself | "Shell unavailable. This container does not include Bash or sh." |
| Zeabur | A dock at the bottom that stays while you move around; choose the copy | Closed after 15 minutes idle | **The best wording:** no copy running; no shell ("as is common for slim images", with a debug shell beside the app); no permission, with the exact line to send an admin |
| Openship | Opens by itself on a running service; bash if present, else sh | **A record of each session: who, start, end, how it ended, "never keystrokes".** Idle 15 minutes, 1 hour at most, 3 at once | "Start the service to open a shell."; "Waiting for the service"; after a reload, "Previous output is kept here." |
| HivePaaS | A tab; four shells | A permission and a switch per app | General errors only. **A side list of ready-made commands** (database dumps, diagnostics) that paste into the terminal |
| ZaneOps | Under a deployment; six shells and a user field | A role | Red text inside the terminal, with nothing to press |
| Peon | A section; bash, else sh | Owners and admins; 1 hour at most | "is the worker running with the terminal server?" |
| temps | No screen. Its server refuses a shell into a container that holds the Docker socket | A switch per environment | |
| Dokku, Kamal, Convox, flynn (commands) | Enter a running copy, or **run a command in a fresh copy** that is thrown away | Kamal writes non-interactive commands to a log | |
| devpush, Stormkit, CapRover, seelf, the rest | None | | |
| Stackstead today | Not built. The design: choose the copy or worker, the shell and the user; every command recorded in Activity; dangerous commands stopped before they run; plain words turned into a read-only command that runs only on a click; off per server; copy and paste that feel native | | |

What this shows:

- **Logs live in two layers almost everywhere now:** what is being written, and a kept history. Stackstead's design has both (14 days on each server) but the tab shows only the first.
- **Nobody masks secrets in live logs except Stackstead.** Coolify says outright that its live view is raw.
- **Nobody states on the screen how long logs or numbers are kept,** or whether times are local.
- **The level of a line is a guess everywhere, and nobody says so.**
- **Only Zeabur says what a number means and what happens next.** Nobody compares with usual, forecasts, or sets an alert from a chart.
- **A terminal's safety is thin everywhere:** a role, sometimes a time limit. Only Openship records sessions, and it shows them nowhere. Nobody warns before a shell opens on production, and no web panel offers a throwaway copy for risky commands.
- **Zeabur and temps write a separate sentence for every empty or broken state.** Most others have one line for all of them.

What each reference adds to the proposal:

- **Zeabur:** a sentence per state; "start with - to leave lines out"; level counts with a small time line; limit lines on charts; a verdict in words with its consequence; the no-shell case.
- **temps:** one list for all copies with a label; a deployment picker that sets the time range; lines of context; copies replaced by a redeploy hidden behind a count; "no deploys in this window".
- **ZaneOps:** "only this copy" and "show the lines around this one" on any line.
- **Peon:** the previous run shown above the live one with a divider.
- **Coolify:** the per-server switch for the terminal; attaching to the app's own console when the image has no shell; saying plainly what is and is not masked.
- **Openship:** the session record; visible time limits; "previous output is kept here" after a reload; the app's exit code said in words.
- **HivePaaS:** a footnote on where numbers come from; ready-made commands; searching with patterns for those who want it.
- **Dokploy:** explaining lines with the assistant (it sends the whole log; here one line or one group).
- **Dokku, Kamal, Convox:** running a command in a fresh copy, for work like migrations.
- **Left out on purpose:** HivePaaS's 19 themes and three "full" buttons; ZaneOps's six shells; Openship's manual Start.

The proposal sent to the owner, four pages in `v3/`:

1. **A service's Logs.** One list for all its copies and workers, live or over the 14 days kept. Search that starts plain; counts by level with a small time line; a deployment or a restart marked in the list, with the run before it above. On any line: the lines around it, only this copy, copy a link, explain. A group of repeated lines counted once. At the foot, what is true of the screen: secrets are masked, times are local, kept 14 days.
2. **A service's Metrics.** One sentence that says whether it is fine, then two groups: what visitors feel (requests, response time, errors, counted by the proxy) and what it uses (CPU and memory against their limits, network, disk). Deployments, restarts and out-of-memory stops marked on every chart; a total or each copy; compare with last week or the version before; where each number comes from and how long it is kept.
3. **A service's Terminal.** Before it opens: which copy, that changes to files are lost at the next deploy, and that the session is recorded. Then the shell, with the time left before it closes, ready-made commands for this kind of app, a dangerous command stopped before it runs, and the list of earlier sessions. And running a command in a fresh copy instead.
4. **What each of the three says when it has nothing to show or cannot open,** one sentence and one way forward for each case.

The owner agreed ("Yes, draw them", 2026-11-10). Four pages are drawn in `v3/`:

- `v3/service-logs.html`: one list for the service's three parts. Search that leaves lines out with a leading `-`; counts by level beside a small time line; what repeats, counted once; the line being read with "lines around this one", "only web", "copy a link" and "explain"; a repeated line shown once with its count; "12 new lines" while you read. The foot says what is true of the screen. `?at=deploy` shows a fixed time around a deployment, with the deployment written across the lines.
- `v3/service-metrics.html`: what needs attention in words with its fix; what visitors feel (requests, response time for half, 95% and 99%, errors); what it uses (CPU and memory with their limits drawn, network, disk). A deployment is marked on every chart, and "a week before" adds a dashed line (`?compare=on`). Below: what happened in the range, how long numbers are kept, and setting an alert.
- `v3/service-terminal.html`: three lines before you type (which part, files lost at the next deploy, the session is recorded); the shell with the time left before it closes; a dangerous command stopped before it ran, with a safer one offered; plain words turned into a command that only reads; ready-made commands for Laravel and PostgreSQL; earlier sessions; and "a fresh copy" as a place to open it.
- `v3/watch-states.html`: what each of the three says when it is empty or cannot open: seven cases for logs, six for metrics, seven for the terminal, each with one sentence and one way forward.

Drawn but not built yet:

- Logs: only the live tail, the search, the errors filter and the masking exist. Not built: the 14 days in the same viewer, the parts in one labelled list, counts and the time line, what repeats, the actions on a line, the deployment written across the lines, the count of new lines, and the foot's statements.
- Metrics for a service: none of the page exists. The design has the numbers; the comparison with a week before, the marks, and "what happened" are new here.
- Terminal: none of the page exists. The design has the choice of part, the recording, the danger list and plain words; the fresh copy, the ready-made commands, the visible time left, the list of sessions and the toolbox beside an image with no shell are new here.

One correction to sample data: the demo's clock is 22:41 on every page of `v3/`, so the running deployment began at 22:39 (attempt 2's pipeline page said 14:02).

## What the references do for a service's health check, and its resources and scaling

Compared on 2026-11-10, before anything was proposed or drawn. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit in code; CapRover's server (its dashboard is not in the folder); Dokku and Kamal from their documents, being command-line tools; and a pass over the other ten folders. I checked twenty-three of the studies' quoted lines in the code. The second study also re-checked the earlier resources study (issue #190) and corrected four of its claims. Stackstead's own guide and what the redesign already says about limits were looked at again.

### Health check

| Product | Kinds, and what happens with nothing set | The form | A check that fails during a deploy | A check that fails later | What is shown |
|---|---|---|---|---|---|
| Dokploy | A command only, under Advanced, Cluster Settings, in a dialog of ten forms. Nothing set: no check | "Test Commands", then Interval, Timeout and Start Period typed **in nanoseconds**, and Retries | Docker's own handling | Docker's own | Nothing |
| Coolify | An HTTP request or a command. The Dockerfile's own check is used until you replace it, and it says so | Method, scheme, host, port, path, expected code, expected text; interval, timeout, retries, start period in seconds | Enabling warns: "If the healthcheck fails, your application will become inaccessible." | A restart limit stops the app and tells you | Not on this screen |
| Zeabur | HTTP, a port, a command. **Three checks named by what they do:** "Traffic check", "Restart check", "Startup check" | Per check: kind, path, port, command, "Every (s)", "Failures". A button "HTTP on 8080" fills it in | The new copy gets no visitors until it passes; "Rollout stuck" | The restart check restarts it; "Keeps crashing", "Stopped retrying" | "2 of 3 replicas ready"; the failure count and what the check printed. **Warns when there is no check: "Running only means the container started."** |
| temps | Automatic, HTTP, a port, "stays running", a command. Automatic is a GET on `/` when there is a port | Path, timeout, interval, "Startup timeout"; the command typed as a JSON list | The old copy keeps serving; the deployment fails after 5 minutes | **Nothing by design:** "No probe failure triggers automatic restart, rollback or reschedule". It marks and alerts | Healthy, unhealthy, unknown per copy, with history for 7 days |
| Openship | Off by default: "the deploy finishes as soon as your app is running". On: a port or a path, and a watch for restart loops | Two switches and "If a check fails": keep it live and flag it, or "Fail the deploy and keep the previous version serving" | Your choice of the two | A sweep raises "Failing health checks" and "Crash looping" | Healthy, Unhealthy, Crash loop, Down, Unknown |
| HivePaaS | The image's own, none, or a command; and separate scheduled checks of any address | Docker's fields; the scheduled check has expected code and body | Not found | Restart policy fields. The scheduled check tells you "when the result changes" and "a check that stays healthy sends nothing" | success or failure |
| ZaneOps | A path or a command. Nothing set: running counts as healthy | Type, value, port, timeout, interval | Retried every 5 s; the previous deployment comes back on failure | Marked Healthy, Unhealthy or Restarting | Ten states. The reason is stored, not shown |
| Peon | An HTTP check, off by default | Eleven fields in Docker's words | With "Rolling update" on: "removing new container, keeping the previous one" | Docker marks it | Seven states |
| devpush | A path through the proxy, default `/` | One field: "Health check path" | In place: "zero downtime is not guaranteed" | Nothing | "Running" (no check) is a different badge from "Healthy" |
| Dokku, Kamal (commands) | Dokku: path, command or "up for 10 s", typed startup, readiness or liveness. Kamal: GET `/up` | A file; Dokku has `checks:run` to **run a check now** | No visitors until it passes | Dokku: restart up to 10 times. Kamal stops checking once it is up | Lines in the terminal |
| Stormkit, CapRover, seelf, the rest | None for a running app. Stormkit runs commands after a deploy; flynn, deis, Convox and Reguant have a simple check | | | | |
| Stackstead today | One choice of five: a path answers, a port accepts, a command exits with 0, the image's own check, or "stays up for 10 seconds", which is the start and is marked **Weak** | The choice, its path and port, and "Wait at most" (5 minutes) | Visitors switch only after it passes; a failure leaves the current version. One message already finds the cause: "It listens on 8000: set the port to 8000." | Not said in the guide | Weak is marked. No last result |

### Resources and scaling

| Product | The fields | Does it know the server | Copies | Scaling by itself | When a limit is hit |
|---|---|---|---|---|---|
| Dokploy | Memory limit and reservation **in bytes**, CPU limit and reservation; "remember to click Redeploy" | No | "Replicas", for a cluster | None | Nothing |
| Coolify | Seven: CPU limit, CPU set, CPU weight, memory reservation, memory limit, swap limit, swappiness, in Docker's units | No | On a cluster only | None | A restart limit |
| Zeabur | Reserved and maximum, for CPU and memory, with one sentence that explains both. Size presets only when creating | "Largest node: 4 cores, 8 GB" under the fields, not checked there. **The review says "Not enough room"** and what happens next | 0 to 1,000; the review says "3 → 5 replicas", "stays up" or "down briefly" | Add-ons for the cluster, no form | **Said in words:** "ran out of memory and was stopped", "Held at its CPU limit (throttled): slower, but not restarted", with what to do |
| HivePaaS | A long expert form: reservation, limit, PIDs, swap, swappiness and more | Not beside the fields. Home says "Memory limits exceed node memory on" a node | A number, on a cluster | **The only real rules:** least and most copies, by requests in flight or CPU, a delay, "Test It", and "Latest Scalings" with a Why column | Counts out-of-memory stops |
| temps | CPU and memory, request and limit. One memory box has four meanings (default, uncapped, empty, 0) | No | A number, at least 1 | Sleep when idle: "currently sleeping. It will wake on the next request." | "Last termination was an OOM kill", with an "Edit limits" button beside it |
| Openship | **Cards by size:** Full capacity (the start), Micro, Low, Medium, High, Extra large, Custom | **Yes:** "Machine: 4 vCPU · 8 GB"; a card too big is marked "Exceeds this machine", and the server refuses it | Workers 1 to 100 on one server; a scheduler is always single | "Auto Sleep" or "Always On" | An out-of-memory stop becomes an incident; it warns that the exit code alone "does not prove" it |
| ZaneOps | CPU and memory, a box and **a slider that ends at the server's size** | The slider's end | Always one; a manual sleep | None | Nothing found |
| Peon | CPU and memory as free text | No | None | None | Nothing |
| devpush, Stormkit, seelf | None per service | | | Stormkit stops an idle process after 10 minutes | |
| CapRover, Dokku, Kamal, flynn, deis, Convox | A count of copies and limits by command or file. CapRover allows one copy only when the app keeps data | No | By command | Dokku and Convox on a cluster, in a file | Nothing |
| Stackstead today | CPU limit in cores and a memory limit; no start values | No (issue #189) | Up to 20 on one server, with no downtime; "One copy at a time" for apps that must never run twice | None | The app is restarted over its memory limit. Only builds report it |

What this shows:

- **Health checks are mostly Docker's own form with Docker's own words.** Only Zeabur names a check by what it does. Dokploy asks for times in nanoseconds.
- **Nobody lets you try a check before saving,** and almost nobody shows the last result. Dokku's command to run a check now is the nearest.
- **After a deploy almost nobody acts on a failing check.** temps says outright that it never does. A service that keeps restarting is its own state in only three.
- **Nobody shows the use, or what the server has left, beside the limit.** Use is on another tab everywhere.
- **Nobody suggests a size from what the service really used,** and nobody has a button that raises a limit after it was hit.
- **Only Openship refuses a size the machine does not have;** nobody counts what the other services already hold.
- **Real rules for scaling exist only in HivePaaS,** which runs on a cluster. On one server more copies share the same machine, so the rule that matters is whether they fit.

What each reference adds to the proposal:

- **Zeabur:** checks named by what they do; a sentence built from your values before saving ("A replica gets no traffic until GET / on port 8080 succeeds"); the warning when there is no real check; one sentence for limit and reservation; "Not enough room" in the review; CPU held back said differently from a memory stop.
- **Openship:** sizes as cards with "Exceeds this machine"; "Fail the deploy and keep the previous version serving" as a plain choice; a scheduler that is always single; the caution that an exit code alone does not prove memory.
- **temps:** an honest "unknown"; a history of results; "Edit limits" beside the out-of-memory notice; the sleeping notice.
- **Coolify:** showing the image's own check and saying when yours replaces it; expected text in the reply; a stop after too many restarts.
- **ZaneOps:** a control that cannot go past the server's size.
- **HivePaaS:** if scaling by itself ever comes: least and most in plain bounds and a list of scalings with why.
- **Dokku:** running a check now.
- **devpush:** "Running" and "Healthy" as different words.
- **Left out on purpose:** times in nanoseconds or as Docker's four timing boxes; CPU set, CPU weight, swappiness, PIDs; a request and a limit for everything; HivePaaS's rules for scaling, which need a cluster.

The proposal sent to the owner, three pages in `v3/`:

1. **A service's Health check.** Two questions in plain words: when is a new version ready, and what if it stops answering later. The kinds as a choice, filled in from what was read (the port, the image's own check). "Test now" with the answer, how long it took and what came back. One sentence, built from your values, that says what will happen. Beside it: each part's state now, the last results as a strip, and restarts.
2. **A service's Resources & scaling.** Sizes as cards, with a suggestion from what it really used in the last week. For CPU and for memory, one line each: what it uses now, its limit, and what edge-01 has left. What happens at each limit, in one sentence. Copies per part, with the scheduler held at one and why. A fit check that counts the other services and room for builds.
3. **What both say when something is wrong:** a test that fails, each with its cause; a weak check; a service that keeps restarting; a size that does not fit; and after it was stopped for memory, the sentence with a button that raises the limit.

The owner agreed ("Yes, draw them", 2026-11-10). Scaling by itself is left out on purpose: on one server more copies share the same machine, so the rule that matters is whether they fit. Sleep for a staging environment is a later idea. Three pages are drawn in `v3/`:

- `v3/service-health.html`: six facts about the check now; "When is a new version ready?" as a choice of five kinds, with the address and port read for you and the image's own check shown; "Test now" with the answer, the time it took and what came back; two sentences built from the values; and "What if it stops answering later?", tell me or restart it. Beside it: each part's state (web healthy but slow, the queue worker running, the scheduler on time) and the last 2 hours of results as a strip.
- `v3/service-resources.html`: a suggestion from the last 7 days with one button; sizes as five cards; for CPU and for memory one line each with the use now, the 7-day peak, the limit and what edge-01 has left; copies with a fit check that changes as you count (`?copies=2`); "one copy at a time"; and beside it what the limits did and the room on the server.
- `v3/health-resources-states.html`: a test that fails, in five cases with their causes; four sizes that do not fit; a weak check with what was found; after a stop for memory, with "Raise it to 1.5 GB"; a service that keeps restarting; and parts that must run once.

Drawn but not built yet:

- Health check: the five kinds, the address, the port and "wait at most" exist. Not built: "Test now" and its answer; reading the address and the image's own check for you; "what if it stops answering later" with a restart after failures and a stop after too many; each part's state with its last result; the strip of results; "not known" as a state.
- Resources: copies, the two limits, "one copy at a time" and the stop time exist. Not built: sizes as cards; the suggestion from real use; use, peak and the server's room beside each field; the fit check that counts builds and the other services (issue #189); a refusal above the server's size; the sentence after a stop for memory with its button; a count of how often a limit was hit.

## What the references do for a service's storage, and its workers and scheduled jobs

Compared on 2026-11-10, before anything was proposed or drawn. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit in code; CapRover's server (its dashboard is not in the folder); Dokku and Kamal from their documents, being command-line tools; and a pass over the other ten folders. I checked twenty-two of the studies' quoted lines in the code. Stackstead's own guide, its platform design and what the redesign already says about booking-api's parts were looked at again.

### Storage

| Product | Kinds, and the form | What it shows afterwards | Does it say what is lost | More than one copy | Removing |
|---|---|---|---|---|---|
| Dokploy | A folder of the server, a named volume, or a file with its content; on the Advanced tab | The list | No | Warns only for a cluster | "Are you sure you want to delete this volume?" |
| Coolify | A volume (name, path inside), a file, a file or folder of the server. For previews: "Adds -pr-N ... so each preview uses isolated data. Disabling it shares production data with previews." | **Whether a backup is on for each row, and where it goes** | No | Not found | Type the storage's name |
| Zeabur | A path, a size ("A volume can grow but never shrink"), read-only | **How full it is**, where it is kept, which services use it; a file browser with a "Kept" column | **Yes, alone:** "Files anywhere else in the container are lost on restart", and it spots a known database that keeps its data on no volume, with a one-click fix | Warns in the plan before applying | Removing keeps the data; deleting says the data goes |
| temps | A name, a size, "Keep the data when the volume is deleted" (on); then a path. **Refuses** `/`, `/proc`, `/sys` and more, with the reason | Where the data is; "The next deployment mounts 1 attached volume." | No | **Refused** with more than one copy | The words change with what will really happen; a typed name only when data goes |
| Openship | "On the host", "Inside the service", read only. Folders of the server are off unless the operator allows them | **Bytes used** per volume, measured when asked | No | Not checked | "Start with empty storage" keeps the old one: "Its previous data and backups will be kept." |
| HivePaaS | Volumes are things of their own, with Docker's options; the Docker socket is never allowed | A table; which apps read this app's storage; "Reset permissions" | No. It warns when the folder already has data | Warns where copies are set | "Also delete the stored data", unticked |
| ZaneOps | Mode, path inside, path on the server, name; another service's volume; files | A list | No | Not found | Refused while shared |
| Peon | A name and a path | A list | No | Not found | Deleting the service deletes its volumes |
| devpush, seelf | From the Compose file only | | seelf warns in the deploy log that a folder of the server "is not supported" | | devpush: "Persistent volumes are retained for 7 days" |
| Dokku, Kamal, CapRover | A command or a file. Dokku has presets for who owns the files. CapRover holds an app with data at one copy | Reports in the terminal | Dokku's documents warn of data loss under `/app` | One copy (CapRover) | Dokku keeps the server's folder unless told otherwise |
| Stackstead today | A named volume with a path. The Compose import names unnamed volumes and says so, and turns a small mounted file into a variable placed as a file | The name and the path | The redesign's terminal page says it; the product does not | A database always runs one copy | Volumes are kept when a service is deleted |

### Workers

| Product | More than one process of the same app | The form | Deploying together | What is shown |
|---|---|---|---|---|
| Dokploy, Coolify, Zeabur, temps, HivePaaS, ZaneOps, Peon, devpush, Stormkit, CapRover, seelf | **No.** A worker is a second application or service with no port | | Deployed on its own | |
| Openship | **Yes: "Workers & schedulers"**, kinds Web, Worker, Scheduler | Name, type, command, copies (1 to 100), "Single instance", a stop time. **Suggested from the code** (Laravel's queue and scheduler, Sidekiq), never started unasked | Same image always. New workers start beside the old; a scheduler stops first. A part that dies in its first 15 seconds fails the deploy | Per copy: state, restarts, logs |
| Dokku, Kamal (commands) | Yes: process types from a Procfile; roles | A line per type | One version for all; a stop signal, a wait, then a hard stop | Reports in the terminal |
| Stackstead today | The design says workers are "processes of the same service". **Built: a worker is its own service, tied to the app by a deploy group** so they deploy together and never run different versions | A service with no port | Together, with the release step | Its own page |

### Scheduled jobs

| Product | Where the command runs | Entering the schedule | Runs | A run that fails or is missed |
|---|---|---|---|---|
| Dokploy | Inside the running container | A cron line with seven presets; a time zone picker | "Run manually"; output kept | Nothing found |
| Coolify | Inside the running container | "daily" or a cron line; "Runs in the server timezone" | Recent runs with output | **"Disabled because it keeps failing"** |
| Zeabur | A new container copied from the service. It stays on the old image after a deploy, and says so | A cron line, **read back in words**; a time zone; **"If the last run is still running": skip, run both, or stop the last** | The newest 50; "Run now"; pause | Feeds the service's diagnosis |
| temps | A new container from the current version; set in a file only | A file | The last 10 | **A skipped run is recorded with its reason.** A separate page notices outside jobs that never started |
| HivePaaS | Inside the running container | An interval or a cron line, with **"Next Runs" listed** and the time zone named | Tasks with live output; "Run Now"; cancel | A notice per job |
| Openship | On the server itself, on a page apart from the app | A cron line in UTC | Trigger, attempt, exit code, output, live; "Run now" | A notice per job; a run cut off by a restart is closed as "Interrupted" |
| Peon | Inside the running container | A cron line; the clock is not said | Runs with output | A notice |
| Stormkit | A web address is called, no command | A cron line with a link to a site that explains it; a note "who to ping when it breaks" | Past calls | Retries for 5 minutes |
| Dokku (commands) | A new container from the current image | A file; allow, forbid or replace overlap | Output only by mail | Mail |
| ZaneOps, devpush, CapRover, seelf, Kamal | None for an app | | | |
| Stackstead today | A scheduled service starts for each run and stops after | A five-field cron line, in the server's time zone | The last 100 with start, duration, exit code and output | An overlapping run is skipped and says why |

What this shows:

- **Only Zeabur says what is not kept.** Everyone else says volumes "keep data across deploys" and leaves the rest to be found out. Nobody reads the folders an image declares, and nobody notices a service writing where nothing is kept.
- **How full a volume is, is shown by two** (Zeabur, Openship). Nobody shows how fast it grows.
- **Deleting is split:** kept unless you tick (HivePaaS, temps, Dokku) or gone with the service (Peon, seelf). Only devpush keeps a deleted volume for a while, and it has no button to bring it back.
- **Workers inside the service exist in one panel only, Openship.** Everywhere else a worker is a second service, which is also what Stackstead builds today, against its own design.
- **The schedule is a raw cron line everywhere.** Zeabur reads it back in words, HivePaaS lists the next runs; nobody does both, and only Dokploy has presets.
- **A job that did not run is nearly invisible.** Only temps records a skipped run with a reason.

What each reference adds to the proposal:

- **Zeabur:** the sentence on what is lost and a "kept" mark per place; how full, and what happens when full; removing against deleting, said truthfully; the overlap question in its own words; the schedule read back.
- **temps:** refusing dangerous paths with the reason; saying where a change stands ("the next deployment mounts it"); the skipped run as a row; running a job on the current version.
- **Openship:** workers as rows of the service, suggested from the code; a scheduler held at one copy; bytes used; "start with empty storage" that keeps the old data.
- **Coolify:** the backup state on each storage row; previews with their own copy of the data; a job switched off after failing again and again.
- **HivePaaS:** the next runs listed with the time zone; the warning when a folder already holds another database's data; keeping data unless a box is ticked.
- **Dokploy:** presets for a schedule.
- **devpush:** keeping a deleted volume for 7 days.
- **Dokku, Kamal:** a wait before a hard stop, per part; who owns the files.
- **Left out on purpose:** folders of the server mounted in (Stackstead refuses them on import already); Docker's mount options; jobs that run on the server itself; calling a web address on a schedule.

One thing for the owner to settle. The platform design says workers are processes of the same service, and the redesign's menu already shows "Workers & scheduled jobs" inside booking-api. The product today makes a worker its own service in a deploy group. The proposal draws the design's shape: a deploy group is shown as one service with parts. Building it means either changing the model or showing groups that way.

The proposal sent to the owner, three pages in `v3/`:

1. **A service's Storage.** One sentence on what is kept and what is not. Each kept place with how full it is, how fast it grows, when it was last written and whether it is backed up. Places the service writes to that are not kept, found for you, each with "Keep it". Adding a place with paths suggested from the image and the kind of app, and dangerous ones refused with the reason.
2. **A service's Workers & scheduled jobs.** Workers as rows under the web part: command, copies, state, and how long one may take to finish a job when stopping; suggested from the code. Scheduled jobs with the schedule in words, the next runs with the time zone, the last result, and "has not run since". One job opened: where it runs, what to do if the last run is still going, and its runs with output.
3. **What both say when something is wrong:** a full volume; a path that is refused; a folder that already holds data; removing against deleting, and a deleted volume kept for 7 days; a worker cut off during a deploy; a run that failed, was skipped or was missed; a job switched off after failing again and again.

The owner agreed ("Yes, draw them", 2026-11-10) to the question "Draw the three pages, with workers shown as parts of the service?". So the redesign follows the platform design: a worker is a part of its service, and what is built today, a second service in a deploy group, is to be shown or rebuilt that way (issue #203). Three pages are drawn in `v3/`:

- `v3/service-storage.html`: one sentence on what is kept and what is lost; "It writes to a folder that is not kept" under Needs attention, with "Keep this folder" and "It is fine to lose"; each kept folder with what it holds, how fast it grows, when it was last written and whether it is backed up; a file placed from a variable; "Keep another folder" with folders found for you; "Where else it writes", each place marked growing or fine to lose; and how its storage behaves with more copies, in previews and after a delete.
- `v3/service-workers.html`: the parts that keep running as rows (web, the queue worker, the scheduler) with the command, copies, state and what happens when each is stopped; a worker found in the code and never started unasked; the order of a deploy in one line; scheduled jobs with the schedule in words, the next run and the last result; and one job opened, with the cron line beside the words, the next three runs with the time zone, "If the last run is still going", "Give up after", "If it fails", and its runs, one of them missed with the reason.
- `v3/storage-workers-states.html`: nine cases for storage (two refused paths, a folder with the image's files in it, another database's files, filling up, removed against deleted, two copies on one folder, the wrong owner), seven for workers (cut off in a deploy, did not stay up, keeps restarting, the stop signal not reaching it, the scheduler's handover, stopped by hand, none) and nine for jobs (failed, skipped, missed, given up on, switched off after 5, "has not run since", a schedule not understood, the night the clocks change, none).

Two things were dropped after looking at the pictures. A column of row buttons made both tables wider than their panels, so the folder or the part is the link. The count beside "Workers & scheduled jobs" in the menu added workers to jobs, which nobody asks for, so it is gone.

Drawn but not built yet:

- Storage: a named volume with a path exists, and the Compose import names volumes and turns a small file into a variable. Not built: the sentence on what is lost; how full a volume is, how fast it grows and when it was last written; the backup state on each row; noticing a write to a folder that is not kept; folders suggested from the image and the kind of app; paths refused with the reason; the warnings for a folder with the image's files, another database's files and the wrong owner; removing against deleting, with 7 days and "Bring it back"; a preview's own storage.
- Workers: a worker exists as its own service in a deploy group. Not built: workers as parts of one service (issue #203); a worker suggested from the code; a stop time for each part; a scheduler held at one copy and stopped first; the notice when a worker was cut off in a deploy; the check that the stop signal reaches it; a size for workers apart from the web part.
- Scheduled jobs: a service that runs on a schedule exists, with a cron line in the server's time zone, the last 100 runs, and an overlapping run skipped with its reason. Not built: several jobs inside one service; the schedule read back in words with the next three runs; "Run both" and "Stop the last one"; "Give up after"; switching a job off after 5 failures; a missed run as a row; "has not run since"; "Run now" and "Pause"; the suggestion for a schedule that is not understood.

## What the references do for a service's networking, deploy behaviour, notifications and danger zone

Compared on 2026-11-10, before anything was proposed or drawn. These are the last four sections of a service's setup. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit in code; CapRover's server (its dashboard is not in the folder); Dokku from its documents and Kamal from its code, being command-line tools; and a pass over the other eleven folders. I checked thirty-three of the studies' quoted lines in the code and all were there. Stackstead's own settings code and its platform design were read again.

### Networking

| Product | How another service reaches it | Opening a port to the outside | Does it say who can reach it | Limits on who gets in |
|---|---|---|---|---|
| Dokploy | Shown for databases only: "Internal Host" and "Internal Connection URL". **Every service on a server shares one network** unless you detach it | "Published Port", mode, "Target Port", protocol. "the ports allows you to expose your application to the internet". No warning | No | "Add basic auth to your application" |
| Coolify | A block "Internal access": hostname with copy, the network, ports, aliases. "Internal hostnames are only reachable by resources connected to this Docker network." | "Port mappings", with "Rolling update is not supported if you have a port mapped to the host." A database: "Private" or "Public through TCP proxy" | In part. It **checks the PORT variable against the form**: "PORT mismatch detected". "No ports exposed ... This behavior is normal for background workers" | One username and password. A maintenance page |
| Zeabur | "Private network": "Other services in the cluster connect to it at these addresses. The internet can't reach them." | "Public ports", **with the risk said**: "is a database. Anyone on the internet can connect to it." "Its own password is then all that protects the data, and bots try common passwords on open database ports within minutes." | Closest: "can't receive connections ... A background service that only makes outgoing connections needs neither" | "IP limits" in and out; a password per domain |
| temps | Not shown; linking a database puts its values in the app's variables | A "Host port" field | No | Allow or block IP addresses per project, **with "Your address:" beside the list**; a password; rate limits |
| Openship | "Internal address": "Other services reach this one at this address." | Marks "Publicly exposed" or "Internal only" | In part | A shared password. **"Saved, but not confirmed on the edge ... do not share it as private yet."** |
| ZaneOps | "You can reach this service using these values", two names with copy | A form whose only warning is "Adding ports will disable zero-downtime deployments" | No | A password per environment |
| Peon | A database gets "URL (internal)" and "URL (public)", the second saying how to get one | "Publicly accessible ... Prefer keeping this off and using private networking when possible." | No | None found |
| HivePaaS | Networks and aliases | "Not reachable from outside the cluster. To expose it, add a TCP domain" | In part | A password |
| devpush, Stormkit | Nothing found | | | |
| CapRover, Dokku, Kamal | By name on a network | Host ports in a file or a command. Kamal's documents note "the security implications of exposing ports publicly" | No | CapRover: a password |
| Stackstead today | "Internal address", `name:port`: "Other services in this environment reach it here." Each environment has its own private network | "Published ports", each marked "This port is open to the internet."; 80 and 443 refused with the reason | No | A password per domain is designed, not built |

### Deploy behaviour

| Product | Deploy on push | How the new version replaces the old | Commands around a deploy | When it fails | A newer push, guards, a hook |
|---|---|---|---|---|---|
| Dokploy | A switch "Autodeploy", no words | Docker Swarm's form: "Update order strategy", "Stop First" or "Start First", parallelism, delay, failure ratio | None | Swarm's "Failure Action". Rollbacks are a switch that needs a registry | None found |
| Coolify | "Automatically deploy new commits based on Git webhooks." | Rolling by default, **lost silently**: only the help of other fields says "You will lose the rolling update feature!" A stop wait and a drain time | "Pre-deployment": "in the existing container before the deployment begins"; "Post-deployment": "in the newly built container". Nothing on a failure | "Max restart count" stops the app and tells you | Two switches for cancelling older queued or building deployments, well worded. A deploy webhook that needs an API token |
| Zeabur | "Auto-deploy new builds": "Each new build goes live as soon as it finishes." | Rolling, no choice. **The confirm says it**: "replaced one at a time, so the service stays up", "One replica, may be down a few seconds" | None | "Rollout stuck" with the reason and a "Roll back" button. "A rollback leaves config file and secret contents as they are." | "A newer build replaced this one, or someone cancelled it." |
| temps | "Every push to this branch deploys production." / "Pushes do not deploy. Deploy manually or through the API." | Fixed, behind a readiness check | None found | Not read | Newest wins. **A "Protected" environment**: "Git pushes will not auto-deploy. Deployments must be promoted from another environment." Deploy tokens shown once |
| Openship | "Pushes trigger deployments automatically" / "Deployments must be started manually" | By the kind of app, and the documents say the gap: "a brief unavoidable gap while the port changes hands" | No step that can stop a deploy; a backup before it | The old one keeps serving. Rollback: "This restores the application code only. Database and volume data are unchanged." | "Cancel obsolete builds ... Manual deployments and rollbacks are preserved." |
| HivePaaS | Not found | Not found | Two bare fields, and **"Restore point before deploy"**: "a migration that breaks data then has its way back already marked" | Not found | A manual cancel |
| ZaneOps | "A new deployment will be triggered when you make a push" | Blue and green, no choice; ports and volumes turn it off | None | Not read | "Cleanup Queue on deploy ?". **"Deploy webhook URL ... Remember to keep this a secret."** with "Regenerate URL" |
| Peon | "Turn off to require manual Deploy / Redeploy only." | **A switch that says what it does**: "Start the new container beside the old one, wait until it is healthy, then stop the old container. Requires a domain and no host port mappings." | Pre-deploy runs in the old container and **its failure is ignored, which the screen does not say**; a failing post-deploy fails the deploy | "removing new container, keeping the previous one" | None |
| devpush | Not found | Not found | "Runs once before services are updated", **with a choice of which service runs it** | Not read | The confirm says "Any queued or running deployment ... will be canceled." |
| Stormkit | All branches, chosen branches, or commits by pattern | **Deploying and going live are two steps**: "Auto publish" | "Status Checks": commands that must pass before going live | Not published | "Deploy triggers" |
| CapRover, Dokku, Kamal | A push or a command | CapRover picks start-first, or stop-first when the app has a volume. Dokku waits 60 s before retiring the old one. Kamal goes in groups | Dokku's predeploy, release, postdeploy; Kamal's hook files | Dokku and Kamal keep the old one | **A lock**: `apps:lock`, and Kamal's with a required message |
| Stackstead today | Per branch, with watch paths and "wait for GitHub checks" (Source & build) | Start beside, check, switch, stop the old; or "One copy at a time": "a few seconds of downtime on each deploy". Stop time 30 s | "Release step": "Runs once, before new copies start, while the old version keeps serving." "If it fails, nothing changes for visitors." A snapshot of a linked database before it | "Failure at any stage leaves the current version running." | A newer push replaces an older deployment. "Registry watching". A deploy group, which the redesign turns into parts of one service |

### Notifications

| Product | Where they are set | Channels | Events | For one service | Noise, and a message that did not arrive |
|---|---|---|---|---|---|
| Dokploy | One page for the installation | Twelve: Slack, Telegram, Discord, Lark, Teams, Email, Resend, Gotify, ntfy, Mattermost, Pushover, a custom call | Eight switches: App Deploy, App Build Error, three kinds of backup, Docker Cleanup, Dokploy Restart, Server Threshold | No | A test button. Nothing else |
| Coolify | One page per channel, for the team | Six | Grouped: deployments, "Resource status changes", "Restart limit reached", backups, scheduled tasks, servers | No | Success or failure, chosen apart. A test button |
| Zeabur | Per project, and a cluster page | Six | Twelve, among them "Crash loop", "Out of memory", "Volume almost full", "Certificate expiring or not issued" | No | Grouped, repeated every 12 hours, a "Resolved" message. **A channel shows "Rejected" with the fix**: "The channel's saved URL or token is gone." |
| temps | Channels for the installation, routes by severity, rules per project | Not all read | Switches by area | No | "Batch similar notifications", "Minimum alert severity", a weekly digest |
| Openship | A grid of events against channels; defaults that "Members can override" | Seven, with one in the app | **Each event has a sentence**: a successful deploy is off by default because "most teams find it noisy"; "Never fires for a service you stopped yourself."; a server that cannot be reached is one alert, "never one per service on it" | No | At most twice per outage, then once on recovery. Channels "Verified" or not. **"Delivery history" with attempts and the error** |
| HivePaaS | **Per app**: "On Success" and "On Failure", each with "Use Default" | Four | Success and failure only | **Yes** | Nothing found |
| Peon | One page: "Where deploy and health alerts go" | Six | Four per channel | No | A test button |
| devpush | Per person, email only | Email | Failures and "recovery after a failure" | **A mute per project or workspace** | Failures and recovery only |
| Stormkit | Per app, a call to an address | A call | After a deploy, a failure, going live | Yes, as calls | None |
| ZaneOps, CapRover, Dokku, Kamal | None, or a hook script | | | | |
| Stackstead today | Nothing built for one service. The design: three severities, typed kinds, each alert with what happened, whether it matters and what to do; "Routing is by severity, and every channel has a test button"; snooze, resolve by itself, a history | Email, Telegram and a signed call first | The typed kinds | Named in the design as a section, not described | Snooze and resolve are designed |

### Danger zone

| Product | Actions beside delete | Confirming a delete | What it says goes and what stays | Undo | Moving and copying |
|---|---|---|---|---|---|
| Dokploy | Stop, Reload, Rebuild, each "Are you sure ...?" | Type the name. One box, unticked: "Delete volumes associated with this compose" | "This will permanently delete the service." Nothing on domains, backups or what uses it | None | **"Transfer to another server"**, with what stops, DNS and what is left behind said. Move and duplicate from the project page |
| Coolify | "Flush all data" for a cache. A maintenance page | Tick boxes for volumes, networks, configuration files and a clean-up, then type the name | Three bullets. **And when the server cannot be reached**: "Deleting removes this ... from Coolify only. Its containers, volumes ... remain on the server and can start again when the server is back." | None | **Clone with "What is copied"**, migrate to another server ("Source volumes are left in place for safety"), move to another environment |
| Zeabur | Stop is "scale to zero", with Undo | Type the name | **Per object**: "Also deletes what ... owns", "stays: ... also use it", "... still read ...: their new replicas will not start without it". A database: "Backups in object storage are kept." | For a stop only | Not found |
| temps | Stop, warning "Every linked service will lose access to it" | **One dialog for the whole product, held by a test**; a typed name | "Its deployments, environments, domains, environment variables and all associated data are permanently removed." | A volume may be kept | Not found |
| Openship | Pause; export as a file | **It scans first**, then one switch whose two states both say what happens: "Volumes will be permanently removed - database contents, caches, uploads ..." or "their named volumes stay on disk. Re-attach them later by name." | As left | An export first | Move or copy to another server: "The copy starts with no domains" |
| HivePaaS | **Disable**: "you can restore it at any time" | Type the name. "Also delete the stored data": "... are kept unless you tick this."; "Also disable the apps created with it" | As left | Disable | Not found |
| ZaneOps | "Put this service to sleep" | Type project, environment and service | "permanently delete all its deployments". Volumes not named, and removed. **Refused when another service shares its volume**, with the fix | None; a record is archived | Not found |
| Peon | **Suspend**: "Deploys, git webhooks, scheduled tasks, and backups are paused until you resume. Configuration, domains, and volumes are kept." | Type the name | "including Docker volumes. That data cannot be recovered. **Use Stop or Suspend if you only want to pause it.**" "If the server is unreachable, Peon still removes the service from your account." | None | Not found |
| devpush | | Type the name. A box, ticked | **"Persistent volumes are retained for 7 days."** | Seven days, with no button | Not found |
| Stormkit, seelf | | Stormkit: type a fixed phrase. seelf: "IRREVERSIBLE and will DELETE ALL DATA" | All goes | None | |
| CapRover, Dokku, Kamal | Dokku: rename, clone, a deploy lock | Dokku: type the name. Kamal: yes or no | CapRover skips a volume another app uses and says which. Dokku will not destroy a database while an app is linked | None | Dokku's `apps:clone` |
| Stackstead today | Rename: "Other services reach it by this name ... after its next deploy." | One dialog, with the name typed | "Its copies stop on the server and its addresses stop answering. Its volumes are kept, and Activity keeps the record of what happened." | None. The redesign's storage sheet already keeps a deleted volume for 7 days | None |

What this shows:

- **Nobody says, in one place, who can reach a service.** The pieces are scattered: a hostname here, a port form there, a password under domains. Zeabur comes closest, and it alone warns in plain words before a database is opened to the internet.
- **Nobody looks at what the running service is listening on.** Coolify compares a variable with a field; Zeabur reads what the image declares.
- **How a new version replaces the old one is almost never one story.** It is decided for you and lost silently (Coolify, ZaneOps, CapRover), or it is Docker's own form (Dokploy). Only Peon's switch and Zeabur's confirm say what happens. What a failing command does to a deploy is said by nobody but Stackstead.
- **Nobody can hold deploys from the screen.** A lock exists only in the command-line tools, and only temps has a protected environment.
- **Notifications are set above the service everywhere but HivePaaS.** Nobody can quiet one service, or send its problems to another place, and keep the workspace's defaults.
- **A deleted service cannot be brought back anywhere.** devpush keeps the volumes for 7 days and has no button. Nobody names what depends on the service, offers a last backup in the dialog, or lets a service be protected from deletion.

What each reference adds to the proposal:

- **Zeabur:** the words for a private address and for a port opened to everyone, with the database warning; "can't receive connections" for a worker; the delete consequences object by object; the downtime said in the confirm; a channel marked rejected with its fix.
- **Coolify:** the internal access block; the check that the port in the form is the port the app uses; the two "newer push" switches in its words; what a delete means when the server cannot be reached; "What is copied" for a copy; the maintenance page.
- **Dokploy:** a move to another server with what stops, what DNS needs and what is left behind; and the lesson of one shared network for everything.
- **Openship:** scanning before the delete dialog, with both states of the switch explained; "saved, but not confirmed yet" for a limit; events with a sentence each and noisy ones off; twice per problem and once on recovery; the delivery history; "restores the code only" on a rollback.
- **Peon:** the softer action offered inside the delete text; suspend, with what pauses and what is kept; internal and public addresses of a database side by side; the switch that says how the swap happens.
- **HivePaaS:** "Use default" per service; the restore point before a command that changes data; "kept unless you tick this".
- **temps:** "Your address" beside an IP list; a protected environment; one delete dialog everywhere.
- **devpush:** seven days for deleted data; a mute per project; which part runs the command; the confirm that says what is cancelled.
- **ZaneOps:** a deploy address that is a secret, with a new one on request; refusing a delete that would break another service, with the fix.
- **Stormkit:** deploying and going live as two steps is noted, and left for previews.
- **Dokku, Kamal:** a lock on deploys with a reason.
- **Left out on purpose:** Docker's network form (driver, subnet, gateway); extra network names; Swarm's update numbers; the restart policy's windows; raw Docker options; a choice of canary or blue and green; setting up channels and each person's own preferences, which belong to the platform's Alerts and Settings.

Three things in the proposal are new behaviour, not only a new screen, so they are the owner's call: a deleted service kept for 7 days with "Bring it back"; going back by itself when a new version turns unhealthy soon after going live; and holding deploys with a reason.

The proposal sent to the owner, five pages in `v3/`:

1. **A service's Networking.** One sentence on who can reach it. Then the ways in, one line each: visitors through its addresses, other services in the environment by its internal address (with copy, and which services use it), everything else not at all. The port it really listens on, checked against the setting. What it connects to. Ports opened to the outside, each with who may use them, and the warning in plain words.
2. **A service's Deploy behaviour.** One story of a deploy in order, built from the settings: what starts one, what holds one, the release step and where it runs, how the new version takes over (with what would cost downtime said), what happens if it fails, and what is kept for going back. Plus the deploy address for outside tools, with when it was last used.
3. **A service's Notifications.** Who is told about this service and where: each kind of event with the workspace's default and what this service changes; quiet for a while with a reason; and what was sent lately, with whether it arrived.
4. **A service's Danger zone.** The actions in order of weight, each with what it does and what it keeps: restart, stop, a maintenance page, rename, move, copy, protect from deletion, delete. Delete shows what goes, what stays and who depends on it before any dialog, offers a last backup, and keeps everything for 7 days.
5. **What these four say when something is wrong:** nothing listening on the port; a port already taken; a database about to be opened to everyone; a release step that failed; deploys held; a channel that rejects messages; a delete that would break another service; a delete while the server cannot be reached; and a deleted service brought back.

The owner agreed ("Yes, draw them", 2026-11-10) to the question "Draw the five pages, with the three new behaviours in them?". So these three are now part of the design: a deleted service is kept for 7 days and can be brought back; a new version can go back by itself when it turns unhealthy soon after going live, as a setting that is off unless chosen; and deploys can be held with a reason and an end. Five pages are drawn in `v3/`, and with them every section of a service has a page:

- `v3/service-networking.html`: "Who can reach it", one line per way in (visitors through its addresses, services of the environment by name with the address to copy and who uses it, other environments and projects not at all, a port on the server); the port it listens on, checked inside the running service; "What it connects to", with the address it leaves the server as; and the limits on who gets in. `?port=open` shows one port opened for two addresses, with what an open port means: no HTTPS or password in front, a few seconds offline on each deploy, and "Your address now" against the list.
- `v3/service-deploy-behaviour.html`: "What happens on a deploy" as seven numbered steps, each a sentence built from the settings with its control beside it: what starts one; a newer push replaces an older one; the release step, where it runs and what a failure does, with a snapshot of the database first; how the new version takes over, and the two settings that would cost downtime; how the old version stops; what to do if it turns bad after going live; what is kept for going back. Beside it: how deploys went in the last 30 days, "Hold deploys" with an end and a reason, and the deploy address, marked "Never used". `?hold=on` shows deploys held, with who, why, until when and what is waiting.
- `v3/service-notifications.html`: "What you are told about", grouped by how bad it is, each kind with one sentence, where it goes and whether this service changes the workspace's default (one does); the two rules against noise; "Quiet for a while" with an end, a reason and "Outages still come through"; and "Sent lately", with whether each message arrived.
- `v3/service-danger.html`: the actions lightest first, each saying what it does and what it keeps: restart, stop, a "back soon" page; rename, move, copy. "If you delete it" is worked out before any dialog: what depends on it by name, what stops at once, what is kept for 7 days, what is kept as its policy says, what is not touched; then "Take a backup first", the name typed, and "Stop it instead". "Protect from deletion" sits apart.
- `v3/setup-states.html`: twenty-nine cases in four columns. Networking: nothing listening on the port, listening only to itself, a database about to be opened to the internet, a port already taken, a limit not yet in force, a service it cannot reach, and a service nothing can reach, which is fine. Deploy behaviour: a release step that failed, held, replaced by a newer push, went back by itself, a port that costs downtime, a deploy address called with a wrong secret, waiting for checks. Notifications: a channel that refuses messages, nobody is told, quiet, not sent on purpose, held back, "It is back", a test. Danger zone: a delete refused because something depends on it, protected, the server unreachable, deleted and kept for 7 days, brought back, gone for good, being moved, a name that is taken.

Drawn but not built yet:

- Networking: the port, the internal address, published ports marked as open to the internet, and the refusal of ports 80 and 443 exist. Not built: the list of who can reach it; which services use the internal address; looking inside the running service for what listens; what it connects to and the address it leaves as; a limit to chosen addresses on a port; the note that an open port costs downtime on each deploy; the warning before a database is opened.
- Deploy behaviour: the release step with its words, the snapshot before it, "one copy at a time", the stop time, deploy on push with checks and watch paths, registry watching, and a newer push replacing an older deployment exist. Not built: the page as one story; the deploy group shown as parts (issue #203); going back by itself after an unhealthy start; holding deploys; the deploy address with when it was last used; the numbers on how deploys went.
- Notifications: nothing is built for one service. Channels, kinds and severities are designed for the workspace. Not built: a service's own changes on top of the defaults; quiet for a while; the list of what was sent with whether it arrived; the two rules against noise; "It is back".
- Danger zone: rename and delete with the name typed exist, and volumes are kept. Not built: restart and stop as actions with their consequences said; the "back soon" page; move and copy; working out what a delete would do, with what depends on it by name; a backup first; keeping a deleted service for 7 days with "Bring it back"; protecting a service from deletion; what a delete means when the server cannot be reached.

## What the references do for the platform's Alerts and their channels

Compared on 2026-11-10, before anything was proposed or drawn. This is the first piece of the platform's own pages after the service. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit in code; CapRover's server; Dokku and Kamal; and a pass over the other eleven folders, of which windmill turned out to matter. I checked forty of the studies' quoted lines in the code and all were there. Stackstead's design, and the Alerts and channels pages of demo v4, were read again. The study of a service's notifications (the section before this one) already has each product's channel kinds, events and test buttons; this one adds how a channel is set up and what happens inside the product.

### A place that lists problems

| Product | Where problems are listed | What one says | Its life | Does it say what to do |
|---|---|---|---|---|
| Dokploy | **Nowhere.** Messages only | "Server CPU Alert" with "Current Value" and "Threshold" as two percentages | None | No |
| Coolify | **Nowhere.** A resource's state shows on its own page | "Your server 'x' is unreachable."; "x has been stopped after N restarts (limit: M)." with a link | It sends "Server reachable" when it is over | No |
| Zeabur | A block on Home, **"What needs you"**, grouped by cause: "One cause takes down several services; fixing it fixes them all." | **Cause, why, fix** as three sentences: "keeps crashing and restarting." / "It has restarted N times; the cluster starts it again each time ..." / "The error is in the logs of the run before the restart." | Worked out from the present state, so it clears by itself. Nobody can take or quiet one | Links to the screen that fixes it. It also admits gaps: "Zeabur couldn't read all of the cluster's state, so a problem may be missing here." |
| temps | An "Alarms" table, **per project**: severity, alarm, scope, status, fired | "Disk usage on x has reached N%, exceeding the configured threshold of M%. ... Please free up disk space or increase the threshold in Settings > System Monitoring." | **Firing, Acknowledged, Resolved**; "Silence" for 1 hour, 4 hours, 24 hours, 7 days; resolves by itself | Buttons that do it: "Restart", "Redeploy", "Autofix". "Investigate with AI" |
| Openship | A "Monitoring" page for the whole organisation, and a card on Home with "Hide until something changes" | "The deploy succeeded but its edge route didn't sync, so the public URL may not resolve yet." | Incidents are "opened once, escalated only when it gets worse, resolved once with a downtime duration". The rest "simply stops appearing here". 30 days of history | **Buttons that do it**: "Retry routing", "Renew certificate", "Reject and roll back". Empty: "Nothing needs attention", with what was checked |
| HivePaaS | A card on Home, five kinds. "Only CRITICAL: the list is for what cannot wait" | "x keeps restarting", "N failures in the last hour", the last error | None | "View logs" |
| windmill | A window of "Critical alerts" with a count in the sidebar | A message and its context | **"Acknowledge", "Acknowledge all"**, and a pop-up with "View" and "Acknowledge" | No |
| devpush, Peon | Nowhere; email or chat only | "Disk usage on x is at least 90%. Free space to avoid failed deployments and backups." | devpush sends a recovery | One sentence |
| ZaneOps, Stormkit, CapRover, Dokku, Kamal | Nowhere | | | |
| Stackstead today | Banners on each thing's own page. **Designed, not built:** an Alerts page with three severities and four fields per alert (what happened, does it matter, what to do, a technical line). Demo v4 draws it with each alert as a tall card and three buttons | | Snooze, resolve by itself and a history are designed | "Fix it", "Review proposed fix", "Investigate with AI" in demo v4 |

### Rules

| Product | Where a rule is set | The form | Beyond a fixed number |
|---|---|---|---|
| Dokploy | Per server, in its monitoring setup, far from notifications | Two percentages: "Alert when CPU usage exceeds this percentage", and memory | No |
| Coolify | Per server ("Disk usage") and per app ("Max restart count") | A percentage, a cron line for how often to look, and hours between messages | No |
| Zeabur | Shipped with the product, not editable | Crash loop for 5 minutes; a volume under 10% free; a certificate under 14 days | No |
| temps | Per service and per server, with rules seeded for you | Metric, aggregation, comparator, threshold, "Evaluation window (seconds)", "For duration (seconds)", severity | **Yes:** "Learns a baseline band from history and fires when the metric deviates from it". And on a rule: **"This rule won't notify anyone yet"** |
| Openship, HivePaaS, devpush, CapRover | Fixed in the code | devpush: offline for 5 minutes; a disk at 90%, over when back under 85% | No |
| Stackstead today | Designed: rules "prefer baselines ... over fixed numbers", and disks "use forecasts". Demo v4 has seven rules written as sentences, and a new rule from words or from a metric, a condition and a time | | Designed |

### Setting up where messages go

| Product | Adding a channel | Email | A call to your own address | Who gets what | Is a channel known to work | When a message does not arrive |
|---|---|---|---|---|---|---|
| Dokploy | Twelve kinds; bare fields with sample values | SMTP typed per channel, or Resend | Custom headers | Eight switches per channel | "Test Notification" says "Connection Success" | Nothing found |
| Coolify | A page per channel: "Create a bot with BotFather to obtain this token." | SMTP or Resend per team, "Copy from instance settings" | "Send JSON event payloads to your own HTTP endpoint." | Events ticked per channel | "Send test" | Nothing found |
| Zeabur | A dialog with a review step and a hint per field: "A number. Group chats start with -100." | SMTP typed per channel | A token, no signature | Events per channel; the cluster and each project apart | A test by hand | The row says "Rejected" with the fix. "No channels yet. Alerts aren't sent anywhere." |
| temps | Three steps; **the first channel gets a route made for it**: "Send a test to confirm messages arrive before you rely on it." | SMTP per provider, or a mail service with no SMTP | Custom headers and **a sample of what is sent** | **By severity** | A test that says "Test reached N of M providers" | Repeats slow down: "This stops a flapping container from generating one email every 15 minutes forever." |
| Openship | One form | The instance's mail server, and the form says when there is none: "No email server is set up on this instance ..." "Set up SMTP" | **Signed**, the secret "shown only once" | A grid of events against channels; defaults that members override | **"Unverified" until a test arrives, and not used until then**; "{count} of {total} channels ready" | "Delivery history" with attempts and the error |
| HivePaaS | Saved accounts, then named targets | A saved account | | **By role**: "Notify Admins", "Notify Project Owners", "Notify Project Members", "Custom Addresses" | A test for email | Nothing found |
| Peon | Six fixed kinds on one page | **Built in**: "no SMTP setup is needed" | A "Signing secret" field that the sender never uses | Events per channel | "Send test" | Written to the server's console only |
| devpush | Email only | A mail service key | | Owners, admins and whoever started it; each person chooses kinds | | A recovery goes only to those who got the failure |
| windmill | "Critical alert channels", "Test all channels" | A badge "SMTP configured" or not, with "Configure SMTP" | | Critical only | | "No critical alert channels are set up" |
| Stackstead today | Demo v4: "Where alerts go", with email, Telegram, WhatsApp and a signed address; "Add email first, then Telegram or WhatsApp for outages." | Not said | "Address (signed)" | By severity | "Send test" | Not designed |

Inside the product, a bell means little anywhere: a link to settings (Peon), team invitations (devpush), a changelog (Stormkit), or an unseen count with no screen found (Openship). Only windmill's is a list you act on.

What this shows:

- **The two main references have no list of problems at all.** They send a message and keep nothing. Where a list exists it is either worked out from the present state with no life (Zeabur, Openship, HivePaaS) or a stored table with a life but for one project (temps). Nobody has one list for the whole installation that is both.
- **Messages state a fact and stop.** Only Zeabur writes cause, why and fix, and only Openship and temps put the fix on a button.
- **Nobody says who is dealing with it.** Acknowledge exists in temps and windmill as a state, with no name and no note.
- **Rules are fixed numbers nearly everywhere**, set per server in two of the products and not editable in four. Only temps has a baseline, and nobody has a forecast such as "full in 21 days".
- **A channel is assumed to work.** Only Openship refuses to use one until a test has arrived. Nobody switches off a channel that keeps failing, shows when one last delivered, or tells you by another way.
- **Quiet hours, an order of who is told next, and routing by environment exist nowhere.**

What each reference adds to the proposal:

- **Zeabur:** cause, why and fix as three sentences; one alert for one cause when it takes down several services; the line that says a problem may be missing because something could not be read; a broken channel's fix on its row.
- **Openship:** severities named by what you must do, which Stackstead's design shares; the fix on a button; open once, tell again only when worse, close with how long it lasted; the empty state that lists what was checked; "not used until a test arrives"; a signed call with the secret shown once; the delivery history; "no mail server is set up" said inside the form.
- **temps:** taken and resolved as states; quiet for 1 hour, 4 hours, a day; a baseline as a kind of rule; "this rule tells nobody yet"; a route made with the first channel; a test that says how many it reached; the sample of what a call sends; repeats that slow down.
- **windmill:** taking an alert from the pop-up itself, and "take all".
- **HivePaaS:** email by role; only what cannot wait on the short list.
- **devpush:** a problem is over only when it is back under a lower line, so it does not flap; the end is told to those who heard the start.
- **Coolify:** telling when it is over; the hours between repeats.
- **Dokploy:** the lesson of thresholds set per server, away from where messages are set.
- **Left out on purpose:** Docker-level metrics rules with aggregation and windows in seconds; decorating messages with emoji; a channel per person across organisations; uptime checks and a public status page, which are the next piece; on-call schedules.

Three things in the proposal add to the design, so they are the owner's call: an alert can be taken, "I am on it", with a name and a note; a channel is used only after a test has arrived, and one that keeps failing is paused while you are told another way; and quiet hours, in which everything but an outage waits for the morning.

The proposal sent to the owner, seven pages in `v3/`, two of them small:

1. **Alerts: what is open.** One sentence. The open alerts as short rows, worst first, each with what, where, since when and who is on it. One alert opened beside the list: what happened, does it matter, what to do; the button that does it; its story in order (when it started, who was told and whether it arrived, who took it); and the rule that raised it, with a way to change it. Several services down for one cause are one alert.
2. **History** (small). The last 90 days: how long each lasted and what ended it, and which problems keep coming back.
3. **Rules.** Each rule as a sentence, with how bad it is, what it covers and how often it fired in 30 days. One rule being changed: a number, "unusual for this service", or a forecast, with how often it would have fired last month, and a warning when it would tell nobody.
4. **Where alerts go.** Each channel with whether it is proven to work and when it last delivered. Who is told for an outage, for action needed and for an advisory, and what previews do. Email by role. Quiet hours.
5. **Adding a channel.** Telegram, email and a signed address, step by step, ending in a test that must arrive.
6. **The bell** (small). What opens from the bell on every page: the open alerts and what changed since you last looked.
7. **What these say when something is wrong:** nothing open, with what was checked; something that could not be checked; a rule that tells nobody; a channel that refuses messages; an alert that came back; one held back because it flaps; one that ended by itself.

The owner agreed ("Yes, draw them", then "ok... your recommendation", 2026-11-10) to the seven pages with the three additions. So these are now part of the design: an alert can be taken, "I am on it", with a name and a note; a channel is used only after a test has arrived and is paused when it fails 5 times in a row, with the owners told another way; and quiet hours, in which all but an outage waits for the morning. Seven pages are drawn in `v3/`. In the menu Alerts is now a place with four sections: Open, History, Rules, Where alerts go.

- `v3/alerts.html`: one sentence; the six open alerts as short rows grouped by how bad they are, each with what, where, since when and who is on it; a line saying what was checked and what could not be. One alert is opened beside the list: what happened, does it matter, what to do; "Review the fix", "I am on it", "Quiet for a while"; its story in order, with whether each message arrived; and the rule that raised it, with when it ends. All six fit on one screen. In demo v4 the same six took about two screens.
- `v3/alerts-history.html`: five numbers for the last 90 days; "Coming back", the problems that returned three times or more with what they had in common; and what ended, with how long each lasted and what ended it.
- `v3/alert-rules.html`: the seven rules as sentences, with what each covers, how bad it is and how many alerts it raised in 30 days; a line on what needs no rule. One rule being changed: compared with what is usual for the app, a number, or where it is heading; where it starts and the lower line where it is over; and "With these values, in the last 30 days" it would have raised 3 alerts, 11 at a lower setting.
- `v3/alert-channels.html`: each channel with "Proven" or "Paused" and when it last delivered; who is told for an outage, action needed, an advisory and previews; quiet hours; and who gets the email, by role.
- `v3/add-channel.html`: choose where; Telegram, where only the bot's token is typed and the chat is found; email, which says so when no mail service is connected; an address of your own, signed, with the secret shown once and a sample of what is sent; the test as the last step, which decides; and afterwards every call with what the address answered and "Send again".
- `v3/bell.html`: what opens from the bell: what is new since you last looked, with the one thing to do; then what you have seen, a line each. With nothing open it says what was checked. Only an outage interrupts, as a pop-up with "See it" and "I am on it".
- `v3/alert-states.html`: twenty-two cases in three columns: the list (nothing open, something not checked, one cause for four services, taken, taken and still open, came back, ended by itself, no alert on purpose), rules (tells nobody, would have been noisy, too new to know what is usual, held to one alert, off for one service, never fired) and channels (nobody is told, a channel refuses, paused, a test not arrived, email cannot be sent, waiting for the morning, sent in quiet hours, told twice and nobody took it).

One sample fact changed from demo v4: booking-api answering slowly is "Action needed", not an advisory, because a service's Notifications page already sends it to Telegram. So the six are 5 that need action and 1 advisory.

Drawn but not built yet: all of it. Nothing of alerts exists in the product today; problems show as banners on their own pages. The design (5.9) covers the three severities, the four fields, baselines and forecasts, three kinds of channel, routing by how bad it is, a test button, snooze, resolving by itself and a history. Beyond the design, these pages add: taking an alert; one alert for one cause; an alert's story with whether each message arrived; what was checked and what could not be; problems that keep coming back; a rule's lower line for being over; how often a rule would have fired; "this rule tells nobody"; a channel proven by a test and paused when it fails; quiet hours; previews kept to the dashboard; email by role; a Telegram setup that finds the chat; the calls to an address with their answers; and the bell.

## What the references do for uptime checks, a status page, and what visitors see

Compared on 2026-11-10, before anything was proposed or drawn. I read Dokploy's and Coolify's code, which have almost nothing here. Two studies read every other reference: temps, Openship, Zeabur, HivePaaS, ZaneOps, Peon, devpush and Stormkit; CapRover's server; Dokku and Kamal; and a pass over the other eleven folders. I checked thirty-six of the studies' quoted lines in the code and all were there. Stackstead's design and demo v4's Uptime page were read again.

### Checking from outside whether an address answers

| Product | Checks from outside | Made for you | Where the check runs | What counts as down | What is shown | A job that runs somewhere else | Planned work |
|---|---|---|---|---|---|---|---|
| Dokploy | **None.** "Uptime" means how long a server has been on | | | | | | |
| Coolify | **None.** "Server unreachable" is the panel failing to reach its server, the view from inside | | | | | | A maintenance page for visitors |
| temps | **Yes**, the only full one: a GET to a path. "Use / to check the site root, or a path such as /health." No method, expected answer or word on the page | **Yes**, one for each environment, every 60 seconds. With no address: "Nothing to check: nobody can reach this environment yet" | The control server itself, through its own proxy. Nothing is said about that | 5xx or no answer after 3 tries. A 4xx is "Degraded". An alert on the first failure | Uptime %, hourly and daily bars, the usual time to answer, the last error. **Time with no checks is not counted as up**: "No checks for" a stated time, and grey bars | "Check-ins": "fails, starts late or runs too long", with "Start grace", "Maximum runtime", "Failures before alert". It needs a library in the job, not a plain address | None. A check-in can be paused |
| Openship | No. It asks each server's Docker once a minute | For every service | The control server | **Four rules against false alarms**: a deploy in progress; a stop someone made; "A box we can't reach tells us nothing about the thirty services on it. One alert for the box"; "A fault must be seen twice before it pages" | "Check now refreshes status only; it does not create incidents or send alerts." | | A deploy and a stop are left out |
| Reguant | A bare one: a GET every 60 seconds, and any answer at all counts as up | For every app | The same server | One failure | A flag | | |
| Zeabur | Only a part that can be installed; no screen | | | | | | A maintenance page |
| Kamal, Dokku | Only while deploying | | | | | Dokku's cron has a `maintenance` flag for a task | A page for visitors |
| windmill | None | | | | | | A banner "for maintenance windows and incidents" |
| HivePaaS, ZaneOps, Peon, devpush, Stormkit, CapRover and the rest | None found | | | | | | |
| Stackstead today | Designed, not built: "probes from the control server (plus, optionally, other servers) for every public address". Demo v4 draws a page that says "from several places in the world" and offers regions, which version 1 does not have | Designed: for every public address. Demo v4 adds them by hand | Designed: the control server | The alert rule drawn: no answer for 1 minute | Demo v4: a state, the address, uptime %, 90 daily bars | Designed: "check-ins" by a plain address | Nothing |

### A status page, and what visitors see when something is wrong

| Product | A status page | Incidents written for visitors | A maintenance page | When the app does not answer |
|---|---|---|---|---|
| Dokploy | None | | None | The proxy's bare error. A title and a line can be set only in its paid white-labelling |
| Coolify | None | | **Per service**: "Show a maintenance page with a 503 status on all domains of this resource. The containers keep running" | Per server, "Unknown requests": the default 503, a redirect, or one HTML page of your own "for unknown domains and for stopped, deploying or unhealthy resources" |
| temps | **Yes, the only one.** The parts you pick, under public names. Only the names you choose are shown, never an address or an error text. 90 daily bars. A secret link that can be changed, or a domain of its own. "Publish right away", or a draft first | Opened by a check or by hand. **"Incidents your monitors open are private until you post a public update."** Investigating, identified, monitoring, resolved. Three levels in plain words. The uptime number comes from the checks, never typed: "N of M checks failed", or "No downtime detected by checks." | None | "Service Unavailable": "This application is temporarily unable to handle requests." |
| Zeabur | None | | **Per address**, with words ready: "x is under maintenance", "We'll be back soon." And its cost said first: "idle, it uses about N of memory" | **Pages of your own** for 502, 503 and 504: "x isn't responding", "x took too long to respond", "Try again in a few minutes." |
| Openship | None | | None | **"Application unavailable"**: "This address is configured, but the application behind it is not responding." with three likely reasons. No name of the project or the server on it; the true status code is kept; the app's own error page is never replaced |
| Kamal | None | | `kamal app maintenance` with a message and a time for open requests to finish | Pages shipped with the app |
| Dokku | None | | A plugin | "If you are the application owner check the logs for more information." **The page reloads by itself when the app is back** |
| CapRover | None | | None | "NGINX 502 Error :/": "If you are the developer, check your application's logs." |
| ZaneOps, Stormkit, flynn | None | | None | A plain 404 or "Service Unavailable" |
| The rest | None | | | |
| Stackstead today | Not in the design. In demo v4 it is an app of its own, linked from Uptime | | Drawn in the danger zone as a "back soon" page | Not designed |

What this shows:

- **Checking from outside is rare.** One reference of more than twenty does it properly. Dokploy and Coolify know only what the server tells them, so a broken DNS record or an expired certificate is invisible to them.
- **Where a check exists, it runs on the machine it is checking, and nobody says so.** If that machine is down, nobody is checking and nobody is told. No reference has a way for the panel's own death to be noticed.
- **temps is honest about gaps:** time when nothing was checking is shown apart and not counted as up. Nobody else is.
- **Nobody has planned work as a thing:** a start and an end that silences alerts, stays out of the uptime number and is announced.
- **A status page exists in one reference.** Its strong idea is the wall between what the team sees and what visitors see. It has no subscribers, no planned work, no durations, and updates can be hidden afterwards. Nobody has an answer to the page going down with the server it reports on.
- **What a visitor sees when an app is down is an afterthought nearly everywhere.** Openship and Zeabur wrote theirs with care; Dokku's reloads by itself; the rest show the proxy's bare error or a line meant for the developer.

What each reference adds to the proposal:

- **temps:** a check made for every address; "nothing to check" as a state with its fix; unknown time shown apart; a 4xx as "answers, with an error" and not as down; check-ins that tell failed from late from too long; public names and the wall between private and public; the uptime number from checks only, with what the checks saw on each day.
- **Openship:** the four rules against false alarms; "Check now" that alerts nobody; the wording and the rules of the page a stranger sees.
- **Zeabur:** maintenance and error pages per address with words ready and editable; saying what a feature costs before it is switched on.
- **Coolify:** one page of your own for unknown addresses and stopped services; the maintenance page that needs no deploy.
- **Dokku:** the page that reloads by itself when the app is back.
- **Kamal:** a message, and time for open requests to finish, when going into maintenance.
- **windmill:** a banner for planned work inside the product.
- **Left out on purpose:** checks from several regions, which belong to a hosted service later (the design says so); a library inside a job in place of a plain address; subscribers by email or a feed, which can come after the page exists; a badge.

Three things in the proposal are new to the design, so they are the owner's call: a status page as part of Stackstead, one for each project, served from the control server; planned work, with a start and an end, that silences alerts, stays out of the uptime number and is announced; and a lifeline, in which Stackstead calls an outside address every minute so that its own silence is noticed.

The proposal sent to the owner, seven pages in `v3/`:

1. **Uptime.** One sentence. Every public address as a row made for you: its state, 90 daily bars with "not checked" shown apart, the share of checked time it was up, and its usual time to answer. Where the checks run from, said plainly, and whether anything watches Stackstead itself. Jobs that report in from elsewhere.
2. **One check.** What it asks and what counts as slow and as down; the last 24 hours; each time it was down, with how long and what was happening then (a deploy, a server); "Check now", which alerts nobody.
3. **Adding a check, a check-in and the lifeline.** A check for something Stackstead does not run; a plain address for a job elsewhere to call, with "late after" and "too long after"; and the address Stackstead itself calls.
4. **The status page, as you set it up.** Which parts are shown and under what names; where it is served from and what happens to it if a server is down; incidents, each drafted from the alert behind it and private until you post it; planned work.
5. **The status page, as visitors see it.** The state now, each part's 90 days, an incident with its updates, planned work, and past incidents with how long each lasted.
6. **What a visitor sees when an app does not answer.** Not answering, starting for the first time, stopped, back soon, and no app at this address.
7. **What these say when something is wrong:** nothing to check; not checked for a while; down from one place only; a job that is late, missed or too long; the lifeline silent; an incident the checks did not see; planned work running.

The owner agreed ("Yes, draw them", 2026-11-10) to the seven pages with the status page, planned work and the lifeline in them. So these are now part of the design: a status page for each project, served from the control server; planned work, with a start and an end, that silences alerts, stays out of the uptime number and is announced; and a lifeline, in which Stackstead calls an outside address every minute so that its own silence is noticed. Seven pages are drawn in `v3/`. In the menu Uptime is now a place with three sections: Checks, Status pages, Planned work.

- `v3/uptime.html`: one sentence; every public address as a row made for you, grouped by project, with its state, one bar for each of 90 days, the share of checked time it was up and its usual time to answer. An address that does not point here yet is "Nothing to check", and a preview's bars start on the day it was made. Below: where the checks run from, said plainly (two of your own servers; nobody from outside; the lifeline), and the jobs that report in from elsewhere.
- `v3/uptime-check.html`: one check. Five facts; the time to answer over 24 hours, with its usual, the line where "slow" starts and the deployment marked; each time it was not simply up, with how long, what visitors saw and what was happening; what it asks and what counts as up, slow, down and not counted; and a check by hand from both places, which alerts nobody.
- `v3/add-check.html`: three small forms: a check for something Stackstead does not run, by an address or a port, with "the page has this word in it"; a job elsewhere that reports in by a plain address, with "late after" and "too long after"; and the lifeline, with what it covers and what it does not.
- `v3/status-page.html`: the status page as you set it up: a message written from the alert, waiting and private; what visitors see, each part under a name you chose with its state and number from the checks; planned work with what it does to alerts, the number and visitors; where the page is and what happens to it if a server stops; and what was posted before.
- `v3/status-public.html`: the page as visitors see it, with no Stackstead frame and no names but the chosen ones: the state now, planned work, each part's 90 days, and past incidents with how long each lasted, one marked as edited and one where "our checks saw no downtime".
- `v3/visitor-pages.html`: what a visitor sees in place of an app: it does not answer, it is starting for the first time, its owner stopped it, planned work, and no app at this address; and the five rules they all follow.
- `v3/uptime-states.html`: twenty-four cases in three columns: a check (nothing to check, not checked for a while, one place cannot reach it, down from both, answers with "not found", a browser would refuse it, down for seconds in a deploy, a preview), a job and the lifeline (waiting, late, started and not finished, a failure reported, back on time, no lifeline, the lifeline not getting through, after a silence), and the status page and planned work (a draft, a message waiting, the checks saw nothing, edited after posting, planned work running, ran over, overlaps a busy time, the page shares a server with what it reports).

Two things differ from demo v4. It said checks come "from several places in the world" and offered regions; the design's first version checks from your own servers, so the page says that, and says nobody checks from outside yet. And its status page was an app of its own; here it is part of Stackstead, so its numbers come from the checks.

Drawn but not built yet: all of it. Nothing of uptime exists in the product today. The design covers checks from the control server for every public address and check-ins for jobs. Beyond the design, these pages add: the status page, planned work and the lifeline, which the owner agreed to; "not checked" shown apart and counted neither way; down only when two places agree; "nothing to check" as a state; what was happening each time an address was not up; a check by hand that alerts nobody; a word on the page; the five pages a visitor sees, with their rules; an incident drafted from its alert; and an update marked as edited.

## What the references do for metrics and logs for everything

Compared on 2026-11-10, before anything was proposed or drawn. One service's own Logs and Metrics pages were studied and drawn earlier; this is the level above: every server and service together. I read Dokploy's and Coolify's code. Two studies read every other reference: temps, Zeabur, Stormkit, devpush, Openship, ZaneOps, HivePaaS and Peon; CapRover's server; Dokku and Kamal; and a pass over the other eleven folders. I checked thirty-nine of the studies' quoted lines in the code and all were there. Stackstead's design and demo v4's Metrics and Logs pages were read again.

### Metrics for everything

| Product | One place | What it opens with | Ranking and comparing | Help in reading a number | Time, and how long it is kept | What it costs to run | Requests and visitors |
|---|---|---|---|---|---|---|---|
| Dokploy | "Monitoring": the charts of one server | Four charts: CPU, memory, disk, network | None. A service has the same four charts on its own tab | None | Not said | Not said | "Requests": the proxy's log as a table, switched on by hand, then "you need to reload traefik". **Its clean-up keeps "only the last 1000 entries"** |
| Coolify | **"Fleet metrics"**: "Resource usage across every server" | An overview, four charts, then two tables | **"Servers": "Per-server resource pressure. Select a column header to sort." "Hottest containers": "Busiest containers across the fleet"**, each with a bar "% of the busiest" | "100% means that all cores are fully busy."; "Averaged across servers; not core-weighted" | Refreshed every 60 seconds | "This starts Sentinel; your applications keep running." | "Traffic analytics" from the proxy: requests, unique visitors, error rate, top paths, devices, referrers, locations. Switching it on "may" interrupt traffic. **Visitor addresses can be kept whole, shortened, or not at all** |
| temps | No single page: a group of eight (analytics, traces, logs, errors, server metrics, alerts, proxy, status pages) | Server metrics: tiles, then charts, for one server or all | Requests ranked in "Traffic by service". Nothing ranks services by CPU or memory. "use the arrow keys to compare every panel at the same instant" | "Peak ... at ... in the last 24h"; the lines for "busy above" and "saturated above" named in the chart's description; **a disk forecast: "growing N/day over the last 7 days, full in N days"**, always from the longest window | 1 hour to 7 days. **Under every chart: the size of a point, the range, and "kept N days"** | **Said on the screen: "Approximately N MB/day of raw metric data based on N monitored services ..."** | A proxy page (requests, errors, time to answer, by status class) and analytics for everything from a script on the page |
| Zeabur | The cluster's page; no charts at this level | Nodes, "Worst first", and "Resource usage" | **Led by a sentence: "x uses the most memory: N, S of the cluster."** Sorted by memory or CPU | A problem comes with its fix: "Set memory limits on the services that use the most, stop one you do not need, or add memory." **And what it cannot see: "Use is unknown ... The rows show what replicas reserve."** | History per service only, and only once a store is installed | A store must be installed by the user | Not found |
| Stormkit | Outside the panel, in Grafana: "Nothing here runs unless you ask for it." | Three dashboards | Grafana's | The documents | Grafana's | An optional stack | **"Top domains by requests over the last 30 days period. Comparisons are made against previous 30 days."** Pages are counted on the server, "without any script" |
| devpush | Per server only | Four charts | None | "N of M" | A fixed 24 hours, kept 7 days | Its agent | Not found |
| Openship | "Monitoring" is its list of problems; no charts | Tiles per server | None | "N of M" | 24 hours, 7 days | | Per project: "Traffic Overview", "Top Paths" |
| ZaneOps | No page for everything | | Several services on one chart, but only inside one Compose stack | | "Last hour" to "Previous 30 days" | Built in | Not found |
| CapRover, Peon, HivePaaS | A link to NetData (CapRover); tiles per server (Peon, HivePaaS) | | None | | | | CapRover: reports from the proxy's logs |
| The rest | None, or a command | | | | | | |
| Stackstead today | Designed, not built. Demo v4's Metrics: "Compare any metric across services and servers." It opens with nothing chosen: "Pick at least one service" | | Pick one metric, click services onto one chart, a summary table | "Collected every 15 seconds, kept for 30 days." | Designed: 1 hour to 30 days | The design asks it to fit a control server with 2 CPUs and 4 GB | Designed: requests, status classes and time to answer per app, from the proxy. No visitors |

### Logs for everything

| Product | One place | Reading several together | Search | Time, and one line opened | Volume shown | Other kinds of log | Kept, and sent elsewhere |
|---|---|---|---|---|---|---|---|
| Dokploy | **None.** Logs are read per service, and per container on the Docker page | | | | | Requests on their own page | |
| Coolify | **None.** Per resource only | | | | | Traffic on its own page | **Log drains** per server, one at a time: New Relic, Axiom, CloudWatch, or a Fluent Bit file of your own |
| temps | **Yes**: "All services · application and database logs" | One stream, each row marked "owner / service". Views: list, patterns, by service | One box: "Search messages or add key:value…", with suggestions that carry counts. On the server. **Honest about its limit: "Search paused", how far back it got, that nothing older "has been checked yet", and "Keep searching"** | UTC only. Live as a poll every 5 seconds. "Surrounding lines", "Show ±25 lines". A line that is gone says "it has aged out of retention". A link to the search | A histogram by level or service, and it says "the text filter is not applied to these counts" | Proxy logs and the audit trail on pages of their own | Days per kind of log. A budget per container: "Lines over that are dropped ... each gap is marked" |
| ZaneOps | Requests only: "See all http requests made to this server" | Yes, with a column for the source, the panel's own traffic among them | Filters by field, on the server. On an opened request: "Add Filter" on any field | A link to one request | None | | 14 days |
| windmill | The platform's own logs: "written by the servers, workers and indexers of this instance, grouped by host" | By host | An index on the server, with counts per host. "With errors only" | A "Log context" drawer. "Logs appear about a minute after they are written" | Counts per host | An audit page | |
| HivePaaS | No page. Settings: "Collect logs on every node and keep them after containers are gone." | | Per app, with regular expressions | | | Audit logs | "Run VictoriaLogs in the cluster (managed)" or "Use my own endpoint"; days and "Max disk usage %". **Each reason history is missing is said, with the fix** |
| Zeabur | No page | Per service, every replica | "Start with - to leave lines out." | | | | **Who may read is said beside the log**: "Viewers read no logs." |
| Openship | No page | | Per project | | | Requests per project. An audit log with where each act came from: dashboard, AI assistant, CLI, API | "Keep entries for" |
| devpush | Per project | Deployments, environments, branches | On the server | Offers "Last 30 days" though logs are kept 24 hours | | | 24 hours |
| Stormkit | Requests, for one app at a time | | One box; "Exclude bots", "Min duration (ms)" | | | | 30 days |
| Dokku, Kamal, CapRover | A command | | Kamal: `--grep` | `--since` | | The proxy's logs, an events log, an audit file | A size limit. Dokku sends logs on by one line of setup |
| The rest | A tail command or one deployment's log | | | | | | |
| Stackstead today | Designed, not built: free text and filters such as `level:error service:booking-api`, counts per level and service, a histogram, "lines around this one". Demo v4 draws it, with saved searches, "Explain this" and "Summarise errors" | One stream | Each server is asked and the answers are joined | | | | 14 days on each server. Sending elsewhere is for later |

What this shows:

- **Neither main reference can search the logs of everything.** Only temps can. Stackstead's design already asks for it.
- **A page that opens with an answer is rare.** Coolify's newest page ranks servers and containers, and Zeabur leads with a sentence naming the heaviest service. Demo v4 opens empty and asks you to pick. Nobody has a table of every service with its average, its peak and its limit.
- **Nobody compares freely.** One chart with the servers or services you choose exists only inside a stack (ZaneOps), though the design asks for it.
- **Only temps says what a chart is made of** (the size of a point, the range, how long it is kept) **and what monitoring costs in disk.** Nobody says what it costs in CPU and memory.
- **Requests are everywhere, visitors in three.** Dokploy keeps 1000 lines. Coolify and temps go as far as countries and devices, and Coolify alone lets you choose how much of a visitor's address is kept.
- **Kinds of log live on separate pages everywhere**: the app's output, requests, builds, the panel's own, the audit trail. Nobody saves a search, raises an alert from a line, or masks secrets in what is read.
- **Honesty about limits is temps's best idea**: "Search paused", counts that ignore the text filter, a line that "has aged out". Stackstead asks each server and joins the answers, so it has one more thing to be honest about: a server that did not answer.

What each reference adds to the proposal:

- **Coolify:** servers ranked by pressure and the busiest containers, on a page that needs no picking; the plain meaning of 100% CPU; the choice of how much of a visitor's address to keep; a form for sending logs elsewhere.
- **Zeabur:** the sentence that names the heaviest service and its share; a problem with its fix; saying what cannot be seen and what is shown instead; who may read logs, said beside the log.
- **temps:** the disk forecast from the longest window; the line under each chart; what monitoring costs; requests ranked by service; one search box with filters and counts; "Search paused"; lines around a line; a line that has aged out; a budget with gaps marked.
- **Stormkit:** this period against the one before; counting on the server, with no script on the page.
- **ZaneOps:** several services on one chart; "Add Filter" from any field of an opened line; the panel's own traffic as a source.
- **windmill:** "with errors only"; counts per server on a search; saying that lines appear a little late.
- **HivePaaS:** every reason history is missing, with its fix.
- **Dokploy:** the lesson of a request history 1000 lines long.
- **Left out on purpose:** visitors, countries, devices and referrers, which are a website's analytics and not the platform's (Plausible can be run as an app); traces and error tracking; Grafana and a metrics store to install; a query language with regular expressions; sending logs elsewhere, which the design leaves for later.

Three things in the proposal add to the design, so they are the owner's call: a Requests page for everything, with the busiest, slowest and most failing paths from the proxy's log and nothing about who the visitor is; "tell me when this appears", an alert from a saved log search; and reading builds, requests and Stackstead's own log in the same place as the apps' output.

The proposal sent to the owner, five pages in `v3/`:

1. **Metrics.** It opens with an answer, nothing to pick: one sentence naming what is fullest and what uses the most; the servers ranked by pressure, each with its disk forecast; every service in one table with what it uses now, its average, its peak and its limit; what could be made smaller; and one line on how often points are taken, how long they are kept and what collecting them costs.
2. **Compare.** One metric, and the servers or services you choose on one chart, with the week before and deployments marked, and a table under it.
3. **Requests.** Every address ranked by requests, errors and time to answer, each against the week before; then the busiest, slowest and most failing paths.
4. **Logs.** One box for words and filters, with counts as you type. What kind (apps, builds, requests, Stackstead itself), which service, how bad. A time line of volume. One stream with each line marked by where it came from, and which servers answered. One line opened: its fields, the lines around it, "filter to this", the version that was live, a link to it. Saved searches, and "tell me when this appears".
5. **What these say when something is wrong:** a server that is silent or did not answer a search; a gap; too new to compare; no limit to measure against; a search that is paused; a line that is gone; lines dropped because a service wrote too fast; nothing matches.

The owner agreed ("Yes, draw them", 2026-11-10) to the five pages with the three additions. So these are now part of the design: a Requests page for everything, with paths from the proxy's own log and nothing about who the visitor is; "tell me when this appears", an alert from a saved log search; and builds, requests and Stackstead's own log read in the same place as the apps' output. Five pages are drawn in `v3/`. In the menu Metrics is now a place with three sections (What is in use, Compare, Requests) and saved views, and Logs a place with its saved searches.

- `v3/metrics.html`: it opens with an answer and nothing to pick. One sentence naming the fullest server and what uses the most on it. The servers, fullest first, with CPU, memory, disk, when the disk will be full and what runs there; a server that stopped reporting says so in its row. Every service in one table, closest to its limit first: memory and CPU as a bar against the limit with the peak marked, the average, the peak, 7 days as a small line, and a word where one is due ("At both limits", "Could be smaller", "No limit", "Asleep"). "Could be smaller" with a button for each, and "Nothing to measure against" for a service with no limit. One line says how often a point is taken, how long it is kept, and what collecting it costs.
- `v3/metrics-compare.html`: one metric, shown as a share of each one's limit or as an amount; the services chosen as chips; one chart with the limit, a deployment marked and the first one's week before; and the same in numbers, with "What changed" naming the deployment after which a line turned.
- `v3/requests.html`: four numbers for the week against the week before; every address with its requests, the share that failed and how fast most were answered; then the busiest, the slowest and the most failing paths. One line says what is counted and that nothing about the visitor is kept.
- `v3/logs.html`: one box for words and filters; a switch for the kind (apps, builds, requests, Stackstead); services and levels with counts; lines each minute; and which servers answered, with the one that did not. `?line=open` shows a search with one line opened beside the stream: the whole line, its fields with "Only this" and "Leave out", the version that was live, how often it was seen, the lines around it, a link to it, the alert it belongs to, and "Tell me when this appears".
- `v3/watch-all-states.html`: twenty-three cases in three columns: metrics (nothing stands out, no numbers since, a gap, too new to compare, no limit, the forecast moved, older than is kept, shown in steps), requests (nobody asked, nothing to count, behind Cloudflare, one path far above its usual, it fell to nothing, paths folded together) and logs (a server did not answer, searched back only so far, nothing matches, a line that is gone, lines dropped, kept fewer days, the level is a guess, not yours to read, it told you once).

Two things differ from demo v4. Its Metrics page opened empty with "Pick at least one service"; here that is the second page, Compare, and the first page answers without picking. Its Logs page read the apps' output only; here the kind is a switch.

Drawn but not built yet: all of it. The product has one service's Logs tab and nothing else here. The design covers the measures per server, per container and per app, 15-second points kept 30 days, comparing across services, and a log search that asks every server, with filters, counts, a histogram and the lines around a line. Beyond the design, these pages add: the three items the owner agreed to; the table of every service with its average, peak and limit; "could be smaller"; the disk forecast per server on this page; "what changed" beside a line that turned; what collecting costs; which servers answered a search and which did not; a search that says how far back it has looked; a link to one line; the version that was live when a line was written; and how many days of logs each server really keeps.

## What the references do for every deployment in one list, and for activity

Compared on 2026-11-10, before anything was proposed or drawn. One service's own deployments, one deployment's page and going back were studied and drawn earlier; this is the level above. I read Dokploy's and Coolify's code. Two studies read every other reference: Openship, temps, Zeabur, devpush, ZaneOps, Stormkit, HivePaaS and Peon; CapRover's server; Dokku and Kamal; and a pass over the other eleven folders. I checked forty of the studies' quoted lines in the code and all were there. Stackstead's design, its Phase 3 design, its built Activity page and demo v4's two pages were read again.

### Every deployment in one list

| Product | One list for everything | What a row says | Finding | Running and waiting | Acting from the list | Numbers, and what is kept |
|---|---|---|---|---|---|---|
| Dokploy | A tab under Overview: "All application and compose deployments in one place." | Service, project, environment, server, title, status, created | A search, "All statuses", "All types" | **A second tab shows the job runner's own table**: Job ID, a label such as "Application 1a2b3c4d…" with no name, State, Added, Processed, Finished, Error. Nothing on how many run at once or why one waits | Open. Cancel, for an active job | None |
| Coolify | **None.** A small list in the top bar of what is "In progress" or "Queued" | Project and environment | None | | Open | |
| Openship | **A top-level page**: "{deployments} total across {projects} projects", newest first | The project, a version, a state, **one chip per service**, the commit message, the age, the build time, the branch. Not who started it | A search, tabs by state, a project, 7 / 30 / 90 days, all in the address | **"Build queued · Position {n}" with the reason**: "Waiting for a simultaneous build slot." / "Waiting for available CPU or memory on the server." "It will start automatically." But only on its cloud | Cancel, "Rollback to this version", pin | **"Success rate", with its sum said**; daily outcomes; the average build; "Top 6 by failures". Releases to keep is a setting, and a rollback says when "its image has been pruned" |
| Stormkit | "Team Deployments": "all of your team's deployments in a single view" | The commit, the branch, "by author", how long, "priority", "published" | None | A limit of 10, in a variable. **"Run next"** on a waiting one, and a pattern in the commit message that jumps the queue | Publish, run next, restart, stop | None |
| devpush | "Latest deployments" on the team's home; the full list is per project | Project, environment, branch, the commit message or "Manual deploy" | Per project: environment, state, date, branch | One at a time per environment, the newest wins, **and the reason is kept**: "Canceled because a newer webhook deployment was queued." | Redeploy, roll back | None |
| HivePaaS | One list of all tasks; a deploy is one kind | State, kind, how long, retries | Project, app, kind, state, dates | A limit of 10, in a config file | "Cancel task" | None |
| Peon | No page. A notice for the whole workspace: "N deployments running" | "project / service", "Queued" or "Deploying", and "preview" | | | Open | |
| temps | None | | | **A build server's rule in one sentence**: "Now: up to N builds at a time. A build waits up to X for a slot and stops after Y." A build that ran out of memory says to lower that number | | A calendar of deploys per project |
| ZaneOps, Zeabur, CapRover | None | | | A limit in a variable (ZaneOps). Zeabur: "This build starts when another one finishes." CapRover: one build at a time for the whole server | | |
| Dokku, Kamal | A command lists what is building now (Dokku). A lock that names who holds it (Kamal) | Dokku: the exact thing that started it | | | Cancel | Dokku: "pruned by count, not by age", 20 for each app |
| seelf, windmill | A jobs page (seelf). windmill's runs page has about fifteen filters, who and what started it among them | | | windmill: a counter "Waiting for workers" and a chart of how long jobs waited | **windmill: "Cancel all jobs matching filters"** | |
| The rest | Per app, or nothing | | | | | |
| Stackstead today | The page of one deployment is built. Demo v4 draws a Deployments page: a sentence, chips by state, a table, and a "Build queue" card | | By state | Built: build slots on each server, "one per 4 GB of build memory, 1 to 4"; a push with more images than slots "builds them in turns, shown as waiting"; a newer push replaces an older deployment | | |

### Who did what

| Product | Where it is, and who sees it | What is recorded | What an entry says | Before and after | Finding | Kept, and taken out |
|---|---|---|---|---|---|---|
| Dokploy | **A paid feature**: "Audit logs are available as part of Dokploy Enterprise." | "Track all actions performed by members": created, updated, deleted, deployed, cancelled, sign-ins | A table: date, email, action, resource, name, role, metadata | None | User, name, action, resource, dates | **Export** for spreadsheets or in full, with its limit said: "Only the newest N of M entries are included." |
| Coolify | In the team's settings: "Activity from the last 90 days for the current team." | Actions by people, tokens, the API, an AI client, webhooks, the system and the scheduler | Actor, activity, source, time. A token shows by its name | **"View changes": the field, "Previous value", "New value"**, with secrets replaced by "[REDACTED]" | A search, the action, the source | 90 days. No export |
| Openship | **A page of its own, "not a settings tab: nothing here is a setting"** | About 120 kinds. **Refusals**: "tried to delete", "App deletion refused". What the system did by itself, about a third of all rows. **Switching recording off is itself recorded** | **A sentence**: "Sarah deployed api-gateway", with where it came from: "Dashboard", "AI assistant", "CLI", "API", "Webhook", "System". An AI client shows under its own name. Opened: who, "Came from", the address | "Before" / "After" / "Removed" as data, behind "Technical details" | Tabs by kind with counts, a search, a person, a period, a source, all in the address; grouped by day | 7 to 365 days, 90 by default. "Older entries are deleted automatically." No export |
| temps | A top-level page, for admins | Widely, **with failures**: a failed sign-in, "permission denied", a refused second step | A sentence with the raw code under it: "Assigned role admin to x". The address with its city and country | None | Kind, user, a time range | "Audit records are the system's history of record and must outlive the accounts they describe" |
| HivePaaS | One list for the system, and the same list for one project | 31 kinds, few on purpose. **A refusal is first-class**: "a denied attempt is the only signal that somebody is trying doors" | A card: allowed or denied, the kind, the person, an "API Key" mark, the address, the session | A detail that "must never hold a secret value, not even shortened or hashed" | Project, app, kind, source, result, person, dates | "Rows are append-only." 90 days, **and the record of a revealed secret cannot be aged out early**: "shortening it would be a supported way to erase the record of one's own reveals" |
| Peon | In settings, for the owner | "Mutating actions in this workspace" | When, actor, action, target, with the actor's role at the time | Data | A search, action, actor, dates | Not found |
| windmill | A top-level page. "You can only see your own audit logs unless you are an admin." | Operations by kind | A table with raw operation names | The parameters | **Click a value to filter by it**; a time line that zooms; "View run" | 365 days by default; a download of what is on the screen |
| Stormkit | An "Activity Feed" for a team or one app. **Paid** | Changes, publishes, "Revealed environment variable values" | A sentence with links, "by x" or "x api key" | **A "Diff" for each row**, and a secret as a mark, not a value: "(SMTP password changed)" | None | Not found |
| Kamal, capistrano, Dokku | A text file on the server | Deploys and commands | One line: "deployed as release x by user" | | | A file that is only added to |
| Zeabur, ZaneOps, devpush, CapRover and the rest | None | | | | | |
| Stackstead today | **Built**: an Activity page with When, Who, What and a tag, and a filter by who made the change. Designed: "immutable from the UI and retained for 1 year", an export, and every action "where possible, undoable" | Every change, by a person, the assistant, an MCP client, GitHub or the scheduler; every terminal command; every restore test | A sentence | Not built | By who | A year |

What this shows:

- **A list of every deployment exists in a few places, and it is always history first.** Nobody puts what is running and waiting above it, and nobody says what a waiting deployment waits behind. Dokploy shows its job runner's table with ids in place of names.
- **How many may run at once is hidden.** It is a variable or a config file nearly everywhere. Only temps says a build server's rule in a sentence. Stackstead already has build slots, and no screen says so.
- **The row rarely says who or what started a deployment**, and only windmill can filter by it.
- **Numbers about deploying exist once** (Openship), with the sum behind the success rate said.
- **Who did what is paid in two references** (Dokploy, Stormkit) and missing in five. Stackstead has it built and free.
- **The best records keep refusals and what the system did by itself** (Openship, HivePaaS, temps), and three keep before and after (Coolify, Openship, Stormkit). Only Coolify lists the fields in words; the others show data side by side.
- **Nobody acts from an entry.** No undo, no "this was not me", no ending a session. Stackstead's design already says every action declares a way to undo it.
- **HivePaaS has the sharpest rule:** the record of a revealed secret cannot be made to disappear by shortening how long entries are kept.

What each reference adds to the proposal:

- **Openship:** one row for one push, with a chip for each service; a waiting deployment with its place and its reason; the success rate with its sum; saying when an old version's image is gone. For activity: a page of its own; sentences; refusals; where an act came from, with an AI client under its own name; every filter in the address; recording its own switching off.
- **Coolify:** before and after as fields in words, with secrets replaced; the small list of what is in progress, kept in the top bar.
- **temps:** a build server's rule in one sentence; failed sign-ins and denials; the address with its place; entries that outlive the account.
- **HivePaaS:** refusals as a result you can filter by; the floor under revealed secrets; the same list for one project; few kinds.
- **devpush:** the reason a deployment was stopped, kept and shown; the confirm that says what it will stop.
- **Stormkit:** "Run next" on a waiting deployment; a secret as a mark and not a value.
- **windmill:** click a value to filter by it; "stop all that match"; how long things waited.
- **Zeabur:** the plain sentence for waiting. **Dokku:** the exact thing that started a deployment; how many are kept, said. **Kamal:** a hold that names who holds it, which the redesign already has.
- **Dokploy:** an export that says what it leaves out; and the lesson of a queue shown as the runner's own table.
- **Left out on purpose:** pinning a version (the redesign keeps the last 5 and says so); a pattern in a commit message that jumps the queue; deleting a deployment from the list; raw operation codes as the main text of an entry.

Three things in the proposal add to the design, so they are the owner's call: "this was not me" on an entry, which ends that session or cancels that token and tells the owners; sign-ins and refused attempts kept in Activity beside changes; and "run next" on a waiting deployment.

The proposal sent to the owner, three pages in `v3/`:

1. **Deployments.** What is running and what is waiting comes first, and each waiting one says what it waits for by name: a build slot, checks, a hold, or the deployment in front of it. Then the history, one row for each push: what changed, which service and project, who or what started it, how it ended and how long it took, with previews marked. Filters by state, project and who started it. Stop, try again and go back, from the row. A line on each build server's rule and how long builds waited. Numbers for 30 days: how many, how many went live, the usual time, and the step that fails most.
2. **Activity.** A sentence for each entry, grouped by day, with who it was and where it came from: a person, the assistant, an AI client by name, GitHub, the scheduler, a token. What Stackstead did by itself can be hidden. Refused attempts and sign-ins are there too. One entry opened: before and after, field by field, with a secret shown as "changed" and never as a value; where it came from; the approval behind it; "Undo this" where the action can be undone; and "This was not me". Search, filters you can link to, and an export that says what it holds.
3. **What both say when something is unusual:** a deployment waiting behind another by name, held, replaced, stopped by a person, lost with its server, out of memory; an entry by someone since removed, by a token since cancelled, refused, an undo that is no longer possible, and what "this was not me" did.

The owner agreed ("Yes, draw them", 2026-11-10) to the three pages with the three additions. So these are now part of the design: "this was not me" on an entry, which signs that device out or cancels that token and tells the owners; sign-ins and refused attempts kept in Activity beside changes; and "run next" on a waiting deployment. Three pages are drawn in `v3/`, and the two links in the menu and the "1 deploying" mark in the top bar now lead to them.

- `v3/deployments.html`: "Now" comes first: what is running, with its step, its server, how long so far and what started it; then what waits, each saying what it waits for by name. "Before" is one row for each push: how it ended and why, what changed, the service, who or what started it, when and how long, with previews marked and a filter by how it ended, by project and by who started it; "Go back" and "Try again" from the row. Under it: the last 30 days in four numbers, with what "went live" leaves out; where builds run, as one sentence for each build server; and what is kept. `?state=busy` shows one build running, three waiting behind it by name with "Run next", one held with who holds it and why, and "Stop all that wait".
- `v3/activity.html`: one sentence for each entry, grouped by day, with a mark for who it was: a person, GitHub, the assistant, an AI client, a token, or Stackstead itself. Chips for refused attempts, secrets looked at, sign-ins and what waits for you. Routine work by Stackstead is folded into one row. One entry is opened beside the list: before and after field by field, with a secret shown as "Set" and never as a value; a note that the change is not live yet; who, through what, when, the device and where from; "Undo this", with why it is still possible; and "This was not me", with what it does.
- `v3/deploys-activity-states.html`: twenty-five cases in three columns: a deployment in the list (waiting for the build server, waiting for checks, held, nothing to deploy, replaced, stopped by a person, lost with its server, out of memory, gave up waiting), an entry (refused, failed sign-ins, a sign-in from somewhere new, a secret looked at, by an AI client, by someone no longer here, by a token since cancelled, no off switch, older than a year), and acting from an entry (undone, cannot be undone any more, undone another way, cannot be unseen, "this was not me" for a sign-in and for a token, exported).

One number was corrected while drawing. The first draft said build-01 runs three builds at once. The Phase 3 design gives one slot for each 4 GB of build memory, and build-01 has 4 GB, so it builds one at a time. The busy scene now shows that, and it shows waiting better.

Drawn but not built yet:

- Deployments: one deployment's page, build slots and "a newer push replaces an older one" exist. Not built: the list of everything; "Now" above the history; what a waiting deployment waits for, by name; who or what started it as a column and a filter; stop, try again and go back from a row; "run next"; "stop all that wait"; the numbers for 30 days; the build server's rule and the longest wait on a screen; a deployment marked lost when its server stops answering.
- Activity: the page exists with when, who, what and a tag, and a filter by who. Not built: marks for the kind of actor beyond the built icons; a search; chips for refused, secrets, sign-ins; sign-ins and refused attempts as entries; folding routine work; an opened entry with before and after; the device and where from; "Undo this"; "This was not me"; export; the rule that the record of a secret being looked at is kept the full year.

## What the references do for a database

Compared on 2026-11-10, before anything was proposed or drawn. Backups and restores, a port opened to the internet, storage, logs, metrics, the terminal and the danger zone were studied and drawn earlier for any service. This is what is a database's own: making one, giving it to an app, looking inside, bringing data in and out, a new version, its settings, and what goes wrong. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, Peon, Stormkit, ZaneOps and devpush; CapRover's server; Dokku, Kamal and flynn; and a pass over seelf, Reguant, RootPanel, shokku, peas, piku, deis, rack, capistrano and windmill. I checked seventy-one of the studies' quoted lines in the code and all were there. Stackstead's design, its built database screens and demo v4's page were read again.

### Making a database and giving it to an app

| Product | Kinds and versions | What making one asks | The password | Giving it to an app | Reaching it from outside | Users inside |
|---|---|---|---|---|---|---|
| Dokploy | Six kinds, each with pages of its own. The default image floats on a major version: `postgres:18`, `mysql:8` | Name, "App Name", "Database Name", "Database User", "Docker image" | **Typed by hand**, and some characters are refused: "Password contains invalid characters." | **Nothing.** You copy "Internal Connection URL" into the app's variables yourself | "External Credentials": set a port "to make the database reachable through the internet". No warning | One. A dialog changes its password |
| Coolify | Nine kinds. "Use a published PostgreSQL image from Docker Hub." | Name, image, username ("If empty: postgres"), password, "Initial database", arguments for the first start, scripts that run once | Made for you, in a field you can type over. **The honest note**: "Changing values here does not update PostgreSQL. Update PostgreSQL first, then synchronize the values here so backups and other automations continue working." | A variable can point at another resource (studied with variables). No list of who uses the database | "Public access", studied with networking | One |
| Zeabur | PostgreSQL 16 to 18, MongoDB, MySQL, MariaDB, Dragonfly, **each version pinned exactly** | Engine, Name, Version, Instances, Storage, Size (Small / Medium / Large), then a review before anything is made | **No field**: "Passwords are generated for you, and the connection details can go straight into a service's variables." Letters and digits only, so it is safe in an address | **"Connect to a service"**: "Optional. Each gets the connection string as a variable." The variable's name is shown and can be changed, and gets a prefix when the app already has one. **By reference**: "The values stay in secret x; the service only points to them." "Connected to x." / "Not connected to a service yet." | "Reachable from inside the cluster." A shell command to copy | One. Changing its password: not found |
| temps | A list of allowed PostgreSQL images, 15 to 18, with pgvector and timescaledb variants | **A name.** Database, user and password sit under "Advanced configuration" | "PostgreSQL password (auto-generated if not provided or empty)" | "Linked services": "These variables are automatically available to every linked service". `POSTGRES_URL` and five parts; no `DATABASE_URL`. One server can hold a database for each environment, named `<project>_<env>`, made "on its first deployment" | A host port | Every linked service shares the admin user |
| Openship | A catalogue of images, some pinned and some `latest`; "or paste any Docker image" | A template's fields | Made for you. Its PostgreSQL template makes two, an admin's and the application's | **"Use in a project"**: "Share this service with another project using a connection." "Values to inject". "Internal (recommended)" or "Public", which "needs the database port open." "If the target is already deployed, Openship tries to redeploy it right away." **"Used by"**, with how many projects use the connection | "Publish port": "Open port N on your server firewall to connect from outside." "Forward to localhost" | Two in the template |
| HivePaaS | A database is an app with a kind | Database name, username, user password, root password, SSL mode, all typed | Typed. **And the best words for changing one**: "PostgreSQL reads POSTGRES_PASSWORD only when it first creates its data directory. Afterwards the password lives inside the database, and saving here does not change it." Then "Change it in this order", with the command to copy | By reference: "Never copy a password into an app: refer to the database's shared variables, resolved on each deployment." Three groups: "Connection string", "Individual variables", "libpq variables" | Not found | One, and the root |
| Peon | Eight kinds; a version picker for PostgreSQL only | Little: the user and the passwords are made for you | Made for you | **None.** "URL (internal)" and "URL (public)" to copy | A public switch, studied with networking | One |
| Stormkit | PostgreSQL only, as a schema and not a server | "Attach Database" to an environment | Made for you | `DATABASE_URL` is filled in. Each environment gets a schema of its own | Not found | **Two for each environment**: a "Migration user" that may change tables and an "App user" that may only read and write rows |
| Dokku, flynn | By plugin (Dokku); built in (flynn) | A command and a name | Made for you | **One command links**: it sets `DATABASE_URL` and restarts the app (Dokku). `flynn resource add postgres` gives the app **a user and a database of its own** | A command to expose it (Dokku) | By command |
| Kamal, rack | An "accessory" in the config file (Kamal); a resource in its file (rack) | Lines in a file | Yours | A variable you write | Kamal makes you say which address it listens on and will not guess | Yours |
| ZaneOps, CapRover, seelf | Templates or a Compose file only | | A template can make one (ZaneOps) | By hand | | |
| devpush, Reguant, RootPanel, shokku, peas, piku, deis, capistrano, windmill | Nothing of their own. shokku wraps Dokku's links; windmill connects to databases that run elsewhere | | | | | |
| Stackstead today | **Built**: PostgreSQL 16, 17 or 18, with pgvector as a tick, and Redis 8 | Project and environment, a name ("Apps in the environment reach it by this name."), the version | Made for you. Revealing it "is recorded in Activity." | **Built**: "Link an app": "The app gets the address, user and password in one variable at its next deploy." `DATABASE_URL`, and a second database gets a name of its own. Unlinking: "The database and its data are not changed." | **Built, and no reference has it**: a tunnel by a command. "Nothing opens on the server", and it closes by itself | One. Designed: changing the password updates linked services |

### A running database

| Product | Its page | Numbers from the engine | Looking inside | Data in and out | A new version | Settings and extensions | Trouble, stopping and deleting |
|---|---|---|---|---|---|---|---|
| Dokploy | General (Deploy, Reload, Start, Stop, each "Are you sure ...?"), Environment, Logs, Monitoring, Backups, Advanced | None: the container's CPU and memory | "Open Terminal" | Only a restore from one of its own backups | Change the image tag. One good warning when the new image keeps its data somewhere else: "Postgres may crash-loop or start with an empty database." | The image, and a custom command | **"Rebuild Database"** beside the ordinary settings: "This action will completely reset your database to its initial state. All data, tables, and configurations will be removed." |
| Coolify | Details, credentials, access, configuration, scripts; backups and their runs; import | None. It says when it cannot tell: "Docker is not running a healthcheck probe, so Coolify cannot report a healthy or unhealthy state." | A terminal | **The best import**: a file dropped in, a path on the server, or an object in S3. "Coolify detects the backup format (SQL, archive, gzip, bz2, xz, zip, or tar) before it changes the database." Each option says its cost: "Leave this off for backups from another server (for example Amazon RDS): its roles usually do not exist here, and the whole restore would be rolled back." "Show import command". Out: only a backup | Change the image | "Custom PostgreSQL configuration", a text box | Covered with the danger zone |
| temps | Two menus. "Explore": Monitoring, Browse data, Logs, Query performance. "Actions": Backup, Restore, Import data, Edit, Upgrade, Major Version Upgrade, Stop, Delete. A health card, and an "N linked" mark in the header | **Yes, alone**: connections by what they are doing, queries that run long, each database's size, cache hits; for Redis memory, hits and evicted keys. "Top queries by mean execution time from pg_stat_statements". Not found: connections against the most allowed | A tree of tables with "Filter data (SQL WHERE clause)...". Reading only; no query box | From another database by its address: "The connection string is used for this import only and is never stored." "Replace the database if it holds data". **"All or nothing"** against "A failed import can leave part of the data". No file, no export | **A major upgrade as a run you can follow**: "A full backup is taken before anything changes, and the old volume is retained for 7 days in case you need to roll back." It lists its steps, refuses more than one major step at a time, and "a retry resumes from that same phase". Going back says its price: "all data written after the upgrade was applied will be permanently lost". A minor one: "The service will be stopped during the upgrade." | "Maximum connections (updateable)". "Memory and CPU apply live." **An extension that needs a restart says so**: "Active connections will be briefly dropped and in-flight transactions rolled back. The database will come back online in a few seconds." | A failed start shows a log excerpt and "Temps has not changed or deleted this service's container or volumes." Stop: "Every linked service will lose access to it until it is started again." Delete: type the name; the linked apps are not named |
| Zeabur | Overview, logs, backups, events, settings. Ready, Starting, Degraded, Failing, Paused | None. One alert when it has been unhealthy for 15 minutes | "A shell in the database", as a terminal and as a command to copy | **"Export"**: "Runs x on the primary with your terminal access and downloads the dump it makes." No import. "New database from a backup point" | Not found | Sizes Small / Medium / Large. Storage: "It can grow, not go below x." | "One instance: nothing takes over if it fails, and its data is on one volume." Delete says what goes and what stays: "Backups already in the bucket stay." "Keeps the secret x, which y still uses." |
| HivePaaS | A "Managed database" tab with four cards: "Archiving", "Restore window", "Last base backup", "Last restore test" | Only how far a copy is behind | None | A dump on a schedule. **"Name a moment, before a migration or an import, to restore to it exactly."** | None; the version is a typed tag | Backup settings | **"Switch consumers"** moves the apps to another database: "Their variables are applied to their running services either way, which restart." "Stop managing": "the database and its archive stay." |
| Openship | "Database controls", which is about copies only | None | Admin tools bundled into its templates: "A persistent PostgreSQL database with pgAdmin for browser-based administration and SQL queries." | None | None | None | Honest words about copies: "replicas can lag"; "With one read replica, writes pause if that replica is unavailable." |
| Peon, devpush | A service like any other | None | None | A dump for backups | The image tag | None | devpush: "Database restores do not have automatic volume rollback." |
| Stormkit | A schema for each environment | None | None | None | None | "Enable schema migrations" | "Delete Database Schema" |
| Dokku, Kamal, flynn | Commands | None | `flynn pg psql`; a command run inside (Kamal) | `postgres:export` and `postgres:import` (Dokku), good "so long as the datastore version does not change". `flynn pg dump`, `flynn pg restore` | No command for it | Extensions by SQL (flynn) | Dokku will not destroy a database while an app is linked. Kamal: "This will remove all containers, images and data directories for x. Are you sure?" flynn runs copies and moves to one "with no loss of data" |
| windmill | It manages databases that run elsewhere; not a hosting panel | | **A query box**, where a change to tables becomes "migration prompts instead of running them ad-hoc"; "Delete row" | "Download loaded rows as CSV" | | | |
| ZaneOps, CapRover, seelf, Reguant, RootPanel, shokku, peas, piku, deis, rack, capistrano | Nothing of a database's own | | | | | | |
| Stackstead today | **Built**: where it runs, "One copy, always", the address for apps, linked apps, the tunnel | Not built. Designed: connections and queries a second, slow queries, the largest tables | Not built. Designed: a list of tables and a query console, "read-only by default" | Restoring into a copy first, with a check, is designed and drawn under Backups. Import and export: none | **Built**: "Change version", for owners, "with its next deploy". Designed: "Version upgrades are explicit actions, never part of an app deploy, and are announced in the UI." | pgvector as a tick. For Redis: how it keeps data, a memory limit, "When memory is full" | The danger zone drawn for any service |

What this shows:

- **The password is made for you nearly everywhere.** Dokploy and HivePaaS still ask you to type one. Coolify and HivePaaS say the trap out loud: a password saved in the panel is not the password inside the database. Nobody changes it in both places in one act. Stackstead's design already says it will.
- **Linking is the dividing line.** Dokploy and Peon give you an address to copy. Zeabur, temps, Openship, HivePaaS, Dokku and flynn put it in the app for you, and Zeabur and HivePaaS do it by reference, so a changed value follows. Only Openship and Zeabur show who uses a database.
- **Nobody checks from the app's side** that the app can really reach the database and sign in.
- **Every app shares one user**, except in flynn (a user and a database for each app) and Stormkit (two users with different rights). So unlinking an app takes its variable away and not its access.
- **Only temps reads numbers from the engine.** Everybody else shows the container. Nobody shows connections against the most allowed, and nobody says "too many connections" or "the disk is full" for a database in plain words.
- **Looking inside is a shell or a bundled admin tool.** temps browses tables, reading only. A query box exists only in windmill, which hosts nothing.
- **A new major version is "change the image and hope"** everywhere but temps, which makes it a run: a backup first, steps, a way back for 7 days, and the price of going back said. Nobody rehearses it on a copy first.
- **Bringing data in is good in two places.** Coolify takes a file, checks it before anything changes and says what each option costs. temps copies from another database, uses the address once, and offers all or nothing. Getting data out as a download is only in Zeabur. Nobody states a size limit, and nobody copies a database in one step.
- **Settings are a text box or nothing.** Only temps says when a change restarts the database and what that does to connections.
- **Deleting never names the apps that will stop working.** Dokku refuses while an app is linked; Zeabur names who still uses a secret.
- **Copies that take over** are in temps, Zeabur, HivePaaS, Openship and flynn, with honest words about their limits. Stackstead's design is one copy, always, with going back to any second of 7 days as its answer.

What each reference adds to the proposal:

- **temps:** the major upgrade as a run with a backup first, its steps, a retry from the same step, and the way back with its price; numbers from the engine and the slowest queries; an import from another database whose address is used once; "all or nothing"; saying when a setting or an extension restarts the database; a failed start that says nothing was changed or deleted; how many apps are linked, in the header; a name as the only question when making one.
- **Zeabur:** exact versions; a review before anything is made; the variable's name shown and changeable, with a prefix for a second database; "Connected to" and "Not connected to a service yet."; export as a download; a delete that says what goes and what stays.
- **Coolify:** an import that checks the file before it changes anything and says each option's cost; "Show import command"; the note that a password changed here is not changed in the database; hiding scripts that can hold credentials.
- **HivePaaS:** the plain account of why a typed password does not change the database; naming a moment before a migration; moving every app to another database in one step; "Restore window" and "Last restore test" on the database's own page.
- **Openship:** "Used by"; inside the private network as the recommended way and public as a choice with its cost; "tries to redeploy it right away"; honest words about copies.
- **Stormkit and flynn:** a user of the app's own, and a user that cannot change tables.
- **Dokku:** refusing to delete while an app is linked; linking as one act that also restarts the app.
- **Dokploy:** the warning when a new image keeps its data somewhere else. And two lessons: a typed password with forbidden characters, and "Rebuild Database" beside the ordinary settings.
- **windmill:** a query box that treats a change to tables differently from a question; rows downloaded as a file.
- **Peon:** two addresses named by where they work. **Kamal:** never guessing where a database listens. **devpush:** saying what a restore does not roll back.
- **Left out on purpose:** copies that take over (the design says one copy, always); connection pooling; more kinds than PostgreSQL and Redis for now; a typed password; a free image tag for a managed database; arguments and scripts for the first start; a bundled admin tool; a settings text box; "Rebuild Database"; opening a port as the way in (the tunnel is the way, and the networking page already draws the warning for a port).

Five things in the proposal add to the design, so they are the owner's call: a user of its own for each linked app; a check from the app's side that it can reach the database and sign in; a major upgrade rehearsed on a copy before the real one; changes from the query box only for owners, for a short time, with a named moment to go back to; and "name this moment" as an action of its own.

The owner agreed ("proceed with all 5 recommendations", 2026-11-10). So these are now part of the design: each linked app gets a user of its own; Stackstead signs in from the app's side to prove a link works; a major upgrade is rehearsed on a copy before the real one; the query box only reads, and an owner can allow changes for 15 minutes with a named moment first; and "name this moment" is an action of its own. Nine pages are drawn in `v3/`, one more than proposed, because the upgrade is clearer as a flow of its own. In the sidebar a database lists Overview, Connect, Data, Logs, Metrics and Backups, then under Setup: Version & upgrade, Import & export, Settings, Storage, Resources, Networking, Notifications and the danger zone. Source, domains, workers and deploy behaviour do not apply and are gone.

- `v3/database.html`: orders-db. One sentence, six facts, then four numbers read from PostgreSQL itself: connections against the most allowed, queries a second, size and how fast it grows, memory. "Where its time goes" lists the queries by total time, and marks one that reads a whole table. The largest tables. Who is connected now, by name. "Going back": how far, the last full copy, the last restore test, and the named moments.
- `v3/database-connect.html`: the apps that use it, each with the variable it gets, its own user, and the result of signing in from the app's side. Who is not linked and why that is fine. The tunnel from your computer, with the one that is open now, who opened it, that it only reads, and when it closes. The address. The users, and what "Change" does to a password in one go, with putting the old one back if the proof fails.
- `v3/database-data.html`: the tables, largest first; one table's rows with filters and a download; `?view=query` a question in SQL that only reads, with its limits said; `?view=write` the 15 minutes in which an owner may change data: the named moment, the statement tried without keeping it, and how many rows it would change on the button.
- `v3/database-version.html`: a small update that waits, what is in it, what putting it in does and when (in the planned work, in the quietest hour, or now); a switch to put small updates in without asking; how a major upgrade goes, in three sentences; what runs now and until when it gets fixes; what happened before.
- `v3/database-upgrade.html`: a flow sheet, bakery-db from 17 to 18: choose, with checks; the rehearsal on a copy, with how long it took, the same rows, the same answers; the upgrade as seven steps with what happens if one fails; afterwards, with the way back and its price as a number.
- `v3/database-import.html`: where data comes from (a file with its size limit said, the server or storage, another database whose address is used once); what was checked before anything changes; where it goes (a copy first, or straight in for owners), all or nothing. Taking data out: a dump, a copy to a new database, one table as a file. What was done before.
- `v3/database-settings.html`: five settings in plain words, each with what changing it costs; a change that is saved and waits for a restart, with when to do it; extensions; what Stackstead works out from the memory limit; what a restart means.
- `v3/new-database.html`: a flow sheet, the path behind "A database" in New service: a kind, a name and an exact version, and who to give it to; a review; watching it being made, which ends when the app has signed in; and what the form asks for Redis.
- `v3/database-states.html`: twenty-seven cases in three columns: getting in (too many connections, an app that cannot sign in, a password change stopped half way, linked and not signed in yet, a second database, unlinked, a tunnel closed, not allowed, open to the internet), while it runs (starting, did not start, cannot save, stopped for memory, one query holding others up, a gap in going back, stopped by a person, Redis full, Redis started empty), and changing it (a rehearsal that failed, an upgrade that stopped, the way back ending, not a dump, an import that failed, a refused change, a change to every row, the 15 minutes over, deleting).

One sentence in `v3/new-service.html` was corrected: the database choice named six kinds, and Stackstead runs PostgreSQL and Redis.

Drawn but not built yet:

- Built: making a PostgreSQL or Redis database with a made password; the address for apps; linking with `DATABASE_URL`; the tunnel; a reveal recorded in Activity; "Change version" for owners; one copy, always.
- Making and linking: an exact version shown and pinned; choosing the apps while making it; the review; watching it being made; a user of its own for each app, and removing it on unlink; the sign-in from the app's side; "connected now" with a count; changing a password in both places in one go, and putting it back if the proof fails; a tunnel that only reads, and the list of open tunnels with "End it now".
- Looking: numbers from the engine (connections against the most allowed, queries a second, size and growth); queries by total time, with a whole-table read marked; the largest tables; who is connected, by name; the tables and rows; filters; downloads; the query box and its limits; the 15 minutes of changes with a statement tried first; the refusal of a change to every row without the table's name.
- Changing: named moments, by Stackstead before a release step and by a person; a small update as an action with a time, and the switch to put them in without asking; the rehearsal; the upgrade as steps with the old data kept; the way back for 7 days with its price; import from a file, the server, storage or another database, checked first, into a copy; a dump as a download; a copy to a new database; settings with their cost; a change that waits for a restart; adding a setting by name.
- Trouble: every case on the sheet that is not Docker's own state: too many connections and who holds them, a password changed from outside, a full disk said as "it cannot save", a query that holds others up, a gap in going back, and a delete that names the apps.

## What the references do for a project as a whole, its environments and its previews

Compared on 2026-11-10, before anything was proposed or drawn. The list of projects, one project's services and making a project were studied and drawn earlier, and so were a service's own variables. This is the rest of a project: values shared by its services, its environments and moving a version between them, a preview for each pull request, who may see the project, and renaming, copying and deleting it. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit; CapRover's server; Dokku and Kamal; and a pass over seelf, Reguant, RootPanel, shokku, peas, piku, flynn, deis, rack, capistrano and windmill. I checked ninety-four of the studies' quoted lines in the code and all were there. Stackstead's design, its built project screens and demo v4's project page were read again.

### Values shared by a project's services

| Product | Where a shared value is set | How a service gets it | When names clash | Who uses it | When a change arrives | Secrets |
|---|---|---|---|---|---|---|
| Dokploy | Two text boxes: one for the project, "accessible to all services of this project", and one for each environment | **Only by naming it** in the service's own variables: `${{project.NAME}}`, `${{environment.NAME}}` | Nothing to clash: the service writes the reference | Not shown | Not said | The same text box. A vault can be referred to |
| Coolify | **A place of its own**, four scopes as cards: "Team wide", "Project wide", "Environment wide", "Server wide" | By naming it (studied with variables) | The same | **Lists "Most used", "Recently changed" and "Not used"**, and warns of a reference "to a shared variable that does not exist" | Not said | As other variables |
| Zeabur | Named groups in the project: "A group of variables that services of this project can read." | A service opts in to a group: every key ("including keys added later") or one key under a name it chooses | Reported: "The container already has x." | **"Used by"**, or "No service uses it yet." | "A service reads new values when it restarts." | A choice for the group: "Values stay hidden until someone allowed to read secrets shows them." or "Anyone who can see the project can read the values." |
| temps | On the project. "All environments" or "Only x", and **"Include in previews"** | By itself: "Every service in x receives these on its next deployment." | **Said once, where you set it**: "A service's own variable with the same name always wins". On the service: "Overridden by this service's own x" | Everyone, by rule. And a nudge on the service: "Setting the same value on every service in x?" | "services pick it up on their next deployment"; after a delete, "Running deployments keep their current value until then." | "Write-only: nobody can read the value back, including you." |
| Openship | One "Project environment (build + shared runtime)" | By itself | **The service names what it overrides**: "These keys take precedence over project values for this service: x." | Everyone | **"Saved. Restart to apply runtime changes. Rebuild and redeploy to apply values used when building an image."** with a button "Apply (restart, no rebuild)" | Masked. A value owned by a connection says so and sends you there |
| HivePaaS | On the project, split into build time and run time, for all environments or the one chosen | By itself: "Inherited Runtime Env Variables" above the app's own. An app can also publish values that others name | Not found | Not shown. A dialog of the final values exists | Not found | A section of their own, with an "Inherited" mark |
| ZaneOps | On the environment | By itself: "inherited by all the services in this environment" | "If a service has the same variable, that will take precedence" | Everyone | Not found | Not found |
| Peon | Three scopes, workspace, project, server, on a page that is "not in the main sidebar; use command palette or direct URL" | By itself | Not found | Not shown | "will no longer receive it on the next deploy" | Not found |
| devpush | On the project: "for all environments or a specific one" | By itself | "An environment-specific value overrides the shared value with the same name." | Everyone | "Later edits affect new deployments, not queued work." | Not found |
| Dokku, Kamal | A global level under the app's own (Dokku); one file of secrets for every destination (Kamal) | By itself | "app-specific variables will take precedence over global variables" | | At once, unless `--no-restart` (Dokku) | |
| flynn, deis, seelf | For one app only | | | | A change makes a new release and restarts at once (flynn, deis) | |
| Stormkit, CapRover and the rest | None | | | | | |
| Stackstead today | **Built**: on the environment. "Every service in x sees these, unless it sets the same name itself." Designed: "A shared variable can be limited to the services that need it." | By itself | The service wins, and its own page shows where each value comes from | Not shown on the shared list | **Built**: "Changes are staged until the next deploy from the dashboard." | Shown only as set; a reveal by an owner or admin is recorded |

### Environments, and moving a version between them

| Product | What an environment is | Making and copying one | Production | Moving a version on | Deleting one |
|---|---|---|---|---|---|
| Dokploy | A named set of services in a project, picked from a selector | Create with a name. **Duplicating copies its variables and nothing else.** Services are copied apart: tick them, "Duplicate Services", into a new project or another environment | Said only as an error after you try: it cannot be made by that name, renamed or deleted | None | Refused while it has services: "This environment have active services, please delete them first." |
| Coolify | The same | **"Clone environment"**: "Copy every resource from x to a new project or environment.", onto a server you choose, and **"Clone volume data"**, which says its cost: "Running source resources are stopped while the data is copied and started again afterwards." | Not special | None | "Remove every resource before permanently deleting this environment." |
| ZaneOps | "Each environment provides a separate instance of each service." | "Clone environment ?": "Copy all the services, variables, and configuration from an existing environment.", with "Deploy Resources ?" | "This environment cannot be deleted or renamed" | None | "will also remove all its services and their deployments", with the name typed |
| temps | A name and a Git branch | Create. Copy: not found | "The production environment cannot be deleted." | **"Promote to..." on a deployment**: "Deploy the same image to another environment." | By hand |
| Stormkit | Per app, each tied to a branch | Create | "cannot be deleted or renamed" | Deploying and publishing are two steps | "will also remove all associated deployments" |
| devpush | A row with a branch pattern: "Deployments will be associated with the first environment with a matching branch pattern." | Create | Its name is fixed and it cannot be deleted | None | |
| HivePaaS | Per project, with a colour and a cap on how many | "Add environment" | Not found | None | "Delete environment" |
| seelf, windmill | Two fixed ones, production and staging (seelf). A dev workspace paired with prod (windmill) | | | "Promote a staging deployment to the production environment" by API (seelf). "Edits are made in the dev workspace and promoted to prod." (windmill) | |
| Peon, Zeabur, CapRover | None | | | | |
| Dokku, Kamal, capistrano | An app copied (`apps:clone`: "Custom domains are not applied to the new app."), or one config file for each place | | | | |
| Stackstead today | **Built**: one copy of the project on one server | **Built**: empty, or "A copy of x": "N services with their settings and variables, staged. Secrets are not copied, and databases start new and empty." "Nothing runs until its first deploy." An environment follows a branch | Not special | **Built**: "Promote x to another environment", in the Deploy dialog. Designed: "It never rebuilds." | A project with services cannot be deleted |

### A preview for each pull request

| Product | What starts one, and who may | What it gets | Its address, and who can open it | How long it lives | What the pull request is told | Where previews are listed | Trouble |
|---|---|---|---|---|---|---|---|
| Dokploy | A switch on one application. Every pull request, or only those with a label. **"Require Collaborator Permissions"** (Admin, Maintain, Write) | The application alone, with variables, build arguments and build secrets of its own. No database | A wildcard domain. No password | Until the pull request closes. "Preview Limit", 3 unless set | A comment | A tab on the application: the pull request, its address, rebuild, delete | **Over the limit it is skipped, and only the server's own log says so** |
| Coolify | A switch on one application. "Load pull requests" and "Deploy preview" by hand, or by itself. "Manual preview" from an image tag | The application alone; volumes of its own; variables marked for previews | A "Preview URL template" from the pull request number. "always excluded from search indexing" | Until the pull request closes | A comment kept up to date: "is queued", "is in progress", "is ready", "failed", with links to logs | A list on the application, with status, links, logs, stop, delete | **The most honest words on forks**: "the code of a fork PR can read all environment variables of its preview." "This is not full isolation: the preview runs on the same server as production ... Give previews their own values, and do not use production secrets in them." |
| ZaneOps | A tick on a service; or the API. **A fork's pull request is held**: a page "Preview Deployment Blocked" with "Approve Deployment" and "Decline Deployment" | **A whole environment, from a "preview template"**: a base environment, "All services & stacks" or "Only selected resources", default variables | "Root domain". "Enable Authentication" with a name and a password | "Auto teardown ?" when the pull request is deleted; "Time to live"; "Max previews" | One comment with a table. For a fork: "A member of the ZaneOps instance needs to [review and approve this deployment] before it can run." | Among the environments, with a "Preview" mark, the pull request's title and author | **At the limit it is skipped and nothing is said** |
| temps | A push to any branch that matches no environment | A whole environment. Variables opt in one by one: "Include in preview environments". "Each preview environment gets its own isolated database within the shared service." | From the project and the branch | **"Sleep when idle"**: "Stop a preview's containers after the idle timeout and start them again on the next request." Deleted by hand; "Data in linked services (database, cache) is not deleted" | Not found | The switcher groups "Environments" and "Previews" | "With previews off, pushes to other branches do not deploy." |
| Openship | Pull requests "targeting this environment's branch". "Fork pull requests and draft pull requests are excluded." | A whole environment. **"Production variables are not copied."** A set of preview variables | "Preview base domain". **A password every preview takes on "before publication"** | "Closing a pull request or disabling previews removes its environment and owned volumes." | "Update one PR comment with deployment status and preview links" | Rows under the setting | **Said plainly**: "Preview domain is not ready. Point *.x at the deployment server and retry."; "Preview cleanup is incomplete and will retry." |
| HivePaaS | **A comment on the pull request**, "/hivepaas deploy", with "/hivepaas cancel"; or a button | The app. **Secrets are withheld unless marked, and the form names them**: "The preview will not get these secrets." "Clone DB Apps", with a warning that a preview running migrations "against a shared database may break or crash the Main App." | "pr-" and the number | Not found. A cap, "Previews at a time" | It answers the comment | A tab on the app | The cap: "no preview can be opened" |
| Peon | A switch on a service, for pull requests to its branch. Drafts are skipped | The service alone, with a second set of variables "Used only by PR preview deploys." | Named by the commit, on the server's wildcard domain | Closed with the pull request, or when it turns into a draft | A comment that stays in one place, a check and a deployment record | A panel on the service | A note on wildcard DNS |
| Stormkit | Every deployment has an address | The production configuration (inferred) | A login wall for "Deployment previews only" | Unpublished builds are deleted after some days | A new comment each time | The deployments list | |
| devpush | None: a wildcard branch "updates one shared environment, not a separate app per branch." | | | | | | |
| Zeabur, CapRover, Dokku, Kamal, seelf and the rest | None | | | | | | |
| Stackstead today | **Not built; planned after version 1.** Designed rules: "address pattern, what to copy, sleep when idle, delete after close, password protect, max at once" | Demo v4: "Web services only" or "All services"; "Databases in previews start from a nightly anonymised copy of production." | One wildcard certificate; "optionally password-protected and marked noindex" | Demo v4: asleep after 30 minutes or 2 hours; deleted when the pull request closes, or 3 days after | Planned | The redesign's project page shows one row, pr-142 | |

### Settings, access, copying and deleting a project

| Product | What a project's settings hold | Renaming | Access to one project | Copying, moving, taking out | Deleting | The project page beyond its services |
|---|---|---|---|---|---|---|
| Dokploy | Name, description, tags | Free | Per person, by ticking projects and services (studied later with people) | Duplicate services into a new project | **Refused while it has services**: "You have active services, please delete them first" | The list |
| Coolify | "Icon, name, and description shown across the dashboard." | Free | By team | Clone an environment into a new project | "Empty the project before permanently deleting it."; then the name typed | The list |
| Zeabur | Name, description, icon; memory and CPU for builds; whether projects can reach each other | **Said**: "Shown in place of x. The namespace's own name can't change." | Developer or Viewer in chosen projects. Without it: "You don't have access to x" and who can give it. **Saving says the loss**: "x loses access to y now." | "New project from backup" | The name typed; **"You see what goes and what stays before you confirm."**; "Restore deleted project" from a backup | "Map" or "List", activity, events, "N/M healthy"; "Pause all services"; "Restart all services", "a few at a time" |
| Openship | The name, "Pause project", an internal name | **Said**: "Changes the display name. Nothing is redeployed." Its address, container names and volumes "don't change" | A "Restricted" person: "pick exactly which resources to unlock." | **Move to another server, with its cost said**: "Stateful services are down for the whole transfer."; "DNS still points at the old server". Duplicate: "The copy starts with no domains". Export "as plain JSON" | It scans first; "Also wipe service data (N volumes)", or they "stay on disk"; the name typed; "Remove from Openship only" | Not read |
| HivePaaS | Name, owner, environments, notes, a photo, and about thirty more sections | Not found | **On the project, for each environment and each module**, with Read, Write, Execute, Delete | Export and import of settings | The name typed; volumes "are kept unless you tick this"; **disable is offered first**: "you can restore it at any time." | A record of changes, tasks |
| temps | Name, repository, routes, its services | "Renaming changes this project's address; its services keep their own names and URLs." | Per service, by team | Move a service in or out, with what it stops receiving | Only the grouping goes: "no service is redeployed or deleted." | Three tabs |
| ZaneOps | Slug and description | Changes the slug | On the person | Clone an environment | The slug typed; "will also delete all its services" | Deploy or stop every service of an environment |
| Peon | Name and description | Free | **A Members tab on the project**: ADMIN or MEMBER; a MEMBER is "Read-only (env values masked; no deploy/terminal/secret reveal)" | None | Refused while it has services: "Delete or move these services before you can delete the project:" | Services, Members, Settings |
| devpush | A picture, a default server "with optional per-environment overrides": "Changing this assignment does not move containers or data." | | By team | None | It lists what goes. **"Persistent volumes are retained for 7 days."** If unticked, deployments "may keep running ... but devpush will stop managing them." | |
| Stormkit | The display name, which is its address prefix | The old name "will be available for others to use." | By team | "Move this application to a different team." | "there is no going back from here." | |
| CapRover, Dokku, Kamal, seelf | A project can sit inside another (CapRover). An app is the unit (Dokku, Kamal) | `apps:rename` (Dokku) | Per app (deis) | `apps:clone` (Dokku) | Refused if not empty (CapRover). The name asked for; "linked services will retain their data" (Dokku). seelf lists what goes, and alone has words for a server that is gone: "resources will not be cleaned up." | |
| Stackstead today | **Built**: the name. Demo v4: "Project settings" with "Members with access", and a default backup policy for new services | Built: free | Designed: "Members can be scoped per project."; a Developer works "in assigned projects"; a Viewer is "read only, aimed at clients" | Built: copy an environment | **Built**: "A project that still has services cannot be deleted: delete them first. Activity keeps the record." | Drawn in the redesign: needs attention, services, how they connect, activity, domains, a few shared variables, storage, one preview |

What this shows:

- **A shared value arrives in one of two ways.** By itself, with the service's own value winning (temps, Openship, ZaneOps, HivePaaS, Peon, devpush, Dokku, and Stackstead as built), or only when the service names it (Dokploy, Coolify, Zeabur's groups). The second is safer and more work; the first is what people expect.
- **Almost nobody shows who is touched by a change.** Zeabur has "Used by", Coolify has "Most used" and "Not used". Where values arrive by themselves, no reference shows on the shared list which services override one. And only Openship puts the next step beside the save: restart, no rebuild.
- **Nobody says what a preview gets of a shared value** except temps ("Include in previews") and HivePaaS, which names the secrets a preview will not get.
- **An environment is copied in three depths.** Variables only (Dokploy), services and settings (ZaneOps, Stackstead), or data too with its downtime said (Coolify). Only Stackstead says afterwards what the copy made and what it left out.
- **Moving the same build on to the next environment is rare**: temps and seelf have it, and Stackstead has it built. Nobody shows what differs between the two environments first, and nobody asks again before production.
- **A preview is either one more deployment of one app, or a whole environment.** As one app (Dokploy, Coolify, Peon, HivePaaS) it shares production's database unless you change that by hand, and only HivePaaS warns what a migration can then do. As an environment (ZaneOps, temps, Openship) it has its own.
- **Forks are the security question, and three references answer it**: Coolify in words, Openship by leaving forks out, ZaneOps by holding a fork's pull request until a member approves.
- **A preview that cannot be made is silent** in Dokploy and ZaneOps. Openship alone says why. Nobody says what a preview costs in memory, or checks for room first. Only temps lets one sleep.
- **Deleting a project is refused while it has services** (Dokploy, Coolify, Peon, CapRover, Stackstead), or it takes everything with a typed name. Zeabur lists what goes and what stays; devpush keeps volumes for 7 days; HivePaaS offers switching it off first. Nobody keeps the whole project for a while.
- **Renaming is the quiet risk.** Zeabur and Openship say it changes nothing but the label. In temps and Stormkit it changes addresses.

What each reference adds to the proposal:

- **temps:** the sentence that states who wins and when a change arrives, where you set the value; "Overridden by this service's own x"; "Include in previews" for each value; a preview that sleeps and wakes on the next visit; "Promote to..." on a deployment; previews grouped apart in the switcher.
- **Openship:** the next step beside the save, restart without a rebuild; production values never copied into a preview; one password every preview takes before it is public; what closing removes, said; trouble in plain words; renaming that says what does not change; a copy that "starts with no domains".
- **ZaneOps:** a fork's pull request held for a member's approval, with the comment that says so; the preview's rules in one place for the project (which services, which base, how many, how long, a password); the pull request's title and author on the row.
- **HivePaaS:** naming the secrets a preview will not get; the warning about migrations against a shared database; starting and cancelling a preview from a comment; access per project and environment; switching a project off before deleting it.
- **Coolify:** the honest account of what a fork's code can read; shared values that are used nowhere; a reference to a value that does not exist; copying data with its downtime said; the comment kept up to date with links to logs.
- **Zeabur:** "Used by"; saying who loses access as you save; what goes and what stays before a delete; "restart all, a few at a time".
- **Dokploy:** who may start a preview by their role on the repository; previews only for a label. And two lessons: a limit that skips in silence, and a duplicate that copies less than its name says.
- **Peon:** a read-only role on one project with values masked; a preview closed when its pull request turns into a draft; a check and a deployment record beside the comment.
- **devpush:** volumes kept 7 days after a delete; saying that changing a default server "does not move containers or data".
- **Dokku:** a copy that keeps variables and drops domains, said. **seelf:** words for a project whose server is gone. **Stormkit and windmill:** deploying and publishing as two steps.
- **Left out on purpose:** values that must be named by a reference syntax before a service gets them; scopes for a team and for a server (the design has three layers, and a fourth for the workspace can wait for the settings piece); a preview named by commit; moving a project to another server or exporting it as a file (a server's own piece and the imports will cover moving); projects inside projects; a colour for each environment; thirty settings sections on a project.

Five things in the proposal add to the design, so they are the owner's call: a pull request from a fork waits for a member's approval, and production's secrets never reach a preview; a preview's database starts new and empty, in place of demo v4's "anonymised copy of production"; what differs is shown before a version is promoted, and promoting into production asks again; the pull request is told when a preview cannot be made, with the reason; and deleting a project takes its services with it, kept 7 days and brought back whole.

The owner agreed ("Yes, draw them", then "approved" under the five, 2026-11-11). So these are now part of the design: a pull request from a fork gets a preview only after an owner or admin allows it, and production's secret values never reach a preview; a preview's database starts new and empty, in place of demo v4's "anonymised copy of production"; what differs between two environments is shown before a version is promoted, and promoting into production asks again; the pull request is told why when a preview cannot be made; and deleting a project takes its services with it, kept 7 days and brought back whole. Seven pages are drawn in `v3/`. In the sidebar a project now lists Services, Environments, Shared variables, Preview environments, Backups and Settings, and every one has a page.

- `v3/project-variables.html`: the 6 values shared in production, one row each: its value, which apps it goes to, which app sets its own instead and to what, and what a preview gets of it (the same, a value of its own, a new one made for each preview, or nothing). Above the list, two things worth a look: an app that sets the same value itself, and a value given to an app that does not ask for it. Under it, which value an app gets, in three steps, and what changed lately with "Undo". `?change=on` shows a change that is saved and not live: the services it reaches by name, what they keep until then, and "Deploy those 2".
- `v3/project-environments.html`: the project's environments in one list: what each follows, where it runs, which version of each service runs there, when it last deployed and what it uses. Previews are grouped apart. Adding one, as a copy or empty, with what a copy leaves out and where it would fit. And what "guarded" means for production.
- `v3/environment-flows.html`: a flow sheet on Corner Bakery. Adding staging as a copy, with what is copied and the three things that are not (secret values, data, addresses); what the copy made and what it waits for, with Deploy held until the secrets are set; promoting, with the two environments side by side and a missing value that stops it; and the last step into production, which says what visitors notice, what the database goes through and how to go back.
- `v3/project-previews.html`: a pull request from a fork that waits for approval, with what allowing it would run; the previews that exist, with the pull request's title, author, state, address, commit, age and memory; the rules as seven sentences, each with "Change"; the room on the server; and the comment Stackstead keeps on the pull request, as it reads there.
- `v3/project-backups.html`: this project's rows from Backups, with how often, the last good copy, kept off its server and the last restore test, previews apart; what a new service here starts with; and what the project's backups take.
- `v3/project-settings.html`: the name and what a new name changes; who has access, with what each can do here and what a viewer would see; what a new service starts with; switching the project off; deleting it, with what stops, what is kept 7 days, what the backups do, what is yours to undo elsewhere, and what stays for good; and what the project uses.
- `v3/project-states.html`: twenty-nine cases in three columns: a shared value (changed and not live, one app will not get it, removing it would leave an app without, set the same on the app, asked for and set nowhere, a secret in plain text, a secret a preview needs, a viewer, undone), an environment and promoting (made and not running, no room for a copy, asleep, a missing value, going backwards, nothing to promote, an image that has to travel, production cannot be deleted by itself, a deleted project, a server that does not answer), and a preview with its pull request (the three comments for waiting, no room and a failed build; a draft; no address; asleep; at its cap; quiet for 14 days; gone; could not be removed).

Two things on earlier pages were corrected while drawing. The database pages named the backup storage as Hetzner; the sample's storage is Backblaze B2 and Cloudflare R2, and they now say "2 places". And booking-api's own variables page now lists APP_ENV among the shared values it replaces, so it agrees with the project's list.

Drawn but not built yet:

- Built: environments, empty or as a copy that says what it made; an environment that follows a branch; shared variables for an environment, staged until a deploy, with a recorded reveal; promoting from the Deploy dialog; renaming a project; deleting an empty one.
- Shared variables: which apps a value goes to, as a column, and limiting a value to some apps; "sets its own instead"; what a preview gets of each value; the two advisories; naming the services a change reaches and deploying exactly those; "Undo" from the list.
- Environments: the list with versions, last deploy and memory; previews grouped apart; where a copy would fit; a guarded environment; sleep when unused; the list of what a copy leaves out before it is made, and Deploy held until its secrets are set.
- Promoting: the two environments side by side; the check for a value set in one and not the other; the second step into production; doing it at a chosen time.
- Previews: all of it. They are planned for after version 1.
- A project's Backups page; defaults for new services; a restore test on a schedule set for the project.
- Settings: a mark or picture; what a new name changes, said; access to one project and what a viewer sees; switching a project off; deleting a project with its services, kept 7 days; what the project uses.

## What the references do inside a server, and for the control server

Compared on 2026-11-11, before anything was proposed or drawn. The list of servers, one server's overview, adding and removing one were studied and drawn earlier. This is the rest of a server's pages: what runs on it, Docker's own things, the disk and cleaning up, updates and reboots, builds, the server's terminal, the proxy and its certificates, security, its settings, and the machine the panel itself runs on. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit; CapRover's server; Dokku and Kamal; and a pass over seelf, Reguant, RootPanel, shokku, peas, piku, flynn, deis, rack, capistrano and windmill. I checked ninety-eight of the studies' quoted lines in the code and all were there. Stackstead's design, its built server screens and demo v4's server tabs were read again.

### What runs on a server, Docker's own things, the disk and cleaning up

| Product | What runs there | Images, volumes, networks | What uses the disk | Cleaning up | What a clean-up says, and what it may delete |
|---|---|---|---|---|---|
| Dokploy | "Docker Containers": "See all the containers of your dokploy server", its own and others alike, with logs, config, a terminal and "Remove Container" | Lists of images (delete, "Image is in use", "Force delete"), volumes ("Browse volume files", delete) and networks; "Build Cache" with "Prune build cache" | Not shown | A menu of buttons: "Clean unused images", **"Clean unused volumes"**, "Clean stopped containers", "Clean Docker Builder & System", "Clean all". A switch "Daily Docker Cleanup" | The buttons say nothing. The daily switch admits one harm: "This may remove images built for Compose services that run on-demand (backup runners, cron jobs, one-off tasks)." |
| Coolify | **Two lists**: what Coolify manages, and "other Docker containers running on this server", with start and stop. "All detected Docker containers are managed by Coolify." | Images with size, created and **"Used by"**: "Images that no container uses can be deleted here.", the image typed to confirm | A disk check on a schedule with a "Notification threshold" | **A schedule, or only past a "Disk threshold"**; "Recent executions" with status, duration and output; it notices itself: "Docker cleanup may be stalled" | **"These options can remove recoverable data"**: "Unused volumes may contain data from stopped containers, while removing retained images disables rollback to older application versions." |
| temps | A node's "Containers" tab: container, status, service, environment, image. No use, no actions | None | **A card, "Docker disk usage", in four slices** (images, containers, volumes, build cache) with "x reclaimable". For the panel's own machine only, and with no button | Nightly and fixed: dangling images older than a week. Never volumes | Nothing to say: nothing to choose |
| Openship | "Native workloads", **labelled by who owns each**: "Manual workload", "Openship application", "Platform or externally managed process". "Direct actions are available only for manual processes created here." | None | Not shown. An error names the cause: "The operation ran out of disk space or inodes." | Build cache "automatically limited to 5 GB per server"; a clear button; a Jobs page of "Built-in maintenance and custom commands" with run now and disable | "Other projects may rebuild dependencies on their next deployment."; afterwards, "Reclaimed x of build cache". Pinned versions are "exempt from retention prune" |
| ZaneOps | None | Registries with their images | Not shown | "Docker System Prune CRON schedule", every 4 hours, with "Resources to prune" | **One line for each kind**, and for volumes: "This can delete data. Only volumes not attached to any ZaneOps service are deleted." |
| Peon | None | None | The root disk's percentage | A schedule, a threshold ("cleanup only runs if disk usage meets the threshold below"), or by hand | **The confirm says what the saved settings mean now**: "Unused volumes are kept (toggle is off in saved settings)." Volumes: "Data from stopped containers can be lost." Its manual admits: "the old image may have been pruned" |
| HivePaaS | A node's Docker version and availability | Volumes and networks for the cluster, without sizes | Not shown | Toggles on a schedule: "Prune Images", "Prune Volumes", "Prune Networks", "Prune Containers", "Prune Build Cache" | No warning seen beside volumes |
| Zeabur | Use split into "Projects", "Other namespaces", "Kubernetes system" | None | A full disk as a state: "From 90% the kubelet stops replicas to free space." | Advice only | |
| CapRover, Dokku, Kamal | Commands | | | Unused images by app version, "excluding most recent ones" (CapRover). With each deploy: dead containers and dangling images (Dokku). **Only its own label**, "except the last n (default 5)" (Kamal) | |
| devpush, Stormkit and the rest | None | | | A number of days for old build artifacts (Stormkit) | |
| Stackstead today | **Not built.** Designed: a Services tab and a Docker tab (containers, images, volumes, build cache). Demo v4: each service's share of the server's memory | Demo v4: "23, 9 unused (3.4 GB)" | **Built**: the disk chart says what fills a disk and that "A full disk stops deploys and can crash databases." Designed: a "disk breakdown". The redesign's server page already names build cache 11.2 GB, dangling images 3.4 GB, old logs 1.1 GB | Designed and in demo v4: unused images keeping "the 5 most recent per service for rollback", build cache and logs older than a time, daily or "When disk is over 80%"; a clean-up that waits for approval. **Built**: clear the build cache | Built, for the build cache: "The next builds on this server start from nothing and take longer. Builds running now finish first." |

### Updates, reboots, pausing a server, builds, and the server's own terminal

| Product | Operating system updates | Reboot | Pausing or emptying a server | The agent's own version | Builds on the server | A terminal on the server |
|---|---|---|---|---|---|---|
| Dokploy | A list: "Operating system security patches available for this server.", Debian and Ubuntu only. It does not install them | **"Reboot required"**: "Updates to x take effect after a reboot." No button | None | No agent: it reaches servers over SSH | "Builds concurrency"; a build server role | Yes, for the panel's machine and for servers |
| Coolify | **"Server patching"**: a check on a schedule that tells the team; "Automatic security updates" with what turning it on means: "Updates run without you. Your resources can stop for a short time during an update."; a "Maintenance window" in the server's time zone | "Reboot server?" with the server's name typed. "Updates that need a reboot are installed, but the server is not rebooted." | None | Its metrics agent has a page of its own | "Concurrent builds", "Deployment timeout", "Queue limit": past it, "new requests are rejected" | Yes. **One switch turns it off for the server and its containers**, "for every user, including administrators and the team owner" |
| Openship | **Review, then apply**: a table Package, Installed, Planned version; "This installs the listed packages and may restart services ... Already running services may still need an operator restart." Ubuntu only | "Schedule reboot": **"This reboots the server in one minute and interrupts all its workloads. Openship will verify the running kernel when the host reconnects."**; then "awaiting kernel verification" | None | Its own parts: "Update all (n)" | A cap on the build cache | Yes, with a limit on sessions |
| Zeabur | None from the panel | None | **"Stop scheduling"**: "New replicas will not be placed on x. The ones running there keep running." Emptying is a command to copy, with "Moving replicas off, n left" and "1 replica stays: its data is only on this node" | "outside the supported version skew" | Memory and CPU for one build, per project | **The most careful**: "This is full root on x's host ... What you do there bypasses Zeabur and Kubernetes permissions, and nothing undoes it."; it ends by itself; "The node records an event with who opened it and when." |
| temps | None | None | **Drain**: it stops new work there and moves what runs to other nodes. Undo: what moved "will not be moved back automatically" | "Older agents apply custom limits only after an upgrade." | For each worker: "Concurrent builds", "Queue wait", "Build timeout"; a cache size where the least used "that no build is using is removed until the cache fits" | None |
| devpush | None | None | By command: drain and resume. "Disabling a server rejects agent authentication but leaves application containers running." | **The best contract**, by command: it "waits for active work to finish", "Drain timeout postpones the update; failed startup restores the previous binary. Application containers keep running." | | None |
| HivePaaS, CapRover | None | None | Availability: active, pause, drain | | A call that clears the build cache | None |
| ZaneOps, Peon | None | None | None | | Limits on the build cache (ZaneOps); "Concurrent builds", "Deployment queue limit" (Peon) | Yes: over SSH with a saved key (ZaneOps); for admins (Peon) |
| Dokku, Kamal, windmill | "We recommend setting unattended upgrades for your operating system." (Dokku) | | | windmill, two levels for workers that are behind: critical, and "Further server upgrades may push these workers into a critical state." | | A command on the host that is recorded (Kamal) |
| Stackstead today | Designed: "nightly unattended security updates". Demo v4: "System updates"; "Security updates install automatically every night. Updates that need a reboot wait for the maintenance window." | Designed: "reboots only in a maintenance window". Demo v4: "Pending reboot", "Reboot now", "Notify before" | Not designed. Removing a server asks you to move its services first (drawn) | **Built**: helper updates "in stages: one server first, then up to a quarter at a time", pause and resume, "A helper that fails to start goes back to the version it had." Only instance admins see it, for all servers at once | **Built**: CPUs, memory and builds at once for each server, the build cache's size and a clear button | Designed: owners only, through the helper with no SSH port, a danger list "stopped before running", every command recorded, off for a server |

### The proxy, its certificates, and the server's security

| Product | The proxy as a thing | Its settings | Certificates | Open ports and the firewall | Logins to the server | How the panel reaches the server |
|---|---|---|---|---|---|---|
| Dokploy | Reload, "View Logs", update to "the version recommended by this Dokploy release". It says when it is down: "Traefik keeps restarting, so your applications are unreachable." | **A file editor for the proxy's own files**: "Adding invalid configuration to existing files, can break your Traefik instance". Environment, extra ports. Each change "may cause downtime in your applications" | Files you paste: "Using invalid certificates can break your Traefik instance" | **"Exposed Ports"**: "Ports listening on a public interface of this server.", the firewall's default, and an honest note: "Ports published by Docker bypass UFW rules: blocking them in UFW does not make them private." | **The fullest**: password login and root login as switches ("Dokploy connects as root, so root login can't be fully disabled."); Fail2ban with its numbers; banned addresses (it will not ban itself); "Active sessions", "Failed logins", "Attacking IPs", "Disconnect & ban" | SSH as root, with a key it holds |
| Coolify | Choose Traefik, Caddy or none. "Your configuration changed, please restart the proxy." against "Saved and running configuration are synchronized." Logs. A version that is not pinned is flagged | An editor for its compose file; "Dynamic configurations"; **"Unknown requests"**: a 503, a redirect, or a "Custom error page (HTML)" | **Every certificate in the proxy's store**, with a "Not used" mark: "Traefik renews the certificate until you delete it."; deleting "does not revoke" it; a copy of the store is kept before each change | None | "Cloudflare Tunnel": "Proxy SSH traffic through Cloudflare so the server SSH port can remain closed." | SSH with a key; a server can be moved to another Coolify |
| Openship | A component: update, restart, remove ("Certificates and vhosts are left on the host.") | Rate limiting, "Loaded from the live OpenResty config." | As problems, with the cause named: "Port 80 for x isn't reachable from the internet"; "another web server is still serving :80"; "Renewing re-runs issuance." | **Checked from outside**: "Scan every port listening on this machine and flag the ones bound to a public interface"; "Reachable" or "Firewalled", "confirmed by dialing the port from off-box"; "Sensitive service reachable from the internet". Firewall rules to copy to your provider | None | SSH: "Pasted keys are encrypted at rest and never leave the server."; "SSH credentials rejected" |
| temps | Built into the panel; logs | **Many**: timeouts, "Max concurrent connections" (past it "an immediate 503 instead of queuing"), rate limits, allowed and blocked addresses, header presets. Other ports "only when port 80 or 443 is taken on this machine" | **Every issuing attempt is recorded**, with "Backoff until" and the chain of errors; "Renew before expiry (days)"; "Failed renewal attempts still raise failure alerts." | Blocklists for requests, not the host's firewall | None | A token and a certificate authority: "Rotate and disconnect workers", with who stops working. Routes are kept "for up to five minutes without the control plane" |
| HivePaaS | Restart, "only ... when really necessary" | Log level, access log, HTTP/3, ports, arguments. **Confirm or revert**: "The change has been applied and will be reverted unless it is confirmed."; "Losing the tab does not lose the change." Trusted proxies, with what it measures "from this browser's request" | Upload or issue, renew by itself, a date to be told from | None | None | A cluster join |
| Peon | "Traffic gateway", On or Off, **one line for each button**: reload "(a brief blip is possible)", turn off "(apps keep running locally)" | Its kind, guarded: "Turn it off first, then change gateway type." | None | None | None | SSH with a chosen key |
| Zeabur | A step in the trace of one domain | None | Who signs, your own, and failures in plain words: "cert-manager retries on its own."; "Let's Encrypt has a limit on new certificates for this domain and turned this one down for now." | Names only | None | None needed |
| devpush | "Reserve ports 80/443 for Traefik." | None | None | None | None | An agent. Rotating its credential "drains current work, replaces the credential and restarts the agent." |
| Dokku, Kamal, CapRover | Start, stop, reload, logs, **show and check the config before using it** (Dokku). Reboot: "This will cause a brief outage on each host. Are you sure?", or one host at a time (Kamal) | A site for unknown hosts; timeouts; upload size (Dokku). The nginx config written by API (CapRover) | A report with the expiry (Dokku) | The installer tests a port (CapRover) | | SSH |
| ZaneOps, Stormkit and the rest | The generated Caddyfile of one change (ZaneOps) | | | | | "reconfigure" a target that was messed up (seelf) |
| Stackstead today | Designed: Caddy on each app server, set up by the helper. Demo v4: each address with its target and days left, "View config" marked "Do not edit; changes are overwritten", and "Edit overrides" | Not designed beyond that | Designed: automatic, one wildcard for temporary and preview addresses. Built: five HTTPS states with the reason, on a domain | Designed: "firewall management (default allow 22 from listed IPs, 80 and 443)". Demo v4: a table of rules, each with why, and "Everything else is closed." | Designed: "SSH hardening toggles, brute-force blocking". Demo v4: "Password logins", "Block repeated failed logins", "Authorised keys" | **No SSH at all**: the helper "connects out", with "a per-helper certificate issued at join, rotatable", and it "works when the control server is unreachable" |

### The machine the panel runs on, and updating the panel

| Product | How its own machine is shown | Updating from the dashboard | What it says will happen | A backup first, and a way back | What happens to apps meanwhile |
|---|---|---|---|---|---|
| Dokploy | "Web Server" in settings: reload, clean, its address, a terminal. A switch so apps cannot run on it | "Check for new releases and update Dokploy."; "Automatically check for new updates" | "You will not be able to use the panel during the update process." Before it: "Checking PostgreSQL and Traefik...", and "Some services are not healthy. You can still proceed with the update." | None on the screen | Not said |
| Coolify | "localhost" among the servers | A channel; "Automatic updates" on a schedule | "Nightly builds can break this instance ... Back up first" | Its own backup under settings | Not said |
| temps | A "Server" page of charts | **One click**: it downloads, checks and replaces. "Allow updates from the console", a switch; "Every attempt is audited." | **The clearest**: the server, "including proxied traffic to your deployed apps", is "unavailable for a few seconds while it restarts"; the console losing contact "is expected", and the dialog "reports the result as soon as it is back" | "The previous binary is kept alongside the new one so you can roll back by hand." | Said, as above |
| Openship | A row marked "This Server". Removing it: "Openship itself runs on this server and is not removed." When it cannot reach its own host, **what still works and what is blocked**, with the command that fixes it | "Update now", with "What's new in x" | That it will restart | **"Move to another server"**: "Your current data is replaced after a recovery snapshot is saved." | "Ordinary deploys to this box still work" |
| Zeabur | Not a server | **Told, not done**: "x has known security problems", "Fixed in x.", "It no longer gets security fixes.", then how to upgrade for the way it was installed | | | |
| ZaneOps | Not shown | A notice with the release notes in place, then one click | "ZaneOps is updating in the background"; "The update is taking longer than expected." | None | Not said |
| HivePaaS | "The apps HivePaaS runs itself", with "Changing their settings directly can break HivePaaS." A restart | Not found | | | |
| devpush, CapRover, flynn | | By hand, "Back up both databases and uploads" first (devpush). Refused with a reason when Docker is too old (CapRover) | | A cluster backup by command (flynn) | "Application containers on agent servers keep running" (devpush) |
| Stackstead today | Designed: a "Control-server card" above the servers, "Separate (recommended)" or "All-in-one". The redesign names control-01 in the menu's foot and gives it a row in Backups | Not designed in detail; it belongs to instance admins, under "Platform: Control server, Updates, Security, Retention" | | Designed: it "backs itself up hourly", and "A documented 'rebuild control server from backup' path must exist." | **Designed**: "Apps keep running while the control server is down, because helpers keep the last desired state." The lifeline, already agreed, tells you when it is silent |

What this shows:

- **Nobody shows a clean-up before it runs.** temps shows what could be freed and has no button; Openship says what was freed afterwards; Peon and ZaneOps say in words what each kind means. The redesign's server page already names the three things a clean-up would free on edge-01, and holds it for approval.
- **Volumes are where clean-ups hurt.** Dokploy has a bare "Clean unused volumes" button and HivePaaS a bare toggle. The careful ones leave volumes out (temps, Kamal, Dokku, CapRover) or say "this can delete data" (ZaneOps, Peon, Coolify). Kamal and ZaneOps touch only what they made themselves.
- **What runs on a server is thin everywhere.** Coolify alone separates what it manages from what it does not; Openship labels each process by its owner. No reference shows each container's use on the server's page.
- **Operating system updates from the panel exist in two places**: Coolify (a schedule, automatic security updates, a window) and Openship (review, then apply). A reboot that says what it interrupts and checks afterwards is Openship's alone. Nobody has words for a server that did not come back.
- **Pausing a server is a Kubernetes and cluster idea** (Zeabur, temps, HivePaaS) that the single-server panels lack. Stackstead has "move its services first" when removing a server, and nothing for "no new deploys here for now".
- **Security of the server itself is Dokploy's ground**: ports, SSH, Fail2ban, sessions. Openship adds the one thing Dokploy lacks, checking ports from outside. Everybody who manages SSH has to keep a door open for themselves. Stackstead's helper connects out, so nothing has to stay open for it.
- **Changing the proxy or the firewall can lock everyone out, and one reference handles that**: HivePaaS applies the change and takes it back unless you confirm, with the countdown kept on the server.
- **A hand editor for the proxy exists in Dokploy, Coolify and CapRover**, always with a warning that it can break every site. temps and HivePaaS offer settings in its place. Dokku checks a config before using it.
- **Certificates for one server as a list exist once** (Coolify, with "Not used"). The best failure words are Openship's and Zeabur's, and the best record of attempts is temps'.
- **Updating the panel is one click in four references, and only temps says what stops while it happens.** Nobody takes a backup inside the update, and nobody goes back by itself when an update fails.
- **Nobody says, on the page of the panel's own machine, what keeps working while it is down.** Openship comes closest. Stackstead's design has the answer and no screen says it yet.

What each reference adds to the proposal:

- **Coolify:** managed and unmanaged containers as two lists; images with "Used by"; a clean-up by schedule or past a disk threshold, with its past runs and noticing when it stalls; the warning that old images are what going back needs; automatic security updates with what turning them on means; one switch that turns the terminal off for a server; every certificate with "Not used"; a page for unknown addresses.
- **Dokploy:** open ports with the note that a port published by Docker goes around the firewall; logins, sessions and blocked addresses; "Reboot required" with what asks for it; saying the proxy is down and that apps are unreachable. And three lessons: clean-up buttons without words, a volume clean-up beside the others, and a file editor that can break every site.
- **Openship:** review, then apply, for updates; a reboot that says what it interrupts and checks the server afterwards; ports checked from outside; processes labelled by owner with actions only on your own; the panel's machine saying what works and what is blocked; a certificate failure with its cause named.
- **temps:** the disk in slices with what can be freed; a build cache that drops the least used; undoing a drain honestly; every certificate attempt with when it will try again; the update dialog that says what stops, that losing contact is expected, and reports when it is back; "allow updates from the console" as a switch.
- **HivePaaS:** confirm or revert for a change that can cut you off; a side effect said beside a setting; trusted proxies checked against what the panel really sees.
- **Zeabur:** "no new work here" with what keeps running; what stays behind and why; the terminal's warning, its time limit and its record; an update marked as a security fix, with which version fixes it.
- **Peon:** a confirm that says what the saved settings mean now; one line under each proxy button saying its effect.
- **ZaneOps and Kamal:** clean up only what the panel made; keep the last few.
- **devpush:** an agent update that waits for running work, puts itself off, and goes back when it fails to start (Stackstead's helper already does the last); rotating the agent's credential after draining; saying what a changed address does not change.
- **windmill:** two levels for an agent that is behind. **Dokku:** check a config before it is used; a site for unknown hosts. **seelf:** set a server up again with one button.
- **Left out on purpose:** a file editor for the proxy; choosing between proxies; Docker Swarm, replicas of the proxy and node labels; a tunnel for SSH (there is no SSH to hide); a CA for database connections; sending logs elsewhere (later, with the platform's settings); moving a server to another installation; a GPU switch; nightly or pull-request builds of the panel; custom scripts on a schedule on the host (a service's scheduled jobs cover it).

Five things in the proposal add to the design, so they are the owner's call: a change to the firewall, to logins or to the proxy goes back by itself unless you confirm that things still work; open ports are checked from outside, by the control server, and not only read from the server; a clean-up touches only what Stackstead made and never a volume, and containers it did not start are shown, labelled and left alone; the proxy has a short list of settings and no file to edit by hand, in place of demo v4's "Edit overrides"; and a server can be told to take no new deploys for now, with a reason.

The owner agreed ("Yes, draw them", then "all 5", 2026-11-11). So these are now part of the design: a change to the firewall, to logging in or to who is in front of the proxy is tried for 2 minutes and goes back by itself unless it is confirmed, with the countdown kept on the server; open ports are tried from outside by the control server and not only read from the server; a clean-up touches only what Stackstead made and never a volume, and containers it did not start are shown, labelled and left alone; the proxy has a short list of settings and no file to edit by hand, in place of demo v4's "Edit overrides"; and a server can be told to take no new deploys, with a reason and an end. Ten pages are drawn in `v3/`. Every section in a server's sidebar now has a page, and control-01 has a page of its own.

- `v3/server-services.html`: the 6 services on edge-01, by environment, each with its memory against its limit, its share of the server, CPU, the disk it keeps and since when it runs. Then what else runs there: the helper, the proxy, and one container Stackstead did not start, labelled and left alone. And where the server's memory goes.
- `v3/server-docker.html`: the 7 volumes with what each belongs to, its size, when it was last written and whether it is backed up; 4 belong to nothing and none of those was made by Stackstead. Deleting one, in three steps: look inside, keep a copy if you want one, type its name. Images in three kinds: running, kept for going back, used by nothing. Docker itself.
- `v3/server-proxy.html`: a certificate that cannot be issued, with the reason and when it is tried again; where each of the 5 addresses goes, its certificate, when it ends and renews, and its requests; four settings for every address on the server, each with what changing it costs; the proxy's state checked from outside, with one line under each button saying its effect.
- `v3/server-security.html`: what can be reached, port by port: what listens, what the firewall lets in, the result from outside, and why. Logging in over SSH as three switches, the keys that may log in, and tries the firewall dropped. Updates of the system. `?change=on` shows a firewall change being tried, with the countdown and "It works, keep it".
- `v3/server-maintenance.html`: the disk as one bar and six rows, each saying whose it is and whether anything needs it; the clean-up that waits, item by item, with what it does not touch and what the disk looks like after; the rules, two of which are off and why that filled the disk; past clean-ups; what a reboot now would do; and "take no new deploys here".
- `v3/server-builds.html`: edge-01 does not build. The builds for its services on build-01, with how long each took and waited; where they are built, with the choice to build here when build-01 is away; the old build cache on edge-01; build-01's week.
- `v3/server-terminal.html`: a shell on the machine through the helper, for owners: the warning that it is the whole machine, the user it runs as, the time limit, a command stopped before it ran with the safe way offered, who may open it as two switches, the kinds of command that are stopped, and past sessions.
- `v3/server-settings.html`: name, what it is used for, temporary addresses, its clock, a note; its address as the control server sees it and what a new address changes; the helper's version, its certificate with "issue a new one", and setting the server up again; holding deploys and removing it.
- `v3/server-control.html`: control-01. What it is in one sentence; that rebuilding it from a backup has never been tried, with a rehearsal offered; what keeps going, what waits and what stops if it stops; what runs on it; who watches it; its own backup; and the versions of Stackstead and of each helper.
- `v3/server-states.html`: twenty-nine cases in three columns: what runs and the disk (full, cleaned up, a clean-up stopped half way, none for 3 days, an image going back needs, a volume in use, a foreign container using a quarter of the memory, sizes being measured, no new deploys), the proxy, certificates and getting in (the proxy down, port 80 taken, a config changed by hand, a certificate ending soon, one nothing uses, a change put back, a rule refused, a port open around the firewall, an SSH session, a check that could not be made), and updates, restarts, the helper and the control server (a restart needed, rebooting, not back, back and checked, an update that could not go in, a helper behind, too old, gone back by itself, control-01 was away, its own disk filling).

Facts added to the sample while drawing, so later pages agree: edge-01 built its own images until 28 October, the day a build and booking-api ran out of memory together and it was unreachable for 12 minutes; builds have run on build-01 since. Of edge-01's 129 GB used, 60 GB is not Stackstead's: 4 old volumes (34 GB) and other files (26 GB) left from Dokploy. The overview now says 13 containers, and the menu counts 6 services (3 in production, 3 in the preview).

Drawn but not built yet:

- Built: the server's overview and charts; rename and remove; build limits, the build cache's size and clearing it; helper updates in stages for instance admins, going back when one fails to start.
- Services and Docker: all of it. What each service uses of its server; other containers labelled by whose they are; volumes and images with owner, size and last use; deleting a volume in three steps with a one-off backup.
- Proxy and certificates: the page; certificates with their end, renewal and last attempt; the four settings; reload, restart and viewing the config; checking the proxy from outside.
- Security: ports read and tried from outside; the firewall; SSH switches and keys; system updates; trying a change and putting it back.
- Maintenance: the disk part by part; a clean-up that lists what it removes and waits for approval; the rules; past clean-ups; a reboot that says what it stops, waits for running work and reports when the server is not back; a maintenance window; holding deploys.
- Builds: choosing where a server's services are built from that server's page; building here when the build server is away.
- Terminal: all of it for a server.
- Settings: a note; the address as seen and what a change does; the helper's certificate and issuing a new one; setting a server up again.
- The control server: its page; the rehearsal of a rebuild; the list of what keeps going, waits and stops.

## What the references do for the rest of Backups: runs, policies, storage, restore tests and the recovery key

Compared on 2026-11-11, before anything was proposed or drawn. What is covered, restoring, and one service's backups were studied and drawn earlier. This is the rest of the Backups area: the list of runs, schedules and how long copies are kept, the storage they go to, proving that a backup restores, who holds the key, and getting everything back when the panel's own machine is lost. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit; CapRover's server; Dokku and Kamal; and a pass over seelf, Reguant, RootPanel, shokku, peas, piku, flynn, deis, rack, capistrano and windmill. I checked ninety of the studies' quoted lines in the code and all were there. Stackstead's design, demo v4's Backups page and the drawn Backups page were read again. Nothing of Backups is built yet.

### Runs and schedules

| Product | A list of runs | What a failed run says | A run that did not happen | By hand, and taking a copy out | How often | The time zone, and the next run | Shared, or set on each thing |
|---|---|---|---|---|---|---|---|
| Dokploy | **No runs, only files**: a tab of backup files across services, with filters by destination and service | A failed run leaves no row | Not shown | "Run Manual Backup" | "Schedule (Cron)" | Neither | On each database. No default for a new one |
| Coolify | For each schedule: the file, started and ended "in the server's time zone", its size, **a mark for each storage it was sent to** with that upload's message | The raw message | **"Missing backup alert after"** N days "without an execution" | "Back up now", which needs the database running. "Download backup" | "hourly, daily, weekly, monthly, yearly or a cron expression" | The server's. No next run | On each database |
| Zeabur | Three lists: the cluster, each database, each volume | **A cause in words, and what happens next**: "Velero couldn't reach the backup location. Check the bucket, endpoint and keys."; "Some objects or volume files weren't copied; the rest is saved."; "The next one runs on schedule." A state "Partly failed" | Not shown | "Back up now"; "Download backup" for the cluster only | Presets: "Daily at 03:00 UTC" | UTC, said. No next run | "Every project and namespace, including ones added later." A hint for a start: "A daily backup kept for 7 days is a good start." |
| temps | For each schedule; a run opens into one job for each database | The raw error. "Backup has not started" is kept apart from "failed" | **'Schedule overdue' and 'Job stalled'**, behind a button on every page, clearing by themselves | "Enqueue a backup immediately". Cancel says what it does: "Already-completed backups stay completed." No download | Presets with a sentence each, or cron | No zone. Last and next run | One schedule for every database on the host "and any new database you create later" |
| Openship | **One page for everything**, and for each destination and project. Live phases, with bytes "without inventing a percentage for an unknown capture size" | The raw error. "Server error" apart from "Failed" | Not shown | "On demand"; also "Before deployment" and by webhook | Presets at an odd minute, "Daily (03:17)", or cron | "Uses the server's time zone." No next run | "One policy for all services in this project." |
| HivePaaS | A list of the copies that exist, with filters by repository, app, tag and date | Not found | Not shown | Single files downloaded | An interval or cron | The browser's, said. "Next Run" | On each job; keeping is on the repository |
| devpush | For each project, backups and restores in one list, with six filters and logs | Logs | "an overdue policy runs once; missed intervals are not replayed individually" | Yes | Presets, 'Daily at 02:00 UTC', or cron | "Backup schedules use UTC." | A policy in a project |
| Peon | For each database | The raw message | Not shown | Download and restore on a good row | A raw cron line | Neither | On each database |
| windmill | It has no backups, but the best schedule editor | Handlers "Triggered when schedule failed" and "recovered" | | "Pause schedule until..." | Cron with words | **A chosen time zone and "Estimated upcoming events"** | |
| CapRover, Dokku, shokku, Reguant, flynn | A file by hand (CapRover, flynn); a command and its logs (Dokku); cards (shokku); a timer (Reguant) | | | | | | |
| ZaneOps, Stormkit, Kamal, seelf and the rest | None. seelf: "If you want to make backups, you should do it before." | | | | | | |
| Stackstead today | Designed, and in demo v4: "Every run, failed or not, is listed here." The drawn page counts 9 failed in 7 days | Designed: what, why it matters, what to do | Designed: "an alert if a run fails or nothing has succeeded in 26 h" | Demo v4: "Run all now" | Designed: "named schedules". Demo v4: "Every day at 03:00" | Not said | **Designed: policies**, "attached to services; defaults are applied automatically to every new service"; "an automatic snapshot before each deploy" |

### How long copies are kept, and where they go

| Product | How long | What exists now, and what a change would delete | Keeping one for good | Kinds of storage, and the test | How full, and what uses it | Two places | Removing a storage |
|---|---|---|---|---|---|---|---|
| Dokploy | "Keep the latest" N, or all | Neither | No | S3. **"Test Connection"** lists the bucket; on failure the raw error and a command to try by hand | Neither. A row says its name and "Created at" | One | "Are you sure you want to delete this destination?" |
| Coolify | **Three limits at once, for local and S3 apart**: count, days, "Maximum storage (GB)". "The first reached limit removes the oldest backup." | Neither | No | S3. "Validate Connection"; "Connected" or "Not usable". It says what skipping the certificate check costs | Not how full. **It lists the "Backup schedules currently writing backup data to this storage."** | "Each backup is uploaded to every selected storage.", and each run marks each one | **Said**: "N backup schedule(s) will stop saving to S3. Existing objects in this storage will not be deleted." |
| Zeabur | Days. Tiers for volumes. Honest when nothing is removed: "Every backup is kept. Set a lifecycle rule on the bucket to delete old ones." | "kept until" on a row | No | S3. "Reachable", "Can't reach", "Not checked yet". **"This endpoint looks like storage inside this cluster. If the cluster is lost, its backups go with it."** | Neither | One | "Backups already in the bucket stay." |
| temps | "Retention period (days)" | Each copy: "Retained until x" or "Kept until deleted". **A dry run of cleaning**: "This was a dry run. No objects or history records have been changed.", then the list | "Kept until deleted" | S3. "Test connection". A default. "Discover orphan backups" finds copies the panel lost track of | Neither | One | "Backup schedules pointing at this source will fail on their next run ... Objects already in the bucket will not be deleted." |
| Openship | A count and an age | "Total stored" | **"Protect from retention"** | S3, SFTP, another server, local disk, HTTP. **A real test**: "write + read + delete a probe object"; "Verified", "Failed", "Not verified"; "Last verified" | Not how full. It lists the policies that use it | One for each policy | **Refused**: "A destination still used by a backup policy can't be deleted." |
| HivePaaS | **Tiers**: "Keep Last", "Keep Hourly", "Keep Daily", "Keep Weekly", "Keep Monthly", on the repository | The copies listed | Tags | An encrypted repository on cloud storage or a volume; an existing one can be taken in | Size of each copy | One | Copies of a deleted app stay, and say whose they were |
| devpush | Count, days and GB, local and remote apart | Neither | No | Local disk and S3. **It admits there is no test**: "Saving storage validates syntax, not provider access" | Neither | A local copy first: "If upload fails, complete local archives remain restorable while retained." **"Backups will not silently fall back to local storage."** | Refused while used. "This does not delete the bucket or its files." |
| Peon | A count | Neither | No | Local and S3. 'Bucket reachable' | Neither | One | "Existing backups that reference it may fail until reassigned." |
| The rest | None, or one number | | | | | | |
| Stackstead today | Designed: "retention in restic style (hourly/daily/weekly/monthly)". Drawn: "7 daily, 4 weekly, 6 monthly"; "Any moment, last 7 days" for PostgreSQL | Drawn on one service: 17 kept, 1.4 GB | Not designed | Designed: S3-compatible. Demo v4's test: "Write, read and delete in 1.2 s." | **Designed and drawn**: "usage vs quota", "warn before a destination fills up". The sample's main storage is full, 99.6 of 100 GB | Designed: "one or more destinations each (e.g. primary B2 plus offsite R2 copy)". What happens when one is full is not said | Not designed |

### Proving a restore, the key, and getting everything back

| Product | Is a backup proven? | Are backups encrypted, and who holds the key | The panel's own backup | Rebuilding on a new machine | What it says does not come back |
|---|---|---|---|---|---|
| Dokploy | No | No | A backup of kind "web-server", with one honest switch: **"Include encryption key"**: "Anyone with access to the backup file can decrypt them." | Not on a screen | |
| Coolify | No | No | "Instance backup"; "Backup is not configured"; **"Backup before update"**: "If the backup fails, the update is not installed." | Not on a screen | |
| HivePaaS | **The only scheduled restore test**: "When the archive is restored, to prove it restores."; "A query the restored copy must answer"; a card "Last restore test", Passed or Failed, and "Not run yet" | Yes. A password you type for the repository, and "Change Password" | Not found | Not found | |
| temps | A checksum on each copy. Its documents promise "Periodic restore tests"; the screens do not have them | Not the data. The recovery manifest is sealed with the storage's own secret | A switch on a schedule, "Also back up the Temps control plane". Off reads "(only external services are backed up)", with no warning | **By command, with a dry run**: "The dry run performs no writes. It verifies:" each piece. A restore point for everything exists only when every part succeeded | **Said**: "Application runtime artifacts are not currently stored in the recovery set."; it "does not recreate missing application containers"; an error "may leave the target database partially replaced" |
| Zeabur | No, and it says so: "K8up can report a restore as done even when it failed, so check the files before you use them." | Yes, with keys it makes and keeps in the cluster. **It warns where the risk is**: "Without it the backups can't be read, so keep a copy somewhere else."; on deleting a project, "Keep a copy first." Database backups "are compressed but not encrypted" | The cluster's | In documents: create the keys again, install, point at the bucket | "Neither option restores domains." |
| Openship | Checksums when made. **A step before every restore**: "Checking artifact presence + integrity at the destination. Service is still running normally." | No: it "adds no application-level encryption at rest" | A file you export by hand: "Archive files include the Openship database and credentials."; "The JSON file is unencrypted and needs no password." | Import "Replace everything": "Recommended for migrating to a new machine.", with a count of what came back, and "secrets NOT restored" for a wrong passphrase. "An older image is rejected before the source is paused." | "Docker volume contents remain on their servers" |
| devpush | Advice: "Test recovery before relying on a policy." | Not found. "Changing the encryption key makes saved secrets unreadable." | Opt-in, daily: "Copy them off-host and test restoration." | A short document | Secrets: "Back up `uploads`, configuration and secrets separately." |
| CapRover, Reguant, flynn | Reguant: "integrity-checked before it replaces the live database" | No. CapRover's file carries its key in the clear | A file on demand (CapRover); a timer to S3 (Reguant); one command (flynn) | **By itself on first start when the file is there** (CapRover): "Backup file found! Starting restoration process..."; a wrong key: "Salt does not match the restoration data" | |
| Dokku, shokku, windmill | Dokku: "Backups should be regularly tested for data integrity and completeness." | A passphrase or a GPG key for each database (Dokku); a switch and a plain field (shokku). windmill changes its key with "Save & Re-encrypt workspace", and **reading the key is recorded** | By hand | By hand | |
| Peon, ZaneOps, Stormkit and the rest | No | No | No | No | |
| Stackstead today | **Designed, and drawn on the Backups page**: restore tests each week, in turn, into hidden copies, with checks, "skipped, not forced" when there is no room. Drawn: orders-db passed on Sunday | **Designed**: everything is encrypted before it leaves the server; the key lives with the helpers, "never on the control server"; "The owner gets a recovery kit (key plus instructions) at setup, with a logged 'show recovery key' action." Drawn: the kit was "Proved on 14 Aug by Kingsley, by typing two words from it" | Designed: hourly, its own row. Drawn: "has never been tried" on the control server's page | Designed: "A documented 'rebuild control server from backup' path must exist." No screen | Not said |

What this shows:

- **A run is a file or a row with a raw error almost everywhere.** Only Zeabur writes the cause and what happens next, and has "partly failed". A run that never started is invisible except in temps and Coolify, which alert; nobody lists it. Nobody offers "try again" on a failed run.
- **Schedules are cron lines or a few presets**, in UTC or the server's time. Only windmill shows the coming runs in a zone you choose. Stackstead's design is alone with named policies that new services get by themselves, though temps and Zeabur cover "everything, including what is added later".
- **Keeping is one number in most places.** Tiers exist where a snapshot tool sits underneath (HivePaaS). temps alone shows what a clean-up would delete before it deletes, and nobody shows what a change to the rule would delete.
- **Nobody shows how full a storage is.** That is the failure this project was started over, and the design and the drawn page already have it.
- **A test that really writes exists once** (Openship). Dokploy and Peon list or reach the bucket; devpush admits it only checks the form.
- **Two places are rare**: Coolify uploads to every chosen storage and marks each on the run; devpush keeps a local copy and refuses to fall back in silence. Nobody says what happens when one of two is full.
- **Backups are not encrypted in Dokploy, Coolify, Openship, temps or Peon.** Where they are, the key is typed with no guidance (HivePaaS, shokku) or made and hidden (Zeabur). Nobody shows a key once and proves you kept it. Stackstead's kit, proved by typing two words from it, is drawn and has no match.
- **A restore test on a schedule exists once**, in HivePaaS, for its managed databases, with a question the copy must answer. "Never tested" is a state nowhere else.
- **The panel's own backup is an afterthought**: a file by hand, a switch that is quiet when off, or a file that carries its key in the clear. Coolify's "back up before an update, or do not update" is the best single rule.
- **Rebuilding on a new machine is a document or a command.** temps has the best one, with a dry run that changes nothing and a plain list of what does not come back. No reference guides it on a screen, and none rehearses it.

What each reference adds to the proposal:

- **Zeabur:** a failed run as a cause and what happens next; "partly failed"; one verdict sentence for the area; the warning when backups sit on the thing they protect; the warning about the key where the risk is; saying when nothing is ever removed.
- **temps:** a run opened into its parts; "has not started" apart from "failed"; overdue and stalled as alerts that clear by themselves; "Retained until" on every copy; the dry run of cleaning; finding copies the panel lost track of; the dry run before a rebuild, the rule that a restore point for everything needs every part, and the list of what does not come back.
- **Openship:** one page of runs for everything; phases without an invented percentage; what started a run; a write, read and delete test with "last verified"; a storage that lists what uses it; keeping one copy for good; the check before every restore; the counted result after a rebuild.
- **Coolify:** a mark for each storage on each run; limits for local and remote apart; what removing a storage does, said; "missing backup alert after"; a backup before an update.
- **HivePaaS:** the scheduled restore test with a question of your own and "not run yet"; tiers; copies of something deleted that still say whose they were; changing the repository's password.
- **devpush:** never falling back in silence; what happens when a run is still going when the next is due, in one line; admitting what a test does not test.
- **Dokploy:** the honest sentence about a key inside a backup. And the lesson of a list of files in place of a list of runs.
- **windmill:** coming runs in a chosen time zone; recording that the key was read. **CapRover:** refusing a wrong key before anything changes. **Reguant:** checking a file before it replaces what is live.
- **Left out on purpose:** cron lines as the way to say when; storage kinds beyond S3-compatible for now; a speed limit; tags on copies; compression settings; taking in a repository made by another tool; managing a bucket's own rules from the panel.

Five things in the proposal add to the design, so they are the owner's call: each storage is written by itself, so when one is full or away the run counts as "in one place only" and you are told, where today's sample shows it as failed; one copy can be kept for good, outside the rules; a restore test can carry a check of your own, an address that must answer or a question the database must answer; the recovery key can be changed, with the new kit proved before the old one stops working; and rebuilding on a new machine is guided on a screen, with a dry run first that changes nothing.

The owner agreed ("Yes, draw them", then "proceed" under the five, 2026-11-11). So these are now part of the design: each storage is written by itself, and a run that reaches only one is "in one place only", not failed; one copy can be kept for good, outside the rules; a restore test can carry a check of your own; the recovery key can be changed, with the new kit proved before the old one stops working; and rebuilding on a new machine is guided on a screen, with a look first that changes nothing. Eight pages are drawn in `v3/`. Every section in the Backups sidebar now has a page.

- `v3/backup-runs.html`: one list of runs for everything, one row for one service at one time: what it was and why it ran, how long and how much was new, a mark for each storage it reached, and how it ended. A run that did not happen is a row, and so is one that took far longer than usual. One run is opened beside the list: what happened, does it matter, what happens next, and each part against each storage.
- `v3/backup-policies.html`: the three policies, each as when, next, kept, where it goes and what exists now, with the services on it. Beside them: a change to keeping, shown before it is saved with what it would delete and free; the copy kept for good; and what happens when a run is still going, a server was away, nothing was saved for 26 hours, or a service is deleted.
- `v3/backup-storage.html`: the storage that is full, with what happened, whether it matters, and four ways to make room; both storages with how full, how fast they grow, when they will be full, when each was last proved and what uses it; what takes the space, by project; what happens when a storage cannot take a copy; and what removing one would do.
- `v3/add-storage.html`: a flow sheet: where it is, with a warning when it shares a site with a server; proving it from every server by writing, reading and deleting; what it is for, with what the first copy costs; and five ways it can fail to be proved, each with its own sentence.
- `v3/backup-tests.html`: each service's last restore test, what was checked and its next turn, with "never tested" as a warning; a test that will not fit, said weeks ahead; Stackstead's own backup, never tried; what a test does in four steps; when and where; and a check of your own.
- `v3/backup-key.html`: who holds the recovery kit, when each proved it and when they are asked again, with "prove it now" by two words; that only one person holds it; what is in the kit and what is not; changing the key in four steps, with the new kit proved first; where the key lives, and a server that still holds it and is not connected.
- `v3/rebuild.html`: a flow sheet: on a new machine, the kit and one storage to read from; a look that changes nothing, ending in what comes back, what is lost, what is yours to do and what is not touched; the rebuild step by step; and back, counted, with what changed on the servers meanwhile.
- `v3/backup-states.html`: twenty-nine cases in three columns: a run (one place only, no storage reached, saved in part, did not happen, late, far slower, far larger, nothing for 26 hours, stopped, kept for good), a storage (full, full in 12 days, keys stopped working, unreachable from one server, cannot delete, too close to what it protects, copies of something gone, files that are not ours, removed), and a test, the key and a rebuild (a failed test, a failed check of your own, skipped, never tested, the kit not proved, wrong words, the key changed, a kit that does not open the backup, a newer backup, a backup that is not whole).

The sample changed with the first decision. bakery-shop's uploads are no longer "not backed up for 9 days": they reach the second storage and are "in one place only for 9 days". That is said the same way now on the Backups page, Home, Projects, Alerts, the bell and the alert sheet. Dates of restore tests were moved onto Sundays, the next one is portal-web's, and the last hourly backups are at 22:00 to agree with the demo's clock.

Drawn but not built yet: all of it. Nothing of Backups is built. The pages in this section and the three drawn earlier (`backups.html`, `service-backups.html`, `restore.html`) are the whole area, and the design's section on backups is what they follow, with the five additions above.

## What the references do for people and roles

Compared on 2026-11-11, before anything was proposed or drawn. This is the people side of Settings: the member list, inviting, roles and what each may do, access to single projects, changing and removing someone, a person's own account, the rules an owner sets for everyone, and several workspaces on one installation. Signing in, resetting a password and the first run are a later piece, and so are API tokens. I read Dokploy's and Coolify's code. Two studies read every other reference: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush and Stormkit; CapRover's server; Dokku and Kamal; and a pass over seelf, Reguant, RootPanel, shokku, peas, piku, flynn, deis, rack, capistrano and windmill. I checked one hundred of the studies' quoted lines in the code and all were there. Stackstead's design, its built settings screens and demo v4's members page were read again.

### The member list and inviting

| Product | What a row says | Finding | Inviting | What the form asks | How long, and after sending | What the invited person sees |
|---|---|---|---|---|---|---|
| Dokploy | Email, role, 2FA, "Created At" | None | A link, or **"Initial Credentials"**: "The user can sign in with this password immediately" | Email, role, and which mail sender to use | "Expires At"; "Copy Invitation"; "Cancel Invitation" | Not read (the later piece) |
| Coolify | Name, email, role, **2FA**, and **"Access: {summary}"**. Above the list: "N of M members do not have two-factor authentication enabled." | A search; click a role to filter | "Send email" or "Generate link". "Email delivery is not configured. Configure transactional email in instance settings to send invitations directly." | Email, role, and the scopes: "The member gets these scopes when they accept the invitation." | "Copy invitation link"; "Revoke invitation?": "The invitation link for x stops working." | |
| Zeabur | "Name", "Role", "Passkeys", "Last sign-in", "Sessions". **Hints in the row**: "Can't sign in until they open a setup link."; "One lost device locks them out. A second passkey is a backup." | "Filter members" | A link only: "Makes a one-time link that works for 7 days. Whoever opens it first adds a passkey and signs in as this member." | A user name, a display name, admin or not, the projects | "It isn't shown again."; "Expires x"; "Revoke" | |
| Openship | "Active members (n)" then "Pending invitations (n)"; a pending row: "Invited as x - expires y" | None | Email or link: "Email delivery is not configured. You can share a link." | Email and role | Resend, cancel. **Bound to one address**: "Only x can accept this invitation." | **Who invited you, the role, and Decline** |
| HivePaaS | "Full Name", "Email", "Role", "Status" (Active, Pending, Disabled), **"Security"**, "Last Access" | Filters | Email or link | Email, role, **"Access Expiration"**, "Security Option", "Project Access" | 7 days | |
| ZaneOps | Role, "Accessible projects", when they joined | A search and a role filter | A link: "Share the link below with them so they can accept the invitation." | A user name, a role, projects for a viewer. In its code: "Viewer must be a deliberate choice, never a default someone clicks past" | "Invitation Valid For", 1 to 7 days; "Regenerate invitation link": "This will revoke the previous link." | |
| devpush | Name, user name, email, role; then pending invites with their expiry | A search | **Many at once**: "Paste email addresses separated by commas, spaces, or new lines. Duplicate, invalid and existing member addresses are skipped." | One role for all | "Resend invite", "Revoke invite"; "expired, revoked or declined invitations cannot grant access" | |
| Peon | Name, email, role; "Pending invitations". The owner's row: "Transfer ownership in Danger zone" | None | Email | A role | 7 days. "The invite link will stop working. You can send a new invitation later." | "This invitation was sent to x. Sign in as that account to accept it." |
| temps | Name, role, email. **A page for one person**: "Member since", "Last login", "Actions (30d)", "Failed logins (30d)", and their entries in the audit log | None | **None**: "Temps does not send email invitations. An admin creates each account:" | "Temporary password", "Require a new password at first sign-in", a team | | |
| Stormkit, windmill | A role chip (Stormkit). Email, user name, role, "Enabled" (windmill) | | Email, and a link comes back (Stormkit) | A role. Seats are counted: "Remaining seats" | | |
| CapRover, Dokku, Kamal, shokku, seelf and the rest | One user, or SSH keys, or none | | | | | |
| Stackstead today | **Built**: email, role as a select, two-step sign-in On or Off, "Last sign-in". Demo v4 adds "Can access": all projects or some | None | **Built, by link only**: "Stackstead does not send email yet, so send each person their link yourself." Several addresses at once | Addresses and a role. Demo v4 adds the projects | **Built**: "Each works once, for 7 days, and is not shown again."; "Invite links are stored scrambled, so they cannot be shown again."; revoke | Built (the later piece) |

### Roles, access to parts, and changing or removing someone

| Product | Roles, and how each is explained | Limiting someone to parts | What they see where they have no access | Changing a role | Removing someone | What a person did |
|---|---|---|---|---|---|---|
| Dokploy | Owner, admin, member, with no words on what each may do. **Custom roles are paid**: "Custom roles will not work without a valid Enterprise license." | **A dialog of eleven switches** ("Create Projects", "Access to Docker", "Access to API/CLI" ...), then every project, environment and service ticked one by one | Not said | Admin or member. An owner changes anyone but owners | "Are you sure you want to delete this user?" | The audit log is paid. "Force logout" from a list of everyone's sessions |
| Coolify | Owner, admin, member | **Scopes with presets**: "Start from a preset."; "Each scope gives levels on the whole team, projects, environments, or resources. Scopes add up." | "No access: x will not see any project, environment, or resource in this team." | "Make owner", "Make admin", "Make member" | "This user loses access to all resources of this team." | An activity list for the team |
| Zeabur | Admin, or per project Developer or Viewer, **a sentence each that names secrets, logs and terminals**: "Viewers see status and events. They can't read logs, change anything, open a terminal or read secret values." | Projects picked for the person | **Said, with who can help**: "You don't have access to x" / "An admin can give you a role in it on the Members page."; "Needs x access" | **A plan before saving**: "x loses access to y now."; "A terminal already open stays open until it ends." | **What goes and what stays**: "their passkeys, linked accounts, sessions and setup links are removed."; "Projects and everything in the cluster stay" | None |
| ZaneOps | Four, each a paragraph for a person: Viewer is "For clients, stakeholders and contractors. Can see your apps, their URLs and whether they're up. Cannot see logs, environment variables, or deploy." | Projects for a viewer | | A transfer: "This will transfer ownership to the selected member and downgrade you to an admin."; "Promote them to admin first." | "their permissions will need to be set up from scratch" | None |
| Openship | Owner, Admin, Member, Restricted, a line each; Restricted starts with nothing: "pick exactly which resources to unlock." | A picker with "View", "Deploy & manage", "Full control". **A warning before a server**: "x will gain full control of y" | | A select in the row | "Remove this member from the organization?", and no more | None |
| HivePaaS | Admin or member, plus ticks. Its help text is a placeholder | Read, Execute, Write, Delete for each project and environment. **"You cannot grant a permission you do not have yourself"** | "You do not have permission to view this item." | | "Disable User" before "Remove User" | "Last Access" |
| Peon | Four for the workspace and two for a project, as tables | A project MEMBER is "Read-only (env values masked; no deploy/terminal/secret reveal)" | | **A transfer asks what the old owner becomes**: "Stay ADMIN / Stay MEMBER / Leave" | "They will lose access to this workspace and its projects."; "Cannot remove the workspace owner. Transfer ownership first." | A log for the owner |
| temps | Admin or user, and four team roles, as a yes and no table | By teams: "A project that has no team grants is open to every User account." | | "Active sessions are not terminated" | "will lose access to the platform and its sessions will end". A deleted user can be restored | **On the person's page**, with failed sign-ins |
| devpush | Member, Admin, Owner, a table | None | | A confirm. The last owner's control is switched off | The address typed. "There must be at least one owner." | None |
| windmill | Roles; custom ones are paid | Folders and groups | | | **Offboarding**: hand what they own to someone else, or be told: "Triggers and runnables may stop working if the user is removed." | "Impersonate", paid |
| Stormkit, deis | Three roles as a tick table (Stormkit). Collaborators per app (deis) | | | | "They will lose access to all apps under this team." | Impersonation for its own staff (Stormkit) |
| Stackstead today | **Built, a sentence each**: Owner "Everything, including removing servers and deleting the workspace."; Developer "Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations."; Viewer "See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values." | Designed: "Members can be scoped per project." Not built. Drawn on a project's Settings | Built: "It may have been deleted, belong to another workspace, or not be one you have access to." | Built: a select. "Only owners can grant or remove the owner role."; "A workspace always keeps at least one owner." | **Built**: "They lose access to this workspace straight away. Their account stays on the installation, and anything they changed stays in Activity." | Built: Activity, filtered by who. Drawn: "this was not me" |

### Your own account

| Product | Profile | Changing the email or password | Two-step sign-in | Losing the second step | Devices and sessions | Other ways in | Leaving or deleting |
|---|---|---|---|---|---|---|---|
| Dokploy | Name, email, an avatar | The current password | An authenticator, with "Backup Codes": "Save these backup codes in a secure place." Passkeys | Not found | **For the whole organisation**: "Revoke sessions to force logout.", with a search by address and device | "Link your Google or GitHub account to sign in with them." | **The most careful dialog it has**: what goes, "Containers already running on your servers are not touched.", and a code by mail |
| Coolify | Avatar, name | A code to the new address. **"Changing your password signs out every active session."** | An authenticator, with recovery codes that can be made again. Passkeys: "A passkey sign-in skips two-factor authentication."; **"Passkeys need HTTPS on the instance domain, or localhost. An IP address does not work."** | Not found | Not on the profile | "Email managed by SSO" | **Says what goes**: "Teams where you are the only member are deleted. You are removed from all other teams. Your API tokens and sessions are revoked." |
| Zeabur | Language and theme only | No passwords at all | Passkeys only: "Add a backup passkey on your phone, so losing one device doesn't lock you out."; "Your only passkey can't be removed. Add another first." | **An admin makes a one-time link**: "nothing is removed. The link works once, for 24 hours."; or also removes everything "for a lost or stolen device", and then "Until someone opens the new link, nobody can sign in as x." | **The length is said**: "A session ends after 12 hours, or after an hour without use." | "You can no longer sign in with this x account. Your passkeys keep working." | "You can't remove yourself" |
| temps | Name, email | The current password and a code. **A tick**: "Sign out of all other sessions": "Recommended if you're rotating because of a leak or shared device." | An authenticator; codes shown before it is on: "Each code can be used once."; off: "This will make your account less secure." | **An admin resets, and the dialog says what stops and what keeps**: "They are signed out of every browser session."; "API keys they created keep working." Recorded | No list | "Password login keeps working alongside any SSO provider you add." | Not found |
| Openship | Choices for this browser only | Not found | An authenticator and passkeys. **A gate**: "I have saved my recovery codes". Off: "Your recovery codes will stop working." Passkeys marked "Synced passkey" or "Device-bound passkey" | Not found | No list | "Keep another sign-in method available." | "Leave this workspace? You'll lose access until you're invited again." |
| Peon | Name and photo | "Other sessions will be signed out." | None | | **The best list**: "Devices signed into your account. Revoke any you don't recognize." Browser and system, address and country, "Last seen", "This device". Three levels: one, the others ("You will stay signed in on this device."), everywhere | Google | Leave. A workspace can be deleted only when it has no projects |
| devpush | Name, user name, picture | **The email is confirmed from both sides**: it "requires approval from your current verified mailbox and verification of the new address ... Failed email delivery leaves the address unchanged." No passwords | None | | None | "Connect another sign-in method before disconnecting this account." | **Says what happens to teams**: "Teams where you are the only member are deleted too. If you are the only owner of a team with other members, transfer ownership before deleting your account." |
| HivePaaS | Photo, name, position, "Access Expiration" | The current password | An authenticator. No recovery codes | Not found | None | | |
| ZaneOps | User name, display name | The current password | None | A link without mail: "Their current password keeps working until they use it."; and a page of links still out: "Delete a link if you are not sure it stayed private." | None | | "Please transfer workspace ownership before leaving this workspace." |
| Stormkit, windmill, shokku, RootPanel | Read-only (Stormkit). "Authenticated through Github OAuth2. Cannot set a password." (windmill) | | One recovery code with "I have stored this somewhere safe" (shokku) | | "Share session" by a temporary token (Stormkit). A security log kept for each account (RootPanel) | | "there is no going back from here" (Stormkit) |
| CapRover, Dokku, Kamal and the rest | One password, or SSH keys | | A code is paid (CapRover) | | | | |
| Stackstead today | Not built as a page | Not built | **Built**: an authenticator app, for the account "in every workspace". No recovery codes. Passkeys designed | **Built**: "Lost your phone? An instance admin can reset it for you". The reset says: "Their authenticator app stops working and they are signed out everywhere ... Do this only after checking it is really them." | Not built. Drawn in Activity: a sign-in from a new device, and "this was not me" | SSO is for later | **Built**: "Leave workspace": "You lose access straight away. An owner can invite you again." |

### Rules for everyone, several workspaces, and the installation

| Product | Rules an owner sets | What happens to people who do not meet one | Several workspaces | Above the workspaces |
|---|---|---|---|---|
| Dokploy | SSO and custom roles, both paid | | Organisations | Its cloud staff may be let in: "Allow Impersonation" |
| Coolify | **Two-step sign-in for the team**: "When required, members without two-factor authentication must configure it before they can use this team." Whether tokens may use MCP | They set it up before they get in | Teams, with a switcher. "The default team cannot be deleted."; "Your last or personal team cannot be deleted."; a team that "still owns" things cannot be deleted | "Instance users": a search and delete |
| Zeabur | "Admin idle sign-out", 1 hour or 15 minutes; "Sign in only with a device-bound passkey", with "Nothing verifies this." | **It will not lock out the person who sets it**: "You have no device-bound passkey, so you couldn't sign in after this change." | None | A cluster administrator "is Admin in every project" |
| temps | Two-step for admins; rules for passwords | After a reset: "x cannot sign in with a password until they enroll again." | Not found | The first account "cannot be downgraded" |
| HivePaaS | **For each person**: "Password Only", "Password 2FA", "Enforce SSO"; an admin may not be password only | A dialog that blocks: "Your admin requires you to enable 2FA before continuing." | | |
| devpush | **Who may have an account**: an address, a domain or a pattern. "Keep a rule for your admin address: admin status does not bypass restrictions." A ban | "This email address is not allowed for your account." | Teams. "You cannot leave your default team." | An installation admin apart from team roles |
| Openship | Not found | | A personal workspace and teams: "Your personal workspace stays untouched." Deleting one tears down its projects; or "Stop every project but keep the workspace" | |
| Peon, ZaneOps | Registration on or off (Peon) | | A switcher; "Create a new workspace (you become OWNER)" (Peon). "Switch workspace" (ZaneOps) | "Manage everyone who has access to this ZaneOps instance" |
| Stormkit, windmill, deis | Sign-up "Off", "On" or "Approval mode" (Stormkit). 'Disable password login', a longest life for tokens (windmill). Registration "enabled", "disabled" or "admin_only" (deis) | A list of "users awaiting approval" (Stormkit) | | |
| Stackstead today | Designed: two-step sign-in is optional, "recommended with a banner, never forced"; "An owner can require it for their workspace", marked for later | | **Built**: "Each workspace has its own servers, apps, members and settings. Nobody sees across workspaces, including you, unless you are a member."; "New workspace": "For a team or a client." | **Built**: "People on this installation": "You see how many workspaces each person is in, never which ones."; reset two-step, a password link that "works once, expires in 1 hour", make instance admin with what it lets them do |

What this shows:

- **No list tells you enough about a person in one row.** Coolify shows access and two-step, Zeabur shows how they sign in and warns about one lost device, HivePaaS shows status, security and last access. Nobody shows role, what they can reach, two-step, how they sign in and when they were last here together.
- **A link is the honest way to invite where mail may not be set up**, and five references fall back to it. Only Openship binds a link to one address. Only devpush takes many addresses at once, and Stackstead already does.
- **Roles are three or four names.** The best explain each as a sentence that says whether the person can read secrets, logs and terminals (Zeabur, ZaneOps), and Stackstead's built sentences do. Dokploy charges for more and explains none of its own.
- **Limiting someone to parts is done three ways**: tick everything one by one (Dokploy), scopes with presets that add up (Coolify, Openship), or a role per project (Zeabur, ZaneOps for viewers). The last is the only one a person can read back in one line.
- **Almost nobody says what a change does before it is saved.** Zeabur does, down to "a terminal already open stays open". For removing, Zeabur says what goes and what stays, and windmill alone asks what becomes of what the person owned.
- **Nobody says what happens to a removed person's tokens, the clients that act for them, or the jobs they scheduled.**
- **A lost second step is an admin's job everywhere.** temps and Zeabur say exactly what the person loses and keeps. Recovery codes exist in Dokploy, Coolify, temps and Openship; nobody shows how many are left.
- **A list of your own devices exists once**, in Peon, with three clear levels of signing out. Dokploy has the list for the whole organisation instead. Only Zeabur says how long a session lasts.
- **Rules for everyone are one idea each**: two-step for the team (Coolify), a choice for each person (HivePaaS), who may register (devpush, Stormkit). Zeabur alone refuses a rule that would lock out the person setting it. Nobody shows who a new rule would lock out, or gives them a date.
- **Where workspaces exist, the hard cases are leaving and deleting**: transfer ownership first, and a workspace that still owns things cannot go. Peon asks what the old owner becomes.
- **Nobody tells a person about a sign-in from a new device**, or shows a person their own account's recent activity.

What each reference adds to the proposal:

- **Zeabur:** hints in the member row about who could be locked out; role sentences that name secrets, logs and terminals; the plan of consequences before an access change is saved; what goes and what stays when someone is removed; locked things that say who can help; a session's length in a sentence; "your only way in cannot be removed"; refusing a rule that locks out its setter; the one-time link for a lost device with what it costs.
- **Coolify:** an access summary in the row; the count of members without two-step sign-in above the list; requiring two-step for the workspace; a password change that signs every device out, said; the note that passkeys need a real address; what deleting your account takes with it.
- **temps:** a page for one person with last sign-in, what they did and failed sign-ins; the reset dialog that lists what stops and what keeps working, and is recorded; "sign out of all other sessions" as a tick with its reason; recovery codes shown before two-step is on.
- **Openship:** email or link with the honest line about mail; a link bound to one address; the accept page with who invited you and Decline; the warning before giving someone a server; "I have saved my recovery codes"; a softer way than deleting a workspace.
- **HivePaaS:** status, security and last access as columns; access that ends on a date; "you cannot grant a permission you do not have yourself"; an admin may not rely on a password alone.
- **ZaneOps:** role paragraphs written for a person; a viewer is never the default; choosing how long an invitation lasts and making its link again; reset links without mail, with a page of the ones still out.
- **Peon:** the devices list and its three levels; a transfer that asks what the old owner becomes; a read-only role with values masked.
- **devpush:** many addresses at once with what was skipped; resend; an email change confirmed from both mailboxes; the last way in cannot be disconnected; who may have an account, with the warning to keep your own address allowed; what happens to teams when an account is deleted.
- **windmill:** offboarding, which asks what becomes of what a person owned. **Dokploy:** a list of everyone's sessions for an owner; the delete-account dialog. **Stormkit:** approval before a new account is let in. **RootPanel:** a security log for each account.
- **Left out on purpose:** custom roles and switches for every action (four roles and a list of projects say it in one line); creating an account with a password you choose for someone else; seats and paid plans; impersonation; SSO and SCIM for now, as the design says; groups of people; passwords rules beyond a length; a personal workspace for everyone.

Five things in the proposal add to the design, so they are the owner's call: access that ends on a date, for a contractor or a client; removing someone asks what becomes of what acts in their name, their tokens, the AI clients they connected and the deploy tokens they made, before you confirm; requiring two-step sign-in for a workspace now and not later, with a date and the list of who it would lock out; recovery codes for two-step sign-in, with how many are left; and telling a person about a sign-in from a new device, with an owner able to sign one person out everywhere.

The owner answered the proposal in two steps (2026-11-14). First "log them for later": the five additions are not drawn and wait as issues #214 (access that ends on a date), #215 (removing someone asks what becomes of what acts in their name), #216 (requiring two-step sign-in, with a date and who it would lock out), #217 (recovery codes, with how many are left) and #218 (a notice of a sign-in from a new device, and signing one person out everywhere). Then, after the two new references were checked, "Yes, draw them". Seven pages are drawn in `v3/`, and Settings has its own list in the sidebar. The proposal named eight: the page of security rules for the workspace was mostly the two-step rule, which is one of the five, so what was left of it (who has no second step, and asking them) is on the members page.

- `v3/members.html`: one sentence; what is worth doing (a person with a password only, an invitation about to end unopened); one row a person with their role, what they can reach in words, how they sign in and when they were last here; who is invited and not in yet, with who sent it, whether its link was opened and when it ends; what each role may do, in the product's own sentences, with secret values and terminals said for each; the three rules that always hold; and who is no longer here.
- `v3/invite.html`: a flow sheet: many addresses at once with the one that is left out and why, a role nobody chooses for you, and projects to tick; what these people will and will not be able to do, with your own services named; what became of each invitation, with a link to pass on when an email does not arrive; and what the invited person sees, with what their role means before they accept.
- `v3/person.html`: one person. What he can reach, project by project, and what he is not given; how he signs in, which is his to change and not yours; where he is signed in; what acts as him, and what does not go through Stackstead at all (a key on a server, a firewall rule); what he did lately; and removing him, as what ends at once, what stays, and what is yours to undo elsewhere. A second view shows a project being taken away, with what ends, what stays and what Stackstead cannot end, before it is saved.
- `v3/account.html`: your own account. A sign-in from a device not seen before, with "It is mine" and "This was not me"; where you are signed in, with this device marked, three levels of signing out and how long a sign-in lasts; your ways in, with what a changed password does and why the last way in cannot be removed; your name and email, with a new address used only after both are confirmed; your own sign-ins and sign-in changes; what you are told; what acts as you; and leaving, said before you try.
- `v3/installation-people.html`: for an instance admin. Every account with how many workspaces it is in and never which; that only one person can look after the installation; what can be done for someone (reset a second step, a password link, make an instance admin), each with what it stops; and what an instance admin sees and never sees.
- `v3/workspaces.html`: the workspaces on the installation, with the one you are not in shown by its size only; a new one, with what is its own and what it shares, and that you will not be a member; and deleting one, refused while it owns anything, with what it still owns.
- `v3/people-states.html`: twenty-seven cases in three columns: an invitation (accepted, ends tomorrow unopened, ended, not delivered, for someone else, already used or cancelled, already a member, turned down, no mail service), a role (the last owner, more than you have, handing over ownership, not yours to open, asked for access, a role changed while they worked, given no project, what a viewer sees, removed while signed in), and your own account (a device not seen before, wrong passwords, password changed, phone lost, a second step reset by an admin, the last way in, a new email not confirmed, signed out after 14 days, a passkey that cannot be added).

What the two references added later changed here: the invite page's last picture and the invitation cases use ServerOS's plain sentences for a link that is for someone else, ended or used; "Lately on your account" follows its "Recent security activity"; and two of its ideas are left for the owner, not drawn: people asking to join from a company's domain, and a weekly summary by mail.

The sample grew. Emails for the three members; Tomasz is given Customer Portal and Corner Bakery, not Internal tools, has no second step, and signs in from Krakow on Firefox; two invitations are out (a client at Corner Bakery as a viewer, opened and not accepted; a developer whose link ends tomorrow, never opened); Kingsley has a passkey on his Mac, is the only owner and the only instance admin, and the iPhone in Lagos from Activity is on his account page; the installation has 6 accounts and a second workspace, Riverside Dental, that Kingsley made and is not a member of.

Decisions made while drawing, for the owner to overrule: a role or access change holds from the person's next click, and a terminal or tunnel they had open is closed with a line saying why; removing someone ends their tokens and AI clients in that workspace, with no choice offered (the choice is issue #215); a sign-out does not end tokens or AI clients; a locked page lets you ask for access, and an instance admin can ask to join a workspace; an account in no workspace can be removed by an instance admin.

Drawn but not built yet. Built today: the members list with role, two-step state, last sign-in and removal; invitations by link, once, for 7 days; the four role sentences and the one-owner rule; instance admins who reset a second step, send a password link and make another admin; two-step sign-in by an authenticator app; workspaces and a new one with an invited owner; a sign-in that lasts 14 days. Not built: access to single projects; sending invitations by email and saying what became of each; whether a link was opened; the page for one person; the list of your devices and signing them out; passkeys; your own sign-in history; confirming a new email from both addresses; asking for access; the hand-over that asks what you become; deleting a workspace or an account.

## What the references do for connections: Git, registries, DNS, cloud providers, mail and tokens

Compared on 2026-11-14, before anything was proposed or drawn. This is what a workspace is connected to, and the keys it hands out: Git hosts, container registries, DNS providers, cloud providers, the mail service, and API and deploy tokens. Where alerts go and where backups go are already drawn. The AI provider and AI clients belong to the assistant, and signing in with another provider belongs to getting in. I read Dokploy's, Coolify's and ServerOS's code. Two studies read every other reference, now twenty-two with ServerAvatar: Zeabur, temps, Openship, HivePaaS, ZaneOps, Peon, devpush, Stormkit and ServerAvatar; CapRover's server; Dokku and Kamal; and a pass over seelf, Reguant, RootPanel, shokku, peas, piku, flynn, deis, rack, capistrano and windmill. I checked 453 of their quoted lines in the code and all were there.

### Git hosts

| Reference | Which hosts, and how | Connecting | Afterwards | Removing or replacing |
|---|---|---|---|---|
| Dokploy | GitHub by an app made for you. GitLab and Gitea by an application you make by hand from a numbered list ("Scopes: api, read_user, read_repository"). Bitbucket by a token | "Unsure if you already have an app?" | A date, and "Action Required" while the app is not installed. "Test Connection". "Share with entire organization" | "Are you sure you want to delete this Git Provider?" Nothing about what uses it |
| Coolify | GitHub by an app, registered for you ("Register through GitHub's manifest flow with permissions and webhooks preconfigured.") or by hand. GitLab and Gitea by an application | You say first what it is for ("Pull request previews"), and that decides what it asks GitHub for. A public address for webhooks when the panel sits behind a tunnel | **What GitHub granted, read back** ("Read access is mandatory."; "Write access is needed for preview deployment status updates."). **What uses it**: "Applications currently using this GitHub App." Unfinished: "Repository access has not been installed yet." | Says what stays: "The App registration on GitHub is not removed automatically."; "Linked applications keep their Git settings until you change them." The name is typed |
| ServerOS | GitHub only | "Deploy private repositories. ServerOS reads only the ones you choose on GitHub." | Each account with "Choose repositories". "Not connected. Public repositories deploy without it." | "Its private repositories can’t be deployed until it’s connected again." |
| ServerAvatar | GitHub, GitLab and Bitbucket, each by a pasted token | **Each scope with its reason**: "The second lets the panel add the deploy webhook to your repository for you." Tried as you connect. "That looks like a web address rather than a token." | **"Working", "Not working", "Could not check", "Not checked yet"**: "The provider did not respond. Nothing is wrong with your token." How many days until it expires. "Check repository access" | **A new token is tried before it replaces the old**: "If it is rejected, your current token keeps working." And: "It stays valid on {provider} until you delete it there." |
| Zeabur | One GitHub app for the cluster. Any Git address by a key or a token: "Zeabur makes an SSH key for you to add to the repository, read-only." | "It must be unique on GitHub." With no webhook: "Zeabur Builder checks GitHub once a minute." | Each account with "All repositories" or "Selected repositories", and **which projects may use it**. "Missing a repository? Ask a cluster admin to open it to this project again." | "Services built with the old App stop picking up new commits until you open the new App to their projects." |
| temps | GitHub (an app made for you, or a token), GitLab, Gitea, Bitbucket, or any clone address | It waits for you: "Your account will appear automatically when GitHub confirms it." What a token costs is said: "Manual deployments only". "GitHub Apps require HTTPS." | **Checked every day**: 'Healthy', 'Unhealthy', 'Not checked', with why ("The access token has expired") and how many checks failed in a row. A webhook for each project, "installed" or not, with "Reinstall" | Refused while a project uses it, and the error names the projects. Signing in again keeps everything: 'Connection reauthorized. Projects, repositories and webhooks remain linked.' |
| Openship | GitHub five ways: its cloud's app, your own app, a code typed in the browser, a token, or keys on each server | "Pick how Openship reaches your repositories."; "Browser sign-in with a device code. No app setup, no SSH, no Openship account." | **Refused and unreachable are kept apart**: "GitHub rejected the stored {method}."; "Couldn't reach GitHub to check the stored {method}."; "Last checked {time}" | "It stays valid at GitHub until you revoke it there." |
| HivePaaS | Apps, tokens, passwords, keys and webhooks as five lists, each at three levels | A webhook is pasted by hand: "you can use the generated URL and Secret to configure it" | A list to pick from on the service | "Confirm deletion of this item?" Refused while used, with a count |
| ZaneOps | A GitHub app made for you; a GitLab application made by hand | "you will need to create and install a GitHub app." | "This app needs to be installed before it can be used". A test that answers with how many repositories it found | It says the app stays at the host. Refused while a service uses it |
| Peon | Its own GitHub app, or yours | A checklist that says what is still missing | 'Suspended on GitHub. Reconnect or unsuspend the app.' The services that use a source are listed on its page | "Services using this git connection will lose deploy access until they are reassigned." |
| devpush, Stormkit | A GitHub app; Stormkit also GitLab and Bitbucket | Stormkit: "The GitHub App setup link expired or was already used, so the app was not configured." | devpush: "Try a different search or check which repositories the GitHub App can access." Stormkit says when pushes are being refused: "GitHub webhooks are rejected because no webhook secret is configured, so pushes and pull requests do not trigger deployments." | Not read |
| CapRover, Dokku, Kamal, seelf, shokku, Reguant | A token, a password or a key for each app, typed there or set by a command | None | None | None |
| Stackstead today | **Built**: one GitHub app for the control server, made once by an instance admin ("it can read code and commit checks, and write checks and deployments. Nothing else."), then accounts added for each workspace | "You choose which repositories GitHub shares."; "Waiting for an owner on GitHub" | "GitHub access was removed" on an account. No check on a schedule. No other host | "The app stays installed on GitHub until you uninstall it there." |

### Registries

| Reference | What is asked, and is it tried | How a login meets an image | Images it built | Removing |
|---|---|---|---|---|
| Dokploy | Name, user, password, address, "Image Prefix", and which server signs in. "Test Registry" | Chosen on the service | Pushed to the same registry, under the prefix | "Are you sure you want to delete this registry configuration?" |
| Coolify | A sign-in run on each server, not a secret it keeps: "Coolify does not save the token. Docker saves the login on the server in" its own file, "encoded but not encrypted." | By Docker itself, by address. A table for each server: the registry, who uses it, and "Logged in", "Login failed", "Unknown" or "Not logged in" | Not here | A delete for each login |
| ServerAvatar | "Where is the image hosted?" comes first, then help for that one: "Your Docker ID, not the email you sign in with."; "A classic personal access token with read:packages. Fine-grained tokens do not work here." "Test connection", with three failures told apart ("The registry could not be reached from this server.") | Picked by hand. The list says how many applications use each | None | Two texts, unused or in use: "but their next pull will be anonymous, and will fail if the image is private." |
| Zeabur | Typed on each service. It looks at the image first: "The registry needs credentials to read this image." | On the service itself | A setting of the cluster | None |
| temps | One registry for the whole installation, behind a switch | None | None | None |
| Openship | "Openship checks the credential with the provider before saving it."; "Prefer a token scoped to read-only registry access over an account password." "Working" or "Needs attention", with "Re-check with the provider" | By the address in the image's name; nothing is typed on the service | None | "Anything relying on it stops working." |
| HivePaaS | A user and password, or Amazon's, whose token lasts 12 hours and which it renews: "Amazon ECR has no password that lasts" | Picked from a list | "Select registry to push image to"; "This registry does not create repositories on push, so a build would fail at its last step." | Refused while used |
| ZaneOps | By kind. Tried when saved: "Authentication failed. Please check your credentials." | Picked on the service | Build registries are their own list: "Manage registries used by ZaneOps to store your built applications." | Refused while a service uses it |
| CapRover, Dokku, Kamal, seelf | One list for the installation. CapRover names one to push to and refuses to delete it | By address | CapRover and Dokku push built images; Kamal keeps 5 | seelf: a plain question |
| ServerOS, Peon, devpush, Stormkit | None found | None | None | None |
| Stackstead today | **Built**: address, username, token. "Each login is tested when you give a test image." "Last checked" | By the registry's address, by itself, so it is never typed twice | "Every image built from Git is also pushed to this repository, under its own tag, never latest." | "keep running, but their next deploy or restart on a new server cannot pull the image." |

### DNS providers, and a cloud account

| Reference | DNS: which, and the token asked | What it does, and what it shows | Removing | A cloud account |
|---|---|---|---|---|
| Dokploy | Cloudflare, Route 53, Porkbun, Infomaniak, OVH. **The smallest token is said**: "Avoid the Global API Key." | Makes records. The zones a token reaches: "These credentials can't reach any zone." A record editor for the whole zone. A provider can be held to one zone, and it is honest that the limit "is enforced by Dokploy only" | "Domains that rely on this provider to manage their records will need to be updated manually." | None |
| Coolify | Cloudflare, with what it is for as ticks. "Required Cloudflare permissions"; "Limit zone resources to the zones Coolify should manage." | "Create DNS records automatically when a new domain has one unambiguous matching credential." New records behind Cloudflare's proxy or not | Not read | **Hetzner**: "Provider credentials used to provision cloud servers." A server is made from a form with its monthly price on the button, "Buy and create"; "Adds 20% to the provider server price." |
| temps | Seven providers. **Each permission in Cloudflare's own words with its reason** ('find your domains'; 'create and remove DNS records'), and a link that fills in the token form. "Leave the expiry empty, or note it: when the token expires, Temps can no longer update DNS records" | The zones it manages and the ones it could. A mark on each zone: "Token lacks zone access"; "DNS records will not be synced until the provider token is granted access to the zone." | "All managed domains associated with this provider are removed, and DNS records for them will no longer be automatically managed." | None |
| Openship | Cloudflare. "A token with Zone:Read and DNS:Edit on the zones you want Openship to manage." | **Each change to a record is shown before it is made**: "Add", "Update", "Repoint", "In place", "Conflict", with "Current value" and "New value". "Your saved token was rejected. Reconnect it to auto-configure DNS." A way by hand always stays | "Anything relying on it stops working." | None |
| HivePaaS | Thirteen providers, for certificates only. Bare labels, no permissions named | "Test DNS Access" | Not found | None |
| ServerOS | None | None | None | None. Your own script can add servers with a key |
| The others | None. Advice by hand, often a note about Cloudflare's proxy | None | None | None. devpush joins a server with a token that "expires after 1 hour" |
| Stackstead today | **Built**: Cloudflare. "Paste a Cloudflare API token with Zone, Zone, Read and Zone, DNS, Edit. Stackstead tests it with Cloudflare before saving it." | "It never touches records it did not make."; "This token covers no domains."; "Not working" with the last error. One domain for apps with one wildcard certificate | "Records it already made stay in Cloudflare and keep working; certificates renew only while DNS still points here." | Not built. The design: Hetzner first, with servers made in your own account |

### The mail service

| Reference | How it is set | A test | When there is no mail |
|---|---|---|---|
| Dokploy | Only as a place alerts go | In the channel | Invitations by a link or a password you set |
| Coolify | A sender, and a second one for notifications, "to keep the reputation of the two senders apart". SMTP or Resend | "Send Test Email" | "Email delivery is not configured." |
| ServerOS | In the installer: "For invitations, alerts and password resets. You can skip it for now: until it’s set up, emails only go to the panel’s log." | "Send a test to" | Not said later |
| temps | Amazon SES, Scaleway or SMTP. With SES: "Temps manages domain verification, DKIM/SPF DNS records, and tracks bounces and complaints." With SMTP: "Temps will not manage DNS." | "Test email failed", with the server's own error | On the page that needs it: "Password reset unavailable" |
| Openship | One SMTP form that says what mail is for: "Used for password resets, email verification, team invites, and notifications." | "Save your SMTP settings before sending a test." | **What stays off**: "password resets, invites, and email notifications stay off until you enter SMTP credentials below." And in the invite dialog: "No email system is set up, so the invite won't be delivered." |
| Stormkit | One default sender: "Your SMTP provider must allow sending from it." | To the admin who is signed in | After it is removed, mail is recorded and not sent, "until a default mailer is configured again." |
| HivePaaS | SMTP, or any address that takes a request | "Send Test Email" | A link to copy |
| devpush, Peon | Environment settings only | None | devpush: 'Invite created, but email failed. Invite link copied.' |
| Zeabur, ZaneOps, ServerAvatar, seelf | No mail at all | None | Links to pass on |
| Stackstead today | **Not built**: "Stackstead does not send email yet". The design: one connection for the platform's own mail and for apps, sending only, with the provider's DNS records added and the sending domain's state shown | Not built | Invitations are links |

### API and deploy tokens

| Reference | Kinds | What limits one | The list | Rotating, pausing, ending | In whose name |
|---|---|---|---|---|---|
| Dokploy | One, for the API and the command line | An end date; a limit on requests | "Expires in" | Delete | The person's |
| Coolify | One | **Abilities with a sentence each** ("Include secrets, logs, passwords, and Compose content."); chosen projects, environments or resources, which "cannot use team-level endpoints such as servers, keys, or notifications"; an end date | Description, Permissions, Last used, Created, Expires | **Pause**. **Roll**: "A new secret replaces this token. The current secret stops working at once." Editing keeps the value | The person's |
| ServerOS | Keys in three levels ("Look, never change anything."). The top one needs the second step | No end date, no project | Owner and last used. **"The last 50 requests made with these keys"** | "It stops working at once. Anything using it needs a new key." | "Each acts as the person who made it, with their role." |
| ServerAvatar | One key, for managing the server from elsewhere | "The key cannot be limited or made read-only." | "Last used by Central: {ago}." | "The current key stops working immediately." | **Its own**: "recorded in the activity log under a separate account" |
| temps | Keys for a person, tokens for a project's app, and the command line by a code: "Enter the code shown in your terminal." | A role or chosen permissions; an end date | Name, prefix, access, status, created, last used, expires. "Expiring soon" is counted | Off and on again. "Permissions cannot be changed after creation." | The person's |
| Openship | Personal tokens; AI clients approved in the browser; deploy addresses apart | "Read-only", and "Limit to specific resources": "You can only grant access you hold yourself." Four end dates | Last used, expires, how many calls | Revoke | "Each token acts as you." Activity knows where an act came from ("CLI", "API", "Webhook") |
| HivePaaS | Personal keys | "A key uses none unless given it here." Secrets are apart: "Leave it off for a key given to a script or an AI assistant that does not need them." | No last used | Delete | The person's |
| ZaneOps | Tokens for the workspace; a deploy address for each service | A role, then scopes, then projects. An end date must be chosen | "Created by" | "will immediately stop working." | Its maker's |
| devpush | Keys | Three kinds ('Read only', 'Deploy', 'Manage'): "It can never exceed your permissions." Logs are a tick apart. Seven end dates | Last used, expires | Rotate and revoke are said differently | The person's |
| Peon, Stormkit, seelf | A name and nothing else. Stormkit has a key for an environment, a team or an account | None | Peon: last used | Stormkit: "If you have any integration that uses this key, it will stop working." | Stormkit's record names the key |
| windmill | Tokens with scopes | "Restricts this token to GET/HEAD endpoints." | **A warning of tokens "expiring within 7 days"** | Delete | The person's. The command line signs in through the browser |
| Stackstead today | **Built**: personal ("Acts as you, with your role, in this workspace") and deploy ("It can start deploys of this and nothing else: no logs, settings or other services.") | An end date in days. A deploy token is held to one service or deploy group | Owners and admins see everyone's | Rotate ("The old one stops working at once.") and revoke. "Stackstead keeps only a fingerprint of it." | The person's, or the deploy token's own. The design: "scoped by ability and project, with expiry, revocable, and last-used shown." |

What this shows:

- **GitHub gets an app made for you nearly everywhere; every other host gets a token or an application made by hand.** Stackstead has the app and nothing for any other host, though demo v4 named Gitea and Forgejo.
- **Whether a connection still works is rarely known.** temps checks once a day. ServerAvatar and Openship keep "refused" apart from "could not be reached", which is the difference between your fault and nobody's. Everywhere else you find out when a deploy fails.
- **What uses a connection is shown in three places** (Coolify, Peon, ServerAvatar for registries), and nobody names those services inside the dialog that removes it. Three refuse the delete, three warn in general words.
- **Three say the truth about the host**: removing a token here does not end it there (Openship, ServerAvatar, ZaneOps). Stackstead already says it for GitHub and Cloudflare.
- **The smallest token is asked for by the careful ones** (temps, Dokploy, Coolify, ServerAvatar), each permission with its reason. Nobody reads back what a pasted token can really do, so a token far wider than needed is taken without a word.
- **Nobody says why one repository is missing.** The advice is always general.
- **Only Openship shows each DNS change before making it.** Stackstead's rule is stricter still: it never touches a record it did not make.
- **A cloud account that makes servers exists in one reference** (Coolify, with the price on the button). The design has it and nothing is built.
- **Mail is where the panels are weakest.** A third have none. Only Openship says which features stay off without it, and every failed test shows the mail server's own error.
- **Tokens: "shown once" is universal, limits vary widely.** Coolify's abilities and chosen resources, with pause and roll, are the fullest. Nobody says in the list what a token last did or from where; ServerOS lists the last 50 requests on the same page.
- **Nothing warns before something ends.** temps counts keys "Expiring soon", windmill shows a line on the page, ServerAvatar shows days left on a Git token. Nobody tells you by an alert or a mail.

What each reference adds:

- **Coolify:** what the Git host granted, read back; the list of what uses a connection; saying first what a connection is for; abilities with a sentence each; a token held to chosen projects; pause and roll; a server made with its price on the button.
- **Dokploy:** the smallest token for each DNS provider; honesty about a limit only the panel enforces.
- **ServerOS:** the repositories you choose stay chosen at GitHub; the last requests made with a key; a key that runs commands needs the second step.
- **ServerAvatar:** each scope with its reason; four words for health; a new token tried before it replaces the old; help that fits the registry you picked; a key that is honest about being unlimited, and acts under its own name.
- **temps:** a check every day; permissions in the provider's own words with a link that fills in the form; a mark on each zone a token cannot reach; noting when a provider's token ends; signing in the command line with a code; switching a key off without deleting it.
- **Openship:** refused and unreachable kept apart; each DNS change shown before it is made; what stays off without mail, said on the mail page and in the invite dialog; "You can only grant access you hold yourself."
- **Zeabur:** which projects may use a Git account; a read-only key for one repository, made for you; checking for new commits each minute when no webhook can arrive.
- **HivePaaS:** a short-lived registry token that is renewed for you; secrets as their own switch on a key. **ZaneOps:** an end date that must be chosen; who made a token. **Peon:** a checklist that says what is still missing. **devpush:** three kinds of key in a sentence each. **Stormkit:** saying what happens to mail after the sender is removed; the record naming the key. **windmill:** a warning a week before a token ends.
- **Left out on purpose:** a page of SSH keys (a server joins Stackstead by one command, and a key for a repository is made for that repository); a DNS editor for records Stackstead did not make; sharing a connection with every workspace by a switch; GitHub Actions runners; secret managers and Cloudflare Tunnel, which the design puts later; limits on how many requests a token may make; saved start-up scripts for new servers.

Five things in the proposal add to the design, so they are the owner's call: every connection is checked on a schedule, and "could not check" is kept apart from "not working"; you are told ahead when something is about to end, a Git token, a registry token, a provider's token or an API token, as an alert and not only on the page; what a provider's token can really do is read back, with a warning when it can do more than Stackstead needs; "why is a repository missing?" is answered for the one you name; and a read-only key for one repository on any Git host, made by Stackstead.

The owner agreed ("Yes, draw them", 2026-11-15). So these are now part of the design: every connection is checked every hour and before a deploy that needs it, with "could not check" kept apart from "not working"; owners and admins are told 14 days and 2 days before any key ends, as an alert; what a provider's token can really do is read back, with a warning when it is wider than needed (Cloudflare and Hetzner can say; where a provider cannot, the page says so); "why is a repository missing?" is answered for the one you name; and Stackstead makes a read-only key for one repository on any Git server. Nine pages are drawn in `v3/`, and the Settings list links each kind.

- `v3/connections.html`: every connection in one table, with what it lets Stackstead do, its state at the last check, what uses it and who connected it; what needs you (a deploy token ending in 2 days, a registry login in 9, a DNS token wider than needed); the four states and how a connection is watched; what is connected elsewhere (backup storages, alert channels).
- `v3/git.html`: the GitHub app and its account, what GitHub granted and why each is needed, read back; the repositories and what builds each; the answer for a repository that is missing; your own Forgejo through a key for one repository; what happens when pushes stop arriving; removing an account, with what stops, what stays and what is yours to undo on GitHub.
- `v3/connect-git.html`: a flow sheet: where the code is, each way saying what it gives; the GitHub app with what it asks for and why, and GitHub tried from outside first; back from GitHub in three endings; another server by a token or a read-only key, tried before saving.
- `v3/registries.html`: the saved logins with what uses each, their state, when they end and the last pull; what happens before ghcr.io's login ends, and the safe ways to replace it; adding a login with help for the registry you picked; the registry on build-01; which login an image uses; removing a login.
- `v3/dns.html`: what the Cloudflare token can do, read back, against what Stackstead needs; the records Stackstead made and their certificates; a change to a record Stackstead did not make, shown and waiting for a yes; the zones the token reaches; disconnecting.
- `v3/cloud.html`: the servers in the Hetzner project, with what each costs a month and what Stackstead may do to it (only what it made); what the connection is for; what the token can do, and that Hetzner allows nothing narrower; disconnecting, which still leaves you billed for what was made.
- `v3/mail.html`: what sends through the mail service and what happens to each without it; the sending domain's records with the missing one to add; recent mail with one not delivered; the sender and a test that explains a failure; disconnecting.
- `v3/tokens.html`: every key in the workspace in one table, personal, deploy and AI clients, with in whose name it acts, what it may do, what it last did and from where, and when it ends; making a deploy token's next one without a gap; a new token with what it may do; what each button does; what happens to keys when their person leaves.
- `v3/connections-states.html`: twenty-seven cases in three columns: is it still working (working, could not check, not working, not checked yet, ends soon, ended, wider than needed, cannot be read back, the replacement refused), Git and registries (uninstalled on GitHub, a repository renamed, no longer given, no push for 40 minutes, GitHub limiting, waiting for an owner, no login for an image, a login that cannot read an image, Docker Hub's limit), and DNS, servers, mail and keys (a record not ours, a zone the token cannot reach, Hetzner refusing a server, a server made and not joined, three ways a test mail fails, a token paused, a token ended while in use).

The sample grew. The GitHub app is the "Harbour & Pine GitHub App" from demo v4, on the harbourpine organisation, with 7 repositories of which 5 are built here; report-builder comes from Kingsley's own Forgejo at code.harbourpine.example through a read-only key; status-page runs from a private image on ghcr.io, built by GitHub Actions. Logins: ghcr.io as harbourpine (by Adaeze, ends 19 November) and Docker Hub as harbourpine (by Kingsley). Cloudflare holds example.com and preview.example, made the 4 records for Customer Portal and its previews, and its token reaches cornerbakery.example and Cloudflare Tunnels too; harbourpine.example is not in Cloudflare. Hetzner Cloud is connected on project harbour-pine since 28 October, when Stackstead made build-01 there (Nuremberg); main-01 and control-01 are in the same project and joined by command. Mail goes through ZeptoMail from stackstead@harbourpine.example, with DMARC missing. Keys: ci-deploy (by Adaeze, ends Thursday 09:00, used by 2 pipelines), tomasz-cli, and the AI clients Claude Code for Kingsley and Cursor for Tomasz. The members page now counts the personal token too.

Decisions made while drawing, for the owner to overrule: "could not check" tells anyone only after 6 hours; a Git connection that stops hearing pushes looks for new commits each minute by itself; a deploy token's next one is made beside the old so CI can swap without a gap; an AI client's key has no end date and ends when its person disconnects it or leaves; a deploy token outlives its maker under its own name; Stackstead may resize and delete only a server it made.

Drawn but not built yet. Built today: Cloudflare with its token tested, the domains it covers, an app domain with a wildcard certificate and the rule never to touch a record it did not make; registry logins tested with an image, matched by address, and pushing builds; one GitHub app for the control server with accounts added per workspace; personal and deploy tokens with an end date, rotate and revoke, and only a fingerprint kept. Not built: a check on a schedule and the four states; warnings before a key ends; reading back what a token can do; the list of what uses a connection; the answer for a missing repository; any Git host but GitHub; the key for one repository; the registry on build-01 as a page; a record change waiting for a yes; the Hetzner connection and making servers; the mail connection, and sending any email; a key's last act, pause, and AI clients in the same list.

## What the references do for the platform's own settings

Compared on 2026-11-15, before anything was proposed or drawn. This is Stackstead itself, not the apps it runs: updating it and its helpers, its own health, what leaves the installation, the dashboard's address, rules for the whole installation, how long things are kept, and the workspace's General page. The control server's page, its backup and rebuilding it are drawn already, and so are people, connections and tokens. Usage and costs is a later version in the design. I read Dokploy's, Coolify's and ServerOS's code and documents. Two studies read every other reference, ServerAvatar included. 291 of their quoted lines were found in the code by a check; the rest sit in documents and key names the check does not read, and each quote in the tables below was checked by hand.

### Updating the panel and its helpers

| Reference | Learning of a version | Before the update | What stops, said | When it fails | Helpers on servers |
|---|---|---|---|---|---|
| Dokploy | "New version available:", "release notes" linked; "Automatically check for new updates" | **It checks its own parts first**: "Checking PostgreSQL and Traefik...", then "Some services are not healthy. You can still proceed with the update." | "You will not be able to use the panel during the update process." | Its own error. No backup, no way back | Traefik's version against the one this release recommends: "Traefik runs a custom image, so Dokploy won't update it." |
| Coolify | A channel: "The versions this instance upgrades to."; a warning for nightly builds: "Back up first and use nightly only on an instance you can rebuild." | **A backup before every update**: "If the backup fails, the update is not installed." | "Any deployments running during the update process will fail." Then the minutes so far: "Large updates can take 10+ minutes." | Where the logs are on the server | Not on a screen |
| ServerOS | No screen. A command that "backs up first, pulls the newest image, and restarts on it." A version can be chosen and is kept | The backup, in the command | Not said | Not said | Rules for each machine: automatic, ask first, or stay on one; a major version always waits; a new daemon that cannot reconnect three times is put back |
| HivePaaS | Stable and beta channels: "Tested releases, for installations people rely on. Recommended." | **What each part will do, shown first**, and a backup ticked by default: "A failed migration is undone from this backup." | "The dashboard and the API stop for a few minutes while HivePaaS updates itself. Your apps keep running." The proxy only when it restarts | The database is put back from the backup. Going back a version is refused: "database changes only run forward." | Part of the plan |
| ServerAvatar | "What's new", "Full release notes" | **Checks that hold the button** ("{passed} of {total} ready"), and a **"Dry run"**: "Nothing was changed. The run shows exactly what a real update would do." | "The panel goes offline for a few minutes while it updates, then restarts. Hosted applications are unaffected." | **Three endings**: "The previous version was restored, so the panel is still working."; "Nothing was changed; this panel already contains that release."; one that "may be in an inconsistent state", with a reference | One server |
| temps | A banner on the channel it follows | Steps named as they run, with each database change | "is unavailable for a few seconds while it restarts. The previous binary is kept alongside the new one so you can roll back by hand." | "The update did not complete." and which version still runs | Not on a screen |
| Zeabur | "has known security problems" with the versions that fix them | A plan to read first | **A length**: "The Kubernetes API stops answering for about 10 seconds. Running apps keep serving."; "Everyone signs in again once the Zeabur replica is replaced." | Only a snapshot taken before | Version skew said per node |
| devpush | A helper is "recommended" or "required", with the feature that needs it | Waits for running work to finish | "Application containers keep running." | **The helper goes back to its old version by itself** if it does not start | Each server by hand, or a daily timer |
| Openship, ZaneOps, Stormkit, CapRover | A banner or a message; Openship marks "Critical", "Recommended" or "Advisory" | None | Openship: "Openship will restart" | Openship: "Update failed" and "Retry" | None |
| Kamal, Dokku | Commands | Dokku: stop apps first when Docker changes too | Dokku says why | None | Kamal: "Upgrade one host at a time" |
| Stackstead today | **Built**: helpers update themselves from the control server in stages, can be paused, and a helper that does not start goes back (demo v4: "A server that is offline updates when it comes back.") | None for the control server | `server-control.html` says it last stopped on 8 September, for 40 minutes, while it was updated | Not designed for the control server | Built |

### Its own health, and what leaves the installation

| Reference | A health page | What it sends home | Turning it off |
|---|---|---|---|
| Dokploy | None found | Not found | Not found |
| Coolify | None | "Anonymous telemetry": "Control installation counting and error reports." Nothing lists what is in them | A switch |
| ServerOS | None in the panel | **Every field listed in its guide**, with what is never sent ("no names, emails, domains, hostnames, IP addresses or workspace names"), a command that shows what would be sent without sending it, and the two other requests it makes and why they stay | One setting |
| ServerAvatar | **"System health"**: "Automated checks that confirm this panel can actually run on the server.", each failed check with its fix ("Jobs are queued but nothing is processing them."), "Copy report"; a local error log with a reference on each failure | Nothing found | Not needed |
| Zeabur | Components installed or missing | **A table of every event and property**, a list of what is never sent, and a mode that prints the exact request instead of sending it | Several ways; one wins over all |
| temps | A doctor on the command line, each check with its fix | Off by default; when on, the fields are printed | Off |
| ZaneOps, CapRover, flynn | None | On by default, said nowhere on a screen | A setting on the server |
| The others | None | None found | None |
| Stackstead today | Not built | Not designed | Not designed |

### The dashboard's address, and rules for the whole installation

| Reference | The address | Who may make an account | Reaching the dashboard | Other rules |
|---|---|---|---|---|
| Dokploy | "If you change the Dokploy Server URL make sure to update your Github Apps to keep the auto-deploy working and preview deployments working." | Invitations | **Closing the port that bypasses the domain**, only once you came in by the domain, with the command to open it again from the server | None |
| Coolify | The full address; "Passkeys are tied to this domain."; a clash with an app's domain lists what breaks | "When disabled, only administrators can create accounts." | "Allowed IPs" for the API and AI clients, with a warning while it is open to everyone | Confirmation for destructive acts; DNS checked before deploys |
| temps | "External URL", and a second public address for callbacks when the dashboard sits behind a VPN | Not found | **"Allowed IPs / CIDRs"** for the dashboard: "Leave empty to allow any source." | "Password login keeps working alongside any SSO provider you add." |
| Stormkit | Separate addresses for the API, the dashboard and previews | **Off, on, or by approval**, with email domains allowed or refused. "Changes will take effect for new users." | Not found | None |
| HivePaaS | A list of the dashboard's own domains | Not read | "Allowed IPs" on each domain | Plain switches that say what they risk: "Such an app has full control of its node" |
| CapRover | **Refuses to change the root domain once HTTPS is on**: "read docs for consequences!" | None | None | A code at sign-in |
| devpush, Peon | None | devpush: "An empty allowlist means no restrictions."; Peon: registration on or off | None | None |
| ServerAvatar | None | An admin creates people | None | "Applies to everyone with an account here." |
| Stackstead today | **Built**: "It works straight after install, before you own a domain."; "Stackstead checks it, gets a certificate and switches over. The current address keeps working and redirects." | Invitations only | Not built | Sign-ins last 14 days; passwords of 12 characters |

### How long things are kept, and the workspace's own page

| Reference | How long things are kept | The workspace's General page |
|---|---|---|
| Dokploy | Not found | Name, and tags |
| Coolify | Not found | Name, description, picture; "Build server fallback"; two-step sign-in for the team |
| ServerOS | Its own nightly backup "keeping the last 14"; log storage in your own database | Logo, name, address ("The address can't be changed yet."), danger zone: "nothing on the machines themselves is touched" |
| temps | "Data retention" for each kind, with **"Retention permanently deletes old data"** and "Rows older than 90 days are permanently deleted." Empty means kept for ever | Not read |
| ServerAvatar | **One sentence and a choice**, with the count and the oldest beside it: "Delete activity log entries older than"; "{entries} entries, oldest from {date}" | None |
| ZaneOps | "Http Log Retention Days": "An empty value means store http logs indefinitely"; the build cache limited "In Bytes" | Name; hand over; delete with the name typed |
| HivePaaS | One form of raw durations for each kind of record ("180d"), on a schedule | Not read |
| windmill | "Audit log retention (days)" with a default of 365, and overrides for each workspace | Not read |
| Openship, Stormkit, Kamal, CapRover | Keep the last N releases or images; "Older versions are pruned to reclaim disk." | Openship: **"Stop every project but keep the workspace"** before deleting |
| Stackstead today | Metrics 30 days (design); Activity a year (drawn); backups by policy (drawn) | `workspaces.html` and `project-settings.html` have parts of it |

What this shows:

- **An update says the panel stops and your apps do not, in nearly every careful reference.** Only Zeabur gives a length, and it is fixed text. Nobody measures how long the last update took on this installation.
- **A backup inside the update exists in two** (Coolify, HivePaaS), and ServerOS's command takes one. HivePaaS alone undoes a failed database change from it. ServerAvatar alone puts the code back by itself, and its own comment admits the database is not.
- **Nobody goes back to the previous version from a screen** after an update that turned out bad. Two refuse it, because database changes run one way.
- **Helpers updated a few servers at a time exist only on the command line** elsewhere (Kamal, rack). Stackstead has it built.
- **A health page with a fix for each check exists in one** (ServerAvatar).
- **What leaves the installation is listed field by field in two** (ServerOS and Zeabur, both in documents). Nobody shows it on a screen, or shows the last report sent.
- **Changing the dashboard's address is a text field almost everywhere.** Dokploy names one thing it breaks, CapRover points to its documents, Stackstead keeps the old address redirecting.
- **How long things are kept is spread over many pages in many units** (days, seconds, bytes, "180d", a count). Nobody shows what each kind takes in disk, or what a shorter time would delete. ServerAvatar comes closest: a sentence, a choice, and how many entries there are now.
- **The workspace's danger zone looks the same everywhere.** Openship adds stopping every project as a step that can be undone.

What each reference adds:

- **Dokploy:** checking the panel's own parts before an update; a port that bypasses the domain, closed only once you came in by the domain, with the command to undo it.
- **Coolify:** a backup before every update that stops the update when it fails; a channel with a plain warning; allowed addresses for the API and AI clients.
- **ServerOS:** the update command that backs up first; what the install sends, field by field, with a way to see it without sending; machine rules for helper updates.
- **HivePaaS:** what each part of the system will do in an update, shown first; the database put back when a change fails; refusing to go back a version, and saying why.
- **ServerAvatar:** a dry run; checks that hold the button; three plain endings of a failed update; a health page with fixes; retention as a sentence with the count beside it.
- **temps:** the steps named as they run; which version still runs after a failure; a warning that shortening a time deletes data; allowed addresses for the dashboard.
- **Zeabur:** a length for the stop; everyone signs in again, said; a table of everything sent and never sent. **devpush:** a helper that waits for running work and goes back by itself. **Stormkit:** account rules with the people they apply to. **Openship:** stopping a whole workspace before deleting it. **windmill:** a workspace can keep things for a different time than the installation.
- **Left out on purpose:** nightly builds and custom image tags; cron lines for when to check or update; uninstalling from a screen (a command, said on the page); usage and costs, which the design puts later; tags; raw tuning switches; a second public address for callbacks.

Five things in the proposal add to the design, so they are the owner's call: the control server is backed up inside every update, and the update goes back by itself, code and database, when it fails its checks; how long Stackstead was away in its last update, measured here, is said before you start the next; how long each kind of history is kept is shown with what it takes in disk, and a shorter time shows what it would delete before you save; what leaves the installation is listed on a screen, field by field, with the last report sent, and nothing is sent until an instance admin says yes; and changing the dashboard's address lists what it touches (the GitHub app, Cloudflare, invitations, sign-ins) before it is done.

The owner agreed ("Yes, draw them", 2026-11-15). So these are now part of the design: the control server is backed up inside every update, and an update that fails its checks goes back by itself, code and database; how long the last update kept Stackstead away, measured here, is said before the next; retention shows what each kind of history takes in disk, and a shorter time shows what it would delete before it is saved; what leaves the installation is listed on a screen, field by field, and the count is not sent until an instance admin says yes; and moving the dashboard to another address lists what it touches before it is done. Six pages and a states sheet are drawn in `v3/`, kept to what the owner's remark about the number of pages asked for, and the Settings list links them.

- `v3/updates.html`: what is in the new version, with its security fix first; what stops and for how long, measured from this installation's past updates, what is held and what keeps running; the updates before; what runs where; the helpers one at a time after the control server, edge-01 in its window; and how updates are taken: ask first, by themselves in a window, or stay on a version.
- `v3/update-flow.html`: a flow sheet: checks, what stops and the backup, with a run that changes nothing; while it is away, step by step; done, with how long it was away; and gone back by itself when its checks fail, with what was lost.
- `v3/platform-rules.html`: the dashboard's address and its certificate; moving to another address, with what is done for you, what breaks (everyone signs in again, and a passkey belongs to its address), what is yours to change on GitHub, and what is not touched; who can reach the dashboard, the API and the helpers, refused if it would shut you out, with the command that opens it again; the rules for accounts; and that removing Stackstead is a command, not a button.
- `v3/retention.html`: every kind of history in one table, with how long it is kept, what it takes on disk, its oldest entry and how fast it grows; a shorter time, not saved yet, saying what it deletes; control-01's disk by part; and a workspace keeping less than the installation.
- `v3/health.html`: Stackstead's own checks, each with what to do; the count for Stackstead's makers, off until an instance admin turns it on; what leaves anyway, and why; and exactly what the count would hold, field by field, with what it never holds.
- `v3/workspace-general.html`: the workspace's name, mark and time zone; what a new project starts with; and switching every project off, handing over, or deleting it once it owns nothing.
- `v3/platform-states.html`: twenty-three cases in three columns: an update (a security fix out, a check holding it, the backup failing, gone back by itself, taking longer, not back after an hour, a helper that did not start, going back, too old to go back), health and what leaves (a stuck queue, a helper behind, the clock off, its own backup late, the count sent, not sent, no check for new versions), and address, rules and keeping (a new address that does not point here, moved and GitHub not changed yet, a rule that would shut you out, a certificate that cannot renew, a shorter time that deletes, less than the minimum, history filling the disk).

The sample grew. Stackstead 0.2.1 was published on Monday 9 November with one security fix; everything runs 0.2.0. Past updates: set up on 0.1.3 on 14 August, 0.1.4 on 26 August (6 minutes away), 0.2.0 on 8 September (40 minutes away, as the control server's page already said). control-01 has a 40 GB disk: 9.2 GB of history (logs 14 days 4.6 GB, numbers 30 days 3.1 GB, deployments the last 50 each 0.9 GB, uptime checks 90 days, closed alerts and activity a year), 2.4 GB for Stackstead and its database, 1.2 GB of its last backups, 27.2 GB free. The older dashboard address is 95-217-14-62.sslip.io. Riverside Dental keeps its logs 7 days. The workspace's time zone is Europe/London; new projects start on main-01, built on build-01. The installation runs 10 services.

Decisions made while drawing, for the owner to overrule: going back is possible until the next update and not after; a version that changes the database a lot always asks, even when updates are taken by themselves; staying on a version still announces security fixes; a helper is updated after the control server, one server at a time, and a server that serves visitors waits for its window; a workspace may keep its history for less time than the installation, never more; activity is kept at least 90 days; narrowing who can reach the dashboard is refused if it would shut out the address you are on; the count sent to Stackstead's makers holds six fields and is off until someone says yes.

Drawn but not built yet. Built today: the dashboard's address and HTTPS with older addresses redirecting; helpers updating themselves in stages and going back when they do not start; invitations only; sign-ins of 14 days and passwords of 12 characters. Not built: updating the control server from a screen, its backup inside the update and going back; measuring how long an update kept it away; the version list and how updates are taken; the retention page and any setting on it; the health checks page; the count and its page; narrowing who can reach the dashboard; moving the address with the list of what it touches; the workspace's time zone and defaults.

## What the references do for getting in and the first run

Compared on 2026-11-15, before anything was proposed or drawn. This is installing Stackstead, making the first account, what the first visit looks like, and then signing in every day: the password, the second step, a forgotten password, a session that ended, and joining from an invitation. Your own account and its devices are drawn already, and so is inviting. I read Dokploy's, Coolify's and ServerOS's code and documents. Two studies read every other reference, ServerAvatar included; 300 of their quoted lines were found in the code by a check, the rest sit in documents the check does not read, and each quote below was checked by hand.

### Installing, and the first account

| Reference | Before it changes anything | While it works, and at the end | Who becomes the administrator, and how strangers are kept out |
|---|---|---|---|
| Dokploy | Not read | Not read | A page to "Setup the server"; the first to register |
| Coolify | Not read | Not read | **A window of time**: "This first account becomes the root user." It can be made only in the first minutes after Coolify starts; when it has closed, a command on the server opens it again |
| ServerOS | The installer checks the server; "Anything in red has to be fixed first; the rest is advice." | A set-up code on the first page: "Only someone who can get into this server has it." "Finishing makes your account and workspace, and closes this installer for good." | The person with the code |
| Zeabur | **A plan first**: "The installer doesn't change the server until you click “Install.”" Checks, and warnings that do not block | **The time, before it starts**: "about 10 to 20 minutes"; "Closing the page doesn't interrupt installation." | **A link that works once**: "Whoever opens it first gets full control of the cluster"; "The link can be used once and expires after 24 hours." |
| HivePaaS | The settings shown back, masked, then "Install HivePaaS with these settings?" | Numbered steps; on failure "Fix what the output above says, then run it again: it picks up where it stopped." At the end, the address and how to sign in | Asked in the installer, so nobody can claim it from outside |
| ServerAvatar | **A dry run** that lists what it would do, then "Run again without --dry-run to install." | On failure, "Nothing on this server was changed." when that is true, and "What to do:" | The first to register. It says so loudly, at the end and at every sign-in on the server: "Until you do, anyone who reaches this address can" "claim the administrator account." |
| ZaneOps | "This script will:" with what it will do, and a yes | Steps marked done; the address at the end | The first visitor makes the first user |
| temps | A checksum checked | In the terminal: "IMPORTANT: Save this password now!"; "This is the only time it will be displayed." | Made in the terminal |
| Dokku, Kamal | Dokku counts down before it removes files | The time it took, at the end; Dokku lists the "Slowest steps" | No panel |
| CapRover | Checks the server | "Please wait at least 60 seconds before trying to access CapRover." | **A fixed default password** |
| Stackstead today | **Built**: the installer adds swap only when the disk has room and says why; checks downloads | **Built**: "Your control server is ready." and "Open this link to create your account (it works once):"; when the certificate is not yet issued it says why and keeps trying | **Built**: a set-up link that works once ("You are the first person here. Create the admin account and your first workspace."), printed again by a command on the server |

### The first visit

| Reference | A guide after the first account | Empty pages | A first deploy |
|---|---|---|---|
| Coolify | "Welcome to Coolify" / "Connect your first server and start deploying in minutes."; this machine, a server you manage, or a cloud provider; "Skip setup" | Not read | Through the guide |
| ServerOS | **"Get set up", five steps that tick themselves**, with "Skip for now" and a way to resume; a welcome that asks what you run and how many servers | Three different empty states for one list (no server, looking, nothing found) | From the library |
| HivePaaS | **A "Get started" card that follows real state**: "Secure the dashboard", "Get the certificate", and why the order: "GitHub sends its webhooks only to a site with a valid certificate: secure the dashboard first." | Not read | Not read |
| ServerAvatar | "Set up your server", with "{done} of {total} recommended installed" and a banner to finish later | "Let's get your first website online"; "Trends appear once a few samples have been collected." | "From idea to a running application", three steps |
| temps | Nine steps that skip what is already done; the place is kept in the browser only | "Get started by setting up a Git provider like GitHub or GitLab" | From the terminal, or a sample |
| Zeabur | "Missing setup" on Home, counted from the cluster: "Without one, Running only means the container started." | "Add one if the app must keep files, such as uploads or a database's data." | "You don't need a Git repository. It takes about five minutes." |
| devpush, CapRover | None | devpush: "No deployments yet." | **A sample app**: devpush points to one in its repository; CapRover ships several to upload |
| Stackstead today | Not built | Empty states on each page | Not built |

### Signing in every day

| Reference | A wrong password, too many tries | The second step | A forgotten password | A session that ended |
|---|---|---|---|---|
| Dokploy | One line; "Your email is not verified. We've sent a new verification link to your email." | Code or backup code: "Lost access to your authenticator app?" | "To reset your password, please contact your administrator." | Not read |
| Coolify | Not read | Code, or "Use a recovery code"; "Not your account?" | "Transactional email is not configured" said on the page | Not read |
| ServerOS | "That doesn’t look like an email address." | Code or recovery code | A link by email | Not read |
| temps | "Invalid email or password." for every cause; "Too many incorrect verification codes. Try again in {} seconds." | **One field takes a code or a recovery code** | "If an account exists" ... "The link expires in 1 hour."; **with no mail**: "Password reset unavailable" | Back to where you were, on the same site only |
| Openship | "Invalid email or password."; "Could not reach the server. Is the API running?" | A switch to a recovery code: "Each code works once."; "This sign-in attempt expired. Sign in again to start a new one." | A 6-digit code instead of a link, so you never leave the tab | Not read |
| HivePaaS | Not found | "Trust this device" | A link | Not read |
| ServerAvatar | "Too many sign-in attempts. Wait a minute, then try again." | None | Made by an admin | **"Your session has expired. Sign in again to pick up where you left off."** |
| Zeabur | Passkeys only | Passkeys | "Reset after a lost device", by an admin | **"Nothing is read or changed until you sign in again."**; "A session ends after 12 hours, or after an hour without use." |
| HivePaaS's sign-in by a provider | The page picks safe words from a code: "No user has the email address you signed in with. Ask an administrator to add you, or sign in another way." | | | |
| Stackstead today | **Built**: sign in; "Forgot your password? An instance admin can give you a password link" | **Built**: "Lost your phone? An instance admin can reset two-step sign-in for you from Settings, People." | **Built**: "Password links work once, within one hour. Ask an instance admin for a new one."; a new password signs every other place out | Not built |

What this shows:

- **Three ways keep a stranger from taking the first account:** asking in the installer (HivePaaS, temps), a link that works once (Zeabur, and Stackstead, built), and a window of minutes (Coolify). Four leave it to the first visitor, and one uses a fixed password. ServerAvatar alone says the danger out loud.
- **Only Zeabur says how long the install takes before it starts.** Two have a run that changes nothing (Zeabur, ServerAvatar). The others tell you at the end, or not at all.
- **A guide that ticks itself from real state exists in four** (ServerOS, HivePaaS, ServerAvatar, Zeabur), and all of them stop at the setup: nobody ticks a first deploy, a first backup or a restore test. temps keeps its place in the browser, so another device starts again.
- **A sample to deploy before your own code** is in documents or files to upload (devpush, CapRover, Zeabur). Nobody offers it from the panel.
- **A wrong password is one vague line everywhere,** which is right before the password is known. Nobody says the real reason (paused, no workspace) after the right password, and nobody says how many tries are left.
- **A session that ended is said kindly in two** (ServerAvatar, Zeabur). Two carry you back to the page you were on. Nobody keeps what you were typing.
- **Without mail, a forgotten password goes to an admin** in most. Stackstead already says who to ask.

What each reference adds:

- **Zeabur:** the time before it starts; a plan that changes nothing; a link that works once for the first account; a session that ended said as a fact with its effect.
- **Coolify:** a window of minutes for the first account, and the command to open it again.
- **ServerOS:** a set-up code only someone on the server has; an installer that closes for good; a guide that ticks itself.
- **HivePaaS:** settings shown back before the install; a run that picks up where it stopped; a guide whose order says why; safe words for a provider's refusal.
- **ServerAvatar:** a dry run; "Nothing on this server was changed."; warning loudly about an unclaimed panel; "pick up where you left off".
- **temps:** one field for a code or a recovery code; a forgotten password with no mail said plainly; going back only to a page on the same site.
- **Openship:** a reset code that keeps you in the tab; "Each code works once." **devpush and CapRover:** a sample app. **Dokku:** the slowest steps named at the end.
- **Left out on purpose:** open sign-up for the first visitor; a fixed first password; a sign-up page for strangers; a product tour; a "what's new" window (the Updates page holds it); signing in by a code sent by email; seeing the panel as someone else.

Five things in the proposal add to the design, so they are the owner's call: the installer says how long it will take before it changes anything, and can run once without changing anything; the first visit has a guide on Home that ticks itself from real data, through a first deploy, a first backup and a restore test, and someone else invited, the same on any device; a sample app can be deployed from the guide in one click, to see a deploy before your own code; after the right password, a sign-in that cannot go on says why (paused, no workspace, two-step required), and before it, how many tries remain before a short pause; and a sign-in that ended brings you back to the same page with what you were typing kept.

The owner agreed ("Yes, draw them", then "ok" under the five, 2026-11-15). So these are now part of the design: the installer says how long it will take before it changes anything, and can run once without changing anything; the first visit has a guide on Home that ticks itself from real data through a first deploy, a first backup, a restore test and a second person, the same on any device; a sample app can be deployed from the guide in one click; after the right password, a sign-in that cannot go on says why, and before it, how many tries remain before a pause; and a sign-in that ended brings you back to the same page with what you were typing. Four files are drawn in `v3/`, as proposed.

- `v3/signing-in.html`: a flow sheet: the password, vague about the cause and plain about the pause to come; the second step, with how long a sign-in lasts and who can help with a lost phone; the right password and still no way in, with the real reason and who can change it; and back after a sign-in ended, to the same page with the unsaved value put back.
- `v3/install-flow.html`: a flow sheet: the installer's checks, what it will change and how long it will take, then one yes; a run with `--check` that changes nothing and lists the steps; the end, with each step's time and the link that works once; and the set-up page that link opens.
- `v3/home-first.html`: Home on the first day: one sentence; the guide of seven steps, three ticked from real data, one running, each with its one action; a sample app to try a deploy first; and what can wait.
- `v3/getting-in-states.html`: twenty-one cases in three columns: installing (a check failed, too small, stopped half-way, no free certificate yet, not claimed yet, the link was used, installed before), the first days (the first deploy failed, ticked elsewhere, a step undone, hidden, all done, the sample app), and signing in (paused for 15 minutes, the code refused, a paused account, two-step needed now, forgotten with mail and without, the link used, signed out elsewhere).

The sample grew. The installer is shown on 14 August, Stackstead 0.1.3, on control-01 (Debian 12, 2 CPU, 4 GB, 40 GB), finishing in 2 minutes 23 seconds with a 2 GB swap file; the first-day Home is that afternoon: Kingsley's account at 14:02, edge-01 joined at 14:20, GitHub connected, portal-web's first deploy running. The first-day Home takes the shell's usual alert and approval counts away.

Decisions made while drawing, for the owner to overrule: the pause after wrong passwords is 15 minutes for that address only; a paused account and "not in any workspace" are said only after the right password and code; what was typed is kept only in that browser, only until the next sign-in, and never a secret value; the guide has seven steps and leaves Home a week after the last; a step can open again when what ticked it is undone; the sample app runs on the first server and is deleted with everything it made in one step; an unclaimed install says so at every sign-in on the server.

Drawn but not built yet. Built today: the installer, with swap added only when the disk has room, checked downloads, and the link that works once at the end; the set-up page with the account and the first workspace; signing in; the two-step page with who can help with a lost phone; password links from an instance admin; the invited person's page. Not built: the installer's time and its run that changes nothing; the guide on Home and its steps ticking from real data; the sample app; tries left and the reason after the right password; coming back to the same page with what was typed; the reminder on the server while the install is unclaimed.

## What the references do for the assistant: approvals, the AI provider, and AI clients

Compared on 2026-11-15, before anything was proposed or drawn. This is the assistant inside Stackstead, the approvals around what it and outside AI clients want to do, the AI provider it runs on, and AI clients such as Claude Code connecting over MCP. API tokens are drawn already. I read Dokploy's, Coolify's and ServerOS's code. Two studies read every other reference, ServerAvatar included; 193 of their 207 quoted lines were found in the code by a check (the rest are the helpers own summary phrases and a few lines split in the code), and each quote below was checked by hand.

### The assistant inside the panel, and what it may do

| Reference | Where it is, and what it says it can do | What it does alone, and what waits | How a change and a fix are shown | Honesty, history, cost |
|---|---|---|---|---|
| Dokploy | **One job**: an "AI Assistant" that writes a Compose template in three steps ("Describe Your Needs", "Choose a Variant", "Review and Finalize") | Nothing runs; you create the result | The template, to review | "AI features are not enabled" when off |
| Coolify | No assistant | | | |
| ServerOS | **"Ask AI", a side panel**: "Ask a question, or tell me what to do: deploy an app, set up a workflow, look into a problem. You watch me work, and every change waits for your approval." It can follow you: "the page goes where Ask AI works" | **Every change waits.** "Approve all in this chat" covers only "any other change in this chat that can be undone" | "Ask AI wants to make this change."; "This can’t be undone. Check it before you approve." **Fixes**: at most four steps of six allowed kinds, with "How sure" and "What it read"; "Runs as you, one step at a time. It stops if a step fails."; the second step is needed to approve | **"Changes wait for your approval. Answers can be wrong."** A count of messages an hour |
| temps | **A page, a side panel from "Ask AI about this", and "Fix with AI" and "Diagnose" on each problem.** "The assistant works out the steps and uses the same API as this console, with your own permissions." | A switch: "Off: changes run straight away. On: each change waits for your approval. Deletions always ask." | **A platform change as a table of its settings, secrets hidden**; "Approve & run" or "Deny", with an optional reason; a plan to approve or reject. Secrets it needs go round the model: "It is not sent to the assistant or the AI provider" | **"What this chat has cost"**, "An estimate from each model's published price"; long chats summarised, and it says so. No line that answers can be wrong |
| windmill | A chat beside the editor, with starter questions about your own workspace ("What can I run here?") | **Two controls**: what the chat may do ("Reads and runs. No changes.", "Proposes a plan first.", "Edits, tests and deploys.") and what needs a yes ("Ask permission", "Auto-accept edits", and a third with a red warning) | **Buttons named after the act**: "Run", "Deploy", "Delete", "Roll back". Code changes as a diff, with "Accept all" and "Reject all". **"Revert" undoes in one step**, for flows and apps only | Cost by model, with a note that models with no rate set are not counted; "Free Windmill AI used up" |
| Peon | Its own page, with "Why did the last deploy fail?" and two other starters | **Everything that is not a read waits** for Approve or Deny | A summary of the input | Secrets taken out of what is stored, said nowhere |
| Openship | No assistant. Its activity log names changes that came from an AI client ("AI assistant", "Came from") | | | |
| The others | No assistant | | | |
| Stackstead today | **Not built.** The design: one action layer for the dashboard, the assistant and AI clients; each action has a risk (safe, low, medium, high, and never by AI: "delete anything, spend money, add servers, change billing") and a way to undo; three modes, the default "Fix safe things, ask for the rest"; "Secrets are never sent to any model."; receipts: "Looked at 4 things, read only"; "Explain", "Investigate with AI" and "Debug with AI" where problems are | **Designed**: an approvals queue showing "why, the exact diff or commands, the effect, how to undo it, and a risk badge"; approve, decline or ask; a proposal from an AI client labelled with the client and the person | Demo v4: "What changes", "Exactly what will run", "Checking the result", a typed confirmation for high risk | **Designed**: a monthly spending cap that pauses the assistant |

### The AI provider, and AI clients from outside

| Reference | The AI provider | Letting an AI client in | What it may do, and who says yes | The list of clients, and the record |
|---|---|---|---|---|
| Dokploy | Your own key and address, a model from a list or typed, "Test Connection"; providers an organisation defines for everyone | None | | |
| Coolify | None | **An MCP server**, switched on for the installation and for each team; clients sign in with API tokens | The token's abilities ("Requires deploy ability."); stopping needs a confirm flag; a help tool lists what the token can use | Deployments started over MCP are marked "MCP", and the audit log can be filtered by it |
| ServerOS | **"Run the agents on your own account. Your logs and code go to your provider, and the usage is yours."**; "Checked with :name before it’s saved, then kept encrypted." | A warning to agree to first: "A connected app has your role here, so it can stop services, redeploy, reboot or remove machines."; OAuth or a key | The person's role | "Keys and connected apps" with revoke; "Recent activity" of every call; a monthly meter of AI tool calls |
| Openship | None | **OAuth in the browser: "No token to copy."** A consent page with templates ("Coding agent", "Read-only", "Full account access"), "Will be able to" and "Will not be able to", "You can only grant access you already hold yourself." and **"Read-only still exposes secrets the client can reach"** | Chosen at consent; widening later takes two presses: "The agent will act with your full access, effective immediately." | **A row for each client**: when authorised, last used, how many calls, "Edit access", "Activity", disconnect. Reads and refusals are recorded too; arguments never, because they hold secrets |
| temps | Your OpenRouter key; the model chosen for each chat | Off by default: "a fresh install never exposes the MCP endpoint until an admin turns it on here." A wizard writes each client's settings and makes a key | **Read only unless writes are allowed**; a write is proposed, then confirmed in the client's chat: "Tokens expire after 5 minutes and are single-use." | A deploy over MCP is recorded |
| HivePaaS | None | A switch: "While it is off, the endpoint answers 404, whatever key is sent."; a key to read, or a key that can change, with a warning | **"It changes nothing unless changes are allowed below, and then only a change planned first and applied once you agree."** Nothing is ever deleted | **"Recent calls"** on the same page: time, person, tool, and "Answered" or "Refused" |
| devpush, windmill, Stormkit, Peon | Peon: a key for each workspace | OAuth in the browser (devpush, windmill), or a key | Projects or workspaces, and a level, chosen at consent; windmill shows the exact tools; a read-only key; Peon: the person's role | devpush: "Connected apps" with expiry and revoke |
| Stackstead today | **Not built.** The design: your own key, Anthropic first, then any OpenAI-compatible address and local models; a model for the workspace; a monthly cap | **Not built.** The design: `/mcp`, OAuth in the browser or a scoped key | The design: "look only / look plus safe actions / everything with risky asking" | The design: recent calls with "time, client, person, tool, target and result (answered / waiting for approval / refused)" |

What this shows:

- **An assistant inside the panel exists in four** (ServerOS, temps, windmill, Peon), and Dokploy has one narrow job. All four agree: reads are free and changes wait. They differ on what can skip the wait, from nothing (Peon) to a mode with a red warning (windmill).
- **Only ServerOS says answers can be wrong,** and only ServerOS shows what the assistant read before a fix and how sure it is. Stackstead's design asks for both.
- **A change is shown as its settings (temps), as a diff (windmill), or as steps (ServerOS).** Nobody runs it first in a mode that changes nothing and shows the result.
- **Undoing what the assistant did** is one step only for windmill's flows and apps. Nobody undoes everything a conversation changed.
- **Every approval is given by the person chatting.** Nobody sends a risky change to someone else to approve.
- **AI clients from outside are let in by seven.** The best (Openship) asks in the browser, with templates and a can and cannot list, and keeps a row for each client. **A dangerous call from an outside client is approved inside the client's chat** (temps, HivePaaS), never in the panel, and the person is not told when a client acts in their name.
- **Cost:** temps shows it for each chat, windmill for each model, ServerOS counts calls a month. Nobody caps the assistant's own spending; Stackstead's design does.

What each reference adds:

- **ServerOS:** "Answers can be wrong" said; "How sure" and "What it read" on a fix; a closed list of what a fix may do; approve all only for what can be undone; the second step needed to approve; a warning before an AI client is let in.
- **temps:** the assistant beside the page you are on; a change shown as its settings, secrets hidden; secrets the assistant needs given around the model; the cost of each chat; deletions always ask; outside clients read only until writes are allowed.
- **windmill:** what the chat may do apart from what needs a yes; buttons named after the act; undo in one step; cost that admits what it does not count.
- **Openship:** consent in the browser with templates, a can and cannot list, and a warning that reading still sees secrets; a row for each client with its calls; reads and refusals recorded, arguments never.
- **HivePaaS:** a change planned first and applied once agreed; nothing ever deleted by an AI client; recent calls on the same page. **Coolify:** a help tool that says what this token can use; MCP marked on deployments and in the audit log. **Peon:** everything but a read waits. **Dokploy:** providers an organisation defines for everyone.
- **Left out on purpose:** a mode that skips every approval; the assistant writing and merging code in your repository; a hosted AI of our own; templates generated by the assistant (templates wait, issue #192); the assistant opening a shell.

Five things in the proposal add to the design, so they are the owner's call: before a change runs, a run that changes nothing shows what would happen, beside what the assistant read; a risky change can be sent to another owner or admin to approve, and a change to production data needs two people; a dangerous call from an outside AI client waits in the panel for a yes, and the person it acts for is told; everything one conversation changed can be undone in one step; and each conversation and each AI client shows what it has cost, beside the monthly cap.

The owner agreed ("Yes, draw them", 2026-11-15). So these are now part of the design: before a change runs, a run that changes nothing shows what would happen, beside what the assistant read; a risky change can be sent to another owner or admin, and a change to production data needs two people, never the one who asked; a dangerous call from an outside AI client waits in Stackstead's approvals, not in the client's chat, and the person it acts for is told; everything one conversation changed can be undone in one step; and each conversation shows what it cost, beside the monthly cap. Five files are drawn in `v3/`, and "Approvals & AI" in the sidebar opens them.

- `v3/approvals.html`: one list of what waits, from the assistant, from AI clients and from the assistant on its own; each with why, exactly what will run, what the run that changes nothing found, how to undo it, and who may say yes, with "Send to someone else" and two steps for production data; what was decided lately, with undo; and who says yes for each kind.
- `v3/assistant.html`: one conversation: the question, the answer, what it read with secret values hidden, the change it proposed and where it waits, a follow-up; what the conversation changed and "Undo all of it"; what it cost; and "Answers can be wrong."
- `v3/ai-settings.html`: how much it does alone, in the design's three modes; what each kind of act needs in the chosen mode, from "done, then told" to "refused"; the AI provider and models; spending against the monthly cap; and what it may see, what only on request, and what is never sent.
- `v3/ai-clients.html`: each AI client with its person, what it may do, its last calls and how many this month; recent calls with what was asked and how each ended; and connecting one in the browser with what it will and will not be able to do.
- `v3/assistant-states.html`: twenty cases in three columns: a proposal (the try failed, waiting for the second person, sent to someone else, outdated, declined, done and undone, approval needs the second step), the assistant (not sure, undo all of it, one part cannot be undone, the provider refused the key, the cap reached, asked for a secret, never by AI), and AI clients (waiting in the panel, refused, outside its projects, paused, its person left, many calls).

The sample grew. Three changes wait at 22:41: Cursor, for Tomasz, asks to run 8c41f0e's two database changes on orders-db (needs two of Kingsley and Adaeze; the release is building and waits); the assistant, asked by Kingsley "Why is booking-api slow?" at 22:18, proposes 1.5 GB of memory for booking-api (930 MB of 1 GB used since 21:30, slowest replies 180 ms to 920 ms); and the assistant on its own found 14.6 GB to free on edge-01 (build cache 11.2 GB and 9 unused images 3.4 GB, the clean-up the server pages already held). Lately: the assistant restarted automations on its own at 18:05; Claude Code's request to delete pr-138's database was refused; Adaeze approved a certificate renewal yesterday. The assistant runs on Anthropic with Kingsley's key, claude-opus-5-5, and claude-haiku-5-5 for "Explain"; $11.80 of a $40 monthly cap; the conversation cost $0.14. Claude Code made 212 calls this month and Cursor 96; both run on their own AI, so they cost nothing on Stackstead's key.

Decisions made while drawing, for the owner to overrule: "Fix safe things, ask for the rest" stays the default; a small act such as a clean-up asks an owner or admin; a change waits for anyone allowed to make it; production data needs two people and never the one whose assistant or client asked; an approval to production asks for the approver's second step; an outside client's call is told to wait, not refused; a request to delete is refused before it reaches anyone; a proposal is tried again if what it changes moved meanwhile; a client can be paused without disconnecting it; a client's access ends with its person and the row stays 30 days; an unusual number of calls tells the person, without stopping them; a conversation keeps the secret it is given only for that change, and the provider never sees it.

Drawn but not built yet: all of it. Nothing of the assistant, the approvals, the AI provider or AI clients is built. The design (5.10) covers the action layer with risk and undo, the three modes, the approvals queue, secrets never sent, receipts, the entry points, the providers and the cap, and MCP with OAuth and recent calls. Beyond the design, these pages add the five additions above.

## What the references do for search and the New menu

Compared on 2026-11-16, before anything was proposed or drawn. This is the search that opens from anywhere (the "Find anything" button and Ctrl K in the sidebar) and the "New" button under it. Both are in the frame since attempt 2 but were never drawn. I read Dokploy's, Coolify's and ServerOS's code, and Stackstead's design, demo v4 and built dashboard. Two studies read every other reference, ServerAvatar included; all 66 of their quoted lines were found in the code by a check.

### Search from anywhere

| Reference | How it opens | What it finds | With nothing typed, and with nothing found | Actions from it |
|---|---|---|---|---|
| Dokploy | Ctrl or Cmd J, with **no button to show it exists**; Ctrl K only puts the cursor in a page's own filter | "Search projects or settings": projects, services with their state, a hidden list of pages; Monitoring only with the right to see it | Every project and service; with no match, **"No projects added yet. Click on Create project."**, even when there are projects | None |
| Coolify | "⌘K" or "Ctrl+K" by computer, and "/"; Tab switches to "This page" | "Search resources, paths, everything (type new for create)...": apps by name, **address** and id, services, every kind of database, servers by name and **IP**, projects, environments, about thirty pages with other words for each ("notifications alerts email discord telegram slack pushover"); pages hidden without the right; kept 5 minutes | "No results found"; "Nothing on this page" | **Typing "new" creates**: "new postgres", "new server", "new compose", then "Select server", "Select project", "Select environment" in the box |
| ServerOS | Cmd or Ctrl K; "Search (⌘K)" in the sidebar, beside "Ask AI (⌘J)" | Machines by name or **IP**, services with "name · machine", monitors by address, workflows with On or Off, five of each, from 2 letters; pages; workspaces | Pages and workspaces; "Nothing matches “:query”." | **"Search logs for “:needle”"** for any 2 letters; "New monitor", "New workflow" |
| ZaneOps | Ctrl or Cmd K, a "Command palette" button | "Search pages, resources, actions...": projects, services, environments, five of each, production first, **only what you may reach** | Pages; "No results"; "Searching..." | `>` for actions; **Tab on a service shows its actions** ("Deploy Service", "Start Service", "Stop Service", which run at once); opens already set to the service on screen; Escape steps back before it closes |
| Zeabur | Cmd or Ctrl K, "Search" in the sidebar | "Jump to a project, service, replica, or domain"; services with a state dot; every word must match | **"Recent"**, the last 5 places; "Nothing found." | **"Open logs of ${name}"**, "Edit variables of ${name}", "Deploy an image in ${project}", for the service on screen and for one the words name |
| temps | Cmd or Ctrl K, "Find…" (always shows ⌘K, also on Windows) | "Search projects, services, settings, and tools…"; about fifteen pages inside every project without opening it; ranked by the name, then **how often and how lately you opened it** | **"Suggested searches"** made from your own projects; "No results found." | Only the theme |
| windmill | Ctrl or Cmd K | One box with signs: `>` "Search across completed runs", `#` "Search scripts/flows/apps based on content", `!` the service's own logs ("Service logs are only available to superadmins"); pages you may not open are greyed | With no match, it offers to ask the AI | Go to |
| Peon | Cmd or Ctrl K, no button | "Search or jump to…": twelve fixed pages | "No results found." | None |
| ServerAvatar | No search from anywhere. A switcher of applications: "Showing {shown} of {total} · type to search"; **switching keeps you on the same section** of the other app | Applications only, asked 250 ms after the last key | "No application matches “{query}”." | None |
| Reguant | A box on the apps page only | "Search applications by name, repo, or domain..." | "Create a new deployment or refine your search input." | None |
| Openship, HivePaaS, Stormkit, devpush, seelf, shokku, RootPanel, CapRover | None; a filter on a page at most | | | |
| Dokku, Deis, Flynn, piku, Peas, Convox, Kamal, Capistrano | Command line: a list of apps, no filter; Deis lists "applications visible to the current user"; a wrong command: "Found no matching command, try 'deis help'" | | | |
| Stackstead today | **Not built**: the dashboard has no search. The design: "Ctrl/Cmd+K palette: search resources, pages and individual settings; `>` for actions." Demo v4 draws it as "Find anything": "Search apps, servers, settings, or an action..."; groups Apps, Databases, Servers, Pages, Settings (each setting with where it lives), Actions (deploy booking-api, add a server, run all backups now, switch workspace, ask the assistant); "No matches. Try a server, app or setting name." | | | |

### The New menu

| Reference | Where | What it offers | When it cannot |
|---|---|---|---|
| Dokploy | Inside an environment only: "Create Service", a list headed "Actions" | Application, Database, Compose, Template, AI Assistant, Import; "No services added yet. Click on Create Service." | |
| Coolify | In the search box ("type new for create"), and a button on each page | Project, server, team, storage, keys, Git sources, every kind of app and database; then which server, project and environment | "No servers available", "No projects available" |
| ServerOS | A button on each page: "Connect machine", "Deploy a service" (a library with "Search services", "All services", "Your own code") | | |
| ZaneOps | Inside an environment: "New" with "Service" and "Compose Stack"; "New project" on the list | "From Git provider", "From public Git repo URL", "From Docker Image" | Actions in search are kept to roles |
| Zeabur | Inside a project: "New", and "New in ${project}" in its sidebar; "New project" on the list | "Docker image", "Deploy from Git", "Upload a folder", "Docker Compose", "App template", each database, "Object storage"; "Advanced": "From YAML…" | **"Install ${names} first"**, opening the steps; someone who may only look sees it closed, with the role that opens it |
| windmill | "New" on the home list | Script, Flow, apps, "AI agent" and more; imports in one submenu (**"Import a hub project"**); **a short description of the option under the pointer** | Options kept to what your role may make |
| Openship | **One button in the sidebar, "New Project"**, the only reference with one there | A library: "Deploy an app or import your own project." | In the mail part it becomes "Add mailbox", hidden until a mail server exists |
| HivePaaS | On the page: "New Project" ("Empty project", "From Docker Compose"); in a project "New App", "New Function", "New From" | | **Shown but not usable** without the right to change |
| ServerAvatar | A button on each page: "Create application", "Create a database" | "Pick an app, then fill in a few details." | **Not usable, with why**: "Your role does not include Application with Manage access. Ask an administrator to grant it." (its dashboard hides it instead) |
| seelf, temps, devpush, Stormkit, shokku, Reguant, Peon | A button on each page, or the last line of a switcher ("New service", "Add new project") | | seelf: "No targets found", with a link to make one first |
| The command-line tools | One create command for each kind (`apps:create`); Deis, Convox and Peas take the name from the folder or the Git remote; Dokku and piku make the app on the first push | | Dokku: "Re-enable app auto-creation or create an app with 'dokku apps:create %s'" |
| Stackstead today | **Not built.** The v3 frame has a "New" button in the sidebar, never opened. Pages to create things are drawn: `new-project.html`, `new-service.html`, `new-database.html`, `add-server.html`, `add-domain.html`, `invite.html`, `add-check.html`, `add-channel.html`, `connect-git.html` | | |

What this shows:

- **Eight of twenty-five have search from anywhere.** It is how you get somewhere: everyone finds projects and services, and several find pages. **Only Coolify and ServerOS find a server by its IP, only Coolify and Zeabur find an address, and nobody finds a deployment by its commit or message, a person, or a variable's name.**
- **With nothing typed** most show a fixed list. Zeabur shows the last places you were, temps suggests searches made from your own things. **Nobody shows what is waiting for you.**
- **Doing something from search** exists in four (Coolify, ServerOS, ZaneOps, Zeabur): Zeabur's "Open logs of" and ZaneOps's actions for a chosen service are the best. **ZaneOps deploys and stops straight from the box, with no check.** Nobody sends a risky act to its usual confirmation.
- **When nothing is found,** only ServerOS offers to look in the logs and only windmill offers to ask the AI. Nobody says why something you may not see is missing.
- **Nobody has a New menu that works everywhere.** It is a button on each page, or a list inside one project. Openship's sidebar button is the nearest, and it only makes projects. Coolify alone creates from search.
- **When you cannot make something,** ServerAvatar and Zeabur say why (the role, or what to install first), HivePaaS shows it unusable without a reason, and the rest hide it.
- **Dokploy hides its search** behind a key nobody is told about, and tells you to create a project when nothing matches.

What each reference adds:

- **Coolify:** addresses, IPs and ids searchable; other words for each page; "This page" with Tab; creating from search with the server and project asked in the box.
- **ServerOS:** "Search logs for" what you typed; five of each kind; the shortcut beside the assistant's.
- **ZaneOps:** Tab on a result shows what you can do to it; opens set to what is on screen; Escape steps back; results kept to what you may reach, on the server too.
- **Zeabur:** the last 5 places; a state dot on each service; verbs for a service the words name; "Install first" in the New menu; the role that opens a closed item.
- **temps:** suggested searches from your own things; ranked by how often and how lately; pages inside every project. **windmill:** signs in one box for other kinds of search; ask the AI when nothing is found; a description of each New option; imports grouped.
- **ServerAvatar:** "Showing {shown} of {total} · type to search"; switching keeps the section; a pause before asking the server; a create button that says which right is missing. **seelf:** a link to make what is missing first.
- **Left out on purpose:** searching inside variable values or secrets; deleting from search; a search of the documentation (Stackstead has none yet); creating a workspace or a team from New, which stays in Settings.

Five things in the proposal add to the design, so they are the owner's call: search finds deployments by commit or message, addresses, servers by IP, people and variable names (never values); with nothing typed, what waits for you comes first, then the last 5 places; Tab on a result shows what you can do to it, a risky act opens its usual check and deleting is never offered; when nothing is found, it offers to search the logs and to ask the assistant; and one New menu works from anywhere, puts first what fits the page, and greys what you cannot make with the reason.

The owner agreed ("Yes, draw them", 2026-11-16). So these five are now part of the design. Two sheets are drawn in `v3/`, and the sidebar's "Find anything" and "New" open them.

- `v3/search.html`: the search box in four moments: nothing typed (waiting for you, then recent); typing "booking" (services, addresses, deployments, a scheduled job and a status page part, five of each, and "Search logs for"); booking-api chosen with Tab (go to Logs, Metrics, Variables, Deployments; Deploy and Go back open their own pages; Restart asks first, drawn open; ask the assistant); nothing found (what it looked through, search the logs, ask the assistant). Then eight cases: still looking, a commit or an IP, variable names, on a page, more than five, no answer, not yours to see, not yours to do.
- `v3/new-menu.html`: the menu on Home (four groups: run something, around it, the platform, bring in, each with one line), inside Customer Portal (what goes in the project first, the rest one line away), and on Servers as Tomasz (Server, Project and Person greyed with who can, and a way to ask). Then six cases: no server yet, no Git, servers full, a viewer, no mail, on a service.

The sample grew a little: a deployment 3f9b2e1 "Show booking times in the visitor's zone" on 3 November; "card declined" as a search that finds nothing.

Decisions made while drawing, for the owner to overrule: the shortcut is Ctrl K, shown as ⌘K on a Mac; search starts at 2 letters after a short pause; five of each kind, then "more" in the same box; a commit, an IP or an address typed in full opens its thing at once; the service on screen comes first and starts chosen; Esc steps back before it closes; Restart asks inside the box, Deploy and going back open their own pages, and rename and delete stay in the Danger zone; things in projects you are not in never show, and nothing says they exist; a greyed item names who can and offers to ask; only owners import; typing "new" in search offers the New menu.

Drawn but not built yet: all of it. The built dashboard has no search and no New menu. The design has a Ctrl/Cmd+K palette for resources, pages and settings with `>` for actions; demo v4 drew it. Beyond the design, these sheets add the five additions above and the New menu itself.

## What the references do for moving in: a Compose file, another panel, and what already runs

Compared on 2026-11-16, before anything was proposed or drawn. This is bringing in what a person already has: a Compose file, a whole Dokploy, and apps already running on a server that Stackstead did not start. I read Dokploy's, Coolify's and ServerOS's code, and Stackstead's design, Phase 2 plan and built code. Two studies read every other reference, ServerAvatar included; all 93 of their quoted lines were found in the code by a check.

### A Compose file

| Reference | What it becomes | What it says about what it could not take | Before anything runs | Afterwards |
|---|---|---|---|---|
| Dokploy | **One "compose" thing**, its file in an editor. "Import Compose" takes only Dokploy's own export: "Paste your base64-encoded compose export here..." | Nothing | "Review the template information before importing": the file, domains, mounts | Edited as a file |
| Coolify | **One stack**, "Create a multi-container service directly from a Compose file."; databases recognised by their image | Only that the file has at least one service | None | The file stays in charge |
| ZaneOps | One stack, a card for each service | Refuses with a reason ("Build from source is not supported."); **adds its own networks, labels and policies without saying so**, shown read-only as "Computed stack file contents" | None: "Create New Stack", then "Deploy Now" | Edits wait as pending changes. Also "From Dokploy template", "Not all Dokploy templates are compatible with ZaneOps." |
| Zeabur | **Each service its own**, and "Zeabur doesn't keep the file: once imported, the services are edited like any other." | **One line for each thing left out, with why and what to do**: "privileged is left out: a container doesn't get full access to the node."; "Not created: it has no image, only build:. Deploy it from Git instead." | "You review the objects before anything is created."; "The text changed. Read the file again to review it."; what it reads, said for each service ("Starts once ${names} accept connections") | A database image can become a managed one, honestly: "Data isn't copied." |
| HivePaaS | **Each service an app**: "Each service becomes an app of the env you choose, reached by the same name; nothing the project has is changed." | Graded: blocked, fixable, warning, skipped; "Left out:" for each service; **"Change the passwords it gives: they are the example's, known to anybody."** | "Nothing is created until you confirm"; a plan that goes stale: "Something changed on this installation since the plan was made, and so did the plan." | Secrets "Kept as secrets of the app"; a clashing name: "Create it under another key" |
| ServerAvatar | **One app**: "Runs the compose file you provided." | **Refused with the reason, before anything is written**: "runs privileged, which gives it the whole host."; "Use a published image instead."; which port to serve when several are published | "Ports open on this server only, and folders stay inside this application's folder." | **A new file that will not start is put back**: "If the new file won't start, the panel puts the previous one back." |
| Openship | "Service stack" or "Single app", from the repository | | Changes as a diff: "Removed services stop during deployment; their persistent data is kept." | A deploy with failed services: "Keep it and fix them later, or reject it to restore the previous version." |
| CapRover | Each service its own app, in `depends_on` order | **Keys it does not read are dropped silently**, only logged "so that we can track what to add next" | Steps as it goes ("Parsing the template") | A failure leaves what was made |
| seelf, Peon, temps | One thing: the file as it is ("Run compose check" in temps tests it without deploying) | Nothing | None | |
| The others | No Compose; Dokku and Deis read Heroku's files, with "not all Heroku functionality is supported by Dokku." | | | |
| Stackstead today | **Built** (Phase 2): "Each service in the file becomes a Stackstead service. Everything is staged: nothing runs until the first deploy."; a database can become a managed one ("Copy your data in after the import."); small files it mounts | **Each note in plain words**: a network "dropped. Every environment has its own private network, where services reach each other by name."; an unnamed volume "was given the name … so its data is kept"; a published port "open to the internet"; `depends_on` does not order starts; `build:` reported | "Check the file", a report; "Values never appear in this report." | "Import the Compose file again" "stages only the differences. Variables are never overwritten." |

### Another panel, and what already runs

| Reference | Bringing in from another panel | Taking over what already runs on a server | Copying data, and the switch | Letting go |
|---|---|---|---|---|
| Dokploy, Coolify | None | None | | |
| ServerOS | None | **"Connect a machine and everything already running on it shows up here: apps, sites, databases, workers."**; Compose projects grouped as "Compose stack"; **"Adopting changes nothing about the service itself."**; backups only after: "Deploy or adopt one first." | Adopted in place, nothing copied | Removing an adopted one stops only its container; "Its volumes are kept unless you choose otherwise, and folders it uses on the machine are never touched." |
| ServerAvatar | None | **"Server Sync"**: "Find applications, users and settings that already exist on this server but aren't in the panel yet, then add them."; "Nothing has been changed on your server."; a confidence for each find ("Best guess"); **a reason for each one skipped**; an order ("Sync system users first, then run this again."); things made outside labelled "Added by hand" | In place; "Finish moving from the old agent" retires the old one | "added items must be removed one by one." |
| temps | **The widest: Coolify, Dokploy, CapRover, Portainer, Kamal, Kubernetes**, "Select import source", find, "Review import plan", with a dry run; each item graded, down to data that may be lost; gaps named ("Enable 'public port' on these databases in Coolify before migrating") | | Databases on a page of their own, "Copy a database from another server into this service.", "Replace the database if it holds data", "All or nothing"; **DNS left to you** | None |
| Openship | None | **"Inspect this server's running apps and adopt them into Openship."**; "Take over reuses the existing volume in place. Copy duplicates it" | **"Plan for downtime."** while data is copied; "Awaiting cutover"; "Removing original containers requires your approval."; on failure "Remove copied data from target", "Rolled back" | "For migrations only. Remove the connection when you're done." |
| Zeabur | None | Kubernetes namespaces: "Adds the project label to the namespace. Nothing in it changes."; "Made outside Zeabur. Change it where it was made." | | **"Stop showing as a project"**: "Nothing in it is deleted." |
| Flynn, Convox | One app exported and imported elsewhere, with its database ("Create a new application using exported configuration and data."); the old one keeps running; old routes only when asked | | | |
| Dokku, CapRover | A whole server's files carried over; "all datastores should be individually started and checked for data integrity", by you | | | |
| The others | None | Shokku lists Dokku's apps as they are | | |
| Stackstead today | **Designed, not built**: Dokploy first, read-only with an API key; a helper on each Dokploy server in a mode that only reads volumes and dumps databases; scan, a mapping with notes, unused volumes left behind; copy; run on temporary addresses; **switch per service**; Dokploy untouched until you remove it. Later: Coolify, CapRover, Compose, a WordPress server | **Not designed**: the server page shows containers that are not Stackstead's and leaves them alone | Designed: databases by dump and restore, volumes streamed | Not designed |

What this shows:

- **A Compose file is turned into separate services by five** (Zeabur, HivePaaS, CapRover, Openship's stack mode, Stackstead as built). Dokploy, Coolify, ZaneOps, ServerAvatar, seelf and Peon keep the stack as one thing.
- **Saying what was not taken** is done well by Zeabur, HivePaaS, ServerAvatar and Stackstead's built import. ZaneOps changes the file without saying so, and CapRover drops keys silently. Only HivePaaS warns that example passwords are known to everybody.
- **Bringing in a whole other panel** exists only in temps, and it leaves DNS to you. Stackstead's design is the only one that copies volumes and databases, runs everything first on temporary addresses, and switches one service at a time while the old panel keeps running.
- **Taking over what already runs** exists in ServerOS, ServerAvatar, Openship and Zeabur, all in place, all saying nothing changes. Stackstead's design leaves it out.
- **Letting go** is one action only in Zeabur. Nobody hands something back as a Compose file, nobody switches back after a switch, and nobody checks that copied data arrived whole: Dokku tells you to check it yourself.
- **Nobody keeps a report of the move** to read or download afterwards, and nobody lowers DNS waiting times or checks a record before switching.

What each reference adds:

- **Zeabur:** one line for each thing left out, with why and what instead; read again when the text changed; the file not kept; taking over and letting go each one action that says what does not change.
- **HivePaaS:** graded issues; a plan that goes stale; example passwords flagged; a clashing name handled. **ServerAvatar:** refused before anything is written, with the reason; a new file that fails is put back; a scan that only reads, a confidence for each find, a reason for each one skipped, the order things must come in; retiring the old agent.
- **temps:** many panels behind one wizard with a dry run; each item graded down to data that may be lost; a database copy that says whether it is all or nothing.
- **Openship:** take over in place or copy; a wait before the switch; the old removed only with approval; copied data removed on failure; the connection to the old server removed after. **ServerOS:** everything already running shown at once; adopting changes nothing; removing an adopted one keeps its data.
- **Flynn and Convox:** one app with its data, carried elsewhere while the old keeps running. **ZaneOps:** the computed file shown read-only.
- **Left out on purpose:** importing from Heroku or Kubernetes; building `build:` entries from an uploaded folder (Git builds cover it); running old and new side by side behind one address.

Five things in the proposal add to the design, so they are the owner's call: a move report graded for each item and kept after the move; switching with DNS handled (shortened first, checked after) and switching back for 7 days; copied data checked on both sides before anything switches; taking over what already runs on a server in place, and letting go of anything without deleting it; and writing any project out as a Compose file with its data, so leaving is as easy as arriving.

The owner agreed ("proceed with the demo and all 5", 2026-11-16). So these five are now part of the design. Three sheets are drawn in `v3/`; New, Import opens the Dokploy one.

- `v3/import-compose.html`: the built Compose import in the new frame: the file with the lines that need a word marked; what each service becomes, what it keeps, what was left out with why and what instead, example passwords replaced by new secrets, an open database port left closed, a one-off command made a scheduled job; the result, with the empty database said; and writing Corner Bakery out as a Compose file with its data. Eight cases: name in use, refused, text changed, an env file, profiles, imported again, no room, written out.
- `v3/import-dokploy.html`: five steps: connect, reading only, with a helper that only copies data; the report, seven things in four grades, to download; copied and checked on both sides, running on temporary addresses; switching shop-web and shop-api with Cloudflare's records shortened, changed and checked, and Switch back; letting Dokploy go, the helper and key removed, Dokploy left as it is, the report kept. Six cases: not the same, DNS elsewhere, too new, key reads more, helper silent, switched back.
- `v3/import-dokploy-2.html` (2026-11-18): version 2 from the approved Phase 6 design; `import-dokploy.html` is kept. Connect now shows an SSH line only the target server can use and the Dokploy server's identity to confirm, with nothing installed on it. The report follows the design's grades (a Nixpacks app keeps Dokploy's last build; Postgres keeps its names and password; MariaDB in a Compose stack comes over as an app; a custom certificate stays behind). The check before the switch is for information; the deciding count comes at the switch. Switching stops the service on Dokploy, copies what changed, checks, starts it here, then shows the records to set and checks them each minute. No switch back. Cases: not the same (with Start it on Dokploy again), not pointed, too new, key reads more, identity changed, unreachable. Verdict: waiting.
- `v3/ai-clients-2.html` (2026-11-18): version 2 for the Phase 7 first cut (MCP for investigating, design 2026-11-18); `ai-clients.html` is kept for the later parts (browser sign-in, changes, approvals). Clients only look. A key per person, made here: projects (all of mine, which follows me, or chosen), logs and deploy output off unless ticked, an end date; shown once with the Claude Code line. Keys with what they see, logs, last used and Revoke. Recent calls say what was looked at, never what came back, and refusals with their reason. The workspace switch for owners and admins; every workspace starts off ("MCP is off in this workspace; ask an owner"). From the references: logs as their own permission (Railway, Supabase, Sentry), project choice at connect (devpush, Supabase), last used and Revoke (Openship, Vercel), refusals in the call log (HivePaaS), the honest line on cleaning log text (every reference: best effort). Verdict: waiting.
- `v3/assistant-2.html` (2026-11-20): version 2 for the assistant in the dashboard (design 2026-11-20, #332); `assistant.html` is kept for the part with changes and approvals. The dock beside booking-api's page: what it is about, the question, receipts ("Looked at 4 things, read only"), the answer saying it cannot change anything, a follow-up, Stop, New conversation and Recent conversations, and the line on what is sent and that answers can be wrong. The shortcuts in place: Explain on a chart, Investigate with AI on an alert, Debug with AI on a failed deploy. Nine states: not set up for a member and for an admin, paused at the cap, key refused, provider unreachable, too many steps, stopped, one at a time, cannot see it for this person. Verdict: waiting.
- `v3/ai-settings-2.html` (2026-11-20): version 2 of Settings, AI assistant, for the look-only assistant; `ai-settings.html` is kept for the autonomy modes. Provider (Anthropic or OpenRouter), the key written once and masked, the model (Sonnet 5.5 by default, Opus 5.5), the monthly cap; this month's spend; what is sent, what never is, what is best effort; off as it starts, a member's view, paused, off for the installation; the installation switch. Verdict: waiting.
- `v3/control-updates.html` (2026-11-20): Updates on Settings, Control server, from the approved design for the control server updating itself (#348). A version waiting, with its signed changelog, what happens before and during, and Update; Check now. Update by itself: off unless ticked, a window and days in the installation's time zone, the channel (pre-releases too, or finals only), needing Stackstead's own backup. Eight states: up to date; updating, with its steps; needs another version first; undone, not tried again by itself; a check that could not be trusted; no backup set; where updates come from, not set yet (the key shown once); updated. From the references: the Update button (Coolify, Dokploy, CapRover, ZaneOps, ServerAvatar OSS), updating in a window (Coolify), the backup first (Coolify, ServerAvatar OSS, HivePaaS), signed releases (HivePaaS, ServerOS), going back by itself (ServerAvatar OSS, ServerOS). Verdict: approved (2026-11-20).
- `v3/adopt.html`: on main-01, four things Stackstead did not start, each with what it looks like and how sure; taking uptime-kuma over with nothing restarted and "not backed up yet"; letting it go with a Compose file written for it. Six cases: port taken, folder outside, a whole stack, changed by hand, gone, not allowed.
- `v3/own-log.html` (2026-11-20): Stackstead's own logs, for instance admins only (design 2026-11-20, Stackstead's own logs). A server's "Helper log" section, after Terminal (the page adds the menu entry itself until shell.js takes it), and `?case=control` for control-01's Log. The same bar as a service's logs without the parts column: search, the time range, levels, lines each minute, Export with secrets masked. What systemd says about the program (stopped, exited with status 2, started again 5 s later, updated) is written across the lines where it happened. Cases: a helper that crashed and came back; the control server live after an update, with an alert email that could not be sent; a helper that is away, with its last lines and the `journalctl` line to look now; a day's 50 MB limit filled by one repeated line. From the references: windmill's own service logs (14 days, per machine, follow live), Coolify's and Dokploy's logs of their proxy and agent containers, ServerOS leaving its daemon out. Pictures: `shots/v3-own-log.png`, `shots/v3-own-log-control.png`. Verdict: approved (2026-11-20).
- `v3/alert-cause.html` (2026-11-20): the cause on every alert (Phase 8, #392). The owner asked for "the cause" when something goes wrong; the approach is Stackstead's own cause line, found by rules, with Investigate with AI when none fits. Under What happened, a grey block with one of three tags: **Cause** (Stackstead knows: Docker's out-of-memory kill, a full disk, its server stopped reporting), **Likely cause** (a match in time, said as timing, not proof: a variables change 2 minutes before the errors), or **No clear cause** (what was seen: the last exit code, nothing changed, memory fine), and two or three facts with times. The open list shows each alert's cause in a few words. Cases by `?case=`: cause known (booking-api out of memory 14 minutes after a deploy), likely (shop-web 502s after DATABASE_URL changed), its server (a site down because edge-01 stopped reporting, one cause for all its services), failed deploy ("no space left on device" read from the build output), no clear cause (Investigate with AI first). The Telegram and email message carries the cause as one line. From the references: Zeabur's cause, why, fix and evidence with an honest unexplained result; Temps' and ServerOS's wording that says how sure it is; only Docker's flag earns "ran out of memory"; one cause for a server's services (Zeabur); none of the 25 ties a problem to a recent change. Pictures: `shots/v3-alert-cause.png`, `shots/v3-alert-cause-likely.png`, `shots/v3-alert-cause-none.png`. Verdict: approved (2026-11-20).

The sample grew. Lakeside Florist, a client still on Dokploy on dok-01 (65.108.12.40): shop-web from Git, shop-api from an image, florist-db (Postgres 16, 1.8 GB, 412,880 rows), florist-cache, stats (Umami, from Compose), uploads (3.2 GB, 18,204 files) and 2 unused volumes; moved to edge-01, copied 22:10 to 22:31. Adaeze's blog for Corner Bakery: WordPress, MariaDB, Redis, a cron command and a theme that only builds. On main-01, not started by Stackstead: uptime-kuma, legacy-pg, watchtower and old-mailer.

Decisions made while drawing, for the owner to overrule: only owners import; the Dokploy key is deleted when the move ends; the helper on the old server only reads volumes and dumps databases; unused volumes are left behind and named in the report; a cache starts empty; a volume being written is copied again at the switch; switching back lasts 7 days and copies new orders back first; Stackstead never deletes on the old server; a one-off command in a Compose file becomes a scheduled job; an example password is replaced by a new secret; MariaDB stays an app until managed MariaDB exists; a container that updates others (Watchtower) cannot be taken over; taking over a service on port 80 restarts it once behind the proxy, and says so first; a Compose project is taken over whole; letting go writes a Compose file on the server; a written-out .env leaves secret values out.

Drawn but not built yet: the Compose import is built (Phase 2) as a dialog with most of what the first three steps show; not built are the scheduled job for a one-off command, replacing example passwords, writing a project out, the Dokploy import (designed in 5.12), taking over and letting go, the graded report, the data checks, the DNS steps and switching back.

## Two references added later: ServerOS and ServerAvatar OSS

The owner added two folders to `.references/` on 2026-11-14, after twenty-two pieces had been compared and drawn. This section sets both against every piece, so that nothing drawn and nothing still to draw rests on a comparison that left them out. From the next piece on, both are read with all the others, and ServerOS is one I read in code myself, beside Dokploy and Coolify, because it is the closest to Stackstead in shape.

How it was checked: I read both products' people, roles and account screens in code, and the pages of serveros.com. Three studies read the rest: ServerOS's apps side, ServerOS's machines side with its daemon, and ServerAvatar. I checked 455 of their quoted lines in the code and all were there. Not reached, so check before building from this: nothing was run, so the order of things on a screen comes from the code; ServerOS's large pages were read as their sentences plus chosen parts, not line by line; its controllers, the workflow engine, the log store, the DNS check and the lists of what the assistant and an MCP client may do were not read; of ServerAvatar, most of `frontend/components`, the API reference past a few parts, and some sections of its strings only in part.

### What they are

- **ServerOS** (`ServerOS/panel-main` and `ServerOS/daemon-main`; serveros.com; AGPL-3.0). A panel and `serverosd`, one small program on each server that connects out to the panel. Offered hosted and to host yourself. It is the same shape as Stackstead: a brain and a helper, the servers you already rent, plain words. Its own rules for contributors say "No em dashes in anything a user reads." and that lists are tables, "not card grids". Its site sells trust first: the install script is printed on the home page, and a page says what the daemon can do and what it never will.
- **ServerAvatar OSS** (`open-source-sa-main`; no licence file; before 1.0). A panel that runs on the one server it manages. It hosts PHP, Node and static sites the classic way, with a Docker profile beside them, so much of it is a server panel: Linux users for each site, PHP versions, a firewall, fail2ban, cron, a disk cleaner. All its words are in one file, in eight languages.

### What each does, piece by piece

| Piece | ServerOS | ServerAvatar OSS |
|---|---|---|
| Home | A strip when a change waits ("A fix needs your approval"); **"Needs attention"**, four at first, each a cause and a next step in a sentence, one action, "Mark as read" and a ready question for the assistant; four numbers with a note each, backups among them; a CPU chart; the machines. With no machine it becomes "Get set up", five steps | One verdict ("Everything is running"), then "Needs attention" with one action a row, live numbers, and the busiest processes with "Stop this process". A rule in its code: a read that failed is never shown as nothing wrong |
| Creating a service | One dialog: pick, configure, done. Paste a GitHub link and it works out what the app is and says why ("Has a Dockerfile at the root, so it builds as is."), or drop a .zip. 446 ready ones in five kinds. Warnings as you type ("Something on this machine already uses port :port."). Secrets it made are shown once: "Save these now. ServerOS doesn’t keep them, so this is the only time you’ll see them." With no domain a service listens only on the machine, and you are handed the tunnel command | One page in three stages. A kind the server cannot run is shown blocked with the reason. What is missing is installed from inside the form: "This can take a few minutes. You can keep filling in the form." **A Docker image is read first** ("What we found in this image": its port, the folders to keep, its variables). "“latest” changes whenever the image is updated, so a restart can bring in a different version." |
| Deployments and going back | The badge names the step ("Checking health", "Routing"). **A failed deploy gets a cause and a fix**, from about 25 it knows: "The build ran out of memory, so Linux stopped it."; "The new version never answered its health check, so it was never switched in. The old one, if any, is still running."; sometimes a button that repairs and tries again. **Going back is "Code only" or "Code and data"**: the data is copied before each deploy, and again before going back, so going back can be undone. The history is on the machine's page, not the service's | History, Settings, Automation. "The last deploy failed at {step}. The previous version is still being served." A late failure is said as it is: "that code is live but not fully deployed". No going back at all |
| Variables | Write only: "Values are never shown again once saved. Type a new one to replace it. Saving deploys the app again with the change." A value written by a link to a database is locked and says so ("Written by the connection to :name"). No shared values | The `.env` file as one text. A history of who changed which keys: "Values are never recorded." A saved copy can be put back |
| Domains | DNS is checked as you type, with four answers and the record to add: "It points to :value, not this machine. Change the record to:"; "It’s behind Cloudflare’s proxy, which blocks the certificate." It never blocks: "You can deploy now. HTTPS starts once the record points here, which can take a few minutes." Every subdomain by one tick. Changing a domain finds the variables that hold the old one. No state for a certificate | Primary, alias, redirect. One certificate, with the names it covers. **A dry run** of getting one. "Let's Encrypt has rate-limited this domain. Wait about a week before trying Let's Encrypt again." It notices an old certificate still being served |
| Logs, numbers, terminal | One Logs page: lines by level as a chart ("Search narrows the lines below, not the chart"), "Show the lines around this one", lines can be deleted, and its limits are said ("Today's log limit is reached, so new lines aren't kept."). How long things are kept is said where you read them: "History is kept for 30 days." Secrets are taken out on the machine, and a rule can keep chosen lines there. **The console is locked**: "It runs commands on a real machine, so a password alone isn’t enough."; it opens for some minutes with a countdown and "Lock now"; "Each one is recorded with your name." One command at a time, no shell | A source picker, live tail, filters. "Only the last {count, number} lines were searched, so a match further back would not be found." No terminal in the browser |
| Health, limits, storage, jobs | A health path when deploying and nothing after. No limits to set. Volumes are a list to read. Cron jobs and timers found on the machine: "Cron doesn’t record runs" | "Both are ceilings, not reservations: over memory the container is killed and restarted; over CPU it just runs slow." Workers that restart after a deploy. Cron with common timings, the schedule read back as a sentence with its next runs, "This date never comes, so the job would never run.", run now, and a history. A disk cleaner: "Pick what to remove. Nothing is deleted until you confirm." |
| A database | One of the ready services. Its password is shown once. In a project the app is handed the settings. Copied before each deploy, and between environments with the engine's own tool. No users, no upgrade, no numbers from the engine | A user is made with it, with where it may connect from: "Opens the database port to the whole internet. Anyone who guesses the password can connect." "Most applications need only this line." Bringing data in: "A backup is taken first, and put back automatically if the import fails.", and a file from the wrong engine is noticed. **A health page**: connections against the most allowed, running and slow queries, and one query stopped: "The query is cancelled and its client gets an error. The database itself keeps running." |
| Projects, environments, previews | A project is an app and what it uses, on a private network across machines. **An environment is a copy** ("A copy to try things in before they reach your users."), on a cheaper machine if you like, with new databases and passwords, and real data copied in now or every night. **Promoting is a plan**, app by app, from one commit to the next, and it warns: "Only the copy has :names. Add them to :app’s settings first if the new code needs them." Previews: "Pull requests from forks never get one."; real data is off unless switched on: "anyone who can push a branch would see real data in their preview." | A staging copy for WordPress only; each way of pushing says what it costs ("Files that exist only on production are deleted. Uploads are kept."), and the live domain is typed. A clone page lists "Will copy" and "Will not copy" |
| Servers | One command, good once, for 15 minutes; one line of status while it connects, then what it found and a security scan in the same dialog. **What already runs is found and listed, and taken over one thing at a time**: "Adopting changes nothing about the service itself."; its notes are honest ("reported as found, not caused"). Ports in words: "May be open"; "Docker publishes this port, so the firewall can’t close it."; "SSH stays open so nobody gets locked out." **System updates for all machines**: by package, by machine, held back, or rolled out a few at a time with "Stop if one fails". **Maintenance** holds alerts, offers the quietest hour from the machine's own history and can install the updates itself. Rules for a machine say what is "Sent to ServerOS" and what "Stays on your server". Removing: "Nothing on the machine is touched."; uninstalling prints "Left exactly as it was:" | One server. Switching the firewall on adds SSH and the panel's ports first: "so you will not lose access". Rules made by hand are shown apart. SSH settings are questions, with what each answer costs before saving: "Password logins stop working. Without a key already on this server, you're locked out." A restart says what it cuts off, and has words for not coming back: "It hasn't come back yet. Check your hosting provider's console, then try again." "Server Sync" finds what exists outside the panel and adds it, saying how sure it is |
| Backups | How many are covered; an S3 bucket or another of your machines; "Use keys that can only write to this bucket. Saving uploads a small test file to check they work." **Every restore takes a copy first**, and the row turns into "Undo the restore…". No rule for keeping on the page, no time of day, no download | **Opens with coverage**: "Which applications are protected, and how to put one back." States: Protected, Failing, Manual only, None, Unknown. A copy is checked after it is uploaded, and only a checked one can be restored. Keeping fewer says how many of the oldest go as soon as you save. "Run one now to check the storage keys work. Waiting for tonight's run to find out means finding out tomorrow." Restores have "Undo this restore" and a log. A deleted app's backups are kept apart. About twenty named reasons a storage test can fail |
| Alerts, uptime, a status page | No list of alerts beyond "Needs attention". Mail to owners and admins and one webhook, eight kinds to switch. Checks run from outside: "Checked from ServerOS, outside your machines, so it sees what your visitors see." **A status page** for each machine and one for all: incidents in your own words, planned maintenance, subscribers ("Every email has a link to stop them."), and a badge to embed | None. A problem is seen only by opening the panel |
| Activity | Who, what, when, which machine, and where it came from (web, API, MCP, a workflow, by itself). People who left stay in it. Export. Its own staff are named: "Done by ServerOS Support for your workspace". On the server, each privileged action is written to a log before it runs | A log of actions; what a remote key does is "recorded in the activity log under a separate account" |
| People and roles | One page: invite by mail (7 days), members, "Waiting to join", pending invites, roles as a sentence each ("Works with machines and services."). No access to single projects. **Requiring two-step sign-in lists who lacks it**, and says "(they can’t open the workspace yet)" once it is on; a rule that would lock out its setter is refused. For each person: signed-in devices, **"Recent security activity"**, recovery codes, passkeys, and what they are mailed ("Only for you; everyone chooses their own."). Deleting your account says what goes: "Nothing on your machines is touched." | An admin creates each person; no invitations. Roles are built from about fifty areas, each View or Manage, each with a plain sentence: "{view} lets them look. {manage} lets them change things too. Both off and they can't see it at all." An admin can see the panel as someone else behind a banner. Each person sees their own sign-ins: "Don't recognise one? Change your password above straight away." No two-step sign-in found |
| Tokens and the assistant | Keys in three levels ("Read only", "Read and make changes", "Changes and commands"), shown once, with no end date: "Each acts as you, with your role. Revoking stops it at once." MCP behind a warning to agree to: "A connected app has your role here, so it can stop services, redeploy, reboot or remove machines." **Ask AI**: "Changes wait for your approval. Answers can be wrong."; "Approve all in this chat" covers only what can be undone. **Fixes**: at most four steps from six allowed kinds, with "How sure" and "What it read"; "Runs as you, one step at a time. It stops if a step fails." Your own AI key | Git accounts by a token, with the exact scopes named, and a health of Working, Not working or Could not check: "The provider did not respond. Nothing is wrong with your token." The key for remote management: "The key cannot be limited or made read-only." No assistant |
| Search | A palette: "Jump to a page or switch workspace."; it finds machines, services, monitors and workflows, offers to search the logs for what you typed, and has two "New" actions | None found |
| The platform itself | A set-up code only someone on the server can read; then the server's checks, the database, the address, mail, your account: "Finishing makes your account and workspace, and closes this installer for good. The setup code stops working." A guide that ticks itself. Updates of the daemon: "Automatic", "Ask first" or "Stay on one"; a major one always waits; a new one that cannot reconnect three times is put back | The first to register becomes the administrator, then registering closes. A checklist of what to install. **"System health"**: seventeen checks, each with the fix as a command. Every failure carries a reference the error log opens. Updating the panel has a dry run ("Nothing was changed. The run shows exactly what a real update would do.") and goes back by itself: "The previous version was restored, so the panel is still working." Long jobs sit in the header as "Background jobs" |

From serveros.com, not the code: "Run your servers without the terminal."; "This script is short on purpose. Read it."; "What the daemon can do. And what it never will."; "Anything destructive waits for someone to say yes."; "You decide what leaves the server."

### Where an earlier "nobody" no longer holds

These sentences were true of the references read at the time. With the two new ones they are not, and the pages should not be described as the only ones any more.

- **Moving in.** The coverage table said nobody brings in what already runs. ServerOS is built on it, and ServerAvatar scans for it. The row is corrected.
- **Home.** A backup summary and changes waiting for a yes were on no dashboard; ServerOS's Home has both.
- **Backups.** One coverage table was demo v4's alone; ServerAvatar opens its Backups with one. "Try again" on a failed run and saying what a new rule would delete were nobody's; ServerAvatar has both. Undoing a restore is in both new references.
- **Deployments.** "Only temps says why a deployment failed in plain words": ServerOS says it for about 25 causes, with the fix.
- **Domains.** Nobody said what a domain points at now; ServerOS and ServerAvatar both do, and both name Cloudflare's proxy as the reason a certificate fails.
- **Logs.** Masking secrets was Stackstead's alone, and nobody said on the screen how long things are kept. ServerOS does both.
- **Storage and jobs.** Nobody read the folders an image declares; ServerAvatar does. Nobody had both presets and the schedule read back with its next runs; ServerAvatar does.
- **Networking.** Nobody looked at what is really listening; ServerOS lists listening ports with who can reach each.
- **Uptime.** Checks ran on the machine being checked; ServerOS's hosted panel checks from outside. Planned work that holds alerts and is announced, and a status page with subscribers, were nobody's; ServerOS has them.
- **A database.** Connections against the most allowed were shown by nobody; ServerAvatar shows them and stops a single query.
- **Environments.** Nobody showed what differs before promoting; ServerOS shows a plan, and names the variables only the copy has.
- **Inside a server.** Nobody showed a clean-up before it runs; ServerAvatar's disk cleaner does. Coolify was not alone in telling what it manages from what it does not; both new references do. Nobody had words for a server that did not come back; ServerAvatar has.
- **Updating the panel.** Nobody went back by itself when an update failed; ServerAvatar's panel and ServerOS's daemon both do.
- **People.** A list of who a two-step rule would lock out, and a person's own security activity, were nobody's; ServerOS has both.

### What is still Stackstead's alone

A restore that is tested on a schedule, with a check of your own. A recovery kit shown once and proved by typing words from it. A guided rebuild on a new machine. How full a backup storage is, and when it will be full. A forecast on a disk or a limit. A check from the app's side that it can reach its database and sign in. An upgrade rehearsed on a copy. Each storage written by itself and "in one place only" said out loud. Confirm or it goes back, for a firewall change. Access to single projects, shown on the person and on the project. One list of alerts with who is dealing with each.

### Ideas the two add

For pages already drawn. None is redrawn now; they are listed in the issue for the owner to choose from.

1. **Going back with the data** (ServerOS). Stackstead already copies before each deploy, so the rollback page could offer "the code" or "the code and the data from just before".
2. **A cause and a fix for each known way a deploy fails** (ServerOS), with a button where the fix is one step. The drawn deployment page marks the failing step; the sentence after it could come from a list like this.
3. **A terminal that needs the second step, opens for some minutes and shows the countdown** (ServerOS).
4. **Reading an image before it is deployed** (ServerAvatar): its port, the folders it declares, its variables.
5. **A history of which variables changed, never their values, and putting a saved set back** (ServerAvatar).
6. **A database's health from the engine, with one query stopped** (ServerAvatar).
7. **Only a checked backup can be restored, and a restore can be undone** (both).
8. **System updates a few servers at a time, stopping if one fails; a package held back; the quietest hour offered for a window** (ServerOS).
9. **A reboot with words for not coming back** (ServerAvatar).
10. **Deleting chosen log lines, the lines around one, and lines that never leave the server** (ServerOS).
11. **Every failure carries a reference that opens the exact error** (ServerAvatar).
12. **A read that failed is never shown as nothing wrong** (both say it; the drawn state sheets already hold to it).

For pieces still to draw.

- **People and roles:** people asking to join from a company's domain; what a person is mailed, chosen by themselves, with a weekly summary; seeing the panel as someone else behind a banner (left out on purpose so far; still the owner's call).
- **Connections:** a token's level as a sentence ("Look, never change anything."); a key that runs commands asks for the second step; health of a Git account that tells "not working" from "could not check"; the scopes to tick, named.
- **The platform's own settings:** a health page of checks with a fix each; an update with a dry run that goes back by itself; a page of what leaves the server and what stays; an uninstall that prints what it removed and what it left.
- **Getting in and the first run:** a set-up code only someone on the server can read; an installer that closes for good; a guide that ticks itself from real data.
- **The assistant:** a closed list of what a fix may do; "how sure" and "what it read"; approve all only for what can be undone; a consent before an AI client is connected.
- **Search and the New menu:** search that offers to look in the logs for what you typed.
- **The imports:** finding what already runs and taking it over one thing at a time, with honest notes and a way to let go again.

Not proposed, because Stackstead runs containers and these belong to a classic server panel: PHP versions and settings, Linux users for each site, a web firewall and a bot blocker in front of an app, fail2ban screens, a file manager for the whole server. Not proposed without the owner asking: workflows drawn as steps, plans and metered AI calls, a catalogue of 446 ready services (templates are deferred, issue #192).

## The frame attempt 2 proposes

1. **A left sidebar holds the platform.** The workspace switcher, search and one strong New button at the top; then Home and Activity; Projects, Deployments and Templates; Servers, Domains and Backups; Alerts, Metrics, Logs and Uptime; Approvals & AI. Settings and the account sit at the bottom. Links carry their state: 1 deploying, 6 alerts, 3 approvals.
2. **No Databases link.** A database lives in its project, like any other service, as in every reference.
3. **Open a service, server or database and the sidebar becomes that thing.** A way back to the project, the thing's name (which switches to its neighbours), then all of its sections as words. No tab row.
4. **The platform never disappears.** Inside a thing its menu folds to a strip of icons in the same order. Point at the strip, or press the button at the left of the bar, and the full menu slides out over the sections.
5. **A slim bar on top:** where you are on the left; what is deploying, alerts, the theme switch and the assistant on the right.
6. Page order, short statements, state colours and the saved-once rule are as in attempt 1.

In `v2/`, `system.css` holds the tokens and every shared part, `shell.js` builds the sidebar and the bar from a few lines each page sets, and `charts.js` draws the charts and feeds the log.

## The frame attempt 1 proposed

These are the rules every later screen would follow.

1. **The top bar is the platform.** The same eight areas on every screen: Home, Projects, Databases, Servers, Backups, Domains, Monitoring, Activity. Search, running deployments, alerts, settings and the assistant sit on the right.
2. **The left list is the thing you opened.** A service, database, server or settings area lists all of its sections down the left, always visible. There are no tab rows, so nothing ever scrolls sideways.
3. **Every page has the same order.** What it is and how it is doing, then what needs attention, then the numbers, then the lists.
4. **One short statement per item.** A problem is one bold line, one or two plain sentences and one technical line. Hints sit behind a small info mark instead of being printed under every heading.
5. **Colour means state only.** Always a dot and a word. Blue marks the current place and things in motion.
6. **Saved once, never typed again.** Registry logins, the GitHub link and backup storage are picked or matched, not re-entered.

### Where demo v4's sidebar links went

| demo v4 | Attempt 1 |
|---|---|
| Home, Projects, Databases, Backups, Servers, Domains & HTTPS | The same words in the top bar |
| Activity, Deployments | Activity (deployments are a view of it), plus the "deploying" pill |
| Metrics, Logs, Uptime, Alerts | Monitoring, which lists the four down its left |
| Templates | Inside New |
| Approvals & AI | The Assistant button, with the number waiting |
| Settings, Guidance hints, Dark mode | The settings button and the account menu |

### What the service page keeps from demo v4

Name, environment, state, Open, Terminal and Deploy. The six facts (address, source, server, last deploy, resources, backups). The problem with what happened, whether it matters, what to do, the technical line and its three buttons. Four health charts with a time range and Explain. Recent deployments. Latest log lines with Explain logs and Open logs. Replicas, workers, storage and connections. All seven v4 tabs and all eleven settings sections, now one click away in the left list.

## Looking at it

Open `v3/index.html` in a browser and follow the menu; `v2/` and `v1/service.html` are the earlier attempts, kept as they were. No server is needed. From attempt 2 on, the moon button in the bar switches to dark; in attempt 1 add `?theme=dark` to the address.

## Borrowed pieces

- Fonts: Geist and Geist Mono (SIL Open Font License, `assets/fonts/LICENSE-Geist.txt`).
- Icons: Lucide (ISC licence), copied from the `lucide-react` package the dashboard already uses.
- Sample data: demo v4's invented workspace. Nothing is real, and nothing is sent anywhere.

## Version 4 (2026-11-21)

The owner's words: the system "lacks flow, icons, default options, auto suggestions/selections, interactivity, beauty"; "it can still manage my sites/servers and still look beautiful, intuitive, responsive"; the earlier demos were "built around a fake name/app". References named by the owner for the look: `.references/openship-main` ("looks like what am looking for"), and the soft, modern colours of emdash and Ghost (`Projects/teme/Reference/`); to study, not to copy. Our own sidebar stays.

- `v4/home.html` (2026-11-21): the look, on Home, in two tones switched on the page (or `?tone=paper`, `?tone=mist`; `?shot` hides the switch). **Paper** is warm, with an orange-to-coral accent; **Mist** is cool, with a violet-to-blue accent. From Openship: a floating sidebar card, large soft cards (20px corners), an icon tile heading each card, a strong New button, roomy rows, soft pills, a dark main button. From emdash and Ghost: the warm paper and the calm white, the soft status pills. Version 3's sidebar structure: workspace, Find anything, New, the areas in groups, the control server's health, Settings, you.
  - **It leads:** "Next for you" lists what Stackstead would do, ready for an OK: Telema's worker restarting, with its cause and the fix as the button ("Give it 1 GB"); the new, empty test-01 with the apps that fit its 1 vCPU and 1 GB already listed, one chosen, and the one that does not fit (biobele, 6 GB) shown as such.
  - **An app is one thing with its parts inside:** Telema is Web, Worker, PostgreSQL 18, Redis and Files on one card, with its server, its memory and its last deploy; a part with a problem is marked on the card.
  - Four tiles (apps, servers, backups with the last 7 nights, alerts), the servers with their meters, and today's events.
  - Works on a phone: the sidebar slides in from the menu button, tiles two by two, cards one per row.
  - Real: the app names and what each needs, Krafty Sprouts Media, test-01's size, almanica.com. Imagined for the drawing: apps-01 and its size (the apps are on Dokploy today), the numbers, the times. Technology marks are monograms in each project's colour; the real marks replace them in the build. Light only so far.
  - Pictures: `shots/v4-home-paper.png`, `shots/v4-home-mist.png`, `shots/v4-home-mist-phone.png`. Verdict: rejected (2026-11-21), see the table above.

## Version 5 (2026-11-21)

After version 4's verdict the owner answered four questions: Home should not centre on apps; "interactive" means all of acting in place, guided flows, live data, and motion with feedback; and the layout and the colour are Claude's to decide ("you're the design with design skills available"). Nothing earlier is deleted; new work goes in new files and folders.

The calls made, and why:
- **The sidebar is version 3's, untouched** (`frame.css` and `shell.js` are copies; only the workspace's name, the counts and the links differ). The owner said it is better, twice.
- **No boxes.** Things sit on the page, grouped by space and thin lines; a box appears only around something you choose from. (Version 4 put everything in a card.)
- **Colour is version 3's:** neutral greys, the one blue, and colour otherwise only for state. Version 4's warm paper and violet gradient were both stock looks; the page now gets its character from type, spacing and movement instead. Dark works from the same tokens.
- **Home is the installation, not the apps:** is everything running, what are visitors doing right now, what waits for you, what is happening, how are the servers. The apps are one line of sixteen cells at the bottom, each named on hover, with the way to Projects.
- **Motion only where it means something:** live data moving, or an answer to what you did. Parts arrive 55 ms apart; buttons press in; choices slide; a changed item blurs for a fifth of a second while its words change. All of it stops under "reduce motion".

- `v5/home.html` (2026-11-21):
  - **The answer first:** "Running. 3 things for you." It counts down as you deal with them and becomes "Everything is running."
  - **Live:** requests across every app, drawn each second and sliding left; point at it for the value at that moment; Live, 24 hours or 7 days. Four figures above it: requests, failed, how fast half are answered, time up.
  - **For you, done in place:** Telema's worker ran out of memory: its new size is already chosen (1 GB, "suggested"; what it has now cannot be picked), Apply restarts it and the line turns into what was done, with a way back. apps-01's security updates: install now, or flip the switch and they install nightly. test-01 is empty: Add its first app (the next drawing).
  - **Now:** biobele's deploy moves through its four steps with its clock, can be cancelled, and joins the day's list when it finishes.
  - **Servers:** rows, not cards: live CPU, memory, disk, apps. A row opens in place to what uses the most memory and the ways in (Open, Terminal, Logs); the empty test-01 says what fits it.
  - **Apps and backups:** one cell per app and one per night, named on hover.
  - On a phone (`phone.css`, `phone.js`): version 3's frame was wide-screen only, so the same sidebar slides in from the menu button.
  - Real: the app names, Krafty Sprouts Media, test-01's size. Made up: apps-01 and its size, every number and time.
  - Pictures: `shots/v5-home.png`, `shots/v5-home-after.png` (after applying the memory, switching updates on, the deploy finishing and apps-01 opened), `shots/v5-home-dark.png`, `shots/v5-home-phone.png`. Verdict: the direction approved (2026-11-21). The owner first saw a half-loaded page ("confusing and looks scattered": a clash between this page's class names and the frame's, fixed by prefixing them), then the fixed one: "it looks tailored to the owner and user which now looks like a control system", "great", "i like it".

- `v5/add-app.html` (2026-11-21): adding an app, from where its code is to its address answering. The journey that failed the owner on the test server (the dashboard did not lead; "Build from Git" would not stick because Happy's Dockerfile is in `app/`).
  - **Studied first.** The owner asked whether Openship had been studied deeply: it had not (one screenshot, before version 4). Its deploy flow was then read in its source (`notes/openship-study.md`), and the same journey in sixteen other references (`notes/add-app-references.md`). What makes Openship feel good is its flows, not its Home: it reads the repository first, shows each decided thing as one line with a way to change it, reshapes the page to what you have, and keeps one Deploy and a summary in view. The commonest mistake elsewhere (Dokploy, Coolify, Stormkit) is creating an app without deploying it.
  - **One page, not a wizard.** Say where the code is (GitHub, an image, a Compose file, or moving in from Dokploy; GitHub is drawn), pick a repository, and Stackstead reads it: each thing found arrives as a line.
  - **Then the page is what it found, already decided:** the parts (Happy: the app, with its nginx left out because Stackstead's proxy does that job, and "Keep it anyway"; Telema: Web, Worker, PostgreSQL and Redis run by Stackstead with a switch each, Files); where it runs, chosen, with whether it fits (Telema cannot pick test-01: "needs about 1.9 GB"); memory with one suggested and nothing offered that the server does not have (no CPU choice on one vCPU); its address (a Stackstead address ready at once, your own domain with the record to copy, or none); the variables.
  - **Variables: only what needs you.** Telema's 17 become "2 need you, 8 set by Stackstead, 3 keep their defaults, 4 left empty": the database, Redis and file-storage variables are filled from the parts above and the secret is made for it. Happy's 7 become one to paste. "Show all" lists every one with why.
  - **Decided for you,** each one line and a switch: deploys on every push, goes live only once it answers, nightly backups (or "No backup: Happy keeps no data").
  - **The summary and the one button stay in view.** While something is missing the button names it ("FAL_KEY still needs a value") and takes you to it; then it is "Deploy Happy".
  - **Deploying, then live, on the same page:** the steps tick with their times, the output on request, Cancel; then "Happy is live", its address to open or copy, and what next.
  - Reached from Home ("Add its first app" on test-01, which pre-selects that server and says why). Straight to a state: `?repo=happy` or `?repo=telema`, with `&fast` to skip the reading.
  - Real: Happy's and Telema's services, Dockerfiles, ports and variable names, read from the owner's repositories. Made up: apps-01, the addresses, the times.
  - Pictures: `shots/v5-add-app-1-pick.png`, `-2-happy.png`, `-3-deploying.png`, `-4-live.png`, `-5-telema.png`, `v5-add-app-phone.png`. Verdict: accepted ("Yes, next screen", 2026-11-21).

**Version 5 builds on version 3, it does not replace it** (the owner asked, 2026-11-21). Version 3's frame is copied unchanged (`frame.css`, `shell.js`: the sidebar, the bar, the tokens, the buttons and states, and the second column inside a project, a service or a server). Version 3's pages stay the record of what each screen must contain: each version 5 page starts from its version 3 page and keeps all of it, redrawn in version 5's language (no boxes, live data, things done in place, decided for you). Version 3 is not edited.

- `v5/app.html` (2026-11-21): one app's own page, Telema, reached from "Open Telema" after it is added. Studied first: version 3's `project.html` as the floor, Openship's project page in its source, and the other references (`notes/app-page-study.md`). Inside the app, version 3's frame folds the menu to its icons and lists Telema's sections and its five parts beside the page.
  - **The answer first:** "Telema, Running, one part needs you", its address to open, what it is, the last deploy; Deploy, and More (restart every part, preview a branch, copy to another server, ask the assistant, stop).
  - **The problem with its fix chosen,** as on Home: the worker runs out of memory, 1 GB suggested. Apply, and the headline, the worker's row and the side list all turn to Running.
  - **Its parts as rows** with version 3's columns (state and running version, live CPU, memory of its limit). Each opens in place: its last log lines (the out-of-memory line in red), what it uses, its own actions (a database: copy its connection, open its data, back up now).
  - **How the parts connect**, from version 3: visitors reach Web only; the rest are private and found by name.
  - **Visitors**, as on Home, for this app; **Deploys** as a timeline: roll back to a good one in place, after a sentence saying what it does and does not touch; a failed one says why.
  - **A quiet column** of what it is made of, each changeable where it stands: address (or your own domain), code and "Deploy on every push", server, environments, backups ("Back up now"), variables.
  - Real: Telema's parts, port and variables, from its repository. Made up: apps-01, numbers, commits, times.
  - **Added after the second study, at the owner's yes (2026-11-21):**
    - **Copies on each row** (HivePaaS, Zeabur): one square per copy, green running, amber restarting, blue starting, and "2 of 2 running". Web opens to a copies control (fewer, more) that changes it in place, no deploy.
    - **Lines that tell the truth** (ServerOS): the worker's lines are red and moving while it keeps failing, with a sentence saying what that means ("jobs wait in Redis until it is back"); Web's lines move while a copy starts or a deploy switches visitors over.
    - **Changes that need a deploy, kept together** (ZaneOps, Zeabur): turning email on fills in ZeptoMail's server and asks only for the rest; each value becomes a pending change, shown in one bar at the bottom ("2 changes need a deploy", the names, Discard, Deploy now) instead of a Save on every form. Deploy now deploys them as one, and the variables line says email is on.
  - Pictures: `shots/v5-app.png`, `shots/v5-app-fixed.png` (the fix applied, the worker opened), `shots/v5-app-rollback.png`, `shots/v5-app-lines.png` (the red lines), `shots/v5-app-pending.png` (changes waiting for a deploy). Verdict: accepted ("Yes, next screen", 2026-11-21). Its sections other than Overview open their version 3 pages (`../v3/service-deployments.html` and so on) until each is redrawn: the owner saw them lead nowhere and asked whether they were no longer used.

- `v5/add-server.html` (2026-11-21): adding a server, journey 1. Built on version 3's `add-server.html` (name it and say what it will do, one command, watch it arrive, the checks nobody else makes, a join that does not happen explained), which was itself drawn after the references; in version 5's language, one page that moves on by itself as the server calls in.
  - **Name it, and what it will do,** chosen: run apps and build them (the usual), run apps only, or builds only. "Not sure? Keep the usual choice. Once Stackstead sees how big the machine is, it says if another would suit it better." Or have Stackstead create one at Hetzner (its own drawing).
  - **One command** with Copy; the code works once, for an hour, counting down; a pulse while it waits, with the time waited. The four steps it will take are listed before they happen.
  - **It calls in, and the steps tick:** what the machine is (test-01: Ubuntu 24.04, 1 vCPU, 1 GB, 25 GB), **the system brought up to date** (38 packages, 12 security fixes; the owner's #418), Docker and the proxy, checked from outside.
  - **Ready, with what was decided for it,** each a switch: builds happen on apps-01, not here, because 1 GB would starve its apps (Stackstead says so once it has seen the size); security updates install by themselves nightly (#418); firewall on (22, 80, 443). What was checked, and what fits on it (three small apps; Telema needs apps-01). The one button: "Add its first app", which opens adding an app with test-01 chosen.
  - **If it does not call in** (`?case=fail`): how far it got, the likely reason (port 7443 closed on the control server), what to do, that the helper keeps trying, and the line to read its log.
  - Pictures: `shots/v5-add-server-1-name.png`, `-2-joining.png`, `-3-ready.png`, `-4-fail.png`. Verdict: accepted ("Yes, next screen", 2026-11-21).

- `v5/server.html` (2026-11-21): one server's own page, apps-01. Built on version 3's `server.html` (the sentence, facts, needs attention, the part-by-part state, room, history, what runs here, builds, host), `server-disk.html` (what fills the disk, the clean-up) and `server-security.html`; in version 5's language. Notes: `notes/server-page-references.md`.
  - **The state in one line under the name,** then each part as a dot and a few words: helper, Docker, proxy (tried from outside), firewall and SSH, updates. The line and the title change as things are fixed.
  - **What needs you, fixed in place:** 12 security updates waiting. Install them now, or switch on installing them nightly (#418); the box, the title, the state and the updates dot all follow.
  - **How busy it is:** four live figures (CPU, memory, disk with when it fills, network) and one live chart with a picker for which measure, as on Home.
  - **What runs here, largest first:** each app with its parts, its CPU, its memory against its own limit, and its share of the server. A row opens in place: open it, restart it, or move it to test-01, offered only when it fits there (biobele needs 6 GB; test-01 has 0.8 free, and the row says so). The limits' sum and why every app has one.
  - **What fills the disk:** one bar and a key: the apps' data, images kept for going back, logs, what nothing needs (the clean-up, freed in place, saying what it never touches), what Dokploy left (not Stackstead's to delete), the system. The figure and "full in about" follow the clean-up.
  - **A quiet side column:** address and provider, system, security with a link, builds with their limits and clearing the cache, backups (and that the server itself needs none).
  - The menu offers only what applies: restart the server, update its helper, ask the assistant, remove it (which moves or stops its apps first). No "add CPUs": Stackstead cannot resize a machine at the provider.
  - Its sections other than Overview open their version 3 pages until each is redrawn. Home's "Open apps-01" now opens it.
  - Pictures: `shots/v5-server.png`, `shots/v5-server-done.png` (updates switched on, a row opened, the disk cleaned), `shots/v5-server-dark.png`, `shots/v5-server-phone.png`. Verdict: accepted ("its fine", 2026-11-21). The owner then paused version 5 here to finish building.

## Version 6 (2026-11-22)

Asked by the owner: "do you think you can beat this file: PAAS/v3/index.html; put yours in v6 in redesign folder". PAAS v3, version 5 (Home, Add an app, the app page, the server), the app standard (`docs/superpowers/specs/2026-11-22-app-standard-design.md`), the Add an app design and `real-inventory.md` were read first. Nothing earlier is changed.

**Open it:** double-click `v6/index.html`. No server, no build, no library (the font comes from Google Fonts when online). Hash addresses, so any screen can be linked: `#/app/telema`, `#/app/telema/settings/parts`, `#/new/app`, `#/server/apps-01`.

What it keeps from PAAS v3: the calm sidebar frame, one Settings tab per thing with every setting as data ("Find a setting", "Only what I changed", Reset, a dot on what changed), an ⓘ on every setting with its default and whether it waits for a deploy, tooltips on icon buttons, the assistant (Ctrl J, Ask why, Explain, Waiting for Approve), Ctrl K, a Terminal tab, dark colours, options that cannot apply left out.

What it does differently:
- **An app is the unit.** Telema is one app with Web, Worker, PostgreSQL 18, Redis 8 and Files (R2); lists show apps with their parts inside. The app page draws its parts as a live map (visitors, what runs its code, what keeps its data), the lines moving with traffic and red where a part keeps failing. A part opens in place under the map: live CPU and memory, its last lines, copies changed in place, its connection address, restart, logs, terminal.
- **The Stackstead way is on screen.** Each app has a Stackstead way tab: its To do (tickable, with why, "How" asks the assistant), its exceptions (a switch that stages removing nginx or ofelia for the next deploy), what Stackstead does for it, the variables it gets. Home counts apps that follow it and names the exceptions. Add an app shows Happy's nginx left out line by line: `gzip on` and the headers go to the proxy, `client_max_body_size 40m` becomes a 40 MB limit on Happy's address, the cache headers become Happy's To do, with "Keep it anyway" making it an exception.
- **A control system.** Figures tick; deploys stream their steps and lines in place (and a line under the top bar moves while one runs); each problem has its cause and its fix chosen (the worker's memory, sizes that do not fit left out; builds that ran out of memory; old images on a full disk), done where you are, with Undo; settings that need a deploy wait in one bar at the bottom.
- **Times in your own time zone** everywhere, read from the browser (UTC+1 for the owner); Settings, General says which.
- No boxes: lines and space, a box only around something you choose from.

What to try:
- **Home:** "Apply and restart" on Telema's worker (1 GB is chosen; 512 MB is struck through as what it has); "Give builds 2 GB and retry" on Beleteye, then watch it stream; "Clear 9.4 GB"; Approve the assistant's suggestion; Update now; point at a block in "Where everything runs".
- **Telema, Overview:** click Worker, then PostgreSQL 18, in the map.
- **Telema, Settings:** hover any ⓘ; Ctrl K and type "upload"; change Branch or a variable and see the changes bar.
- **Searchtura, Stackstead way:** switch off "Keep it", Deploy now; after the deploy nginx is gone from the map.
- **Add an app:** type `hap`, pick Happy, paste anything for FAL_KEY, Deploy; then Open Happy and its To do. plantnimals shows a backup sidecar left out and a server that does not fit.
- **Add a server:** Copy, and the page moves on by itself.
- **Assistant:** Ctrl J anywhere; "Explain" on a red build line; "Explain" on a yellow log line.

Real: the app names, their parts and their variable names. Made up: the servers, addresses, numbers and times.

Pictures: `shots/v6-home.png`, `shots/v6-app.png`, `shots/v6-app-parts.png`, `shots/v6-settings.png`, `shots/v6-way-pending.png`, `shots/v6-deploy-streaming.png`, `shots/v6-add-app.png`, `shots/v6-assistant.png`, `shots/v6-dark.png`, `shots/v6-phone.png`. Verdict: chosen (2026-11-22, the owner: "guess we are going with V6 then"). It is the design the live dashboard is reshaped to, in place of `PAAS/v3` and `v5`.

## Version 6: its gaps, drawn one at a time (from 2026-11-23)

The dashboard is reshaped to v6 (`docs/superpowers/specs/2026-11-23-dashboard-v6-design.md`, issue #441). Before it is built, each screen the live dashboard has and v6 does not is drawn into `v6/` itself, one at a time, each after its comparison and the owner's OK. Nothing earlier in `v6/` is taken away.

### Gap 1: an app's environments and previews

**The comparison** is "What the references do for a project as a whole, its environments and its previews" above (every reference, 2026-11-10), with ServerOS and ServerAvatar under "Two references added later". The five rulings approved on 2026-11-11 stand: a fork's pull request waits for an owner or admin and production's secrets never reach a preview; a preview's database starts new and empty; what differs is shown before promoting, and promoting into production asks again; the pull request is told why a preview cannot be made; deleting a project keeps it 7 days. Version 3 drew it on three pages and a sheet of 29 states (`project-environments.html`, `environment-flows.html`, `project-previews.html`, `project-states.html`).

**What the live dashboard has:** environments (add, empty or as a copy, with the secrets the copy left out), the branch each one follows, switching between them (`?env=`), shared variables per environment, and promoting a build from the Deploy dialog. Previews are not built.

**The proposal for v6, with less on screen than version 3:**
- **Which copy you are looking at sits beside the app's name** ("production ▾"): a small switcher, environments first and previews grouped under them (temps). The whole page (the map, the parts, the variables, the logs) follows it, and the address keeps it. An app with one environment shows no switcher at all.
- **One new tab, Environments,** a line per copy in v6's line style: what branch it follows, where it runs, which commit each part runs, when it last deployed, and the memory it takes. "Add a copy" opens in place: from which copy, onto which server (with whether it fits), and three plain lines on what is not copied: secret values, data, addresses (Coolify, Openship, ServerOS).
- **Promoting is a plan, done in place,** like v6's streaming deploy: part by part, from which commit to which, and the variables only one side has, named, with the fix beside them (ServerOS). Into production it asks once more and says what visitors notice.
- **Previews are a few setting lines** in the same tab (settings as data): on or off, which parts, sleep when idle, deleted when the pull request closes, password, how many at once. A fork's pull request that waits is a fix row with Allow and Decline (ZaneOps). Each preview is a line: the pull request's title and author, its address, state and memory.
- **What it leaves out** from version 3: the states sheet, the separate flow page and the long explanations. They become one-line hints (ⓘ).

Previews are drawn because the design has them; building them needs the control server, so the parity map would mark them later unless the owner says otherwise.

**Drawn (2026-11-23, the owner: "ok, begin").** New file `v6/views/environments.js` and a few lines in `v6/app.css`; `v6/views/apps.js` gained the tab, the switcher beside the name, the banner and the header/overview facts that follow the copy shown. Open `v6/index.html#/app/telema/environments`.
- The switcher ("production ▾") lists environments, then previews; picking staging turns the whole page to it: its address, server, live commit, state, and a banner "You are looking at staging … nothing you do here touches production" with Back to production. Production's problems are not shown on a copy.
- The tab: one line per copy (branch, server, which parts run which commit, last deploy, memory held); production marked Guarded. Bingegy, with one copy, shows no switcher and one line.
- Add a copy, in place: name and its address, branch, copy from, half or the same size, servers with whether it fits ("Needs 2.1 GB, has 640 MB"), and the three things not copied. A made copy waits for its secrets before it can deploy.
- Promote: a plan part by part (a41c9e2 → b7d20f4 with the commits; the migration after a snapshot; what is unchanged), the variable only staging has with "Give production staging's value" or "It starts fine without it" (Promote waits until one is chosen), what visitors notice, then one more question, and the deploy streams on Deployments using staging's image ("Nothing is built again").
- Previews: a fork's pull request waiting with Allow this once, Decline, See the changes; each preview as a line (asleep, 0 MB now, 640 MB awake); the rules as setting lines from the same settings data, so they also appear under Settings, Previews.

Pictures: `shots/v6-env.png`, `v6-env-switch.png`, `v6-env-staging.png`, `v6-env-promote.png`, `v6-env-promote-ask.png`, `v6-env-promoting.png`, `v6-env-add.png`, `v6-env-made.png`, `v6-env-dark.png`, `v6-env-phone.png`, `v6-env-phone-promote.png`, `v6-env-one.png`. Verdict: waiting.

### Gap 2: every address, its uptime, and jobs that check in

**The comparisons** are "What the references do for domains and routing" and "What the references do for uptime checks, a status page, and what visitors see" above (every reference, 2026-11-10); the owner approved the uptime design with a status page, planned work and a lifeline (2026-11-10). Version 3 drew `domains.html` and seven uptime pages.

**What the live dashboard has:** Uptime: every address checked every minute from the control server, its state, 90 daily bars (grey when not checked), the share up and the last answer; one check's page (what it asks: a path and a word; incidents; the last day); jobs that check in (every N minutes or at a time, with a grace, a URL to copy or renew). No page of every domain; domains live on each service. Not built: the status page, planned work, the lifeline.

**The proposal for v6, one page in place of two:** an address is one thing, so its DNS, its certificate and its uptime sit on one line.
- **Addresses** in the sidebar under Watching. One sentence on top ("14 addresses, all answering; checked every minute from control-01"), with where checks run from as a hint, said plainly: nothing outside checks yet.
- **One line per address**, grouped by app: state (up, slow, down, not pointing here yet), 90 daily bars, the share up, the usual answer time, and the certificate's days left when under 30. Filters: All, Needs you.
- **An address opens in place** (like a part on the app page): the last 24 hours of answer times with deploys marked, each time it was down with how long and what was happening, what the check asks as setting lines (path, a word on the page, slow after), "Check now", which alerts nobody, and its DNS record with the fix when it does not point here.
- **Jobs that check in** below, one line each: on time, late, missed, failed; its schedule as a sentence; the last call; the URL to copy. "Add a check-in" opens in place.
- **Left for a later gap:** the status page, planned work and the lifeline (approved, not built); they get their own drawing so this one stays light.

**Verdict (owner, 2026-11-24):** approved: "match the demo". The live Addresses page is built to this drawing, in place of Uptime.

Drawn in `v6/views/addresses.js`, wired into `v6/index.html` (Addresses under Watching) on 2026-11-23. Picture: `shots/v6-addresses.png`. Verdict: waiting.

### Gap 3: an app from a ready-made image, and deploying from CI (2026-11-24)

**Why:** the drawing only drew apps built from a GitHub repository. The owner's `happy` app runs `nginx:latest` from Docker Hub, and its live Settings (image, tag, registry, registry watching) had no lines in the drawing. Deploy tokens needed a home too (ruled 2026-11-23: an app's Code & build).

**The drawing:** an app's **Code & build** starts with **Comes from**: its GitHub repository, or a ready-made image. For a repository the lines are as before. For an image: **Image**, **Version (tag)**, **Registry login** (only a private image needs one), **Listens on**, read from the image itself (so visitors reach the port the image declares; the owner's nginx was given 3000, issue 454), and **When a new version is out** (tell me / deploy new 1.x by itself / do not look; a new major always waits). Both kinds end with **Deploy from CI**: one deploy token as the secret STACKSTEAD_TOKEN and one workflow step, never an id from the address bar. The sample data gains Uptime Kuma (`louislam/uptime-kuma:1`), and its Overview and Deployments tab say what it runs instead of a repository.

Pictures: `shots/v6-code-image.png`, `v6-code-repo.png`, `v6-code-ci.png`. Verdict: **approved by the owner, 2026-11-24.**

### v6 kept up to date, 2026-11-26

The owner asked for v6 to stay the living reference ("you're yet to update the V6 itself"), so approved changes are drawn into it in place, and each change is logged here:

- Settings, Where alerts go: where an outage goes now, Telegram with its levels, the mail service, other addresses, who gets email, quiet hours as one line (routing, approved 2026-11-24 and 2026-11-26).
- Settings, Your account: Alerts by email.
- An app's Settings, Notifications: where its outages go, matters less, also tell, production is, the staging copy, your own limits (in place of the per-kind switches).
- An app's Settings, Parts & resources: a database's version (a new major version tried on a copy first) and its users with Change password (database tools, approved 2026-11-26).
- An app's Logs: matches over the last hour and counts per part. Metrics: Just today / Against yesterday with a dashed line, and the Suggest an alert box (Phase 8, approved 2026-11-24).
- An app's Terminal: the live bar with End, "Files changed here go at the next deploy", a dangerous command stopped before it runs (terminals, approved 2026-11-26).
- The database part panel: its own numbers, where its time goes, its user, Look inside; Redis's numbers (database tools).
- A server: Proxy and Firewall lines, "Running, but visitors cannot reach it" and its problem row with Restart it on apps-02 (reachability); the server terminal's warning and live bar; Terminals on this server.
- Find anything: the Logs group. Alerts: a Wake me / Tell me today tag on each. Backups: the restore-test wording.

## What the references do for going back to any second (PostgreSQL point-in-time restore)

Compared on 2026-11-26, before anything was drawn. I read Dokploy's and Coolify's code (neither has it; their matches were a `wal_level=logical` in Compose templates). Three Sonnet studies read the rest: temps; HivePaaS and Openship; and Zeabur, windmill, Deis, Dokku, flynn, Peon, rack, Stormkit, ServerAvatar and ServerOS.

| Product | Archiving | Choosing the moment | Where it lands | Named moments | Archive health |
|---|---|---|---|---|---|
| HivePaaS | WAL-G, 1-minute archive timeout, nightly base backup, 7 kept, encrypted (libsodium) | Four tabs: Latest, Time (to the second, browser time zone), Restore point, Base backup. "A restore can go from {from} to {to}." | **Always a new app**; "{source} is only read: it goes on as it is." Apps repointed by hand | **Yes**: "Name a moment, before a migration or an import, to restore to it exactly." Waits until the point is archived; auto points before deploys; "Restorable until"; "No longer restorable" | Archiving / Behind / Failing, "Last archived", WAL waiting on the node; a restore window card; **a weekly restore test to a fresh point** |
| Zeabur | CloudNativePG with Barman, daily or weekly base backups, 30 days, plaintext | "A finished backup" or "A point in time": "Any time from {from} to {to}, in your time zone." "That is {instant} UTC." "The new database holds the data as of {local} … not what was written after it." | **Always a new database**, then a separate reviewed **"Point services here"** with a rolling restart | Only finished backups | None: the window just disappears when archiving breaks |
| temps | WAL-G, 60-second archive timeout, full base backups on a schedule | A bare "Target time (UTC)" after picking a base backup first; checks a time before the backup, not one past the last archive | In place ("Destructive", typed name), a clone, or a new service; **a preview of the steps** | None | A WAL panel from the local database only (queued segments, disk); a restore silently stops archiving until a new full backup |
| Deis | WAL-E to S3 | None: replays to the latest only | In place at boot | None | None |
| Openship | None (logical dumps) | A backup run | A separate database: "The original data and application connections stay unchanged until you explicitly switch them." | None | None |
| Dokploy, Coolify, flynn, Dokku, windmill, Peon, rack, Stormkit, ServerAvatar, ServerOS | None | | | | |
| Stackstead today | Not built. Designed: "continuous WAL archiving for point-in-time restore over the last 7 days" | Restore draws "from last night" only (v6) | **A test copy first, checked, then swapped in with an undo point** (built, Phase 4) | Designed (2026-11-10): "name this moment", and Stackstead names one before a release step | Restore tests weekly (Phase 8) |

What this shows:

- **Only HivePaaS and Zeabur really let you choose a moment**; temps has the plumbing with a bare time box. Nobody else.
- **Everyone who has it restores into a new database, and then the person repoints apps by hand** (Zeabur makes it a reviewed step). Stackstead's built restore already goes further: a test copy, checked, then swapped in with an undo point. Going back to a second only adds a new kind of point to it.
- **Nobody measures the newest moment you can reach.** Zeabur assumes it from the archive timeout; HivePaaS says "Behind" after three missed checks; temps looks only at the local database. **Nobody alerts when archiving stops**, so the window can quietly shrink to nothing.
- **Named moments are HivePaaS's alone,** and its best detail is waiting until the moment is safely archived before saying it exists, and saying how long it stays reachable.
- **Showing the time twice** (your zone and UTC) and **"the data as of X, not what was written after it"** (Zeabur) remove the most common mistake.

What Stackstead takes and improves:

- From **Zeabur**: the window said in words where you choose ("Any second from … to …, in your time zone"), the time echoed in UTC, "as of X, not after".
- From **HivePaaS**: named moments that wait until archived, "Reachable until", one made by Stackstead before each deploy's release step; a 1-minute archive timeout.
- From **temps**: refusing a moment outside the window before anything starts; a preview of the steps.
- **Better than all of them:** the newest reachable second is measured from what was really archived, not assumed; archiving that stops raises an alert (data at risk) with how far back you can still go; the restore keeps Stackstead's copy-first and swap with undo, so apps are never repointed by hand; and the window sits on the Backups line where you look, not inside a dialog.

## What the references do for one deploy (the deploy page, #811)

Compared on 2026-11-28, before anything was drawn. I read Dokploy, Coolify and ServerOS in code; a Sonnet study read the other 22. v6 drew no deploy page: a deploy opens in place in the list (six steps, the last lines, Cancel, Explain, Roll back). The live page shows what those six steps cannot hold (each part, GitHub's checks, waiting for a build slot, the whole log), so it needs a page of its own.

| Product | Where a deploy opens | Steps | Log | When it fails | Actions |
|---|---|---|---|---|---|
| Dokploy | A dialog | None | Line count, copy, "Show Extra Logs", AI analyse | Only the log | None in the dialog |
| Coolify | A page beside the app's menu | None; status badge | Follow, fullscreen, "Find in logs" with matches, timestamps and debug toggles, copy or download visible / full log, secrets hidden | Red stderr lines | Force start (queued), Cancel deployment |
| ServerOS | A dialog | None | Line numbers, copy | "The deploy failed." with an explanation and a one-click fix ("Install X and retry") | Retry, Stop waiting |
| temps | A page | Bordered stages, each with time; **only the running or last failed one opens**; AI debug on a failed stage | Per stage: search, level toggles, copy, line numbers | **A banner on top: which step, "How to fix:", a button to the right setting, the raw error behind "Show full error", roll back to the last good one** | Redeploy; Cancel and Rollback in More |
| Stormkit | A card | Commands as a list with seconds; click to open the output; the last one opens while running | Line numbers, no search | A red dot on the step | Publish, Restart, Stop in a menu |
| Openship | A page, 2 columns | A small stepper in a side column, "3 / 6" | xterm with search and copy | Recovery dialogs per error (credentials, port) | Stop, Redeploy, Open site |
| ZaneOps | A page with tabs (build log, runtime log, HTTP, terminal, details) | None | Follows; "view in context" | Red badge only | Cancel beside the status; **Details lists what this deploy changed** |
| HivePaaS | A card | None | The fullest toolbar: find with next/previous, copy, download, wrap, timestamps, debug, follow, font size | Status colour | Cancel with a confirm |
| ServerAvatar | A dialog from the history row | None | Copy | **"Last deploy failed at "{step}". The previous version is still live."** | Deploy again |
| seelf, devpush, Peon | A page | None | One log, copy, follows | An alert with the error; seelf: **"Outdated deployment"** links to the newest; devpush: "no longer serving traffic" | Redeploy, Rollback, Promote (seelf), Force rebuild (Peon) |
| Zeabur | The Builds tab | A history timeline | Last 2000 lines, a step picker | **A reason as a sentence** ("The build was interrupted partway. Build again."), details folded | Build again, Compare releases, Roll back |
| CapRover, Reguant, Dokku, Kamal, Capistrano, piku, rack, Deis, flynn, peas, shokku, RootPanel, windmill | No deploy view (CLI or none); phases printed in order | | | "Deploy failed!" in the log | |

What this shows:

- **Steps with their times are rare** (temps, Stormkit, Openship); most show a badge and a log. None shows the parts of one deploy side by side, or what it waited for.
- **The best failure is temps' and ServerAvatar's:** say which step, that the version before is still live, how to fix it, with the button that does it; the raw error folded.
- **Only the step that matters opens** (temps), and the log follows that step (Stormkit).
- **Log tools converge** on search with a count, follow, copy, download, timestamps (Coolify, HivePaaS).
- **An old deploy says so** (seelf, devpush), with roll back to it.

What Stackstead takes and improves (drawn in `v6/views/deploy.js`, `#/deploy/<id>`):

- v6's own row on top (message, state word, commit, who, when, took), its steps list and its log, so the page reads as the row opened wide.
- Steps in v6's words, each with its time, and **its parts under it** (each image built, each check, each part started and checked), with **what it waited for** said in words ("waited 40 s for a build slot") instead of bars. Only the running or failed step is open; clicking a step shows its lines in the log.
- From **temps / ServerAvatar**: a failure says the step, "the version before is still live", one fix with its button, Explain, and the raw error folded.
- From **Coolify / HivePaaS**: the log's search with a count, Follow, timestamps, Copy and Download, secrets hidden.
- From **seelf / devpush**: an old deploy says what is live now, with Roll back to this.
- Left out on purpose (less on screen): tabs, a timeline of bars, a JSON snapshot, a separate details card. What a deploy changed (ZaneOps) is worth having; it goes in an issue, not this drawing.

Drawn 2026-11-28: `v6/views/deploy.js` at `#/deploy/<id>`, reached from each deploy row (**The whole deploy**). Shots: `shots/v6-deploy-failed.png`, `-running`, `-replaced`, `-failed-dark`, `-failed-phone`. Verdict: **approved** by the owner, 2026-11-28.

## What the references do for an app's files (Files and SFTP, #815)

Compared on 2026-11-28, before anything was drawn. I read Dokploy, Coolify and ServerOS in code; a Sonnet study read the other 22.

| Product | Where | Reaches the files by | What you can do | Safety and limits |
|---|---|---|---|---|
| ServerAvatar | The app's **Files** tab, "Browse, view and edit this application's files." | Every command runs **as the site's own Linux user** (`runuser`), never root: path checks miss symlink tricks, the user's rights are the real wall | List (name, size, modified, owner, permissions), search, upload by drag with a queue and Stop, new file and folder, rename or move, copy, zip and unzip as background jobs, permissions in words, an editor that **keeps the last 5 versions**, bulk actions, **a Trash with Restore** ("Delete permanently instead" is opt-in), "What is using this space" | **View and Manage are separate rights** (contents need Manage, so a viewer cannot read `.env`); 5 MB editor, 50 MB upload, chunked resumable uploads to many GB, zip-bomb limits, refuses when the disk is nearly full. SFTP = real Linux users with keys, an `ssh-users` toggle, "container login" for Docker apps |
| Zeabur | A service's **Files** tab | `tar`/`find` through Kubernetes exec as the signed-in person; **a debug container mounting the same volumes** when the image has no tools | **A Volumes table first** (path, kind, "Kept", "Lost when replaced", Read-only), then folders: preview, edit, download, rename, delete, upload (100 MB a file) | Delete says it is gone "for every replica that mounts it… unless the volume is backed up"; **secret mounts never shown**; no folder download (a tar could reach a secret below) |
| Coolify | A resource's **Files** | `docker exec` in the running container, a container picker | Name, perms, owner, size, modified; upload (1 GB), new file and folder, chmod, rename, delete with a confirm, edit, download a file or folder | Needs the terminal right; "Container is not running" when stopped; too big: "Use the terminal or a volume backup instead" |
| ServerOS | A machine's **Files** (the whole server) | Its daemon | Folders, a path box, edit and save, upload, download, delete with a confirm | **Opens only after a two-factor unlock**, "locks in" a few minutes, "Lock now" |
| HivePaaS | Two dialogs by the terminal, no browser | Docker copy (tar) | Import files to a path; export a path, a folder as tar, gzip or zstd | Streamed so long transfers survive the proxy's timeouts |
| openship, RootPanel, Dokku | No browser | SSH: openship turns SSH on for a server with one key or a password; RootPanel gives each customer a Linux user | SFTP with the server's own sshd | Whole-server access, not one volume |
| Dokploy, temps, CapRover, ZaneOps, Peon, seelf, devpush, Stormkit, windmill, Kamal, Capistrano, piku, rack, Deis, flynn, peas, shokku, Reguant | None (a terminal at most; Peon offers a FileBrowser app template) | | | |

What this shows:

- **Only ServerAvatar, Zeabur, Coolify and ServerOS have a file browser**, and only Zeabur starts from **the volumes** and says which data survives a redeploy. Coolify and ServerAvatar browse the running container, so a stopped app has no files.
- **SFTP everywhere is the server's own SSH**: whole-server, or a Linux user per customer. **No one gives SFTP to one volume.**
- **The safety ideas worth taking:** run as the app's own user (ServerAvatar), read rights apart from write rights (ServerAvatar), secrets never shown (Zeabur), a two-factor unlock that locks again (ServerOS), and a delete that can be undone.

What Stackstead takes and improves (drawn in `v6/views/files.js`, the app's **Files** tab):

- **Start from the volumes** (Zeabur): each volume, the parts that share it, its size, Read-only, and that it is kept through deploys and in last night's backup. Then its folders.
- **Reached by a small helper container that mounts only that volume**, as the part's own user (ServerAvatar's reasoning, Zeabur's debug container): it works when the app is stopped or its image has no shell, and it can never see the rest of the server.
- **The usual actions, nothing more**: upload by dragging (resumable for big files), new folder, download a file or a folder as `.tar.gz`, rename, delete, view and edit text up to 1 MB. **A delete says the file stays in last night's backup**, with the date, instead of a separate Trash: Stackstead's backups are the undo.
- **Rights**: everyone who sees the app sees names and sizes; developers and up open, download and change files; `.env`-like files open only for admins.
- **SFTP for one volume, off by default** (nobody has it): a user name per volume, your SSH key or a generated password, its own port, ends by itself after 7 days unless kept, every login and change in Activity.
- Left out on purpose (less on screen): permissions editing, compress and extract, bulk actions, an editor with versions, a disk-use chart.

Drawn 2026-11-28: `v6/views/files.js`, the app's **Files** tab (`#/app/teme/files`). Shots: `shots/v6-files-volumes.png`, `-folder`, `-sftp`, `-phone`. On a phone, Rename and Delete sit behind a row's opening (not drawn yet). Verdict: **approved** by the owner, 2026-11-28.

## What the references do for a restore (the Restore page, #811)

Compared on 2026-11-28, before anything was drawn. The restore study (#196, 2026-11-10) read Dokploy and Coolify in code and every other reference with a research pass; ServerOS and ServerAvatar joined the references after it, so I read both in code now.

| Product | Where | What a restore does to the live data | Before it changes anything | Undo |
|---|---|---|---|---|
| ServerAvatar | A dialog, then a progress view ("Don't leave this page"), and a list of restores | Writes over the application or database | **"What to put back"** (choose the parts); type the domain to confirm; **"Create a copy of the current application first"**, on by default ("No copy will be taken, so this can't be undone" when off) | **"Undo this restore"**: puts back that safety copy |
| ServerOS | A dialog from a backup's row | Writes over the service's data | "Its data on <machine> goes back to how it was <when>. Anything written since is replaced."; type the service's name | A snapshot **"Taken before a restore"**, and **"Undo the restore…"** from the history |
| Zeabur | Restore makes **a new database**, then "point services here" | Nothing until you point services at it | A review before every change | The original is kept |
| temps | In place, **a clone into a new service**, or a moment in time | "Overwrite live database?" | | |
| HivePaaS | In place | The old folder is moved aside | Type the app's name | Put back if the restore fails |
| openship | A wizard | In place, no undo | Review, download and verify, type the name | None |
| Dokploy, Coolify, devpush, Peon | A dialog or form | In place | Little or none | None (devpush copies the current volume first) |
| CapRover, Dokku, the rest | By hand, or none | | | |

What this shows:

- **Most write over the live data first.** Only Zeabur and temps restore beside it; ServerAvatar, ServerOS and HivePaaS keep a copy so it can be undone.
- **No one lets you look at the restored data before it goes live**, and no one checks it (tables opened, keys counted, the app answering) before you choose.
- **Choosing the parts** (ServerAvatar's "What to put back") lets you put back only a database.

What Stackstead takes and improves (drawn in `v6/views/restore.js`, `#/restore/<app>`):

- **A test copy first** (Zeabur, temps): the backup comes back into new volumes and a copy of the app at its own address, behind a password shown once. Nothing live changes until Apply.
- **Checks you can read**: each part opened and counted, the web part answering on the copy. Nobody does this.
- **What to put back** (ServerAvatar): a tick per part, all ticked; untick one to keep its live data.
- **What Apply changes, in plain words** (the study's point): replaced, left alone, how long it is down, and what is kept for Undo; with the warning that anything written since the backup is not in it.
- **Undo for 7 days** (ServerAvatar, ServerOS, HivePaaS): what Apply replaced is kept, labelled "before restore".
- The four steps (Choose, Prepare, Check, Apply) as v6's step bar; Discard at any point before Apply.
- Left out on purpose: typing a name to confirm (the copy is checked first and Undo exists; it is for direct overwrites), a separate list of every restore (Activity records them).

Drawn 2026-11-28: `v6/views/restore.js` at `#/restore/<app>`, reached from Backups, **Restore** (its confirm now opens this page). Shots: `shots/v6-restore-preparing.png`, `-ready`, `-choose`, `-apply-confirm`, `-applied`, `-ready-phone`, `-preparing-phone`. Verdict: **approved** by the owner, 2026-11-28.

## Moving in from Dokploy, in v6 (the Imports pages, #811)

The references for moving in were compared on 2026-11-16 (the section "What the references do for moving in" above; every reference read in code, ServerOS and ServerAvatar included), and the flow was approved then and built from `v3/import-dokploy-2.html`. This piece draws that flow in v6; nothing new is added to the design.

What the references showed, in short: only temps brings in a whole other panel, and it leaves DNS to you; nobody copies the data and checks it on both sides, runs on temporary addresses first, switches one service at a time, switches back, or keeps a report of the move.

What the v6 drawing shows (`v6/views/moves.js`):

- **Moving in** (`#/moves`): your moves, each with its step and how many services are switched; **Start a move** with Dokploy's address and an API key, "Connect, reading only". Coolify and CapRover named as later; a Compose file is from Add an app. Reached from **Add an app, Comes from: From Dokploy**.
- **One move** (`#/move/<id>`): v6's step bar (Connect, The report, Copied and checked, Switching, Let Dokploy go). Finished steps fold to one line each (the SSH line and the server's identity; the report's counts with Download; what was copied, the same on both sides). The step you are on is open:
  - **Switching, one service at a time**: each address with its temporary address to look at first, the DNS record to set (or set by Stackstead when Cloudflare holds the domain), **Switch** (the record shortened, pointed, checked from outside), **Leave behind**, and **Switch back** for 7 days.
  - **Let Dokploy go**: once every service is switched or left behind; removes the SSH line, the move's keys and the API key, and leaves Dokploy itself as it is.
- **The report**, kept: each item graded (Moves as it is, Moves with a change, Needs you, Left behind) with why.
- Beside it: from, to, who started it, Ask about this move.

Drawn 2026-11-28: `v6/views/moves.js` at `#/moves` and `#/move/<id>`. Shots: `shots/v6-moves.png`, `v6-move-switching.png`, `-switch-confirm`, `-all-switched`, `-done`, `-switching-phone`. Verdict: **approved** by the owner, 2026-11-28.

## Getting in, in v6 (the sign-in pages, #811)

The references for getting in were compared on 2026-11-15 (the section "What the references do for getting in and the first run" above; every reference read, ServerOS and ServerAvatar included), and the owner agreed its five additions then. This piece draws the pages outside the dashboard in v6, with the live pages' own words where they exist; nothing new is added to the design.

What the v6 drawing shows (`v6/views/signin.js`; a row of links on top steps through the pages, the drawing's own):

- **Sign in**: email and password; a wrong one stays vague about the cause and says the pause to come ("Two more tries, then sign-in pauses for 15 minutes").
- **Two-step sign-in**: the code goes on by itself; how long a sign-in lasts on this device (14 days, as `auth.SessionTTL`); who can reset it for a lost phone, by name.
- **No way in**: the right password, and the real reason (an instance admin paused the account) with who can change it.
- **Sign-in ended**: nothing was read or changed since; signing in again goes back to the same page with the unsaved value put back.
- **Forgot your password**: a link by email, once, for 30 minutes; **with no mail**, said plainly, with the admin to ask.
- **Set a new password**: twice; every other place is signed out; the link works once.
- **First setup**: opened from the installer's one-time link; workspace name, email, password; you become the instance admin and the workspace owner; the page closes for good.
- **An invitation**: who invited you, the role and what it can and cannot do (the role's own words), the apps it covers, choose a password, or sign in if you have an account; when the link ends.
- Left out, as the study decided: open sign-up, a fixed first password, a product tour, signing in by an emailed code.

Drawn 2026-11-28: `v6/views/signin.js` at `#/signin` (`/wrong`, `/code`, `/stopped`, `/ended`), `#/forgot` (`/sent`, `/nomail`), `#/reset/<token>`, `#/setup`, `#/invite/<token>`. Shots: `shots/v6-getin-*.png` (eleven pages, two on a phone). Verdict: **approved** by the owner, 2026-11-28.

## Back from GitHub, in v6 (the GitHub return page, #811)

The references for connecting Git were compared on 2026-11-14 (the section "What the references do for connections" above; every reference read, ServerAvatar included), and the flow was drawn then in `v3/connect-git.html` ("back from GitHub in three endings") and built as the live GitHub return. This piece draws it in v6, with two ideas from that comparison: **what GitHub granted, read back** (Coolify), and **why it did not finish** in words (Stormkit's "The GitHub App setup link expired or was already used").

What the v6 drawing shows (`v6/views/github.js`, `#/github/<ending>`; a row of links steps through the four endings, the drawing's own):

- **App made**: GitHub is connected, the app's name, what GitHub granted (read code and commit checks; write checks and deployments; nothing else), then **Add an account on GitHub** or Later.
- **Account added**: the account, the repositories GitHub shares with the workspace, **Change on GitHub**, and **Back to Add an app** (where you started) or Settings, GitHub.
- **Waiting for an owner**: GitHub asked the organisation's owners to approve; what an owner does, and where on GitHub; it shows by itself, checked every minute; you can add your own account meanwhile.
- **Did not finish**: why (the link was used or more than an hour old), that nothing was saved here or changed on GitHub, the other reasons it stops (Cancel on GitHub, a taken name, GitHub cannot reach the server), **Try again**.

Drawn 2026-11-28: `v6/views/github.js`. Shots: `shots/v6-github-made.png`, `-added`, `-waiting`, `-failed`, `-added-phone`. Verdict: **approved** by the owner, 2026-11-28.

## What the references do for an app's variables, when the app has several parts (#900)

Compared on 2026-11-29, after the real test (#878) showed the live Variables tab listing Telema's ten shared variables three times (once shared, once under `telema`, once under `telema-worker`), mixing the databases' own settings with the app's, and having no place for a variable only one part gets (`TELEMA_PROCESS=worker`). The v6 drawing (`views/apps.js`, `tabVars`) has one list "given to every part", grouped by source, and never drew per-part variables. All 25 references read: Dokploy, Coolify and ServerOS in code by me; the other 22 by two helpers, in code.

| Product | Shared and per-part | What the platform sets | Secrets | Changes, bulk, checks |
|---|---|---|---|---|
| Dokploy | Environment variables in a dialog (one text box); a service only gets one if it writes `${{environment.NAME}}` | Not shown | One eye toggle for the whole box | "Unsaved changes" note; whole-box editing |
| Coolify | One table for a Compose stack; each row says **which services use it** ("Used by Compose: web, worker"); a filter by service and by kind; shared values at team/project/environment by reference | **Managed** rows marked; values written in the Compose file shown read-only | "Shown once" locked values | Notes per variable, build/run time, required, literal; `.env` text view |
| ServerOS | No variables editor: `.env` is a shared file kept between releases | — | — | — |
| ZaneOps | Per service and per environment; a service references a shared one with `{{env.NAME}}`, it is not listed | System variables in a collapsed, locked block | Reveal per row | **Staged changes tint each row** (added, changed, removed) and apply together; Copy as .env |
| Openship | Per service and per project; **every row says its source** (service, compose, project, generated); inherited values are never copied | **Linked database values are a read-only chip "managed by …"** that opens the database | Masked; never re-sent, so never overwritten | Missing required ones listed; **editing a shared value lists the other parts it changes** |
| HivePaaS | Per project and per app; **inherited ones in a read-only block above the app's own**; a "final values" view | Linked app values marked read-only | Masked, one reveal for all | Search, A-Z sort, `${secrets.X}` |
| Temps | Shared in a group; the service shows an **Inherited** block, with "**Overridden by this service's own KEY**" | A collapsed **Provided** block with a lock; warns when your value collides with one | Write-only secrets; audited reveal of plain ones; "convert to secret" | Raw `.env` editor without secrets; import by paste or file with duplicates found; redeploy prompt |
| Stormkit | Per environment; no parts | The database page has "inject variables"; not listed in the tab | Hidden until a logged Reveal | — |
| Zeabur | Per service, grouped by source: set directly, from config files and secrets, filled by the platform | **"From database X"**; editing blocked where the platform sets the name | Per-secret reveal; lock when not allowed | **A draft with New, Changed, Removed per row and Undo**; list/.env toggle; **pasting NAME=value lines adds them all** |
| devpush | One flat list; **each row picks where it applies** (all environments, or one) | — | — | **Paste a .env anywhere** to turn it into rows |
| seelf | One block per service, each a `.env` text box | — | Plain | — |
| Windmill | Workspace variables by path; flows have their own | — | Secret by default | — |
| ServerAvatar | One `.env` file per app; workers have none | Generated credentials read-only, reveal logged | Revealed on request | **Checks before saving** (duplicates, `export` lines, debug flags), a diff, history with restore |
| RootPanel | No variables | — | — | — |
| Kamal | Global `env`, per-role `env` merged over it; accessories (databases) have **their own** env | — | **Clear and secret lists**, secrets by name only, redacted in `kamal config` | Staged until `kamal deploy` |
| Flynn | App-wide and per process type; **`flynn env -t worker` shows what the worker really gets** | Linking writes `DATABASE_URL`, unmarked | Plain | Every change is a release |
| Dokku, Shokku | Per app plus a global set; no per-process variables | Linking writes `DATABASE_URL`, unmarked | Plain | Restart on set (or `--no-restart`); `config:show --merged` |
| Piku | One file per app | Sets `PORT` etc., visible only in `config:live` | Plain | **"configured" vs "what it really gets" views** |
| Convox (Rack) | App-wide; **each service declares which keys it gets** | `<RESOURCE>_URL` etc., hidden | Plain in the list | Staged release, promoted on purpose |
| Peon | Per service, production and preview; shared rows exist but are never applied | Database credentials hidden | Encrypted, masked, reveal needs rights | Masked table with a `.env` toggle; redeploy prompt |
| CapRover, Deis, Peas, Reguant, Capistrano | One list per app | Addons write `*_URI` (Peas) | Plain | Restart or redeploy on save |

What this shows:

- **Nobody solves "one app, several parts" well.** Most keep one bag per app (Dokku, Piku, Deis) or one list per service that repeats shared values or hides them behind references (Dokploy, ZaneOps). The good ideas are scattered: Coolify's "used by" on each row and its filter by service; Flynn's "what the worker really gets"; Temps' "overridden by this part's own"; devpush's "where it applies" on each row.
- **The database's own settings live with the database** in every reference that has databases (Kamal's accessories, Stormkit, Zeabur, Temps). None lists them with the app's variables, as the live page does now.
- **Values the platform sets are best as read-only, with where they come from**: Openship's "managed by" chip, Zeabur's "From database X", Temps' Provided block with a collision warning. Most others leave them as ordinary editable keys, which is how #899 happened.
- **Staged changes per row with Undo** (Zeabur, ZaneOps), **paste a whole .env** (devpush, Zeabur, Temps), **check before saving** (ServerAvatar), and **logged reveal** (Temps, Stormkit, ServerAvatar) are worth taking. Stackstead already has staged changes and logged reveal.

The owner agreed to the proposal ("Yes, draw it", 2026-11-29). Drawn as a second version next to the first, which stays at `#/app/telema/variables`:

- **One list, each variable once**, in four groups by where it comes from: **Needs a value** (Deploy waits for these), **Yours**, **Set by Stackstead** (read-only, each saying where from: "From PostgreSQL 18" links to the database), **Kept from .env.example**.
- **Where it applies is said once above the list** ("each one goes to every part unless its line says otherwise"); only the exceptions are labelled, "Worker only", "Web only". A shared value that one part overrides says "Worker has its own"; the part's own says "Its own, over the shared value".
- **A part picker** (Every part · Web · Worker) shows what one part really gets: the shared variables and its own, each name once.
- **The databases' own settings are not here**: a line says PostgreSQL 18 and Redis 8 keep them on their own pages.
- **A change is marked on its row** with a bar, "Changed, not live yet (was …)" and **Undo**; changing a shared value says "Changes it for Web and Worker, at the next deploy".
- **Add one**: name, value, **Applies to** (every part, or one part); pasting a whole `.env` into the name box adds every line, skipping comments.
- **Checks**: a value pointing at `localhost` warns that inside a part that is only the part itself; one of yours named like a value Stackstead sets is added with a warning that it would replace it and stop following the database (the #899 case).
- **Edit as .env** shows the list as text, secrets and what Stackstead sets left out.

Drawn 2026-11-29: `v6/views/vars2.js` (opens at `#/app/telema/variables-2`). Shots: `shots/v6-variables2.png`, `-worker`, `-phone`, `-worker-phone`. Verdict: **approved** by the owner, 2026-11-29.

## What the references do for an app's deployments, when the app has several parts (#901)

Compared on 2026-11-29, after the real test (#878): the live Deployments tab for Telema (web, worker, PostgreSQL, Redis) showed the app's list, then for each part again a progress bar, a log, its own list and its own trigger log; two "latest · Deploying" rows at once without saying which part; and "Every push to main deploys" while both parts ran an image (#890). The earlier study ("What the references do for deployments") was for one service. All 25 references read: Dokploy, Coolify and ServerOS in code by me, the other 22 by two helpers, in code.

| Product | One deploy of several parts | A row | Running | Rollback and history |
|---|---|---|---|---|
| Dokploy | A Compose stack deploys as one unit; one numbered list per app or stack; a global table with a service column and an app/Compose filter | Number, state, title cut short, compact commit | One log for the whole stack | A rollback setting; no rollback label |
| Coolify | Apps: "Deployment history"; Compose stacks: no history, started as a whole, each container's state shown | State, commit, source, server, duration, pull request; filters on each | One log, with find and follow | Roll back to a kept image |
| ServerOS | Deploys are workflow runs of named steps (pull, build, release) | Steps, "N failed in 7 days"; a service shows "Deployed v…" | Steps | — |
| Openship | **One row per project deploy, with a status chip per service** (built, failed, skipped), its reason in a tooltip; **partial failure** and **no changes** states | State, v12, commit message, short hash, build time, **Active / Pinned / Snapshotted** chips | Stepper, log, terminal | **The rollback dialog lists which services are rebuilt and which are left, with the variables' diff** |
| seelf | **The deploy card holds a box per service**, each with its image | Environment, state, queued/started/finished, short commit; "outdated" when a newer one exists | Running colour, a console log | Redeploy; Promote to production |
| ZaneOps | Per service, or one row for a whole stack | State, time ago, commit line, `image:tag`, short hash, **"Redeploy of …"**, trigger badge | Spinner and a live timer in the row | **In-flight deploys apart from previous ones; the live one pinned on top** |
| Temps | Per project and environment; a stack is one row | Environment, short commit or source, author, time | Ordered stages | **"Rollback to this"**, and roll back to the last good one in one click |
| Stormkit | Per environment; a team-wide list with an app chip | State, commit, author, branch, duration, **"published"** | Spinner | **Built is not live: the published one is live**, Publish to roll back |
| Zeabur | Releases per service, merged with events | "Release N", **Current**, ready N/M, **image tag shown, digest in a tooltip** | Ready N/M | **Compare with the current release before rolling back** |
| devpush | Per project | State, environment, commit, short SHA, **Current / Previous** | Log with follow, a failure alert | "Roll back to <sha>?" |
| HivePaaS | Per app | Coloured edge, commit, short hash, who, duration, image tags; trigger user/webhook/API | "Deploying" badge in the header | Cancel only |
| ServerAvatar | Per app | Commit, state, short hash, branch, **trigger: manual, webhook, redeploy, initial**, duration | Steps, "failed at <step>" | — |
| Deis | **A release covers every process; `deis ps` shows `web.1 up (v2)`** | `v4 3 minutes ago gabrtv deployed d3ccc05`; config changes are releases too | — | **A rollback is a new entry: "user rolled back to v2"** |
| Convox | A release covers every service; **`convox ps` has a RELEASE column**, so old and new copies show side by side | ID, state ("active" for the current one), build, created, description | "Waiting for app to be ready", "Promoting" | Rollback copies the old release forward; history never rewritten |
| Flynn | **A release (what) and a deployment (a run, with state) are separate** | ID, created | Job states | Rollback makes a new deployment from an old release |
| Kamal, Capistrano | Whole app, per host or role, in raw output | Audit log lines | Named steps per host | `kamal rollback VERSION`; "rolled back to release …" in the log |
| Peon, Reguant | Per service; a database is its own service | State, short SHA, message, trigger, force-rebuild/restart-only | Polling every 2 s, streamed log, download | "Rollback to this deployment?" |
| CapRover, Dokku, Piku, Peas, Shokku, Windmill, RootPanel | Per app, or no history at all | Version, image, time (CapRover); builds list (Dokku) | Log lines | Per app, unlabelled, or none |

What this shows:

- **Only Openship and seelf show one deploy covering several parts**: Openship as a status chip per service on one row, with partial failure; seelf as a box per service inside the deploy. Everyone else has one list per service, or one row for a whole stack that says nothing about its parts. No reference repeats the list per part, as the live page does.
- **The live version is marked apart from the newest one**: Current (devpush, Zeabur), pinned on top (ZaneOps), published (Stormkit), active (Convox).
- **A rollback is best a new entry that says what it went back to** (Deis "rolled back to v2", Convox, Capistrano), and the best confirm says what it changes per part (Openship, Zeabur's compare).
- **Long images: the tag shown, the digest in a tooltip** (Zeabur, ZaneOps, seelf); commits cut to 7 characters. No reference prints a full digest as a title.
- **What started it** (you, a push, CI, the registry, a rollback) is a label on the row in most; **no reference keeps a delivery history** for webhooks or registry checks, which Stackstead's trigger log does.

The owner agreed to the proposal ("Yes, draw it", 2026-11-29). Drawn as a second version next to the first, which stays at `#/app/telema/deployments`:

- **How new versions arrive, at the top**, in the app's own terms ("from the registry: ghcr.io/…/telema, tag latest, checked every minute"); **Deploy** is off while a deploy runs, and says why.
- **A deploy in progress in place**, with a chip per part ("Web starting", "Worker waits for web") and its steps; **the live deploy pinned in a frame, "Live now"**.
- **One row per deploy, with a chip per part it covered and how that part did** (PostgreSQL 18 started, Web live, Worker failed its health check); a **Partly failed** state that says which part kept which version; **the failed copy's last lines** in the row (#896), with Explain.
- **Versions as the tag and a short digest**, the full digest on hover; a commit as its 7 characters and message; what started it (You, Registry), when, how long; "built here from Git" when it was.
- **A rollback is its own entry**, "Rolled back to the 9:07 PM deploy"; **Roll back to this** opens a confirm listing each part's change from what is live now, that databases are not touched and variables keep their values; a row whose version is live says "This version is live" instead.
- **A filter, not repeated sections**: Every part · Web · Worker · PostgreSQL 18 · Redis 8, and a state.
- **One "What asked for a deploy" table** with a Parts column; registry checks that found nothing new are one "last checked" line.

Drawn 2026-11-29: `v6/views/deploys2.js` (opens at `#/app/telema/deployments-2`). Shots: `shots/v6-deployments2.png`, `-worker`, `-phone`, `-worker-phone`. Verdict: **approved** by the owner, 2026-11-29.

## What the references do for an app's logs, when the app has several parts (#904)

Compared on 2026-11-29, after the real test (#878): the live Logs tab had one layout for *Every part* (time range, chart, errors per part) and another, older one when a part was picked (Live / Search kept output, no chart, no time range); the two disagreed ("3 errors in telema" against "telema has not been deployed yet"); part names were cut short (`telema-work…`); and it had no download, copy, line limit or sorting, which Dokploy has. All 25 references read: Dokploy, Coolify and ServerOS in code by me, the other 22 by two helpers, in code.

| Product | Live and kept | Several parts | Controls | Copy, download, links | Old or failed copies |
|---|---|---|---|---|---|
| Dokploy | One layout | One container at a time, picked from a list | Lines (100–5,000), time (1 h to 30 days, all), level read from structured logs, search, timestamps, pause | Copy, **download** (`.log.txt`), **AI analysis** | — |
| Coolify | One layout | One viewer per container | Lines (up to 50,000 or all), follow, find, level, colour by level, timestamps | Copy, download, download all, full screen; **a table view with Time, Type, Message, Service, Deployment** | Lines say their deploy |
| ServerOS | **One page, one layout: "Live" and "Everything kept" are a time choice** | **One stream with Service and Machine filters** | Level, search, follow/pause with "N new", load older lines | **CSV download**; **"show the lines around this one"** | — |
| Temps | Live tail and a search explorer apart, **with the same columns** | Explorer combined, a Service column (full name on hover) | Pause with a buffered count, level chips, columns menu, time range, facets | Copy, NDJSON download | **Logs kept from torn-down and failed containers** |
| Zeabur | One component: Follow, Previous, History | One service; replica picker with restart counts | Range, wrap, timestamps, search with `-` to exclude, **severity chips with counts** | `.log` download | **"Previous": the last container's output** |
| HivePaaS | Tabs: Aggregation, one per instance, History | Per instance plus an aggregate tab | Since, duration, lines, level presets, **regex and match case** | Copy, `.log` download, `?search=` link | — |
| ZaneOps | Same layout; filters in the address | Container picker; each line carries its id | Time after/before, level, query | **"View in context": a link to one line with the lines around it** | Old containers in the picker |
| devpush | One page, refreshed | **Combined, a badge per line with the service** | Date presets, keyword, 200 lines | — | Past deploys in a filter |
| ServerAvatar | One panel | A source picker | Lines (100–5,000), follow, wrap, **newest first**, level, search, **"Jump" with unseen count** | Copy visible, download | — |
| Openship | Terminal per service | One terminal tab per service | xterm search | Copy, download | "exited with code" line |
| Stormkit, seelf, Windmill | Per deploy or per job | — | Sort, wrap; copy | Copy | Kept with the deploy |
| Dokku | `logs`, plus **`logs:failed`** | **Combined, `app[web.1]:` coloured per process**; `-p web` | Lines, tail | — | Lost on redeploy |
| Piku | Tail | **Combined, `web.1 |` padded to one width** | — | — | Kept in files |
| Flynn | `log -f` | Combined, `web.<job>`; `-t` per type | Lines, raw, split stderr | — | By job id |
| Kamal | `app logs -f` | Per host block | **Lines, since, grep**, timestamps | — | `--container_id` |
| Convox | `logs` follows | Combined with a prefix | **Since, filter** | — | Central store |
| Peon | One view, refreshed | One container | Tail picker | **Download full, with archives** | **Last 5,000 lines archived before a container is removed, shown in the same view** |
| Deis, Peas, CapRover, Shokku, Reguant, Capistrano, RootPanel | Snapshot or none | Combined, or none | Lines only | — | Central store (Deis, Peas) or lost |

What this shows:

- **One layout for live and kept is the norm** (Dokploy, Coolify, ServerOS, Zeabur); ServerOS makes "Live" just one choice of time. Temps keeps them apart but with the same columns. No reference changes layout when a part is picked, as the live page does.
- **Several parts: one stream with the part on each line** (ServerOS, Coolify's table, devpush, Dokku, Piku), filtered by part; Piku pads the prefix to one width so lines align; Coolify's table adds the deploy.
- **Copy and download are expected** (Dokploy, Coolify, ServerOS CSV, Zeabur, HivePaaS, ServerAvatar); **a line count and newest-first** are common (Dokploy, ServerAvatar).
- **Lines of a copy that died or failed** stay readable only where someone kept them on purpose: Peon's archive, Temps' retained containers, Zeabur's Previous, Dokku's `logs:failed`. That is what #896 needs.
- **Worth taking:** ServerOS's "lines around this one", ZaneOps' link to one line, Zeabur's severity chips with counts, the "N new" while paused (ServerOS, ServerAvatar), Dokploy's AI analysis (Stackstead's Ask).

The owner agreed to the proposal ("Yes, draw it", 2026-11-29). Drawn as a second version next to the first, which stays at `#/app/telema/logs`:

- **One layout; the part is a filter** (Every part · Web · Worker · PostgreSQL 18 · Redis 8). **Live is one choice of time**, beside the last hour, 24 hours, 7 days and a picked range. Search finds text as written, on Enter.
- **Level chips with counts** (All 24 · Errors 7 · Warnings 3), counted the same way for every view.
- **The chart of lines over time**, red where most are errors; a bar narrows the time to its minutes. **Errors per part** under it, each a filter.
- **One stream with Time · Part · Level · Message**: the part's full name with a coloured dot.
- **Lines of a copy that is gone stay**, under a banner naming it ("From the copy of the failed deploy at 8:42 PM, stopped at 20:43:13"; "From Worker's copy of the 8:42 PM deploy, replaced at 21:06"), each line marked with a red edge (#896).
- **On each line: Around** (the lines just before and after, from the same part, the line highlighted) **and Link**.
- **A toolbar**: how many lines (100 to 5,000), oldest or newest first, wrap, times on or off, Pause with "3 new" when live, **Copy**, **.log** and **.csv** downloads, **Ask**.
- On the phone the message goes under the time and part; Around and Link stay visible.

Drawn 2026-11-29: `v6/views/logs2.js` (opens at `#/app/telema/logs-2`). Shots: `shots/v6-logs2.png`, `-worker`, `-phone`, `-worker-phone`. Verdict: **approved** by the owner, 2026-11-29.

**Many parts (owner, 2026-11-29: "what if there are more parts aside these 5?"; approved the same day).** The part picker of the three second versions (Variables, Deployments, Logs) is one shared piece, `v6/views/partpick.js`: up to five parts, a row of buttons; more, one **Part** menu with "Every part (8)" first, then the parts grouped as the parts map groups them, **Runs its code** and **Keeps its data**, each with its error count on Logs. Dokploy, Zeabur, ServerOS and Coolify also pick a part from a menu; none keeps a button per part. With more than five parts, the errors-per-part line names only the parts with errors, then "The other 7: no errors". Drawn with Bingegy as the real app has it (web, three workers, PostgreSQL 18, Redis 8, Meilisearch, Files; #722), without changing the data the first versions draw from. Shots: `shots/v6-logs2-many-parts.png`, `-phone`.

## What the references do for an app's parts map, on a narrow screen or with many parts (#906)

Compared on 2026-11-29, after the real test (#878): with the assistant open the page narrows, and the Overview's **Its parts** map keeps its full-width positions, so the boxes pile on each other (Telema under Telema DB, the worker under Files) and the lines run through them; Bingegy's real 8 parts would crowd it too. All 25 references read: Dokploy, Coolify and ServerOS in code by me, the other 22 by two helpers, in code.

| Product | Shape | What a part shows, and the lines | Narrow screen | Many parts |
|---|---|---|---|---|
| **Zeabur** | **A map with lanes laid out by the code, left to right (Web, Internal, Workers, Data), no dragging**; parts in a lane ordered to cross fewer lines, a lane wraps into up to 3 columns | Name, state, its problem; **solid lines for declared connections, dashed for inferred**, the kind on hover; a quick look on click | **A phone gets a list; the map is shown only when it would be readable at its fitted size** | **From about 13 services, a list**: a table with search, state and kind filters, sort, live CPU and memory; zoom and fit on the map |
| Openship | A map (xyflow): fixed columns (traffic, services, databases, linked), dragging saved in the browser | Icon, name, state, a pending-change flag; lines are "starts after" and public routes | Pan and zoom only; no phone handling | Zoom and fit, full screen; no search |
| Dokploy | **A card grid**: 1, 2 or 3 columns | Type icon, name, description, state, a tick box for acting on several | Reflows | Tick boxes for many at once |
| Coolify | **List or grid, your choice** (grid 1 to 4 columns) | Name, type, state, tags | **The list on a phone** | A filter and tags |
| ServerOS | A list of the project's apps and services | Where each runs; **"Connect to" another service, in words** | Reflows | — |
| ZaneOps | A card grid (1 to 4 columns) with search | Icon, state dot, address, image or branch, volumes | Reflows | Search, acting on several |
| HivePaaS | A table | Name, kind, state | — | Search, kind filters, sort, pages |
| Temps, devpush, seelf, Stormkit, ServerAvatar, RootPanel | Cards, tabs or tables | Name, state, health, restarts (devpush) | Reflows | Search at most |
| Shokku | A card per process; linked services on their own tab | Scale, CPU and memory limits; **linked / not linked, with link and unlink** | One column | — |
| Convox | `convox scale`: a table of service, desired, running, CPU, memory | **A resource lists the apps that use it** | — | — |
| Dokku, Flynn, Deis | Text reports and tables | Links queryable from both ends (Dokku); state and release per process | — | — |
| Kamal, Piku, Peas, CapRover, Peon, Reguant, Capistrano | Raw lists, a table, or nothing | State at most; no links | Responsive grid (Reguant) | — |

What this shows:

- **Only Zeabur and Openship draw a map; nobody else draws the lines at all.** Stackstead's map (what reaches what) is rarer than it looks; the others say links in words or not at all.
- **The map that holds up is Zeabur's: lanes laid out by the code, no dragging, and a list when the map would not be readable** (a phone, a narrow window, or about 13 parts). Openship's dragging, saved per browser, still leaves a phone with pan and pinch.
- **Everyone else falls back on a list or a grid that reflows**, with search and filters for many parts. Coolify lets you choose list or grid and always lists on a phone.
- **Lines are worth a word on hover** (Zeabur: declared or inferred); **links in words** (ServerOS "Connect to", Convox "used by") work where a map cannot.

The owner agreed to the proposal ("Yes, draw it", 2026-11-29). Drawn as a second version of the Overview with the new map in place of the first; everything else on the Overview is as it was. The first stays at `#/app/telema`:

- **Lanes laid out by the page, not pinned to percentages**: Internet · Runs its code · Keeps its data, each part in the flow of its lane, so boxes never overlap; the lines are drawn after the boxes are placed and again when the map's size changes.
- **The map's own width decides, not the window's**: when the map is narrower than it needs (the assistant open, a phone), it becomes **a list in the same two groups**, saying so: "The map needs more room here, so this is the list. It comes back when there is room." More than 10 parts start as the list.
- **The list says the links in words**: "Reached from the internet · Reaches PostgreSQL 18, Redis 8, Files", "Used by Web, Worker"; each part's state, memory, and problem ("Keeps stopping").
- **Each line says what it is when pointed at**: "Web reaches PostgreSQL 18 (DATABASE_URL)"; a part that keeps stopping has red dashed lines, as in the first map.
- **Each box**: icon, name, state dot, memory and CPU (or "Cloudflare R2, off the server" for a part Stackstead does not run, drawn dashed), and its problem in red.
- **A Map · List switch**, remembered per app.

Drawn 2026-11-29: `v6/views/map2.js` (opens at `#/app/telema/overview-2`). Shots: `shots/v6-map2.png`, `-assistant`, `-many-parts` (Bingegy, 8 parts), `-phone`. Verdict: **approved** by the owner, 2026-11-29.

Fixed the same day in all four second versions: some text used colour names v6 does not have (`--warn-t`, `--ok-t`, `--bad-t`), so "Changed, not live yet" on Variables, the part chips on Deployments and the error counts on Logs were drawn black instead of amber, green or red. They now use v6's own `--warn`, `--ok`, `--bad`; the shots were taken again.

**Text colours added to v6 (owner, 2026-11-29: "they use their colours, V6 should be updated").** The note above is reversed: the four second versions keep their text colours, and v6 now has them. `app.css` gains `--ok-t`, `--warn-t`, `--bad-t` in light and dark, the same values as the live dashboard's `--ok-ink`, `--warn-ink`, `--err-ink` (a deeper green, amber and red that read as text on white and on the soft tints). v6's `.ok-t`, `.warn-t` and `.bad-t` classes use them too, so every page of v6 reads the same way. All shots were taken again.

## What the references do for changes waiting for a deploy (the "changes waiting" bar)

Compared on 2026-11-29, after the real test (#878). The live bar, `v2/staged.html`'s descendant, showed **15 not deployed** on Bingegy that were Add an app's leftovers, **2 changes not deployed** right after a fresh deploy, and "3 changes" that listed parts already running (#890, #902); it let a second deploy start while one ran (#908, fixed in 1.5.1); open, it sits over the bottom of the page; its second line ("Deploys from CI or registry watching change only the image; staged changes wait for a deploy from here") is long; Review said "Service telema: Added. Nothing runs until its first deploy" and never which parts a deploy restarts. No reference study had been made for this piece before. All 25 references read: Dokploy, Coolify and ServerOS in code by me, the other 22 by two helpers, in code.

| Product | Staged or at once | Where it shows | Review | Undo, and deploys from elsewhere |
|---|---|---|---|---|
| **Zeabur** | Staged in the browser (variables, domains, storage, sizes, health, schedule) | **A slim bar fixed at the bottom**: "N changes pending" and which kinds ("Variables, Networking"); **a mark on each tab with changes**; leaving asks first | **A plan**: field, before, after; per service its effect ("restarts"); **"Before you apply" warnings**; **"Something changed after you reviewed this. Review it again."** | Discard all, undo one; a later edit of the same thing replaces the earlier one; lost on reload |
| **ZaneOps** | **Staged on the server**: one row per change (add, update, delete, before and after) | A header button, **"N pending changes"**; marks on changed rows | "N changes to apply", grouped by field, before and after | **Discard one or a group**; any deploy takes all pending changes |
| **Coolify** | Saved at once, but it **tracks what changed since the last deploy** | **"Configuration changes, N changes"** in the page header (a small slot on phones) | A list of each change, before and after, **each marked as needing a rebuild or only a redeploy**; missing required variables in their own popup with a link | — |
| Openship | Saved at once | A note after saving: "Saved. Restart to apply runtime changes. Rebuild and redeploy to apply values used when building" | None | **"Apply (restart, no rebuild)"** apart from rebuild |
| Temps | Saved at once | After linking a service: "Its connection variables reach your app on its next deployment. Redeploy to apply the change now." | Names the environments | "Redeploy now", "Later" |
| Peon | Saved, deploy not started | A toast for 30 s: "Redeploy to apply changes. Settings were saved." | None | "Redeploy now", "Dismiss"; lost on dismiss or reload |
| Dokploy | Saved at once, no tracking | A fixed note: "remember to redeploy to apply the changes" | None | — |
| ServerOS | At once; updates wait for a yes | **"Restart needed" on the thing itself**, with Restart now; "Nothing installs until you approve it" | — | — |
| HivePaaS | At once; risky settings applied, then **undone unless confirmed** with a countdown | A dialog | — | Auto-undo |
| Windmill | Drafts per person, saved on the server | "Saved", a **Draft** badge, "Reset to deployed" | A diff | Conflict: "Your draft changed elsewhere" |
| devpush, seelf, Stormkit | At once (seelf redeploys by itself) | A hint at most | — | — |
| Convox | **A release made but not promoted** | Not shown as pending | — | Promote, or never promote |
| Kamal, Capistrano | Files until `deploy` | — | — | git |
| Dokku, Piku, Deis, Reguant, CapRover, Peas, Shokku, ServerAvatar, RootPanel | At once, or restart on set (`--no-restart` in Dokku) | Nothing, or a Save button while editing | — | — |

What this shows:

- **Only ZaneOps and Zeabur keep a real list of changes waiting**; Coolify tracks the difference from the last deploy. Zeabur's is the best to use (one slim bar, a mark on each tab, a plan that says each service's effect and warns before you apply, and "something changed since you reviewed this"); ZaneOps' is the most solid (kept on the server, before and after, undo one or all).
- **Saying what applying does is rare and worth it**: Coolify marks each change as needing a rebuild or only a redeploy; Openship separates restart from rebuild; Zeabur says each service's effect.
- **No reference counts the platform's own changes apart from the person's**: an import or Add an app's leftovers are counted like edits. That is the "15 not deployed" Stackstead showed.
- **A slim bar or a header count, never a block over the page**; ServerOS puts "Restart needed" on the thing itself.

The owner agreed to the proposal ("Yes, draw it", 2026-11-29). Drawn as a second version of the bar; the first (`drawPending` in `app.js`) stays everywhere else, and is hidden only while this drawing is open. A row of drawing links on top steps through the states; the page behind is the app's Overview (second version):

- **One slim line, 44 px, light**, which the page leaves room for (it never covers content): a dot, "**3 changes waiting** · Variables, Settings", **Review**, **Deploy**.
- **A dot on each tab with changes** (Variables •, Settings •).
- **Review**, a side panel: "3 changes waiting in Telema. Saved, not live. Kept until you deploy or undo them, on any device." The changes **grouped by part** (Every part, Web, Worker), each **before → after** with **Undo**; **What deploying does**, part by part ("Web: restarts with 768 MB and the new S3_BUCKET", "Worker: restarts with the new variables", "PostgreSQL 18, Redis 8: not touched", "Building: nothing is built: the image stays the same"); **Before you deploy** warnings (S3_BUCKET moves where files are kept); one line on CI and the registry; **Deploy** and **Undo all**. While Review is open the bar steps aside.
- **Changed since you looked**: "Something changed since you opened this: Ada set Web's memory to 768 MB. The list below is up to date."
- **A deploy is running**: "**A deploy is running** · your 3 changes wait for it", Deploy off (#908).
- **Never deployed** (Bingegy): not a count of changes but "**Bingegy has not been deployed yet** · 8 parts, set up by Add an app", **Deploy for the first time**; its Review says what starts first (the databases, each waited for) and then the parts, and that 14 variables still need a value, so the deploy waits, with **Set them**. No tab marks: nothing was changed.
- **Phone**: the bar across the bottom with the count and **Review**; Deploy is in Review.

Drawn 2026-11-29: `v6/views/changes2.js` (opens at `#/app/telema/changes-2`). Shots: `shots/v6-changes2-waiting.png`, `-review`, `-fresh`, `-running`, `-never`, `-never-review`, `-phone`, `-review-phone`. Verdict: **approved** by the owner, 2026-11-29.

Fixed after approval, 2026-11-29 (the owner: the bar's Deploy did not change after deploying from Review): Deploy now hands the changes to that deploy. They leave "waiting"; the bar follows the deploy ("Deploying your 3 changes · Web and Worker restarting, 1 of 2", with Watch), then says "Your 3 changes are live" for a few seconds, then goes. A second Deploy does nothing while one is starting. The drawing's state row has "Start again" to bring the sample changes back.

## Settings: where every setting lives, as they grow (study, 2026-11-29)

The owner: "some of the options/settings/configurations were not properly built/organised and laid out, so they are scattered and the more we add more fields the more it gets worse". Studied before any drawing: all 26 references (read from their code), and an inventory of every setting Stackstead has today.

**What Stackstead has today (the inventory)**
- About 180 settings over 7 scopes: installation ~18, workspace ~40, server ~25, app ~50 for one part plus ~14 per extra part. About 40 are "Coming soon".
- **A part has no settings of its own.** Every part's lines are merged into the app's sections. One part is guessed as "the app" (`mainPart`), and the others are added with a "name:" prefix. So a two-part app shows one part's Code and Health as the app's, and a database-only app (SISE) shows empty Code, Health and Addresses.
- **The same setting in two or three places:**
  - branch (Code & build and Environments);
  - previews (Settings and Environments);
  - addresses (the Domains tab and Settings > Addresses);
  - the deploy group (three entries to one sheet);
  - backups (workspace settings, the control server and the Backups page);
  - people (workspace and installation);
  - registry login (workspace and app).
- **Rows in the wrong scope:** part names and part deletes in the app's Danger zone (#1018); the app's name in its Danger zone, though renaming isn't dangerous; per-environment lines inside Notifications.
- **Sections of grey:** Addresses 5 of 7 Coming soon; Deploy behaviour 5 of 7; Previews, the workspace's Stackstead way and the server's Disk & clean-up entirely.
- Settings live on other pages too: Environments, Domains, Variables, Backups, and sheets.

**How the references do it**

| | Scopes and navigation | Keeping many fields manageable | Danger | Where it gets messy |
|---|---|---|---|---|
| Coolify | Each scope has its own page; an app has a **grouped sidebar**: Settings, Observe, Deploy, Automation, Operations, Danger Zone. The open page lists its sections under it | Titled cards, help per field | Last group, whole resource only | Build & deploy titled twice; container tuning over three pages |
| HivePaaS | App rail of **five labelled groups**: Deploy and routing, Config and data, Runtime and scale, Automation, Operations | One page and form per item; nav built from the app's kind | Own page, typed confirm | ~19 pages; the same things at project and app level |
| ServerOS | Workspace settings in 4 groups | **Search over settings with keywords**, landing on the section; every setting one row: label and hint left, control right | Nav item; typed confirm | Very large pages |
| ZaneOps | **Same shape at every level**: Details first, Danger Zone last; a sticky anchor list on one page | **Staged changes applied on Deploy** | Last section of every scope | One 1,254-line file |
| Zeabur | One page of sections built from what applies to the kind of service; a jump bar | One shared draft; **a dot on each section with unsaved changes** | Bottom group; a service is deleted from its own menu | Variables, networking and storage are tabs too |
| Shokku | Tabs by noun; **the Settings tab only holds rename, clone and delete** | Each card saves itself | That small Settings tab | Domains at two levels |
| Temps | Few pages, each with a one-line description; named sections reached by `?section=` | Never folded; rare items go last | In General | Reshuffled several times (many old routes) |
| devpush, Peon, Stormkit | One page with a section nav; one Save that appears when something changed | Description under each section title | Last section | Two-level routes (devpush); 9 sections, no anchors (Peon) |
| Dokploy | One tab row of up to 11 at app level; ~25 instance pages | An **Advanced tab of nine unrelated cards** | In the header | The tab row overflows; runtime settings over three tabs |
| Openship, Windmill | ~14 and ~25 flat tabs | Windmill: **a typed definition per field**; the same header on every page | Bottom of Settings | Health in three places (Openship); flat lists too long |
| Dokku, Kamal (CLI) | Dokku: one namespace per concern; Kamal: one file, root → role inheritance | **Show the value in effect and where it comes from**: Dokku's `report` (set, global, computed); `kamal config` (merged) | Typed name | About 40 namespaces; env at several levels |
| Deis, Flynn, Piku, Capistrano | One noun per concern: config, limits, scale, domains | No-argument commands show the current values; `doctor` shows the effective config | Typed name or yes/no | The same flag with different syntax |

**The lessons**
1. **One home per setting**, at the level it affects. Every reference that put a setting at two levels got messy.
2. **A part is a thing with its own settings.** Coolify, ZaneOps, Zeabur and HivePaaS give each service its own page; none merges parts into the app's sections.
3. **A small, named group list, the same shape at every scope**: General first, Danger last (Coolify, HivePaaS, ZaneOps).
4. **Find by search**, landing on the row (ServerOS). Stackstead already has "Find a setting" and "Only what I changed".
5. **One row per setting**, label and hint left, control right, which Stackstead already draws. **Show the value in effect and where it comes from** (Dokku, Kamal); no UI reference does this well.
6. **The Danger zone holds only delete, stop and protect of that scope.** Renaming is General.
7. **Don't fill sections with "Coming soon".**

**The structure (approved 2026-11-29)** and the owner's ruling: "Yes, use the picker".
- Six scopes: installation, workspace, server, app, part, environment. A new setting goes to the scope of who it affects, then to the group named by the question it answers.
- **An app's Settings has the same part picker as Variables, Deployments and Logs**, with **The app** first. The app keeps only what the whole app shares: General, Code & build (one build for every part), Deploy behaviour, Notifications, Its parts, Danger (one Delete: the app and all its parts).
- **A part has only its own groups.** A part that runs code: How it runs, Health & restarts, Memory/CPU/copies, Visitors (only the public part), Danger. A database: Engine & version, Memory & CPU, Who reaches it, Backups (a link), Danger, protected by default. A plain data part: Image, Memory & CPU, Backups, Danger.
- One home per setting: addresses on Domains, branch and previews on Environments, backups on Backups, the registry login in the workspace. Here a line links there and says where its value comes from ("From the workspace").
- No "Coming soon": what is not built is not drawn.
- Search and "Only what I changed" look at the app and every part at once, each hit named "Web · Health & restarts". A part's change that waits for a deploy is named for its part in the changes bar ("Web · Start command").

**Drawn:** `v6/views/settings2.js`, at `#/app/<app>/settings-2` (a part: `#/app/<app>/settings-2/<part>:<group>`). The first version stays at `#/app/<app>/settings`. **Verdict: chosen** (owner, 2026-11-29: "It's good").
**Still to draw after a verdict:** the database link in Variables v2 goes to its part's settings; the parts map offers Settings beside Logs and Variables; the Stackstead way leaves the tab row for a card on Overview.
**Added after the verdict (owner, 2026-11-29, "Yes, add it"):** a Backups group under The app: which workspace plan the app follows (changed on Backups), the parts it includes, and PostgreSQL's every-change saving. Each data part's Backups says "In <app>'s plan". A part's panel on Overview opens Logs v2 on that part, Terminal on that part, and its Settings.

## The Stackstead way: from a tab to Overview's card (2026-11-30)

The owner asked what the tab is for. It shows how an app fits what Stackstead expects (To do), what the app keeps doing its own way on purpose (Exceptions), and what Stackstead does for it. You finish it once; you don't watch it, so it shouldn't be a tab. Moving it was approved with the settings structure. This version **removes** things:
- The tab leaves the row.
- The card that was already on Overview gains one line, "Next: <the first To do>". With nothing left to do, it shows the first exception instead. A hint says what the card is for.
- The card opens the page. The page has a link back to Overview and one line on what it is for. The content is the first version's.

**Drawn:** `v6/views/way2.js`, at `#/app/<app>/overview-3` and `#/app/<app>/way-2`. Shots: `shots/v6-way2-overview.png`, `shots/v6-way2-page.png`. **Verdict: approved** (owner, 2026-11-30: "approved").
