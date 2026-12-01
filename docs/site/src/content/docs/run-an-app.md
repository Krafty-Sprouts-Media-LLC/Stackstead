---
title: Run an app
description: Put an app from an image on one of your servers, set its variables and health check, deploy it with no downtime, and roll back or promote it.
---

**What you will do:** make a project with an environment such as production, add your app from an image, and deploy it. Every setting you change waits as a staged change until you deploy it. A deploy starts the new version next to the old one and switches visitors over only after its health check passes, so a failed deploy leaves the current version running.

## Before you start

- You need at least one [server](/add-a-server/) that shows **Online**. Its install command also installs Docker, which runs your apps.
- The server's ports **80 and 443** are open to the internet, for the app's address and its HTTPS certificate.
- Your app is a ready image in a registry, for example `ghcr.io/your-org/booking-api:v2.3.1`. For an app in a GitHub repository, [Add an app](/add-an-app/) does everything on this page for you, and [Build from Git](/build-from-git/) builds it on your server.
- Who can do what (see [People and roles](/people-and-roles/)):
  - **Owners and admins** make projects and environments, and copy environments.
  - **Developers** and above add services, change settings and variables, deploy, roll back and promote.
  - **Viewers** see status, deployments and runs, but not settings or an app's output.

## Steps

### Make a project and its first environment

1. Open **Projects** and choose **New project**.
2. Enter a name, for example `Booking`, and choose **Create project**.
3. The dialog asks you to **Add a first environment to Booking**. Keep **Environment name** as `production` (lowercase letters, digits and dashes) and pick the **Server** it runs on. Choose **Add environment**.

An environment is one copy of the project on one server. Services in it reach each other by name on its own private network.

### Add your app from an image

1. On the project page, choose **New service**, then **From an image**.
2. Fill in:
   - **Image**: `ghcr.io/your-org/booking-api` (without the tag).
   - **Tag**: `v2.3.1`. It starts as `latest`.
   - **Name**: `booking-api`. Other services reach it by this name.
   - **Port (optional)**: the port the app listens on, for example `8000`. Leave it empty for a worker with no address.
3. Under **Registry login**, the dialog says which login it will use. A login is picked by the registry the image comes from: with a login saved for `ghcr.io` in **Settings, Integrations** it says *Signs in to ghcr.io as your-github-user, with the login saved in Settings, Integrations.* Without one it says the image is pulled as public.
4. Choose **Add service**.

The dialog says *Added booking-api* and *Not deployed yet*. Choose **Open booking-api** to set its variables and health check before the first deploy. Until then its page says *Nothing runs until its first deploy. Its settings wait as staged changes until then.*

### Deploy it

1. At the top of the project page or the service page, the staged changes bar shows what is waiting. Choose **Review** to see each change, or **Deploy**.
2. The **Deploy booking-api** dialog shows the staged changes it takes live, the pre-deploy checks under **Before deploying**, and **What happens**.
3. Choose **Deploy now**.

## What you should see

The staged changes bar, after adding the service:

```text
1 change not deployed yet in production. Nothing changes on the server until you deploy them.
Deploys from CI or registry watching change only the image; staged changes wait for a deploy from here.
```

For the first deploy the dialog says *Takes 1 staged change live. Nothing runs yet, so nothing is interrupted.* and, when nothing is wrong, **All checks passed** with *Required variables are set and nothing stops the deploy.* Its **What happens** list:

- The image is downloaded and the service starts for the first time
- The release step, if there is one, runs once before it starts
- Visitors reach it only after its health check passes
- If anything fails, nothing else changes: fix it and deploy again

The service's **Deployments** section follows the deploy live. Its log reads like this:

```text
14:02:11  Deploying booking-api to v2.3.1 on app-02
14:02:11  Downloading ghcr.io/your-org/booking-api:v2.3.1
14:02:19  Starting 1 new copy of booking-api
14:02:21  Checking booking-api is healthy (http)
14:02:24  Switching traffic to the new version
14:02:24  Stopping the old copies of booking-api (up to 30s each)
14:02:25  Done: deployed v2.3.1
```

