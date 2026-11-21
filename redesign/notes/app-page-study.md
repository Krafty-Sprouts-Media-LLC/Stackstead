# An app's own page: what to learn (2026-11-21)

For `v5/app.html`. Paths are inside `.references/`.

## Version 3 first: the floor
`redesign/v3/project.html` sets what the page must contain: a sentence on how the app is; facts (address, server, environments, last deploy, requests, backups); "Needs attention" with the cause and the fix; every part with its state, running version, CPU, memory and backups; **how the parts connect** (visitors to the public parts, the private ones by name); recent activity. Version 3's frame for the inside of a project (the menu folded to icons, a second column with the sections and the parts) is kept as it is. Version 5 keeps all of that and changes how it is drawn and what you can do from it.

## Openship (`openship-main/apps/dashboard/src/app/(dashboard)/projects/[id]`)
- **A panel beside the page:** the project's name, Open, production or local, its domain or "Add domain", Last deploy (`components/ProjectSidebar.tsx`).
- **Twelve tabs:** Overview, Apps & Services, Domains & Routes, Deployments, Health, Monitoring & Logs, Source & Triggers, Webhooks, Configuration, Settings, Backup, Advanced (`i18n/locales/en/projects.json`, `sidebar.tabs`).
- **The overview** is four stat cards (requests, unique visitors, average response, bandwidth), then cards of facts (Infrastructure: platform, mode, port; Source & CI/CD: repository, branch, auto deploy, webhook), traffic, the services, top paths (`components/OverviewTab.tsx`).
- **Services** are rows: an icon, the name, its address, the port, public or internal, its state; one opens its detail in the same place (`components/services/ServiceListItem.tsx`, `ServicesTab.tsx`).
- Good: the services as rows that open in place; Open and the address always at hand.
- Weak: twelve tabs; an overview of static facts in boxes (platform, mode, port) that nothing acts on; the problem is not first.

## What version 5's app page does with it
- **The answer first:** the name, how it is ("Running, one part needs you"), its address to open, what it is, the last deploy. Deploy and More (restart, preview a branch, copy to another server, ask the assistant, stop) beside it.
- **The problem, with its fix chosen,** in the same form as Home: the worker runs out of memory, 1 GB suggested, Apply. The page follows: the headline, the part's row, the side list.
- **The parts as rows that open in place** (Openship), with version 3's columns: state and running version, live CPU, memory against its limit. Opened: the last lines of its log (the out-of-memory line in red), what it uses, and its own actions (Logs, Terminal, Restart; for a database: copy its connection, open its data, back up now).
- **How the parts connect** (version 3), drawn as lines.
- **Visitors** as on Home, for this app only.
- **Deploys** as a timeline; roll back to any good one in place, with what it does said before it does it; a failed one says why.
- **What it is made of** in a quiet column of lines, each changed where it stands: its address (or your own domain), the code and "Deploy on every push", the server, environments, backups ("Back up now"), variables.
- **Four sections, not twelve,** beside it, from version 3's frame: Overview, Deployments, Logs, Metrics; then Setup: Variables, Domains, Backups, Settings.

## The other references (thirteen with such a page)

| Project | First thing on the page | How the parts are shown | Sections |
|---|---|---|---|
| Zeabur (the best) | Health, "N suggestions", then **Needs attention**: each failing part with its cause, the fix and Logs | A map of cards with real and guessed links; a list past 13 parts or on a phone; a card opens a quick look beside the page | Overview, Logs, Deployments, Usage, Networking, Variables, Settings (expert views are a mode inside a tab, not more tabs) |
| Temps | A failed deploy: what failed, how to fix it, **"#41 is still serving traffic"**, Roll back to #41 | Sidebar groups: Overview, Ship, Observe, Configure | About 60 pages |
| Coolify | Name, status, Redeploy; callouts for missing variables or changed settings | A canvas of cards with a side panel | **Lands on its settings**; 24 items |
| Dokploy | Name, status dot, Update and **Delete side by side** | A grid of cards | 11 tabs; "Advanced" stacks about 8 forms |
| ZaneOps | Status, URL; **changes wait as a draft** until "Deploy now" or Discard | Cards | Deployments first |
| Peon | The production deploy with a preview; "push to main to update" | A table | 12 sections |
| ServerOS | Apps on one side, data on the other, **lines between them: dashed while connecting, red when failing** | A board | Usage, logs, console, domains, versions |
| ServerAvatar | **Needs attention, each with its fix** ("Set up backups"); a container that does not answer shows its last log lines and "Use port 3000" | Cards | About 17 pages |
| devpush, HivePaaS, Stormkit, seelf, Shokku | Mostly a status and a deploy button; Stormkit and HivePaaS land on settings | Cards or tables | 5 to 30 |

None: CapRover (no dashboard here), Reguant, RootPanel, Windmill, and the command-line tools.

**Worth taking:** a problem said as cause, fix and what else it means (Zeabur); a failed deploy saying what is still live (Temps); a detected fix as one button (ServerAvatar's "Use port 3000"); honest lines between parts (ServerOS); changes that need a deploy collected and offered as one ("2 changes need a deploy: Deploy now"), rather than a save on every form (ZaneOps, Zeabur, Peon); a button that cannot be used says why (devpush); the number of copies running on the part's row (HivePaaS "2/3").

**The commonest mistakes:** landing on settings (Coolify, Stormkit, HivePaaS); too many sections (Coolify 24, Temps about 60); one tab of stacked forms (Dokploy's Advanced); a bare status with no reason (Dokploy); jargon at the top (appName, Swarm); Delete beside the main action (Dokploy).

**Against version 5's app page:** it already leads with the problem and its fix, says what else it means ("/api/clusters fails"), says a failed deploy left the version before running, keeps four plus four sections, and puts Stop at the bottom of "More", away from Deploy. Not in it yet, and worth adding when the owner agrees: "changes that need a deploy" collected in one place; the map's lines turning red or dashed with the parts' state; copies shown as "2 of 2" on a part's row.
