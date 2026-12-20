---
title: Make your app ready
description: What an app must do to run well on Stackstead, what it gets, and what it leaves to Stackstead. Written so a person or a coding agent can prepare an app's repository from this page alone.
---

**What you will do:** change your app's own code and files so it runs the Stackstead way, then add it in the dashboard. Hand this page to a coding agent (Claude Code, Cursor) working in your app's repository and it has everything it needs for the first part.

:::note[For a coding agent]
Work in the app's repository, not in Stackstead's. Change only the app: its code, its `Dockerfile` if it has one, its scripts. Don't add the things listed under [Leave these out](#leave-these-out). When you are done, list what the person must still set in the dashboard (see [Then, in the dashboard](#then-in-the-dashboard)): an AI client can look at a workspace but cannot change it yet.
:::

## What the app must do

1. **Listen on `PORT`, on all addresses (`0.0.0.0`), plain HTTP.** Stackstead sets `PORT` on every part with a port. HTTPS is the web proxy's job.
2. **Answer a health path quickly**, for example `GET /healthz` with 200 when it can serve, without slow work (no database migrations, no calls to other services that may be down). **A part with no port** (a queue worker) needs no HTTP server for this: it uses **a command succeeds**, a quick command run inside it, for example `test $(( $(date +%s) - $(stat -c %Y /tmp/worker-tick) )) -lt 120` with the worker touching `/tmp/worker-tick` after each job or idle poll; or **stays up**, which only checks it keeps running.
3. **Write its log to its output** (stdout and stderr), one line per event, with its level. JSON lines are read field by field. No log files inside the container.
4. **Stop cleanly on SIGTERM**: finish what it is doing and close connections within 30 seconds (the default graceful stop).
5. **Read every setting from variables.** Nothing that differs between servers or environments is baked into the image; no `.env` file in the image or the repository.
6. **Keep no state in its container**, except in volumes it declares. Uploads and files that must survive a deploy go in a volume or in outside storage. Parts of one environment that name the same volume share it, on the same server: a worker that makes files and the web part that serves them both mount it. Copies of a part all mount it too, so write each file under a name of its own.
7. **One process per part.** A queue worker is its own part, from the same image with its own start command; no pm2 cluster or supervisord in one container.
8. **Run database changes as a release command** (for example `php artisan migrate --force` or `npx prisma migrate deploy`), safe to run twice, never at every copy's start. Prisma and Laravel record what already ran; hand-written SQL uses `IF NOT EXISTS` and the like. **Add first, remove later:** the release step runs while the version before is still serving, so a change must not break that version.
   - **Say it in the repository**, and Add an app sets it for you: in your Compose file, give the app's services `x-stackstead: { deploy-group: <name>, release-step: <command> }` (see [Compose](/compose/)). Without one, Add an app suggests a step when it finds migrations: Prisma's `prisma/migrations`, Rails' `db/migrate`, Laravel's `database/migrations`, Django's `migrations` folders, a `migrate` script in `package.json`, or a Compose service or command that migrates. It shows the step before Deploy, where you can change or clear it; it runs only what you leave there. The step runs in the image of the part whose folder holds the migrations, and the page names that part when the app has several. A command meant for a developer's machine (`migrate:dev`, `migrate:fresh`, `prisma migrate reset`, `drizzle-kit push`, a rollback) is never suggested.
   - **To rename a column**, do it over three deploys. First add the new column, with code that writes to both and reads the old one, and copy the existing rows across (in batches on a big table). Next, the code reads and writes only the new one. Last, drop the old one.
   - **To drop a column or table**, stop using it in one deploy and drop it in a later one.
   - **Don't lock a big table** while the version before is serving. Create an index with `CREATE INDEX CONCURRENTLY`, as the only statement in its own migration (with Prisma, a hand-written SQL migration: several statements in one file run as one block, and `CONCURRENTLY` can't run inside one). Add a required (`NOT NULL`) column as nullable or with a default, fill it, then make it required in a later deploy. Change many rows in batches, not in one statement.
9. **Set its own cache headers** for what it serves. The proxy passes them on.

A scheduled job is either its own part with a schedule (it starts, runs its command, and stops), or a job inside the app that calls its **check-in** URL when it runs, so a missed run raises an alert.

## What the app gets

