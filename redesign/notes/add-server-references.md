# Adding a server: how the references do it (2026-11-21)

For `v5/add-server.html`. Version 3's `add-server.html` was the floor (it had already been drawn after the references). Paths are inside `.references/`.

| Project | How the server connects | What the person sees | Key files |
|---|---|---|---|
| Coolify | SSH from the panel (address and key; "Generate ED25519"), or a cloud provider's API | A form, then a checklist that reveals one row at a time with its install log; "Validation complete" | `coolify-main/resources/views/livewire/server/validate-and-install.blade.php` |
| Dokploy | SSH from the panel | Create (seven fields), then a separate "Setup Server" dialog with tabs; a log drawer | `dokploy-canary/apps/dokploy/components/dashboard/settings/servers/setup-server.tsx` |
| Temps | A one-time join command (an agent that dials out), or SSH used once | "Waiting for the machine to connect...", then "X joined"; one plain question with a recommended answer | `temps-main/web/src/components/nodes/AddWorkerNode.tsx` |
| ServerOS | An install command; a daemon dials out | Waiting, enrolled, connected, discovered (every 4 s); then a security scan, "All clear"; a link to read the install script and what the daemon can and cannot do | `ServerOS/panel-main/resources/js/components/workspace/ConnectMachineButton.vue` |
| devpush | An install command with a token; no SSH key stored | A name only, then the command; nothing live; "Never contacted" | `devpush-main/app/src/features/servers/team-servers.tsx` |
| Peon | SSH, then an agent | A form, then open the server, then Connect; a strip SSH, Setup, Agent | `Peon-staging/src/components/server/general-section.tsx` |
| HivePaaS, CapRover, seelf, Zeabur | Swarm join, SSH, SSH to a Docker daemon, a command-line installer | Little or nothing live | |

No such flow: ZaneOps, ServerAvatar (runs on the one server), Reguant, Shokku, Stormkit, Windmill, RootPanel, and the command-line tools.

**Worth taking:** ask for a name only, then the command (devpush); watch for it live and say when it joined (Temps, ServerOS); a single-use code that expires, said plainly, and "This command expired. Make a new one." (ServerOS); a checklist with a line on each row (Coolify); a useful first result: a security check that ends "All clear" (ServerOS); one question with a recommended answer (Temps); a link to read the install script and what the helper can and cannot do (ServerOS).

**Mistakes:** pasting a public key into `authorized_keys` before anything works (Dokploy, Coolify, Peon, seelf); setup as a second action to find (Dokploy, Peon); jargon ("Docker Swarm Initialized", "RClone Installed"); a dialog that closes with no sign the server arrived (devpush, HivePaaS); a raw error and a docs link instead of a fix (Coolify); prerequisites left to the person (seelf, CapRover); **no reference says how long it takes or what happens if you leave the page** (only ServerOS says it carries on).

**Against version 5:** it already asks for a name and a choice with the usual one chosen, shows the command, watches live and says when it called in, says the code works once for an hour, ticks each step with a line, says it takes about a minute and that the page can be closed, explains a failed join with its likely cause and fix, and ends with the security that was set up and what fits. Not in it yet: a link to read the install script and what the helper can and cannot do; what happens when the code expires.
