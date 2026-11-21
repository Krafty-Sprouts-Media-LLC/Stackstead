# Add an app: design

Issues: #423 (the guided flow), and with it #414, #191, #421, #422, #416. Look: `redesign/v5/add-app.html` (accepted 2026-11-21) and `redesign/notes/add-app-references.md`.

## 1. Why

The owner wants his apps running on Stackstead (2026-11-21). On a new test server, with GitHub connected and a repository with a Dockerfile, getting to a first deploy took instructions from outside the dashboard at every step: no Git choice in New service, a repository list that can't be searched, nothing that reads the repository, a Git source that saves without switching, nothing leading on after the server joined. The parts exist; nothing joins them into a path.

## 2. Goals

- One page from "which repository" to a running app, with every field already filled from the repository and the servers, so the owner changes only what he wants different.
- It works for the owner's own apps as they are: a single Dockerfile (Happy: `app/Dockerfile`, port 3000), and a Compose file with parts (Telema: web and worker built from the repo, PostgreSQL, Redis, MinIO).
- What can't apply is not offered: a server it doesn't fit on is shown as not fitting, with why.

## 3. Non-goals (this piece)

- Bringing an app's data over from Dokploy (the Phase 6 importer does that; joining it to this flow is the next piece).
- Monorepos with several apps, other Git hosts, apps from a template.
- Redrawing the other v3 pages (the app's own page stays v3's project page).
- Routing and the rest of Phase 8 (paused).

## 4. The flow (as drawn in v5)

1. **Where its code is:** a searchable list of the repositories GitHub shares (type `hap`, see `Happy`), newest push first. If GitHub isn't connected, the page says so and connects it first (in a new tab; the list refreshes on return).
2. **Reading it:** Stackstead reads the default branch and shows what it found, line by line: a Compose file and its services, the Dockerfile(s) and their folders, the port (`EXPOSE`) and health check (`HEALTHCHECK`), `.env.example` and how many variables.
3. **What it is:** the parts, each with one plain line and its defaults, changeable in place: built from which Dockerfile and folder, its port; PostgreSQL and Redis images become **databases Stackstead runs** (backed up nightly) unless switched to a plain part; a reverse proxy in the Compose file (nginx, Traefik, Caddy) is **left out**, because Stackstead's proxy does that job with HTTPS, with a switch to keep it.
4. **Where it runs:** the servers, each saying whether it fits ("Does not fit: Telema needs about 1.9 GB"); the one it fits best is chosen. For a single part, memory with a suggested value.
5. **Its address:** its Stackstead address by default, or your own domain with the one DNS record to add; a part with no web port gets none.
6. **What it needs:** the variables from `.env.example` and the Compose file, sorted: **needs you** (a field each), **set by Stackstead** (a database URL, a secret it makes, the address), **keep their default**, **left empty**, **left out** (only the old host used them). Deploy waits until every "needs you" has a value.
7. **Deploy:** one button; the page shows the steps and the build's last lines as they happen, then the address and "Open <app>".

## 5. How it is built

- **Reading a repository** is a new read on the control server: through the GitHub App, list the default branch's files (recursively, to a few levels), fetch the Compose file, the Dockerfiles and `.env.example`, and turn them into a **proposal**: parts, variables, sizes, and which servers fit. A Compose file goes through the existing Compose planner, which gets one change: a service with `build:` becomes a part built from this repository (its Dockerfile and folder) instead of being refused. A repository without a Compose file but with Dockerfiles is one part per Dockerfile the owner keeps (one, usually).
- **Making the app** is one action: a project named after the repository, a production environment on the chosen server, each part as a service whose source is Git and **in use**, the databases Stackstead runs, the links that fill their URLs, the variables (secrets sealed), the address. It is in Activity like every other change. Then the deploy starts, as a deploy group, the way today's deploys run.
- **The page** lives in the dashboard at **New, App** (the New menu, Projects, and the first-run guide after a server joins all lead there). It uses the dashboard's own components and v3's frame, following the v5 drawing's order and words.
- Folded in: a Git source that is saved is the source in use (#422); the searchable repository picker is used here and in Source & build (#421); the first-run guide leads on to Add an app after the server joins (#414); New service offers "From GitHub" by opening this flow (#191); the guides and the Compose report say Git builds work (#416).

## 6. Defaults (settled by me; the owner may overrule)

- Memory per part: 256 MB for a web part, 512 MB when the Compose file or the framework asks for more (Next.js), 512 MB for PostgreSQL, 128 MB for Redis; the Compose file's own limits win.
- Health check: the Dockerfile's `HEALTHCHECK` when there is one; else an HTTP check on `/` of the port, answering below 500.
- Deploy on every push to the default branch: on.
- The project's name: the repository's name; the environment: production.

## 7. Acceptance (the owner, on his test server)

1. Add Happy from `iamkingsleyf/Happy` with no instructions: the Dockerfile in `app/`, port 3000 and FAL_KEY as the one value it needs are found; it deploys and answers at its Stackstead address.
2. Add Telema on a server with room: web, worker, PostgreSQL, Redis and files are proposed; the database URLs are set by Stackstead; the Google values are asked for; it deploys.
3. On a 1 GB server, Telema is shown as not fitting, with why.
