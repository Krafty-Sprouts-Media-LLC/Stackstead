# The references' own websites

The owner asked on 2026-11-14 that the websites of the reference panels be recorded for later, the ones that also sell a hosted service above all. This is that record. It is for the day Stackstead's own site (`docs/site`) and a possible hosted offer are designed: how each one presents itself, what it charges for, and how it earns trust.

Only one site has been read so far (serveros.com). The rest are addresses to read later; that work is tracked in the issue named at the end.

## The list

"Seen in" says where the address was found. "Hosted" says whether a hosted service was seen there; "to check" means nobody has looked yet, not that there is none.

| Reference (`.references/`) | Site | Hosted service | Seen in |
|---|---|---|---|
| dokploy-canary | dokploy.com (docs.dokploy.com) | Yes: app.dokploy.com | Its README |
| coolify-main | coolify.io | Yes (Coolify Cloud; address to check) | Its README |
| ServerOS | serveros.com (docs.serveros.com) | Yes: the same panel, hosted, priced by machine | Its README; the site was read |
| open-source-sa-main (ServerAvatar OSS) | serveravatar.com, to confirm | To check. The open source panel has an optional "Central" for remote management and paid add-ons | Named in the product; the address is not in its README |
| zeabur-main | zeabur.com | To check | Its files, not its README |
| temps-main | temps.sh | To check | Its README |
| openship-main | openship.io (get.openship.io for the installer) | To check | Its README |
| hivepaas-main | hivepaas.com (docs.hivepaas.com) | To check. It sells seats by plan | Its README |
| zane-ops-main | zaneops.dev | To check | Its files, not its README |
| Peon-staging | peon.sh | Yes: app.peon.sh | Its README |
| devpush-main | devpu.sh | To check | Its files, not its README |
| stormkit-io-main | stormkit.io | Yes: app.stormkit.io | Its README |
| caprover-master | caprover.com | None seen | Its README |
| dokku-master | dokku.com | None seen. A paid edition exists (pro.dokku.com) | Its files; shokku's README |
| kamal-main | kamal-deploy.org | None; it is a command-line tool | Its README |
| shokku-main | shokku.dev | To check | Its README |
| windmill-main | windmill.dev | To check | Its files, not its README |
| piku-master | piku.github.io | None; a small tool | Its README |
| capistrano-master | capistranorb.com | None; a command-line tool | Its README |
| seelf-main, Reguant-main, RootPanel-stable, peas-master, flynn-master, deis-master, rack-master | No site found in the README | To check; some of these projects are no longer kept up | Not found |

## What to look at on each, when the time comes

1. The first sentence and the first picture: what it says the product is, and for whom.
2. How it earns trust before you install anything on a server: the install command, what the program may do, what leaves the server, how to take it off again.
3. Self-hosted against hosted: what is free, what a licence adds, what the hosted service adds.
4. What it charges for: by server, by seat, by app, by use. What "free" really covers.
5. The path from the home page to a first deploy: sign up, connect a server, what is asked.
6. Documents: how they are grouped, and whether each feature links to its guide.
7. Proof: customers, numbers, open source code, a security page, a status page, a changelog.

## serveros.com, read on 2026-11-14

Home:

- The headline is "Run your servers without the terminal." Under it: it deploys from Git, runs backups, "and its AI finds the fix when something breaks", and one command connects the server you already rent.
- Three claims: push to deploy ("If a build fails, you see why in plain words."), checks from outside your machines, and "A fix, ready to approve" ("Nothing runs until you approve it.").
- **The install script is printed on the home page**, with its own first comment: "This script is short on purpose. Read it." Beside it: "ServerOS asks you to run a daemon as root on servers you care about. So the installer is short enough to read, and the panel and the daemon are open source."
- Existing servers come first: "ServerOS finds your apps, sites and databases and lists them as services. Nothing is changed or restarted."
- Questions answered on the page: do I have to move my servers (no), what happens to what is already running (nothing; the first scan only reads), what the server needs, whether a daemon is safe, what happens if I stop using it ("Every service keeps running exactly as it is."), what counts as a machine.

Prices (in pounds, by the month, on 2026-11-14): Essential 5 for one machine; Pro 12 for up to five, with a 14-day trial every workspace starts on; Business 79 for up to 25, with several workspaces, team permissions and audit logs; self-hosted free; Enterprise from 299 with SSO, SCIM and an agreed level of service. The line above them: "Pay for servers, not for apps."

The Security page ("What the daemon can do. And what it never will."):

- It dials out; nothing on the server listens. The key is made on the server and never leaves. The install token works once.
- "A fixed list of jobs, never a remote shell." Each action is logged before it runs. Out of reach: the password and sudo files, private keys, files outside its folders; services it did not create are "listed, not touched".
- "Anything destructive waits for someone to say yes.": installing updates, rebooting, restoring a backup, removing or repairing a service, a command inside a service, deleting a file.
- "You decide what leaves the server.": a policy "set before the server connects" for discovery, logs, how much of an IP address is kept, and security checks. Secrets are taken out before anything is sent; backups go to your own storage.
- "One command takes it off. Your services keep running." The uninstall "shows its plan first", then lists what it removes and what it leaves running.
- What its read-only checks look at: SSH, sign-ins, updates, certificates, ports and the firewall.

The Features page lists 44 features in seven groups (Machines, Deploying, Monitoring, Backups and workflows, Agents, Workspace, AI and the API), and every one links to its guide in the docs.

What is worth taking for Stackstead's own site: trust shown, not claimed (the script on the page, a page of what the helper may and may not do, how to take it off); the answers to "what happens to what I already run" and "what if I stop"; every feature linked to its guide; and a price that grows with servers, not apps.

## Tracked in

GitHub issue #220: read every reference's website and hosted offer before Stackstead's own site and hosted service are designed.
