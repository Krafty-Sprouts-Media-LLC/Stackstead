# The Stackstead app standard: design

Approved by the owner (2026-11-22). Once approved, Add an app, the Dokploy importer, the assistant and the owner's own reshaping of his apps all work from this one list.

## 1. Why

In the owner's words: managed hosts set rules ("do not bring this plugin or that theme") not only because they already do the job, but because they have worked hard to optimise the whole system so that everything follows the same rules and runs smoothly and effectively: no app using more than it needs, no conflicts from layers on layers. The platform does its part better, and expects each app to do its part well. Stackstead builds the mechanisms apps plug into, so it can track, trace and manage whatever it hosts, without interfering with how each app works inside.

The owner's apps were built for Dokploy. They will be reshaped to this standard, because Stackstead is what manages them, allocates their resources and traces them.

What went wrong first: Happy brought its own nginx, and Add an app kept it. If every app keeps its own way of doing the platform's jobs, within a few dozen apps there are twenty proxy configurations, nobody knows which layer answered a request, and an alert's cause is guesswork.

## 2. Principles

1. **One way per job.** Each job below is done by Stackstead, once, the same for every app.
2. **The platform's job is done better than an app could.** Where Stackstead claims a job, it really does it (compression, headers, limits); an app that is reshaped loses nothing.
3. **The app does its own part well.** What only the app can do (its cache rules, its health answer, clean shutdown) is the app's, and the standard says exactly what.
4. **The standard is the default; an exception is visible.** Stackstead proposes the standard shape. Keeping something non-standard is possible, but it is marked on the app, counted, and never the quiet default.
5. **Nothing inside the app is touched.** Stackstead never rewrites an app's code. What the app should change is a written list, the app's **To do**, for its owner to work through.

## 3. What Stackstead does, so an app does not bring it

| Job | Stackstead's way | Today | An app does not bring |
|---|---|---|---|
| Address, HTTPS, routing | Its proxy on every server, certificates by itself | Built | Its own reverse proxy (nginx, Traefik, Caddy, HAProxy) in front of itself, certbot |
| Compression, security headers | The proxy: zstd and gzip (built), and the standard headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, HSTS), each only when the app sends none | Built (headers 2026-11-22) | Its own proxy for these |
| Upload size | 100 MB by default; a limit per address, set on its Domains | Default built (2026-11-22); per address **to build** | A proxy for `client_max_body_size` |
| Health | Health checks before going live, and every minute after | Built | Its own watchdogs |
| Copies, rolling deploys, rollback, restarts | Copies of each part, one switch at a time, rollback to any version | Built | Process managers running several processes in one part (pm2 cluster, supervisord) |
| Scheduled jobs | Scheduled parts, with alerts when one fails or is missed | Built | Cron containers (ofelia, cron sidecars); in-app schedulers report through **check-ins** |
| Background work | A part with no address (a worker) | Built | Workers inside the web part's container |
| Databases | PostgreSQL and Redis Stackstead runs: backups, upgrades, alerts | Built (MySQL and others come as plain parts) | A database inside the app's container, a database port open to the internet |
| Backups | Nightly backups of databases and volumes, restore into a test copy; **to build:** download any backup as a plain file (a `pg_dump`, a folder archive) to keep or load anywhere | Built (download to build) | Separate containers or cron jobs whose only job is copying the database or volumes on a schedule. **An app's own export and import** (a file its users or owner download and upload elsewhere) is the app's feature and welcome: see section 4a |
| Logs | Everything a part writes to its output is kept 14 days, searchable, with its level read | Built | Log files inside the container, log shippers |
| Usage | CPU, memory, network and disk of every part, with alerts | Built | Monitoring agents |
| Config and secrets | Variables, secrets sealed, files mounted, values shared across parts | Built | `.env` files baked into images, secrets in the repository |
| Updates | Deploy on push from Git, waiting for GitHub's checks | Built | Watchtower and other self-updaters |
| Database changes | The release command, run once before the new version goes live, after a snapshot | Built | Migrations run by every copy at start |

## 4. What an app does: its part

