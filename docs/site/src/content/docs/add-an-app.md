---
title: Add an app
description: Pick a GitHub repository; Stackstead reads it, proposes the app's parts, server, address and variables, and deploys it in one go.
---

**What you will do:** pick your app's repository. Stackstead reads it (its Compose file, Dockerfiles and `.env.example`), proposes everything the app needs with every field already filled, and deploys it when you choose **Deploy**. You change only what you want different.

## Before you start

- A [server](/add-a-server/) shows **Online**.
- GitHub is connected and shares the repository (see [Build from Git](/build-from-git/), *Connect GitHub*).
- You are an **owner or admin**: adding an app makes the app and the databases Stackstead runs.

## Steps

1. Choose **New**, **App** (or **Add an app** on the **Apps** page, or on Home's guide).
2. Under **Where its code is**, keep **GitHub**, type part of the repository's name and choose it. **An image** and **A Compose file** are greyed and say **Coming soon**; an app whose image your CI builds goes in through its repository too, see [An app your CI builds](/an-app-your-ci-builds/). **From Dokploy** starts [a move](/move-from-dokploy/).
3. Read **What Stackstead found**: the Compose file and its services, the Dockerfile and its folder, the port it answers on, and the variables in `.env.example`. An amber note names anything that makes the Compose file look like a local development setup.
4. Under **What it is**, check the parts:
   - Parts **built from the repository** use the Dockerfile the Compose file names, or the one Stackstead found. Change the port or memory if you need to.
   - **PostgreSQL** and **Redis** images become databases **run by Stackstead**: backed up every night, with upgrades offered when they are safe.
   - A proxy in front of your app (nginx, Traefik, Caddy), a ready image or one built from your repository, is **left out**: Stackstead's own proxy does that job, with HTTPS, compression, the standard security headers and a 100 MB upload limit. Stackstead reads its configuration and says what it did and where each thing goes now. What only your app can do instead (cache headers, say) goes on the app's **To do**, under **The Stackstead way** on its page, to tick off as you reshape it. **Keep it** keeps it anyway, shown on the app as an exception.
5. Under **Where it runs**, the server it fits on best is chosen. A server it does not fit on says why.
6. Under **Its address**, keep its Stackstead address, or give your own domain and add the A record it shows.
7. Under **What it needs**, paste the values only you have (an API key, say). Stackstead fills the rest: database addresses, secrets it makes, the app's own address.
8. Under **Release step**, check the command that runs once on each deploy before the parts start (database migrations). Add an app fills it when your Compose file names one or it finds migrations; otherwise type one, or leave it empty. You can change it later in the app's **Settings**.
9. Choose **Deploy**.

## Its data from Dokploy

When the app already runs on Dokploy with real data, choose **Bring it from Dokploy** under **Its data** before **Deploy**. Stackstead makes the app and starts only its databases, empty and waiting, then opens the move:

1. Paste the Dokploy address and an API key (Dokploy: Settings, Profile, API), and choose the Dokploy project the app runs in. The server is the app's own; nothing to choose.
2. Run the one SSH line it shows on the Dokploy server, and confirm the fingerprint (as in [Move from Dokploy](/move-from-dokploy/)).
3. **Pair** each Dokploy item with the app's part it fills: its PostgreSQL with the app's PostgreSQL, its Redis with Redis, its web and worker apps with the app's web and worker. Stackstead proposes the pairs by kind and name; change any, or leave one behind.
4. **Use these and copy:** the data is copied while the app keeps running on Dokploy.
5. **Switch:** the app stops on Dokploy, what changed is copied again and checked, and the app starts here, with its domains. Then point the domain's DNS here.

The app's code, parts and variables stay those Add an app made from the repository; only the data, and the domains, come from Dokploy.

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
- **The build fails**: open **The whole deploy, step by step**. The build step's log says why; see [Build from Git](/build-from-git/) for builds without a Dockerfile.
