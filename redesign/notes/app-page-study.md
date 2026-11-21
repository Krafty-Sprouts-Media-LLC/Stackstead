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
