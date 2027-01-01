---
title: Run an app
description: Add an app, deploy it with no downtime, then set its variables, health check and copies, and roll back when a version goes wrong.
---

**What you will do:** add your app with **Add an app**, deploy it, and learn how to change it afterwards. Every setting you change waits as a staged change until you deploy it. A deploy starts the new version next to the old one and switches visitors over only after its health check passes, so a failed deploy leaves the current version running.

An app is what you add and look after in the dashboard: its parts (the web side, a worker, a database), its addresses, its variables and its deploys. This page follows one app from its first deploy to its rollbacks.

## Before you start

- You need at least one [server](add-a-server.md) that shows **Online**. Its install command also installs Docker, which runs your apps.
- The server's ports **80 and 443** are open to the internet, for the app's address and its HTTPS certificate.
- For **GitHub**, your app is in a repository that Stackstead may read. If its image is built by your CI and pushed to a registry, see [An app your CI builds](an-app-your-ci-builds.md).
- Who can do what (see [People and roles](people-and-roles.md)):
  - **Owners and admins** add apps, add copies of an app, and add databases.
  - **Developers** and above add parts, change settings and variables, deploy and roll back.
  - **Viewers** see status, deployments and runs, but not settings or an app's output.

## Steps

### Add the app

1. Choose **Create**, then **App** (or **Add an app** on the **Apps** page).
2. Under **Where its code is**, choose **GitHub**, **Docker image**, **Compose**, or **Dokploy**. For GitHub, pick the repository. For an image or a Compose file, enter the source and choose **Read it**. From Dokploy opens the Moves page in Stackstead.
3. Read what Stackstead proposes, change what you want different, and choose **Deploy**. [Add an app](add-an-app.md) goes through every step.

The app's page opens as **Overview**, with **Deployments**, **Metrics**, **Logs**, **Terminal**, **Files** and **Database** in the app's own menu beside it, and under **Change it** its **Settings**, **Environments**, **Setup checklist**, **Variables** and **Addresses** (on a phone or a narrow window most of them are tabs, and the menu has them all).

An app with more than one part shows its parts across the top of **Settings**, **Logs**, **Metrics**, **Terminal**, **Variables** and **Database**. Choose one there and the page is about that part; **All of** the app is the first choice where a page can show them together. The part stays chosen as you go from one of these pages to the next.

Overview puts first what needs you, as a warning with its fix, under the app's name and state. Below it, **Architecture** draws the app's parts and the links between them (a part links to another when its variables name it), as **Orbit**, **Map** or **List** (Orbit draws up to ten parts; a bigger app opens on List). Orbit's moving dots show links, not requests: **Pause animation** stops them, and they start stopped when your device asks for reduced motion. Choosing a part shows it beside the drawing with its CPU, memory and last 10 minutes; **Details** opens everything about it, such as **How to connect**, **Look inside** for a database, its backups and what changed. An app shows its first letter until you give it an icon: **Settings**, **Icon**, **Change** (owners and admins). The pin beside **Deploy** keeps the app in the menu under **Pinned apps**; the **+** there, or **Manage pins** on **Apps**, lists every app to pin. Below the drawing are the setup and backup links, **Copies and previews**, **Performance** and **What happened**.

### Add a part from an image

An app can have more parts than the ones Add an app made: a worker, a small service, an image from a registry.

1. Open the app. In the header, open **More** (the `⋯` button) and choose **Add a part**.
2. In the **New service** dialog (it names the copy, such as production), choose **From an image**. The other choices are **From GitHub**, **From a Compose file** and **Database**.
3. Fill in:
   - **Image**: `ghcr.io/your-org/booking-worker` (without the tag).
   - **Tag**: `v2.3.1`. It starts as `latest`.
   - **Name**: `booking-worker`. The app's other parts reach it by this name.
   - **Port (optional)**: the port it listens on, for example `8000`. Leave it empty for a worker with no address. Stackstead reads the image's own port from its registry and proposes it.