1. **Listens on `PORT`** (Stackstead sets it; **to build**: set on every part with a port) on all addresses (`0.0.0.0`), plain HTTP: HTTPS is the proxy's.
2. **Answers `GET /healthz`** quickly with 200 when it can serve, without slow work.
3. **Writes its log to its output**, one line per event, with its level; JSON lines are read field by field.
4. **Stops cleanly on SIGTERM** within its stop time (30 seconds by default): finishes what it is doing, closes connections.
5. **Reads its settings from variables only.** Nothing that differs between servers is baked into its image.
6. **Keeps no state in its container** except in volumes it declares.
7. **One process per part.** A worker is its own part.
8. **Runs its database changes as the release command**, safely twice.
9. **Sets its own cache headers** for what it serves (the proxy passes them on).

## 4a. An app's own backup or export

An app may have its own way to save and restore its data: an export its users download, an import that loads it on any server, a backup it writes to its own storage. That is the app's feature, inside the app, and it is welcome: it keeps the app portable beyond Stackstead. The standard asks only that:

- It runs **inside the app** (a page, a command, or the app's own scheduler), not as a separate container beside it.
- When it runs on a schedule, it **calls its check-in**, so a missed or failed run raises an alert like any other.
- It writes to **storage outside the server** (R2, S3) or hands the file to the person, never only to the server's disk: a backup on the same disk is lost with the server.
- It is not counted as Stackstead's backup: Stackstead keeps backing up the databases and volumes either way, so there are two independent copies.

## 5. Mechanisms apps plug into

So Stackstead can track and trace every app the same way:

| Mechanism | What the app gets or uses | Today |
|---|---|---|
| `PUBLIC_URL` | The app's own address | Built |
| `DATABASE_URL`, `REDIS_URL` | The databases it is linked to | Built |
| `PORT` | The port to listen on | Built (2026-11-22) |
| `STACKSTEAD_APP`, `STACKSTEAD_PART`, `STACKSTEAD_ENVIRONMENT` | Who and what it is | Built (2026-11-22) |
| `STACKSTEAD_VERSION` | The commit or tag running | **To build** (needs the deploy's own version, not the service's) |
| `X-Request-ID` | The proxy gives each request an id (or keeps the visitor's), passes it to the app and logs it; an app that logs it lets one request be followed through its logs | **To build** |
| Check-ins | A URL an in-app job calls when it ran, so a missed run raises an alert | Built |
| Release command | Database changes, once per deploy | Built |
| App metrics (`/metrics`) | Read by Stackstead when the app offers it | Later |

## 6. How the standard is applied

- **Add an app and the Dokploy importer** propose the standard shape. Anything that does a job of section 3 is **left out** by default, built from the repository or not (Happy's nginx, built `FROM nginx`, included), with one line on what it did and where each thing goes now.
- **What only the app can change** becomes the app's **To do**, kept on the app's page: "Set cache headers for images and CSS in Express (nginx did this)". The owner ticks them off as he reshapes the app.
- **Keeping something non-standard** is a switch, and the app's page then shows it as an **exception** ("Runs its own nginx, not the Stackstead way"), counted on Home.
- **The assistant** knows this standard and answers from it.
- **The guide** has a page "The Stackstead way", for the owner reshaping his apps and for anyone else.

## 7. Happy, as the example

Add an app would propose: `app` gets the address; `nginx` is left out. Its config did compression and security headers (the proxy does these), allowed 40 MB uploads (Happy's address gets a 40 MB limit), set cache headers (Happy's To do: set them in Express), blocked hidden files (the app does not serve them), answered `/healthz` (the app answers it already).

## 8. Order of building (each with its own design or plan, as usual)

1. The proxy: compression, security headers, upload limit per address.
2. `PORT` and the `STACKSTEAD_*` variables on every part.
3. Add an app (and the importer) apply the standard: left out by default, the app's To do, exceptions.
4. `X-Request-ID` from the proxy, and logs that follow one request.
5. The guide's "The Stackstead way".
6. Later: app metrics.

## 9. Settled by me (the owner may overrule)

- The headers set by default, and that an app can still send its own (the app's wins, so nothing it relies on breaks).
- No upload limit becomes a 100 MB default, changeable per address.
- The list of what an app does not bring (section 3), and that MySQL and the like stay plain parts until Stackstead runs them.
