---
title: Import a Compose file
description: Turn a Docker Compose file into Stackstead services, see what carries over and what does not, and import it again when it changes.
---

**What you will do:** paste or upload a Compose file into an environment. Stackstead shows what each part becomes and lists, in plain words, everything it cannot carry over. Each service in the file becomes a Stackstead service, staged: nothing runs until the first deploy. This is also the way to move a stack from another tool, such as Dokploy.

To start a new app from a pasted file, choose **Compose** in [Add an app](add-an-app.md).

## Before you start

- You are a **developer, admin or owner**. Turning a database image into a managed database is an **owner's or admin's** choice.
- The app and the copy you import into exist (see [Run an app](run-an-app.md)). A first import goes into a copy with no parts of the same names.
- Every service uses a ready image. For a Compose file in a GitHub repository whose services build from source, use [Add an app](add-an-app.md): it builds them from the repository.
- An image pinned by its digest (`ghcr.io/org/app:1.7.0@sha256:…`) keeps the digest: the service runs exactly that image. **Deploy a tag** or a deploy from CI replaces it with the tag it is given, and registry watching follows tags, not digests.
- Small files the Compose file mounts, such as `nginx.conf`, are at hand, up to 256 KB each.

## Steps

1. Open the app, pick the copy (such as production) under its name, open **More** (the `⋯` button) and choose **Import a Compose file** (or **Add a part**, then **From a Compose file**). When the copy already has parts the choice reads **Import a Compose file again**.
2. Paste the file under **Compose file**, or choose **Upload a file**.
3. Under **Files it mounts**, choose **Add files** for each small file the Compose file mounts. Name each as the Compose file names it, for example `config/nginx.conf`. Stackstead never reads files from the control server.
4. Choose **Check the file**.
5. Look at **Services it will make** and the **Report**. For a PostgreSQL, Redis, Valkey, MariaDB, MySQL or ClickHouse image, choose under **Becomes** whether it is a **Managed database** or stays **As an app**.
6. Choose **Import, staged**.
7. Review the staged changes from the bar at the foot of the app's pages, set the variables it needs, then deploy.

## What you should see

After **Check the file**, each service is listed with its **Image**, its **Variables** (names only, with **Secret** on the ones that look like passwords or keys), and what it **Becomes**. Values never appear: *Values never appear in this report. Secrets in the file are stored encrypted and shown only as set.*

After importing: **Imported** *Made 3 services, staged. Nothing runs until the first deploy.*

### The report

Each line has a level:

- **Not supported**: that part was not carried over. Fix it before you deploy, or do it another way in Stackstead.
- **Warning**: carried over, but check it.
- **Info**: carried over differently, which is usually fine.

If everything maps as it is, the report says *Everything in the file maps to Stackstead as it is.* Lines you may see:

