# v6: the drawing against the live dashboard

The owner's rule (2026-11-23): **total replacement means the v6 drawing is the
spec** for every screen: its pages, sections, rows, words and order. The live
dashboard (0.8.0-rc.3) is the old screens re-skinned in v6's look; this audit
lists, view by view, what differs, so each screen can be rebuilt to its
drawing. Drawing: `redesign/v6` (`index.html`, `app.js`, `settings.js`,
`views/*.js`). Live: `web/src`.

Each row says what the drawing shows, what the live screen has, and whether
the control server can already do it:

- **Can** — the server does it today; only the screen changes.
- **Partly** — the server does some of it; named in the note.
- **New** — the server cannot do it yet: new work, to schedule.
- **Live only** — the live screen has it and the drawing does not: it needs a
  home in the drawing's shape, or a ruling to drop it.

Addresses (`/w/<uuid>/…` against the drawing's `#/settings`) are #453.

---

## 1. Settings: one engine for every Settings page

**The drawing** (`settings.js`, `settingsPane`): every setting is a line of
data, drawn the same way everywhere: a label, an ⓘ card (its tip, its default
and when it applies: at once, with a restart, or with the next deploy), a dot
when it differs from the default with **Reset**, and its control (switch,
choice, stepper, text with **Change**, a button, or a plain value). Above the
sections: **Find a setting** (it also feeds Ctrl K) and **Only what I
changed** with a count. Sections are listed on the left with icons and a dot
when one holds a change. The same engine draws the workspace's Settings, an
app's Settings tab, a server's Settings tab and the control server's.

**Live:** each Settings page is its own hand-made form, in sections of
panels; no search, no "only what I changed", no defaults shown, no Reset.

**Verdict:** build the engine once in `web/src/screens/settings/` (a line = data;
one renderer), then each Settings page is a list of lines. **Can** for the
engine; each line's own row below says whether the server can save it.

### 1a. The workspace's Settings (`#/settings`)

Drawing: page title **Settings**, the sentence "The workspace, its people, and
where alerts go. Each app, server and the control server has its own Settings
tab.", then eight sections.

| Section · line | Live today | Server |
|---|---|---|
| **General** · Workspace name | This installation → Workspaces (instance admins), rename | Can |
| General · Address for new apps | All connections → App domain (needs Cloudflare) | Can (`PUT …/app-domain`) |
| General · Times are shown in (your zone / UTC) | Not there; times use the browser's zone | New (a per-person choice) |
| **People** · each person: name, email, Two-step on/off tag, role; invite by email inline | Members & roles: a table with a role picker, Pending invites, the Roles table, Leave workspace; invite in a dialog | Can. The drawing drops the Roles table and Pending invites from view: ruling needed on where pending invites and changing a role go |
| **GitHub** · Connected (accounts), Share more repositories | Git: the GitHub App, installations, repositories | Can |
| **Where alerts go** · Email, Telegram, Slack switches | Notifications: channels (email, Telegram) with Send test, Edit, Remove | Partly: email and Telegram exist as channels, not switches; Slack is New |
| Where alerts go · Quiet hours | Not there | New (alert routing, #426) |
| **Assistant** · Provider (Anthropic / OpenAI / Off) | AI assistant: Anthropic or OpenRouter, key, model, cap | Partly: OpenRouter, not OpenAI; the key, model and monthly cap have no line in the drawing |
| Assistant · It may, by itself | Not there | New |
| Assistant · It reads logs | Not there | New (a switch over what it may read) |
| **Backups** · Kept in, Every night at, Kept for | Backups area → Storage and Policies | Can (default policy and storages) |
| Backups · Test a restore (every week / month / never) | Not there | New (#248) |
| **The Stackstead way** · Add an app proposes the standard shape; Count exceptions on Home; The guide | Not there as settings (Add an app always proposes it) | Partly: proposing is built in; the two switches are New |
| **Your account** · Colours (light / dark) | The moon button only | Can (it is the theme) |
| Your account · Two-step sign-in | Your account: turn on, the QR code, turn off | Can |

**Live only** (no place in the drawing's workspace Settings):

| Live section | What it holds | Where it could go |
|---|---|---|
| API tokens | Personal and deploy tokens | Ruling needed. The deploy token is how CI deploys (#453 notes the GitHub Actions step); a line in an app's Settings ("Deploy from CI") fits the drawing best, personal tokens under Your account |
| AI clients | MCP connections and their keys, recent calls | Ruling needed; Assistant or Your account |
| All connections | Cloudflare, registry logins | Ruling needed; General (Cloudflare beside the app address) and an app's Code & build (registry login) |
| Control server | Its address, version, updates | The drawing puts these on the **control server's own Settings tab** (`settings.js` `control`: Updates, Address & signing in, What is kept, Its own backup) |
| This installation | Everyone on the installation, every workspace, Stackstead's own backup, MCP and assistant switches for the installation | Ruling needed; the control server's Settings fits (it is the installation) |
| Roles table | What each role may do | The drawing has none; the role's words could be the ⓘ of the role in People |

### 1b. An app's Settings tab (`#/app/<id>/settings/<section>`)

**The biggest change:** the drawing's settings belong to the **app**, with each
part's memory, copies and CPU as lines inside "Parts & resources". The live
settings belong to each **part** (a part's page → Settings, seven sections),
so an app with three parts has three Settings pages. Variables and Domains are
the drawing's own app tabs, not settings sections.

| Drawing section · line | Live today (a part's Settings) | Server |
|---|---|---|
| **Code & build** · Repository, Branch | Source & build: Repository, branch (Build from Git) | Can |
| Code & build · Deploy on every push | Source & build: watching (registry) / push deploys | Can |
| Code & build · Wait for GitHub's checks | Deploy behaviour: Wait for GitHub checks before going live | Can |
| Code & build · Release command | Deploy behaviour: Release step | Can |
| Code & build · Builds run on (its own server / another) | A server's Builds tab | Partly: chosen per server today, not per app |
| Code & build · Build cache, Clear | Not there | New |
| **Parts & resources** · each part: memory, copies (stepper, only what fits), CPU limit | Resources & copies, per part: Copies, CPU limit, Memory limit | Can; "only sizes that fit" is New |
| Parts & resources · Add a database | New database dialog (elsewhere) | Can |
| **Health & restarts** · Health check path, Wait at most, If it stops answering later, Time to finish | Resources/Deploy behaviour: Health check kind/path/port/command, Check every, Wait at most, Graceful stop | Partly: "If it stops answering later: restart / tell me" is New |
| **Addresses** · Its addresses (→ Domains tab), Send http to https, Largest upload, Give up after, Behind Cloudflare, Password on the whole site | Domains & routing: domains only | Partly: domains Can; the five proxy lines are New |
| **Deploy behaviour** · No downtime | One copy at a time (the opposite switch) | Can |
| Deploy behaviour · Back up its databases first, If it turns bad go back, Versions kept, Newer push replaces older, Hold deploys, A copy for each pull request | Not there | New (rollback to the last 5 exists; the rest New) |
| **Scheduled jobs** · Jobs, Add a job, Overlap, Job times in | A part's Schedule (one part = one job) | Partly: jobs are parts with a schedule today |
| **Notifications** · per app: down, deploy failed, memory, slow, job, went live; Send to | Not there (workspace-wide channels only) | New (alert routing, #426) |
| **Danger zone** · Protect from deletion, Stop every part, Delete it | A part's Danger zone: delete the part; an app's Settings: delete the project | Partly: Stop and Protect are New |

**Live only:** a part's Variables, Required variables, Build arguments, Watch
paths, Deploy group, Registry login, Network & ports (internal address,
published ports), Dockerfile and build folder. The drawing has Variables as an
app tab and the rest nowhere: ruling needed (likely "Code & build" for the
build lines and "Addresses" for ports).

### 1c. A server's Settings tab (`#/server/<id>/settings/<section>`)

| Drawing section · line | Live today | Server |
|---|---|---|
| **Disk & clean-up** · Clean up by itself, When the disk passes, Keep logs for, Clean up now | Not there (logs are kept 14 days) | New |
| **Proxy & certificates** · HTTP/3, Compression, Security headers, Certificates (info) | Not there | Partly: Caddy does these; the lines are info, HTTP/3 switch New |
| **Security** · Firewall, Security updates, SSH sign-in | Not there | New |
| **Builds** · Builds run here, Memory for a build, Builds at the same time | Builds tab | Can |
| **Danger zone** · Restart the server, Remove it from Stackstead | Settings: rename, remove (owners) | Partly: Restart is New; rename has no line in the drawing |

### 1d. The control server's Settings (`#/server/control-01/settings`)

| Drawing section · line | Live today | Server |
|---|---|---|
| **Updates** · New versions (tell me / install at night), Which versions, Update now | Settings → Control server: updates, Check now, Update | Partly: "install at night" is New |
| **Address & signing in** · Its address, Two-step sign-in (everyone / owners / nobody) | Control server: its address | Partly: requiring two-step is New |
| **What is kept** · Activity, Metrics | Not there (fixed) | New |
| **Its own backup** · Back up Stackstead itself, At | This installation → Stackstead's own backup | Can |

---

## 2. Home (`#/`)

Built from the drawing in the first round: the state in a sentence, the four
figures and the traffic line, For you beside Now, Where everything runs, The
Stackstead way, the last 14 nights of backups, and Stackstead. **Matches**; its
open findings are #443.

## 3. Alerts (`#/alerts`)

| Drawing | Live today | Server |
|---|---|---|
| One page: **Open** (each problem with its cause and its fix as buttons, the Home problem row), **Waiting for your OK** (the assistant's proposed changes, Approve / Not now), **Ended** (one line each, how it ended, how long it lasted), **What raises an alert** (six rules with when they fire, a link "Where they go" to Settings) | The old screen re-skinned: Open and Ended as two views (a segment), a list beside a detail panel, snooze, mute the rule | Can for Open and Ended; **Waiting for your OK** Partly (the assistant's waiting changes exist under Assistant); What raises an alert is words, Can. Snooze and mute have no place in the drawing: ruling needed |

## 4. Backups (`#/backups`)

| Drawing | Live today | Server |
|---|---|---|
| One page: a sentence (every night at, where, kept how long, when last night's finished), **14 nights** as bars, the last **restore test** result, **What is backed up**: one line per app (what it holds, last night's time and size) with **Back up now**, **Restore** (into a test copy first) and **Download a dump**; schedule and storage live in Settings, Backups | Five tabs: Coverage (numbers, needs attention, a table per service with parts and storages), Runs, Policies, Storage, Recovery key; a restore's own page | Can for the nights, the per-app lines, Back up now and Restore (into a test copy exists). Partly: Download a dump is New. Restore test is New (#248). **Live only:** runs list, policies, several storages, the recovery key: ruling needed (Settings, Backups holds the schedule and storage in the drawing; the key and runs have no place) |

## 5. Deployments (`#/deployments`)

Built from the drawing in the first round (every app, newest first, a
deployment opening in place with its steps and log). **Matches**; findings #448.
One deployment's own page (`/deployments/<id>`) is a re-skin and has no view
of its own in the drawing: a deployment opens in place there. Ruling: keep the
page for links (alerts, CI) but give it the in-place look.

## 6. Activity (`#/activity`)

| Drawing | Live today | Server |
|---|---|---|
| A sentence ("Who did what. Kept 90 days. Times in your time zone."), then one line per change: who (avatar, the assistant's spark, Stackstead's mark, GitHub), **who did what to what**, a note, when | A table (When, Who, What, a tag), a filter (Everything / People / Scheduled), Show older | Can. The filter and Show older are Live only (useful with a long history; ruling: keep Show older, drop the filter or move it to search) |

## 7. Servers (`#/servers`, `#/server/<id>`, `#/new/server`)

| Drawing | Live today | Server |
|---|---|---|
| **Servers:** "The control server runs Stackstead; your apps run on the others.", one line per server | Built from the drawing (first round) | Matches |
| **A server: tabs Overview, Terminal, Settings.** Overview: CPU, Memory in use, Disk, Network figures with a chart; **What runs here**; **What fills the disk** with **Clean up** | Tabs Overview, **Builds**, Settings. Overview: figures, **Over time** charts, What runs here, the helper and Docker versions; no "What fills the disk" | Partly: What fills the disk and Clean up are New; **Terminal** is New; Builds moves into Settings (1c) |
| **The control server's page:** Stackstead (its version and health), **Servers it talks to** | The same page as any server | Partly: its own Overview is New (the data exists: version, helpers) |
| **Add a server is a page** (`#/new/server`): Name it, and what it will do; Run this on it, as root; then, as it joins, Decided for it and What fits on it | A dialog with the install command | Partly: the command and joining exist; "Decided for it" and "What fits on it" are New |

## 8. Addresses, in place of Uptime (`#/addresses`)

The drawing has **no Uptime page**. Its gap-2 drawing (`views/addresses.js`,
not committed yet) puts every address across the apps on one page: each with
its **DNS**, its **certificate**, its **uptime** (90 days) on one line, opening
in place (incidents, the path checked, a word it must hold), filters (all,
needing you, own domains, temporary), and **Jobs that check in**.

| Drawing | Live today | Server |
|---|---|---|
| One line per address: DNS state, certificate days left, 90 days of uptime, answer time; opens in place | Uptime: one line per checked address (state, 90 days, %, last answer); a check's own page; DNS and certificates live on each part's Domains | Can (addresses, DNS state, certificate dates and uptime all exist, on separate screens) |
| Kinds: app, redirect, staging, preview (asleep), own domain waiting for DNS | Own domains and temporary ones | Partly: redirects and preview copies are New |
| Jobs that check in | Check-ins on Uptime | Can |

**First:** commit the gap-2 drawing (`redesign/v6/views/addresses.js`), so the
spec is in the repository.

## 9. Apps and one app (`#/apps`, `#/app/<id>/<tab>`)

**The biggest finding: the drawing has no page for a part.** A part opens in
place on its app's Overview (the parts map and the part panel), and every tab
is the **app's**, covering all its parts: Logs chooses "Every part / web /
worker" inside the tab; Metrics, Deployments, Variables and Domains are the
app's. The live dashboard has a page per part (`/services/<id>/…`) with its
own seven tabs and seven settings sections, and the app's tabs jump to its
main part's page. Rebuilding to the drawing removes the part page: its
content moves into the app's tabs (and its settings into the app's Settings,
section 1b).

| Drawing tab | Live today | Server |
|---|---|---|
| **Apps** list | Built from the drawing (first round) | Matches; findings #447 |
| **Overview**: header, the parts map, a part opens in place, environments as a choice | Built from the drawing (first round) | Matches |
| **Deployments**: the app's, newest first | Links to the main part's Deployments | Can (deployments carry their app) |
| **Environments** (gap 1, drawn): each copy of the app (production, staging, previews) with its server, branch and state; make one, compare, promote | An app's Settings lists environments; adding one is a dialog | Partly: environments, their branch and promote exist; comparing and preview copies per pull request are New |
| **Metrics**: Requests, Half answer within, …, the app's, across its parts | Links to the main part's Metrics | Partly: metrics are per part today; an app's sum is New (the Home overview already sums sites) |
| **Logs**: Every part or one part; All / Warnings / Errors | Links to the main part's Logs | Partly: logs are per part; merging parts in one view is New |
| **Terminal**: a shell in a part | Not there | New |
| **Variables**: the app's, with the parts that read each | Shared variables of an environment, plus each part's own variables on the part's page | Partly: both layers exist; the drawing's one list per app is a new view of them |
| **Domains**: each address, with largest upload and other proxy choices; Add your own domain | Links to the main part's Domains & routing | Partly: domains Can; per-domain proxy choices New (1b) |
| **Settings**: the engine, per app (section 1b) | Variables, Backups, Settings sections of the project | See 1b |
| **Stackstead way**: the checklist, its To do and the app's exceptions, counted on the tab | The To do panel on the Overview | Partly: the To do exists; exceptions counted are New |

**Live only:** an app's **Backups** tab (the drawing keeps backups on the
Backups page and in Settings), the **Scheduled runs** of a part (the drawing's
Settings → Scheduled jobs), a part's **Backups**.

## 10. Add an app (`#/new`)

| Drawing | Live today | Server |
|---|---|---|
| Step 1 "Add an app": Where its code is; "Reading the repository." Step 2 "Add <name>": What it is, **Left out, the Stackstead way**, Where it runs, Its address, What it needs, **Decided for you**, with a **Summary** beside it | One page: Where its code is, What Stackstead found, What it is, Its To do, Where it runs, Its address, Its data, What it needs, its name and Deploy | Can for the shape. **Live only:** "Its data" (bring it from Dokploy) and "Its To do"; the drawing's "Left out" and "Decided for you" regroup what the live page shows per part |

## 11. Not in the drawing

Signing in (setup, sign in, the two-step code, invitations, password links),
the no-workspace page, moving in from Dokploy, a restore's page, and the
not-found page (the drawing has a one-line one) are not drawn. They keep their
v6 look as built; no conflict with the drawing.

---

## Rulings needed before rebuilding

1. **Ruled 2026-11-23, yes: a part's page goes** (section 9): its tabs fold into the app's tabs and
   its settings into the app's Settings. Links to `/services/<id>` redirect to
   the app with the part open.
2. **Ruled 2026-11-23, where the live-only pieces go:**
   - Personal tokens and AI clients under **Your account**; each app's deploy
     token in its Settings, **Code & build: Deploy from CI**, with the GitHub
     Actions step to paste; Cloudflare under **General**, beside Address for new
     apps; registry logins in an app's **Code & build**.
   - The control server and This installation move to the **control server's
     own Settings tab** (Updates, Address & signing in, What is kept, Its own
     backup), with People and Workspaces there for instance admins.
   - The Backups page is as drawn; **Settings, Backups** holds the schedule,
     the storages and the recovery key; each app's line on Backups opens its
     runs in place.
   - Until an app's Settings are rebuilt (section 1b), registry logins keep a
     line in the workspace's **General** (Manage opens them), so nothing is lost
     in between.
   - My defaults (the owner may overrule): Alerts' snooze and mute become
     buttons on each open problem; Activity drops its filter and keeps Show
     older.
3. **Ruled 2026-11-23: lines the server cannot do yet are shown, greyed and
   marked "Coming soon"**, never as a control that seems to work. Each such
   line names the work that will turn it on (the audit's New rows).

## Proposed order

1. Commit the Addresses drawing (gap 2).
2. The settings engine (section 1), then the workspace's Settings (1a).
3. An app's tabs at the app level, the part page folded in (section 9), with
   the app's Settings (1b).
4. Backups (4), Alerts (3), Activity (6), Addresses in place of Uptime (8).
5. A server's tabs and the control server's page (7, 1c, 1d), Add a server as
   a page.
6. Add an app's two steps (10).
7. Addresses with names (#453).
