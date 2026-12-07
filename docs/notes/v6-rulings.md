# v6 rulings

The owner's rulings on the v6 dashboard, one line each, newest last. A new
ruling is one new line here, in the same pull request that acts on it. The
reasons and the page-by-page comparison are in `docs/notes/v6-drawing-audit.md`
and `redesign/README.md`.

## Rulings

- 2026-11-22: `redesign/v6` is the dashboard design. The live dashboard is reshaped to it.
- 2026-11-23: Total replacement: each screen is rebuilt to its drawing (its pages, sections, rows and words), never re-skinned. No mixing of old and new; the drift test (`web/src/test/drift.test.ts`) and `web/src/test/parity.ts` guard it.
- 2026-11-23: Lines the server cannot do yet are shown greyed and marked "Coming soon" (the settings engine's `soon`). Never invent data.
- 2026-11-23: A part has no page of its own; it is chosen on its app's tabs (`?part=`).
- 2026-11-23: Personal tokens and AI clients live under Settings, Your account; an app's deploy token in its Settings, Code & build, "Deploy from CI"; Cloudflare in Settings, General; registry logins in an app's Code & build.
- 2026-11-23: The control server has its own page with its own Settings (updates, address, what it keeps, its own backup, people, workspaces).
- 2026-11-23: Backups is one page; storages, policies and the recovery key are in Settings, Backups.
- 2026-11-23: Alerts' snooze and mute are buttons on each problem. Activity has no filter, only Show older.
- 2026-11-24: Gap 3 approved: an app from a ready-made image, and Deploy from CI.
- 2026-11-24: Gap 2 approved ("match the demo"): Addresses replaces Uptime.
- 2026-11-24: No redirects for old addresses, ever. When an address changes, every link is replaced.
- 2026-11-24: Names in addresses: `/<workspace short name>/apps/<app>`, `/<workspace>/servers/<name>`, `?part=<name>` (issue 453). Every page still needs a signed-in member; anyone else gets "not found".
- 2026-11-24: Clearer means less on screen: subtract, do not add explanation layers.
- 2026-11-24: Each piece of work is a branch and a pull request, tested by GitHub Actions. Heavy work (dev servers, containers, full test suites) runs in the cloud session or CI, never on the owner's computer. The owner merges, or says who may.
- 2026-11-24: The name "v6" in folders was a mistake; the old views were to be replaced in place. Only the drawing (`redesign/v6`) keeps the name. The drift guard and parity map live in `web/src/test/`.
- 2026-11-24: Pages live in `web/src/routes/<area>/` beside their data; shared pieces in `components/`; no version-named or new top-level folders.
- 2026-11-24: A database is a part of its app (redesign/v6): no Databases list or pages; its own settings, tunnel, upgrade and snapshots live in the app's tabs for that part.
- 2026-11-24: A server's Overview chart switch is CPU, Memory, Disk (with its 90% alert line) and Network; Disk history stays. The range buttons stay; Rename lives in a server's Danger zone; a server's head row shows only what its helper reports.
- 2026-11-24: An app's Settings, Notifications shows only the alert-routing spec's lines (where its outages go, Matters less, people to tell, Production is, each copy quiet or loud). The drawing's per-kind alert switches are dropped, not shown as Coming soon (PR 494).
- 2026-12-01: V7 pull requests do not merge on green CI and the session's own review: the main session reviews each against `redesign/v7`, and it merges only on the owner's "merge #N". A PR is green only when every job its changes call for has run.
- 2026-12-01: The sidebar's Update tag on the control server shows to owners and admins only.
- 2026-12-01: Deployments follows `deploys7.js` word for word: the drawn step names, the drawn row icons, The last lines for any deploy that has them, the Deploy button always "Deploy" (off with the drawn tooltip while one runs), part dots with the dashboard's tooltip, not the browser's title.
- 2026-12-01: An app's password covers every address that shows it (#1181). An address without a password of its own asks for the app's, unless "No password on this address" (off by default, admins, in Activity) makes it public on purpose; the switch shows on the Addresses tab only when the app has a password. Redirecting addresses keep the password for older helpers (#1174).
- 2026-12-01: An address that asks for a password (its own or the app's) always sends HTTP to HTTPS first, whatever its Force HTTPS; Force HTTPS cannot be turned off for it, and the API refuses with the reason (#1185). The addresses list's `forceHttps` says what the address does. When an app's last password goes, "No password on this address" is turned off on its addresses.
- 2026-12-02: When a terminal session ends, what was on screen stays, with the control server's sentence under it, so it can still be copied; the drawing's cleared box is not followed (#1227).

## Page order for matching the drawing

One branch and one pull request per page, in this order. Each pull request
carries before and after screenshots (desktop and phone) of the drawing and
the live page, the list of differences, and a CHANGELOG line.

1. Home
2. Apps list
3. One app: its header and every tab (the drawing puts the environment switch in the title)
4. Servers list and one server: Overview, Terminal, Settings
5. Add an app, both steps
6. Deployments and one deployment
7. The control server page and Add a server
8. Backups, Alerts, Activity, Addresses
9. Settings: workspace, app, server
10. Databases: not in the drawing. List what a page would need; change nothing.
11. Old pieces still shown outside `web/src/v6/`: `components/confirm.tsx` (the confirmation box, on about 30 screens), `components/metric-chart.tsx` (the charts) and `assistant/Dock.tsx` (the Assistant panel) still use hand-set sizes such as `text-[13px]`. Rebuild each to the drawing, and widen the drift test so "tokens only" covers all of `web/src`, not only `web/src/v6/` and the parity map.
12. DONE (docs/notes/v6-match/12-folder-move.md). Housekeeping last: move `web/src/v6/` into ordinary folders (done: pages in `web/src/routes/<area>/`); the name only marked new screens apart from old ones during the replacement, and the old ones are gone. Nothing on screen changes.
13. Databases fold into their apps (ruling 2026-11-24, docs/notes/v6-match/13-databases.md): no Databases list or pages; every link opens the app's tab with `?part=<name>`.

## A report with every pull request

Each pull request adds one file, `docs/notes/v6-match/NN-<page>.md` (NN is
its place in the order above), so whoever merges and releases can see what
happened, where and how without reading every diff:

- **What changed:** each difference from the drawing, and what was done about it.
- **Where:** the files changed, and any address, setting or API that changed.
- **How it was checked:** the tests added or run, and the screenshots taken.
- **Left as Coming soon:** what the drawing shows that the server cannot do yet.
- **Rulings and questions:** rulings made (also added above), questions asked, and the default built.
- **For the release notes:** one or two plain sentences for CHANGELOG.md.

Before the first page, a dev seed (through the action registry, so the one
write path holds) loads data shaped like `redesign/v6/data.js`, so the live
dashboard has apps, servers and alerts to compare.
- 2026-12-01: An app's Logs follows V7 (logs7.js): one rail of filters with counts beside a panel of lines that fills the screen; long lines still wrap by default (#1050). (docs/notes/v6-match/52-v7-logs.md)
- 2026-12-01: An app's Metrics follows V7: range and comparison, three visitor cards with deploy marks, a table of what each part uses. (docs/notes/v6-match/53-v7-metrics.md)
- 2026-12-01: An app's Terminal follows V7: its parts in the rail with what opens in each, commands to try, Copy 1 / Copy 2, the terminal filling the height. (docs/notes/v6-match/54-v7-terminal.md)
- 2026-12-01: A shared value that needs the app's address (PUBLIC_URL) only warns on a part that has none; a part's own value that needs it holds the deploy and names PUBLIC_URL. Add an app limits the values it saves to the parts it made, and apps it made before get the same limit by migration. (#1216 question 1, review of #1221)
- 2026-12-01: An app's Files follows V7 on the Files API: its folders on the server and storage off it in the rail, one folder with find, New folder and Upload, a text file open beside the list; deleting and replacing ask first; no SFTP card (not in the backend). (docs/notes/v6-match/55-v7-files.md)
- 2026-12-02: An app's Variables follows V7 version b: part picker, List or .env file, Find; needs strip; one table with the add row, Yours, Set by Stackstead and Kept from .env.example; secrets named under the .env file, not in it. (docs/notes/v6-match/56-v7-variables.md)
- 2026-12-02: An app's Addresses follows V7 version b: From the internet (main address first, add row, the DNS record while waiting, Make main, the largest upload for every address) and Inside the server; the switch "No password on this address" is in an address's menu. (docs/notes/v6-match/57-v7-addresses.md)
- 2026-12-03: An app's Settings follows V7 (settings7.js): one rail with The app and its parts, the open one's groups under it; every group on one page, heading and line left, card right; Copies after Code & build; Its parts as drawn, with Add a part. (docs/notes/v6-match/58-v7-app-settings.md)
- 2026-12-04: Add an app follows V7 (add-app.js), both steps and the first deploy: left-aligned as drawn; what is not built is not drawn, so An image and A Compose file are not offered on it and nothing says Coming soon; what was added since (the Compose file pick, Its data, Release step, shared variables, Needed marks) is placed by the V7 rules and judged live. (docs/notes/v6-match/59-v7-add-app.md)
- 2026-12-02: Files: viewers see the list only; opening and downloading need the developer role or higher (owner, review of #1228). An upload never replaces a file unless the person chose Replace; a save is refused when the file changed since it was opened (#1234).
- 2026-12-02: A part added to an app (Add a part, or a Compose import into the app's deploy group) joins the app's group and reads the values Add an app saved for its parts. Joining widens only those; a value limited to other parts by hand, a secret above all, is named and given only when the person chooses. Leaving or moving the group takes the part off the app's values, and the words say which. A variable form opened before a join keeps the joined part. (owner, #1244)
- 2026-12-04: Volumes nothing uses (#227, design 0018): named volumes of stopped apps from Dokploy or Compose are listed with Remove; the confirm names the volume, its app and size, and says the app is stopped and its data goes with it ("Remove, with confirm", owner, #1364). Nothing is removed on a schedule.
- 2026-12-05: Move an app (#546) design approved ("Approve with the fixes"): after 7b's switch nothing puts back by itself; a hand-ended A makes the owner choose Keep A or Keep B, the other copy kept with no end date (reminder after 30 days); Keep A starts a new backup timeline. Built into release/1.8.0 in pieces, each waiting for review and the owner's "merge #N". (docs/superpowers/specs/2026-12-03-move-an-app-design.md)
- 2026-12-07: Control server Settings, Updates has no Check now button, as the drawing has none; the automatic check stays (owner, #1430). The Only what I changed switch is drawn exactly: its knob sits 2.5px in from the track's top and left and moves in .22s.
