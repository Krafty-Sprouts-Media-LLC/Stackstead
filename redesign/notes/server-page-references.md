# A server's own page: what the references do

Studied 2026-11-21 for `v5/server.html`, in the references' source under `.references/`. Version 3's `server.html`, `server-disk.html` and `server-security.html` are the floor.

## Compared

| Project | First thing shown | Its apps | Disk | Security | Where to look |
|---|---|---|---|---|---|
| Openship | Name, user@host and a Healthy or Issues pill. When SSH fails, a banner with the cause, a "Fix:" command to paste, and Retry. Then live CPU with load, memory, disk, uptime, and each component's health with its version. | A project list with disk used; links only. Moving apps to another server is its own tab. | A percent; no breakdown, no clean-up | Ingress, a port scan marking public against loopback, rate limits. Security updates, with the reboot as a separate review. | `apps/dashboard/src/app/(dashboard)/servers/[serverId]/page.tsx`, `_components/overview-tab.tsx`, `connection-banner.tsx` |
| Coolify | A settings form (name, IP, SSH, timezone), then an overview of the machine. A status pill ("Ready", "Attention required", "Unavailable") opens a menu. Metrics are on another page. | Managed resources (name, project, environment, type, status); containers it doesn't manage, with restart, stop and start | A clean-up page with a schedule, a threshold and what to keep, and "Run cleanup", never saying what it frees | Patching, in beta: the updates waiting, reboot required, automatic updates, a maintenance window. No firewall. | `resources/views/components/server/sidebar.blade.php`, `status-summary.blade.php`, `livewire/server/security/patches.blade.php` |
| Dokploy | No page: each server is a card with a menu of dialogs | None | Seven "Clean ..." actions, no sizes | Fail2ban, exposed ports, SSH settings, updates (read-only), activity | `components/dashboard/settings/servers/show-servers.tsx`, `security/ssh-tab.tsx` |
| Zeabur | A cluster page: what needs attention first, then each node with gauges, its pods, sorted worst first | Pod counts; stop or resume placing on a node, through a plan you review | A line of text with the command | None | `web/src/routes/cluster/attention.tsx`, `web/src/i18n/en.ts` |
| temps | Name, state, architecture, role badges, last heartbeat; Drain and Remove. Alerts with links, then CPU, memory and disk. | Containers with their state and image; no actions | A percent | None | `web/src/pages/settings/NodesPage.tsx`, `web/src/lib/node-detail.ts` |
| devpush | Install the agent, or "Agent update required". Then the host's facts and charts. | None | A chart | None | `app/src/features/servers/server-detail.tsx` |
| hivepaas | Hostname and role, then a form (name, Active / Pause / Drain, labels) | None | None | None | `routes/single-node/form/single-node.form.com.tsx` |
| Peon | CPU, memory, disk used and free, or "Waiting for agent"; SSH, setup and agent checks; then the form | None | A threshold, a schedule, "Trigger manual cleanup" | None | `src/components/server/general-section.tsx`, `advanced-section.tsx` |
| ServerOS | The daemon version, Console, "Deploy service", a menu (security scan, system updates, maintenance, settings). Then "Needs attention", then use with a small chart and the hour's peak. | Services with state, CPU, memory, ports, uptime and how often each restarted | "See what's using it", with suggestions and a command to copy | Listening ports with the firewall's rules and "Close port"; updates; a security scan | `resources/js/pages/workspace/MachineShow.vue`, `app/Support/Health/WorkspaceHealth.php` |
| open-source-sa (one server, so its dashboard is the server page) | One sentence ("Everything is running", or how many things need you) and how long it has been up. Updates, what needs attention, live use, a firewall switch. | Processes, each with "Stop this process"; apps on their own page | A clean-up listing each item with its size, what it keeps, and what was freed | Firewall and Fail2ban pages; the switch on the dashboard | `frontend/app/(app)/dashboard/page.jsx`, `frontend/messages/en.json` |
| CapRover | No dashboard in this copy; its API warns at 85% and 95% of disk and keeps the newest images | – | – | – | `src/user/system/CaptainManager.ts` |

Without a server page: seelf (a form), ZaneOps (users and a terminal), Windmill, Stormkit, shokku, RootPanel; the command-line tools (Kamal, Dokku, piku, Capistrano, Deis, Flynn, Peas, Convox). Reguant has only a built folder.

## The common mistakes

- The page opens on a settings form (Coolify, Peon, hivepaas), or there is no page at all (Dokploy).
- About twenty sections in the sidebar (Coolify).
- A problem told as text with no button (devpush, Zeabur, Dokploy's updates).
- A clean-up that never says what it frees (Coolify, Dokploy, Peon).
- Use shown on another page, or below everything else (Coolify, devpush).
- A list of containers you can't act on (temps, Openship).

## What the page takes, and what it doesn't yet

Taken:

- **What needs you, fixed where it is shown** (ServerOS, Zeabur, temps): the waiting updates install from the box, or are switched to nightly.
- **A clean-up that says its size and what it never touches** (open-source-sa), and the disk figure follows it.
- **Calm bars that take a colour only when it matters** (Openship): memory bars turn amber past 90% of an app's limit.
- **Apps that can be acted on** (ServerOS, open-source-sa): open, restart, or move, the move offered only when it fits.
- **Use on the page itself, live**, not on another page.
- **The state in one sentence, then part by part** (open-source-sa, Openship's components).

Not yet, for later screens:

- **The server that stops answering** (Openship, temps, ServerOS): a banner with the likely cause, the command that fixes it, and that the numbers below are from before it went quiet. Its own drawing, as `?case=quiet`.
- **The restart as a reviewed plan** (Openship, ServerOS): which apps stop and for how long, and a time to do it. Today the menu says only when.
- **How often each app restarted** (ServerOS), in its row.
- **Closing a port where it is listed** (ServerOS): belongs to the Security section when it is redrawn.
- **SSH changes that undo themselves** if Stackstead can't reconnect within a minute (Dokploy): Security as well.