| Level | Line |
|---|---|
| Not supported | `web: builds its image from source. Add it with Add an app, or set its repository in Source & build.` |
| Not supported | `web: mounts config/nginx.conf from the server's disk at /etc/nginx/nginx.conf. Paste the file with the import, or use a named volume.` |
| Not supported | `web: Compose secrets and configs are not carried over; set them as variables (mounted as files if needed).` |
| Warning | `mailer: port 2525 is published on the server and open to the internet.` |
| Warning | `worker: /data is an unnamed volume; it was given the name worker-data so its data is kept.` |
| Info | `dokploy-network: dropped. Every environment has its own private network, where services reach each other by name.` |
| Info | `booking-api: APP_KEY comes from a variable you set in Stackstead.` |
| Info | `booking-api: port 8000 is served at its web address (HTTPS) instead of a raw port 8000.` |
| Info | `booking-api: depends_on (cache, db) does not order starts here; all services start together and apps should retry their connections.` |
| Info | `web: starts once installer is healthy, when they deploy together.` (a `depends_on` with `condition: service_healthy`: set as the part's **Start after**) |
| Info | `booking-api: traefik labels were dropped; set its web address in Domains.` (Domains is the app's **Addresses** tab) |
| Info | `db: mariadb:10.6 becomes MariaDB 10.11 if Stackstead runs it: its data, if it has any, moves by a dump into the line at or above its own, never down.` |
| Info | `db: runs MySQL 9.1, newer than Stackstead offers (8.4). It stays an app.` |

### What carries over

- **Images and tags**, **commands** (an entrypoint and command are joined into one), **copies** (`deploy.replicas`), **CPU and memory limits**, and the **graceful stop** (`stop_grace_period`).
- **Sizes, limits and times written with a variable** (`mem_limit: ${WORKER_MEMORY_LIMIT:-3g}`) are read from the variable at each deploy, so each environment can set its own. A variable set but empty holds the deploy, as Compose refuses it; a default that cannot be read (`${SHM:-lots}`) holds it until the variable is set; a memory limit is at most 4 TB. When two services give one variable different defaults, each keeps its own until the variable is set.
- **Commands and entrypoints written with a variable or `$$`** (`command: redis-server --maxmemory ${REDIS_MAXMEMORY:-512mb}`) are kept as written and filled in at each deploy, as Compose does: every form below works, and `$$` becomes a plain `$`. A bare `$HOME` is filled in too, and is empty unless you set `HOME`: write `$$HOME` for the shell's own. A command written on one line is filled in, then split into words. A required one with no value (`${REDIS_PASSWORD:?set a password}`) holds the deploy at its checks with Compose's own words; a secret's value is never shown in Stackstead, but anyone who can use Docker on the server can read a running container's command, so pass passwords as variables where the program allows it. A command you change by hand in Stackstead runs exactly as you write it.
- **Variables** with a value are kept, as service variables. Names that look like passwords, secrets, tokens or keys become secrets. A variable written as `${APP_KEY}` or with no value becomes a required variable: set it in Stackstead, and the deploy is blocked until you do. Compose's other forms work as they do in Compose: `${NAME:-default}` uses the default when `NAME` is unset or empty (`${NAME-default}` only when it is unset), so `NAME` is optional; `${NAME:?message}` is required; `${NAME:+other}` gives `other` only when `NAME` has a value. A default can hold references of its own, to any depth: `APP_URL: ${SITE_URL:-${PUBLIC_URL}}` is your `SITE_URL` once you set it, and the app's own address until then. A variable can also refer to one that is itself a reference (`SITE_URL: ${PUBLIC_URL}`, then `APP_URL: ${SITE_URL}`): each is filled in along the chain, and two that refer to each other are reported and hold the deploy. A variable the file gives only an empty default (`BOOTSTRAP_OWNER_EMAIL: ${BOOTSTRAP_OWNER_EMAIL:-}`) is left unset, so a value you set later for every part reaches it. `$${NAME}` stays the text `${NAME}`. A bare `$NAME` is read as Compose reads it: the import writes it as `${NAME}`, so it is filled in at deploy, and `$$` becomes a plain `$`. A value like `pa$$word` is kept as `pa$word`, as Compose gives. This is only for imported files; a value you type in Stackstead is kept exactly as you type it. The one form the import cannot write (`$$$NAME`, a `$` right before a reference) is kept as written, and the report says so. A name Stackstead sets (`PUBLIC_URL`, `STACKSTEAD_URL_<PART>`, `STACKSTEAD_PANEL_URL`) needs nothing typed, and the report says Stackstead sets it.
- **Secrets the file asks for** are made for you when you import: a required variable whose name looks like a password, secret, token or key (such as `${DB_PASSWORD}` or `${APP_KEY:?set it}`) gets a new random value, set on the environment, so every part reads it. `APP_KEY` is made as Laravel expects, `base64:` and 32 random bytes; other secrets are 48 random letters and digits. A value the environment already has is never replaced, and the report never shows the value. To use your own, change it in **Variables** before you deploy.
- **An `x-stackstead` block** on a service carries the settings Stackstead has an equivalent for:
  - `one-copy-at-a-time: true` runs one copy of the service at a time, not a copy per replica.
  - `deploy-group: teme` puts the service in the deploy group `teme` in the environment, made on import if it is not there. Services in a group deploy together.
  - `release-step: php artisan teme:deploy` is the group's release step: a command that runs once per deploy, before the services start. It is split into words as a shell would split it, so quotes work. It needs a `deploy-group`. Every service in a group must name the same step; when they differ, none is applied and the report says so.
  - `schedule: "*/5 * * * *"` makes the service a scheduled part: it starts for each run and is not kept running, as **Run on a schedule** in its settings does. It is read the same way: five-field cron in UTC, or a form like `every day at 03:00`. A schedule that cannot be read is reported and not applied, so the service is kept running. **Import again** takes a changed schedule from the file.
  - `self-update: TEME_STACKSTEAD_TOKEN` says this service updates the app, and which variable it reads its deploy token from. Stackstead makes the token, for this app only, and gives it to this service alone (see [An app that updates itself](deploy-from-ci.md#an-app-that-updates-itself)). Stackstead before 3.3.1 reports it and does not apply it.

  Keys the block does not know are reported and not applied.
- **Named volumes** keep their names. A mounted file you added becomes a variable mounted as a file at the same path.
- **The first port** becomes the app's port, served at its web address with HTTPS. Further published ports are published on the server.
- **Health checks** written as `CMD` or `CMD-SHELL` become a command health check.
- **Services with no profile**, as `docker compose up` starts them, and the services they need (through `depends_on`, `links`, `network_mode: service:x` or `volumes_from`). The profiles your repository's `.env` names in `COMPOSE_PROFILES` start too, as they do for `docker compose`. Any other service only in a profile (`profiles: [test]`) is left out; Add an app lists it under **Only in a profile**, with a switch to keep it and the services it needs, and the report names it.

## What is refused

Some files are refused as a whole, so nothing is imported until you change them. The message names the problem:

| Message | What to do |
|---|---|
| `booking-api: env_file is not supported; set those variables in Stackstead after the import` | Remove `env_file` and set the variables in Stackstead. |
| `include is not supported: paste one Compose file with all its services` | Merge the files into one. |
| `booking-api: extends from another file is not supported; paste one Compose file with all its services` | Copy the extended service into the file. |
| `several YAML documents in one file are not supported: paste one Compose file with all its services` | Remove the `---` separators and join the services. |
| `booking-api: label_file is not supported; set labels in the file itself` | Write the labels in the file. |
| `booking-api: foo is not supported in an import` (and `foo is not supported in an import` at the top level) | Remove the key Stackstead does not know. Keys starting with `x-` are allowed. |

A service with `build` is not refused: it is listed as **Not supported** in the report and not made.

## Databases in the file

A `postgres`, `pgvector/pgvector` or `redis` image is offered as a managed database, with the version read from its tag. If an owner or admin picks **Managed database**, Stackstead creates a new, empty managed database with its own password instead (see [Databases](databases.md)), and links it to the apps that `depends_on` it, so they get `DATABASE_URL` or `REDIS_URL`. Data in the old database is not moved. Choose **As an app** to run the image as written.

### MariaDB and MySQL

A `mariadb` or `mysql` image is offered as a managed database too. Its version is never moved down:

- A tag on a line Stackstead runs (`mariadb:11.4`, `mysql:8.4.3`) keeps that line.
- An older tag (`mariadb:10.6`, `mysql:8.0`, `mysql:5.7`) gets the oldest line above it (MariaDB 10.11, MySQL 8.4), and the report says so.
- A newer tag (`mysql:9.1`, `mariadb:13.0`) is not offered: it stays an app.
- A tag that names no version (`latest`, `lts`, `11`) gets the newest line a new database may pick (MariaDB 12.3, MySQL 8.4), unless data on the server says otherwise (below).

The apps that `depends_on` it, or whose own variables name it (`WORDPRESS_DB_HOST: db`, `DB_HOST`, `MYSQL_HOST`, `DATABASE_URL`), are linked to it. Those variables are dropped, with the rest of their family (`WORDPRESS_DB_USER`, `WORDPRESS_DB_PASSWORD` and so on); the link fills them with the app's own user. The database they named (`WORDPRESS_DB_NAME`, or the image's `MARIADB_DATABASE`) is the one the app is given. Two or more parts that name the same database, such as WordPress's web and worker, share it, each with its own user.

**Data an earlier run left on the server.** The database and its apps are held stopped until Stackstead has looked on the environment's server for the data volume the file names, as Stackstead or `docker compose up` would have named it. `docker compose` names a volume after the stack (`shop_db-data`), so Stackstead looks for that only when the file says the stack's name (`name: shop`); a volume of the same name in another stack is never taken. The look takes a few seconds. Add an app waits for it, then deploys by itself; a part is not backed up on schedule until its first deploy.

**Passwords the file asks for.** A `${DB_PASSWORD}` or `${DB_ROOT_PASSWORD}` that only the database's own settings and the app's replaced names (`WORDPRESS_DB_PASSWORD`, `DB_PASSWORD`, `MYSQL_PASSWORD`) use is never asked of you when Stackstead runs the database: the link makes the app's own user and password.

- No such volume, or an empty one: the database starts new and empty with the first deploy, and its apps are let go.
- One with data: it is copied, never used in place and never changed. Stackstead copies the volume, starts the exact image the data last ran on (read from the stopped container that held it) on the copy, with no network and no sign-in checks, and dumps it into the new database, on the line at or above the data's own. Each app's user is made on its database, each database's objects get a locked owner, and the counts, the owners and each app reading its tables are checked. Then the database and its apps are let go: apps that were already deployed start again as they run now, so their own staged changes and staged shared variable changes stay staged for your next deploy. Remove the old volume from the server's disk when you no longer need it.
- If the old stack still runs, the container that held the volume is gone (`docker compose down` removes it), its image is no longer on the server, the data is newer than Stackstead offers, there is not room for the copy, or a check fails: the database and its apps stay held stopped, the database empty, and Activity says why. The old volume is not changed. Put it right (stop the old stack, or start it once so its container is there again), then import again with `POST /api/v1/workspaces/{ws}/services/{id}/import/again` as an admin; or remove the database and import the service as an app.

An app whose variables name no database gets a new one of its own; link it to one of the imported ones on the database's page if it should read it.

### ClickHouse

A `clickhouse/clickhouse-server` image is offered as a managed database on the line that reads its data: `26.8` or `26.3` keeps its line, and any other tag gets 26.8, since a newer ClickHouse reads an older one's data. The apps that `depends_on` it, or whose `CLICKHOUSE_URL`, `CLICKHOUSE_DATABASE_URL` or `CLICKHOUSE_HOST` name it, are linked to it, and their own `CLICKHOUSE_*` values are dropped; the link fills them with each app's own user. Apps that named the same `CLICKHOUSE_DATABASE` share it. Files the image mounted into its own settings are not used, and not asked for. It starts empty: to keep the data of a ClickHouse that already runs, choose **As an app**.

## Import again

When the file changes, choose **Import a Compose file again** in the app's **More** menu and paste the new version. It compares the file with what the copy has now and stages only the differences: *Compares the file with what this environment has now and stages only the differences. Variables are never overwritten.* Choose **Stage the differences**.

- New services are added, staged.
- Services whose image, tag or settings changed are updated, staged.
- New variables are added. A variable that already exists keeps its value. If the file has another value, you see *booking-api: APP_ENV differs in the file; change it in Variables if the file is right.*
- A line such as `S3_BUCKET: ${S3_BUCKET:-}` means "the value set for every part, if there is one". An import before Stackstead 2.0.9 saved it as an empty value of the part, which hides the one for every part. When that is so, the names are listed with **Use the values for every part**: choose it and the empty ones go, staged. Nothing changes until you do.
- A service that is no longer in the file is kept: *worker is not in the file any more; it was kept. Delete it yourself if it should go.*
- Managed databases keep their own settings.

It says, for example, *1 added, 2 changed, staged.*

## Example: moving a stack from Dokploy

A typical Dokploy stack for a Laravel API with PostgreSQL and Redis:

```yaml
services:
  booking-api:
    image: ghcr.io/your-org/booking-api:v2.3.1
    ports:
      - "8000:8000"
    environment:
      APP_ENV: production
      APP_KEY: ${APP_KEY}
      DB_HOST: db
    depends_on: [db, cache]
    labels:
      traefik.enable: "true"
      traefik.http.routers.booking.rule: Host(`shop.example.com`)
    networks: [dokploy-network, default]
  db:
    image: postgres:17
    environment:
      POSTGRES_PASSWORD: ${DB_PASSWORD}
    volumes:
      - db-data:/var/lib/postgresql/data
  cache:
    image: redis:8
networks:
  dokploy-network:
    external: true
volumes:
  db-data: {}
```

**Check the file** reports:

```text
Info  dokploy-network: dropped. Every environment has its own private network, where services reach each other by name.
Info  booking-api: APP_KEY comes from a variable you set in Stackstead.
Info  booking-api: port 8000 is served at its web address (HTTPS) instead of a raw port 8000.
Info  booking-api: depends_on (cache, db) does not order starts here; all services start together and apps should retry their connections.
Info  booking-api: traefik labels were dropped; set its web address in Domains.   (the app's Addresses tab)
Info  db: POSTGRES_PASSWORD comes from a variable you set in Stackstead.
```

Then:

1. For `db` and `cache`, choose **Managed database** (PostgreSQL 17 and Redis 8). `booking-api` is linked to both and gets `DATABASE_URL` and `REDIS_URL`; change your app to read them, or keep `DB_HOST: db`, which still reaches the database by name.
2. Choose **Import, staged**.
3. On `booking-api`, set `APP_KEY` as a secret in **Variables**. It is a required variable, so the deploy is blocked until it is set.
4. Set the release step to `php artisan migrate --force` (see [Databases](databases.md#run-migrations-with-the-release-step)).
5. Deploy from the bar, and check the app on its temporary address.
6. Copy your data from the old database into the new one, for example with `pg_dump` on the old server and `psql` through `stackstead db connect db` on your computer.
7. Add `shop.example.com` on the app's **Addresses** tab, and point its DNS at the new server (see [Domains and HTTPS](domains.md)).

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| `config/nginx.conf is larger than 256 KB. Only small text files can be added; use a volume for bigger ones.` | The file was not added. | Put bigger files on a volume. |
| `this Compose file could not be read: ...` | Nothing was imported. | Fix the error it names; `docker compose config` on your computer shows the same. |
| `this is not a Compose file: ...` | The text is not valid YAML. | Check the indentation, or upload the file instead of pasting. |
| `This environment already has a service called booking-api. Import into an empty environment, or use Import again.` | Nothing was imported. | Use **Import again**, or import into another environment. |
| A line marked **Not supported** | That part is not in Stackstead. | Do it the way the line says before you deploy. |
| The deploy is blocked: `booking-api is missing APP_KEY` | Variables written as `${...}` must be set in Stackstead, unless they have a default (`${NAME:-default}`). | Set them in **Variables**, then deploy. |

More in [Troubleshooting](troubleshooting.md).
