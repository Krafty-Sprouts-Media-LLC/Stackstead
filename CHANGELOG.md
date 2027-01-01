# Changelog

All notable changes to Stackstead are recorded here, newest first. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow
[Semantic Versioning](https://semver.org/). Entries are written for people who run
Stackstead, in plain words: what changed, whether you need to do anything, and how.

## [Unreleased]

## [4.0.0] - 2027-01-01

Each app gets its own Alerts page, IDs you can see and search for, and a clear answer to what fills a server's disk. More than fifty faults are fixed, most of them in backups, moves from Dokploy, deploys and logs. Update with the **Update** button; helpers update themselves.

**What to do:** nothing. What grew on a disk shows from the second day, as it is measured once a day.

### New

- **Each app has its own Alerts page** (#2530), in its menu after Deployments, with a red count while something is open. It shows what is open now, what ended in the last 90 days, by day, part and kind, and what keeps coming back. Press one to read its story: why, when it began, who was told, how it ended, the same trouble before, and the log from then.
- **Overview remembers a problem that ended by itself** (#2530): "All is well now. 2 alerts ended in the last 24 hours", and **What happened** keeps them.
- **Emails and Telegram messages about an app open that alert** on the app's page, also after it ended (#2530).
- **What fills a disk, at once** (#2521, #2524). A server's **Disk space** shows the last measure with its time, and measures again behind it; it said only "Measuring the disk…" for minutes. What no file explains is its own line, **Not accounted for**.
- **What grew** (#2524). Each app and volume says how much it grew this week, and an app's **Metrics** has a **Disk** panel with a chart of 30 days. The alert that a disk will be full says the pace and the app that grew most, and a new alert says when a part writes 5 GB or more outside its volumes: that fills the disk and is thrown away at the next deploy.
- **Every app and part has an ID you can see, copy and search for** (#2493), in its Settings. **See it all** lists what the app has on its server, by the names the server uses. Search finds an app, a part or a volume by its ID or a piece of it, also for a deleted app. From its next deploy on, what an app runs carries its name, so `docker ps --filter label=stackstead.app=NAME` lists it.
- **An alert rule turned off can be turned on again** (#2325), under **Rules turned off** on Alerts.

### Changed

- The workspace's **Alerts** can show one app alone, and **Resolved** goes back 90 days; it was 7 (#2530).
- Turning previews off says what it does: it deletes the open previews (#2304).
- The old copy of a moved app is mentioned again after 30 days, so it is not forgotten on the old server (#1434).
- Rolling back across a database update says when it cannot bring the version back (#1764).
- Changing the mail server's host asks for its password again. Owners get a notice when someone resets a person's two-step sign-in. A pull request from outside your repository no longer gets the dashboard's address in its preview.

### Fixed

**Backups and moves**

- Restore tests run also when the daily backup is at 22:00 or later (#2291).
- Restoring only a Redis database's settings no longer fails its own check (#2290).
- Removing old database history is tried again when the control server stopped during it (#2289).
- The instructions kept beside your backups give the right commands for MariaDB, MySQL and ClickHouse (#2288).
- Moving from Dokploy: a schedule that was off stays behind instead of starting to run (#2297), a moved scheduled job gets the app's variables (#2298), a copy or a switch that fails says why and can be tried again (#2299, #2300), a move can always be finished (#2302), and a failed copy no longer hangs until its time limit (#2278). Importing a Compose file again can set an entrypoint (#2292).
- A failed database import from a Compose file has **Import again** (#2327).

**Deploys**

- Previews of pull requests start again (#2459).
- A version you staged survives a deploy by CI, by the registry or by **Deploy a tag** on other parts (#2294, #2293), and trying a failed restart again does not deploy it (#2295).
- A Dockerfile's health check written as a shell line works with pipes, quotes and variables (#2286), and a release step is read right from an if/then script (#2287).
- Build on GitHub notices changed files with accents in their names, and files moved out of a part's folder (#2285).
- Saving volumes no longer mixes up their read-only marks (#2306). Watching a registry on a private address works when that is allowed (#2305). Add an app and Delete no longer contradict each other about backups (#2505).

**Alerts, logs and uptime**

- A missed check-in on a schedule with gaps, such as weekdays, stays open until the job calls (#2308), and the default grace is shown (#2312).
- Uptime older than 7 days keeps its whole day (#2307).
- "Can't confirm its connection" ends after the control server restarts (#2283). A removed address is offered as a recent change (#2282), and **Clear the build cache** opens the right page (#2281).
- Live logs follow a copy that starts later or comes back (#2279), and go on when the server's helper reconnects (#2296). Older lines no longer repeat or skip (#2303).
- A log search that failed says so (#2324), and one that stopped at its time limit too (#2284).
- Server charts leave a gap where nothing was measured; they drew zero (#2311).

**The dashboard**

- Saving a file warns when it changed since you opened it (#2313).
- Enter in Search opens the commit, address or server you pasted (#2323).
- Editing the email channel no longer asks for the whole mail server (#2322). Clearing **Watch for** really stops the watch (#2321). Saving commands keeps quoted words together (#2320).
- One failed refresh no longer closes the app's terminal (#2319), **Try** no longer shows an old count under a new statement (#2318), and switching copy on Environments no longer carries the other copy's branch over (#2317).
- Typing the name of a secret again in **Add** keeps it a secret.
- Many small points of security and care under the surface, among them: terminals end as soon as the right to them does, secrets built from other values are hidden in logs, and many people opening Alerts at once cannot hold up the control server.

## [3.3.6] - 2026-12-28

Teme no longer says that updates can't run when they can. Update with the **Update** button; helpers update themselves.

### Fixed

- **Teme's Updates page no longer says "Stackstead refused the deploy token"** (#2519) on a site with **This app may update itself** on. Its updates worked all along; only the check of its token was refused. The warning goes away by itself a few minutes after this update: no new token and no deploy are needed.

## [3.3.5] - 2026-12-28

The control server can be renamed, alerts and Activity say which app they are about, open tabs load the new dashboard by themselves, and seventeen small faults are fixed. Update with the **Update** button; helpers update themselves.

### New

- **The control server can be renamed** (#2515), in its **Settings**, **Name**, by an instance admin. The new name shows at once everywhere in the dashboard. Its address and its machine's hostname stay as they are.
- **Alerts and Activity say which app** (#2514). Several apps can each have a part called `scheduler`; Overview and Activity now say "Blog · scheduler", with the copy when it is not production, and so does the first line of an email or a Telegram message. Older lines say it too, except for addresses removed before this version. A problem told more than once is one line on Overview.
- **An open tab loads the new dashboard after an update** (#2510). It reloads by itself; while you are typing, or have a panel or a terminal open, it shows a line with **Reload** instead. This works from the update after this one: reload your open tabs once now.

### Fixed

- What you typed stays when saving fails: a value under **Needs a value** (#2405), and a change in Settings (#2429).
- A failure is now said when **Update** is refused on the control server's Logs or Activity (#2434), and when who is told about an app could not be changed (#2411).
- One failed refresh no longer replaces a server's page or closes its terminal (#2425).
- A database's revealed password is hidden when you pick another database; it stayed, shown as the other one's (#2410).
- Check-ins say "copied" only when the URL was copied (#2395).
- Stopping a part ends its **Out of memory** and **Memory keeps growing** alerts (#2342), and a quieted alert has no empty menu (#2398).
- Sizes in a database's changes keep their tenth: 1.5 GB was "2 GB" (#2439).
- Words: "CPU above" in Activity (#2339), "ClickHouse 26.8" in Add an app (#2402), what started a deploy (#2417), one and several on the restore page (#2418). Add an app no longer promises a backup every night when no policy makes one, and deleting an app says that its databases' data stays on the server until you remove it in **Review** (#2505).
- A server's firewall no longer has a **Change** link to a page without a firewall setting (#2423), and questions open with their movement again (#2391).

## [3.3.4] - 2026-12-27

ClickHouse no longer spends most of its memory on logs about itself. Update with the **Update** button; helpers update themselves.

### Fixed

- **ClickHouse no longer spends most of its memory on logs about itself** (#2509). Questions from an app could be refused with "memory limit exceeded" though its own data was small, and more memory did not help. New databases have the heavy logs off; the ones that help find a fault are kept for 7 days.

**What to do:** if you run a ClickHouse made before this version, open its **Settings**, **What runs**, and beside **Heavy logs about itself** choose **Turn them off…** at a quiet moment. It is backed up, then restarts once on the newest build of its version. Tick **Also delete what they wrote** to get the disk and the memory back at once.

## [3.3.3] - 2026-12-27

A deleted app goes offline at once, what it leaves on the disk is always shown, and the Update button works for everyone. Update with the **Update** button; helpers update themselves.

### New

- **The Update button works for everyone, with nothing to set up** (#2496). Stackstead looks for new versions in its public releases on GitHub, and still uses only what its own signature proves. A release storage you set before keeps working; under **Update settings**, **Use GitHub instead** leaves it.
- **Teme updates itself with one switch** (#2490). In **Settings**, **New versions**, **This app may update itself** is now on or off when Stackstead can tell which part does the updating, in place of a list of parts. If a token you once put in by hand is used instead of Stackstead's own key, the page says so and offers to remove it.

### Fixed

- **A deleted app stops at once** (#2504). It kept running and answering visitors until something else changed on its server, such as a deploy. The same was true of a part deleted alone. A server that is away at that moment stops it when it is back.
- **Last deploy says when the version running now went live** (#2483), on Overview, on Apps and on the app's own page. It counted deployments still under way, failed ones, those of a database alone and those of another copy, from when they were asked for.
- **What a deleted app leaves can always be found and removed** (#2491). A server's **Review** now lists all of it, with the app's name and the day it was deleted. What cannot be removed yet is under **Held back**, with the reason; it was left out without a word.
- **Release steps and scheduled runs no longer leave containers behind** (#2491) when the server's helper stops or updates during one. They kept a deleted app's files on the disk. Helpers remove the old ones by themselves after they update.
- **The terminal: Ctrl+V pastes, and the cursor starts in the right place** (#2492). The shell now starts at the size of its box; it started one column wide and was resized under its first prompt. Ctrl+Shift+V and the right-click menu paste as before, and Ctrl+C still copies when text is selected.
- The row of tabs on the AI page has no scrollbar beside it (#2484). Thanks to Raju Muke.
- System details on a server's page says when builds are off there, and the capacity planner says "1 copy fits" (#2494). Thanks to Raju Muke.

## [3.3.2] - 2026-12-26

Variables has one row for each name, and says when a value you set is not used. Update with the **Update** button; helpers update themselves.

### New

- **Variables has one row for each name** (#2478). It says who reads the value in a few words, or how many values there are when parts read different ones; open it to see each with its parts. Changing a value asks which parts get it, so one change can reach all of them.

### Fixed

- **A value you set for every part, hidden by empty ones** (#2479). Apps added from a Compose file before 2.0.9 could keep an empty value on each part for a line such as `S3_BUCKET: ${S3_BUCKET:-}`, and the part then got nothing, whatever you set for every part. The page now says so, and **Use the values for every part** puts it right for all of them at once. Import again offers it too. An empty secret is no longer called short or easy to guess.
- A part that stops in its first seconds has those stops counted, and several stops found together keep their own times and exit codes (#2461).
- A running ClickHouse database no longer says its numbers will show once it is running: Stackstead does not read them yet (#2460).
- On Overview, the line under a part's memory (its peak) no longer runs across the row's border (#2462).

**What to do:** open **Variables** on an app you added from a Compose file. If it says values you set are not used, choose **Use the values for every part**, look at the list, and deploy.

## [3.3.1] - 2026-12-26

An app with an Update button of its own, such as Teme, can update itself without a pasted token. Update with the **Update** button; helpers update themselves.

### New

- **An app can update itself, with no token to make or paste** (#2473). For an app with an Update button of its own, such as Teme: open its **Settings**, **New versions**, and on **This app may update itself** choose the part that does the updating (Teme's is `updater`), then deploy once. The part gets a deploy token for this app and nothing else. It belongs to nobody, so it keeps working when people leave, and it ends as soon as you choose **No**.
- **A Compose file can say it** with `self-update` in a service's `x-stackstead` block, so the app has it from the start.

**What to do:** nothing. Apps that already update with a token you made keep working. To switch one, choose its part as above, remove a token variable you set on that part yourself, deploy, and revoke the old token.

## [3.3.0] - 2026-12-26

An app's settings on one page in plain words, one place to choose a part, and a Database page that opens ClickHouse too. Update with the **Update** button; helpers update themselves.

### New

- **Settings is one page, in plain words** (#2463). What people come to do is first: more memory, an address, a password or key, an earlier version, older data, restart, stop. Under it is every setting, with what few people need folded away for experts. Search finds a setting by its plain name or its technical one.
- **A part is chosen in one place** (#2463): across the top of **Settings**, **Logs**, **Metrics**, **Terminal**, **Variables** and **Database**. What it changes is right under it, and the part stays chosen as you go between them. On **Logs** a part that wrote errors says how many.
- **Give it more memory** shows what the part uses now and at its highest, beside sizes that suit it.
- **A Database page** (#2467) with every PostgreSQL and ClickHouse database of the app at the top: tables, rows, structure and a question in SQL. It only reads. In ClickHouse a question stops after 30 seconds or 256 MB, so it cannot take the app's memory. An AI you allow to read data can ask a ClickHouse database too, with your approval each time.

### Changed

- **Metrics has charts only** (#2463). Choose a stop, a deploy or a point on the chart and **Logs** opens at that moment.
- **The rules for previews are on Environments**, under **Change** beside the previews. They were in Settings.
- The app's menu says **Change it** where it said Configuration, with Settings first, and no longer lists the parts.

### Fixes

- **The small graphs are one line again** (#2464) on a server with many containers. Readings came too far apart, so they were drawn as bars.

**What to do:** nothing. Reading ClickHouse needs the 3.3.0 helper on its server, which updates itself after the control server.

## [3.2.1] - 2026-12-26

Fixes for restores, database upgrades, copies of an environment, cancelled deploys and moves from Dokploy. Update with the **Update** button; helpers update themselves.

### Fixes

- **Restoring only a database's settings leaves its data alone** (#2270). It moved the live database to a new, empty volume. The restored settings also no longer name an older volume or version than the one it runs on.
- **Restored data is never cleaned up while an app uses it** (#2269). When the deploy that switches to restored data failed and nobody pressed Undo, the data could be removed after 7 days. Undo now stays for as long as the app still runs on its old data.
- **A database upgrade stops every app that uses it, or does not start** (#2328). If the list of apps could not be read in full, one could go on writing and lose what it wrote.
- **Apps start again after Make it a managed database** (#2272), once their server answers, when it was away at the end.
- **A server is never told to run half of its apps** (#2277). A database error while Stackstead read the list could stop the others until the next deploy.
- **A copy of an environment builds from Git like the original** (#2273): the same repository, branch and tags. **A push to that branch now deploys such a copy too.** Change its **Git branch** if you want another. Copies you made before keep what they have.
- **The After command always runs once Before has** (#2274), also when the deploy is cancelled or replaced. The app could stay in maintenance mode.
- **Moving from Dokploy:** files go into the volume the app really mounts, whatever its name (#2275), and a project with a database and a scheduled job can be switched (#2276).
- **Make it a managed database opens from the dashboard** (#2271). It said "We couldn't find that".
- **A failed deploy's cause is read safely** whatever the app writes in its last lines.

## [3.2.0] - 2026-12-26

The AI can make changes, and asks you before each one. Clients connect by signing in. Update with the **Update** button; helpers update themselves.

### New

- **The AI can act, and asks you first** (#2452). The assistant, Claude, ChatGPT, Claude Code and other clients can now ask to deploy, restart, go back, change variables, sizes, addresses and databases, back up, restore, create apps and more. You see exactly what each request changes and how to undo it, then approve or decline. Nothing changes before that. If the change needs a secret, you type it and the AI never sees it.
- **An AI page** in the sidebar: what waits for you, how to connect a client, what an AI may ask for, and what it did, with Undo.
- **Connect with a sign-in** (#334): Claude, ChatGPT, Claude Code, Codex, Cursor and VS Code can sign in through your browser, with no key to paste. The address is always on the page, with the steps for each client.
- **What it may do is yours to choose**: per client, look only or look and ask, which apps, and logs; and for the workspace, each kind of change on or off. No AI can delete an app, a database, a server or a backup, or see a secret value.

**What to do:** clients you connected before still only look. To let one ask for changes, choose **Change** beside it on **AI**, **Connect**. The assistant can ask from this version on; turn off what you do not want under **AI**, **What it may do**.

## [3.1.10] - 2026-12-26

The .env file shows every variable, and an app's page shows its own storage and version. Update with the **Update** button; helpers update themselves.

### Fixes

- **The .env file shows every variable** (#2449). With every part picked it was empty when the variables went to some parts only, as in most apps with several parts. It is now grouped by where each variable goes, and saving keeps each there.
- **A pasted .env leaves names already there alone** (#2315), whichever parts they go to, and **a variable kept as a file stays one** (#2314) when its value is changed in the .env file or by typing its name again.
- **The picture of an app shows storage off the server only when a bucket is filled in** (#2450). Empty storage settings, as in every Teme app that keeps its files on the server, counted before.
- **An app's version is its own** (#2451), never that of a search engine, cache or file store deployed with it. Earlier deploys are corrected too.

## [3.1.9] - 2026-12-25

www sends visitors to your site, and the Overview says how the last backups went. Update with the **Update** button; helpers update themselves.

### Fixes

- **www sends visitors to your site** (#2267), and the other way round. Turn it on for an address you already have in its **…** menu; an address says when its www name points to the server and leads nowhere, with **Send it here** beside it. A site you add now has it from the start, unless you leave it out.
- **The Overview's Last backup says what happened** (#2253): how many failed or were skipped, and "Backing up now" only while one runs.

## [3.1.8] - 2026-12-25

Bug fixes: the Backups page, storage errors, and addresses that are not set up. Update with the **Update** button; helpers update themselves.

### Fixes

- **A name that points at a server but is not set up there answers "not found"** (#2249), such as a `www` address without its switch. Before, it answered as a working site with an empty page.
- **A storage's refusal is said in plain words** (#2245), such as "the storage refused this access key", instead of the backup tool's own text with addresses and empty fields.
- **Backups says how many were missed last night** (#2244), skipped ones too, and shows all of the last 14 nights. Before, a night when most were skipped read "All finished", and with many apps only the last few nights were real.

## [3.1.7] - 2026-12-25

Bug fixes: false disk warnings, PostgreSQL's going back to any second, previews and moves. Update with the **Update** button; helpers update themselves.

### Fixes

- **A deleted app's last backup is no longer left in your storage** (#2257) when it ended just as the app's backups were being removed.
- **A GitHub that does not answer no longer holds up previews** (#1432): the comments on pull requests are written beside them.
- **Going back to any second opens on a server with many backups too** (#2237). PostgreSQL's base backup gave up after 2 hours behind the night's other backups; it now waits its turn.
- **"Full in about N days" counts the days a disk shrank too** (#2077). A disk that goes up with deploys and down with the clean-up no longer reads as filling, and no longer raises an alert.
- **How a move ended is no longer lost** (#1525) when a server's helper stops at that very moment.

## [3.1.6] - 2026-12-25

Backups: a lost one is taken again the same night, and clean-ups and updates no longer get in their way. Update with the **Update** button; helpers update themselves.

### Fixes

- **A backup that was skipped or cut short is taken again the same night** (#2233), 30 minutes later and up to three times, instead of the next night.
- **Removing a deleted app's backups no longer holds up every other backup** (#2232), on any server, while it waits for its turn.
- **A server's helper lets a running backup finish before it updates** (#2234), for up to 2 hours.

## [3.1.5] - 2026-12-25

A server's page can now remove what a deleted or moved app left behind. Update with the **Update** button; helpers update themselves.

### Fixes

- **What a deleted or moved app left on a server can be removed** (#2225). The server's page counted it under Apps' data and offered nothing. It is now in Review, with the app's name when it is known; nothing goes unless you tick and confirm it. It shows once the server's helper has updated.

## [3.1.4] - 2026-12-24

Bug fixes: links on other copies, held deploys, and previews. Update with the **Update** button; helpers update themselves.

### Fixes

- **A deploy held for an address inside a default** (#1692), such as `${SITE_URL:-${PUBLIC_URL}}`, says the app has no address.
- **A preview's comment on its pull request is tried again** (#1432) when GitHub was down or busy.
- **A roll back link to a deploy no longer listed says so** (#1469) instead of doing nothing.
- **Links on a copy that is not production stay on that copy** (#2223): All metrics, Every deploy, All its variables, Open Addresses, a log search's results and others opened production's page instead.
- **Add, on an app's Addresses with nothing typed,** puts the cursor in the box instead of doing nothing (#2223).

## [3.1.3] - 2026-12-24

Bug fixes: app addresses, the copy a page opens on, server figures and alerts. Update with the **Update** button; helpers update themselves.

### Fixes

- **An app's pages open on production** (#2219). With another copy whose name sorts before it, such as `develop` or `pr-12`, Variables, Logs, Settings and the other tabs opened on that copy instead, and the Overview named it above production's own figures.
- **The assistant knows which server you are looking at** (#2220) when you ask from a server's page.
- **A running app keeps its address until you deploy** (#1763). Saving a schedule for it, or taking its port away, took its Stackstead address and DNS record down at once, before any deploy. The app map also showed it as a scheduled job already.
- **One container that levels off no longer hides or raises a growth alert for the others on its server** (#1387).
- **A Docker that hangs no longer stops a server's processor, memory and disk figures for good** (#2002), and the helper's report no longer waits on the proxy and the builder as well.
- **Times such as "60 minutes ago" and "48 hours ago" read "1 hour ago" and "2 days ago"** (#2002).
- **A one-line command taken from another service of a Compose file with `extends`** (#1451) keeps a value that holds spaces in one piece.

## [3.1.2] - 2026-12-24

Bug fixes: Compose imports, a server's security updates, and messages. Update with the **Update** button; helpers update themselves.

### Fixes

- **Security updates** are no longer said to be off (#1342) when the server's settings turn them on in apt's block form.
- **Importing a Compose file again finds a deploy group you renamed** (#1337), and no longer makes a second one.
- **Messages about registry logins and Cloudflare name the page that exists** (#1312): Settings, General.
- **One `x-stackstead` block written wrongly in a Compose file no longer drops every part's** (#1465): schedules, deploy groups and release steps of the others apply, and the wrong one is named.
- **The notice on a copy that is not production, and the small messages at the bottom right, follow the design** (#2214).

## [3.1.1] - 2026-12-24

Fixes a site that could stay without its HTTPS certificate, and backups that were skipped as busy. Update with the **Update** button; helpers update themselves.

### Fixes

- **Backups no longer crawl after one was cut short** (#2228). A backup stopped half way, as by an update, left the storage locked; every backup after it then waited 30 minutes to tidy up, until most were skipped as "busy with other backups". Such a lock is now cleared by itself. It starts once each server's helper has updated.
- **Going back to any second now works with PostgreSQL's official images** (#2227). Its base backup could not connect to an https storage such as Cloudflare R2: "certificate signed by unknown authority". Every try failed and took the server's one backup turn meanwhile. Reading it back for a restore had the same fault. It starts by itself once the server's helper has updated.
- **A site could stay without its certificate for good** (#2224). Let's Encrypt sometimes issues a certificate and answers "Certificate not found" when the web proxy asks for it a moment later; the proxy then gave up. Each server now orders it again itself and waits until it is handed over. Servers do this once their helper has updated; you do not need to do anything else.
- **Built with Go 1.27.5 and its newest network library**, which carry the security fixes Go published today.
- **An address with no certificate says why** (#2224), in the words of Let's Encrypt, or "Being issued" while it is. Before, it said "remote error: tls: internal error". The reason is in the server's own log too.

## [3.1.0] - 2026-12-24

Previews of your own pull requests can use the secrets you let in. Update with the **Update** button; helpers update themselves.

### New

- **Previews can use a secret you let in** (#2199). On **Variables**, on a copy that is not production, changing a secret shows **Use in previews**: off by default, and asked first. Pull requests from outside never get one, and production's secrets never reach a preview.

## [3.0.1] - 2026-12-24

Bug fixes: Add an app with big repositories, deploys, and the installers. Update with the **Update** button; helpers update themselves.

### Fixes

- **Add an app reads a big repository in full** (#2011). In one with more than 2,000 files the Compose file could be missed, and an app of seven parts showed as one.
- **Add an app no longer asks for an address Stackstead sets itself** (#2081), such as `STACKSTEAD_URL_WEB`.
- **A part built from a named stage of a Dockerfile keeps that name** (#1974), also when it is the last stage. Before, a stage added after it changed what the part was built from.
- **A deploy that went live is no longer recorded as failed** (#141) when the control server restarts while the old copies stop.
- **The installers say they are still working** (#1655) during steps that take minutes, such as system updates.

## [3.0.0] - 2026-12-24

The new Stackstead: every page of the dashboard in its new design. Nothing in your apps, servers or settings changes. Update with the **Update** button; helpers update themselves.

Every page of the dashboard now follows the new design. Nothing in your apps, servers or settings changes, and nothing is to be moved or set again.

- **Moves from Dokploy** (#2176) have their new look: a list of your moves with how one works beside it, and each move on its own page, step by step, with its counts, its DNS records and the full report. If a line could not be removed from a Dokploy server, the command for it now stays on the page after you finish.
- **Restoring a backup** (#2177) has its new look, with its four steps on top.
- **Questions before an action** (#2178) are one box everywhere, with an icon that is red only when something is lost. Menus and side panels use the sizes they were drawn with.
- **Promote** is back (#2198): on an app's **Deployments**, one part's exact version goes to another environment. Its button had been missing since the app pages were rebuilt in November.
- **A required variable can be taken off the list** (#2201): on **Variables**, a name a part needs and nothing gives it is shown with **Not needed** beside it. Before, it stopped every deploy until you gave it a value.
- **Jumping to a panel** (#2204), such as **Review clean-up** on a server, no longer slides the whole dashboard up and cuts off its top bar.

## [2.23.0] - 2026-12-24

App settings that say whose they are, and deleting an app in one question. Update with the **Update** button; helpers update themselves.


### Changes

- **Deleting an app with protected databases** asks about them in the same question (#2196): tick the databases it names, and they go with the app. Before, you had to find each one's switch in its own settings. A part's settings now say they are for that part only, with a link to the app's.
- **Every page opens at its top** (#2197). Before, it opened as far down as the page you came from. Back returns to where you were.
- **The settings menu says whose settings are open** (#2196): the app's, or one part's, in a box under its name. What was **Danger zone** is now named for what it does, such as **Stop or delete**, and the other parts are listed apart.

## [2.22.0] - 2026-12-24

Deploy only the versions you tag, and see what each app keeps on a server's disk. Update with the **Update** button; helpers update themselves.

### Fixes

### Changes

- **Deploy only tagged versions** (#1843): give an app a pattern such as `v*` in **Settings**, **Code & build**, and only a tag that matches it builds and deploys. A push alone then does nothing, so a private repository spends no GitHub minutes on it. Without a pattern, every push deploys, as before. For an app that builds on GitHub, choose **Open the pull request again** afterwards and merge it.
- **What each app keeps on a server's disk** (#2193): the largest are named under **Disk space**, and **See each app** lists every one, with its volumes and databases, and what deleted apps left. The helper must be updated first.
- **Older images of your apps** that Stackstead has no record of downloading, such as those of deploys that failed before 2.20.1, are listed apart, and removed only when you say so (#2083).
- **A server that has used all of Docker's address ranges** still starts new apps (#2026): Stackstead then gives a network a small range of its own.

## [2.21.0] - 2026-12-24

Stop and start an app, and fixes for main domains, scheduled parts, Cloudflare's 525 and the terminal. Update with the **Update** button; helpers update themselves.

### Fixes

### Changes

- **Stop and Start an app** (#2192), or one part of it, from its menu or its settings. Its files, databases, settings, addresses and backups are kept, visitors are told the site is not running, and only Start runs it again. Before, **Stop or delete** could only delete.
- **A main domain can be changed or removed** from its own menu (#2005). Removing it says which address becomes the main one.
- **A scheduled part shows its runs** (#2003): the last one, the next one, and the output of one that failed. Before, it said Failing, with no numbers and no way to its output.
- **A site behind Cloudflare that answers 525** says why and what to do (#2023), and its certificate is read on your server, not from Cloudflare.
- **The terminal's cursor** no longer sits in the middle of the first prompt (#2191).

## [2.20.2] - 2026-12-24

Bug fixes: renaming an app, and what an app prints when it goes live. Update with the **Update** button; helpers update themselves.

### Fixes

- **Deploy requests**: a long email no longer runs over the outcome beside it (#2187).
- **Renaming an app** takes you to its page under the new name, not to "App not found" (#2184).
- **Renaming an app that builds on GitHub no longer stops its deploys** (#2185). The workflow keeps the name it was set up with. An app you renamed before this update is put right too.
- **Add an app shows what the app printed when it goes live** (#2186), such as a setup code, on its own with **Copy**. The log below it now holds the whole deploy, each step and part under its own heading.

## [2.20.1] - 2026-12-23

Bug fixes: deploys from CI, backups, clean-up and addresses. Update with the **Update** button; helpers update themselves.

### Fixes

- **A deploy from CI no longer gives its tag to ready-made parts** (#2063), such as ClickHouse or MinIO, that share a deploy group with your own images. They keep the tag they run. Your own images are the ones kept where the group's image repository is, or under the owner of the app's Git repository. If one of your images is kept somewhere else, it no longer follows the group's tag: set its tag on the part.
- **Backups wait for a busy server** (#2082). A backup whose turn did not come within 2 hours was skipped; on a server that is online it now waits up to 12 hours, and the next one starts as soon as the one before ends.
- **Volumes waiting to be removed** (#2084) are looked at one by one. One that a part uses again is no longer removed, and one that cannot be removed no longer holds up the rest.
- **Images of failed deploys are removed** a day after their download (#2083). Before, they stayed for good, and could be counted as other software's. Images already left behind by earlier versions are not found by this.
- **A domain moved to another part is checked at that part's own path** (#2007), not at `/`, so moving an API's domain no longer says "Site down". Checks you already have keep their path.
- **An app with two public parts shows the address visitors use** (#2008): the one of the part called `web`, its main domain first. Each part says its own address under **Public access**.
- **Add a domain** no longer asks for a DNS record when the domain already points to the server (#2006), and no longer ends "pointing to ." when the server's address is not known (#2127).
- **The terminal's "Stopped before it ran" box** can be read in the light theme (#2004).

## [2.20.0] - 2026-12-23

Add an app in the newer design, in three steps. Update with the **Update** button; helpers update themselves.

### Changes

- **Add an app in the newer design** (#2046), in three steps: **Source**, **Configure** and **Deploy**, with where you are at the top. Everything it did is still there.
  - Each thing to check is a block of its own, and the **Summary** with its **Deploy** button stays beside them.
  - A part's memory is one drop-down instead of a row of sizes.

## [2.19.0] - 2026-12-23

Every box that asks for something is a side panel in the newer design. Update with the **Update** button; helpers update themselves.

### Changes

- **Every box that asks for something is a side panel in the newer design** (#2169): deploying, adding a part, a copy or a database, inviting people, backup storage and keys, connections, and the rest. The heading and the buttons stay in place while the middle scrolls. Short questions, such as "Revoke this?", stay small.
  - **Deploy** says a problem several parts share once, with their names.
  - An app's **Overview** shows its worst problem and how many more there are, so the app stays in view. Press to see them all.

## [2.18.0] - 2026-12-23

Your own icons for apps and servers, a workspace logo, a new token you can search, and menus in the newer design. Update with the **Update** button; helpers update themselves.

### Changes

- **Your own icons** for apps and servers, and a logo for the workspace (#2162). Upload a PNG, SVG, WebP or ICO, choose one from the library, or set one or two letters on a colour. Everyone in the workspace sees it. Owners and admins change it: **App icon** in an app's Settings, **Server icon** in a server's, **Workspace logo** in the workspace's.
  - Only a small copy of an image is kept, never the file itself.
  - Renaming a server moved from its **Danger zone** to **Name & icon**.
- **New token** is a panel of its own (#2165). For a deploy token, type to find an app or a part instead of scrolling through every part of every app. A part of a deploy group says to choose its group. Expiry is one press: 30 days, 90 days, a year, never, or your own number.
- **Every menu in the newer design:** an icon on each line, more room, and the one you point at is coloured. An app's **More** menu starts with **Restart every part**.

## [2.17.0] - 2026-12-23

Query stats no longer stop an app's deploy, and an app's own menu lists its parts. Update with the **Update** button; helpers update themselves.

### Changes

- **An app's own menu lists its parts**, on every page of the app (#2159). Each shows its state and memory; press one to see it on the Overview.
  - **Database** opens the app's database, for those who may look inside it. **Addresses** says how many there are.
  - **Needs attention** on the Overview is one short row for each thing. A row opens the alert, where its fix and **Ask why** are.

### Fixes

- **A database's query stats no longer stop an app's deploy** (#2027). Stackstead put PostgreSQL's `pg_stat_statements` in the app's own schema, and an app that checks it owns everything there, such as TemeCMS, refused its release step. It now goes in a schema of its own, `stackstead`. One already in `public` is moved within a few minutes of its server's helper updating.

## [2.16.0] - 2026-12-23

Pins, the menu, side panels and the assistant in a newer design, and graphs that keep up. Update with the **Update** button; helpers update themselves.

### Changes

- **The menus, side panels and assistant in a newer design** (#2046).
  - Every panel that slides in from the right looks and closes the same way. They are wider, so forms are no longer squeezed.
  - **Pinned apps:** pin or unpin an app with the pin on its own page. The **+** in the menu, or **Manage pins** on **Apps**, opens the list: find an app by name or address and press it. Each pinned app shows its state as a dot.
  - **App icons** are one white letter on the app's own colour.
  - The narrow menu opens when the mouse rests on it and closes when the mouse leaves. Passing over it does not open it (#2156).
  - An app's menu lists **Environments** and **Setup checklist** under **Configuration**. The name at its top says which copy you are on.
  - **New** is now called **Create**.
  - **Ask AI:** the questions it suggests are easier to press, and **Approvals** is where changes will wait for you.
  - On a phone, the menu has a button to close it.
- **Apps** and the **Overview** show each app's requests over the last hour as a small line (#2109).
- The **Overview**'s Performance has a 30 day range (#2108). **Needs attention** shows 3 things, then **Show all**.

### Fixes

- **Orbit's graphs move.** They show the last 10 minutes, with a new reading every 15 seconds, instead of an hour of averages that looked frozen. A part without readings says so (#2155).
- **Performance graphs** are whole for an app with little traffic (#2157). A quiet minute was stored as not measured, so the line fell apart and could be empty; minutes from before this update stay as they were stored. The line no longer dives at its right edge, and small numbers on its axis keep their decimals.
- **Orbit** is there for every app up to ten parts. It was left out, without a word, for apps with more than three parts that run code or more than four that keep data. Above ten parts the page says so (#2148).
- With the menu folded, pointing at an app or the control server shows its name again.

## [2.15.0] - 2026-12-23

An app's tool pages and People in a newer design. Update with the **Update** button; helpers update themselves.

### Changes

- **An app's tool pages and People in a newer design** (#2046). Everything they did is still there.
  - **Environments** and **Addresses** list each copy, preview and address with its facts under it, instead of in a wide table.
  - **Variables:** the find box is on the table, and variables that still need a value are beside it.
  - **Terminal**, an app's and a server's: the terminal is taller, with its quick commands beside it.
  - The page behind an app's setup line is now called **Setup checklist** (it was **The Stackstead way**).
  - **People:** find someone by email or role, see what a role may do before you invite, and **Compare roles**. The page no longer says that owners must use two-step sign-in: Stackstead does not force it.

## [2.14.0] - 2026-12-23

The server pages, Updates and Add a server in a newer design. Update with the **Update** button; helpers update themselves.

### Changes

- **A server, the control server, Updates and Add a server in a newer design** (#2046). Everything they did is still there.
  - **A server's Overview** shows how it is doing first: press **CPU**, **Memory**, **Disk** or **Network** for its chart. Beside it, **Disk space** shows what fills the disk as a ring, with what is free in the middle and **Clear** for images nothing uses. **Hosted apps** has a find box and says each app's state and its share of the server's memory. **System details** says what the server is and what its helper reports; before, that stood under its name.
  - **The control server's Overview** has the same panels. One line says how its updates go and leads to **Updates**.
  - **Updates** shows the version you run and the one on offer in one banner, the steps of an update, your servers and their helpers, and the settings in short. **Release notes** opens what changed. **Edit** opens when updates install, which versions, and where they come from.
  - **Add a server** keeps the name, the command and the wait in one place, with how far you are beside it.

## [2.13.0] - 2026-12-23

Signing in and coming back from GitHub in the new design. Update with the **Update** button; helpers update themselves.

### Changes

- **Signing in, back from GitHub and a missing page in the new design** (#2046, step 7 of the v10 redesign, its second part).
  - **Signing in**, the two-step code, a forgotten password, a new password, first setup and an invitation share one new page, with a picture beside the form. The eye in a password box shows what you typed. Light or dark colours can be chosen before signing in.
  - Some buttons have new names: **Create workspace** (first setup), **Send the link** (forgotten password) and **Save password** (new password).
  - The **two-step code** is one box: type or paste the 6 digits and it goes on by itself, as before.
  - Coming **back from GitHub** shows what happened, what GitHub shares and the next step. When the list of repositories cannot be read, it says so and offers **Try again**.
  - An address that does not exist says **This page is unavailable** and offers **Overview** and **Search workspace**.

## [2.12.0] - 2026-12-23

The list pages in the new design, and the **+** for pinned apps is back. Update with the **Update** button; helpers update themselves.

### Changes

- **Apps, Deployments, Alerts, Activity, Addresses and Backups in the new design** (#2046, step 7 of the v10 redesign, its first part). Every page is at the same address and does what it did.
  - **Apps:** show them as a list, cards or a map by server, and sort the list by its columns. **Pinned** shows the apps in your menu. **Needs you** is now called **Needs attention**. The numbers that stood over the list are beside the title, on the filters and under the list.
  - **Deployments:** one list, with **Deploying**, **Live** and **Failed** to narrow it.
  - **Alerts:** **Open** and **Resolved** are two tabs of one list; **Resolved** is what ended in the last 7 days (it was called **Ended**). **Notifications** goes to who hears about them.
  - **Activity:** grouped by day. Search it, choose a person or a system, or choose a date; **Inspect** opens what a line is about.
  - **Addresses:** the ones that need you come first, each with what is wrong and its fix right under it. Find one by its name or its app.
  - **Backups:** find an app or a database, or show only databases or file storage.

### Fixes

- The **+** beside **Pinned apps** in the sidebar is back: press it to choose which apps are pinned. The new design had hidden it behind a pin icon (#2141).
- **Backups**: the reason a backup is late is no longer cut off at the edge when an app is opened, and the page no longer says every backup finished on a night when one failed.

## [2.11.1] - 2026-12-23

A fix for the **Addresses** page. Update with the **Update** button; helpers update themselves.

### Fixes

- **Addresses** opens again when one of your domains has no DNS record, or its name could not be looked up for a moment. The whole page showed "Something went wrong on this page" instead of saying which domain to fix (#2137).

## [2.11.0] - 2026-12-23

Settings in the new design. Update with the **Update** button; helpers update themselves.

### Changes

- **Settings in the new design** (#2046, step 6 of the v10 redesign): the Settings of an app and its parts, a server, the control server and the workspace. Every setting is still there, at the same address.
  - One group is shown at a time. The groups are in the menu beside the page, with an app's parts under them and **Danger zone** last. On a phone, press the group's name to open the menu.
  - **Search all settings** looks through every group at once, an app's parts too, and **Open** goes to the group a setting is in. **Changed only** shows what differs from its default.
  - What a setting does is written under its name. **Next deployment** or **Restarts part** says when a change takes effect.
  - An app's name and description are edited together under **General**, with **Save changes**.
  - A card beside the group links to what the settings belong to: the server, the address, the live deployment and the backups of an app, or the load of a server.
  - **Its parts** is now called **Manage parts**.

## [2.10.0] - 2026-12-23

The server pages in the new design. Update with the **Update** button; helpers update themselves.

### Changes

- **Servers in the new design** (#2046, step 5 of the v10 redesign): **Servers**, one server, the control server and **Add a server**. Everything they did is still there.
  - **Servers** shows a card for each server with its CPU, memory and disk, and **Apps by server** shows which app runs where.
  - A server's **Overview** starts with what needs you, then **Memory allocation**: what each app, Stackstead, the system and the free room take of its memory now. **Capacity planner** says how many copies of a size would still fit; it is an estimate and reserves nothing. **Apps on this server** links to each app's logs. The charts, what fills the disk and the server's facts are at the foot, under **Resource history, storage and what it is**.
  - When a server's disk is 80% full or more, its page says so at the top, with **Review clean-up**.
  - **Logs** of a helper and of the control server show the newest line first, and a line opens **Log context**, the lines around it.
  - **Terminal** uses the whole width, with its quick commands below.
  - **Add a server** shows where you are, what you need first and what the command does.
  - The control server's page shows the servers it looks after beside what it is.

## [2.9.0] - 2026-12-23

The rest of an app's pages in the new design, from **Deployments** to **Addresses**. Update with the **Update** button; helpers update themselves.

### Changes

- **An app's pages in the new design** (#2046, step 4b of the v10 redesign): **Deployments**, one deployment, **Metrics**, **Logs**, **Terminal**, **Files**, **Variables** and **Addresses**. Everything they did is still there.
  - **Deployments** starts with what is live, its branch and its server, then **Release history** with counts for each filter.
  - **Metrics** and **Logs** are one page in two orders. Deploys and stops are marks on the chart and entries in **Timeline**; choose one to read the logs around that moment. **Resource use by part** shows each part's CPU, memory and restarts today.
  - **Logs** shows the newest line first. **Save search** keeps a search in your browser, and a line opens **Log context**: the lines around it, with a link to copy.
  - **Terminal** and **Files** use the whole width, with the parts or folders in a row above.
  - **Variables** can show **All**, **Secrets** or **Pending**, and a dot marks each secret.
  - **Addresses** has a switch between **Public addresses** and **Private network**.
- **One Mail card on Variables** (#2104): sending email through the workspace's mail is said once, with a switch for each part, instead of the same card again for every part.

## [2.8.0] - 2026-12-22

The new app Overview. Update with the **Update** button; helpers update themselves.

### Changes

- **A new app Overview** (#2046, step 4a of the v10 redesign). Under the app's name and state, anything that needs you shows as a warning with its fix. **Architecture** draws the app's parts and the links between them as **Orbit**, **Map** or **List**, and remembers your choice in your browser. Orbit's moving dots show links, never traffic; an app with more than ten parts opens on List, and with reduced motion Orbit starts still. Choosing a part shows its CPU, memory, stops in the last 24 hours, copies and last hour beside the drawing, and **Details** opens everything the part panel held, Look inside and the MariaDB, MySQL, Redis and ClickHouse differences included. **Performance** shows requests, response time, error rate, uptime and memory over 1 hour to 30 days, and **What happened** lists the app's deploys and events. Setup, variables, addresses and backups are quick links, and **Copies and previews** folds below them.
- **The main menu stays out of the way** (#2122). On an app's, a server's or the control server's page it no longer opens over the page's own menu when the mouse is on either of them. Pointing at one of its icons shows the icon's name; the menu button in the top bar opens it.
- **A new Environments page** for an app: every copy in one table with its state, branch, live commit, address and server, and the previews from pull requests with their rules, **Allow this commit** and **Decline**, as before.

## [2.7.0] - 2026-12-22

The new Overview. Update with the **Update** button; helpers update themselves.

### Changes

- **A new Overview** (#2046, step 3 of the v10 redesign). Home is now Overview: your totals (apps, servers, deployments in the last 24 hours, the last backup), Performance with requests, response time and error rate over 1 hour, 24 hours or 7 days against the period before, and uptime over 30 days, what needs attention, your apps as a list, cards or a map by server, recent activity and each server's CPU, memory, disk and room. Everything Home showed is still there: each problem keeps its fix and **Ask why**, and when more than five need you, **Show all** lists the rest.
- **A new first run** for a workspace with nothing in it yet: a welcome with how far along you are, and three steps that tick themselves as your first server joins, your first app is added and it deploys.

## [2.6.0] - 2026-12-22

The new menu and top bar. Update with the **Update** button; helpers update themselves.

### Changes

- **A new menu and top bar** (#2046, step 2 of the v10 redesign). The menu is dark and lists Overview (Home before), Apps, Deployments, Servers, Addresses, Backups, Alerts and Activity, with your pinned apps, the control server and Settings below. The workspace switcher, **Search anything** (Ctrl K) and **Ask AI** (Ctrl J) are in the top bar. Nothing was removed.
- **An app, a server and the control server have their own menu** beside the page, with a switcher that keeps you on the same section. It takes the place of the tabs on a wide screen; on a phone both are there.
- **Pinned apps**: choose which apps stay in the menu with the pin button. The choice is kept in your browser.

### Fixes

- **A crashing database can be given more memory from its alert** (#1992, by Ashish Dhillon). **Apply and restart** used an app's action, which a database refuses, so nothing changed. It now uses the database's own, which restarts it once and keeps its data. Only owners and admins may do this; everyone else sees **Open it**.

## [2.5.0] - 2026-12-22

### Changes

- **The dashboard takes v10's colours and pieces** (#2046, step 1 of the v10 redesign). The page is a soft grey and panels, fields and menus sit white on it, light and dark. The accent is violet: primary buttons, switches and the chosen choice of a switch use it, and a menu lights up the line under the pointer. Panels have slightly rounder corners, tags are pill-shaped, and page and section headings are a little larger. Nothing moved and nothing was removed: every page keeps its layout until its own step of the redesign.
- **State words read clearly on white**: words such as Failing or Disk filling now use the darker shade of their colour, so they stay readable against the new brighter reds, ambers and greens.
- **Count badges read clearly**: the white numbers on red and amber badges sit on the darker shade.

## [2.4.3] - 2026-12-22

One address can be split between two parts from the dashboard. Update with the **Update** button; helpers update themselves.

### Fixes

- **Only this path is on the app's Addresses page** (#2093). 2.4.1 let two parts of an app share an address by path, and the guide and the messages pointed to **Only this path**, but no page showed it. It is now under **More options** when you add an address, with a password, www, http to https, and Cloudflare's proxy. Typing the path with the address, such as `count.example.com/ingest`, works too; before, the path was dropped without a word.
- **An address for a path says so** (#2093): its row shows the path and the part it reaches, **Open** and **Copy** include it, and **Make main**, which is not possible for one, is no longer offered. It takes the certificate the address already has at once, instead of saying it is being issued.

## [2.4.2] - 2026-12-22

Apps with a ClickHouse Stackstead runs, such as Countlytics, now deploy. Update with the **Update** button; helpers update themselves.

### Fixes

- **An app linked to a new ClickHouse signs in on its first deploy** (#2086). 2.4.0 gave each part its own ClickHouse user in its variables, but neither the deploy nor the check that runs every minute ever made that user, so the app stopped with "Authentication failed" and the deploy was undone. The user is now made before the part starts, as for MariaDB. If your deploy failed this way, update and deploy the app again.
- **The address goes to `web`** (#2085). When several parts of a new app had a port, Add an app gave the address, or your own domain, to the first by name (`jobs` before `web`). It now goes to the part named `web`, and **It opens** lets you pick another.
- **An app with a ClickHouse is not moved to another server** (#2086). A move does not copy ClickHouse yet, so its data would have stayed behind. The move is now refused and says why, as for MariaDB and MySQL.
- **Parts can share a ClickHouse database from its Settings** (#2086), as the page already offered.

## [2.4.1] - 2026-12-22

One address can now be shared by two parts of an app, each with its own path. Update with the **Update** button; helpers update themselves.

### Fixes

- **One address on two parts of an app** (#2062). **Only this path** suggested that `/api` could go to one part and the rest of the address to another, but adding the address to the second part was refused: *already on one of your apps*. Now the same address can be on several parts of one app when their paths differ, as Dokploy and Coolify allow: for example `count.example.com` on `web` and `count.example.com` with only `/ingest` on `jobs`. The longest path wins, and they share one certificate and one DNS record. The same path twice, or the address on another app, is still refused, and the message says what to do. Over plain HTTP, an address that sends visitors to HTTPS now does so only for its own path.

## [2.4.0] - 2026-12-21

Stackstead now runs ClickHouse for you, as it runs PostgreSQL and MariaDB, for analytics apps such as Countlytics, Plausible and Umami. Update with the **Update** button; helpers update themselves.

### Added

- **ClickHouse databases Stackstead runs** (#715, decision 0015). Add one from **Add a part**, then **Database**, with version 26.8 or 26.3, or let Add an app make one from a `clickhouse/clickhouse-server` image in a Compose file. It is set up for a small server: 1 GB of memory at least, at most 80% of it used so a heavy query fails instead of the part being killed, its own logs kept 7 days, and no `default` user. Each linked part gets its own user and database through `CLICKHOUSE_URL`, `CLICKHOUSE_USER`, `CLICKHOUSE_PASSWORD`, `CLICKHOUSE_DATABASE` and `CLICKHOUSE_DATABASE_URL`; parts that named the same database share it. Terminal opens `clickhouse-client`, and a statement that deletes data asks first.
- **Backups and restore tests for it.** It is backed up with ClickHouse's own `BACKUP`, with each table's rows counted from the backup; a restore loads it into a fresh copy, makes the apps' users again, and checks every table is there with the same rows.
- Not yet for ClickHouse: version updates, **Numbers**, **Look inside**, connecting from your computer, and moving the data of a ClickHouse that runs as an app. A new one starts empty: to keep an existing ClickHouse's data, keep it **As an app**, which is backed up safely since 2.3.1.

### Fixes

- **Add an app no longer asks for files a database Stackstead runs never uses** (#2074). A pasted Compose file whose database mounted its own settings files (Plausible's ClickHouse mounts three) asked for each before it could deploy, though the managed database sets itself up. They are asked for only when the part runs as a plain app.

## [2.3.1] - 2026-12-21

ClickHouse run as an app, as analytics apps such as Countlytics use it, is now backed up safely. Update with the **Update** button; helpers update themselves.

### Fixes

- **ClickHouse run as an app is backed up safely** (#2061). ClickHouse merges its data files in the background, so a copy of them taken while it ran could hold half-merged parts and not restore, with no warning; analytics apps such as Countlytics, Plausible and Umami keep all their visits there. Before its files are copied, Stackstead now has ClickHouse make its own backup with its `BACKUP` command, in the part's container, into `backups/stackstead-dump.zip` in the data folder, so every restore point holds a whole copy that `RESTORE ALL FROM File('stackstead-dump.zip')` loads. The password never leaves the container. Helpers update themselves; a helper older than 2.3.1 copies the files as before, with the copied-while-running note.

## [2.3.0] - 2026-12-21

Servers stop filling their disks with old images, restore tests' copies and a build cache nothing uses. Update with the **Update** button; helpers update themselves, and the space is freed at their next clean-up.

### Fixes

- **Old images no longer fill servers** (#2056). Each part kept the images of its last 5 deploys, and every failed deploy's image for a day, so an app with five parts redeployed often held 35 images of 4 GB: 103 GB on one server. A server now keeps each part's live image and, for an image built from Git, the one before it, so rolling back one step stays instant; a failed deploy's image goes once a later deploy succeeds. Rolling back to an older registry image downloads it again. Space is freed at the next clean-up after you update.
- **Restore tests no longer leave copies on the disk** (#2055). When a restore ended, its copy's volume was removed only if the server answered within 20 seconds; otherwise it stayed for good (10 GB on one server). The volume is now kept on a list and removed as soon as the server can, tried again every 15 minutes.
- **Turning builds off removes the build cache, and Clear the build cache says what happens** (#2057). A server with builds turned off kept its cache forever, and Clear refused while saying "Build cache cleared." Turning builds off now removes the cache, Clear works with builds off, the page says the clear has started and Activity says what it freed, and the disk card measures again at once.

## [2.2.0] - 2026-12-21

A server's room for new apps now comes from what the server really uses, and nothing is set aside per app any more: servers that showed no room have room again, and Add an app warns instead of refusing. Update with the **Update** button.

### Changed

- **A server's room for new apps is measured, not set aside** (#2050). Stackstead used to set memory aside for every app at its busiest moment of the week plus a quarter, and add those up as if every app were at its busiest at once: a server whose apps used 5.4 GB showed none of its 11.4 GB as room. Room is now what the server itself really used at its most in the last 7 days (builds left out), less what is kept free for the system and builds, as Coolify, Dokploy, CapRover and Dokku do it: nothing is set aside. Each app's memory limit stays its ceiling, so one app can never take the whole server.
- **Add an app warns, it doesn't refuse.** When an app's limits are more than a server's room, the server card says **Tight**, and you can still choose it. Moving an app says the same. A part whose limit is more than the server can give is still refused.
- **Less on screen.** The server page shows each app's memory as **used / limit**; "counted", the first-day notes and the long lines under the list are gone, and so are **Set aside on the server** and **Keep its full size** in a part's settings. The Servers list shows **Memory in use**.

## [2.1.2] - 2026-12-20

A deploy no longer makes a server look full, and the server page says which apps are still in their first day. Update with the **Update** button.

### Fixes

- **A deploy no longer makes a server look full** (#2045). A deploy runs an app's new container beside the old one for a moment, and 2.1.1 counted both in that hour, so the server's busiest hour of the week could be an hour of deploys: on one server, 12 extra containers made it look 1.6 GB busier than it ever was. An app now counts once in each hour, as its own figure always did.
- **The server page says when apps are in their first day.** A new app counts an estimate in full until it has run a day, then what it really uses, together with the other apps; until then a server can show little room while using much less. The page now names those apps, and a new app's own page says why it counts what it does from its first hour.

## [2.1.1] - 2026-12-20

A server's room for new apps comes from its own busiest moment, so a server with plenty free no longer shows none; the server page shows each app's CPU; and the server terminal's cursor and last line sit where they should. Update with the **Update** button.

### Fixes

- **A server no longer runs out of room while it has plenty** (#2039). Since 2.1.0 each app counts its own busiest hour of the week, and a server added those up as if every app were at its busiest at the same moment, so a server using 6.3 GB of 11.4 could show no room at all. A server now counts its own busiest moment: the most its apps used together in any one hour of the week, or what they use now if that is more, plus 15 %. Apps still learning, kept at full size, scheduled ones and restores' copies count on top. Nothing to do: the room shows on the server page and in Add an app as soon as you update.
- **The server terminal's last line and cursor are where they should be** (#2031). The terminal measured its letters before its font had loaded, so the cursor could sit inside the prompt where nothing can be typed, and it counted its own padding as room, so long output lost its last line below the box.

### Changed

- **The server page shows each app's CPU** (#2040), as a share of the whole server, beside its memory; when the server's CPU is high, the busiest apps come first. Under the list, the page says when the apps' own figures add up to more than the server counts. A part with no memory limit now says "no limit on 1 part", where its app read as counted above its limit.
- **Add an app uses the server page's words**: each server's **room for new apps**, and what the app "needs about 384 MB of room", where it said "free" and "set aside".

## [2.1.0] - 2026-12-20

Servers fit more apps: a new app starts at what your own apps of its kind really use, a busy app counts at once, and a part that needs its whole memory now and then can keep it. The server page now says what each memory number means. Update with the **Update** button.

### Changed

- **Room for new apps follows what your apps really use, better** (#2034). Stackstead already counts each part's busiest moment of the week, not its memory limit, when it decides whether an app fits. Three things now make that count closer to what really runs:
  - **A new part starts at what your own parts of its kind use.** A new StacksteadPress site's `web`, `worker`, `mariadb` and `redis` count what your other StacksteadPress sites' parts of the same name use, from the first minute, instead of half their limits for a whole day. Add an app shows it: "what your own parts of this kind use at their busiest".
  - **A part that gets busy counts at once.** When a part uses more than it is counted for, it counts what it uses now, plus a quarter, without waiting for the hourly update, so a new app is never placed on top of it. It counts less again only from the week's peak.
  - **Keep its full size**, a switch in a part's **Parts & resources** settings, counts its whole limit whatever it uses most days: for a part that rarely needs much but then needs it all, such as a video worker. It applies at once, with no deploy.
- **The server page says what each number is.** "Free to set aside" reads **room for new apps**; each app shows what it uses, what it is counted for, and its limit, where "2.0 GB of 6.1 GB set aside" read as if the whole limit were held. On Home, each server's "free" reads **room left**.

## [2.0.11] - 2026-12-19

Servers no longer run out of room for new apps, variables that refer to other references get their final value, and backups wait for a busy server instead of skipping the day. Update with the **Update** button; helpers update themselves.

### Fixes

- **Servers no longer run out of room for new apps** (#2026). Every backup restore test ran its copies on a network of its own, and Stackstead never removed that network. Each one took one of Docker's limited address ranges, so after a few weeks a server could start no new app ("all predefined address pools have been fully subnetted"). The helper now removes networks nothing uses within a few minutes, so a server that had run out recovers by itself after you update; if it still says so, `sudo docker network prune` on the server frees them at once, and that message now says this. Helpers update themselves.
- **A variable that refers to another variable that is itself a reference now gets the final value** (#2016). `APP_URL=${SITE_URL}` with `SITE_URL=${PUBLIC_URL}` used to deploy the text `${PUBLIC_URL}`, which broke sign-in and start-up on apps added from a Compose file. Two variables that refer to each other are named and hold the deploy, and a required value left empty along such a chain holds it too, instead of starting the app with the text. Adding an app from a Compose file no longer saves `X: ${X:-}` as an empty value of the part's own, which hid a value you later set for every part.
- **Backups queued behind a long job now wait for it** (#2009). A server runs one backup job at a time, and backups queued behind a long one, such as the weekly clean-up of a storage, were skipped after 2 hours and not tried again until the next day. They now wait while that job runs, up to 12 hours.

## [2.0.10] - 2026-12-19

Nothing changes in Stackstead itself: this release makes Stackstead's own checks faster, so fixes reach you sooner. There is no need to update until the next release, though updating does no harm.

### Changed

- Stackstead's check that every dashboard page still matches its design now runs on several machines at once, and on an ordinary fix only for the pages that fix can change. Every release is still checked page by page in full (#1818).

## [2.0.9] - 2026-12-19

A WordPress site's worker now shares the site's database. Sites added before keep a worker that reads an empty database until you choose **Use web's database** for it, once. Update with the **Update** button.

### Fixes

- **A WordPress worker no longer runs against an empty database** (#2010). When an app was added with a MariaDB or MySQL that Stackstead runs, each linked part got a database of its own, even when the Compose file gave two parts the same one. StacksteadPress's `worker` then read an empty database: every scheduled run failed, scheduled posts were not published, and plugins' background jobs did not run. Now parts whose variables name the same database share it, each still signing in as its own user. **For an app added before**: on the database's **Settings** tab, under **Who reaches it**, choose **Use web's database** on the worker's line, then deploy the worker. Its own database is left as it is. Each linked part's line now also says which database it uses.

## [2.0.8] - 2026-12-19

When a server's Docker stops, Stackstead now says so instead of losing sight of the server. Build on GitHub skips rebuilding parts that did not change. Add an app's variables read more clearly: a filled one shows Given, an optional one says what empty does, and a Meilisearch or Typesense the app runs itself gets its key made. Several smaller fixes, and releases publish about 25 minutes sooner. Update with the **Update** button; helpers update themselves. Apps that build on GitHub get the faster workflow with **Open the pull request again**.

### Fixes

- Add an app: a **Needed** variable's tag turns into a green **Given** once it has a value, and back to **Needed** if it is cleared. An optional one says what leaving it empty does: an override of the database address Stackstead sets ("Empty is fine: Stackstead sets DATABASE_URL…"), a name only tests read, or nothing the Compose file needs. When the app runs Meilisearch, Typesense or MinIO itself, its master key or root password is made like the app's own secrets. A key Meilisearch makes from its master key, `MEILI_API_KEY`, is still left to you (#1991).
- Add an app from an image built for one processor only (say arm64) shows a server of another processor as not fitting, with the reason, instead of letting you choose it and then refusing (#1955).
- **When a server's Docker stops, Stackstead now says so** (#1961). Before, the helper went quiet with it: the server read as Offline, "Not reporting" told you to check the helper, and its disk and memory, which often explain why, stopped coming in. Now the helper keeps reporting, and after 2 minutes a **Docker not answering** alert gives Docker's own words and how to start it again. A Docker that hangs without answering still makes the helper stop saying it is there. Helpers update themselves.
- A database command that is cancelled or runs out of time, such as a backup's `pg_dump` or a query's `psql`, is now stopped inside the database container too. Before, Stackstead stopped waiting, but the command ran on, holding locks and a connection until it ended by itself (#1957).
- A grouped backup alert whose parts were turned off, removed, or have not run for a week now ends quietly, instead of emailing "Backups working again" when nothing backed up. Asked about one part, the assistant now also sees the grouped backup alert that holds it (#1958).
- After a base backup, the change Stackstead writes so that going back to any second opens is now made in the second after the backup ends. A database image that copies its changes with whole-second times (Alpine's) could otherwise read that change as made before the backup, and keep the window shut until the next night (#1959).
- An image whose config names no processor is no longer refused as "built for  only". On Add an app, an image with no build for the server's processor says so in the port step, instead of "its port could not be read". Checking whether a part was ever deployed from GitHub reads only its own environment's deploys, so it stays quick (#1960).
- Build on GitHub no longer rebuilds a part nothing of which changed (#1975). On a push, a part whose own folder and Dockerfile are untouched since the previous push reuses that push's image under the new commit, and still deploys together with the rest. A part built from the whole repository (`context: .`), or any push that changes the workflow, builds as before. A reused image keeps the previous commit in its `STACKSTEAD_COMMIT` build argument, since its code is the same. An app that already builds on GitHub gets this with **Open the pull request again**.
- Add an app points out a Dockerfile that copies everything before it installs packages (`COPY . .` then `npm ci`, `pip install` and the like). Every code change then reinstalls all its packages. It says how to keep installs between builds; nothing is changed for you (#1975).
- Pending changes: a part that ran an image picked from a registry when its app moved to Build on GitHub now has its switch to GitHub's image locked too, as a part built on the server already had, until GitHub's image runs (#1968).
- Releases are published about 25 minutes sooner. The release no longer waits for the tests to run again on the merge commit when its files are the same as the Release PR's, which already passed (#1996).

## [2.0.7] - 2026-12-19

A Redis that Stackstead runs can no longer grow until it is killed and then be killed again at every start: with no memory limit of its own it gets one under its part's, and a Redis made from a Compose file keeps the file's own memory and saving settings. Update with the **Update** button; an existing Redis gets its limit at its next deploy.

### Fixes

- **A Redis Stackstead runs no longer grows until it is killed** (#1987). With no memory limit of its own, it now gets one 64 MB under its part's memory limit at each deploy. Before, it grew until the part's limit killed it, and with its saved data it was killed again at every start, in a loop (seen on a WordPress site with a big cache). A Redis made from a Compose file also keeps the file's own `--maxmemory`, `--maxmemory-policy` and saving (`--save ""`, `--appendonly`), which were dropped before, so StacksteadPress's cache Redis now evicts old entries instead of filling up. An existing Redis gets the limit at its next deploy. To make it evict like a cache, choose **allkeys-lru** under **When memory is full** in its Settings.

## [2.0.6] - 2026-12-19

An emergency fix: an app with more than one public part (an `api` and a `web`, say) can now give each its own domain, and every address says which part it reaches. Before, a new domain always went to the first part by name. Update with the **Update** button.

### Fixes

- **Addresses: a domain goes to the part you choose.** An app with more than one public part (say `api` and `web`) put every new domain on the first part by name, so `example.com` reached the API instead of the website, and nothing showed it. **Add a domain** now has a part picker, which starts on `web` when there is one, and each address says which part it reaches. To move a domain added to the wrong part, make another of that part's addresses the main one, remove the domain, then add it again for the right part (#1983).

## [2.0.5] - 2026-12-19

Build on GitHub builds faster: the cache works on any deploy branch, and a public repository's arm64 images build on GitHub's own ARM machines. Add an app makes the app's own secrets, such as ENCRYPTION_KEY or the owner's password. A release step killed for memory says so and how to fix it. People who see only some apps see only those in Activity and alert emails. The Backups page sizes and the .env view on Every part read more clearly. Update with the **Update** button; helpers update themselves.

### Fixes

- Build on GitHub builds faster (#1975). The build cache now works whichever branch the app deploys from, not only the repository's default one. A public repository's images for an arm64 server build on GitHub's own ARM machines instead of being emulated, which is several times faster. Parts built from the same Dockerfile, folder and stage share one cache. An app that already builds on GitHub gets the new workflow when you choose **Open the pull request again** in its Settings, Code & build.
- A release step killed for using all of its memory now says so, with the part's memory limit and how to raise it, instead of only "exited with code 137". A failed release step no longer says "Nothing was changed": what it ran before it stopped, such as a database migration, is not undone, and the message now says so (#1976).
- Add an app from a repository now makes the app's own secrets, as the guides said it would: any empty `…SECRET`, `ENCRYPTION_KEY` or `SIGNING_KEY`, and the owner's or admin's password the app creates itself (`OWNER_PASSWORD`, `ADMIN_PASSWORD`), even when the Compose file marks them required. A made password says to read it under the app's Variables so you can sign in. Keys and passwords another service gives you, such as Stripe, OpenAI, AWS, a client secret or a database's password, are still asked for (#1973).
- A member who sees only some apps now sees only those apps in Activity and is emailed only about those apps. Entries and alerts about other apps, and grouped backup alerts that name apps they cannot see, are left out. Owners and admins see everything, as before.
- The Backups page's sizes leave out a part an app no longer backs up, instead of counting its last backup for ever, and read quickly however many backups have run. Backup alerts name the app beside the part only when the part's name doesn't already start with the app's short name, so "shop-front-web" in Shop Front is no longer called "shop-front-web in Shop Front" (#1967).
- Variables: the .env file view on **Every part** now names the variables that go to only some parts, which are in each of those parts' own file, and an empty file says why instead of showing a blank box (#1982).

## [2.0.4] - 2026-12-18

Add an app says what your backup policy really does, and gives plain reasons for registry errors that waiting will not fix. An app built on GitHub whose first deploy failed now says so, and how to try again. App names in server lanes show only when they fit, Logs count every line, and the Backups page reads better on a phone. Update with the **Update** button; helpers update themselves.

### Fixes

- An app built on GitHub whose first run built a part but failed to deploy it no longer says "GitHub has not built it yet". The deploy card now says GitHub built it and its first deploy failed, and says how to try again: **Try this deploy again** on the failed deploy when nothing needs changing, or run the workflow on GitHub (or push) when you changed the part's settings, since a retry uses the settings of the attempt that failed (#1915).
- Add an app from an image whose data folder has a long name (60 letters or more) no longer fails with "Volume names use lowercase letters…". The volume name is shortened to fit (#1926).
- Add an app from an image no longer says "try again in a few minutes" for a registry error that waiting will not fix: a mistyped registry address, a certificate Stackstead does not trust, or a request the registry refuses. Each now says what is wrong. Docker Hub's login request also reminds you to check the image name, because Docker Hub asks for a login for an image that does not exist. When Docker Hub limits reads, the refusal still says a saved login lifts the limit (#1927).
- Add an app no longer promises "Its data is backed up every night" whatever the workspace has. The line now says what the workspace's default backup policy will really do, for example "every night at 03:00 your time, by the Daily policy". It says "Not backed up" when there is no default policy, and "Not backed up yet" when the policy has no storage that passed its test. Compose and repository apps now count the folders their parts keep, not only their databases (#1932).
- Logs: when a stopped copy kept the same line twice and the search found only one of them, the part's count on the rail now includes the second. (#1909).
- Server lanes on Home show an app's name inside its block only when the whole name fits. A name is no longer cut off ("telema" clipped) or left out of a block with room for it. Each app under the lane now has a small swatch in its block's colour, so you can tell which block is which without hovering (#1954).
- The Backups page reads better on a phone. When the going-back-to-any-second line wraps, its dot sits on the first line. The storage figure is called "In storage" on a phone, with the storage's name under its size, so the four figures line up two by two. **Back up now** and **Restore** get their own row under the app's name. In a part's list of backups, storage names and sizes no longer break in the middle (#1948).

## [2.0.3] - 2026-12-17

The assistant can now see Stackstead's own version and the update that is ready, and backup runs and alerts across all your servers, naming only the apps you can see. The Backups page shows the real size of each app's backups and a part's latest restore test with its reason, and backup alerts name the app beside the part. Renaming a server or a part keeps you on its page, a new database's spool folder is kept safer through its first deploy, and Discard no longer switches a part off Build on GitHub. Update with the **Update** button; helpers update themselves.

### Fixes

- A database's folder for its unsent changes now survives a new app's first deploy in more cases (#1942). A server check that started just before the deploy switched no longer removes the folder or stops the database, the hold lasts through a slow release step (up to its 30 minute limit) instead of ending after 30 minutes from the start, and the disk guard no longer drops the changes of a database whose first deploy is still under way (unless the disk is 97% full). A hold never outlasts its deploy by more than the release step's limit.
- When Stackstead restarts a database so it can reach its folder for unsent changes, no "copying is failing" alert opens while the restart is under way, or when the folder was only made again without a restart. The restart is also remembered if the helper itself restarts, and said to the control server for half an hour instead of with every report (#1942).
- The Backups page, a part's backup history, a database's "going back to any second" notes, restore tests and alerts show only apps the reader can see: a person limited to some apps reads "another app's" in place of any other app's name.
- The Backups page now shows the size of what a backup holds, not only what last night added. The sizes come from the server, from the newest backup of each part, so many hourly backups no longer hide a nightly one. Size reads for example "412 MB" with "3 MB new" under it, and "Their data" adds up the apps' data instead of last night's additions, so neither reads "1 MB" beside a storage holding gigabytes. Sizes under 1 MB read in KB, and the run list's Added column no longer reads "0.0 GB" (#1947). Parts backed up before this update are counted as "not measured yet" until their next backup.
- A part's backups panel now starts with that part's own newest restore test: when it ran, that it failed (or was skipped), the reason, and when the next test runs. The failed restore test alert now says so in its steps (#1943).
- Backup, restore test and database-changes alerts now name the app beside the part, for example "Restore test failed: redis in ingenuary", in the card, the email and Ask why, so two apps' redis parts no longer look the same (#1940).
- The assistant can now tell you which version of Stackstead you run, whether a newer one is ready, and which version each helper runs. Instance admins also get the ready version with its date, when Stackstead last looked, and the release's notes, so "Should I update Stackstead now?" and "What changes?" get a real answer, and it names the control server's own page for updating instead of guessing a Settings page. The suggested questions on that page no longer read "How is Stackstead update doing?" (#1903).
- The assistant can now see backups across all your servers in one go. A new tool lists recent backup runs with their reasons, groups the parts that failed or were skipped by shared reason, and shows what is running or waiting on each server; the alerts it reads now carry their id, their server and every part a grouped backup alert holds. "Ask why" on a grouped card now reads the whole group, not one part. What it reads names only apps the reader can see (#1952).
- Renaming a server from its Settings no longer ends on "Server not found": the page moves to the new name and stays on the same section, and Back does not return to the old address. Renaming a part moves the page to its new name too, instead of dropping back to the app (#1920).
- "Its data can still come from Dokploy" no longer shows on every new app with a database. It shows only in a workspace that has a Dokploy connected or moved from, since a new app from GitHub has nothing to bring (#1908).
- Adding an app from a Compose file: a service whose name had to change (`plausible_events_db` became `plausible-events-db`) still answers to its old name inside the app, so an address in the file that still says the old name keeps working. A database Stackstead makes for it answers to the old name too. An extra network name may now hold underscores (#1919).
- Pending changes: Discard on an image change no longer puts a part back on building on the server while its app builds on GitHub. That change is the switch to GitHub's image, so it stays until you change where the app builds (#1956).

## [2.0.2] - 2026-12-17

A stuck backup can no longer hold a server's backup slot and cost a night's backups, and a skipped backup now says what held it; when going back to any second has not opened, Backups says why. When many parts on one server fail or skip backups for the same reason you get one alert and one email, not one per part. A server whose helper pauses for a minute shows **Reconnecting…**, not a red **Offline**, and the alert still waits 5 minutes. Build on GitHub works for an app that already runs, and images are read for the server's own processor (arm64). Update with the **Update** button; helpers update themselves.

### Fixes

- A backup, a base backup or a clean-up that gets stuck can no longer keep a server's one backup slot for hours and cost a whole night's backups (#1950). Each now has a time limit that grows with the size of what it copies and is never under an hour. When it runs out, the job fails with a plain reason that names its limit, the helper is told to stop it, and the next run starts. A job whose helper reconnected while it ran is failed straight away, instead of waiting out its limit while the server showed online. Helpers update themselves.
- A backup skipped because the server was busy now says what held it, for example "Skipped: ingenuary's database base backup had been running on biokpo since 03:00 UTC, so this backup could not start" (#1950). A base backup that keeps failing is now tried again after 1, 2, 4 and then 8 hours, so it no longer holds the server most of the day.
- A database's base backup that cannot end because PostgreSQL cannot copy its changes into the spool folder is now stopped within minutes, with that reason, instead of waiting for ever (#1949, #1950). After a base backup, the database now starts a new file of changes, so a quiet database sends one and going back to any second opens without waiting for its next write.
- When going back to any second has not opened, the Backups page and the database's Going back block now say why, in a warning tone when it is a problem: a base backup that failed or was skipped, one still running past its time limit or still waiting after 2 hours, none queued a few hours after a good nightly backup, or nothing sent after it. They no longer repeat "starts after tonight's backup" night after night (#1949).
- When many parts on one server have failed or skipped backups for the same reason, for example a night when the server was busy or offline, you now get one alert and one email for the server and the reason, naming the apps ("biokpo skipped backups for 5 apps (20 parts)"), not one per part. Home, Alerts and the bell show one card, and it shows on the server's page and on the page of each app it holds. People who can see only some apps see only those apps in it on the dashboard and in the assistant. The group alert can only be quieted, not turned off as a rule. It ends when its parts back up, and while any one of them still fails it stays open naming the parts still failing. A part that fails for its own reason keeps its own alert, and a part whose backup alerts you turned off is left out of the group (#1951).
- "Backups late" no longer alerts on its own for a part whose failing backup an open alert, its own or its server's, already says. Backup failing, late and grouped alerts are said again at most once a day, with no extra reminder an hour after they open; outage alerts are unchanged (#1951).
- When you update, backup alerts that were already open for several parts of one server for one reason gather into one alert without sending any email (#1951).
- An app that already runs and is then switched to Build on GitHub no longer gets "…/web: is not an image name" from a dashboard deploy before GitHub's first run. It says the first deploy comes from GitHub, as a new app does (#1913).
- Add an app from an image no longer reads every image as linux/amd64. It reads the image for the processor of the server you chose, or for whatever the image offers when no server is chosen yet, so an image built only for arm64 can be added to an arm64 server. An image, plain or multi-platform, with no build for the server's processor is refused when the app is made, and the message says which processors it has. Adding a service to a running app reads the image's port for that app's server (#1924).
- A server whose helper pauses its reports for a minute no longer shows a red **Offline**. The helper now tells the control server it is there every 10 seconds on its own, so a slow look at Docker or a busy step cannot make it look silent, and its reports and job output (not only its pings and samples) count as hearing from it. If its Docker stops answering for 2 minutes, or the helper stops making progress, it stops saying it is there, so a stuck helper does not look healthy. A big server's report no longer waits on every container's usage: what could not be read in time is left unknown, not zero. A silence of up to 3 minutes shows an amber **Reconnecting…** ("Not reporting for a moment"); the red **Offline** comes after that. The **Not reporting** alert still waits 5 minutes, so a blip sends nothing (#1953). Helpers update themselves.
- On a server's page, "since" and "last reported" now agree to the minute, and times are shown in your own time zone. While the helper is not reporting, Docker, the proxy and the firewall are greyed and say "as of" the time they were last reported, not green as if just checked (#1953).
- The sidebar dot for a server follows the server page: what the page has just read is shown in the sidebar too, so it no longer stays red after the page says Healthy (#1953).

## [2.0.1] - 2026-12-12

A new app's database no longer has to be restarted a few minutes after its first deploy, which cut off its first requests; Home's alert cards open the right page again; and a database part added to an app that already runs is started on its first deploy. Update with the **Update** button; helpers update themselves.

### Fixes

- While an app's first deploy is still running, its new database (or a database part added to an existing app) no longer loses its spool folder, where it keeps its changes until they are sent. So it no longer has to be restarted a few minutes after it starts, which cut off the first requests (#1939, #1750). If a restart for that folder is still needed, Activity now says so ("Restarted database so it can reach its spool folder", with the part's name), and the "Changes piling up" alert no longer opens for a problem that restart has just cleared; one still there 5 minutes after it does open. Helpers update themselves.
- On Home, an alert's **Open it** goes to the right page again, not to "Nothing lives at this address" (#1941).
- A new part added to an app that already runs now starts its new database on its first deploy from GitHub, and Retry does the same. If that database cannot start, only the deploy group (or part on its own) that holds a new part linked to that database waits for it instead of starting without it. Every other group or part deploys as before, even when it is linked to the same database, and Retry starts exactly the databases that deploy waited for (#1878).

## [2.0.0] - 2026-12-12

Add an app can start an app from an image or a pasted Compose file, so a workspace without GitHub can run apps too. Nothing changes for apps you already have. Update with the **Update** button; helpers update themselves.

### Added

- Add an app starts an app from an image or a pasted Compose file, with no GitHub needed, and shows the same proposal as for a repository (#192). An image that names a version (`:1`) follows that line; an app from a Compose file is not watched yet. Nothing changes for apps you already have.

## [1.14.5] - 2026-12-12

An app's first deploy makes its volumes before the release step, and an app built on GitHub gets its first deploy from GitHub, with a button to run the workflow by hand. Update with the **Update** button; helpers update themselves.

### Fixes

- In an app's Logs, a stopped copy that kept two identical lines shows both when the search found only one of them; the second was hidden (#1836).
- In an app's Logs, a crash up to 3 minutes before Stackstead replaced the same copy in a deploy is now said on its own line, not folded into the "replaced" line (#1851).
- A search far back in an app's Logs now also shows the stopped and replaced copies of the time searched, not only the newest 10 of each part (#1852).
- The stopped copies in an app's Logs are chosen so that copies that wrote lines come first: the many replaced copies of parts that write nothing can no longer push an older crash copy out of the answer (#1859).
- Importing a Compose file again no longer says a value "differs in the file" only because an import before 1.14.1 stored its `$$` or bare `$NAME` as typed. It says the value was stored with its `$` signs as typed, so the app gets them as typed and not as Compose reads them, that it was kept, and that a database password should stay as stored (#1832).
- Add an app no longer offers made-up variables from a `$$` (the word after it in `pa$$word`) or a `$${NAME}` in a value or the Compose file (#1833).
- An app's Deploy failed alert is held by the app's first web part, not by whichever part came first, such as a database linked for the first time, so its card, mutes and "Only what is mine" follow the app and a later good deploy of the app clears it (#1856).
- A failing Before the release step command now says the deploy failed at the before-release step, not at the release step, which never ran (#1863).
- An app's first deploy no longer fails to start with "volume ... not created by Stackstead" (#1902): the release step, and an app's scheduled runs, now make the app's volumes themselves, marked as Stackstead's, instead of leaving Docker to make them unmarked. If a server was already hit, remove the volume named in the message on that server (`docker volume rm <name>`; what the earlier release step wrote into it goes with it, and the release step runs again) and deploy again from the first step; helpers update themselves.
- The first deploy of an app built on GitHub no longer stops with "…/web:" is not an image name (#1906). A part that GitHub has never built is not checked as an image: there is none yet. The first deploy panel now says the first deploy comes from GitHub (push to the branch, or run the Stackstead workflow on GitHub) and that the button is not the way forward. Each card is headed with its own part, not with "web and its deploy group".

### Changed

- The Stackstead workflow can now also be run by hand from GitHub's **Actions** tab (`workflow_dispatch`), so the first build needs no push (#1907). Stackstead accepts such a run only on the branch the app deploys from, at that branch's latest commit, as it does a push.
- When setting up Build on GitHub opens no pull request because the workflow is already on the branch, the app's page and Add an app now say: "The workflow is already on main. Push to main, or run the Stackstead workflow on GitHub, and the first deploy starts.", with a link to the workflow on GitHub (#1907).
- Because the workflow file gained `workflow_dispatch`, an app that already builds on GitHub gets a pull request with the new file the next time you choose **Open the pull request again**. Until it is merged, the old workflow keeps working as before; it just cannot be run by hand.

## [1.14.4] - 2026-12-12

An app's own database user is trusted only when nothing has really failed, and a failed step says when it used that user. Update with the **Update** button; helpers update themselves.

### Fixes

- A deploy made while Stackstead's check of an app's own database user had only been unable to run (the helper could not try signing in, or the database or the app's private network was not on the server yet) no longer falls back to the database owner's login, so an app that refuses the owner (such as TemeCMS) keeps its own user through a redeploy (#1882).
- When Stackstead's check of an app's database user could not test the sign-in (the app or database not on its server yet, no private network, or the check unable to run), and setting the user up could not run either (the database stopped or moving, or the helper unable to reach it), the setup's own error is no longer stored as the user failing. The app keeps its own user in the next deploy instead of falling back to the owner for up to 5 minutes. A check that really ran and failed is still recorded (#1883).
- The alert "Cannot sign in to its database" is no longer raised when the check only found that the app is not on its server yet; it said nothing useful (#1884).
- A release step or health check that fails while the app signs in as its new own database user, one that has not been checked yet, now says which user it uses, for example "It uses its new own database user shop_web, which has not been checked yet." (#1869). Only the user's name is shown.
- The deploys of an app after a Compose import now say what happened ("Started again after the Compose import") instead of "Moved to its managed database" (#1865).
- The Compose import guide now says that apps already deployed start again as they run now, and that their staged changes stay staged (#1866).

## [1.14.3] - 2026-12-12

Retrying a failed first deploy from GitHub starts its database, and an app keeps its own database user on every deploy. Update with the **Update** button; helpers update themselves.

### Fixes

- **Retry from the release step** (or **Try this deploy again**) on the deployment's page, for an app's first deploy from GitHub that failed before 1.14.1, now starts the app's database first, as the first deploy does, so the release step has a database to reach. A deploy of a part that already runs is retried as before, and leaves a database linked since alone (#1845).
- An app's first deploy from GitHub now starts the databases a part is linked to and the other ready-made parts, as the dashboard's first deploy of the app does. A database no part uses is left alone (#1846).
- The Activity line of that first deploy now says "It also starts X first, which never ran before." when the deploy is requested (#1847).
- The app's entry in the deploy list shows the app's version, not the database's (#1847).
- A workflow call that waits out its 30 minutes while the database still starts now answers with one deployment id and the address of that same deployment (#1847).
- A deploy made soon after an app's first deploy, before Stackstead had checked the app's own PostgreSQL user, signed in as the database's owner again, so an app that refuses the owner (such as TemeCMS) stopped at its release step again (#1867). A deploy now uses the app's own user until Stackstead has checked it, unless that check failed for a real reason, such as a wrong password: then the owner's login stays (#1868). A paused app is no longer checked, so a real failure is not hidden; while an app is not on its server, a real failure stays until Stackstead can set the user up again. Nothing for you to do.
- A deploy of an app linked to a paused PostgreSQL database no longer writes "own database user is not made yet" into its log every time (#1872). The app's user is made once the database is started again.
- A deploy no longer reads every part's variables a second time after making the app's database user (#1871, #1873). Every part linked to PostgreSQL has its database address read again, and only an address that differs changes, so a variable you stage while a deploy is running waits for the next deploy instead of slipping into this one, and a part with no database can no longer fail a deploy at that point.

## [1.14.2] - 2026-12-11

A new app's first deploy signs in to its PostgreSQL as its own user, staged shared variables stay staged, and alert fixes. Update with the **Update** button; helpers update themselves.

### Fixes

- Logs: the lines saying where a copy stopped now follow Live, a copy replaced by a deploy that wrote nothing is marked too, a search far back still shows its stops, several stops close together show as several lines, and a search's counts leave out stop lines without the text (#1786).
- Times in a server's "not reporting" sentence, in a deploy group's "slow down" request line and in the Activity lines of a named moment, a rollback and a database snapshot restore no longer use the control server's own time zone. They are UTC, and the dashboard shows the first two in your time (#1806).
- **Settings, Your account** shows **Alerts by email** again, so you can choose **None** (#1826). It was hidden because the dashboard looked for your choice under the workspace's short name instead of its id. If your choice cannot be read, the line now says so and offers **Try again**. **Settings, Where alerts go** has a new line, **Your own alerts by email**, that shows your choice and leads to it.
- One failed deploy of an app with several parts raises one **Deploy failed** alert for the app when a step that runs once for the whole deploy fails (the release step, a download, a backup before it), not one per part (#1827). A part that fails on its own still has its own alert.
- The level on an alert (**Wake me**, **Tell me today**, **Just keep it**) now follows where it was sent, so **Backup failing** shows **Wake me**, as data at risk always wakes (#1828).
- A part's first deploy from CI, the registry or Git, and the new database part of a MariaDB or MySQL conversion, of a Compose import that copies a database's data from the server, or of Restore into a new app, no longer make the environment's staged shared variable changes live for every part (#1653). The new part reads the shared variables as they run now, as the other parts do, plus its own staged ones; a shared change or deletion you staged stays staged until you deploy it. When a Compose import lets its database's apps go, the ones already deployed start again as they run now, so their own staged changes stay staged too. A shared variable nothing has live yet still goes live with that first deploy, so the new part keeps it when it restarts.
- A bare `$NAME` or a `$$` in a value of an imported Compose file now deploys with what Compose gives (#1691). The import writes `$NAME` as `${NAME}` and `$$` as `$`, so the app gets the variable's value and `pa$$word` arrives as `pa$word`. It no longer asks for a variable named after the text behind a `$$`. Values you type in Stackstead are kept as typed. Files already imported keep the values they have; re-enter a value if it was affected.
- An app's first deploy, linked to a new managed PostgreSQL, no longer signs in to it as the database's owner (#1825). The release step and the app's first start used the owner's login (a superuser) because the app's own user was not made yet when the deploy read its address; an app that refuses a superuser, such as TemeCMS, stopped at the release step. The deploy now makes the app's own user once the new database is healthy, reads the address again, and gives that to the release step, the start and scheduled parts; Stackstead checks the sign-in after the app is up. If the user cannot be made, the deploy goes on with the owner's login as before and says so in its log. Nothing for you to do.

## [1.14.1] - 2026-12-11

An app built on GitHub now starts its database on its first deploy, plus database fixes. Update with the **Update** button; helpers update themselves.

### Fixes

- An app built on GitHub now starts its ready-made parts (a database, Redis) on its very first deploy from the workflow, before the parts built on GitHub (#1841). Before, the workflow's first run deployed only the built parts, the ready-made ones never started, and the release step had no database to reach. Later runs leave the ready-made parts alone. **If your app's first run failed this way:** after updating, run the workflow again (re-run it on GitHub, or push); **Retry from the release step** does not start the database. **If your app's first run went through without its databases on 1.14.0:** deploy those databases from the dashboard; later runs won't start them.
- A release step that is the first thing to run on an app's network no longer fails with "network ss-env-… not found". The helper now makes the network for the release step, as it does for a start (#1842). Helpers update themselves.
- A PostgreSQL database made before 1.11.4 is pinned to the Debian release it runs on before its first update, so an update never changes it. If the release can't be told, the update is refused and a dump and restore is suggested (#1656).
- An owner can ask a helper to let go of an old part it still holds stopped after an undone conversion: **Let the helper start it…** on the part's Settings (#1574).
- A new part's database user no longer logs a warning at every make about a role it was never given (#1804).
- A backup or restore job stopped at its memory cap now says it ran out of memory, rather than only "exit code 137", even when Docker doesn't mark it (#1667).

## [1.14.0] - 2026-12-11

Apps can build on GitHub instead of on their server, Deployments speaks plainly, and the deploy group panel is organised by what you want to happen. Update with the **Update** button; helpers update themselves.

### Build on GitHub

- An app built from a GitHub repository can build its images in GitHub Actions and have Stackstead pull them, so its server does no building and keeps no build cache (#1800). Choose **On GitHub** under **Where it builds** in **Add app** (the default for a repository on GitHub with a Dockerfile), or in the app's **Settings, Code & build**.
- Stackstead writes the workflow for you as a pull request. Nothing secret is kept in the repository: the workflow proves itself to Stackstead with a token GitHub signs. Only a run of Stackstead's own workflow, on the deploy branch, for a commit on that branch, can deploy. Each part is pinned to the exact image the run built.
- **Deployments** shows **Built on GitHub, run N** with a link to the run.
- **You need to do something:** the Stackstead GitHub App asks for more access (read packages, write code, workflows and pull requests). Each account that installed it accepts this on GitHub. Until then, everything else keeps working. Protect your deploy branch: anyone who can push to it can deploy from it.
- A deploy token for a part or group of an app that builds on GitHub is refused for production; the app's workflow deploys it.

### Deployments

- An app's **Deployments** tab reads plainly: what is live now, a deploy in progress, and earlier deploys by day, each with a sentence saying what changed (#1794). **Deploy requests**, folded under them, keeps what asked for each deploy and why, including tags a registry watch ignored.
- A deployment's page says what happened in plain words, with the technical log behind **Show the log** (opened when the deploy failed). Its button says what it will do: **Try this deploy again**, **Roll back to this…** or **Deploy now…**.

### Deploy group panel

- The panel is organised by what you want (#1805): **How new versions arrive** (when a new image is published, when you push to GitHub, or when your CI says so), **Deploys together**, and **Commands around a deploy**. **Watch for** suggests a pattern from the running tag (1.2.0 gives 1.\*).
- Saving the image repository and saving the group's name no longer undo each other.

### Home and apps

- A workspace with no app yet gets a three-step guide in the new look (#1801).
- An app's memory shows the recent peak of each copy, not only the last sample, and a copy that stopped says how much of its memory it had used (#1795).
- **Add app** warns before **Deploy** when a part's shared memory does not fit in its memory (#1719).
- Its deploy screen keeps the log box still, follows the newest line, and names the part being built when there is more than one (#1796).
- The memory **Books** line in Settings no longer overlaps its label, and says in plain words what is set aside (#1808).

### Alerts and servers

- A failed backup shows one amber notice instead of turning the whole app red (#1637).
- **Disk filling** looks only at finished days and leaves out the build cache, so a few days of first builds no longer read as steady growth. A server whose disk is filling says so beside **Healthy** (#1798).

### Fixes

- **Add an app** makes `APP_KEY` as Laravel expects, `base64:` and 32 random bytes, as Import a Compose file already did (#1821). It made 48 plain letters, which Laravel and Teme refuse, so their release step stopped. An app added before keeps its key: set `APP_KEY` on its **Variables** to the output of `echo "base64:$(openssl rand -base64 32)"`, then deploy.
- Times in a deploy step's lines are right on servers off UTC, and copied or downloaded logs give your local time and say so (#1792).
- The terminal has no empty scrollbars around it (#1799).
- **Add a registry login** shows its example as an example, so **Save** is not stuck grey (#1802).
- **Deploy from CI** says what registry watching does at a new major version: a pattern such as 1.\* stays on 1.x; \* or latest follows every release.

## [1.13.9] - 2026-12-11

The dashboard is laid out for a phone, not squeezed from the desktop, and Logs says where each copy of a part stopped and why. Update with the **Update** button; helpers update themselves.

### Dashboard on a phone

- Tables stack each row into a card that names every value (State, CPU, Memory set aside…), each taking the full width (#1779).
- A page's figures sit two by two.
- A long address wraps inside its card, and its copy button stays beside it.
- Settings lines keep a value close under its name. **People on this installation** keeps each person's menu, with **Make instance admin**, beside them.
- An alert's memory sizes sit two to a row.
- An app's tabs bring the open one into view and fade where more tabs go on.
- **Activity** reads as a feed: the face beside each line, the time under it.

### Settings

- Workspace **People** says where instance admins are made: under **People on this installation**, on the control server's page (#1779).
- An update's release day reads as a day ("Dec 10"), not as raw text.

### Logs

- Logs, and what you copy or download from it, has a line from Stackstead where each copy of a part stopped. It says whether the copy stopped on its own, was killed for using all of its memory (with its exit code), or was replaced by Stackstead. A crash that wrote nothing used to leave no trace there (#1785).

## [1.13.8] - 2026-12-11

A new app's memory estimate follows how each part will be made, and members who aren't instance admins see the control server's real state. Update with the **Update** button; helpers update themselves.

### Apps

- When you add an app, a part's memory estimate follows whether Stackstead will make it as a database or a plain container, and changes when you change that choice (#1733).

### Servers

- A server's figures, warnings and investigations only count what that server reports for its own workspace's parts (#1775).
- A member who isn't an instance admin sees the control server as **Running**, or **Updating** while it updates, instead of a blank (#1778).
- After an update that never restarted the control server, it stops reading **Updating** once the switch has given up (#1778).

## [1.13.7] - 2026-12-11

Stale app addresses are cleaned up again, and memory figures only ever count a workspace's own servers. Update with the **Update** button; helpers update themselves.

### Domains

- A part that can have no address name (every form of its name taken) no longer stops Stackstead removing the workspace's DNS records for addresses that are gone. A renamed part in that state keeps only its own old record (#1376).

### Servers

- A part's booked memory, and the parts **Memory nearly full** names, only count memory reported by the workspace's own servers (#1727).

## [1.13.6] - 2026-12-11

A deploy left waiting for your choice now says so, and a second linked MariaDB or MySQL's address name is known. Update with the **Update** button; helpers update themselves.

### Alerts

- **A deploy is waiting for you**: a deploy that has waited over an hour for a choice (such as deploying without a backup) is an alert, naming the app and the question and linking to the deploy. It holds that app's deploys and the control server's automatic update, which used to say so only on the update page. It ends when the deploy goes on or ends (#1760).

### Apps

- A value naming a second linked MariaDB or MySQL's address (`DATABASE_URL_<NAME>`) is known as one Stackstead fills in, as it already was for Postgres (#1650).
## [1.13.5] - 2026-12-10

A server's memory figures are right during a move and for every viewer, and the memory alert no longer flaps. Update with the **Update** button; helpers update themselves.

### Servers

- While an app moves, the copies it makes on the new server count there, not on the server it leaves. They used to make the old server look fuller and the new one emptier than they were (#1725).
- A server's **Booked** figure, on its page and on **Servers**, counts every part on it. A member who sees only some apps used to see only their parts' share (#1731).

### Alerts

- **Memory nearly full** clears once the server's memory falls to 85% or under, not as soon as it dips under 90%, so a server hovering at the line keeps one alert instead of raising and clearing it over and over (#1728).

## [1.13.4] - 2026-12-10

A database update says what it updates from and to, and a few memory and move checks read what is deployed. Update with the **Update** button; helpers update themselves.

### Apps

- A database update's deploy reads "Update Redis 8.12.1 → 8.12.2" while it runs and "Updated Redis to 8.12.2" when done, on Deployments, in What happened and on Home ("is updating Redis 8.12.1 → 8.12.2"). Putting an update back from its row is coming (#1638, #1764).
- A part's **Parts & resources** says "Each of its 3 copies books this." when it runs more than one copy, as the server counts each (#1757).

### Servers

- A move counts a part as stopped by what is deployed. A stop saved and not deployed no longer refuses a move (#1756).

## [1.13.3] - 2026-12-10

The automatic update no longer skips its window for a deploy, an app with nothing running never reads Running, and a part counts as measured only after a real day of samples. Update with the **Update** button; helpers update themselves.

### Servers

- The automatic update is tried every 5 minutes while its window is open, so a deploy running at the start no longer skips the whole window. Deploys are counted again just before the update hands over, as the download and backup take minutes. Why the window waits, or why it was skipped, shows on **Settings**, **Control server**, **Updates**, beside **New versions**. A failed backup or download is not repeated until the next window (#1753). An alert for a deploy left waiting for a choice is coming (#1760).
- A part counts as measured, and books its own busiest moment, only after a day of samples. Before, a part paused and resumed a day later counted from two hours of samples, and every part counted about an hour early (#1723).

### Apps

- An app with nothing running and a part that needs you reads "Stopped, 1 part needs you" (or "Held stopped by Stackstead, …"), not "Running, 1 part needs you", in the Apps list and the sidebar (#1744).

## [1.13.2] - 2026-12-10

Fixes for joining a workspace, large memory sizes in Add app, and scheduled jobs' memory. Update with the **Update** button; helpers update themselves.

### People

- Accepting an invite lands on the workspace's Home. It used to land on "Nothing lives at this address", because it went to the workspace's id while the dashboard's addresses use its short name (#1721).

### Apps

- Add app offers memory sizes above 2 GB (3, 4, 6, 8, 12 and 16 GB) once a server is chosen, where that server can give them. A size the Compose file sets stays chosen (#1720).

### Servers

- A scheduled job books one copy of its memory, so the server keeps it free for its runs. Before, it booked nothing and a heavy job could find the server full when it ran. A schedule saved and not yet deployed no longer stops a running part from booking. The part's **Parts & resources** says what it books (#1724).

## [1.13.1] - 2026-12-10

Fixes from running 1.13.0's first apps: a new database that could not copy its changes, the proxy's errors that reached no log, and an update that cut deploys short. Update with the **Update** button; helpers update themselves.

### Backups

- A database whose spool folder went missing under it (it happened at a new database's first start) copies its changes again. Before, every copy failed with "No such file or directory" and **Changes piling up** stayed open until someone restarted it. The helper now notices, makes the folder again and, if PostgreSQL still cannot reach it, restarts the database once (at most once an hour). The alert says what to do from the dashboard (#1750).

### Servers

- The proxy's errors are on the server's **Logs** tab. A request the proxy cut off, or could not hand to an app ("connection reset", "aborting with incomplete response"), now leaves a line naming the method, the address and the answer, at most 30 a minute (#1748).
- **Update** waits while deploys are queued, running or waiting for a choice, and says how many. Updating restarts the control server, which used to cut a running deploy short and fail it with "nothing changed". The automatic window tries again at its next check (#1741).

### Apps

- Undoing a switch from building from Git to a registry image builds from Git again. **Undo all** used to copy the image it built into the registry settings, so the next deploy tried to pull an image only that server had (#1752).

## [1.13.0] - 2026-12-10

Servers count each part by the memory it really uses, not by its ceiling, so far more apps fit, and a new alert says when a server's memory stays nearly full. The Apps list and the sidebar say what an app's Overview says, and a database Stackstead holds stopped reads Paused. Update with the **Update** button; helpers update themselves.

### Servers

- Servers now count each part by what it really uses (its busiest moment this week, plus a quarter), not by its memory ceiling, so far more apps fit (#1619). A new part counts Stackstead's measured figure for its kind, else half its ceiling, until it has run a day. Add app, moves and previews all count the same way, and each keeps 1 GB (or a tenth of a larger server) free for the system and builds. Add app, a part's **Parts & resources** and a server's page show what each part books beside its ceiling.
- A new alert says when a server's memory stays more than 90% full for 10 minutes, naming the parts using the most, before the kernel has to stop anything (#1619).
- A workspace owner or member who is not an instance admin sees the control server by its name, but no longer as a link to a page that said "Nothing lives at this address", and with no **Update** tag: the control server's page is for instance admins (#1742).

### Apps

- An app with no part running no longer reads **Running**. It reads **Stopped**, or "Held stopped by Stackstead" when Stackstead holds a part stopped.
- A database Stackstead holds stopped, during an import, a conversion or a Dokploy switch, reads **Paused**, "Held stopped by Stackstead", not **Stopped**. A database you stop from its Settings still reads **Stopped** (#1716).
- While a server is silent, only the parts it last said were running (or starting, failing, and the like) read **Not known**. A stopped part, one not deployed yet, or one Stackstead holds keeps its state.
- The Apps list and the sidebar say the same as the app's Overview: a silent server and parts held stopped no longer read **Running** there.
- A scheduled job between runs reads amber when its last run failed or timed out.
- A scheduled job whose run was skipped, because the one before was still going, says so ("Run skipped 2 min ago; last run OK 40 min ago").
- When Add app has nothing to make and Railpack may build the repository, its message says to keep the Railpack part, choose a Compose file, or use **Import a Compose file**.
- A part built from code no longer shows an image change waiting after every push ("Image stackstead/…:… → :"), and **Undo all** no longer writes the image it built into its registry settings (#1751).

## [1.12.5] - 2026-12-10

An app's Overview says what is so: a silent server, parts Stackstead holds stopped, scheduled jobs between runs, memory across copies, and why a card is red or amber. Add app offers a Railpack build it does not recognise and finds more Compose files. Update with the **Update** button; helpers update themselves.

### Apps

- An app's page shows its server's own alerts (stopped reporting, out of memory, disk full) at the top. While the server is silent, its parts read **Not known** instead of a green **Running**, and the app is not called healthy (#1712).
- File storage outside the server no longer makes an app read "Running, 1 part needs you".
- A part Stackstead holds stopped (during a database upgrade or import, the old part a conversion keeps, or a Dokploy switch) reads **Paused**, "Held stopped by Stackstead", not **Running**, and is not counted as running. Like a stopped part, it does not change the app's state unless every part is held.
- A scheduled job between runs reads **Waits**, with its last run ("Last run OK 40 min ago", failed with its exit code when it has one, or timed out; a run skipped because the one before was still going does not count) and its next, in UTC.
- The healthy line says what is so: which parts run, which answer a health check, and which are stopped or not deployed yet. It said "Every part answers its health check" for parts with no check.
- A part's memory says how many copies it adds up ("900 MB of 1.5 GB across 3 copies"), which doubles for a moment while a deploy starts new copies. The copy dots read the copies that run, and show for workers as well as web parts.
- A failing part with an exception note, and an amber part, say why on their card.
- Add app no longer refuses a repository whose code it does not recognise. With no Dockerfile and none of the files Railpack usually builds from, it offers the Railpack part left out, under "Railpack may build it": keep it to try a Railpack build (#1707).
- Add app finds a Compose file by what it holds beside a top-level Compose file too, so a production `deploy/stack.yml` is offered beside a development `compose.yml` (#1708). Lock files and translations are not read, and files in folders such as `docker/` or `deploy/` are read first (#1713).
- Add app asks for a part's address variable (`STACKSTEAD_URL_TOOLS`, say) when you leave that part out by hand, as it already did for a part only in a profile (#1713).

## [1.12.4] - 2026-12-10

Add app that waits for a linked database and finds a Compose file by what it holds, a release step that runs in the app's main part, references read the same everywhere, and an Out of memory alert that clears once the memory is raised. Update with the **Update** button; helpers update themselves.

### Apps

- Add app waits for a linked database's look too. When your app's part links to a MariaDB or MySQL from the Compose file that only the app's deploy starts, the first deploy was refused with "mariadb waits while Stackstead looks on the server for data an earlier run of the stack left" (#1704). Add app now waits for that look before it deploys.
- Add app finds a Compose file by what it holds, not only by its name: a YAML file up to two folders down whose top level has `services:` or an `x-stackstead` block is offered to choose (#1686).
- Add app no longer offers to build a repository with no app code. With no Dockerfile and nothing Railpack builds from, a Compose file whose parts all run images says "Every part runs an image; nothing is built here.", and a repository with no Compose file read says there is no app code and names any Compose file it found. Deploy is off when there is nothing to make.
- A part built beside Compose parts that all run images can be left out, and is built again if you keep it.
- The release step runs in the app's main part, the one on the web built from the repository, when the app names none, and runs its command as written. It ran in the first part by name, with that part's own entrypoint in front of it: Teme CMS's first deploy failed with `No arguments expected for "teme:installer" command, got "php"` (#1710). The deploy log now names the part the step runs in. If your release step relied on a part's own `entrypoint:` (a wrapper script that ends in `exec "$@"`, say), put that wrapper at the start of the release step itself.
- Add app says what an address variable holds ("This app's address: its Stackstead address, or the domain you give it") instead of "The address below", which pointed at nothing (#1711).

### Variables

- A default that holds braces, such as a JSON default `${CFG:-{"k":1}}`, no longer leaves a stray `}` on the value: braces are counted as Compose counts them (#1697).
- A value you type such as `${SITE_URL:-${PUBLIC_URL}}` is filled in at deploy once the names it needs are known. Before, it was kept as typed until `SITE_URL` was set somewhere too (#1702). A default with no name in it, such as `${HOME:-/root}`, is still kept as typed.
- The **Variables** page says every name a value is filled in from, including names in a default and the `:+` forms, and saves pasted lines in the order those names need (#1699).
- The Compose import says a part's address is set by Stackstead only when something will set it (#1698): for a part only in a profile, "if tools is kept", and Add app asks for it when that part is left out; `PUBLIC_URL` only when some part has an address; and, in a Dokploy import, by the names the parts are made with.

### Alerts

- **Out of memory** clears once a deploy has replaced the copies that lost processes. After you raised a part's memory and deployed, it stayed open for up to 30 minutes naming the old limit, and the app's map kept the part red (#1705). If the new copies lose processes too, it opens again with the limit in force.

## [1.12.3] - 2026-12-10

A reference in a default now deploys as Compose reads it, and apps get the panel's own address. Update with the **Update** button; helpers update themselves.

### Variables

- A value whose default holds another reference deploys as Compose reads it. `APP_URL: ${SITE_URL:-${PUBLIC_URL}}` gave the app the text `${PUBLIC_URL}`, or `SITE_URL` with a stray `}` on the end, though the import read it right (#1688). The deploy and the import now read references the same way, to any depth, and `${NAME:+other}` and `${NAME+other}` are filled in too. A `${` that is never closed is kept as you wrote it, and a secret is still never filled in.
- A Compose value that refers to an address Stackstead sets (`PUBLIC_URL`, `STACKSTEAD_URL_<PART>`, `STACKSTEAD_PANEL_URL`) no longer lists it under the variables you must set (a `STACKSTEAD_URL_<PART>` only for a part that has an address), and the import's report says "which Stackstead sets: web's address" instead of "which you set in Stackstead".

### Apps

- Every app part gets the panel's own address as `STACKSTEAD_PANEL_URL`: the address you open the dashboard at, such as `https://panel.example.com` (#1689). An app that updates itself with a deploy token no longer needs that address typed by hand, and a change of the panel's address reaches each part at its next deploy. It is only the address: no token or secret comes with it, and database parts don't get it. The part's **Variables** list it under **Set by Stackstead**.

## [1.12.2] - 2026-12-09

Add app that works for a stack with its own MariaDB, and no backups of a part that has never run. Update with the **Update** button; helpers update themselves.

### Apps

- Add app waits for the look on the server, then deploys by itself. When a MariaDB or MySQL from your Compose file is run by Stackstead, it is held while Stackstead looks for data an earlier run of the stack left (a few seconds). Deploying at once was refused with "mariadb is stopped. Start it again on its Settings first" (#1683). The page now says what it is waiting for, deploys when the look is done, and, if the look fails, deploys nothing and says why.
- A deploy refused because a database waits for that look, or because its import failed, says so, instead of telling you to start it.
- When Stackstead runs your MariaDB, Add app no longer asks you for the Compose file's `DB_PASSWORD`: the link makes the app's own database user and password (#1682).

### Backups

- A part is not backed up on schedule until its first deploy. Before, an app got a first backup before it had ever run, which showed "Backup failing" for a database that had never started (#1683).

## [1.12.1] - 2026-12-09

Settings that fit their panels, key fields password managers stay out of, and backup storage fixes. Update with the **Update** button; helpers update themselves. Let every server's helper update: reading Cloudflare R2's expiry rules and the volume fix are in the helper.

### Security

- Every key and secret field keeps password managers out: AI provider, mail, alert channels, Cloudflare, update source, backup storages, the Dokploy importer, the GitHub App and protected addresses. Before, a password manager could fill your sign-in email and password into a key field (#1674). The fields where you type your own password still let it in. A check stops a plain password field coming back.

### Backups

- Saving a storage twice no longer makes two storages for the same bucket. A second press updates the one saved, and the dialog says Done once it works. Two storages can't share a bucket and folder, so they never prune each other's backups (#1678).
- Cloudflare R2's expiry rules are read now. Before, every R2 storage said "Could not check expiry rules" (#1677). The warning, when there is one, is short on its row and in its pop-up.
- A skipped restore test, or none passing lately, shows amber and says which happened (#1651).
- A backup taken before an app's first deploy no longer leaves a volume without Stackstead's label. That made the first deploy fail with "volume … not created by Stackstead" (#1685). If you already hit it, remove the stray empty volume on that server (`docker volume rm <name>`) and deploy again.

### Settings

- Side panels show lists, not page tables: backup policies, AI clients, your tokens, connections and alert channels (#1679, #1673).
- The assistant's provider dialog fits the window, with only what you choose in it (#1672).
- Mail's record check, the control server's addresses, a missing update source and Its own backup's state read clearly, without text running over labels (#1671, #1675, #1676).

### Apps

- An app's Metrics per part follow the V7 design, with one time control for the whole page (#1639).
- The unused Deployments tab on a part is gone (#1659).

## [1.12.0] - 2026-12-09

The GitHub app follows the control server: an address change tells GitHub where to send pushes, a rebuilt or restored control server takes them over with one click, and a control server whose database was lost can use the GitHub app you already have. Update with the **Update** button; helpers update themselves.

### GitHub

- The GitHub app follows the control server (#1657). When you change the control server's address, Stackstead tells GitHub where to send pushes. After a rebuild or restore onto another address, Settings, GitHub says where pushes go, and **Send pushes here** moves them (it asks for your password again; a rehearsal never does it by itself). Settings, GitHub also says when to set the app's Callback URL on GitHub, which GitHub doesn't let Stackstead change.
- **Use an app you already have:** a fresh control server whose database was lost can take over the existing GitHub app, with its App ID, Client ID, a new private key and a new client secret. Stackstead checks them and the app's permissions before changing anything. Each workspace's owner then links the app's existing installations on its owner's account, so nothing has to be installed again.

## [1.11.5] - 2026-12-09

Small fixes for moves, database conversions and older helpers. Update with the **Update** button; helpers update themselves.

### Servers and moves

- A helper whose move record was damaged when it started now says so on its server's page, with the helper's own words and what to run. Until now this showed only in the server's login message (#1527). The warning clears when the move ends.
- A helper from 1.9.0 to 1.9.x counts as able to run MySQL and MariaDB parts. Parts made on 1.9 had their deploys refused until the helper reached 1.10 (#1463).

### Databases

- A conversion checks that the part is running, not only that it isn't held (#1574).
- After a conversion is undone, Stackstead keeps trying to release the part's hold, logging each failed try. After five failed tries, it says once in Activity that it keeps trying (#1574).
- After 30 days, Stackstead removes the old part a conversion replaced, but only if that part is still stopped. A part someone started again after the conversion is now kept, even if it was stopped again later, along with its data (#1563).

## [1.11.4] - 2026-12-09

Safety fixes for databases, backups, moves and sign-in, a clearer word when backups wait for the key, and backup problems shown in amber instead of red. Update with the **Update** button; helpers update themselves. Several fixes run in the helper, so let every server's helper update too.

### Backups
- **A backup waiting for the key says so** ([#1629](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1629)). Backups shows **Waiting for key** instead of a backup at 0%, with who holds the key and the way out (bring that server online, or give the key from your recovery kit). One alert per server opens after 10 minutes and closes by itself once the server has the key.
- **Backup problems are amber, not red** ([#1637](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1637)). A failing backup puts data at risk but does not stop your site, so the app keeps saying Running, with an amber note; red is kept for parts down, failed deploys and unreachable addresses.
- **A PostgreSQL dump of only its own database says so** ([#1561](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1561)): a Bitnami part signed in as a named user dumps that user's database only, and the part's Backups now says so and how to dump them all.
- The Last night column shows a short word, with the reason under What.

### Databases
- **New PostgreSQL databases are pinned to their Debian release** (`postgres:18-trixie`), so an update never changes the system library under the data, which can change how text sorts. Databases made before keep their tag.
- **A conversion to a managed database no longer sends your staged changes live**: its apps start again with what runs now, and only the variables that named the old part are replaced.
- **During a conversion**, restores into the old part are refused and its backups wait; **during a move**, nothing runs in a database changes window opened before it.
- **A restore makes again every user still in use**, including the one a password change replaces, so copies still running keep signing in.
- Table names with a backslash, tab or newline restore correctly; pgvector is made in the `public` schema; a user renamed by Stackstead's minute loop is said in Activity, with the deploy the app needs; a 1.9 helper still runs MariaDB and MySQL parts.

### Security
- The installer of the `stackstead` command checks the download against the control server's checksum and refuses a plain http address unless you allow it by name.
- SFTP: connections that never sign in can no longer keep a person out.
- The rule that apps go on the control server's own machine only when an instance admin allows it is checked again when a move switches and when an import builds, copies or switches.
- No account confirms its email address by itself; old confirmation codes are cleared.

### Smaller fixes
- An image update shows as an update ("Update redis 8.12.1 → 8.12.2"), not a numbered deploy with a commit.
- Click a name in a type-to-confirm dialog to copy it.
- Looking at a part's variables changes nothing; cleaning a converted part keeps volumes another part uses; a helper whose state file cannot be read starts and says so; the backup schedule never waits behind a recovery-kit give.
- The control server installer works on Ubuntu 26.04 when it downloads the release itself.
- Wording fixes across moves, databases, domains and the control machine.

One migration: 00177 drops a column default (instant, no downtime).

## [1.11.3] - 2026-12-09

Give a server the backup key from your recovery kit, managed MariaDB that fills WordPress's and Laravel's settings for any image, and fixes for adding apps. Update with the **Update** button; helpers update themselves. Let every server's helper update: giving the key from the kit needs the 1.11.3 helper on that server.

### Backups
- **Give a server the backup key from your recovery kit** ([#1629](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1629)). A server gets the backup key from another server that holds it, and both must be online. When none is online, or the only one is gone, a new server's backups could never start. Now, on **Settings → Backups → recovery key**, an owner chooses **Give it from your recovery kit**, picks the kit file and enters their password (and code). Your browser reads the key from the kit and seals it to that server alone: the control server never sees it. The server then opens every tested storage with it, without writing anything, and the key is kept only if it opens them; an old or wrong kit is refused. The panel also warns when only one server holds the key.
- **TimescaleDB dumps need two extra steps to load by hand** ([#1561](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1561)). The 1.11.2 note that a PostgreSQL part's `stackstead-dump.sql` "loads even if the copied files do not start" has this exception: a TimescaleDB database, a PostgreSQL add-on, loads fully only with `timescaledb_pre_restore()` and `timescaledb_post_restore()` run in the app's own database. The Backups screen and the backups guide say so, with the commands. Nothing changes in how backups are taken.

### Databases
- **A managed MariaDB or MySQL fills WordPress's settings for any WordPress image** ([#1618](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1618)), not only the image named `wordpress`: `WORDPRESS_DB_HOST`, `_USER`, `_PASSWORD` and `_NAME`. StacksteadPress and other WordPress images built on the official one connect without setting them by hand.
- **Laravel's settings too** ([#1621](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1621)): `DB_HOST`, `DB_PORT`, `DB_DATABASE`, `DB_USERNAME`, `DB_PASSWORD` and `DB_CONNECTION=mysql`, for an app whose own were taken out when its database was made managed. An app set to another database (`DB_CONNECTION=pgsql`) is refused for the conversion rather than left without its settings.

### Adding an app
- **Secret fields have an eye button, and password managers stay out** ([#1616](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1616)). A saved password could fill a variable or the app's name without anyone seeing; now a secret shows dots until you choose the eye, and the name, domain and variable fields are not filled by password managers.
- **An offline server is never picked by itself** ([#1617](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1617)). Servers that are not reporting go last; when no online server has room, the page says so, with the numbers.
- **The name field says what the name is**, and starts with a free one ([#1611](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1611)): adding the same repository again gives `name-2`, and the part inside keeps the repository's name.
- **Compose files one or two folders down are offered** ([#1622](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1622)), not only at the top of the repository.
- **A repository made public shows as public** ([#1610](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1610)): its visibility, name and default branch now follow GitHub.

### Smaller fixes
- A rollback's Activity names only the parts it changes ([#1605](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1605)).
- The move check says a storage only the old server can reach is reachable only from there ([#1395](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1395)), and a database user's give says it started, not that it worked.
- A first push to a new server is claimed once, and removed servers are skipped ([#1612](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1612)). The helper rollout counts servers held by a move ([#1607](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1607)), and the guide names every dump folder.
- A job ended by `exit 137` is asked about again before it is called out of memory ([#1569](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1569)).
- Compare screens refuse the wrong drawing ([#1508](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1508)).

Two migrations: `database_links` gets `wordpress_names` and `laravel_names` columns (instant, no downtime).

## [1.11.2] - 2026-12-08

Fixes for new servers, moving apps, old MySQL dumps and helper updates. Update with the **Update** button; helpers update themselves. Several fixes run in the helper, so let every server's helper update too.

### Servers and deploys
- **A new server's first deploy from Git builds** ([#1612](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1612)). A server that had just joined was never sent its build limits, so its first build said "This server is not set up for builds yet" until something else changed. It is now sent them as soon as its helper reports in.
- **The helper never updates, or goes back to its previous version, while a move holds its server** ([#1408](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1408)). An update rollout sets such a server aside and tries it again after the move, without counting it as a failed update ([#1601](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1601)). A server's Activity says "Updated the helper" once the helper has the new version, not when it is sent.
- **Two control server address changes made at once** leave the newer one in place ([#47](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/47)).
- **A part kept after a conversion** is left out of the deploy dialog's checks and its Activity ([#1563](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1563)).

### Moving an app
- **The disk check counts the data's real size** ([#1395](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1395)). It counted what each backup added to the storage, compressed and only what had changed, so 100 GB of data could pass as 1 GB. Backups now record what they read. Until an app has a backup from an updated helper, and for databases (whose backups are smaller than the restored database), the check says the data may need more room.
- **A backup storage at `0.0.0.0`, `::`, or a name that leads back to the old server** counts as on the old server, and is refused for the move.
- **No new database can be added to a part while its app moves** ([#1397](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1397)): it would have been left behind on the old server.
- **`stackstead-agent move end` with the helper stopped** says where to read why: `journalctl -u stackstead-agent`.

### Databases and backups
- **A MySQL 5.7 dump imports into MySQL 8.4** ([#1442](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1442)). Its routines name `NO_AUTO_CREATE_USER`, which MySQL 8 refuses; the import takes it out. Your data and the routines' bodies are not changed.
- **An owner's word lets an old part's hold go** after an undone conversion ([#1574](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1574)).
- The backups guide says where a Bitnami MariaDB or MySQL dump is written.

### Smaller fixes
- Wording, screen and test follow-ups from #1452, #1455, #1462, #1493, #1494 and #1508, among them: the pgvector confirm says PostgreSQL's minor version can change, `install-cli.sh` installs nothing when cut off, and an invitation's email is sent even if the page closes.

One migration: `backup_runs` gets a `source_bytes` column (instant, no downtime).

## [1.11.1] - 2026-12-08

**Make it a managed database** in the dashboard, and fixes for moves, conversions and backups that keep data safe. Update with the **Update** button; helpers update themselves. Several fixes below run in the helper, so let every server's helper update.

### Databases
- **Make it a managed database** has its button ([#1567](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1567)). On a MariaDB or MySQL part's **Settings**, owners and admins choose **Make it managed…**. The sheet looks inside first: the version, each database and its size, which apps stop and for about how long. You give each app its database, and anything that would stop it is said before it starts. The part's line then follows each step. This is the way to move a StacksteadPress 1.0 site's database onto a managed one.
- **An undone conversion that can't make the old part writable again no longer blocks for ever** ([#1541](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1541)). Its retry follows the part to the server it runs on now, and ends when that server is removed. An owner who made it writable by hand can say so (**It is writable again…**).
- **A conversion leaves an app you had stopped on purpose stopped** ([#1463](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1463)).
- **A part kept after a conversion** stays kept through rollbacks, and a part converted twice names the newest database ([#1563](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1563)).

### Moving an app
- **The final hand-over checks the old server's Redis itself** ([#1467](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1467)). A Redis restart in the last seconds before the commit used to be committed over, losing what it took. Now the move does not commit.
- **Redis writes on the old server after a move committed are told to you**, once, by Telegram and the server's login message.
- **When the old server refuses to end its quiet time, its own reason is shown**, not "did not answer". A renewal it refuses puts the move back at once instead of copying on ([#1527](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1527)).
- **A move waiting for your choice alerts once**, not twice ([#1575](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1575)).

### Backups
- **A PostgreSQL app part on a helper older than 1.11 is no longer called Covered**: its files are copied while it runs, so it says to update the helper. Supabase's image is left out of dumps, and Bitnami's repmgr image is dumped ([#1561](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1561)).
- **A cancelled backup stops its dump inside the database's container** and removes the half-written file, instead of leaving it running and filling the disk ([#1441](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1441)).

No migrations.

## [1.11.0] - 2026-12-08

Change data for MariaDB and MySQL, the database's **Who reaches it** as drawn, the installation's own Activity, a better assistant, and a long round of safety fixes for moves, conversions and backups. Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **Update every server's helper.** Until it is 1.11.0:
  - a PostgreSQL app part is still copied as files while it runs;
  - moving a MariaDB database to a newer line says "Update the helper on this server first".
- **A database dump needs room**: twice what the database holds, plus 64 MB, free in its data folder. This covers MariaDB and MySQL app parts (WordPress) and the new PostgreSQL ones. A nearly full server's backup now fails with "not enough free disk" instead of filling the disk and stopping the database.

### Databases
- **Change data for MariaDB and MySQL**, on a **Look inside** panel like PostgreSQL's ([#96](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/96)). It takes a fresh backup first, tries each change in a transaction that is rolled back, then runs it.
- **Who reaches it**, as drawn ([#837](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/837)). Each part of the app shows what it gets or **Not linked**, with its own user, **Try again** and **Change password**, plus connecting from your computer.
- **Moving a MariaDB database to a newer line shuts it down fully before copying** its files, so the copy is whole ([#1510](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1510)). An upgrade waits while a database goes back to its earlier version.
- **A MariaDB or MySQL database with an odd name** (one a file name cannot hold) is refused before anything changes, with how to bring it in by hand ([#1463](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1463)).
- **Making an app's database a managed one:**
  - a last check runs before the old database stops;
  - an undone conversion's old database is made writable again until it is;
  - the old part keeps its restore points after 30 days, and a deploy never starts it again ([#1442](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1442), [#1558](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1558)). The old part is the one kept stopped with its data until its app is deleted (owner's decision, [#1535](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1535)).
- **Redis changes ask first** when they come close to the limit, or would turn on "never evict" for a full Redis ([#1494](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1494)).

### Backups
- **A PostgreSQL database run as an app part is dumped before its files are copied** ([#1559](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1559)), as MariaDB and MySQL already were. This covers an app's own `postgres`, `postgis`, `pgvector`, `timescaledb` or Bitnami image. Each restore point holds `stackstead-dump.sql`, a whole copy that loads even if the copied files do not start. A dump that fails, the disk filling included, leaves nothing half-written behind.

### Moving an app
- **A move and a deploy never pass each other** ([#1546](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1546)). Restarts wait until a move ends ([#1388](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1388)), a restart stops before the next part when a move begins ([#1531](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1531)), and a deploy cut by a restart while it waited says so.
- **The helper starts even with a damaged move record.** It remembers earlier ended moves, and the heal after an undo, the Telegram alerts and a waiting choice never hold its locks ([#1397](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1397), [#1408](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1408), [#1467](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1467)).
- **Before a move, the check warns** when the new server has no public address or its disk is unknown. A storage only reachable from the old server counts as on it ([#1434](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1434), [#1395](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1395)).
- **A server the app moved back to stops forwarding it.**

### Safety
- **No move, import or restore onto the control server's own machine without an instance admin's word.** The guard holds while its helper is offline ([#1462](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1462)).
- **SFTP access** ends at once when it is ended, and when the admin who turned it on leaves. The assistant never turns it on ([#1493](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1493)).
- **pgvector's extension only goes into databases Stackstead manages** ([#1494](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1494)).
- **Email confirmation codes are capped at 10 a day.** Every invitation sent through the installation's mail counts, and an Owner's invitation never goes through a workspace's own mail ([#1455](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1455)).
- **Domains:**
  - an app address never takes another address's DNS record;
  - a record this workspace never made is not called changed by the owner ([#1452](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1452));
  - setting the control server's address checks it and gets its certificate outside the database transaction ([#47](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/47)).

### Dashboard
- **The installation's own Activity**, a tab of the control server, for instance admins ([#1331](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1331)).
- **The assistant** knows Stackstead's pages by their names on screen, lists servers, says plainly what it looked at, and can offer a roll back as a card ([#402](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/402)).
- Phone-width gaps from the V7 sweep ([#1508](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1508)).

### Known
- The remaining medium follow-ups from this round's reviews come in 1.11.1. Among them: [#1561](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1561) (PostgreSQL app-part dumps), [#1563](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1563) (kept converted parts), [#1541](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1541) and [#1527](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1527).

Four migrations (00170 to 00173); they run by themselves on update.

## [1.10.0] - 2026-12-07

Safety fixes, managed MariaDB and MySQL grown up (imports, patch updates, moving to a newer line), SFTP to a volume, pgvector, Redis settings, invitations that prove the address, and the rest of the V7 screens. Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **Update every server's helper** before you use SFTP, MariaDB imports or line moves: they need 1.10.0 helpers.
- **SFTP needs a port your provider allows**, between 2222 and 2299 on the part's server. Stackstead adds no firewall rule of its own; the SFTP card says which port.
- **Emails now carry codes.** Invitations and the new "confirm your email" send through the installation's own mail. Make sure the installation can send mail before you invite anyone.

### Safety
- **Reset two-step sign-in from the control server** when no admin can sign in any more ([#1367](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1367)).
- **A server terminal on the control server's own machine needs an instance admin** ([#1445](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1445)), and so do apps deployed onto that machine ([#1448](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1448)).
- **A domain is unique within its workspace**, not across the installation ([#104](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/104)).
- **An emailed invitation goes to that address only and proves it**, and anyone can confirm their email with a 6-digit code from **Settings, Your account** ([#11](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/11)).

### Databases
- **Bring a MariaDB or MySQL database in, or make an app's own one a managed database** ([#96](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/96)): its files are copied with the exact image, the old one is read-only only while it copies, and a failure changes nothing.
- **MariaDB and MySQL on the dashboard**, with the same database screens PostgreSQL has, showing only what differs.
- **Patch updates within a line** for MariaDB and MySQL, backed up first, and tested down and up again on real images.
- **Move a MariaDB database to a newer line** (10.11, 11.4, 11.8, 12.3): tried on a copy first; then its files are copied, the new line upgrades the copy, every table is compared, and only then does it switch. The old data is kept 7 days for **Go back**.
- **Upgrades never lose what was written**, for PostgreSQL major versions too: while one runs, the database and the apps that use it are not deployed and nothing is restored into them; and once the apps have started on the new version, a later problem leaves it there and says so, with **Go back** yours to choose.
- **pgvector**: turn it on for a PostgreSQL database; Stackstead makes the extension in the app's database ([#1453](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1453)).
- **Redis settings**: memory limit, what happens when it is full, and persistence. A lower limit or a policy that deletes keys says what it would lose and asks first; a waiting version change is never lost ([#116](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/116)).
- **The database page** checks a tunnel without side effects, lists open tunnels, and gives the CLI install script.

### Apps and files
- **SFTP to one volume**, for tools like FileZilla ([#815](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/815)). Resuming an upload is refused: upload the whole file again.
- **Moving an app from Dokploy** names what only Dokploy had, keeps private keys out of variable names ([#440](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/440)), and you can add a To do or keep an exception after the app was added ([#738](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/738)).
- **A deployment keeps the branch of its push**, shown on the app's deploy line.
- **The API answers the reads the dashboard worked around** ([#115](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/115)).

### Dashboard
- **Times are written as the drawings write them** everywhere ([#842](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/842)); Logs Live follows each part's output again ([#962](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/962)); previews match their drawing ([#1423](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1423)).
- **Lists at phone width** stack each row as a card, as drawn.
- **Home** says how far a Stackstead update has gone; a protected database says where to turn Protect off.
- **The control server's Updates** has no Check now button (it checks by itself), as drawn ([#1430](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1430)).

### Known
- Change data for MariaDB and MySQL comes in 1.11.0, on a **Look inside** tab like PostgreSQL's.

Seven migrations (00150 to 00155, 00163); they run by themselves on update.

## [1.9.2] - 2026-12-07

Move an app to another server. (Tagged 1.9.1 first; that build stopped on two tests and was never published, so it ships as 1.9.2.) Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **Both servers in a move need 1.9.2 helpers.** An older helper is refused with words that say so.
- **You need a backup storage** that is not on the server the app leaves: the data travels through it.

### Moving an app
- **Move one environment of an app to another of your servers** ([#546](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/546)), owners only, with the **Move** button. Its parts, databases, volumes and addresses go together.
- **Your data is always whole in two places.** Everything is copied through your backup storage and checked on the new server, as a restore test does, before anything switches.
- **A short quiet time** at the end: the old server's databases are read-only and parts with a volume are stopped, so nothing written is lost. The last changes are copied, then the app switches.
- **Visitors who still reach the old server are forwarded** to the new one for up to 14 days, while DNS catches up.
- **The old server's copy is kept** until you remove it. Nothing is deleted by itself.
- **Stop** ends a move at any step before the switch: the old server's quiet time ends and nothing changes where the app runs.
- **If the quiet time ends after the switch** (rare: someone ended it by hand on the old server, or a Redis part restarted), the app is stopped on both servers and the owners are asked to keep the copy on the new server. Nothing is deleted on either server.
- An environment with a managed MariaDB or MySQL database cannot be moved yet.

### Known
- Staying on the old server after an interrupted switch ("Keep A") is not offered yet ([#1470](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1470)). The new server's copy has all the databases' data; at most a cache's or a session store's last writes are not in it.

No migrations.

## [1.9.0] - 2026-12-06

MySQL and MariaDB backups you can restore, managed MariaDB and MySQL databases (first steps), and two Compose improvements: variables in commands, and schedules. Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **Update every server's helper** before you rely on the new backups. A MySQL or MariaDB app part on an older helper is still backed up by copying its files, and its backups say so.
- **Managed MariaDB and MySQL need 1.9.0 helpers** on the server that runs them.

### Backups of MySQL and MariaDB app parts
- **A MySQL or MariaDB app part is dumped before its files are copied** ([#1428](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1428)), for example a WordPress site's database. The dump runs in one transaction inside the part's own container and is saved beside the files, so every restore point holds a whole copy. The password never leaves the container, and password files (`*_FILE`) are read.
- **Room is checked first,** from the databases' own sizes. When there is not enough, or the dump fails, the backup says what to do.
- **A part that was stopped** is copied as it is: its files are already whole.
- A backup's line says how the database was made safe: dumped, stopped, or (with an older helper) copied while it ran.

### Managed MariaDB and MySQL (first steps)
- **Stackstead can run MariaDB (12.3 or 11.8) and MySQL (8.4) as databases** ([#96](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/96)), like PostgreSQL: on the private network only, with options set from the line and the memory.
- **Each linked app gets its own user and database,** and sees only its own. The root password is kept in a file, never in the environment, and root cannot sign in from the network.
- **Apps get their variables:** `DATABASE_URL`, `MYSQL_*`, and `WORDPRESS_DB_*` or Laravel's `DB_*` where the app uses them.
- **Backups are dumps that are counted** (tables, views, routines, triggers, events) and **a restore checks them:** it loads into a fresh copy, makes your apps' users again and reads every table.
- **A single stored value can be at most 16 MB.** The database refuses a larger one with its own error. This is what lets every backup load again. MySQL's own default is 64 MB, so an app that keeps larger files in the database must keep them elsewhere.
- **Not yet:** the dashboard (these databases are made through the API for now), importing an existing database, and version upgrades. Moving an app refuses an environment with one of them for now.

### Compose
- **Commands and entrypoints with variables or `$$`** ([#1427](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1427)) are kept as written and filled in at each deploy, as Compose does: `${VAR}`, `${VAR:-default}`, `${VAR:?message}` and the rest. `$$` becomes a plain `$`. A missing required variable stops the deploy and names it; secret values never appear in deploy logs.
- **`x-stackstead: schedule`** ([#1426](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1426)) makes a service a scheduled part: five-field cron in UTC, or a form like `every day at 03:00`.

### Fixed
- **A schedule with a date that never comes** (for example `0 0 30 2 *`, 30 February) was accepted and then ran every second; a check-in with one could stall the control server ([#1464](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1464)). It is now refused when set, and one already saved never runs. A part with one must have it corrected before its settings save again.

Migrations 00140 to 00141.

## [1.8.0] - 2026-12-06

Previews for pull requests, moving an app to another server, changing the backups' recovery key, turning off your own two-step sign-in, clearer alerts about memory and whole servers, and cleaning up volumes deploys leave behind. Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **Update every server's helper.** Previews, moving an app, the out-of-memory alerts and the volume clean-up need 1.8.0 helpers; an older helper says so where it is needed.
- **Previews need Docker 26 or newer** on the server that runs them, and your workspace's own app domain (not sslip.io). A server without them refuses previews and says why.
- **Changing the recovery key needs the control server's own backup turned on** (Settings, This installation). Save the new kit when you are shown it: you upload it again before anything changes.

### Previews for pull requests
- **Every pull request gets its own copy of the app**, at `<part>-pr-<n>.<your app domain>`, behind a password and hidden from search engines ([#1306](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1306)). Turn them on per app in Settings, **Copies & previews**; the list is on Environments.
- **Pull requests from forks, bots and anyone outside your organisation** get none of the app's variables or secrets, and each new commit waits for an admin to **Allow** that exact commit.
- **A preview's code runs walled off** from the control server, your other apps and their databases, the cloud metadata address and Docker; it is built in its own builder, never in production's, and never pushed to your registry. A preview is never production and never gets a plain address.
- **Secrets reach previews only when you mark them** "In previews"; production's own secrets never can.
- **The pull request gets one comment** with its preview's state, edited in place; on a public repository it never names the app, the server or the password.

### Moving an app to another server
- **The groundwork for moving an app's copy to another server** ([#546](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/546)): the check before a move, the read-only quiet time on the old server, the copy and last copy, and the old server's own way out (`move end`). Nothing can start a move yet: the switch and the button come in the next release.

### Backups
- **Change the backups' recovery key** ([#251](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/251)), owners only, beside **Show recovery key**: every backup and restore point stays readable; the old key goes only after the control server's backup holds the new one.
- **Volumes deploys leave behind** ([#227](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/227)): an image's data folders are kept as named volumes, and a server's **Disk** lists volumes nothing uses, with Remove after a confirm that names each one and its size. Stackstead's own volumes, Swarm services' and a stopped part's data are never offered.
- **A staging copy never mounts production's volume** ([#1399](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1399)).

### Alerts
- **One alert when a whole server is down,** instead of one per app; it wakes you only if one of its apps would ([#298](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/298)).
- **Out-of-memory kills** name the app and part; a part or job hitting its own limit is never called a server outage ([#306](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/306)).
- **A copy whose memory keeps growing** is warned of before it is killed; daily and weekly curves don't count ([#308](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/308)).

### People
- **Turn off your own two-step sign-in** with your password and a current code; your other devices are signed out and the owners are told ([#36](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/36)).

### Known
- Moving an app has no button yet; it comes in the next release.
- A MariaDB or MySQL app part is backed up by copying its files while it runs (#1428); use a dump until managed MariaDB/MySQL comes.

Migrations 00120 to 00133.

## [1.7.0] - 2026-12-05

A second database in a PostgreSQL part, a database's Memory & CPU, Stop and Protect, production as a mark only an owner moves, what Stackstead itself uses on a server, more for deploy tokens, Add an app in its V7 shape, and a way to rehearse a control-server rebuild. Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **Update every server's helper.** A database's Stop and Start, a second database, what Stackstead uses on a server, and when security updates install need 1.7.0 helpers; an older helper says so where it is needed.
- **Production is now a stored mark, not a name.** Every app keeps the copy it has today as production (the copy named `production`, else its first copy), so nothing changes for anyone at the update. Moving it is owners only, with **Move production**, which lists what moves first.
- **No address that answers today stops answering.** Where an app's production copy is not named `production`, its current address is kept beside the plain one, and Activity says so once per app.
- **New databases are protected from deletion by default,** and existing ones are protected by the update. Turn Protect off in the database's Settings before deleting it with its app.

### Databases
- **A database's Memory & CPU, Stop and Start, and Protect from deletion** in its Settings ([#1034](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1034)).
- **A second database in a PostgreSQL part,** with its own address, backed up and restored with the part ([#733](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/733)). A restore that stops after its switch says which databases stay closed until you Undo or deploy again.

### Production and addresses
- **Production is a mark only an owner moves,** and every rule (alerts, notifications, terminals, the map, search, Deployments) reads the mark, not the copy's name ([#1348](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1348)).
- **The plain address follows production** ([#1351](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1351)). **Move production** lists the addresses, DNS records, certificates and own domains that move (including ones behind a proxy it cannot see through) and waits for your confirm. Address names stay with their part: production gets the plain name when it is free, else `<part>-<id>`, oldest app first.

### Servers and the control server
- **What Stackstead itself uses on a server** (the helper, Docker, the proxy, builds) on the server's page ([#781](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/781)).
- **The control server measures its own machine** like any server ([#827](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/827)).
- **The System block says when security updates install** ([#863](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/863)).
- **Rehearse a control-server rebuild on a spare machine** with `install-control.sh --rehearse-from`: it restores the newest backup there, checks it, and never starts the dashboard, the helper port or any loop, so nothing live is touched ([#1307](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1307), [#1316](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1316)).

### Deploy tokens (CI)
- **A deploy already running answers 409 `deploy_running`** with its id ([#1341](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1341)).
- **A token lists its target's recent deployments** ([#1339](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1339)) **and reads each part's health,** with secrets hidden ([#1340](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1340)).

### Add an app and deploys
- **Add an app in its V7 shape,** both steps and the first deploy; it offers only what is built.
- **Its address, what each part runs, and Cancel while it deploys** (Cancel removes an app that holds nothing yet) ([#1005](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1005)); **pick the Compose file it reads** ([#1127](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1127)); **share a variable every part sets the same** ([#1088](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1088)).
- **A Compose build `target:` is built:** each part builds its own stage ([#1296](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1296)).
- **The deploy log follows the build's own steps** ([#925](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/925)); deploy log lines written at the same moment are no longer lost.
- **Switching a part to an image offers the images your workflows push** ([#887](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/887)).
- **A deploy group's name and repository can be edited,** with its last check and the release step's part ([#947](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/947)).

### Dashboard
- **Certificates on Home,** and when the next one renews ([#862](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/862)).
- **Activity: the thing acted on in bold, and GitHub's mark** ([#860](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/860)); reading or downloading Stackstead's own logs is recorded.
- **The Restore page says what its settings are and what changes** ([#1098](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1098), [#1101](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1101)).
- **The app map's line from Visitors,** and lanes placed as drawn; an app with its own proxy shows the map at 1536 px ([#1090](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1090)).

### Fixed
- **Widening a secret to more parts needs an admin;** held webhook buffers grow as bytes arrive ([#1301](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1301)).
- **Restore errors never quote a row of the backup** ([#1316](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1316)).
- **A release step's warning shows in the deploy checks;** an image counts as the app's own only by its first namespace.

### Known
- **Previews for pull requests** ([#1306](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1306)): the groundwork is in this release, but previews cannot be turned on from the dashboard yet; they come in 1.8.0.
- Drawn times, the branch on a deploy line, and Logs' live stream come after 1.8.0.

Migrations 00100 to 00111.

## [1.6.1] - 2026-12-03

The last V7 pages, safer backups and restores, Add an app that reads real projects right, and Stackstead's own logs, disk use and Valkey. Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **Update every server's helper.** Stackstead's own logs, a server's disk page and Clear, Valkey, and the safer restores need 1.6.1 helpers; an older helper says so where it is needed.
- **If you typed the workspace's mail password into `SMTP_PASSWORD` to make mail work, remove it** (see the mail entry below); with it set, nothing is filled from the next deploy.
- **Changing a backup plan never lowers its keeps quietly any more:** a save that would remove restore points says how many and asks first.

### The new dashboard (V7), finished
- **An app's Settings** in the V7 shape: one rail, every group on one page ([#1250](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1250)).
- **An app's backups inside the app,** with Back up now and Restore from its Settings ([#1096](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1096)).
- **An alert's fix in place:** the choice and the button on Alerts and Home; it asks first, says what changes, and never deploys changes you were not shown ([#850](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/850)).
- **The assistant knows the page you are on** and can suggest a change for you to approve; it changes nothing itself ([#907](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/907)).

### Servers, databases and backups
- **Stackstead's own logs** (the control server's and each helper's) in the dashboard, with Find, Live and download, secrets hidden ([#880](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/880)).
- **What fills a server's disk, and Clear** what nothing uses: images only, never volumes, admins only, asked first ([#845](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/845)).
- **Valkey** as a database Stackstead runs, beside Redis ([#864](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/864)).
- **More backup schedules** (every few hours, twice a day, chosen days, weekly, monthly) with keeps that fit them ([#987](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/987)), and **keeps are never lowered without asking** ([#1271](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1271)).
- **A restore keeps the app's own database roles and table owners,** and says before Apply when it cannot ([#808](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/808), [#1268](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1268)).
- **A restore no longer writes a second copy of the database into Docker's log,** and a stalled restore ends on time ([#1290](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1290)).
- **Restore points that are gone from the storage are no longer offered,** including ones removed before 1.6.0 ([#1217](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1217), [#1223](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1223)).

### Add an app: CI-built images
- **When every part runs an image your own CI builds** (for example `ghcr.io/<you>/app`), Add an app adds no part built from the repository; any other image beside a Dockerfile keeps that part, as before ([#1294](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1294)).

### Known
- The Restore page's settings wording (#1098, #1101) and the app map's line from Visitors (#1090) come in a later release.

### Added
- **A part can start only once others are healthy** ([#881](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/881)). A Compose file's `depends_on` with `condition: service_healthy` is read as **Start after** (in a part's Settings, Health & restarts, where it can also be set by hand). When they deploy together, the part's new copies start only once those parts' new copies pass their health check; in an app's deploy, the parts it waits for deploy first. If one never gets healthy, the part does not start, and the deploy says which part it waited for. Parts that wait for each other are refused at the checks. A plain `depends_on`, and one on a database Stackstead runs (which is healthy before any part starts), orders nothing as before.
- **Add an app sets the release step.** It shows a **Release step** before Deploy: the one your Compose file names (`x-stackstead: release-step`), or one it suggests when it finds migrations (Prisma, Rails, Django, Laravel, a `migrate` script, or a Compose service or command that migrates). Change or clear it there; it is saved on the app's deploy group, and the first deploy runs it once, after the databases start and before the app's parts. Before, nothing set it, so an app's tables were never made ([#1195](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1195)). A Compose service that only migrates is left out while its command is the release step; clear or change the step and it is made as before. Commands that undo or reset (a rollback, `migrate dev`, `db push`) are never suggested.

### Fixed
- **After you add a domain, the record to add is the right one** ([#858](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/858)). A CNAME points at the app's Stackstead address (it pointed at the new domain itself when you made it the main address); a bare domain, including ones like example.co.uk, takes an A record, or an AAAA record on an IPv6 server; while the server's address is not known, it says so instead of a blank value. A domain in a Cloudflare zone Stackstead manages says Stackstead makes the record. A domain that points somewhere else stops the checking and says where it points.
- **A domain added again after you had removed its DNS record at Cloudflare is a new address:** it gets its record and no longer says "You removed this record". With several Cloudflare tokens, a name is managed through the token with the closest zone. Large webhook deliveries for one app no longer keep another app's out ([#1249](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1249)).
- **The workspace's mail reaches apps that read `SMTP_PASSWORD`, `EMAIL_FROM` or `MAIL_FROM`** ([#716](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/716)). With **Use the workspace's mail** on, a Node app (or one whose framework is not known) also gets `SMTP_PASSWORD` (the password, as a secret) and `EMAIL_FROM` and `MAIL_FROM` (the sender). Before, an app reading those names got no password or sender and sent nothing, with no error. An app that sets `SMTP_PASSWORD` itself gets nothing filled, as with any other mail login of its own; one that sets its own `EMAIL_FROM` or `MAIL_FROM` keeps that sender (the switch says so) and gets the rest. An app that sets a mail server or login under another common name (`SMTP_SERVER`, `SMTP_USERNAME`, `EMAIL_HOST`, `EMAIL_HOST_PASSWORD`, `MAIL_SERVER`, `MAILER_DSN`, `MAIL_URL` and the like) now gets nothing filled either, so the workspace's password never goes beside a server of its own; the app's Stackstead way page offers to remove them. **If you typed the workspace's password into `SMTP_PASSWORD` yourself to work around this, remove it**: with it set, nothing is filled from the next deploy. **Use the workspace's mail** on the Stackstead way page now also removes the part's own `EMAIL_FROM` and `MAIL_FROM`, so it sends as the workspace. Takes effect at each app's next deploy. A value **Add an app** copied from the repository's `.env.example` is not the app's own: it never stops the fill, and a mail server or login copied that way (`MAIL_SERVER`, `EMAIL_HOST_USER`) is left empty while the workspace's mail is filled, so the password never goes to the example's server. When a deploy of a part with the switch on would fill none of what its last deploy filled, because the part now sets one of those names itself, the deploy dialog and the deploy log say so and name it, and the part gets a **Mail stopped** alert; **Use the workspace's mail** on the app's Stackstead way page removes it (offered now to parts with the switch on as well), and the workspace's mail is filled at the very next deploy. **Keep** turns the switch off. A shared `EMAIL_FROM` or `MAIL_FROM` is not removed by Use: the offer now says it stays and the part sends from it unless you remove it from the environment.
- **A staging copy, or a deleted app brought back, keeps which database is `DATABASE_URL`** ([#1257](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1257)). With two databases of one engine, the first linked keeps `DATABASE_URL` and the other its named address; the copy linked them all at once, so the one first by name took `DATABASE_URL` instead. Copies now keep when each link was made, and a revived app links them again in the same order.
- **Compose settings written with a variable: the edge cases** ([#1238](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1238)). `*_MEMORY_LIMIT`, `*_MEM_LIMIT` and `*_CPU_LIMIT` names follow the variable like any other, instead of keeping the file's default for good. One variable with different defaults in two services is left unset on Add an app, so each keeps its own, and the page says so. `${NAME:-}` is not asked for. A default that cannot be read (`shm_size: ${S:-lots}`) is asked for, and setting it later sets the setting. A variable set but empty is refused at checks, as Compose refuses it, instead of quietly keeping the default; a memory limit is at most 4 TB. The checks' reason no longer ends in two periods.
- **Add an app says when a Compose file is a local development setup** ([#1270](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1270)). A database that publishes its port, the source mounted over the app (`./:/app`), a `test` or `dev` profile, or a mail catcher like MailHog give an amber note that names what was seen. A `docker-compose.override.yml` is said not applied. A production Compose file whose services all have an image or a build (the app built here, a managed database outside) is read, never taken for an override of the development file.
- **A Compose file's services that are only in a profile are left out** ([#1270](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1270)), as `docker compose up` does, unless a service that runs needs one; the report names them. Before, a `test` profile's database was deployed with the app.
- **A service in a profile can be kept on Add an app** ([#1278](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1278)). A production part only in a profile (a `worker` with `profiles: [prod]`) was dropped with only a note; it is now listed under **Only in a profile**, with a switch to keep it. Kept, it is made as it was read (a database is run by Stackstead), the services it needs are kept with it, and the values it calls required are asked for. What the import report says of such a service holds only if it is kept, and a build `target` is said, since Stackstead builds the Dockerfile's last stage. The profiles your repository's `.env` names in `COMPOSE_PROFILES` start, as `docker compose` starts them. A service a running one needs through `links`, `network_mode: service:x` or `volumes_from` starts with it, as through `depends_on`. A database's published port written without a target is said as "publishes a port".
- **The release step Add an app suggests runs in the right part's image** ([#1267](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1267)). With migrations in one part's folder (`api/prisma/migrations`), the step ran in the first part built from the repository, which may not have them; it now runs in that folder's part, saved on the deploy group (kept when the part is renamed, and in copies), and the page names it. Migrations in two folders are said. A development-only command is no longer suggested (`npm run migrate:dev`, `migrate:seed`, `drizzle-kit push`). A step taken from a Compose command keeps a `cd` before it, sets a leading `NAME=value` with `env` instead of running it as the program, and is no longer cut at a `;` or `&&` inside quotes. A workspace's lockfile at the repository's top picks pnpm, Yarn or Bun.
- **Add an app picks the right Compose file** ([#1144](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1144)). A production file it could not read no longer says "the Dockerfile was used instead" when it read the development file: it names the file it read. A production file that only changes the other's services (an override, used with `-f docker-compose.yml -f docker-compose.prod.yml`) is no longer read alone, which dropped the database: the base file is read, and you are told the override's changes are not applied. A production file holding only databases gives way to a file that builds the app.
- **A deploy group's release step runs in the image built from your repository,** not in a ready-made image of the same group, such as an app's MinIO, which has none of the app's tools ([#1195](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1195)).
- **On an app's first deploy, a new database starts, and is healthy, just before the release step,** which needs it to make the tables, and no snapshot is taken of a database that was never deployed and so holds nothing ([#1195](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1195)).
- **A release step with quotes in it** (`sh -c "a && b"`) keeps them when shown and saved again in Settings, Deploy behaviour ([#1195](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1195)).
- **A staging or preview copy, and a deleted app brought back, keep what each variable means.** A value filled in at deploy (such as one that uses another variable) is filled in in the copy too, from the copy's own values, instead of being kept as the typed text; a value Add an app made for the app's parts stays the app's, so a part added later reads it without asking ([#1225](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1225)). A secret that only points at other values, such as an app's `DATABASE_URL` that points at its database's address, is copied as that link, so a staging copy reads its own database instead of asking you for the address; a secret with any text of its own is still left for you to set. A value limited to parts that no longer exist is not copied, instead of becoming every part's. Copies made before this update, and apps deleted before it, keep their values as typed.
- **Only values Add an app made keep the app's mark** ([#1249](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1249)). The 1.6.0 update marked every shared value limited to exactly the parts Add an app made, including ones made by hand later; it now checks when each value was made, from its id, and takes the mark off a value made later by hand (or one whose id holds no time), so a part added to the app no longer reads it without being asked.
- **A part that leaves its app's group says which of the app's values it still reads** ([#1249](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1249)). A value limited to that part alone stays with it, since an empty list would give it to every part; the page and Activity now say so and point to Variables.
- **Staging a shared value says which parts see it.** The note said "for every service"; it now says the parts that read it see it after the next deploy ([#1249](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1249)).
- **A signed GitHub webhook for a large release deploys** ([#1249](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1249)). A release with several hundred assets, or a package with a long README, passed the 1 MB limit and was refused. A signed GitHub delivery is now read up to 25 MB, GitHub's own limit, and only after its signature has the right form and the app has a webhook secret. GitLab deliveries keep the 1 MB limit.
- **One failed call to Cloudflare no longer shows an address's DNS record as failed** ([#1249](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1249)). Stackstead tries again on its next check, a few minutes later, and says so only when a second call in a row fails. An app's address under your app domain no longer falls back to its sslip.io address after one passing Cloudflare error.
- **A finished deploy no longer ends on a step named only "moment"** ([#1201](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1201)). The step is called **Name a restore point**, with the database under it, comes before the release step, shows as skipped with why (for example until the database's first base backup), and a finished deploy opens on the last step that ran.

### Changed
- **A DNS record you delete at Cloudflare stays deleted** ([#1249](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1249)). Stackstead stops managing it, says so on the address and in Activity (*You removed this record at Cloudflare, so Stackstead stopped managing it.*), and offers **Add it back** on the address. An app address's record that Cloudflare refused is still made by the next check. This replaces the 1.6.0 Known line below.
- **Servers can reach the control server through its IP address as a last resort** ([#965](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/965)). If your own domain stops reaching the control server and sslip.io's DNS is down too, helpers connect to the IP address the installation was set up with, on the helper port, and the server's page says they are on a last resort. Nothing to do: helpers learn it the next time they connect. An installation whose helper address was set by hand (STACKSTEAD_HELPER_PUBLIC_URL) is left as it is.

## [1.6.0] - 2026-12-03

The new dashboard (V7): the same look, with every page rebuilt for space and flow. Alongside it, the fixes from Telema's and biobele's tests: variables that mean what they say, backups that are only offered when they can be restored, safer addresses and DNS, and signed deploy webhooks. Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **Update every server's helper before using Files.** The Files tab changes nothing on a server whose helper is older than 1.6.0; it says so and asks you to update ([#1228](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1228)).
- **Some apps' shared variables stay shared with every part** ([#1224](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1224), [#1244](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1244)). Add an app now limits the variables it saves to the app's own parts, and the update does the same for apps it made before, except: apps with a part renamed since, staging or preview copies made earlier, restored deleted apps, and variables added by hand in the first minutes after Add an app. Their variables are left shared with every part. To limit one, open it in Variables and choose the parts it is for.
- **Compose sizes and limits written with a variable** (`mem_limit: ${WORKER_MEMORY:-3g}`) become changeable per environment only for apps added from now on. For an app added before 1.6.0, import its Compose file again ([#1237](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1237)).
- **Restore points that are gone are marked so.** Stackstead now checks every backup storage against what it really holds, and a restore point that is no longer there is no longer offered. If you moved a storage to a new bucket before 1.6.0, its older points are marked gone in the current one: true, since they cannot be restored from there, and undone by itself if they show up again. Their data may still be in the old bucket ([#1220](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1220), [#1226](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1226), [#1235](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1235)).
- **Deploy webhooks: switch to the signed form.** Webhook addresses with the token in them still work, and the token's page now marks them and shows the steps to switch to a signed webhook ([#1210](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1210)).

### The new dashboard (V7)
- **Rebuilt:** the sidebar and frame, Home, the lists (Servers, Apps, Activity, Deployments, Alerts, Backups), a server and the control server with their Terminal and Settings, workspace Addresses and Settings, and an app's Overview, Deployments, Logs, Metrics, Variables, Addresses, Terminal and Files ([#1165](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1165), [#1175](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1175), [#1176](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1176), [#1178](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1178), [#1182](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1182), [#1187](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1187), [#1191](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1191), [#1192](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1192), [#1193](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1193), [#1198](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1198), [#1200](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1200), [#1227](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1227), [#1228](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1228), [#1239](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1239), [#1240](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1240)). An app's Settings tab keeps its earlier look for now; its V7 version comes in 1.6.1.
- **An app's Domains tab is now Addresses,** with the addresses inside the server (how its parts reach each other) beside the public ones.
- **Files:** browse, open, edit, upload and download an app's files. Nothing is ever replaced without asking, a save is refused if the file changed since you opened it, uploads have a size limit and a free-space check, and viewers see the list only ([#1228](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1228)).
- **What is not built is not shown:** no more "Coming soon" anywhere ([#1194](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1194)).

### Addresses and DNS
- **One main address per app; the others redirect to it** ([#1164](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1164)).
- **An app's password covers every address that shows it,** unless you make an address public on purpose, and an address with a password is reached over HTTPS only ([#1177](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1177), [#1183](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1183), [#1186](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1186)).
- **DNS records move only while Stackstead still owns them;** a record you changed at Cloudflare is left alone and the dashboard says so; a move between IPv4 and IPv6 keeps Cloudflare's proxy setting ([#1205](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1205), [#1248](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1248)).

### Variables and Add an app
- **A part added to an app reads the app's shared variables** ([#1243](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1243), [#1246](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1246)). Add a part (and a Compose import into the app's deploy group) puts the part in the app's group, and it reads the variables Add an app saved, from its next deploy. A variable you limited to other parts yourself is not given to it: the dashboard names it and you choose. Leaving the group takes the part off them.
- **A worker gets its app's address,** never another app's ([#1215](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1215), [#1221](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1221), [#1224](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1224)).
- **A reference you type in the dashboard is filled in at deploy,** a saved value keeps its meaning when you edit it, and a pasted secret is kept exactly as typed ([#1214](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1214), [#1221](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1221)).
- **Compose files:** a size, limit or time written with a variable (`${NAME:-default}`) is read, changeable per environment, and a missing limit is said plainly; required variables (`${NAME:?}`) are kept ([#1203](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1203), [#1233](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1233), [#1237](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1237)); a required name is asked for whatever names beside it hold ([#1202](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1202)).

### Backups
- **A deleted app's backups are kept 30 days,** or deleted at once if you choose ([#1168](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1168), [#1213](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1213)).
- **Restore points retention removed are no longer offered** ([#1206](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1206), [#1208](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1208), [#1211](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1211)).

### Security
- **Signed deploy webhooks** (GitHub's signature, GitLab's token); an unsigned request is refused before it is read ([#1210](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1210), [#1248](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1248)).
- **A slow stream no longer stalls a server's helper connection,** and the helper's connection limits say why they refuse ([#1167](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1167), [#1171](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1171)).

### Also fixed
- **Deploys say why a copy that never answered its health check was stopped** ([#1162](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1162), [#1180](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1180)).
- **Logs:** an app's own-name secrets stay readable, and the log follow-ups from 1.5.8 ([#1163](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1163)).
- **The parts map names the real reason,** and only a part whose own start failed shows as failed ([#1212](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1212), [#1222](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1222)).
- **The changes bar shows only on its own app's pages** ([#1207](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1207)).

### Known
- **A DNS record you delete at Cloudflare for an address Stackstead tracks is made again within about five minutes,** and Activity says so. To take an address offline, remove it in Stackstead. A change you make to a record is still left alone. Changed in 1.6.1: a deleted record stays deleted.
- **An app's Settings tab** keeps its earlier look until 1.6.1.

## [1.5.8] - 2026-11-30

Fixes from Telema's live test (deploy, backup, restore) and the reviews that followed: what goes live is what you saw waiting, restores and backups you can trust by hand, server connections that stay up, and more security fixes. Update with the **Update** button; helpers update themselves. Read **Before you update** first.

### Before you update
- **A container registry on a private network is now refused** ([#1115](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1115)), even with a saved login, so a check can't be used to reach the control server's own network. If you pull images from a registry inside your own network, set `STACKSTEAD_REGISTRY_ALLOW_PRIVATE=1` on the control server.
- **The sign-in API answers `mfaRequired`, not `mfa_required`** ([#1132](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1132)). The dashboard and the `stackstead` command are updated; only your own scripts that sign in with two-step codes need the new name.

### Fixed: what goes live
- **A database's version is never unpinned by a change nobody made** ([#1108](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1108)). A dashboard deploy left a database's tag as `8` while it ran `8@sha256:…`, so a change from the exact image to a moving tag appeared waiting by itself and blocked restores. Changes already left that way stop showing as waiting.
- **A waiting change shows at once** ([#1109](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1109)): the bar no longer says your last changes are live while a new one waits, and Deploy shows the count.
- **A restore waits for every change it would carry live** ([#1119](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1119), [#1149](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1149)): Apply lists the changes waiting on the parts it restores and on shared variables, with Review and Discard, and looks again just before it changes anything.
- **A variable that refers to itself gets its default** ([#1103](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1103)), as Docker Compose does: `${BETTER_AUTH_URL:-http://localhost:3000}` no longer reaches the app as that text.
- **Variables**: values wrap beside notes, a new variable can be removed, Undo works on a part never deployed ([#1131](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1131)).

### Fixed: backups and restores
- **The bucket says which folder is which app** ([#1114](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1114), [#1150](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1150)): a README and contents.json beside your backups name every app and part and give the commands to restore each by hand, without Stackstead. Redis steps match how Stackstead runs it, PostgreSQL steps use the right data folder for its version, going back to a second picks the right base backup, and a deleted app stays named while its restore points are kept.
- **Back up now shows it is running and when it is done**, and cannot start twice ([#1125](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1125)).
- **Redis restore tests count keys in every database** ([#1129](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1129)), and a cache that was really empty when it was backed up passes ([#1151](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1151)).

### Fixed: servers stay connected
- **A busy server is no longer taken for a dead one** ([#1133](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1133), [#1147](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1147)). Dead connections (a network gone quiet) are noticed and dropped; one that is only busy (an image copy, a slow database) stays.
- **The helper no longer crashes on a log line of a particular length** ([#1146](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1146)).
- **A slow or cancelled Files download never holds up its server** ([#1111](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1111), [#1148](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1148)); a cancelled one stops on the server too.
- **Huge output lines, big build logs and log searches of long lines no longer drop a server's connection** ([#1123](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1123), [#1152](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1152), [#1153](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1153)).
- **The database sign-in check works again**, so the false "Cannot sign in to its database" alerts stop ([#1104](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1104)).

### Security
- **Sign-in and sessions**: the client address is taken from X-Forwarded-For only from proxies you name in `STACKSTEAD_TRUSTED_PROXIES` (with TLS off for now; behind Cloudflare's proxy is next, [#44](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/44)) ([#1113](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1113)); cookies stay Secure behind an HTTPS proxy ([#1121](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1121)); hardening from the sign-in review ([#1128](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1128)); sign-ins on setup and invitations are recorded ([#1132](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1132)).
- **A line cut at its length limit no longer shows the start of a secret** ([#1154](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1154)).
- **DNS records follow what really happened** ([#1117](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1117), [#1155](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1155)): a failed domain add leaves Cloudflare as it was; a server's new address (IPv4 or IPv6) moves only the records Stackstead set, never one you changed, and never leaves one on the old address.
- **The deploy webhook takes its token in the Authorization header first** ([#1116](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1116)); the `?t=` address form stays for tools that can't send headers.
- **A person's four database tunnels can't be exceeded by opening several at once** ([#1134](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1134)).

### Also fixed
- **Add an app reads a production Compose file** (`docker-compose.prod.yml`) and says which file it used ([#1105](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1105)).
- **Deploy logs**: no flicker while parts start side by side, never open on a step that has not started, and show your own time ([#1106](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1106), [#1118](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1118)).
- **Start and check** no longer suggests a port from an app that keeps crashing, and shows its last output first ([#1120](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1120)).
- **Settings**: the section list never scrolls sideways ([#1107](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1107)).

## [1.5.7] - 2026-11-30

Security fixes, and the bug fixes from the 2026-11-30 issue triage. Update with the **Update** button; helpers update themselves. Read **Before you update** first: two changes may need a minute of your time.

### Before you update
- **Webhook addresses take only deploy tokens** ([#1066](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1066)). A deploy webhook with `?t=` in its address now works only with a deploy token. If one of yours uses a personal token there, it gets "401": make a deploy token for that app (Settings, API tokens) and put it in the address, or send the personal token in the `Authorization` header instead.
- **Check members limited to some projects** ([#1071](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1071)). Before this release, a member limited to some projects saw every project once all of theirs were deleted. From now on they see none. If you deleted such a member's projects earlier, open **People** and check which projects they're given.

### Security
- **Helpers renew their own certificates** ([#1067](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1067)). A helper's certificate lasts 90 days. Each helper now asks for a new one 30 days before it ends, over its connection; before, a helper went offline when it expired. Nothing to do.
- **A limited member never sees every project** ([#1071](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1071)), see above.
- **Resetting a password or two-step sign-in ends the person's tokens** ([#1072](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1072)). Their personal and AI-client tokens end, and so do other password links not yet used. Deploy tokens keep working; Activity says to revoke them too if they may be known.
- **Sign-in is limited per address** ([#1073](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1073)). At most 60 sign-ins or password requests per 15 minutes from one address (IPv6: one /64 network), whatever the email, and at most 4 passwords checked at once. Too many at once answers "busy, try again".
- **A database's own password can't be changed through its variables** ([#1074](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1074)). The variables Stackstead makes for a database are read-only for everyone, and the rest of a database's variables need an admin. Shared variables no longer reach databases.
- **Database tunnels close when access ends** ([#1075](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1075)). An open `stackstead db connect` closes within a minute once its token or session ends, the person leaves the workspace, loses the project, or loses tunnel access.
- **Each workspace keeps its own DNS-01 certificates and keys** ([#1076](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1076)). Two workspaces asking for the same name could get the same certificate and key. Each workspace gets a fresh certificate at its next renewal.
- **A slow tunnel never holds up its server** ([#1079](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1079)). A computer that stopped reading a database tunnel froze everything else from that server (deploys, logs, terminals). Each tunnel now slows down on its own. While helpers are still updating, a very large download through a tunnel may stop with "the computer is not reading fast enough"; open it again once the helper is on 1.5.7.
- **Only a server sent an update can report on it** ([#1080](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1080)). Any helper could stop helper updates for the whole installation. Now a server that can't update is skipped and shown on **Servers**, **Helper updates**; a second one stops the rollout until you resume it.
- **Removed servers lose their DNS records, and unused certificates are deleted** ([#1081](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1081)). A record left pointing at an address someone else reuses could let them serve your name. A removed domain's certificate, or an old app domain's, is no longer renewed or sent to your servers.
- **The helper install script checks the control server's certificate first** ([#1068](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1068)), against the fingerprint in the install command, before it downloads anything. Running it again is safe.
- **The AI-client (MCP) error text no longer repeats what the client sent** ([#1069](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1069)).

### Fixed
- **The first deploy shows the running step's log**, and database deploys name their part, such as "PostgreSQL 18" ([#1056](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1056)).
- **Long log lines wrap** by default; **Wrap: off** keeps one line per entry ([#1057](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1057)).
- **A new app's Overview has no false alerts** ([#1059](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1059)): "No restore test passed" waits 35 days from the first backup, parts that keep no data don't get it, and copies Stackstead stops itself no longer count as "keeps stopping".
- **A server that apps still run on can't be removed** ([#1063](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1063)); the message names them and says what to do.
- **Moving in from Compose or Dokploy** ([#1064](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1064)): parts are checked before they're made; importing again keeps what you set in Stackstead; an unchanged secret is not reported as changed; a database from another environment gets a note.
- **Dashboard fixes** ([#1065](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1065)): the updates source uses Cloudflare's own names; adding a GitHub account opens in a new tab; **What changes?** shows the release notes in place; the deploy panel's loading and running states.
- **A slow container registry delays only its own apps' update checks** ([#1066](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1066)).
- **The assistant counts what it spends correctly** ([#1069](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1069)): retries and stopped answers are counted, failed calls are not, a stopped answer stays in the conversation, and the monthly cap alert ends when the month does.

## [1.5.6] - 2026-11-30

One fix, from Telema's real test. Update with the **Update** button; helpers update themselves. Nothing to do by hand.

### Fixed
- **The Deploy button works for apps built from Git** ([#1053](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1053)). The check before a deploy looked up a part built from Git as if it were a downloaded image with an empty name, and blocked the deploy with **":" is not an image name**. Add an app's first deploy skipped that check, so it showed only on the next deploy.

### Docs
- **Make your app ready** says how to name an app's parts: by their role, without the app's name, with databases named by their engine, and with addresses taken from variables.

## [1.5.5] - 2026-11-30

Fixes from the first app deployed in the real test (Telema: a web part and a worker built from one repository, with PostgreSQL and Redis). Update with the **Update** button; helpers update themselves. Nothing to do by hand.

### Fixed
- **A part that shares another's build starts from the image that build made** ([#1046](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1046)). A web part and a worker built from the same Dockerfile and commit are built once. The second was started under an image name of its own that was never built, so it failed with "pull access denied for stackstead/...".
- **Add an app's first deploy is no longer refused as overlapping its own database** ([#1045](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1045)). The app's deploy starts its new linked databases itself. Add an app started them a second time, and the app's deploy was refused with "A deploy of postgres is already running".
- **A Compose file's own database address gives way to the database Stackstead runs** ([#1047](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1047)). A development `DATABASE_URL` such as `postgresql://app:app@postgres/app` won over the link's address, and the app signed in as a user the database doesn't have. `REDIS_URL` and their aliases are covered too.
- **An app's Deployments tab no longer crashes** with "E.find is not a function" once the app has deploys ([#1048](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1048)).

### Docs
- **Make your app ready** says how an app declares its variables (`.env.example`, and `${NAME:?why}` in Compose for the ones it can't start without). It also says how to write database changes that never break the version still serving: add first and remove later, and don't lock a big table.

### If you added an app on 1.5.4
- If its Compose file set `DATABASE_URL` or `REDIS_URL`, open the app's **Variables** and remove them from its parts (they are marked as replacing Stackstead's), then deploy again. New apps don't get them.

### Known issues
- On a new app, Overview shows too many alerts: a restore-test alert on parts made minutes ago and on parts that keep no data, and "Keeps stopping" on databases that are running ([#1042](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1042)).
- On Add an app, the changes bar of another app offers its own Deploy ([#1042](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1042)).
- Deleting a whole app still removes its backups from Stackstead ([#1031](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1031)).

## [1.5.4] - 2026-11-30

Settings with a place for everything, and safer deletes. Update with the **Update** button; helpers update themselves. Nothing to do by hand.

### Changed
- **An app's Settings has the part picker** ([#1025](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1025)), the same as Variables, Deployments and Logs. **The app** holds what the whole app shares (General, Code & build, Deploy behaviour, Backups, Notifications, Its parts and one Delete). Each part holds only its own settings. Search and "Only what I changed" look at every part at once, and a part's change says its part's name. Nothing is "Coming soon" any more.
- **The Stackstead way is a card on Overview, not a tab** ([#1033](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1033)). The card shows what is next, and its old address still opens the page.
- **Where backups are kept** lists each storage as a row that fits the side panel ([#1036](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1036)).

### Fixed
- **A part that keeps data is deleted only with its app** ([#1030](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1030)). This covers a database, a part with volumes, and a part whose data has backups, from the dashboard and the API. Deleting one on its own would also remove its backups from Stackstead.
- **A part built from other code keeps its own Code & build** ([#1030](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/1030)), and an alert's link to it opens that part.
- **An app whose first deploy failed says "First deploy failed"** in red, not "Not deployed yet" ([#1026](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1026), [#1032](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1032)).
- **One Delete in an app's Danger zone**, whatever its parts are called ([#1018](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1018)).
- **Add an app** ([#1014](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1014)):
  - A data store behind nginx stays private.
  - The address goes to the part that gets visitors.
  - It prefers a server that can build.
- **Builds off** ([#1014](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1014)): an unreadable setting counts as off, so nothing is built on a server meant not to build.
- **Versions show short everywhere**, and an image deploy is named by its tag ([#1014](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1014)).
- **A database's unsent changes are tracked more safely** ([#1002](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1002), [#1024](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1024)):
  - A gap is always recorded on the right history, even when two happen at the same moment or the helper restarts.
  - An old timeline gets its full grace again after being listed again.
  - The helper's record no longer grows forever.
- **Storage:** a bucket rule check that cannot read the rules says why. For Cloudflare R2 it says where to look, and an empty region now signs as `auto` ([#1036](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1036)).
- **Stopped copies:** one crashing part can no longer hide the others' last lines, and a copy dropped for unreadable secrets is logged ([#1026](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1026), [#1032](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1032)).

### Known issues
- **Deleting a whole app still removes its backups from Stackstead.** The files stay in your bucket. Keeping them restorable for 30 days, with the choice in the delete dialog, is [#1031](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1031).
- A database's Memory & CPU, Stop and Protect are not in its settings yet ([#1034](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1034)).

## [1.5.3] - 2026-11-29

Your data first: backups that restore, changes that are never lost, and a control server you can rebuild. Update with the **Update** button; helpers update themselves. Nothing to do by hand.

### Added
- **Rebuild a lost control server from its own backup** ([#782](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/782)). On a new server, `install-control.sh --restore-from <kit>` puts back the newest hourly backup (database and data folder from the same hour). It never runs over an installation in use, checks the kit's master key before touching the database, and loads the database all at once or not at all. The rebuilt control server takes its own address and starts with its own backup off, so a rehearsal never writes into your real backup history. See the new guide, **Rebuild the control server**.
- **Settings warns when a lost control server couldn't be rebuilt** ([#782](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/782)): the dashboard uses an address made from the server's IP (your servers couldn't find a rebuilt one), or Stackstead's own backup is not set, late or failing.
- **The storage test warns about bucket rules that would break backups** ([#777](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/777)): a rule that expires, deletes or archives (Glacier, Deep Archive) objects under `stackstead/`.
- **A stopped copy's last lines are kept for 7 days** ([#960](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/960)), so a crash can be read after the copy is gone, with secrets masked.
- **Builds can be turned off per server** ([#780](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/780)), freeing BuildKit's memory on a small server; an app that builds from Git there is told to build elsewhere.
- **Restore: untick a part at Apply** to keep its live data, and **stop a restore while it prepares** ([#866](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/866)).

### Fixed
- **A database's changes not yet sent to backup are never deleted** ([#941](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/941), [#995](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/995)): not when it's missing from a list for a moment, not when it's paused (as a major upgrade pauses the old one). Kept changes are watched by the disk guard, and an old timeline's are cleared after 6 hours with the gap recorded. Before, a hole could open silently in going back to any second.
- **Deleting an app removes it and its parts in one step** ([#627](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/627)), all or nothing, from the app's own Settings whatever parts it has.
- **A server's report about a stopped copy or a crash is kept only for parts it runs**, so a server can never write into another workspace's logs; a stopped copy's lines are read from the end of its log.
- **Add an app** ([#803](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/803)): optional keys no longer block the deploy, the Summary says what is really left, the Deploy button fits, and data stores like ClickHouse come in private with enough memory.
- **Two apps linked to one database at once both get their database user** ([#957](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/957)); also the build cache size, rollback labels for Git-built apps, `0.0.0.0` only kept where it belongs, and the installer's message when a download doesn't run.
- **A pinned database version reads as tag and short digest** ([#812](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/812)).

### Security
- containerd v2.4.2 and golang.org/x/crypto v0.59.0 ([#484](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/484)); Stackstead's code didn't reach either advisory.

### Known issues
- A few places still show a pinned version in full, and Add an app has small differences from its drawing; builds-off on small servers is suggested only in a tooltip ([#1014](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1014)).
- Rebuilding the control server is tested in code; rehearse it once on a spare server (the guide's last section).

## [1.5.2] - 2026-11-29

The pages the first real test (#878) found hard to read are rebuilt to their approved drawings, and the review of 1.5.1's fixes is done. Update with the **Update** button; helpers update themselves. Nothing to do by hand.

### Changed
- **An app's Variables is one list, each variable once** ([#900](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/900), [#975](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/975)), grouped as *Needs a value*, *Yours*, *Set by Stackstead* (with where each comes from) and *Kept from .env.example*. A variable goes to every part unless its line says otherwise ("Worker only"); a part's own value says it wins over the shared one. Change a value in place, **Remove** it (it asks first), **Undo** a change before it is deployed ([#970](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/970)), edit a part's values as **.env** text, or paste a whole `.env` into Add ([#969](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/969)). It warns when a value points at `localhost`, or when yours replaces one Stackstead sets. The databases' own settings are on their own pages.
- **An app's Deployments: one deploy, a result per part** ([#901](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/901), [#973](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/973)). Each deploy shows how each part did (live, kept its version, failed with its last lines), a deploy that worked for some parts says **Partly failed**, a rollback says what it went back to, and the live version is pinned first. **Cancel** a running deploy (it asks first). **Roll back** offers only versions that aren't live, says part by part what changes, and is only for developers and above. *What asked for a deploy* lists pushes, registry checks and people, with the parts.
- **An app's Logs: one layout for every part** ([#904](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/904), [#974](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/974)). Pick the part, the time (or Live), the level with counts; a chart of the lines; errors per part; **Pause**, **Around** a line, a **Link** to it, newest or oldest first, a line limit, **Copy**, and **Download** as `.log` or `.csv`. On a phone, each line still says which part wrote it.
- **The parts map no longer piles up when the page is narrow** ([#906](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/906), [#974](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/974)), as with the assistant open: parts sit in lanes (Internet, Runs its code, Keeps its data), and a narrow page or more than ten parts shows a list instead ("Reached from the internet · Reaches … · Used by …"). A **Map / List** switch is remembered. An outside part (files on R2) says what it is.
- **Changes waiting: a slim bar and a clear Review** ([#951](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/951), [#986](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/986)). Only your own changes count (not Add an app's set-up); an app never deployed says so. **Review** groups the changes by part, with **Undo**, and says what deploying does to each part and whether anything is built. **Deploy** hands the changes to that deploy: the bar follows it to "live", then goes; if it fails, it says so and nothing is lost.
- **One part picker** for Variables, Deployments and Logs: buttons for up to five parts, a menu grouped by what each part does beyond that.
- The deploy group panel, the *Where app comes from* panel, and every dialog's **Cancel** follow the drawing ([#885](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/885), [#891](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/891), [#886](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/886)). Leaving a deploy group asks first, and can be undone.

### Fixed
- **Servers' helpers move with the control server to its own domain** ([#882](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/882)). Before, helpers kept joining and staying connected through the install-time sslip.io address, so a free outside DNS service still stood between every server and the control server. Now, when you move the dashboard to your domain, the helper address moves with it (same port 7443, a certificate from Stackstead's own authority for the new name, the old name still valid). Connected helpers are told the new address, save it and keep the old one as a fallback until they have connected on the new one; a helper that cannot reach the new address keeps working through the old one and says so on its server's page. Add server uses the current address, and **Settings, Control server** shows both. Servers that never moved behave as before. After updating, each helper moves over the first time it connects to the updated control server. An address set by hand in `STACKSTEAD_HELPER_PUBLIC_URL` is not moved.
- **Never two deploys of the same part at once, whatever starts them** ([#926](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/926), [#956](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/956), [#977](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/977), [#988](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/988)): the dashboard, **Try again**, rollback, CI, a push and registry watching all take the same lock. What a person asks for is refused while another deploy of the part runs; a push or a new registry image waits its turn, including behind a whole app's deploy, so the newer image is the one left live.
- **Edit as .env gives back every value exactly** ([#989](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/989)). Saving it untouched no longer changes values with `\` or `"` in them (paths, JSON) or cuts a multi-line value (a key) to its first line. A pasted value that is a private key, an address with a password, or a long token is kept secret whatever its name.
- **A helper never loses its way back to the control server** ([#955](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/955)): it keeps the older addresses as a last resort, so a domain problem later (a proxy turned on, a changed record) doesn't cut servers off.
- **Rolling back reaches a part that left the deploy's group** ([#927](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/927)).
- **Add an app keeps `0.0.0.0`** as a default ([#928](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/928)).
- **The build cache size survives a helper restart** ([#929](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/929)).
- **Servers joined before 1.5.1 get the Redis setting** (`vm.overcommit_memory = 1`) by themselves ([#930](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/930)).
- **The "writing errors" alert clears** when the part is no longer watched, and **Try again** no longer shows a raw database error ([#931](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/931)).
- **A rollback is marked as one** in the deploy lists, and log times say they are UTC where they are ([#893](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/893)).
- **A database link made but not deployed yet shows** ([#898](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/898)), with Undo.
- **Versions read as tag and short digest**, and the app header shows the app's own version ([#890](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/890), [#884](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/884)).
- **The update log names both versions** ([#884](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/884)).

## [1.5.1] - 2026-11-29

Fixes from the first test on a real server with real apps (#878). Update with the **Update** button; helpers update themselves.

### Fixed
- **Compose files with a port written as a variable are read** ([#894](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/894)), such as `"${POSTGRES_HOST_PORT:-5432}:5432"`. Before, the whole file was refused and Add an app quietly fell back to one part, without the databases or workers. A published port is dropped with a note (Stackstead's proxy publishes the app); a file that still can't be read is shown in amber, with the full reason and the parts left out.
- **Add an app no longer keeps local values from `.env.example`** ([#899](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/899)). Addresses of `localhost` and stand-ins like `placeholder` become something to fill in, and a linked database's `DATABASE_URL` or `REDIS_URL` always wins over a copied one. A value you typed is never replaced.
- **Add an app no longer crashes on a repository without `.env.example`** ([#897](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/897)), and a page error no longer says the control server isn't answering.
- **Required variables are marked Needed** ([#895](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/895)), and filling one no longer skips the rest; Deploy waits until the required ones have a value.
- **A deploy takes along the new databases its parts are linked to** ([#902](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/902)), starting each and waiting until it's ready before the app starts.
- **A second deploy of the same parts is refused while one runs** ([#908](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/908)); deploys from CI or registry watching wait their turn.
- **A failed deploy shows the app's own last lines** ([#896](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/896)), secrets masked, in the deploy, its banner and Explain, not only "exit code 1".
- **A part with no health check that writes mostly errors turns amber** ([#905](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/905)) and raises an alert, instead of showing green.
- **Rolling back to a deploy from a group the part has left works** ([#892](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/892)), and registry watching keeps one "last checked" line instead of a row per check.
- **A new PostgreSQL archives its changes from the first start** ([#903](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/903)), so going back to any second works; databases already running get the missing folder on update.
- **Linked parts get their own database login on a new PostgreSQL** ([#909](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/909)): Stackstead waits for the database to be ready first. When it still can't, it says why, with **Try again**.
- **New servers are set up so Redis can save in the background** ([#888](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/888)) (`vm.overcommit_memory = 1`).
- **No more "broken pipe" errors in Docker's log every 90 seconds** ([#889](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/889)); the build cache is measured only after a build.

### Known issues
- Two deploys started at the very same moment can still both run ([#926](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/926)).
- Rolling back skips a part that left the deploy's group ([#927](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/927)).
- Add an app asks you to fill in `0.0.0.0` (as in `HOSTNAME=0.0.0.0`), which is right on a server: type it back ([#928](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/928)).
- Server Settings shows the build cache as 0 B after a helper restart, until the next build ([#929](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/929)).
- Servers joined before 1.5.1 don't get the Redis setting by themselves: run `sysctl -w vm.overcommit_memory=1` and add it to `/etc/sysctl.d/` ([#930](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/930)).
- The "writing errors" alert stays open after the part is stopped; **Try again** can show a raw database error ([#931](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/931)).

## [1.5.0] - 2026-11-28

The last four pages in the new design: every page of the dashboard now matches its drawing. Update with the **Update** button; helpers update themselves.

### Changed
- **Restore, step by step** ([#811](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/811)): Choose, Prepare, Check, Apply in a bar on top. The test copy's address, user and password (shown once, with Copy) and its checks; what comes back and what Apply changes, in words; once applied, Undo until the date it lapses. Discard now asks first.
- **Moving in from Dokploy**: your moves as a list with their state, then Connect (reading only). A move shows five steps in a bar, folds the finished ones, and ends in a report of what was kept, each graded.
- **Getting in**: sign in, the two-step code, forgot password, a new password, first setup and an invitation, without the card: the mark, one narrow column and this server's address. Errors show in a box on top. The code page says it goes on by itself, that you stay signed in 14 days, and offers **Not you?** An invitation shows the role you join as and what it can do.
- **Back from GitHub**, the page GitHub sends you to, in four endings: the app made (and what it asks GitHub for), an account added (the repositories it shares), waiting for an organisation's owner (checked every minute) and did not finish (the reason, and the other common reasons).

### Fixed
- **An app's Logs tab no longer crashes** when a search finds nothing ([#868](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/868)): the server sent "nothing" as null, not an empty list. It now sends empty lists, and the dashboard reads either.
- **No scrollbar inside Add a server's command box** ([#870](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/870)); a long command is cut short on the line, and Copy still copies all of it.

### Security
- **Back from GitHub uses a workspace from its address only when it is one of yours** ([#876](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/876)), so a made-up link cannot aim its requests elsewhere.

## [1.4.0] - 2026-11-28

The whole dashboard in the new design: every screen that has a drawing now matches it. Compose imports carry more over, and moving in from Dokploy copies a Compose stack's volumes. Update with the **Update** button; helpers update themselves.

### Changed
- **Every drawn screen matches the new design** ([#811](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/811)), each checked against its drawing at desktop and phone width: Home, Apps, Deployments, Servers, one server, Add a server, Backups, Alerts, Addresses, Activity and Settings, and an app's Overview and every tab. What you will notice most:
  - **An app's Settings is one page** for the whole app, not one per part. Code & build, health, addresses and deploys are the main part's; another part's settings follow, named for it; Parts & resources lists every part, databases included. Each part's own variables are on the **Variables** tab, and a domain's extra options (www, Cloudflare, a path, a password) under **More options** on the **Domains** tab.
  - **Domains**: a line per address with when its certificate renews and its upload limit as a switch (10 MB, 40 MB, 100 MB, 1 GB).
  - **Add a server** shows the command to run at once, and a new one when you change the name.
  - **Alerts** carry their level (Wake me, Tell me today, Just keep it).
  - **One server's page**: the chart under the figures, and what runs there as a line per app with its share of the server.
  - **Databases are named by engine and version** (PostgreSQL 18, Valkey 8) in Apps and Backups.
  - Every Settings page uses the drawing's layout, and switches are green when on.
- **The Logs tab opens onto the last hour of every part** ([#833](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/833)).
- **Add an app: a variable an app asks for can be left empty** ([#810](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/810)) with **Leave it empty**, when the app runs without it.

### Added
- **Compose files: the secrets a file asks for are made on import** ([#746](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/746)): a required variable whose name looks like a secret gets a new random value (`APP_KEY` as Laravel expects it). A value the environment already has is never replaced, and the plan never shows a value.
- **Compose files: `x-stackstead` settings carry over** ([#747](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/747)): `one-copy-at-a-time`, `deploy-group` and the group's `release-step`.
- **Moving in from Dokploy copies a Compose stack's named volumes** ([#748](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/748)), found by Docker's Compose labels. A volume is copied only when exactly one matches; otherwise the move says what it found and copies nothing.
- **The groundwork for an app's Files tab** ([#815](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/815)): the server side of listing, reading, uploading and downloading files inside an app's volumes, each in a short-lived container that mounts only that volume. The tab itself comes in a later release.

### Fixed
- **Settings no longer goes blank** when the assistant's settings come back without a model list ([#856](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/pull/856)).
- **The assistant's answers and the release notes show their formatting** ([#818](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/818)) instead of raw `**` and `###`. Only `https://` links and the dashboard's own links stay links.
- **A server not reporting says No live data** under each figure on the Servers list.
- **Seven boxes in Add an app drew no background** (a colour the theme did not have); a check now fails on any such colour.

## [1.3.3] - 2026-11-28

The deploy page in the new design, and an app's temporary address on its Overview. Update with the **Update** button; helpers update themselves.

### Changed
- **One deploy's page, redrawn** ([#811](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/811)). The app and environment above the commit message and its state; one banner, only when it says something (a failure names the step, says the version before is still live, and offers Retry and Explain, with the raw error folded). The steps replace the timeline's bars, which ran out of their box: each step with its time, its parts under it, and what a part waited for in words. Beside them the log: one step or every step, a find box with a count, failed lines marked, Follow, Copy and Download.

### Fixed
- **An app answering only at its temporary address shows it** ([#814](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/814)). Its Overview said No address yet and that nothing was reached from the internet; it now shows the address, with Add your own domain.

## [1.3.2] - 2026-11-28

Fixes found while adding apps, and the guide gaps the app reviews found. Update with the **Update** button; helpers update themselves.

### Fixed
- **Compose's `${NAME:-default}` and `${NAME:?message}` work** ([#745](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/745)). A variable with a default is optional and gets its default when unset or empty; `${NAME:?message}` is required. Before, every `${…}` blocked the deploy until set, and a default reached the app as its literal text.
- **Add an app keeps its page when you come back to the tab** ([#804](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/804)). It read the repository again after a minute, and one failed read replaced everything you had chosen with an error.

### Documentation
- **Backups:** what a database dump holds: one database with all its schemas, not other databases or your app's own roles, and how to give tables back to your app's role after a restore ([#742](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/742), [#743](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/743)). Keeping them by itself is [#808](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/808).
- **Databases:** the release step gets the part's volumes, user, network and entrypoint, and has 30 minutes ([#750](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/750)).
- **Domains:** where the proxy's requests come from, the forwarded headers it sends, and how to trust it ([#752](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/752)).
- **Run an app:** parts sharing a volume, and how backups and restores treat it ([#753](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/753)).

## [1.3.1] - 2026-11-27

GitHub for organisations, a warning about copies that share files, and small fixes. Update with the **Update** button; helpers update themselves.

### Added
- **Connect GitHub asks where your code is** ([#766](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/766)). **In one organisation** makes a private app there; **On my account, and maybe in organisations** makes a public app your account and each organisation can add. Stackstead builds only the repositories a workspace adds. An app you already have can be transferred or made public on GitHub, under the app's **Advanced** settings; its keys stay the same.
- **A warning when copies of a part share writable files** ([#789](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/789)): a deploy that runs more than one copy of a part with a volume it can write to says so, because most apps expect to be the only writer.

### Fixed
- **A Compose image pinned by its digest** (`name:tag@sha256:…`) keeps the digest ([#744](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/744)). Before, it was cut at the digest's colon and the deploy failed.
- **A server that just stopped reporting** says "less than a minute", never "0 min"; longer times are written in minutes, hours or days ([#26](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/26)).
- **The README** says what is released, not that Phase 1 is in progress ([#718](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/718)).

## [1.3.0] - 2026-11-27

What your own apps asked for when they were reviewed for the move. Update with the **Update** button; helpers update themselves.

### Before you update
- **Databases are pinned to their exact image** ([#734](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/734)). At a database's next deploy, its tag becomes the version plus the image it runs (shown as before, `PostgreSQL 18`). A later deploy, a restart or a new server keeps that image; only **Update…** moves it.
- **Variable names starting with `STACKSTEAD_` are Stackstead's** ([#529](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/529)). New ones can't be set; one you already have keeps working.

### Added
- **Change a Redis's settings after it is made** ([#116](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/116)): its memory limit, what it does when memory is full, and how it keeps its data, in the database's **Settings**. It restarts once. Moving to **Every write** first has the running Redis write its file from the data it holds, so nothing is lost; moving to **None** asks first, because the restart empties it.
- **Parts that share a Dockerfile are built once** ([#729](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/729)): a web part and its workers from the same commit, Dockerfile, target and build arguments build one image they all run.
- **A deploy token can read the deploys it started** ([#735](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/735)): `GET /api/v1/deploy/<id>` gives the state, each part's tag, and why it failed, for a self-updater that starts with `?wait=false`.

### Fixed
- **Promoting a deploy group** runs it once, with each part's own image ([#137](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/137)). Before, a group was promoted once per part, its release step ran each time, and parts with different images got the first part's.
- **No two services of an environment answer to one name** ([#374](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/374)): an extra name (kept from Dokploy) that is another service's name is refused, so requests are never split between two services.
- **A variable that replaces one Stackstead sets says so** on its line ([#529](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/529)).
- **The deploy dialog counts a deploy group's parts**, and knows a first deploy ([#130](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/130)).
- **A CI run's address is a link** in the trigger log, and **Deploy from CI** shows the webhook with the deploy group's id ([#124](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/124)).
- **Make your app ready** says how a part with no port gets a health check, how parts share a volume, and the variables Stackstead sets ([#719](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/719)).

## [1.2.0] - 2026-11-27

Safer moves from Dokploy, servers and backups that don't trip over other software, honest DNS and reach checks, database updates you choose, and what your own apps asked for. Update with the **Update** button; helpers update themselves.

### Added
- **Database updates within a version** ([#710](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/710)). Once a day Stackstead looks for a newer PostgreSQL or Redis of the same major version. The database's panel says so ("PostgreSQL 18.2 is out. This runs 18.1."), with **Not now** and **Update…**. An update takes a snapshot first, restarts the database on the new version, and goes back to the old one on the same data if it does not start. It never updates by itself. Settings show the exact version running.
- **Shared memory for a part** ([#761](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/761)), for headless Chrome (Puppeteer, Playwright), which needs more than Docker's 64 MB.
- **Run a part as a user** ([#731](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/731)), a name or number with an optional group, instead of the image's own.
- **Read-only volumes** ([#730](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/730)): parts that share a volume can let one write and the rest only read. Compose files keep `user`, `shm_size` and `:ro` now.
- **A larger upload limit per domain** ([#726](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/726)), up to 10 GB, in the domain's row on **Domains**.
- **Check-ins on a schedule** ([#737](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/737)): 5 cron fields in a time zone, so a monthly job can be watched.
- **Backups warn when old restore points can't be removed** ([#600](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/600)), and **read back a share of the stored data each week** ([#601](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/601)), saying "Data damaged" if something deleted it behind restic's back.
- **New WAL-G releases are proposed by Renovate** ([#709](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/709)).

### Security
- **The move's SSH key can run only the move's own commands** ([#579](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/579)): it goes through a gate on the Dokploy server and is never a root shell.
- **DNS records Stackstead made are removed when nothing uses them** ([#559](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/559)), while they still point at the address Stackstead set, so a released server address can't take over the name. Records made before 1.2.0 are not tracked.

### Fixed
- **Moving from Dokploy:** variables with several lines, base64 or escapes come over intact ([#575](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/575)); the DNS step sees IPv6 records and changes only records Stackstead made ([#577](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/577)); every image is copied as it runs, never pulled again at a newer version ([#578](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/578)); a database keeps its tables' owners ([#580](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/580)); a Dokploy too old to list environments says so ([#606](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/606)); a folder two apps mount becomes one shared volume ([#607](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/607)); no registry login is promised that isn't made ([#736](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/736)); a refusal from something in front of Dokploy (a firewall, an expired certificate) is no longer called a bad API key ([#755](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/755)).
- **Adding a server:** a server already running containers isn't upgraded (upgrading Docker would restart them all), and automatic updates someone turned off stay off ([#583](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/583)); Snap Docker, Podman, a missing Docker socket and Docker older than 24 are refused with a clear reason ([#585](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/585)).
- **Clean-up leaves other software alone:** images that were on the server before Stackstead used them are kept ([#586](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/586)), and only volumes Stackstead made are removed ([#587](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/587), [#602](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/602)); a replaced volume a service names again is kept.
- **Terminals:** an app terminal can no longer freeze on a shell whose input is a pipe ([#584](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/584)), and the prompt shows `user@host:folder$` ([#770](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/770)).
- **Backups:** an app's own MySQL, MongoDB or PostgreSQL files in a volume are named, with a note to back them up with a dump ([#599](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/599)); restore tests count tables in every schema ([#603](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/603)).
- **Addresses:** an app-domain address whose DNS record is someone else's isn't shown as the app's address; the working one is, with why ([#562](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/562)). The reach check no longer raises a false outage for an IPv6-only server or one kept behind Cloudflare, and says it looked from the control server ([#563](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/563)). Every Cloudflare zone is read and checked, and a domain added to Cloudflare later is found ([#604](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/604)). The domain check names A or AAAA records, says when only some point here, and doesn't call a CDN in front wrong ([#605](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/605)).

## [1.1.1] - 2026-11-27

Fixes for two bugs 1.1.0 shipped with. Update with the **Update** button; helpers update themselves.

### Fixed
- **Apps no longer all show values waiting for a deploy.** `STACKSTEAD_VERSION`, new in 1.1.0, made every part look changed since its last deploy, so the changes bar showed for every app. It is no longer counted as a change.
- **A restore to a second no longer fails at random.** WAL-G's background prefetch could remove a file while the restore handed its folder to PostgreSQL, failing the restore; its prefetch folder is now left out.

## [1.1.0] - 2026-11-27

Safe to run, and safe to move into. This release fixes what the outside-assumptions audit found could break servers, lose data or open a door, makes the move from Dokploy safe, and adds what your own apps needed to move in. Update with the **Update** button; helpers update themselves.

### Before you update
- **Your apps' database logins are no longer superusers.** Each linked part now acts as an ordinary role, `<owner>_data`, which owns the app's tables; Stackstead moves the tables to it at each part's next deploy. An app migration that creates an extension PostgreSQL doesn't trust for ordinary users now fails: create that extension once from the part's **Terminal** as the database's own user.
- **The server terminal runs as `stackstead-term`**, not `stackstead`. On a control server that also runs apps, the helper takes back the Docker access an earlier version gave the control server's own account.
- **Site down ends after 5 minutes up**, not at the first good check, so a site going down and up wakes you once.

### Security
- **The control server's own account can't reach Docker** ([#581](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/581)). The terminal user shared its name, so the helper had given it the docker group (root).
- **No app runs as a database superuser** ([#740](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/740)).
- **The web proxy's admin API is a socket only root can reach** ([#582](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/582)), never `127.0.0.1:2019`: it can't take over another Caddy on the server, and nobody else can rewrite the routes. If another program holds port 80 or 443, the helper says which.
- **A firewall you limited stays limited** ([#557](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/557)). ufw ports you allow only from some addresses (Cloudflare's, say) are left alone, and Stackstead adds its web rules once, never again after you remove them.
- **Proxied DNS stays proxied** ([#558](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/558), [#562](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/562)). Updating a record Stackstead manages changes only its address; a record of another type that isn't Stackstead's keeps the name yours.

### Fixed
- **Certificates obtained through Cloudflare DNS are renewed** ([#556](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/556)); a failed renewal waits 6 hours before the next try ([#561](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/561)).
- **Restoring a Redis that keeps every write keeps its data** ([#596](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/596)), and a restored copy with no keys from a backup that had some is never used.
- **Restores and snapshots check the right disk** ([#597](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/597), [#598](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/598)), count a database dump at its loaded size, and keep a tenth of the disk free for the live databases.
- **Alerts never go silent unseen** ([#564](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/564)). The control server also checks its connection over IPv6, and says so after 30 minutes when it can't confirm it, with what to allow.
- **A flapping site wakes you once** ([#565](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/565)).
- **Moving from Dokploy:** the app's database password survives the switch ([#573](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/573)); a database switches only together with the apps that write to it ([#574](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/574)); a temporary copy whose variables point at the Dokploy server isn't started, so it never touches the live data, and one that can send real email or take payments says so ([#576](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/576)).
- **Health checks send `Host: localhost`** ([#727](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/727)), so apps that answer only their own names pass them.

### Added
- **A Dockerfile stage per part** ([#714](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/714)): **Settings, Source, Stage**, so web and workers build their own stage of one Dockerfile.
- **Every part knows the others' addresses** ([#717](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/717)): `STACKSTEAD_URL_<PART>`, for example `STACKSTEAD_URL_WEB`; point your own variable at it with `${STACKSTEAD_URL_WEB}`.
- **`STACKSTEAD_VERSION`** on every part, the commit or tag it runs, and **`STACKSTEAD_COMMIT`** as a build argument ([#728](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/728)).
- **Commands before and after a deploy** ([#732](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/732)): a deploy group runs one before its release step (`php artisan down`) and one when the deploy ends, worked or not (`php artisan up`). Keep the maintenance flag in the cache or database so every copy sees it.

## [1.0.1] - 2026-11-27

A small fix to the changes bar. Update with the **Update** button.

### Fixed
- **The changes bar's Review button can be read.** It was white on white, so only an empty box showed ([#554](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/554)).
- **The changes bar can be tucked away.** Its new button folds it into a small chip ("1 not deployed") at the bottom of the page; click the chip to open it again. It stays folded while you move between pages, and opens by itself when a new change is saved ([#712](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/712)).

## [1.0.0] - 2026-11-27

Stackstead 1.0: all ten phases are built. New in this release: going back to any second of a PostgreSQL database, database tools (numbers, look inside, a user per app, major upgrades), alerts that know what is usual and when a disk will be full, mail for your apps and for Stackstead's own invitations and password resets, and the whole dashboard rebuilt to the v6 design. Update with the **Update** button; helpers update themselves.

### Before you update
- **Each linked app moves to its own database user at its next deploy.** Until its user has signed in, the app keeps the shared database user. Nothing needs doing; a failed sign-in shows on the part panel and in Alerts.
- **Slow-query tracking needs Turn on once on existing PostgreSQL databases.** It restarts the database one time and keeps its data. New databases have it from the start.
- **Going back to any second needs Turn on once on existing PostgreSQL databases.** It restarts the database one time and keeps its data. New databases keep every change from the start. Going back starts after that night's base backup. The changes and base backups of the last 7 days use space in the policy's first storage.
- **The disk alert is now a forecast.** A disk over 85% full that is not filling no longer raises an alert. You hear when, at its pace over the last 7 days, it will be full within 14 days (Tell me today), or within 3 days (Wake me). **Disk nearly full** at 95% is unchanged.

### Added
- **Database numbers on the part panel.** PostgreSQL: connections, queries a second, size with this week's growth, and how much is answered from memory. Redis: keys, memory against its limit, and how often a key is found. Also where a PostgreSQL database's time goes, after **Turn on**. Guide: [Databases](/databases/#numbers-and-slow-queries).
- **Look inside a PostgreSQL database.** Tables largest first, and one SQL question at a time, reading only, for 30 seconds and 1,000 rows at most. Owners can allow changes for 15 minutes after a snapshot; each statement is recorded in Activity. Guide: [Databases](/databases/#look-inside).
- **Each linked app has its own database user.** It is shown on the part panel and in the database's Settings, and **Change password** changes it without cutting the app off, for admins and owners.
- **Try a major version on a copy, then upgrade.** Owners try a new PostgreSQL major version on a copy of the newest backup first, and see whether the rows and answers match. A passed try allows **Upgrade now**, which keeps the old data for 7 days so **Go back** can return to it.
- **Alerts that know what is usual.** Stackstead learns each app's usual hour by hour of the week, in your time zone, from the last 4 weeks, leaving out hours of trouble and deploys. It then tells you when an app answers **much slower than usual**, when **many more requests fail than usual**, and when **visitors stop coming**, with the usual in its words ("on a Wednesday morning it is usually 300 ms"). Nothing got quieter: over 5% failing is still an outage, and until an hour has 2 weeks of history the fixed numbers (3 seconds, 5%) apply. Guide: [Alerts and uptime](docs/site/src/content/docs/alerts-and-uptime.md#what-usual-means).
- **When a disk will be full.** A server's **Disk** figure says "full in about 21 days", or "not filling".
- **Mail for your apps.** A workspace's mail service can send for its apps with a separate **key for apps**, so an app can never send Stackstead's own mail. Turn on **Use the workspace's mail** on an app part and its `MAIL_*` (Laravel) or `SMTP_*` (Node) settings are filled at its next deploy; an app that sets any of them itself keeps its own. The Stackstead way offers it to apps with their own mail server. Guide: [Mail](/mail/).
- **Settings, Mail.** The provider, the address it sends from, the key for apps, the apps that send through it, and the domain's SPF, DKIM and DMARC, checked every hour. Stackstead only looks the records up, never changes them. **Send a test** also says which port answered.
- **Invitations by email.** With a mail service, each invited person gets their link by email; the dialog still shows it to copy.
- **Go back to any second of a PostgreSQL database.** Every change is sent to the policy's first storage as it happens, encrypted on your server. No storage secret or key is ever inside the database's container. Restore offers **a moment you choose**, to the second, or **a named moment**, still into a test copy first. Backups and the part panel say how far back it can go, measured from what the storage confirmed. Guide: [Backups](/backups/#going-back-to-any-second).
- **Name this moment.** On a PostgreSQL part, before a migration or an import. It is stored only once it is safely sent. Stackstead names one itself before each deploy's release step.
- **An alert when sending stops**, saying how far back you can still go. If sending stays down long enough to fill the server, the database is kept running and the changes waiting are dropped; the alert and Activity say where going back ends.
- **Forgot your password?** With an installation mail service, Sign in emails a link that works once, for 30 minutes. Two-step sign-in is still asked afterwards.

### Changed
- **The dashboard is rebuilt to the v6 design throughout.** An app is one page: its Overview with the parts map and part panel, and Variables, Domains, Metrics, Deployments and Settings for the whole app, with no part picker. Also Environments with Previews, Logs with levels, Pause and Follow, the Stackstead way, Home, the control server's Overview and Settings, People, Backups' Restore and Addresses. Restart an app or one part from its More menu.

### Known issues
- Certificates obtained through DNS (Cloudflare) are not renewed yet ([#556](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/556)). The outside-assumptions audit's findings are listed in [#608](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/608).

## [0.9.0-rc.1] - 2026-11-26

The first piece of Phase 9: terminals, inside an app's running parts and on a server, with every line recorded, dangerous commands stopped first, and a switch to turn them off per server. Also the first rebuilds from the v6 review: the dashboard's frame, Find anything, the New menu and the Assistant panel. Update with the **Update** button; helpers update themselves. Try it on a test server before production.

### Before you update
- **Helpers update themselves to use terminals.** A server whose helper has not updated yet says so on its **Terminal** tab: "Update this server's helper to use terminals."

### Security
- **A terminal's hold pipe can no longer reach outside an app.** The pipe a bash terminal waits on for **Run it anyway** was made, handed to the shell's user and answered by its path through the app's files. A process in the app could swap it for a link to a file on the server between those steps, and the helper, which runs as root, would have handed over or written to that file. The helper now opens the app's `/tmp` without following any link, makes and opens the pipe once, checks it is the pipe it made, and hands it over and answers through that open pipe only. If the pipe was replaced, the held command is not run, and the control server holds dangerous lines itself. This came in with terminals and was never in a release; nothing to do when you update ([#539](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/539)).

### Added
- **Terminals.** Open a shell inside a running part of an app from its **Terminal** tab (developers and up), or `psql` and `redis-cli` in a database part. Owners can also open a shell on a server itself, as the `stackstead` user. Guide: [Terminals](docs/site/src/content/docs/terminals.md).
  - **Everything typed is in Activity**, line by line. Output is never recorded, nor what you type while the terminal hides it (a password prompt), and secret values are masked.
  - **Commands that cannot be undone are stopped first**, such as `rm -rf` on a volume, `DROP TABLE` or `FLUSHALL`. **Run it anyway** runs it once and is recorded. On production only owners and admins may. This is a guard against the common mistake and can be beaten; the record still shows every line.
  - **Sessions close by themselves** after 15 minutes without input, and after 4 hours. Each person can have 3 open.
  - **Owners can switch terminals off for a server** in its **Settings**, **Security**. Off closes every terminal on the server and its apps, for everyone.

### Changed
- **The dashboard's frame matches the v6 drawing.** The window no longer scrolls, only the page does, so the scroll bar sits beside the Assistant. The top bar shows where you are ("Apps › Telema", "Servers › control-01"), names the app that is deploying, and the bell goes to Alerts. The sidebar shows the control server by its name, "Healthy" with its version, and an **Update** tag when a newer version is ready, to everyone. Unsaved changes to any app show in one bar at the bottom of every page.
- **Find anything and the New menu match the drawing.** Find anything opens with Go to and Do, lists apps, parts and servers as you type, and offers to ask the assistant; the New menu has App, Server and Database for an app. Moving from Dokploy is under Add an app.
- **The Assistant panel matches the drawing.** It runs the full height beside the page, with Ask and Waiting, suggestions above the question box, and a first line saying which page you are on.

### Known issues
- More screens are still being rebuilt to the v6 drawing (an app's page, Home, the control server, Settings and others): the list is in `docs/notes/v6-match/14-gap-audit.md`. Restart every part and Move to another server are greyed as Coming soon ([#546](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/546)).
- Database tools and going back to any second are designed and planned, not yet built.
- Two vulnerabilities sit in libraries Stackstead includes but never calls ([#484](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/484)).

## [0.8.0-rc.7] - 2026-11-26

The rest of Phase 8: restore tests that run by themselves, log search across an app's parts and across apps, metrics against yesterday, and your own limits on an app's measures. Also: Stackstead now tells you when visitors cannot reach a server, opens a server's own firewall for its web proxy, and proposes an image's own port. Update with the **Update** button; servers' helpers update themselves. Try it on a test server before production.

### Before you update
- **Restore tests start on their own, every week.** Each week Stackstead restores every protected database and volume into a throwaway copy with no address, checks it and removes it. This uses disk and CPU on your servers for a few minutes; a server without room skips the test and says so. Turn it off or make it monthly in **Settings, Backups, Test a restore**.

### Security
- **Image port lookup no longer probes private addresses.** The control server refuses registry hosts that resolve to private, loopback, link-local or unspecified addresses (checked after DNS, in the dialer), unless the workspace has saved a login for that registry. The same check covers every place the control server reads a registry. The endpoint is limited to developers and up ([#501](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/501)).

### Added
- **Restore tests that run by themselves.** Each backup now records what it saved (tables, keys or files), and a weekly test checks that a restore holds the same. **Backups** shows the last result and the next run; a failed test wakes you, with the reason.
- **Search logs across all of an app's parts, and across apps.** **Every part** on the Logs tab, with matches over time and counts per part; **Find anything** searches every app's logs and opens the one you choose.
- **Metrics against yesterday.** A dashed line for the same measure a day earlier (the week before, on 7 days) on every chart.
- **Your own limits.** Set a number for requests, response time, errors, CPU or memory in an app's Notifications and be told when it stays past it; or choose **Suggest an alert** on a spike in a chart.
- **Stackstead tells you when visitors cannot reach a server.** Every 5 minutes, and right after a helper connects, the control server checks each server from outside on ports 80 and 443. When visitors cannot get through, an alert says so ("Visitors cannot reach ss1 on ports 80 and 443", Wake me while apps are affected) with the likely cause: your provider's firewall, the server's own firewall, or Stackstead's web proxy not running. The server's page shows it with what to do, and its apps say **Running, but visitors cannot reach it** ([#455](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/455)).
- **Restart it** on a server whose web proxy is not running, recorded in Activity ([#455](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/455)).

### Fixed
- **Restore tests no longer hold up backups.** They run on their own, one run at a time, so a long batch of tests never delays a backup, the late-backup check or the clean-up of old copies ([#510](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/510)).
- **A server's own firewall no longer hides its apps.** When ufw is on (some providers ship it with only SSH allowed), the helper now opens ports 80 and 443 for the web proxy when it starts: it adds 80/tcp, 443/tcp and 443/udp if they are missing, and Activity on the server says so. Nothing else in ufw changes, SSH included. Servers that joined earlier get this when their helper next updates itself. Another firewall (firewalld, nftables) is left as it is and reported to the control server ([#456](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/456)).
- **Adding an app from an image proposes the image's own port.** nginx says it listens on 80, so 80 is proposed; 3000 only when the image says nothing. Before, nothing was proposed and a guess of 3000 sent visitors where nothing answers ([#454](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/454)).
- **A part that listens on another port than the one visitors are sent to says so.** An alert ("nginx listens on 80; Stackstead sends visitors to 3000") appears on its app's page with the fix as a button: **Send visitors to 80** changes the port and deploys it again ([#454](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/454)).

### Known issues
- Two vulnerabilities sit in libraries Stackstead includes but never calls; they are updated separately ([#484](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/484)).
- The Assistant shows raw `**` in its answers and does not know Stackstead's own pages yet ([#402](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/402)).
- Lines the server cannot do yet stay greyed and marked Coming soon ([#477](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/477), [#478](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/478)).

## [0.8.0-rc.6] - 2026-11-24

Who hears about which alert: every alert has a level (Wake me, Tell me today, Just keep it), each channel and each person chooses how much they hear, quiet hours hold the rest for one morning message, and a channel that cannot deliver says so. Also a security fix. Update with the **Update** button; nothing to do on your servers. Try it on a test server before production.

### Before you update
- **Email channels become one mail service per workspace.** The first email channel's server, login and password are kept as the mail service; every address from every email channel becomes **Other addresses**. People in the workspace now get email by their own choice (owners and admins: everything; developers and viewers: only what is theirs). Check **Settings, Where alerts go** after updating, and send a test.

### Security
- **Three Go vulnerabilities fixed** that Stackstead's code reached: a crash on certain compressed frames (klauspost/compress), an HTTP server crash (Go 1.27.4), and an archive flaw reached through builds (moby/go-archive). Every build now uses the Go release named in `go.mod` ([#444](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/444)).

### Known issues
- Two more vulnerabilities sit in libraries Stackstead includes but never calls; they are updated separately ([#484](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/484)).
- The Assistant shows raw `**` in its answers and does not know Stackstead's own pages yet ([#402](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/402)).
- A server's own firewall (ufw) closing ports 80 and 443 is not opened or flagged yet ([#455](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/455), [#456](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/456)).
- Lines the server cannot do yet stay greyed and marked Coming soon ([#477](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/477), [#478](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/478)).

### Changed
- **A slow site no longer reaches Telegram at night.** Every alert now has a level: **Wake me** (outages and data at risk, at any hour), **Tell me today** (a failed deploy, slow requests, a missed run) and **Just keep it**. Each channel chooses the levels it takes in **Settings, Where alerts go**. Data at risk always wakes.
- **An alert that wakes you reminds after an hour** while it lasts, then once a day. Others remind once a day, as before.
- **A channel that keeps failing pauses itself** after three refusals that trying again will not fix (a refused token, login or chat), says why, and a **Not delivering** alert goes through your other channels. A wake message that has not gone out after 15 minutes says so too.

### Added
- **Quiet hours.** Choose a window in your time zone; Tell me today waits and arrives in the morning as one message, and what started and ended overnight sends nothing.
- **Each person chooses their email**, under **Settings, Your account, Alerts by email**: Everything, Only what wakes me, Only what is mine, or None.
- **Per app:** in an app's **Settings, Notifications**, mark it **matters less**, add people to **also tell**, choose which copy is **production**, and make another copy as loud. Copies other than production are quiet by default.
- **Where an outage goes now**, in one sentence at the top of Where alerts go and each app's Notifications. When it would reach nobody, it says so in the warning colour, and Home lists it.

## [0.8.0-rc.5] - 2026-11-24

Every page now matches the v6 drawing, page by page: Home, Apps, an app's page and its tabs, Servers, the control server, Add an app, Add a server, Deployments, Backups, Alerts, Activity, Addresses and Settings. A database is now a part of its app, with no Databases pages. Update with the **Update** button; nothing to do on your servers. Try it on a test server before production.

### Before you update
- **The Databases pages are gone.** Bookmarks to `/<workspace>/databases/...` open nothing; open the database from its app instead.

### Known issues
- Lines the server cannot do yet are greyed and marked Coming soon. Two need server work: the control server's own figures ([#477](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/477)) and choosing what a new server does ([#478](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/478)).
- Minor findings on the new screens: [#447](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/447) to [#452](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/452).
- Three Go vulnerabilities reached by Stackstead's code are being fixed in a patch release ([#444](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/444)).
- A server's own firewall (ufw) closing ports 80 and 443 is not opened or flagged yet ([#455](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/455), [#456](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/456)).

### Changed
- **A database is now a part of its app.** The Databases list and each database's own page are gone. Open a database from its app: click it on the Overview for its address and How to connect, choose it on the Settings tab for its version, linked parts and who may connect from their computer, and find its backups and the snapshots taken before deploys on the Backups page. Search, Home and backup alerts open it there too. Nothing to do on your side; old Databases addresses no longer open.
- **Confirmation boxes, charts and the Assistant panel match the new design.** They use the same sizes and colours as every other screen, and charts show their reading in a small dark label as in the drawing. Nothing to do on your side.
- **Servers match the new design.** The Servers list now shows the control server, how many apps run on each server and "Healthy" or "Disk 81% full" beside each name. A server's page shows what its helper reports under its name, one chart you switch between CPU, Memory and Network, and a column with its system, security, builds and backups. Renaming a server moved to Settings, Danger zone. Nothing to do on your side.
- **Add an app follows the drawing.** A four-way "where its code is" switch, repository rows, parts with a memory switch, "left out" cards showing where each job went, server cards, and a first deploy that shows its steps. Nothing to do.
- **Deployments follows the v6 drawing.** One list of every deployment, newest first, with the app in grey, its state (Live, Replaced, Failed at a step), commit, who started it, when and how long. A running one opens by itself; any other opens in place with its steps and log. Cancel, Explain and Roll back to this sit on each line. The filter is gone and Show older pages back, like Activity.
- **An app's Settings match the drawing.** Deploy behaviour shows "A newer push replaces an older one", Scheduled jobs shows what happens when a job overlaps, Notifications lists every kind of alert and where they go, and the Danger zone has "Stop every part". Each is greyed and marked Coming soon until the server can keep it.
- **The Apps list follows the drawing more closely.** Each part shows an icon for what it is, each app shows its server with an icon and the memory its parts use now, and apps that need you come first. A new **Exceptions** filter and an **Exception** mark show apps that keep something outside the Stackstead way. An app with a part in trouble now reads "Running, 1 part needs you".
- **An app's page follows the drawing more closely.** Which environment you look at is now a switch beside the app's name, and every tab keeps it. A copy other than production says so, with a way back. The Deployments tab lists the whole app's deploys with Explain on a failed one, Environments lists each copy with its branch, server and last deploy, and the Stackstead way is its own tab with progress, To do and exceptions. What needs you shows at the top of the Overview.
- **Backups, Alerts, Activity and Addresses match the drawing more closely.** Backups lists only what each app keeps, with the size of its last backup, and no longer calls a web part "not backed up". Alerts separate problems with a line, Activity shows Stackstead's own mark and says "today" and "yesterday", and Addresses names your time zone. The development sample data now includes backups.
- **Home matches the drawing more closely.** Each thing that needs you has an **Ask why** button, a running deploy is named by its app and shows how long it has run, and a server with nothing on it suggests adding its first app.
- **The control server page and Add a server match the drawing.** The control server's page has the drawing's head and two columns, with "What changes?" on a ready update; what Stackstead cannot show yet about that machine is marked Coming soon. Add a server offers the next free name and shows what the server will do, marked Coming soon.

### Added
- **Sample data for development.** `go run ./tools/task dev` now fills an empty development database with a sample workspace (11 apps, 3 servers, deployments and alerts, shaped like the v6 drawing), so every screen has something to show. It works on a development machine only and never touches a database that already has projects. Nothing changes for installed control servers.

## [0.8.0-rc.4] - 2026-11-24

Every screen is now rebuilt to the v6 drawing, not only restyled: an app is one page with one header and its tabs, and Backups, Alerts, Activity, Addresses (in place of Uptime), servers, the control server, Add a server and Add an app follow the drawing. Addresses use names instead of long ids. Update with the **Update** button; nothing to do on your servers. Try it on a test server before production.

### Before you update
- **Old addresses stop working.** Bookmarks and links in alerts you already received that start `/w/<long id>/` open nothing after the update. Open the dashboard and go from there.
- **Server names become unique in a workspace.** If two servers share a name, the newer one is renamed with `-2` during the update.

### Known issues
- Minor findings on the v6 screens: [#447](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/447), [#448](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/448), [#449](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/449), [#450](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/450), [#451](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/451), [#452](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/452).
- Three Go vulnerabilities reached by Stackstead's code are being fixed in a patch release ([#444](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/444)).
- A server whose own firewall (ufw) closes ports 80 and 443 is not opened or flagged by Stackstead yet ([#455](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/455), [#456](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/456)); open them on the server with `ufw allow 80/tcp`, `ufw allow 443/tcp` and `ufw allow 443/udp`.
- Add an app proposes port 3000 for an image that listens on 80, such as nginx; change it in the app's Settings, Code & build, **Listens on** ([#454](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/454)).

### Changed
- **Names in addresses, not long ids** ([#453](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/453)): a workspace is `/<its short name>`, an app `/<workspace>/apps/<app>`, a server `/<workspace>/servers/<its name>`, and the part on an app's tab `?part=<its name>`. A workspace's short name is made from its name, unique on the installation and never one of the dashboard's own words; an app's is unique in its workspace; both follow a rename. Server names are now unique in a workspace: if two had the same name, the newer one is renamed with `-2` when you update, and a server that joins with a name in use gets `-2`. Every page still needs a signed-in member of that workspace; anyone else gets "not found", whatever the name. Alerts, search and CI answers link with names. Old `/w/<id>/…` addresses no longer open anything.
- **Add an app is two steps, the drawing's:** first **Add an app**, where its code is (GitHub; an image and a Compose file marked Coming soon; From Dokploy), then reading the repository; then **Add <its name>**: what it is, **Left out, the Stackstead way** (each left-out part with Keep it), where it runs, its address, its data, what it needs and **Decided for you**, with a **Summary** beside them holding its name and **Deploy**.
- **The control server has its own page, like a server's:** Overview (Stackstead's version, an update on offer, its address, its own backup, and the servers it talks to), Terminal (coming soon) and Settings (its updates, address, what it keeps, its own backup, everyone on the installation and every workspace). It opens from the control server's line at the foot of the sidebar, at `/w/<workspace>/control`.
- **Add a server is a page, the drawing's:** name it, get one command to run on it as root, and the page waits for it to call in, then offers **Add its first app** and **Open** it. What was decided for it and what fits on it are marked Coming soon. Every Add server button, the New menu and a server still waiting for its helper open this page.
- **A server's tabs are Overview, Terminal and Settings, the drawing's:** Settings run on the settings engine (General, Disk & clean-up, Proxy & certificates, Security, Builds, Danger zone), each line saving by itself; the build limits moved there from their own tab, each with its default and **Reset**. The Overview has **What fills the disk** (Coming soon), and the header **Ask** and **Terminal**; the terminal itself is Coming soon. What the server cannot do yet (clean-up, the firewall, updates, SSH, restart) is marked Coming soon.
- **Addresses, in place of Uptime:** every address on one line, under its app: whether it answers, its 90 days, the share up, its last answer time, and a certificate that ends within 30 days; **All** or **Needs you**. An address opens in place: up over 90 days, answer time, certificate, the last day's answer times, when it was not simply up, and what the check asks (admins change it there). Jobs that check in are below. **Slow after** and **Check now** are marked Coming soon. Alerts about an address or a check-in open this page.
- **Activity is plain lines, the drawing's:** who (initials, or the mark of the assistant, a client, GitHub or Stackstead), what they did, and when, in your time zone; newest first, with **Show older**. The filter is gone.
- **Alerts is one page, the drawing's:** **Open** lists each problem the way Home does, with its cause, what to do and its fix as buttons, and **Ask why**; **Quiet for an hour** is on the problem, and quieting for a day, until it ends, or turning its rule off are in its **⋯**. **Waiting for your OK** (the assistant's proposed fixes) is marked Coming soon. **Ended** shows the newest five (all on request) and how long each lasted, on the same page: the separate history page is gone. **What raises an alert** lists the rules, with a link to where alerts go.
- **Backups is one page, the drawing's:** a sentence (when backups run, in your own time, where they go, how long they are kept, when last night's finished), the last 14 nights as bars, and **What is backed up**: one line per app with **Back up now** and **Restore**, which opens that app's backups in place, one part at a time. Restore tests are shown as **Coming soon**. The Coverage, Runs, Policies, Storage and Recovery key tabs are gone: storages, policies and the key are in **Settings, Backups**, and an app no longer has a Backups tab of its own. A storage alert now opens Settings, Backups.
- **An app is one page, the drawing's:** every tab shares one header (its address, server and live version; **Ask**, **Deploy** and **⋯**) and the drawing's tabs: Overview, Deployments, Environments, Metrics, Logs, Terminal (coming soon), Variables, Domains, Backups, Settings and The Stackstead way. Tabs that show one part at a time have a part choice above them. A part no longer has a page of its own; its Deployments, Metrics, Logs, Variables, Domains, Backups and Settings are the app's tabs with that part chosen.
- **An app's Settings are on the settings engine:** Code & build, Parts & resources, Health & restarts, Addresses, Previews, Deploy behaviour, Scheduled jobs, Notifications and Danger zone, with **Find a setting** and **Only what I changed**. Each line saves by itself; a line that waits for a deploy says so, and the bar above says how many wait, with **Deploy** beside it. No more **Stage changes** button on every section ([#457](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/457)). **Deploy from CI** makes a deploy token for the part and shows the GitHub Actions step. Lines the server cannot do yet are marked **Coming soon**.
- **Old addresses are gone, not redirected:** the dashboard and the control server's alerts, search and CI answers link straight to the app's tabs (CI answers now link to the deployment itself). An address from before this release shows "This page does not exist".

### Fixed
- **Links that led nowhere:** "Back to Settings" after installing the GitHub app, the registry logins link when adding a part, and the tokens link on a database.
- **The assistant knows which part you are on** in an app's tabs, as it did on a part's page.
- **Settings are rebuilt to the v6 drawing:** one page with **Find a setting** and **Only what I changed**, and eight sections (General, People, GitHub, Where alerts go, Assistant, Backups, The Stackstead way, Your account). Each setting is one line: what it is, an ⓘ with its default and when it applies, a dot and **Reset** when it differs from its default. Lines that are not built yet are greyed and marked **Coming soon**. The workspace can be renamed, and the address for new apps is shown. Your tokens, AI clients and two-step sign-in are under Your account; Cloudflare and registry logins under General; backup storages, policies and the recovery key under Backups. The control server's own settings, everyone on the installation and every workspace are on **the control server's page** (from its line at the foot of the sidebar), for instance admins. Every old Settings address leads to its new place.

## [0.8.0-rc.3] - 2026-11-23

The whole dashboard is now v6's: a part's page, databases, an app's own sections, adding an app, the bell and Find anything join the screens rc.2 brought. Nothing is shown in the old look any more, and no page opens a second menu in the sidebar: every page lists its own sections as tabs. Update with the **Update** button; nothing to do on your servers. Try it on a test server before production.

### Known issues
- Minor findings on the new screens are listed in [#447](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/447), [#448](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/448), [#449](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/449), [#450](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/450), [#451](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/451) and [#452](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/452).
- Three Go vulnerabilities reached by Stackstead's code are being fixed in a patch release ([#444](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/444)).

### Changed
- **Add an app is v6's:** where its code is, what Stackstead found, its parts, where it runs, its address, its data and what it needs, then one Deploy, in v6's look; the first deploy's log sits on the terminal surface.
- **A part's page has v6's header and tabs:** its name, state, facts in a line, Open and Deploy at the top; Overview, Metrics, Deployments, Scheduled runs, Logs, Backups and Settings as tabs under it, and Settings lists its sections beside them, instead of a second menu in the sidebar. A server's tabs no longer open that second menu either. The tabs' contents follow.
- **A part's Overview, Metrics, Deployments, Scheduled runs and Logs are v6's:** sections instead of cards, logs on the terminal surface, and the metrics range as one choice that moves by arrow key. Each deployment has a **Details** button beside **Roll back**, so its steps and log open from the keyboard too.
- **A part's Settings are v6's:** source and build, variables, domains and routing, how it is reached, resources and copies, deploy behaviour and the danger zone, each as v6 sections with the Staged mark beside its heading. The same settings and texts.
- **Databases are v6's:** the list, and a database's page with its app above it, its engine, server and age in a line, and Overview, Backups and Settings as tabs instead of a second menu. Adding a database is v6's too.
- **Deploying and backups on a part, a database and an app are v6's:** the bar of changes not deployed yet, the Deploy, Roll back and Promote dialogs, and each Backups tab. A part's and a database's pages are now v6 throughout.
- **An app's Variables, Backups and Settings are v6's**, under the same header and tabs as its Overview, with its environments as one choice. Adding an app, a part or a Compose file is v6's too. **No page opens a second menu in the sidebar any more**: every page lists its own sections, so the sidebar stays whole everywhere.
- **The bell, Find anything, the not-found page and the no-longer-a-member page are v6's.** With them the old dashboard's last piece is gone: every screen is v6's.

### Fixed
- On Add an app, **Connect GitHub** opened a page that does not exist; it opens Settings, Git.

## [0.8.0-rc.2] - 2026-11-23

Most of the dashboard is now v6's: Apps, Deployments, Servers, Alerts, Uptime, Backups, Settings, Activity, moving in from Dokploy, and signing in. Each old screen is gone as its new one arrives; nothing is shown in both looks. Backups and Settings list their sections on the page, so the sidebar no longer opens a second menu for them. Update with the **Update** button; nothing to do on your servers. Try it on a test server before production.

### Known issues
- Still in the old layout, in v6's colours, until their turn: Add an app, an app's tabs other than Overview, databases, a part's own page, the bell and search.
- Minor findings on the new screens are listed in [#447](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/447), [#448](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/448), [#449](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/449), [#450](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/450), [#451](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/451) and [#452](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/452).
- Three Go vulnerabilities reached by Stackstead's code are being fixed in a patch release ([#444](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/444)).

### Fixed
- The recovery key can no longer come back into the page after its dialog is closed while it is still loading.
- v6's segmented choices (the Activity filter, the AI provider, what an AI client sees) are one tab stop, and the arrow keys move the choice.

### Changed
- **Apps and one app's page are v6's.** Apps lists every app with its parts, its server and its last deploy, with a search and a Needs you filter. An app's page has its header and tabs, and its Overview draws its parts as a map of what reaches what (visitors to the parts with an address, each part to the databases it uses); a part opens in place with what it uses now and its address inside the app to copy. Adding a part, importing a Compose file, the changes waiting to deploy, bringing data from Dokploy and the app's To do are all on it. The tabs not rebuilt yet open today's pages.
- **Deployments is v6's:** what runs now first, then every deployment newest first with its app, parts, commit, how it started and who; a deployment opens in place with its steps and the end of the log of the step that failed or runs. A filter by state and Older page back.
- **Servers is v6's:** one sentence on the fleet, the helper rollout, and a line per server with its state, size, CPU, memory and disk now, its helper's version and when it last reported; a server not reporting shows no numbers.
- **One server's page is v6's:** its state in a sentence (and the disk when it fills), its figures now, its charts over 1 hour to 30 days, and what runs here: the apps by the memory their parts use, and the helper, Docker Engine and web proxy versions, with how to upgrade a Docker Engine that is behind. Builds and Settings are its other tabs.
- **Alerts is v6's:** the same open and ended alerts, worst first, each with what happened, whether it matters, what to do, its cause, quieting it and turning its rule off, in v6's look.
- **Uptime is v6's:** every public address with its state and its last 90 days, a check's own page with its incidents and the last day, and the jobs that check in, with their URL, renewing and removing.
- **Backups is v6's:** what is protected and what needs attention, the runs, the policies, where backups are kept and the recovery key, as tabs on one page instead of a second menu; a restore's page shows its steps, the test copy and its checks. On Uptime, each address's link is named by the address alone, its numbers say what they are, and a long address wraps on a phone.
- **Settings is v6's:** every section — members and roles, API tokens, AI clients, the AI assistant, notifications, Git, all connections, the control server and its updates, this installation, and your account — in v6's look, with the sections listed beside the page (a row on a phone) instead of in a second menu. The same settings, roles and texts.
- **Getting in is v6's:** first-time setup, sign in, the two-step code, an invitation, a password link and the no-workspace page, in v6's look. Form errors everywhere now use v6's colours.
- **Activity is v6's:** every change, who or what made it and when, filtered by who (the filter moves by arrow key), with Show older.
- **Moving in from Dokploy is v6's:** the moves, and one move's five steps, in v6's look with the same steps and texts.
- **One deployment's page is v6's:** its timeline of steps, the log of a step on v6's terminal surface, and what went wrong with the fix beside it.
- **The rest of Servers is v6's:** a server's Builds and Settings tabs share the Overview's header and tabs, and adding a server and the helper's updates are v6's too.
- Page headings name the page alone (an app, a server, Servers); its state sits beside the heading instead of inside it.

## [0.8.0-rc.1] - 2026-11-23

The start of 0.8.0: the dashboard begins its move to the chosen design (v6). It takes v6's colours, type and frame at once, and Home is the first screen rebuilt; the other screens change to v6's one release at a time, each old screen removed as its new one arrives. Update with the **Update** button; nothing to do on your servers. Try it on a test server before production.

### Known issues
- Screens other than Home keep their old layout in v6's colours until their turn.
- Minor findings on the new Home are listed in [#443](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/443).

### Changed
- **The dashboard's look is v6's:** new colours in light and dark, type sizes and corners, on every screen.
- **The frame is v6's:** the sidebar groups Home, Apps and Deployments; Infrastructure (Servers, Backups); Watching (Alerts, Uptime, Activity); and Help (the assistant), with counts beside them. At its foot: the control server's state (healthy, or an update ready), Settings, and you. The top bar has what is deploying, the bell, a light or dark button and the assistant. On a phone the menu button slides the sidebar in. "Projects" is now called **Apps** in the menu.
- **Home is v6's:** the state in a sentence; live figures (requests in the last minute, the share that failed, the typical answer time, uptime over 30 days) and the traffic line, Live, 24 hours or 7 days; what needs you beside what is happening now; where everything runs, each server drawn as a bar of its apps sized by their memory; the Stackstead way, the last 14 nights of backups, and Stackstead's version. With no traffic yet it says so instead of showing numbers.

### Fixed
- Status text in green, amber and red reads more easily on light backgrounds.

## [0.7.0-rc.1] - 2026-11-23

The start of 0.7.0: the Stackstead app standard, and bringing an app's data from Dokploy into an app made from its repository. Update with the **Update** button; helpers update by themselves. Try it on a test server before production.

### Known issues
- Not yet tried by the owner on a real server: Add an app ([#435](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/435)) and bringing data from Dokploy.
- Dokploy's variables and schedules the app lacks are not named yet ([#440](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/440)); values marked "needs you" must be filled before Deploy ([#437](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/437)); deploy log times are UTC ([#438](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/438)).

### Added
- **Bring an app's data from Dokploy:** Add an app offers **Its data: start empty / bring it from Dokploy**. With Dokploy, the app is made from its repository, only its databases start, and the move from Dokploy pairs Dokploy's databases and apps with the app's parts; the copy, the check and the switch are the importer's. Any ready-made part (MinIO used only in development, say) can now be left out too. Guide: [Add an app, Its data from Dokploy](docs/site/src/content/docs/add-an-app.md#its-data-from-dokploy).
- **Add an app applies the app standard:** a proxy in front of the app is left out even when it is built from the repository (`FROM nginx`, as Happy's is). Stackstead reads its configuration and says what it did; what only the app can do instead goes on the app's **To do**, shown under **The Stackstead way** on its page and ticked off as the app is reshaped. Keeping the proxy anyway shows there as an exception.
- **Every app part gets `PORT`** (when it has a port) **and `STACKSTEAD_APP`, `STACKSTEAD_PART` and `STACKSTEAD_ENVIRONMENT`**, so apps can rely on them. A variable you set with the same name still wins.
- **The proxy does more of what an app's own nginx used to:** every app's answers get the standard security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Strict-Transport-Security`), each only when the app sends none of its own, and uploads are limited to 100 MB. Compression (zstd and gzip) was already on. Helpers update by themselves. See [the app standard](docs/superpowers/specs/2026-11-22-app-standard-design.md).

## [0.6.0-rc.3] - 2026-11-22

Fixes from the owner's first try of Add an app on a test server. (0.6.0-rc.2 was never published: a test with a fixed date failed while releasing; that test is fixed.)

### Fixed
- A Compose file's health check got only its per-try `timeout` (often 10 seconds) as the whole time a new version has to become healthy, so first deploys failed. It now gets the start period plus every retry, at least 5 minutes. **An app added before this keeps the short limit:** open its part's Settings and set **Wait at most** to 5 min.
- A deploy whose health command does not pass now says so as its likely cause, instead of "No clear cause".
- After **Deploy**, Add an app brings the deploy's progress into view; long log lines wrap.

### Added
- **Servers are brought up to date when they are set up:** both installers upgrade the system's packages first (keeping existing configuration files) and turn on nightly security updates, security fixes only, never restarting the server ([#418](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/418)). `--no-auto-updates` leaves the automatic updates as they were. Servers already added are not changed: on those, run `sudo apt-get install unattended-upgrades` yourself.

## [0.6.0-rc.1] - 2026-11-21

The start of 0.6.0: add an app from its GitHub repository in one go. Update with the **Update** button; helpers update by themselves. Try it on a test server before production.

### Known issues
- Add an app has not yet been tried by the owner on a real server ([#435](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/435)); its smaller review findings are listed in [#436](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/436).
- Bringing an app's data over from Dokploy is not part of Add an app yet; the Dokploy importer still does that.

### Added
- **Add an app:** choose **New**, **App**, and pick a GitHub repository. Stackstead reads its Compose file, Dockerfiles and `.env.example`, and proposes the app's parts (built from the repository, PostgreSQL and Redis run by Stackstead, a proxy in front left out), the server it fits on, its address and its variables, sorted into what needs you and what Stackstead fills. One **Deploy** makes it and deploys it. Guide: [Add an app](docs/site/src/content/docs/add-an-app.md).
- Home's getting-started guide stays after the first server joins, and leads to adding the first app.

### Fixed
- Saving a service's Git source while **Build from Git** is chosen now switches to it, instead of saving it unused ([#422](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/422)).
- The repository list in Source & build can be searched by name ([#421](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/421)).
- The guides and the Compose import no longer say Stackstead cannot build from Git ([#416](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/416)).

## [0.5.0-rc.1] - 2026-11-21

The start of 0.5.0: every alert says why it happened, as far as Stackstead can tell. Update with the **Update** button; helpers update by themselves. Try it on a test server before production.

### Known issues
- The acceptance run for the cause is not done yet ([#392](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/392)); nor are those of Phases 5 to 7 and updates ([#287](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/287), [#322](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/322), [#346](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/346), [#348](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/348)).
- The rest of Phase 8 (the metrics and log explorers, baseline rules, routing alerts to channels, restore drills) is not built yet.
- The update source's settings use other names than Cloudflare's for its keys ([#401](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/401)), and the assistant's known issues from 0.4.0-rc.1 remain.

### Added (Phase 8, first part: the cause on every alert)
- **Why it happened:** alerts say why, as far as Stackstead can tell: **Cause** (Docker's out-of-memory kill, its server stopped reporting, a full disk, an expired certificate, what the deploy output names), **Likely cause** (memory at its limit, a database it uses down, a change shortly before, said as timing, not proof), or **No clear cause** with what was seen and Investigate with AI first. Up to three facts with times, and a first button to where you act on it.
- The cause is one line in email and Telegram messages and a few words in the alerts list.
- **One cause, one message:** alerts explained by another open alert (a server not reporting, an app crashing) are not sent on their own while it is open.
- Helpers read how each app copy ended from Docker's events, so crashes keep the real exit code and Docker's out-of-memory flag. Helper updates are listed in Activity.
- Guide: [Alerts and uptime, Why it happened](docs/site/src/content/docs/alerts-and-uptime.md#why-it-happened).

### Fixed
- Messages queued at the same moment are sent in the order they were queued (a server's "back" before the alerts it was holding).
- The cause's own final review ([#424](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/424)): every deploy counts as a change, read from the deploy itself with its commit; a variable or setting counts only through the deploy that made it live, so its name is never offered on its own. A cause no longer fades to "No clear cause" while the problem lasts. Failed deploys are explained from the helper's own words: a health check answering 503, 404 or nothing, a copy that stopped before it was ready, an image missing or private. Memory causes name one copy's limit, and none when no limit is set. "Down with it" lists only apps that are down. A crash Docker restarted before its exit was seen says so instead of "exit code 0".

## [0.4.0-rc.1] - 2026-11-20

The start of 0.4.0: the assistant in the dashboard, with fixes for GitHub and long dialogs. 0.3.0 ends at rc.2. The first release to install with the **Update** button. Try it on a test server before production.

### Known issues
- The acceptance runs on a real server are not done yet: Phase 5 ([#287](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/287)), Phase 6 ([#322](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/322)), Phase 7 ([#346](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/346)), updates ([#348](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/348)) and the assistant ([#332](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/332)).
- The assistant's spending can be undercounted when Anthropic answers with its fallback model or an OpenRouter answer is stopped ([#385](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/385), [#386](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/386)); the dock can lose its conversation on Stop ([#387](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/387)); the cap's alert stays open after the cap is raised until someone asks ([#389](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/389)).

### Changed
- Helpers read how each app copy ended from Docker's own events, so the exit code shown for a crash is the one Docker saw, and an out-of-memory kill is recorded as such. Helpers update to this version by themselves.
- The control server checks for updates at a fixed minute of each hour, and tries again when the release list and its signature do not match yet (a release still being published).

### Added (Phase 7, second part: the assistant)
- **The assistant in the dashboard:** ask why something happened from any page (the **Assistant** button in the top bar, or Ctrl J). It looks with your access and answers in plain words, with a line for everything it looked at; it changes nothing. **Stop** ends an answer and keeps what came; conversations are kept for 90 days and only their person sees them.
- **Shortcuts:** **Explain** on service and server charts and on a log line, **Investigate with AI** on an alert, **Debug with AI** on a failed deploy. They send what the page is about (IDs and a time range), never what is on screen.
- **Your own key, your own cap:** Settings, AI assistant takes an Anthropic or OpenRouter key (sealed on the control server, never shown again), the model (Claude Sonnet 5.5 by default, Haiku 5.5 or Opus 5.5) and a monthly cap ($20 to start). At the cap it pauses and owners and admins are told once, by an alert.
- Every look is in the AI clients call log as **Stackstead assistant**. Instance admins can turn the assistant off for the whole installation under Settings, This installation.
- Guide: [The assistant](docs/site/src/content/docs/the-assistant.md).

### Fixed
- Connecting GitHub no longer fails with "Invalid GitHub App configuration" ([#359](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/359)).
- Long dialogs such as Add storage scroll instead of running off short screens ([#360](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/360)).

### What to do (the assistant)
- Nothing, unless you want it: every workspace starts with the assistant off. To use it, an owner or admin sets it up under Settings, AI assistant with a key and a cap.

## [0.3.0-rc.2] - 2026-11-20

The first release to install: Phases 3 to 7 (0.3.0-rc.1's build stopped at a test and was never published) and the control server updating itself. Try it on a test server before production.

### Known issues
- The acceptance runs on a real server are not done yet: Phase 5 ([#287](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/287)), Phase 6 ([#322](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/322)), Phase 7 ([#346](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/346)) and updates ([#348](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/348)).
- Connecting GitHub fails with "Invalid GitHub App configuration" ([#359](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/359)).
- Long dialogs such as Add storage are cut off on short screens ([#360](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/360)).
- Updating from the dashboard needs the release signing key and bucket set up first; until a release carries the key, update with the command.

### Added (the control server updates itself)
- **Update from the dashboard:** Settings, Control server, Updates shows what is running, a newer version with what changed, and **Update**. Stackstead checks every hour, on the channel you choose (pre-releases too, or final versions only). Instance admins also see a waiting version in the bell.
- **Safe by design:** releases are signed and kept in a private bucket your control server reads with a read-only key; a file that does not match the signature is refused. Stackstead is backed up first, and a version that does not start is put back by itself. The update runs on the server, outside the control server, and checks everything again before running. It is in Activity.
- **Update by itself** in a window (an hour and days you choose), off unless you turn it on; it needs Stackstead's own backup. A version that was undone is not tried again by itself.
- The deploy command can sign in with the server's password when no SSH key is given.
- Guide: [Update a control server](docs/site/src/content/docs/install-control-server.md#update-a-control-server).

### What to do (control server updates)
- Once: make the signing key, the release bucket and its keys, and give Stackstead the read-only key (the guide's "Set up where updates come from"). Until then, update with the command as before.
- A control server installed before this version gets the Update button with one last update by the command.

## [0.3.0-rc.1] - 2026-11-20

A pre-release with Phases 3 to 7: building from Git, backups, basic observe, moving in from Dokploy, and the first cut of AI clients over MCP. Try it on a test server before production.

### Known issues
- The acceptance runs on a real server are not done yet: Phase 5 ([#287](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/287)), Phase 6 ([#322](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/322)) and Phase 7 ([#346](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/346)).
- Moving from Dokploy does not copy Compose stacks' data yet: switch those by hand or leave them on Dokploy.
- The AI clients call log has no filters on screen yet.

### Added (Phase 7, first cut: AI clients look, through MCP)
- **Connect Claude Code, Cursor or another MCP client** (Settings, AI clients). Ask it why a service restarted or a deploy failed: it reads Stackstead's tools and answers from what it finds. The tools only look: none of them changes anything.
- **MCP is off in every workspace until an owner or admin turns it on.** An instance admin can turn it off for the whole installation (Settings, This installation).
- **MCP keys** act as the person who made them, never more: all their projects or chosen ones, logs and deploy output only if ticked (off by default), ending in 30, 90 or 365 days or when revoked. A key is shown once, with the line that adds it to Claude Code. It cannot deploy or reach the rest of the API, and personal tokens cannot reach MCP.
- **What the tools see:** services and their status, recent changes, settings (variable names, never values), deploys, alerts, metrics, servers, uptime and backups; with logs allowed, log search, the lines around a line, errors grouped, and a deploy's failed step. Viewers never read logs.
- **Text from your apps is cleaned before it is sent:** the secret values of the service and its linked databases, as they are and URL-encoded or base64, and common secret shapes (private keys, `password=`, bearer and basic credentials, credentials in URLs, AWS keys) show as `[hidden]`. This is best effort: an app can print a secret in a form nobody can guess. The dashboard's log search uses the same cleaning.
- **The call log:** every call, answered or refused, with the key, the tool and what it looked at, never what came back. Everyone sees their own calls; owners and admins see the workspace's. Calls are kept 90 days. A key makes at most 60 calls a minute and two log searches at once.
- Guide: [Connect an AI](docs/site/src/content/docs/connect-an-ai.md).

### What to do (Phase 7)
- Nothing unless you want AI clients. To use one, turn MCP on under Settings, AI clients, make a key and follow the guide. MCP keys are no longer listed under API tokens.

### Added (Phase 6: moving in from Dokploy)
- **Move a project from Dokploy** (New, Import from Dokploy; owners only). Stackstead reads the project through Dokploy's API and copies its data straight from the Dokploy server to your Stackstead server over a temporary SSH login, usable only from your server and for this move only. Nothing is installed on the Dokploy server, and Dokploy keeps serving until you switch each service.
- **A report before anything moves:** every app, Compose stack, database, volume, domain, variable and schedule, graded Comes over, With a note, Data needs a step or Stays behind, with the reason. Postgres and Redis become managed databases that keep their names, user and password and still answer to their Dokploy names, so apps connect unchanged. MySQL, MariaDB, MongoDB and LibSQL come over as apps with their files.
- **Copied and counted on both sides** (rows per table, newest row, files and their size). Only sites run on temporary addresses before their switch.
- **Switch one service at a time:** it stops on Dokploy, what changed is copied, the counts must match, then it starts here with its domains. If the counts differ it is not started, and **Start it on Dokploy again** brings the old one back. The records to set are shown and checked every minute; Stackstead changes only Cloudflare records it made. There is no switch back.
- **Finish** removes the SSH line from each Dokploy server and deletes the move's keys and the API key; the report stays in Activity.
- Services can be **paused**: a paused service is left out of what its server runs. The importer uses it to stop a service during its switch.
- Guide: [Move from Dokploy](docs/site/src/content/docs/move-from-dokploy.md).

### What to do (Phase 6)
- Nothing for existing projects. To move from Dokploy, follow the guide; Compose stacks' data is not copied yet, so switch those by hand or leave them on Dokploy.

### Added (Phase 5: basic observe)
- **Alerts.** Fixed rules watch every app, server, scheduled job and backup: Site down, Errors, Slow, Crashing, Stopped, Not reporting, Disk filling and nearly full, Deploy failed, Scheduled run failed or missed, Check-in missed, Certificate ending, and the backup problems from Phase 4. Each alert is sent once when it starts, reminded at most once a day, and once when it ends, saying how long it lasted ("shop-web is back after 12 minutes"). A problem that ends before its message goes out sends nothing. Rules end at a lower point than they start, so a value near the line does not flap.
- **The bell** at the top of every page counts open alerts and opens the newest. **Alerts** (in the new Monitoring group) shows what is open, worst first, with what happened, whether it matters and what to do, and what ended in the last 90 days. Developers can quiet an alert for an hour, a day or until it ends; admins can turn a rule off for one app or server. Home lists open alerts first.
- **When the control server is the one cut off**, Site down, Not reporting, Stopped and Crashing wait instead of raising false alarms, and a cut of over 10 minutes is told once afterwards.
- **Uptime.** Every public address is checked every minute, made for you; down only after two failures in a row. 90 days of daily bars, incidents, certificates read daily, and a path and expected word for admins to set.
- **Check-ins** for jobs that run inside an app: the job calls a URL when it finishes (or `/fail`), and you hear when it does not.
- **A service's Metrics:** CPU and memory with their peaks, and for an app with a site its requests, errors and response times. Server charts draw the peak too. Charts keep a point a minute for 7 days and a point an hour for 30 days ([decision 0010](docs/decisions/0010-metrics-storage.md)); the history already kept is rolled up, not lost.
- **Logs are kept and searchable:** each server keeps its apps' output for 14 days (up to 500 MB a day per app). Search by time, text and level, read the lines around any line, and see errors per time over the last day.
- Guide: [Alerts and uptime](docs/site/src/content/docs/alerts-and-uptime.md); the Logs and Metrics parts of [Run an app](docs/site/src/content/docs/run-an-app.md).

### What to do (Phase 5)
- Update the helpers (Servers, Helper updates) so they send app figures, site figures and errors per minute, and keep output. Until a server's helper is updated, its apps show CPU, memory and request charts as empty and their logs cannot be searched.
- Servers that have not reported for a long time raise **Not reporting** when this version starts. Remove servers you no longer use.
- Logs are kept under `/var/lib/stackstead/logs` on each server: allow for up to 500 MB a day per busy app, for 14 days.

### Added (Phase 4: backups)
- **Backups.** Every service's database (a dump), files (its volumes) and settings are backed up on a schedule to S3-compatible storage: Backblaze B2, Cloudflare R2, Wasabi, AWS or MinIO. Your servers do the work with restic, pinned to one release; each backup is encrypted and sends only what changed. Each storage gets its own copy, so one that fails leaves a backup "in one place only", never lost.
- **The backup key never leaves your servers in plain form.** Each server holds it in a form only it can open; the control server keeps only those locked copies and cannot read your backups. Owners download a **recovery kit** (the key and the restic commands to restore by hand), opened in the browser; showing it is kept in Activity.
- **Policies:** the Daily policy (03:00 UTC, keeping 7 daily, 4 weekly and 6 monthly points) is made with the first storage and followed by every service, new ones included. Add others, such as hourly for a busy database. **Keep for good** protects a restore point from retention.
- **Coverage** shows each service as covered, in one place only, late, failing or not backed up, with the reason; Home lists backup problems and counts covered services.
- **Restore into a test copy:** an app and its linked databases are restored into hidden copies on a network of their own, checked (health check, table counts), opened at a temporary address with a password shown once, then applied with an undo point, or discarded. Replacing the live data directly is there for admins, after typing the service's name. The data an apply replaces is kept 7 days for **Undo**.
- **Stackstead backs itself up** every hour (its database and data folder) to a storage the instance admin chooses, with a platform recovery kit that holds the platform key and the master key.
- **Notifications:** email (SMTP) and Telegram channels, per workspace and for the installation, used once a test message arrives. Backup failures, late backups and full storages are sent once when they start, then at most once a day, and once more when fixed.
- Guides: [Backups](docs/site/src/content/docs/backups.md), [Notifications](docs/site/src/content/docs/notifications.md).

### What to do (Phase 4)
- Add a storage in Backups, Storage, and test it, to start backups. Then download the recovery kit (owners) and keep it away from Stackstead.
- Servers download the restic image (`restic/restic`, pinned by digest) on their first backup; the control server downloads the restic program of the same version from GitHub on its first own backup, checked against its published checksum. Both need to reach the internet.

### Changed (the new frame)
- The dashboard has a new look and frame, from the redesign. A sidebar holds your workspace, **Find anything**, **New** and the menu (Home, Activity, Projects, Deployments, Servers). Inside a service, database, project, server or Settings the menu folds to icons and the thing's own sections take the sidebar; there are no tabs any more. Every section has its own address; old links with `?tab=` still work and land on the right section.
- **Home** starts with a greeting and one sentence, then the numbers, what needs attention (a server not reporting or nearly full, a failed latest deploy, changes waiting to deploy) beside the deployment running now, your projects with every service and its state, servers with their meters, and recent deployments. A new workspace gets a guide that ticks itself.
- **Find anything** (Ctrl K, or Cmd K on a Mac) finds services, databases, projects, servers, addresses, deployments (by commit or message), people and the names of variables, only in the projects you are in. It never searches or shows a variable's value.
- **New** makes a service, a database, a Compose import, a project, a server or a person from anywhere; what you cannot make is shown greyed with who can.
- **Deployments** lists every deployment in the workspace, running first. A deployment from a push now keeps the first line of its commit message and is titled by it.
- Settings has sections of its own: Members & roles, API tokens, Git, All connections, and for instance admins the Control server and This installation (people and workspaces together), and Your account. The theme and guidance hints moved to the account menu.

### Added (Phase 3: build from Git)
- Build from Git: an instance admin connects GitHub once (GitHub creates the app from Stackstead's settings, with read access to code and checks and nothing more), and workspace owners and admins add the accounts and organisations whose repositories their services build from. A service keeps its registry image and its Git source side by side; switching changes nothing until the next deploy, and switching back loses nothing.
- Deploy on push: a push to the branch an environment follows builds each affected service's image on its own server and deploys it. Watch paths limit which pushes deploy a service; deploy groups go together; a newer push replaces one still waiting; a deleted branch, a tag or a `[skip ci]` commit deploys nothing and the trigger log says why.
- Going live waits for the commit's GitHub checks (30 seconds when it has none, at most 30 minutes); a failed check stops the deploy and names it. Owners and admins can go live without waiting, recorded in Activity. Each service gets a check on the commit and the environment a GitHub deployment; GitHub being down never fails a deploy.
- The pipeline page: every step of a deployment on one time line, waiting drawn apart from running, with each step's log, searchable and saved with secrets removed. A failed deploy retries from the step that failed with the images already built. Each history entry says "Built from Git" with the commit or "From registry" with the tag.
- Build limits per server (CPU, memory, builds at once, build cache), from its size, changed by admins; a build that runs out of memory or disk says so plainly.
- A snapshot of each linked PostgreSQL database before a release step, the last three kept, and a restore that stops the linked apps, runs in one transaction (a failed restore changes nothing) and can roll the app back too.
- Rollback runs the exact image that ran, by its ID, whichever source the service uses now; the last five images of each service are kept. When one is gone, rollback offers to copy it from a server that has it or to rebuild its commit, labelled as a rebuild. Promote to an environment on another server copies the exact image through Stackstead's own connections, only the layers that server lacks.
- Building without a Dockerfile: Railpack works out how to build an app from its files (Node, Python, Go, PHP, Ruby, Java and more), pinned to one release checked against its published checksum, inside the same build limits.
- Optional: a registry login can take every build too, into one repository, each under its own tag (never `latest`).
- Guide: [Build from Git](docs/site/src/content/docs/build-from-git.md).

### What to do
- A deploy call from CI for a service that now builds from Git is refused with a message: remove the deploy step from that workflow once you switch.
- Servers that build need Docker 24 or newer and room on the disk for the build cache (10% of it by default).

### Fixed
These were the known issues of 0.2.0-rc.1.
- Apps keep answering while a server's helper restarts, crashes or updates itself. App names for the web proxy are now answered by a small service of their own, `stackstead-names`, which the helper installs and which keeps the last addresses it was given ([#134](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/134)). The helper update that brings this in is the last one with the few seconds of errors.
- Running apps change only with a deploy. A shared variable that went live with another service's deploy, a new address or a new database link no longer restarts other apps on their own; each one shows the change as waiting for its next deploy, naming what changed ([#133](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/133)).
- A deploy no longer fails when something else changes on the same server while its new version is being checked ([#132](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/132)).
- When the new version cannot reach the server, the deploy fails at the switch and the current version keeps running, instead of stopping it and reporting success ([#135](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/135)).
- A deploy token stops working once the person who made it can no longer see its project ([#136](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/136)).

## [0.2.0-rc.1] - 2026-11-07

### Added (Phase 2: running apps)
- Projects and environments: a project groups the services that work together, and each environment (production, staging) is a copy of them on one server, with its own private network where services reach each other by name. Owners and admins add an environment empty or as a copy of another; a copy brings the services with their settings and variables, staged, but never secret values, and its databases start new and empty.
- Apps from any image, public or private. A registry login saved in Settings, Integrations is picked by the registry the image comes from. Settings and variables changed in the dashboard wait as staged changes, with a bar to review, discard or deploy them.
- Deploys with no downtime: pre-deploy checks (missing variables, an image that cannot be found or is built for another processor, a domain that does not point here yet), then pull, the release step, new copies next to the old ones, health checks, the switch, and stopping the old copies. A failure at any step leaves the current version running. Deploy a tag, roll back to one of the last 5 deployments, and promote the exact image to another environment. Every deployment has a live log with secret values masked.
- Variables in three layers (automatic, shared by the environment, the service's own), secrets that show only "set" and that only owners and admins can reveal (recorded in Activity), files mounted from variables, and required variables taken from your `.env.example`.
- Health checks (http, tcp, a command, the image's own), copies, CPU and memory limits, one copy at a time for apps that must never run twice, a graceful stop, published ports, live output, and scheduled jobs with their runs.
- Deploying from CI: a deploy token for one service or deploy group, and one call that waits for the result, so a failed deploy fails the CI run. The `stackstead` command (downloaded from your control server) does the same, and registry watching deploys new images by itself. CI and registry deploys change only the image. A trigger log lists every request to deploy and what happened to it.
- Managed PostgreSQL 16, 17 and 18 (with pgvector if you want it) and Redis 8, with their data on a volume and their password never in the environment. Linked apps get `DATABASE_URL` or `REDIS_URL`. `stackstead db connect` opens a tunnel from your computer for your database tool or a coding agent; it is recorded in Activity and closes on its own.
- Addresses: every app gets a temporary sslip.io address at once, and owners and admins add their own domains with HTTPS certificates that renew by themselves. Connecting Cloudflare lets Stackstead make the DNS records, get certificates through DNS, and give all apps addresses under one domain of yours.
- Importing a Docker Compose file: each service becomes a Stackstead service, staged, with a report of everything that could not be carried over. Importing it again stages only the differences and never overwrites variables.
- Guides: [Run an app](docs/site/src/content/docs/run-an-app.md), [Deploy from CI](docs/site/src/content/docs/deploy-from-ci.md), [Databases](docs/site/src/content/docs/databases.md), [Domains and HTTPS](docs/site/src/content/docs/domains.md) and [Import a Compose file](docs/site/src/content/docs/compose.md).

- The `stackstead` command-line tool (sign in with an API token, deploy, `db connect`) downloads from your own control server, for Linux, macOS and Windows; the database page links to it.
- Servers whose Docker Engine is older than the current release are marked, with the command to upgrade it (Docker Engine updates with the server's packages, which Ubuntu's automatic updates skip).

Nothing to do for existing installs: servers added before need no change, and Docker is installed by the Add server command. Backups and building from Git come in later phases.

### Known issues
This is a pre-release for trying Phase 2 out, not yet for real apps. Fix before relying on it:
- While a server's helper restarts (for example when it updates itself), its apps answer with an error for a few seconds ([#134](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/134)).
- Running apps can be restarted without a deploy when a shared variable, an app's address or a database link changes ([#133](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/133)).
- Two deploys on the same server at the same time can make one of them fail ([#132](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/132)).
- If the new version cannot reach the server, a deploy can still stop the old one and report success ([#135](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/135)).
- A deploy token keeps working after its creator is limited to other projects ([#136](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/136)).

## [0.1.0-rc.1] - 2026-11-06

### Changed
- The product is now called Stackstead (working name Biokpo). Settings use the `STACKSTEAD_` prefix, the helper keeps its files in `/var/lib/stackstead-agent`, and the code lives at `github.com/Krafty-Sprouts-Media-LLC/Stackstead`. Nothing was released under the old name, so there is nothing to migrate.

### Added
- Repository foundation: control server and helper command-line entry points, contributor guide (`AGENTS.md`), decision records, continuous integration.
- `brain serve` runs the control server: the dashboard API, the helper port, and the hourly clean-up of metrics older than 30 days. `brain migrate` brings the database up to date and exits.
- Adding a server: the control server serves an install script at `/install.sh`. On Ubuntu 26.04 or 24.04, or Debian 13 or 12, it installs the helper, joins the server and starts the `stackstead-agent` service. Other systems get a plain message naming the supported ones.
- The dashboard is built into the control server, so there is nothing extra to install or host. It follows your system's light or dark setting until you pick one in the sidebar (the choice is kept in that browser), works on phones, and loads its fonts from the control server, not from third parties. Guidance hints can be switched off in the sidebar too. The screens arrive in the next updates.
- Installing a control server: `install-control.sh` sets up PostgreSQL 18, the control server and its service on Ubuntu 26.04 or 24.04, or Debian 13 or 12, then prints a one-time link to create your account. No domain is needed: the dashboard gets a free address from the server's IP (for example `https://49-12-188-31.sslip.io`) with automatic HTTPS. If the free certificate cannot be issued yet, the dashboard uses a private one until it can, and switches over on its own.
- Using your own domain: instance admins can move the dashboard to their own domain. Stackstead checks that the domain points to this server and gets its certificate before switching, and the old address keeps working by redirecting. This is in Settings, Control server, which also shows the current address, the older addresses that redirect, and how HTTPS works.
- Signing in: the dashboard now has its first-time setup, sign-in, two-step code, invite and password-link screens. Opening the dashboard without a session goes to sign in and returns to the page you asked for afterwards; while setup is still needed, every page goes to setup. The account menu (top right) signs you out.
- Dashboard screens for each workspace: Home (how the servers are doing, with their usage, and the latest changes), Servers (live status, size, CPU, memory and disk, and Add server with a one-command install that says when the server has connected), a page per server (usage with a "?" explaining each number, charts for 1 hour to 30 days that leave a gap where the helper could not report, rename, and remove for owners after typing the name), and Activity (filter by people or scheduled). The workspace switcher lists only the workspaces you belong to.
- Settings: turn on two-step sign-in by scanning a QR code (or typing the key). Instance admins see every workspace and can create one, which gives them an invite link for its first owner.
- People and roles: workspace admins list members, change roles, remove people and revoke pending invites; anyone can leave a workspace. Only owners give or take away the owner role, and a workspace always keeps at least one owner. Instance admins see every account (with how many workspaces each is in, never which), reset two-step sign-in, hand out single-use password links valid for one hour, and grant instance admin; the installation always keeps at least one. All of this is in Settings: Members & roles for each workspace (invite several people at once and get a link to send each; Stackstead does not send email yet), and People for instance admins.

- Releases and updates: pushing a version tag builds a private release (the control server and helper for x86_64 and ARM, the installer and checksums). `make deploy` installs or updates a control server over SSH from your computer. Updates check every file, update the database before switching, and go back to the previous version by themselves if the new one does not start.

### Fixed
- A helper no longer stops for good when the control server's database is briefly unavailable while it connects; it reconnects instead. Only a server that was really removed stops its helper.
- When your session ends while the dashboard is open (it expired, you signed out elsewhere, or your password or two-step sign-in was reset), the dashboard takes you to sign in and back to the same page afterwards, instead of showing "Please sign in" everywhere.
- Leaving a workspace, or being removed from it, while looking at it now says so plainly instead of showing an error.
- Add server says "Connected" only when the new server has really called in, even if another server has the same name.

### Security
- Changes sent to the control server without the JSON header are refused, including ones without a body. Before, a page on another subdomain of the same site could make a signed-in person's browser leave a workspace, sign out, or (for an instance admin) reset someone's two-step sign-in.
- The helper trusts only the one control server certificate named in the join command. Before, extra certificates in the downloaded file were trusted too.
- A helper whose server was removed while it was offline now stops instead of retrying forever. It stops only on the control server's dedicated "removed" answer (410), never because the control server briefly could not check it.
- Sign-in attempts are now limited per account across all addresses (30 per 15 minutes), as well as per address. The account limit does not apply on addresses the account signed in from before, so it cannot be used to lock you out of your own network.
- Invite links can be used by whoever holds them until email delivery exists. See decision 0006.
