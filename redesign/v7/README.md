# V7 design log (#1039)

V7 keeps v6's look and rethinks layout and use of space. Served by the `stackstead-redesign` launch config (port 5320).

## App overview

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 7a | `/v7/index.html#/app/telema/overview-7a` | Answer tiles, then v6's pieces in a wide two-column grid | "Is this the best you can do??" |
| 7b | `/v7/index.html#/app/telema/overview-7b` | Verdict band with the fix inside, vitals with sparklines, parts map, one timeline, facts list | "Not bad" |
| 7c | `/v7/index.html#/app/telema` | Flat fix strip (no box in a box), four real charts with yesterday's comparison, map beside the timeline, one strip of facts across the width | **Chosen** (2026-11-30) |

Code: `views/apps.js` (`tabOverview7a`, `tabOverview7b`, `tabOverview`), styles in `app.css` (`.ov-*`, `.v7-*`, `.v7c-*`).

## App settings

The structure is settings-2's (approved 2026-11-29: one home per setting; the app and each part keep their own groups). V7 changes only the layout.

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 1 | `/v7/index.html#/app/telema/settings-1` | Every part merged into the app's groups | Replaced by 2 |
| 2 | `/v7/index.html#/app/telema/settings-2` | Part picker, then one group at a time in a 700px column | Chosen 2026-11-29; squeezed on a wide screen |
| 7 | `/v7/index.html#/app/telema/settings` | One rail for the app, its parts and the open one's groups (picker and group list were two navigations); every group on one page, the rail following the scroll; each group a heading and one line on the left, its rows on a card on the right | "Not bad", kept (2026-11-30) |

Code: `views/settings7.js` (`tabSettings7`), styles `.s7-*` in `app.css`. Links that opened settings-2 for a part (Overview's part panel, Variables' database line) now open V7.

## App deployments

The content is deployments-2's (approved 2026-11-29: each deploy once with how each part did, a rollback as its own entry, one trigger log). V7 changes the layout.

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 1 | `/v7/index.html#/app/telema/deployments-1` | One list per part | Replaced by 2 |
| 2 | `/v7/index.html#/app/telema/deployments-2` | One list, each deploy as a tall block across the full width | Approved 2026-11-29; on a wide screen its actions sit 1,500px from the row |
| 7 | `/v7/index.html#/app/telema/deployments` | What is live now first, with today's numbers; one line per deploy in lined-up columns; the chosen deploy opens beside the list (steps, each part, last lines, roll back), or under its row on a narrow screen | "Next" (taken as accepted, 2026-11-30) |

Code: `views/deploys7.js` (`tabDeploys7`) and `views/deploy.js` (one deployment), styles `.d7-*` and `.d7p-*` in `app.css`. Plainer since #1794.

## App logs

The content is logs-2's (approved 2026-11-29: one stream, the part a filter, lines of a gone copy kept and marked, lines around one, copy, download, ask). V7 changes the layout.

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 1 | `/v7/index.html#/app/telema/logs-1` | One layout for every part, an older one per part | Replaced by 2 |
| 2 | `/v7/index.html#/app/telema/logs-2` | One stream with five rows of controls above it | Approved 2026-11-29; the first line starts about 480px down |
| 7 | `/v7/index.html#/app/telema/logs` | One rail of filters with counts (time, parts with their errors, level) in place of three overlapping rows; the lines fill the screen's height and scroll in their panel; error and warning a mark on the line | "Next" (taken as accepted, 2026-11-30) |

Code: `views/logs7.js` (`tabLogs7`), styles `.l7-*` in `app.css`. The Logs button in a part's panel on Overview now opens V7 on that part.

## App variables

The content is variables-2's (approved 2026-11-29: one list, each variable once with where it applies; a part picker shows what one part gets; what Stackstead sets is read-only). V7 changes the layout.

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 1 | `/v7/index.html#/app/telema/variables-1` | One set given to every part | Replaced by 2 |
| 2 | `/v7/index.html#/app/telema/variables-2` | Sections of rows, value in the middle, buttons at the far edge, Add at the bottom | Approved 2026-11-29; on a wide screen the buttons sit about 1,000px from the value |
| 7a | `/v7/index.html#/app/telema/variables-7a` | What blocks a deploy first, with a box to fill each; one table (Name, Value, Goes to, buttons beside the value) with a find box; Add a variable and the databases' note beside the table, below it on a narrow screen | **No** (2026-11-30): "the add is at the bottom", Edit as .env "very poorly done and positioned", "what is this From its databases" |
| 7b | `/v7/index.html#/app/telema/variables` | Adding is the table's first row, its boxes under the columns; List and .env file are two views switched beside the part picker, the .env one an editor with line numbers, Copy, Download, and what is left out of the file said under it; "From its databases" removed (the Stackstead rows already link there) | "Much better" (2026-11-30) |

