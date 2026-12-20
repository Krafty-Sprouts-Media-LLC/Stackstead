---
title: Add an app
description: Start an app from a GitHub repository, an image, or a Compose file. Review its parts, server, address and variables before deploying.
---

**What you will do:** choose where the app's code is. Stackstead reads the source, proposes the app's parts, server, address and variables, and deploys it when you choose **Deploy**. You can change the choices before deploying.

## Before you start

- A [server](/add-a-server/) shows **Online**.
- For **GitHub**, connect it and share the repository. See [Build from Git](/build-from-git/#connect-github).
- You are an **owner or admin**: adding an app makes the app and the databases Stackstead runs.

## Steps

1. Choose **New**, **App** (or **Add an app** on the **Apps** page, or on Home's guide).
2. Under **Where its code is**, choose how to start:
   - **GitHub**. Type part of the repository's name and choose it. See [An app your CI builds](/an-app-your-ci-builds/) to set up deploys from your CI.
   - **An image**. Enter an image and its version, then choose **Read it**.
   - **A Compose file**. Paste the file and choose **Read it**.
   - **From Dokploy**. Start [a move from Dokploy](/move-from-dokploy/).

   If you came from a server's page, the page shows that server's vCPU and memory.
3. Under **Read just now**, check what Stackstead found. For a repository, this can include the Compose file and its services, the Dockerfile and its folder, the port it answers on, and the variables in `.env.example`. A part built from your repository says what it is from its files, for example "Express on Node 20, built from `app/Dockerfile`". An amber note names anything that makes the Compose file look like a local development setup.
   - **The Compose file it reads:** when the repository has more than one Compose file, pick the one to read. Stackstead reads it again with the one you pick, and keeps what you already changed. If GitHub cannot read the file you pick, the proposal of the file read before stays, with the error beside the pick.
4. Under **What it is**, check the parts:
   - Parts **built from the repository** use the Dockerfile the Compose file names, or the one Stackstead found. Change the port or memory if you need to.
   - **PostgreSQL** and **Redis** images become databases **run by Stackstead**: backed up by the workspace's default backup policy, with upgrades offered when they are safe.
   - A proxy in front of your app (nginx, Traefik, Caddy), a ready image or one built from your repository, is **left out**: Stackstead's own proxy does that job, with HTTPS, compression, the standard security headers and a 100 MB upload limit. Stackstead reads its configuration and says what it did and where each thing goes now. What only your app can do instead (cache headers, say) goes on the app's **To do**, under **The Stackstead way** on its page, to tick off as you reshape it. **Keep it** keeps it anyway, shown on the app as an exception.
5. Under **Where it runs**, the server it fits on best is chosen. A server it does not fit on says why. Each part says what it **books** of the server's memory: what your own parts of its kind book ("what your own parts of this kind use at their busiest"), else Stackstead's measured figure for its kind (WordPress, PostgreSQL), else half its memory ceiling, until it has run a day; after that it books its busiest moment of the week plus a quarter. Each server card says its **room for new apps**, counted from the server's own busiest moment of the week, and how much room the app needs. **Left after** is what the server still has once the app books its share, past what is kept free for the system and builds (1 GB, or a tenth of a larger server). Every part's ceiling must still fit in the server's memory less that. See [Memory: ceilings and bookings](/make-your-app-ready/#memory-ceilings-and-bookings).
6. Under **Its address**, choose **A Stackstead address** (shown as it will be, for example `https://app.203-0-113-7.sslip.io`, with HTTPS from the moment it is live; if another app already has the name, it keeps a different one), **My own domain** (after Deploy its DNS record shows in the app's **Addresses**, and HTTPS is issued once it points at the server), or **None, keep it private**, reached only by its own parts. A part with no port gets no address.
7. Under **What it needs**, paste the values only you have (an API key, say). Stackstead fills the rest: database addresses, secrets it makes, the app's own address.
   - **Set the same by every part:** a Compose file lists the environment under each service, so each part would get its own copy of a variable, and fixing one would leave the others wrong. When every part of the app sets a variable to the same value, it is listed with "web and worker set it the same. Shared, it is one value they all read." and a switch, **on** by default. Left on, it is made one value for the whole app. Turn it off to keep a copy on each part. A value you type on the page wins either way. A variable that reads its own name is not offered, and one is offered only while every part of the app (databases Stackstead runs are not counted) sets it, so removing a part on the page can take the offer away.
8. Under **Release step**, check the command that runs once on each deploy before the parts start (database migrations). Add an app fills it when your Compose file names one or it finds migrations; otherwise type one, or leave it empty. You can change it later in the app's **Settings**.
9. Choose **Deploy**. When a MariaDB or MySQL from your Compose file is run by Stackstead, the page first says it is looking on the server for data an earlier run of the stack left (a few seconds), and then deploys by itself. If that look fails, nothing is deployed and the page says why; see [Compose files](/compose/).

## From an image or a Compose file

Both choices work without GitHub. For **An image**, enter a reference such as `louislam/uptime-kuma:1`. Stackstead looks up its port in the registry as you type. If the registry cannot be read, Stackstead cannot add the app until it can; if it answers but the image names no port, enter the port in the proposal before deploying.

For **A Compose file**, paste the whole file in the box. Stackstead leaves out services with `build:`. Choose **GitHub** with the service's repository to build it. If the file mounts files from beside it, paste each one under **Files it reads**. The Deploy button names the first file still needed.

A tag that names a version (`:1`, `:1.2`) follows that line: new versions on it are deployed by default, and **Deploys a new 1.x version when the image gets one** is a switch you can turn off before **Deploy**. `:latest`, no tag, or a tag such as `:stable` is not watched. An app from a Compose file is not watched yet. Nothing changes for apps you already have.

## Cancel while it deploys

While the first deploy runs, the page has **Cancel** and no **Open**. Choose it to stop the deploy (developers and up; Add an app itself is for admins and owners).

- A deployment that has not ended is cancelled. One that has already switched to its new version stays, and the ones after it do not start.
- If **none** of the app's parts ran (no build, no pull, no database started), the app is taken back and the page says "Stopped. Nothing was created.", with the form again.
- If something ran, the app stays, **does not go live**, and the page says "Cancelling. <app> does not go live." Remove it from its **Settings, Danger zone** when you no longer want it.
- The deploy's own page is linked only when it failed.

## Its data from Dokploy

When the app already runs on Dokploy with real data, choose **Bring it from Dokploy** under **Its data** before **Deploy**. Stackstead makes the app and starts only its databases, empty and waiting, then opens the move:

1. Paste the Dokploy address and an API key (Dokploy: Settings, Profile, API), and choose the Dokploy project the app runs in. The server is the app's own; nothing to choose.
2. Run the one SSH line it shows on the Dokploy server, and confirm the fingerprint (as in [Move from Dokploy](/move-from-dokploy/)).
3. **Pair** each Dokploy item with the app's part it fills: its PostgreSQL with the app's PostgreSQL, its Redis with Redis, its web and worker apps with the app's web and worker. Stackstead proposes the pairs by kind and name; change any, or leave one behind.
4. **Use these and copy:** the data is copied while the app keeps running on Dokploy.
5. **Switch:** the app stops on Dokploy, what changed is copied again and checked, and the app starts here, with its domains. Then point the domain's DNS here.

The app's code, parts and variables stay those Add an app made from the repository; only the data, and the domains, come from Dokploy. Two things the pairing screen names, and the move's report keeps:

- **Variables only Dokploy has.** The names of the variables Dokploy gives the project that the app does not have, set on it or filled in by Stackstead (DATABASE_URL, PORT and the rest). Their values are never copied or shown: set the ones the app needs in its **Variables** before the switch. A line of Dokploy's environment that is not `NAME=value` (a key or a JSON pasted without quotes) is never taken for a name: the report only counts such lines.
- **What happens to each of Dokploy's schedules.** The move never turns a schedule off on Dokploy, and does not make it again here.
  - A schedule of an app the switch stops (one paired with a part): its runs on Dokploy fail once the app stops there at the switch. Remove it on Dokploy and add it here, as a scheduled part or in the app's own scheduler with a check-in (see [Check-ins for jobs inside apps](/alerts-and-uptime/#check-ins-for-jobs-inside-apps)).
  - Any other (one that runs on the Dokploy server itself, a Compose stack's, or an app's left behind): it keeps running on Dokploy; the move does not stop it.

## What you should see

The deploy's steps and the build's last lines as they happen, then **<app> is running** and **Open <app>**. Pushes to the repository's default branch deploy from then on (see [Build from Git](/build-from-git/)).

Above the list, a line counts the variables that **need you**, are **optional**, are **set by Stackstead**, **keep their defaults**, are **left empty** or **left out**. Each variable you can fill is tagged **Needed** or **Optional**. Who fills each variable:

| Shown as | Meaning |
|---|---|
| **Needed** | A value only you have, and the app's Compose file marks it required (`${NAME}` or `${NAME:?why}`): Deploy waits until it is filled, and the reason is shown under the name. See [Declare its variables](/make-your-app-ready/#declare-its-variables). |
| **Optional** | A value only you have that the app can run without. It can stay empty. |
| **Set by Stackstead** | `DATABASE_URL` and `REDIS_URL` from the databases above, `PORT` from the Dockerfile, a secret it makes (48 random characters, sealed), the app's own address (`BETTER_AUTH_URL` and the like). |
| **Keeps its default** | The value `.env.example` gives, when it is not a secret. |
| **Left empty** | Part of a group the app runs without, such as mail settings left blank beside a filled port. |
| **Left out** | Used only by the Compose file itself (limits, network names) or by a part that is left out. |

## If it doesn't work

- **"Connect GitHub first"**: no repository is shared yet. Connect GitHub in the new tab, share the repository, and come back.
- **"Stackstead can no longer read <repository>"**: GitHub stopped sharing it. Share it with the Stack-Stead app on GitHub again.
- **"Does not fit"** on every server: make parts smaller under **What it is**, or add a bigger server.
- **"There is already an app called <name>"**: change **Its name** at the bottom, or open the app you have.
- **"<database> is held: importing its data failed"**: Stackstead found data an earlier run of the stack left, and could not copy it safely. Nothing was deployed. The old volume is untouched. The reason is in the message; see [Compose files](/compose/) for what to do.
- **"<database> waits while Stackstead looks on the server"**: deploying from the app's own page before the look has ended. It ends within seconds; deploy again.
- **The build fails**: open **The whole deploy, step by step**. The build step's log says why; see [Build from Git](/build-from-git/) for builds without a Dockerfile.