Stackstead sets these at each deploy. A variable you set yourself with the same name wins, and its line in **Variables** says it replaces Stackstead's; names starting with `STACKSTEAD_` are Stackstead's alone and can't be set.

| Variable | What it is |
|---|---|
| `PORT` | The port to listen on |
| `PUBLIC_URL` | The app's own address, with `https://`. A part with no address of its own, such as a worker, gets its app's: the part with an address in its deploy group (Add an app puts an app's parts in one); among several, the one named `web`, else the one with its own domain |
| `DATABASE_URL` | Its linked PostgreSQL database (also read as `POSTGRES_URL`, `POSTGRESQL_URL`, `PG_URL`) |
| `REDIS_URL` | Its linked Redis |
| `STACKSTEAD_URL_<PART>` | The address of each part of the environment that has one, for example `STACKSTEAD_URL_WEB`, so a worker can build links to the web part |
| `STACKSTEAD_APP`, `STACKSTEAD_PART`, `STACKSTEAD_ENVIRONMENT` | Which app, part and environment this is |
| `STACKSTEAD_VERSION` | What the part runs: the commit it was built from, or its image tag |
| `STACKSTEAD_PANEL_URL` | The address of the Stackstead panel that runs the app, exactly as people open it, for example `https://panel.example.com`, with no `/` at the end. An app that updates itself with a [deploy token](/deploy-from-ci/) sends its calls there. When the panel's address changes, each part gets the new one at its next deploy. It is only the address: make the deploy token yourself and give it to the app as a secret. A database part doesn't get it |
| `MAIL_*` (Laravel) or `SMTP_*` (Node and others) | The workspace's mail, when **Use the workspace's mail** is on for the part. See [Mail](/mail/). |

Read the database from `DATABASE_URL`, not from separate host, user and password settings. For mail, read the names your framework already uses: Laravel's `MAIL_MAILER`, `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD`, `MAIL_ENCRYPTION`, `MAIL_FROM_ADDRESS`; elsewhere `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS` (or `SMTP_PASSWORD`), `SMTP_FROM` (or `EMAIL_FROM`, `MAIL_FROM`). An app that sends through a provider's API key (for example `ZEPTOMAIL_TOKEN`) keeps its own key; mail settings change nothing for it.

## Declare its variables

[Add an app](/add-an-app/) reads the repository to learn which variables the app needs. Write them where it looks, so nobody has to guess.

1. **List every variable in `.env.example`** (or `.env.sample` or `.env.template`) at the repository's root, one `NAME=value` per line.
   - **A working default is kept**, for example `LOG_LEVEL=info`.
   - **Leave a value empty when only a person has it**, for example `STRIPE_SECRET_KEY=`. It is shown as **Needed** when your Compose file marks it required, and **Optional** otherwise.
   - **Never write a real secret, a `localhost` address or a placeholder** (`changeme`, `your-key`, `<token>`). An example value is never kept for a name with `SECRET`, `PASSWORD`, `PASS`, `TOKEN`, `KEY` or `PRIVATE` in it. A `localhost` address or a placeholder is asked for, tagged **Needed** when your Compose file marks it required and **Optional** otherwise.
   - **Leave empty what Stackstead fills:**
     - `PORT`, `DATABASE_URL` and `REDIS_URL`.
     - The panel's address, for an app that deploys itself: read `STACKSTEAD_PANEL_URL`, or write `STACKSTEAD_URL: ${STACKSTEAD_PANEL_URL}` in its Compose file.
     - The app's own address: `BETTER_AUTH_URL`, `NEXTAUTH_URL`, `APP_URL`, `PUBLIC_URL`, `SITE_URL`, `BASE_URL`, `NEXT_PUBLIC_APP_URL` or `NEXT_PUBLIC_SITE_URL`.
     - The app's own secrets, left empty in the example, even when the Compose file marks them required: a name with `SECRET`, `ENCRYPTION_KEY` or `SIGNING_KEY` (`SESSION_SECRET`, `COOKIE_SECRET`, `ENCRYPTION_KEY`), `APP_KEY`, and the password of the owner or admin the app makes itself (`OWNER_PASSWORD`, `ADMIN_PASSWORD`). `APP_KEY` is made as Laravel expects, `base64:` and 32 random bytes; the others are 48 random letters and digits. A made password is read under the app's **Variables** (revealing it is recorded in Activity), so you can sign in.
     - Not made: a key or password another service gives you, such as `STRIPE_SECRET_KEY`, `OPENAI_API_KEY`, `AWS_SECRET_ACCESS_KEY`, `GITHUB_CLIENT_SECRET`, `SMTP_PASSWORD` or a database's password. A random value there would only fail later, so Add an app asks you for it.
   - **Give optional groups one prefix.** When one `SMTP_` variable has a value, its empty siblings are left empty instead of asked for. A name your Compose file marks required (step 2) is always asked for, whatever its group holds.
2. **Mark what the app can't start without as required, in its Compose file.** Only a required variable holds the deploy until it has a value. The rest of `.env.example` is asked for, but does not hold it.
   - `${NAME}`, or `${NAME:?why it is needed}`: required. The message after `:?` is shown beside the field.
   - A name under `environment:` with no value: required.
   - `${NAME:-default}`: optional; the default is used when it is empty.

   An app with no Compose file has no required variables: everything in `.env.example` is asked for, and the deploy waits for none of it.

```yaml
services:
  web:
    build: .
    environment:
      DATABASE_URL: ${DATABASE_URL}
      GOOGLE_CLIENT_ID: ${GOOGLE_CLIENT_ID:?Sign-in with Google needs it}
      GOOGLE_CLIENT_SECRET: ${GOOGLE_CLIENT_SECRET:?Sign-in with Google needs it}
      LOG_LEVEL: ${LOG_LEVEL:-info}
```

## Keep a local-only Compose file under another name

Add an app reads a Compose file at the top of the repository as the description of production: `compose.yaml`, `compose.yml`, `docker-compose.yaml` or `docker-compose.yml`, or one named for production (`compose.prod.yaml`, `docker-compose.production.yml`), which is read first. A file made for your laptop (a local database, test containers, published database ports) is then read as if it ran on the server, and the app is proposed with parts it should never have.

Keep that file under a name Stackstead does not read, for example `docker-compose.local.yml`, and start it with `docker compose -f docker-compose.local.yml up`. When a file looks like a local setup (a database that publishes its port, the source mounted over the app, a `test` or `dev` profile, a mail catcher), Add an app says so in an amber note. It does not apply `docker-compose.override.yml`. A service only in a profile is left out, listed under **Only in a profile** with a switch to keep it, and the profiles `COMPOSE_PROFILES` names in the `.env` beside the file are started. If your app's image is built by CI, the file Stackstead reads names that image: see [An app your CI builds](/an-app-your-ci-builds/).

## Name its parts

A part's name is its Compose service name (in [Add an app](/add-an-app/)). It is the part's address, too: the app's other parts reach it by that name on the app's private network.

- **Name each part by its role, without the app's name.** For example `web`, `worker-media`, `postgres`, `redis` or `meilisearch`. The dashboard always shows the app with it (Bingegy, then `web`), so `bingegy-web` repeats it.
- **Name a database by its engine** (`postgres`, `redis`), so an app with two can tell them apart.
- **Names only have to differ within one app.** Two apps can each have a `web` and a `postgres`. Each app's parts reach only their own.
- **Write addresses from variables, not by hand.** `DATABASE_URL` and `REDIS_URL` come from the database links and follow a rename. An address written by hand, such as `MEILI_HOST=http://meilisearch:7700`, must change when that part is renamed. A rename takes effect at the part's next deploy.

## How it is built

Either:

- **A `Dockerfile`** in the repository. Build for the server's processor (most are amd64; Hetzner's CAX servers are arm64). Secrets needed at build time come as secret build arguments (`RUN --mount=type=secret,id=NPM_TOKEN`), never as `ARG` or `ENV`.
- **No Dockerfile.** Railpack works out how to build Node, Python, Go, PHP, Ruby, Java and more from the files. Keep the usual files in place (`package.json` with a `start` script, `composer.json`, `requirements.txt`, `go.mod`).