When it is done the service page says *Running v2.3.1 with 1 copy.* Under **Addresses** on its **Overview** you find its temporary address, for example `booking-api.203-0-113-7.sslip.io`, marked *Temporary, for testing*. To use your own domain, see [Domains and HTTPS](/domains/).

## Staged changes

Changes to settings and variables made in the dashboard are not applied at once. They wait as staged changes, and each Setup section of a service shows **Staged** while it has one. Choosing **Stage changes** in a section says *Staged. It goes live with the next deploy from the dashboard.*

- **Review** lists every change as what runs now and what it becomes. Secret values are never shown, only whether they are set (`not set`, `set`, `set, changed`, `removed`).
- **Discard** on a row undoes that one change: *Discarded the change to replicas. It is back to what is running.* **Discard all** undoes every change on the bar: *Discarded. Settings are back to what is running.*
- **A new service is one change**, listed as *Service: not there, added* with *Added. Nothing runs until its first deploy. To drop it, delete the service.* It has no Discard button; delete the service instead.
- **Deploy** takes all staged changes live.

Deploys from CI and from registry watching change only the image. Staged changes wait for a deploy from the dashboard, and the trigger log says how many were left out, for example *deployed v2.4.0; 2 staged changes were not included*. Domain changes are the exception: they apply at once and are not staged.

## Deploying

Each deploy runs the same steps, in this order. The **Deployments** section shows them for every deployment: **Checks**, **Pull**, **Release step**, **Start new copies**, **Health check**, **Switch**, **Stop old copies**.