Code: `views/vars7.js` (`tabVars7`), styles `.v7-*` and `.v7v-*` in `app.css`. Links that opened variables-2 (an outside part's keys, its settings) now open V7.

Fixed after the owner's shot (2026-11-30): in "needs a value", a password manager added its button beside the box, which pushed Set onto a row of its own, full width. The box and Set are now one unit, and the box no longer looks like a password field (a secret is still dotted while typed). The live build needs the same care: a box that takes a secret is not `type="password"` unless it is a sign-in.

## App metrics

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 1 | `/v7/index.html#/app/telema/metrics-1` | Two charts, then a row per part | v6; its Requests chart drew nothing on Live until the first tick |
| 7 | `/v7/index.html#/app/telema/metrics` | What visitors feel as three charts (requests; failed; half and the slowest 5%), every deploy marked on every chart, "against yesterday" as a dashed line, the spike line with Suggest an alert; then one table of what each part uses: CPU, memory against its limit, restarts today | "Next" (taken as accepted, 2026-11-30) |

Code: `views/metrics7.js` (`tabMetrics7`), styles `.m7-*` in `app.css`.

Added after the owner asked (2026-11-30, "no AI in metrics?"): an **Ask about these charts** button on Metrics. The assistant panel already knows the page it is opened on; the button asks it about the range shown, and its suggested questions on Metrics are about the charts.

## App domains

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 1 | `/v7/index.html#/app/telema/domains-1` | A list under a sentence, upload limit per address, Add at the bottom | v6 |
| 7 | `/v7/index.html#/app/telema/domains` | The main address first and large (where visitors land, HTTPS, DNS, largest upload); every address in a table saying what it does (serves the app, or sends visitors to the main one); your own domain is the main one by default and the Stackstead address sends visitors to it (owner, 2026-11-29); Make main swaps; adding is the table's first row, with the DNS record and the check shown in place until it is live | Moved to `domains-7a`; replaced by 7b |

Code: `views/domains7.js` (`tabDomains7`), styles `.dm7-*` in `app.css`.

**Domains, version a** moved to `/v7/index.html#/app/telema/domains-7a`. Owner (2026-11-30): "seems big and expanded, but does the domains also include internal address??", then "do version b and call it Addresses".

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 7b | `/v7/index.html#/app/telema/domains` (tab now **Addresses**) | No large card: the main address is the table's first, marked Main, with Open and Copy; the upload limit one line under the table. **Inside the server**: each part's private address (`telema-pg:5432`) with Copy, who reaches it, and Closed to the internet; a part outside the server says where it is | "Next" (taken as accepted, 2026-11-30) |

Also: Variables' DATABASE_URL now names the same private address as Addresses and Overview (`telema-pg`, it said `telema-db`).

## App environments

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 1 | `/v7/index.html#/app/telema/environments-1` | Copies as lines; what separates staging from production only after Promote | v6 |
| 7a | `/v7/index.html#/app/telema/environments-7a` | Copies side by side as cards, other copies left and production right; on the arrow between, the changes ahead, a migration, a variable only one has, and Promote; previews as a table with a fork waiting on top, the preview rules in a card beside it | **No** (2026-11-30): "too disorganised and confusingly displayed" |
| 7b | `/v7/index.html#/app/telema/environments` | One table of copies, production first; a copy that differs says so in one line inside its row (changes ahead, a migration, a variable only it has) with Promote as the row's button and the plan opening under the row; previews in the same kind of table, a fork waiting as its first row; the preview rules one sentence with Change | "Not impressed"; replaced by no tab (below) |

Code: `views/envs7.js` (`tabEnvs7`), styles `.e7-*` in `app.css`. Issue #1161 filed (2026-11-30): Stackstead's www redirect goes only www → bare.

**No Environments tab (owner, 2026-11-30, "ok").** Asked what the page is for: running more than one copy of an app (staging beside production, promoted when it works) and a preview per pull request. Most apps have one copy, so the tab was mostly empty, like the Stackstead way before it became a card. Now:
- the tab is gone from the row (the pages stay reachable at `environments` and `environments-7a`);
- the menu beside the app's name lists the copies with their branch and version, "3 changes ahead of production" with Promote, the previews, a fork waiting, Add a copy, and How previews work;
- the app's ⋯ menu offers "Add a copy, like staging" when there is only production;
- Overview shows one line when a copy is ahead of production (Look, Promote) and one when a fork waits (See the changes, Decline, Allow once); the promote plan and Add a copy open there;
- the preview rules are a group of The app in Settings, "Copies & previews", with Add a copy as its first line.
Real Stackstead has copies and Promote; pull-request previews exist only in the drawings.

**The Stackstead way tab, removed again (2026-11-30).** The owner had approved it leaving the tab row on 2026-11-30 (way2 above), but V7 started from v6's main tabs, which still had it; the owner noticed ("i thought we removed this before??"). Now in V7: the tab is gone; Overview's "What it is made of" strip carries it as approved: "2 To do left", "Next: <the first To do>", a hint saying what it is for, and the link opens the page (way-2), whose back link returns to Overview. Links from a part's panel, Home, adding an app and the assistant open the same page.

## App terminal and files

Both take the Logs V7 shape (a rail to choose what, the work filling the screen).

| Page | Address | What it tries | Verdict |
|---|---|---|---|
| Terminal 1 | `/v7/index.html#/app/telema/terminal-1` | Part buttons, a grey box | v6 |
| Terminal 7 | `/v7/index.html#/app/telema/terminal` | The parts as a list with their state and what opens (shell, psql, redis-cli); "Try" commands for that kind of part, one click to type; the terminal fills the height, with Copy 1 / Copy 2 for a web part with two copies, Clear and End | **Go** (2026-11-30) |
| Files 1 | `/v7/index.html#/app/teme/files-1` | Volumes, then one volume's folder, text opened under its row, SFTP below | v6 |
| Files 7 | `/v7/index.html#/app/teme/files` | The folders kept on the server in the rail, with a part whose files are off the server (R2) named there; the folder fills the main column; a text file opens beside the list; SFTP the rail's card. Telema shows it keeps no files on the server and its uploads go to R2 | **Go** (2026-11-30, "terminal/files is a go") |

Code: `views/tools7.js` (`tabTerminal7`, `tabFiles7`), styles `.t7-*`, `.f7-*` in `app.css`.

## The sidebar

Owner (2026-11-30): "frame stays does not mean we are going to create a new frame, its sidebar redesign i asked". Same frame and place; its contents rethought.

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 6 | any page with `?side=6`, e.g. `/v7/index.html?side=6#/app/telema` | Home, Apps, Deployments; Infrastructure; Watching; Help (Assistant); control-01, Settings and you at the foot | v6 |
| 7 | every page | Find and **+** in one row; Home, Deployments, Alerts; **your apps** listed (those that need you first, each with its state, a deploy spinning, five shown then "All 11 apps"); **your servers** listed, the control server first with its Update; Workspace: Backups, Addresses, Activity; you at the foot with Settings. Gone: the group names Infrastructure, Watching and Help, the Assistant row (it is in the top bar and Ctrl J), the separate control-01 row | **Approved** (2026-11-30) |

Code: `views/side7.js` (`sideV7`), styles `.s7*` in `app.css`. Next on the owner's list: the control server's pages (Overview, Settings, the update screen).

## The rest of the workspace (owner, 2026-11-30: "proceed with all in any direction you prefer")

Each first version stays reachable by a word in the address: `?srv=6` (a server, the list), `?home=6`, `?set=6` (workspace Settings), `?list=6` (Apps, Alerts, Backups, Activity, Deployments, Addresses).

| Page | Address | What V7 does | Verdict |
|---|---|---|---|
| The control server | `/v7/index.html#/server/control-01` | The update as a flat strip with What changes? and Update now; while updating, its four steps tick off live (Download, Back up its own database, Restart, Check every helper), and the sidebar shows the same %; four charts with the range; the servers it looks after as a table; what it is as one strip (no "Coming soon") | **Approved** (2026-12-01, "All approved") |
| A server | `/v7/index.html#/server/apps-01` | Problems as strips; four charts (CPU, memory, disk with when it fills, network); what runs here as a table (memory used of set aside, share, logs, move) beside what fills the disk; what it is as one strip | **Approved** (2026-12-01, "All approved") |
| A server's Terminal and Settings | `.../server/apps-01/terminal`, `/settings` | The Terminal V7 shape with the warning in the rail; Settings in the Settings V7 shape (shared `settingsPane7`) | **Approved** (2026-12-01, "All approved") |
| Servers | `/v7/index.html#/servers` | A line of numbers, one table: state, apps, CPU, memory set aside, disk | **Approved** (2026-12-01, "All approved") |
| Home | `/v7/index.html#/` | One sentence; what needs you as strips first; four charts; where everything runs beside Now; the rest as one strip | **Approved** (2026-12-01, "All approved") |
| Workspace Settings | `/v7/index.html#/settings` | The Settings V7 shape, a line under each group; People as a table with inviting first | **Approved** (2026-12-01, "All approved") |
| Apps | `/v7/index.html#/apps` | Numbers, filter and find, one table (state, server, requests, memory, deployed) | **Approved** (2026-12-01, "All approved") |
| Alerts | `/v7/index.html#/alerts` | Numbers; open ones as strips; waiting for your OK; ended as a table beside what raises an alert | **Approved** (2026-12-01, "All approved") |
| Backups | `/v7/index.html#/backups` | Numbers; the 14 nights beside the restore test; what is backed up as a table with Back up now, Restore, Download | **Approved** (2026-12-01, "All approved") |
| Activity | `/v7/index.html#/activity` | Filter by who; one table | **Approved** (2026-12-01, "All approved") |
| Deployments (every app) | `/v7/index.html#/deployments` | Numbers; one table across apps | **Approved** (2026-12-01, "All approved") |
| Addresses (every app) | `/v7/index.html#/addresses` | Numbers; what needs you as strips; one table grouped by app with the 90-day bars (they did not show in v6's copy here), up and answer time; an address opens under its row | **Approved** (2026-12-01, "All approved") |
| One deploy, the Stackstead way page, adding an app | `#/deploy/…`, `#/app/telema/way-2`, `#/new/app` | Looked at and left as they are: the deploy page already has the V7 shape (strip, steps beside a full-height log), the way page reads cleanly, and adding an app is a form, which V7 keeps narrow | — |

Code: `views/servers7.js`, `home7.js`, `wsettings7.js`, `lists7.js`, `addr7.js`, `ctlact7.js` (the control server's Activity tab, #1331); a shared table `.tb7` in `app.css`.
Known mismatch: the workspace Addresses sample data still has www.telema.app sending visitors to the Stackstead address, while Telema's own Addresses tab (7b) makes www.telema.app the main one.

## Deploy group panel (#1805)

App Settings, Deploy behaviour, Deploy group, Change opens a side panel ordered by what the person wants: How new versions arrive (a push to GitHub, a new image with repository and Watch for together, or my CI), Deploys together, Commands around a deploy (folded when empty). One Save for each section. Open `/v7/index.html#/app/telema/settings/deploys`, then Change on the Deploy group line. Code: `views/group7.js`. Approved by the owner, 2026-12-11. The Watch-for suggestion (`1.*` for a running `1.2.0`) comes from the running tag, not from a list of the registry's tags: no API lists a repository's tags.

## Add an app from an image or a Compose file (#192, piece 1)

**Where its code is** gets two working choices beside GitHub, so a workspace without GitHub can start an app. Only the first step is new. After **Read it**, the page is Add an app's own proposal, without what only a repository has: where it builds, and a push that deploys.

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| 1 | `/v7/index.html#/new/app`, then **An image** (try `louislam/uptime-kuma:1`) or **A Compose file** (Use Plausible's file) | **An image:** a name, and what its registry says as you type (public, version, port, its data folder, processors). **A Compose file:** a large paste box with a line count. Both have **Its name** and **Read it**. Then the same proposal. Files the Compose file mounts from beside it are listed under **Files it reads**, each pasted, and Deploy waits until they are. The deploy pulls images and keeps their digest. | **Approved** (2026-12-12) |

Code: `views/add-source7.js` (sample reads `uptime-kuma` and `plausible`), with small hooks in `views/add-app.js` (`isSrc()`, `srcSeg()`, `mountsHTML()`).

## Apps at scale (sidebar and Home, 2026-12-20)

With 12 apps on 3 servers the owner called the sidebar's apps list "a disaster if I keep adding more sites/servers". A first try (new sidebar sections, a bigger Home section drawn alone) confused more than it helped; this one changes as little as it can.

| Version | Address | What it tries | Verdict |
|---|---|---|---|
| today | `/v7/index.html?many=1#/` (click "All 29 apps") | "All N apps" unfolds every app into the sidebar; under each server on Home, every app's name, wrapping, then "N free" | — |
| v8 | `/v7/index.html?many=1&v8=1#/` | "All N apps →" opens the Apps page (the sidebar keeps its 5, needs-you first); on Home each server lists the apps that need you, then the biggest, up to 5, then "+ N more" (opens the server); "free" reads "left to set aside" | "ok… file this drawing" (2026-12-20) |

`?many=1` adds 18 small sample apps, to see the lists at scale. Code: `V8` in `app.js`, `views/side7.js`, `views/home7.js`.