Git submodules and Git LFS files are not fetched: don't rely on them.

A part gets Docker's default 64 MB of shared memory (`/dev/shm`). Headless Chrome (Puppeteer, Playwright) needs more: raise **Shared memory** in the part's **Parts & resources** settings (256 MB is enough; it counts inside the part's memory ceiling), or start Chrome with `--disable-dev-shm-usage`.

## Memory: ceilings and bookings

A part's memory has two numbers. Its **ceiling** is the most it may ever use: you set it, and the kernel stops the part past it. What it **books** is what Stackstead counts on the server: what the part really uses. A new part books what your own parts of its kind book (the same image and part name in another of your apps: a new StacksteadPress site's `web` books what your other sites' `web` uses), else Stackstead's measured figure for its kind, else half its ceiling; after a day, each part books its busiest moment of the week plus a quarter. A part that gets busier than it books counts what it uses at once, plus a quarter, so a new app is never placed on top of it; it books less again only from the week's peak, checked every hour. Each copy books; a scheduled part books one, since it needs its memory whenever it runs, and a paused part books nothing. A server's parts are not all at their busiest in the same hour, so the server counts its own busiest moment: for its parts with a measured week that run all the time, the most they used together in any one hour of the week, or what they use together now if that is more, plus 15 %, never more than their own bookings added up and never less than the largest one. Each part counts once in an hour, at its largest copy's peak for each copy it runs, so a deploy's new container beside the old one does not count it twice. Parts still learning, kept at full size, scheduled parts and a restore's copies count their own booking on top; the server page names the apps still in their first day. A server fits an app when that count, plus what is kept free for the system and builds (1 GB, or a tenth of a larger server), leaves room for what the new app books. The server page shows each app's own figure under **What runs here**, with its CPU; they can add up to more than the server counts, and the page says so.

- **Set honest ceilings:** the most a part may ever need, such as a video render. Don't shrink them to "fit", and don't inflate them "to be safe". A ceiling no longer fills the server on paper.
- **Shared memory counts inside the ceiling.** Keep it small: Chrome needs 256 MB or less headless, or none with `--disable-dev-shm-usage` ([#1719](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1719)).
- **Heavy work that's rare belongs in its own part,** such as a video worker, so its ceiling doesn't bloat the parts that run all the time.
- **Keep its full size,** in the part's **Parts & resources** settings, makes a part book its whole ceiling whatever it uses most days: for a part that rarely needs much but then needs it all, such as a video worker or an import, so a new app never takes the room it needs then. It applies at once; no deploy.
- **Stackstead learns the rest:** after a day, each part books what it really uses.

## Leave these out

Stackstead does these jobs for every app, the same way. An app that brings its own gets a second layer that nobody can trace.

- A reverse proxy in front of the app (nginx, Traefik, Caddy, HAProxy), certbot, or HTTPS in the app. The proxy does addresses, HTTPS, compression and the standard security headers.
- A watchdog or self-updater (Watchtower). Stackstead checks health and deploys on push.
- A database inside the app's container, or a database port open to the internet. Use a PostgreSQL or Redis part.
- Cron containers (ofelia, cron sidecars). Use a scheduled part or a check-in.
- Containers or cron jobs that only copy the database or volumes. Stackstead backs them up nightly and can go back to any second of a PostgreSQL database. An app's own export for its users is welcome.
- Log shippers and monitoring agents.

## Then, in the dashboard

These are set by a person (developers and up), in [Add an app](/add-an-app/) or the part's **Settings**:

- The repository and branch, or the image.
- **Health check**: **A path answers (http)**, with the app's health path and port; for a part with no port, **A command exits with 0** or **Stays up 10 seconds (weak)** (rule 2).
- **Release step**: the database-changes command, on the app's deploy group: Add an app asks for it under **Release step**, and later it is **Settings**, **Deploy behaviour**, **Release command** (see [Databases](/databases/#run-migrations-with-the-release-step)).
- Its database parts (PostgreSQL, Redis), linked to the app.
- Variables the app needs that Stackstead doesn't set, marked secret where they are.
- Volumes, if the app keeps files.
- **Use the workspace's mail**, if the app sends email over SMTP.
- Its domain, on the **Addresses** tab.

## What you should see

After the first deploy, the app's part shows **Running**, its health check passes, its log shows on **Logs** with levels, and the **Stackstead way** card on its Overview has nothing left to do. Anything Stackstead noticed but the app still does itself is listed there as a to-do, or as an exception you chose to keep.

## If it doesn't work

- **The deploy waits, then fails on the health check:** the app isn't listening on `PORT` and `0.0.0.0`, or the health path is slow or wrong. The part's **Logs** show what it printed.
- **It works, then loses files at the next deploy:** they were written inside the container. Add a volume.
- **The database refuses the app:** read `DATABASE_URL` as a whole; the app has its own database user.