1. **Checks.** Pre-deploy checks look for setup mistakes before anything changes. Each problem says what is wrong, whether it matters, and **What to do**. A problem marked **Blocks the deploy** stops it; the dialog says *Fix what blocks the deploy first.* A **Warning** is shown and logged, and the deploy goes ahead.
2. **Pull.** The server downloads the image.
3. **Release step.** If the service is in a deploy group with a release step, it runs once while the old version keeps serving. See [Databases](/databases/#run-migrations-with-the-release-step).
4. **Start new copies** next to the old ones.
5. **Health check** of every new copy.
6. **Switch.** Visitors go to the new version.
7. **Stop old copies**, each after its graceful stop.

A failure at any step leaves the current version running. The deployment then says *This deployment failed at Health check* (or the step it reached), why, and *The version before it kept running; nothing changed for visitors.*

To deploy another version, choose **Deploy a tag** in the service's menu (or in the deploy dialog) and type the tag, for example `v2.4.1`. The button becomes **Deploy v2.4.1**. The next deploy keeps that tag. **The current tag again** pulls the current tag again and runs what it points at now.

Only one deploy of a service runs at a time. A second one waits, and the trigger log says *waiting for the deploy that is running to finish*.

## Variables

A service's **Environment variables** section lists every variable the app gets, with its **Source**. There are three layers:

| Source | What it is |
|---|---|
| **Automatic** | Made by Stackstead: `PUBLIC_URL` (the part's main address: its own domain, or its temporary address; a part with none, such as a worker, gets its app's), and the address of each linked database (`DATABASE_URL`, `REDIS_URL`). |
| **Environment, shared** | Shared by every service of the environment. |
| **Service** | The service's own. |

A service value wins over a shared one, and a shared one over an automatic one; the losing row says *Not used: the service sets it*.

To add one, choose **Add**. In **Add or change a variable**, give the **Name** (for example `SMTP_HOST`) and **Value**, then choose **Stage variable**. Tick:

- **Secret (encrypted, shown only as set, hidden from logs and the assistant)** for passwords and keys. A secret shows only `set`. Owners and admins can choose **Reveal**; revealing is recorded in Activity.
- **Mount as a file instead of an environment variable** for apps that read a key or certificate from a file. Give the **Path inside the app**, for example `/run/secrets/stripe_key`. The file is read only.

A variable holds at most 64 KB. In every deployment log and the trigger log, each secret value of the environment is replaced with `••••`.

**Required variables** are names the app needs. A deploy from the dashboard is blocked while one of them is missing from every layer. Choose **Upload .env.example** to take the names from your app's example file (only the names are taken, never the values), or type one and choose **Add name**. Each shows `set` or `missing`.

### Shared variables

Variables every service in an environment needs, such as `APP_ENV` or a mail server, are set once on the project page, under **Shared variables** for the environment you have open. Choose **Add**, give a name and a value (tick **Secret** for a password or key), then **Stage variable**. Every service in the environment sees it after the next deploy from the dashboard, unless the service sets the same name itself.

## Health checks

The health check decides when a new version is ready; visitors switch only after it passes. Set it in **Settings, Health check**, under **Check**:

| Choice | It passes when |
|---|---|
| **http: a path answers** | A GET on the path (for example `/health`) and port answers. |
| **tcp: the port accepts connections** | The port accepts connections. |
| **command: exits with 0** | A command run inside the app, for example `pg_isready`, exits with 0. |
| **the image's own check** | The image's own HEALTHCHECK passes. If the image has none, the deploy says so and uses "stays up for 10 seconds". |
| **stays up for 10 seconds (weak)** | The copy does not stop in its first 10 seconds. |

A new app starts with **stays up for 10 seconds (weak)**, which the dashboard marks **Weak**: a version that starts but cannot answer requests still goes live. Use **http** for anything with a web side.

**Wait at most** is how long a new version may take to pass before the deploy fails: 5 min by default, up to 60 min.

## Copies and graceful stop

In **Settings, Resources & copies**:

- **Copies**: more copies share traffic and keep the app up during restarts. Up to 20.
- **CPU limit** in cores, and **Memory limit**. If the app goes over its memory limit, it is restarted.
- **Shared memory**: the size of `/dev/shm`, Docker's 64 MB unless you choose more. Headless Chrome (Puppeteer, Playwright) needs more, often 1 GB. It counts toward the memory limit.
- **Run as user** (under **Code & build**): a user name or number, with an optional `:group`, such as `9990`. Empty runs the image's own USER.
- **Volumes**: the list says each volume and where it is mounted. Parts of one environment that name the same volume share it; one mounted **read-only** can only read it, so one part can write a folder the others only read. Volumes and read-only come from Add an app, a Compose file (`:ro`), or the assistant.
  - **Sharing, for apps with workers.** A web part, its workers and its scheduler can name the same volume (say `media`) and see the same files. A volume is kept on a server, so the parts that share one must run on the same server. A part with more than one copy that writes to a volume gets a warning at deploy: most apps expect to be the only writer.
  - **Backups and restores.** Each part backs up the volumes it has, so a shared volume is in each of their backups; the files are sent once, since only changes are sent. Restoring one part's volume and applying it switches every part that shares the volume, and the dialog names them first.
- **One copy at a time**: off by default, so the new copy starts next to the old one and there is no downtime. Turn it on only for apps that must never run twice, such as one using a SQLite file or a lock. The dashboard warns **Downtime on each deploy**: it stops the old copy before starting the new one, a few seconds of downtime on each deploy.
- **Graceful stop**: how long a copy gets to finish open requests after it is asked to stop, before it is stopped hard. 30 s by default, up to 60 min.

## Published ports

Web traffic reaches the app through its address. For traffic that is not web, such as SMTP or MQTT, **Settings, Network & ports, Published ports** opens a port on the server straight to the app, around the web proxy. Each one is marked **This port is open to the internet.** Ports 80 and 443 belong to the web proxy; add a domain instead.

## Logs

The **Logs** section has two views:

- **Live:** the app's output, the last 500 lines first, then new ones as they happen. Search what is on screen, or choose **Errors (stderr)**.
- **Search kept output:** the output each server keeps for 14 days (up to 500 MB a day per app). Choose a time, the text to find (matched as it is written, never as a pattern) and a level (errors or warnings, guessed from the words in each line). The newest lines come first; **Older lines** goes further back. **Around** next to a line shows the 50 lines before and after it. The bar above shows errors and warnings over the last day; choose a red bar to read that time. A link from an alert opens the search at the moment the problem started.

**Every part and every app.** The part switch has **Every part**, which searches all of an app's parts at once. After a search, **Matches over time** shows the matches in bars (red where most are errors; choose a bar to narrow the time), and the counts per part ("12 errors in Worker") are buttons that choose that part and level. A server that is not connected is named; the others still answer. **Find anything** (Ctrl K) searches the last 24 hours of every app's logs from three characters: choose "Search logs in every app for …", then **Open** on a row to land on that app's logs with the search filled in.

Secret values are replaced with `••••` before they leave the control server. Viewers do not get this section: output can contain personal data or secrets the app prints.

## Files

The **Files** section shows what is kept in each of the app's volumes, the places its data lives between deploys. The volumes come first; choose one to open its folders.

- **Anyone who sees the app** lists names, kinds and sizes. Nothing inside a file is shown to them.
- **Developers and up** open text files (up to 1 MB), save changes in place, make folders, rename and delete. They also **upload** a file of any size and **download** a file, or a folder as a `.tar.gz`. Each change is in Activity with its volume and path, never its contents. A download is not recorded in Activity.
- **Admins and owners** also open, change and delete files whose names look secret: `.env` and `.env.*`, `wp-config.php`, `*.key` and `*.pem`. A developer who opens one is told it is a secret file and that only an admin or owner can open it.
- A **read-only** volume shows and downloads its files and changes nothing: "This volume is read-only, so nothing can be changed in it."
- A deleted file **stays in last night's backup**.

The files are reached by a short-lived container that mounts only that one volume and runs as the app's own user, so it works while the app is stopped and when the image has no shell. Links are never followed out of the volume.

An upload is written to a temporary file and only replaces the old file once every byte has arrived, so an upload that breaks off leaves the old file as it was. A folder archive leaves out secret files unless you are an admin or owner. SFTP for one volume comes later.

## Metrics

The **Metrics** section shows the app's CPU (as a share of the server) and memory, each with the highest reading beside the average, so a short spike still shows on a long range. For an app with a site it also shows its requests, its client (4xx) and server (5xx) errors, and its response times (the median and the slowest 5%). The copies that stopped are listed under the charts with their exit code. Charts keep a point a minute for 7 days and a point an hour for 30 days. 

**Against yesterday.** On 24 hours the switch **Just today / Against yesterday** draws a dashed line on every chart: the same measure a day earlier, with a legend under each chart. On 7 days it reads **Just this week / Against the week before**. It answers "is this normal?".

**Suggest an alert.** When a chart has a spike (a point at least twice the typical value, and at least 20 requests a minute, 500 ms, 50% CPU or 80% of a memory limit), a box says so ("Requests more than doubled at 11:00, to 850 a minute, then went back") with **Suggest an alert**. It opens a limit already filled in: half-way between the usual and the spike. See [limits](/alerts-and-uptime/#your-own-limits).

See [Alerts and uptime](/alerts-and-uptime/) for what Stackstead tells you about them.

## Roll back

In the **Deployments** section, choose **Roll back** on a deployment that succeeded, or **Roll back to v2.3.0** in the service's menu. The confirmation says:

> Runs the image and settings of the deployment from (its date) again. Database changes are not undone, and variables keep their current values. The version running now is kept, so you can deploy it again.

Each deployment keeps a snapshot of its image and settings; the last 5 are kept for rollback. A rollback runs the same steps as any deploy, so it has no downtime either.

## Environments

Add one with the **+** button (**Add environment**) after the environment switcher on the project page (owners and admins).

- **Start as** **A copy of production** copies its services with their settings and variables, staged. Choose **Make the copy**. Nothing runs until its first deploy.
- Secret values are never copied. The dialog lists them, for example *Secrets to set before it: APP_KEY.*, and they become required variables, so the first deploy is blocked until they are set.
- Databases in the copy start new and empty, marked *(new and empty)*.
- **Start as** **Empty** gives an environment with no services.

To move a tested version to another environment, choose **Promote to another environment** in the service's menu, pick the environment, and choose **Promote to production**. It deploys the exact image the first environment runs, so what you tested is what goes live. Only the image changes: the other environment keeps its own variables, domains and settings, and its release step runs first while its old version keeps serving. The other environment needs a service with the same name.

## Scheduled jobs

A service with a schedule is not kept running: it starts for each run and stops when the command exits.

1. In **Settings, Schedule**, turn on **Run on a schedule**.
2. Under **When**, write a five-field cron, like `0 3 * * *` for every day at 03:00 UTC. Schedules are always read in UTC, whatever the server's own time zone.
3. Choose **Stage changes**, then deploy.

The **Scheduled runs** section lists each run with **Started**, **Duration**, **Exit code** and **Outcome**, and its output. If a run is still going when the next one is due, the next one is skipped, with the output `skipped: the previous run is still going`. The last 100 runs are kept.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| `booking-api is missing APP_KEY` with **Blocks the deploy** | The app reads these when it starts; without them it usually fails to start or misbehaves. | Set them in booking-api's variables, or as shared variables of the environment, then deploy again. |
| `The image ghcr.io/your-org/booking-api:v2.4.1 cannot be found. Check its name and tag.` | The server cannot download it, so the deploy would stop at its first step. | Check the image name and tag (is the new version pushed yet?). For a private image, add a registry login in **Settings, Integrations**. |
| `ghcr.io refused to let Stackstead read ghcr.io/your-org/booking-api:v2.4.1. Add or fix the registry login in Settings, Integrations.` | The server would not be able to download it either. | Add or fix the login for ghcr.io in **Settings, Integrations**. For GitHub, the token needs the `read:packages` scope. |
| `The image ghcr.io/your-org/booking-api:v2.4.1 is built for amd64 only; this server is arm64.` | It cannot run on this server's processor. | Build the image for both (`docker buildx build --platform linux/amd64,linux/arm64`), or deploy to a server with the image's processor. |
| `shop.example.com does not point to this server yet` with **Warning** | People visiting shop.example.com will not reach this app, and its HTTPS certificate cannot be issued. The deploy still goes ahead. | Fix the DNS record as the warning says. See [Domains and HTTPS](/domains/). |
| `booking-api did not answer on port 8080 within 5 min. It listens on 8000: set the port to 8000.` | The deploy failed at the health check; the current version keeps running. | Set the port in **Settings, Network & ports** (and the health check's port), then deploy again. |
| `booking-api stopped (exit code 1) before it was ready.` | The new version crashed on start; the current version keeps running. | Open the deployment's log, fix the cause (often a missing variable), then deploy again. |
| `The server app-02 is not connected. Check it in Servers; deploy again once it is back.` | Nothing changed. | Check the server in **Servers**, then deploy again. |
| `The release step exited with code 1. Nothing was changed; the current version keeps running.` | The release step failed before any new copy started. | Read the release step's output in the deployment log, fix it, and deploy again. |
| `The control server restarted during this deploy; nothing changed.` | The deploy was cut short before it switched. | Deploy again. |
| **Cannot promote** `production has no service called booking-api. Add it there first, then promote.` | Promote deploys to the service with the same name. | Add the service there, or copy the environment. |

More in [Troubleshooting](/troubleshooting/).