4. Under **Registry login**, the dialog says which login it will use. A login is picked by the registry the image comes from: with a login saved for `ghcr.io` it says *Signs in to ghcr.io as your-github-user, with the login saved in Settings, General.* Without one it says the image is pulled as public.
5. Choose **Add service**.

The dialog says *Added booking-worker* and *Not deployed yet*. Choose **Open booking-worker** to set its variables and health check before the first deploy, or **Done**. The part joins the app's deploy group, and reads the app's shared variables that reach it.

### Deploy it

1. When something waits, a bar at the foot of the app's pages says *1 change waiting* and what kind. Choose **Review** to see each change, or **Deploy**. An app that has never been deployed says *booking has not been deployed yet*, with **Deploy for the first time**.
2. The **Deploy** dialog (also the **Deploy** button in the app's header) shows **Staged changes it takes live**, the pre-deploy checks under **Before deploying**, and **What happens**.
3. Choose **Deploy now**.

## What you should see

The bar, after adding a part:

```text
1 change waiting
A deploy from CI or the registry takes only the new image; these changes wait for a deploy from here.
```

For the first deploy the dialog says *Nothing runs yet, so nothing is interrupted.* and, when nothing is wrong, **All checks passed** with *Required variables are set and nothing stops the deploy.* Its **What happens** list:

- The image is downloaded and the service starts for the first time
- The release step, if there is one, runs once before it starts
- Visitors reach it only after its health check passes
- If anything fails, nothing else changes: fix it and deploy again

The **Deployments** tab follows the deploy live. Its log reads like this:

```text
14:02:11  Deploying booking-api to v2.3.1 on app-02
14:02:11  Downloading ghcr.io/your-org/booking-api:v2.3.1
14:02:19  Starting 1 new copy of booking-api
14:02:21  Checking booking-api is healthy (http)
14:02:24  Switching traffic to the new version
14:02:24  Stopping the old copies of booking-api (up to 30s each)
14:02:25  Done: deployed v2.3.1
```

When it is done the bar says *Your changes are live*. On the app's **Addresses** tab you find its temporary address, for example `booking-api.203-0-113-7.sslip.io`, marked as for testing. To use your own domain, see [Domains and HTTPS](domains.md).

## Staged changes

Changes to settings and variables made in the dashboard are not applied at once. They wait as staged changes, and the **Variables** and **Settings** tabs show a dot while they have one.

- **Review** opens the list of every change as what is live now and what it becomes. Secret values are never shown, only whether they are set.
- **Undo** on a row drops that one change: *Undone. (the change) is back to what is live.* **Undo all** drops every change: *Every change undone. Nothing changed on the server.*
- **Deploy** takes all staged changes live.
- For an app that has never been deployed, the bar lists what Add an app set up. Those are not changes to undo: nothing runs until the first deploy.

Deploys from CI and from registry watching change only the image. Staged changes wait for a deploy from the dashboard, and the trigger log says how many were left out, for example *deployed v2.4.0; 2 staged changes were not included*. Address changes are the exception: they apply at once and are not staged.

## Deploying

Each deploy runs the same steps, in this order. The **Deployments** tab shows them for every deployment.

1. **Checks.** Pre-deploy checks look for setup mistakes before anything changes. Each problem says what is wrong, whether it matters, and **What to do**. A problem marked **Blocks the deploy** stops it; the dialog says *Fix what blocks it first.* A **Warning** is shown and logged, and the deploy goes ahead.
2. **Pull.** The server downloads the image.
3. **Release step.** If the part is in a deploy group with a release step, it runs once while the old version keeps serving. See [Databases](databases.md#run-migrations-with-the-release-step).
4. **Start new copies** next to the old ones.
5. **Health check** of every new copy.
6. **Switch.** Visitors go to the new version.
7. **Stop old copies**, each after its graceful stop.

A failure at any step leaves the current version running. The deployment then says which step failed, why, and that the version before it kept running.

To deploy another version, choose **Deploy** in the app's header, then **Deploy a tag**, and type the tag, for example `v2.4.1`. The button becomes **Deploy v2.4.1**. **The current tag again** pulls the current tag again and runs what it points at now.

Only one deploy of a part runs at a time. A second one waits, and the trigger log says *waiting for the deploy that is running to finish*.

## Settings

**Settings** is one page. What people most often come to do is first: give it more memory, add an address, change a password or key, go back to an earlier version, bring back older data, restart, stop. Under it is every setting in plain words. Settings few people need are folded in their group, under a line that ends in "for experts", each with its technical name (**Also called**).

- **All of** the app has what its parts share: its name and icon (**About this app**), **New versions**, **Backups** and **Tell me when**. Choose a part at the top for what is its own: its **Size**, **Checking that it works**, **How it runs**. **Delete** is last.
- **What do you want to change?** finds a setting by its plain name or its technical one, in the app and every part at once.
- **Only what I changed** shows what differs from its default, with **Reset** beside each.
- **Next deployment** or **Restarts part** beside a setting says when a change takes effect. Without either, it applies at once.
- Copies of the app and previews are on **Environments**, addresses on **Addresses**, and passwords and keys on **Variables**.

### Its ID, and what it has on the server

**Settings** shows the app's **ID**, with Copy. Each part has its own. An ID never changes, also when the app is renamed or moved, and the names of its volumes carry it.

**See it all** lists what this copy of the app has on its server by the names the server uses: its running copies, its files and data with their sizes, and its network.

**Search** finds an app, a part or a volume by its ID, or by a piece of it, and says which app a deleted app's volume came from.

In the server's terminal, `docker ps --filter label=stackstead.app=NAME` lists what the app runs. It carries that label from its next deploy on.

## Variables

The **Variables** tab lists every variable the app gets, one row for each name. **Goes to** says who reads its value: **Every part**, or the part's name (*web and 3 others*). When parts read different values the row says how many, such as **2 values**; open it to see each value with the parts that read it. Choose a part across the top to see only what that part reads, and whether each is **Its own** or **Set for every part**. Under it, choose a **List** or a **.env file**, and **Find a variable** searches the list. **All**, **Secrets** and **Pending** (changes that wait for a deploy) narrow it; a dot marks a secret.

With **All of** the app chosen, the **.env file** shows every variable with a plain value, grouped under headings that say where each goes, such as `# Every part` or `# Only web, worker`. Change a value and it changes there; a new line goes to the parts its heading names. A file pasted without headings changes the values of the names it has and never where they go; its new names go to every part. A line you take out stays as it is: remove a variable in the list. Secrets are never in the file.

The list is in groups:

| Group | What it is |
|---|---|
| **Needs a value** | Names the app cannot deploy without: the Compose file marked them required (`${NAME:?why}`) or a value points at one that is empty. A deploy from the dashboard waits until each has a value. **Not needed** takes a name off a part's list when the app has stopped using it. |
| **Yours** | Values you or Add an app set. |
| **Set by Stackstead** | Made from the app's parts and addresses, read only: `PUBLIC_URL`, the address of each database (`DATABASE_URL`, `REDIS_URL`) and the `STACKSTEAD_*` names. They follow by themselves: move the database and `DATABASE_URL` follows. |
| **Kept from .env.example** | Values your app's example file gave. Change one if it is wrong for this server. |

To add one, fill the row at the top of the table: a **Name** (for example `SMTP_HOST`), its **Value**, **Goes to** (**Every part**, or one part only), then **Add**. Paste a whole `.env` into **Name** to add many at once.

To change one, choose its pencil. Type the new value and tick the parts that get it under **Which parts get it**: tick them all and it is one value for every part, tick some and the parts you leave out keep what they have. **Remove it** is in the same place, and says first which parts lose the value. A change is staged and shows what the value was; **Undo** drops the name's changes.

### A value you set is not used

A part's own value comes before the one for every part, also when the part's own is empty. The row then says *Empty on web. The value you set for every part is not used there.* This happens in apps added from a Compose file before Stackstead 2.0.9, where a line such as `S3_BUCKET: ${S3_BUCKET:-}` was saved as an empty value.

Choose **Use it**, or **Use the values for every part** above the list for several at once. The empty values go, staged like any change, and the parts read yours from the next deploy. Nothing is changed by itself, because a part may need a value to be empty: leave that one as it is. The **Empty** filter lists them.

Under the list, **Send email through the workspace's mail** has a switch for each part ([Mail](mail.md)).

Passwords and keys are kept as secrets: shown only as set, hidden from logs and the assistant. An owner or admin can show one; showing it is recorded in Activity. On a copy that is not production, **Use in previews** lets previews of your own pull requests have a secret; it is off until an owner or admin turns it on, and production's secrets never reach a preview. A value holds at most 64 KB. In every deployment log and the trigger log, each secret value is replaced with `••••`. Variables the whole app shares are set with **Goes to** on **Every part**. A part's own value wins over a shared one, and a shared one over an automatic one.

## Health checks

The health check decides when a new version is ready; visitors switch only after it passes. Set it in the part's **Settings**, under **Checking that it works**, in **How Stackstead checks it**:

| Choice | It passes when |
|---|---|
| **A path answers (http)** | A GET on the path (for example `/health`) and port answers. |
| **The port takes connections** | The port accepts connections. |
| **A command exits with 0** | A command run inside the app, for example `pg_isready`, exits with 0. |
| **The image's own check** | The image's own HEALTHCHECK passes. If the image has none, the deploy says so and uses "stays up for 10 seconds". |
| **Stays up 10 seconds (weak)** | The copy does not stop in its first 10 seconds. |

A new part starts with **Stays up 10 seconds (weak)**: a version that starts but cannot answer requests still goes live. Use **A path answers (http)** for anything with a web side.

**Time it gets to start** (for experts) is how long a new version may take to pass before the deploy fails: 5 min by default.

## Start after other parts

A part can wait for others to be healthy before it starts. In the part's **Settings**, under **Checking that it works**, open the lines for experts: **Start it after** lists the parts it waits for.

- When they deploy together, the part's new copies start only once those parts' new copies pass their health check. In an app's deploy, the parts it waits for deploy first.
- If one never gets healthy, the part does not start, and the deploy says which part it waited for.
- Parts that wait for each other are refused at the checks.
- A Compose file's `depends_on` with `condition: service_healthy` is read as **Start it after** when you import it ([Compose](compose.md)). A plain `depends_on`, and one on a database Stackstead runs (which is healthy before any part starts), orders nothing.
- The waited-for part needs a real health check (not **Stays up 10 seconds (weak)**) for "healthy" to mean something.

## Copies and graceful stop

Choose the part at the top of **Settings**. These are under **Size** and **How it runs**, some of them folded for experts:

- **Copies running at once**: more copies share traffic and keep the app up during restarts. Up to 20.
- **Memory**, and **Processor**. If the part goes over its memory, it is restarted. **Give it more memory** at the top of Settings shows what it uses now and at its highest beside the choices.
- **Memory for a built-in browser**: the size of `/dev/shm`, Docker's 64 MB unless you choose more. Headless Chrome (Puppeteer, Playwright) needs more, often 1 GB. It counts toward the memory limit.
- **Folders it keeps**: the list says each volume and where it is mounted. Parts of one copy that name the same volume share it; one mounted **read-only** can only read it, so one part can write a folder the others only read. Volumes and read-only come from Add an app, a Compose file (`:ro`), or the assistant.
  - **Sharing, for apps with workers.** A web part, its workers and its scheduler can name the same volume (say `media`) and see the same files. A volume is kept on a server, so the parts that share one must run on the same server. A part with more than one copy that writes to a volume gets a warning at deploy: most apps expect to be the only writer.
  - **Backups and restores.** Each part backs up the volumes it has, so a shared volume is in each of their backups; the files are sent once, since only changes are sent. Restoring one part's volume and applying it switches every part that shares the volume, and the dialog names them first.
- **Change versions without a break**: on by default, so the new copy starts next to the old one. Turn it off only for apps that must never run twice, such as one using a SQLite file or a lock. Then Stackstead stops the old copy before starting the new one: a few seconds of downtime on each deploy.
- **Time to finish before it stops**: how long a copy gets to finish open requests after it is asked to stop, before it is stopped hard. 30 s by default.

## Stop and start an app

**Owners and admins** can stop an app without deleting it: open the app, press the **More** button (the three dots), and choose **Stop**; **Stop the whole app** at the top of its **Settings** does the same. To stop one part only, choose it at the top of **Settings**, then **Stop** beside the other things to do.

- Every part stops, the databases last. Each has its own stop time, up to 2 minutes, to finish.
- Settings, variables, files, databases, addresses and backups are kept.
- Visitors see "This site is not running right now." The site is not checked, and no alert says it is down.
- Nothing starts it by itself: not a push, a new image, a deploy from CI, a schedule or a restart of the server. A deploy is refused and says why.

**Start** takes the place of **Deploy** while the app is stopped. The app comes back as it ran before; changes waiting for a deploy still wait. If something was pushed while it was stopped, choose **Deploy** after it has started.

## Published ports

Web traffic reaches the app through its address. For traffic that is not web, such as SMTP or MQTT, the part's **Settings**, **How it runs**, has **Doors that are not a website** among its lines for experts: ports opened on the server straight to the part, around the web proxy. Ports 80 and 443 belong to the web proxy; add an address instead on the **Addresses** tab (**Its addresses**, **Open Addresses**).

## Logs

The **Logs** page is one stream of the app's output, newest line first, with its filters above it:

- **Search logs**: matched as it is written, never as a pattern. Press Enter.
- **When**: **Live** (new lines as they happen, with **Pause**), **The last hour**, **The last 24 hours** or **The last 7 days**. Choose a bar above the lines to see only its time; **Full range** goes back.
- **The parts across the top**. All of the app is shown until you choose one, so a worker's lines and the web part's read together, each line named for its part. A part that wrote errors in what is shown says how many.
- **Level**: **Errors**, **Warnings** or **Info**, guessed from the words in each line.

**Save search** keeps a search with its part and level in your browser, up to five per app; **Clear** takes the filters off. Choose a line for **Log context**: the lines around it, with **Copy link**, **Copy lines** and **Ask why**. Lines from a copy that has since stopped are kept and marked. The download button copies or saves what is shown. Servers keep each app's output for 14 days (up to 500 MB a day per app). A link from an alert opens the page at the moment the problem started. **Search anything** (Ctrl K) searches the last 24 hours of every app's logs from three characters.

Performance, the timeline and each part's use are under the lines. Choose a stop or a deploy there, or a point on the chart, and the lines show the five minutes either side of it.

Secret values are replaced with `••••` before they leave the control server. Viewers do not get this page: output can contain personal data or secrets the app prints.

## Files

The **Files** tab shows what is kept in each of the app's volumes, the places its data lives between deploys. With more than one, they are across the top; choose one to open its folders.

- **Anyone who sees the app** lists names, kinds and sizes. Nothing inside a file is shown to them.
- **Developers and up** open text files (up to 1 MB), save changes in place, make folders, rename and delete. They also **upload** a file of any size and **download** a file, or a folder as a `.tar.gz`. Each change is in Activity with its volume and path, never its contents. A download is not recorded in Activity.
- **Admins and owners** also open, change and delete files whose names look secret: `.env` and `.env.*`, `wp-config.php`, `*.key` and `*.pem`. A developer who opens one is told it is a secret file and that only an admin or owner can open it.
- A **read-only** volume shows and downloads its files and changes nothing: "This volume is read-only, so nothing can be changed in it."
- A deleted file **stays in last night's backup**.

The files are reached by a short-lived container that mounts only that one volume and runs as the app's own user, so it works while the app is stopped and when the image has no shell. Links are never followed out of the volume.

An upload is written to a temporary file and only replaces the old file once every byte has arrived, so an upload that breaks off leaves the old file as it was. A folder archive leaves out secret files unless you are an admin or owner.

### SFTP

For FileZilla or a script, an **admin or owner** can turn on **SFTP** for one volume from the card under its folders. It stays on for 7 days, then turns itself off.

- **Sign-in:** turning it on makes a sign-in just for it. By default that is a private key to download; you can choose a password instead. Either one is shown once.
- **Connecting:** the card shows the host, port, user and the server's host key.
- **What it can reach:** only that volume, with no shell and no forwarding. A read-only volume stays read-only.
- **Disk space:** a write that would leave the server's disk with less than 1 GB free is refused.
- **Resuming:** resuming an upload (FileZilla's resume, `reput` or `put -a`) is not supported. Upload the whole file again.
- **Activity:** every sign-in and every changed file is recorded.
- **Turn off:** ends every open session at once.

The port is open only while SFTP is on. A firewall in front of the server, such as a cloud security group, must allow it too.

## Metrics

The **Metrics** page puts what happened beside the numbers:

- **Performance**: requests, response time, error rate, uptime and memory over 1 hour, 24 hours, 7 days or 30 days. A deploy or a stop is a mark on the chart.
- **Timeline**: the deploys and the copies that stopped in that time, with their exit code. Choose one, or a point on the chart, and **Logs** opens at that moment.
- **Resource use by part**: each part's CPU, its memory against its limit, and its restarts today. Choose a part, here or across the top, for its own charts: its CPU and memory with the highest reading beside the average, so a short spike still shows on a long range, and for a part with a site its client (4xx) and server (5xx) errors and its response times (the median and the slowest 5%).
- **Disk**: what the app keeps on its server, how much it grew this week, a chart of 30 days, and each volume's size. See [A server's disk](server-disk.md#what-grew).

Charts keep a point a minute for 7 days and a point an hour for 30 days. The dashed line is the time before: the same hour yesterday, or the 24 hours, 7 days or 30 days before. It answers "is this normal?". Choose its name under the chart to hide it.

**Suggest an alert.** When a chart has a spike (a point at least twice the typical value, and at least 20 requests a minute, 500 ms, 50% CPU or 80% of a memory limit), a box says so ("Requests more than doubled at 11:00, to 850 a minute, then went back") with **Suggest an alert**. It opens a limit already filled in: half-way between the usual and the spike. See [limits](alerts-and-uptime.md#your-own-limits).

See [Alerts and uptime](alerts-and-uptime.md) for what Stackstead tells you about them.

## Roll back

On the **Deployments** page, choose **Roll back…** and the deploy to go back to, or open a deployment that succeeded and choose **Roll back to this…**. The confirmation says:

> Runs the image and settings of the deployment from (its date) again. Database changes are not undone, and variables keep their current values. The version running now is kept, so you can deploy it again.

Each deployment keeps a snapshot of its image and settings, so any of them can be rolled back to. The server keeps each part's live image, and for an image built from Git the one before it; a rollback to an older registry image downloads it again. A rollback runs the same steps as any deploy, so it has no downtime either.

## Copies of an app

An app can have more than one copy of itself, such as production and staging, each with its own addresses, variables and private network on one server. The copy switch under the app's name lists them: each says which branch it follows and which commit is live. Choose one and every tab shows that copy.

**Every copy and preview**, under **Copies and previews** on Overview, opens the app's **Environments**: every copy, with its state, branch, live commit, address and server, and the app's previews from pull requests. **Change** beside the previews opens their rules: whether each pull request gets one, what it is copied from, its password, how many at once.

Owners and admins add one with **Add a copy** at the foot of that list (**Add a copy, like staging** while the app has only production).

- **Start as** **A copy of production** copies its parts with their settings and variables, staged. Choose **Make the copy**. Nothing runs until its first deploy.
- Secret values are never copied. The dialog lists them, and they become required variables, so the first deploy is blocked until they are set.
- Databases in the copy start new and empty.
- **Start as** **Empty** gives a copy with no parts.

Promoting a whole copy to production, shown as **Promote** with **Coming soon**, is not built yet. One part can be promoted: on staging's **Deployments**, choose **Promote**, the part, and where it goes. The exact version you tested goes live there; that copy keeps its own variables, addresses and settings.

### Which copy is production

Production is a **stored mark** on the app, not a name. The copy with the globe in the copy switch is production, whatever it is called; renaming a copy never moves it.

- **A new app's first copy** is production. Apps that existed before kept the copy that was named `production`, or else their oldest copy, so nothing changed for them.
- **If the production copy is deleted**, the mark moves to the app's oldest remaining copy.
- **Only an owner moves it:** **Settings**, **Tell me when**, and among its lines for experts **Which copy is the real one**, choose the copy. Admins and developers see it and the words "Only an owner changes it." Choosing the copy that already is production changes nothing. Activity records the change.

What the mark decides: whose outages wake people (every other copy is quiet unless you make it **as loud as production**, see [Alerts](alerts-and-uptime.md)), which copy **Run it anyway** treats as production in a terminal ([Terminals](terminals.md)), which copy Logs and a deleted app's restore open first, and which copy the copy switch puts first.

## Scheduled jobs

A part with a schedule is not kept running: it starts for each run and stops when the command exits.

1. In **Settings**, choose the part at the top, and under **How it runs** set **Run it only at certain times**.
2. Write a five-field cron, like `0 3 * * *` for every day at 03:00 UTC. Schedules are always read in UTC, whatever the server's own time zone.
3. The change is staged. Deploy it.

The part's **Runs** list shows each run with when it started, how long it took, its exit code and its output. If a run is still going when the next one is due, the next one is skipped, with the output `skipped: the previous run is still going`. The last 100 runs are kept.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| `booking-api is missing APP_KEY` with **Blocks the deploy** | The app reads these when it starts; without them it usually fails to start or misbehaves. | Give it a value on the **Variables** tab, under **Needs a value**, then deploy again. |
| `The image ghcr.io/your-org/booking-api:v2.4.1 cannot be found. Check its name and tag.` | The server cannot download it, so the deploy would stop at its first step. | Check the image name and tag (is the new version pushed yet?). For a private image, add a registry login in **Settings, General**. |
| `ghcr.io refused to let Stackstead read ghcr.io/your-org/booking-api:v2.4.1. Add or fix the registry login in Settings, General.` | The server would not be able to download it either. | Add or fix the login for ghcr.io in **Settings, General**, under **Registry logins**. For GitHub, the token needs the `read:packages` scope. |
| `The image ghcr.io/your-org/booking-api:v2.4.1 is built for amd64 only; this server is arm64.` | It cannot run on this server's processor. | Build the image for both (`docker buildx build --platform linux/amd64,linux/arm64`), or deploy to a server with the image's processor. |
| `shop.example.com does not point to this server yet` with **Warning** | People visiting shop.example.com will not reach this app, and its HTTPS certificate cannot be issued. The deploy still goes ahead. | Fix the DNS record as the warning says. See [Domains and HTTPS](domains.md). |
| `booking-api did not answer on port 8080 within 5 min. It listens on 8000: set the port to 8000.` | The deploy failed at the health check; the current version keeps running. | Set the port in the part's **Settings** (and the health check's port), then deploy again. |
| `booking-api stopped (exit code 1) before it was ready.` | The new version crashed on start; the current version keeps running. | Open the deployment's log, fix the cause (often a missing variable), then deploy again. |
| `The server app-02 is not connected. Check it in Servers; deploy again once it is back.` | Nothing changed. | Check the server in **Servers**, then deploy again. |
| `The release step exited with code 1. The new version did not start; …` | The release step failed before any new copy started. What it ran before it stopped, such as a migration, is not undone. | Read the release step's output in the deployment log, fix it, and deploy again. |
| `The release step ran out of memory at its 512 MB cap. …` | The step needed more memory than the part's limit, which the release step runs with. | Give the part a higher memory limit in its settings, then deploy again. |
| `The control server restarted during this deploy; nothing changed.` | The deploy was cut short before it switched. | Deploy again. |

More in [Troubleshooting](troubleshooting.md).
