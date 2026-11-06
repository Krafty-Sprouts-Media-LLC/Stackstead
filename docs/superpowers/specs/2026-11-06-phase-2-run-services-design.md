# Phase 2 design: Run services

Status: draft for the owner's approval (2026-11-06). It builds on the platform design (`2026-11-05-stackstead-platform-design.md`, "the spec"), sections 4, 5.3–5.5, 5.7 and 5.14. Where this document differs from the spec, it says so and this document wins.

## 1. Intent

Phase 2 is the step that lets Stackstead run real apps on the servers it already watches, so the owner can start moving off Dokploy (Milestone A).

**The bar:**
- every common app shape (section 4) runs **at least as well as on Dokploy**;
- setup mistakes are **caught before a deploy** where possible, and explained plainly when they happen.

**Why that bar.** The owner's deploys rarely fail on Dokploy, and when they do it is "setup file/configuration issues". The owner could not name one thing about running apps that must be dramatically better; the pain that started Stackstead is backups, which come in Phase 4. So Phase 2 aims for solid parity plus "improvement all round", and spends extra effort only where real friction was found (section 4).

**Success** is the acceptance run in section 12: four app shapes running with HTTPS on real servers, deployed from CI, updated with no downtime and rolled back.

## 2. Goals, non-goals, anti-goals

**Goals:**
- Run apps from container images, including private ones (GitHub's registry first), and from Compose files.
- Projects, environments and services; databases (PostgreSQL, Redis) that Stackstead creates and connects.
- Web addresses with automatic HTTPS: temporary addresses at once, and the user's own domains, with or without Cloudflare's proxy.
- Variables and secrets in three layers, entered once where possible.
- Deploys with no downtime, health checks, a release step, rollback, and staged changes.
- Deploys triggered by hand, by CI, or by a new image appearing in a registry, each with a visible trigger log.
- A tunnel so the owner's tools and coding agents can reach a database during development.
- Helpers that update themselves, so new helper features reach existing servers (issue #52).

**Non-goals (later phases):**
- Building from Git (Phase 3).
- Backups and data snapshots (Phase 4).
- Alert rules, uptime checks and log search (Phase 5).
- The Dokploy importer (Phase 6).
- The assistant and MCP (Phase 7).
- Terminals and the database console (Phase 9).
- Preview environments and sleep-when-idle (v1.x).
- Environments spanning several servers (v1.x, with a WireGuard mesh).
- Autoscaling.

**Anti-goals (failure even if it technically works):**
- **Shaped around the owner's apps.** The owner's projects were surveyed as a sample of common shapes. Nothing in the product may depend on their names, conventions or quirks.
- **Container jargon in the default view.** The glossary (spec section 4) binds the UI: "service", "app", "database", "deployment", "staged change". Never "container", "volume" or "compose" without context.
- **Silent failure.** A deploy that did not happen, a trigger that was ignored, or a check that failed must always say what happened and why.
- **Secrets leaking:** into logs, deployment records, Activity, the trigger log or error messages.
- **Databases open to the internet by default.**
- **Apps going down because the control server is down.** Helpers keep running and healing what they have (spec 5.3).

## 3. Constraints

- **Systems:** Ubuntu 26.04 or 24.04, Debian 13 or 12; amd64 and arm64.
- **Software:**
  - Docker Engine 29.x, which the helper installer must now install (the spec said so; Phase 1 did not);
  - Caddy 2.11.x on each app server.
- **Small servers:** typical servers are 2 vCPU with 4 GB of memory, sometimes without swap (#51).
- **Placement:** one server per environment (spec 5.4). The data model keeps `server` per service; the rule lives in the action layer.
- **Apps on the control server's own machine, or on separate servers (owner's choice: support both):**
  - On a shared machine, the web proxy (Caddy) takes ports 80 and 443, and passes the dashboard's own domain through to the control server on a local port. The dashboard keeps its address and working HTTPS throughout.
  - Existing installs switch over automatically the first time apps are enabled on that machine (through the installer's `--upgrade` path), with the same automatic way back if the dashboard stops answering.
  - A control server alone on its machine keeps working as today.
- **Existing architecture:** every change goes through actions, with a role check and an Activity record (spec 5.14). Helpers connect out on port 7443. Workspaces are fully separate.
- **Roles:**
  - developers deploy and change apps;
  - admins and owners also manage databases, domains, integrations and environments;
  - viewers read and never see secret values (spec 9).
- **Project access (spec 5.14, built in Phase 2, my call):**
  - members can be limited to assigned projects;
  - every new action and query checks project access from the start, because adding it later means revisiting all of them;
  - deploy tokens are scoped to one group or service.
- **Deployment of Stackstead itself:** private releases and `make deploy` (#41); helpers update from their control server.

## 4. App shapes Phase 2 must run

Surveyed from 13 real projects (anonymised). Counts are out of 13.

| Shape | How common | What it needs from Stackstead |
|---|---|---|
| **Web app plus workers from one repository**: a web part, 1–4 queue workers, sometimes a scheduler. The same image with a different command, or separate images per role. | 9 | Several services that deploy together, at one version. |
| **Image built in CI and pushed to GitHub's registry** | 11 | Private registry access; a deploy call from CI; or watching the registry for new tags. |
| **Database migrations at start-up**, which race when several copies run | 7 | A release step that runs once, before any copy switches. |
| **PostgreSQL** (one needs pgvector) | 9 | Managed PostgreSQL, with extensions. |
| **Redis** (one app needs two, with different eviction settings) | 9 | Managed Redis, settings per instance. |
| **S3 storage, email, third-party APIs** | 7–8 | Variables only (these stay external). |
| **Compose stacks**: an app behind nginx, or WordPress with MariaDB, Redis, a cron sidecar and init jobs (some build on the server today) | 4 | Compose import that maps onto services; ready images only until Phase 3 adds building. |
| **Long graceful shutdowns**, up to 30 minutes | 3 | A configurable stop period. |
| **Uploads or media kept on disk** | 3–4 | Volumes that survive deploys. |
| **Secrets read from files** (`*_FILE`) | 1 | Optionally mount a variable as a file. |
| **Websockets**; **a raw TCP port** (SFTP) | 1 each | The proxy passes websockets; a published port when asked. |
| **Search engine** (Meilisearch) | 2 | Run as an app from its image with a volume (no special support). |

Edge cases to handle without designing around them: Compose files that assume Dokploy's own network, `extends` and profiles, multi-arch images, `HEALTHCHECK` in the image, and old Dockerfiles in reference folders.

## 5. The service model (owner's preference; the details are my call)

**Separate services, with linked deploys.** This replaces the spec's line (5.4) that workers are "processes of the same service". The owner prefers each piece as its own service, as in Dokploy, Coolify, Render and Railway. Stackstead adds what makes Heroku's model attractive, without its single-image limit.

- **Project → environment → services.**
  - A project starts with one environment, `production`. "Add environment" copies the services and settings into a new one (say `staging`), with its own variable values, empty databases and its own addresses.
  - **Promote** deploys the image an environment runs into another environment, unchanged. It never rebuilds.
- **A service** is an **app** (web, worker, scheduled job, tool) or a **database**. Each has its own status, logs, metrics, settings, restarts and scaling.
- **Deploy groups.**
  - App services can be linked to a shared image (`ghcr.io/org/app`).
  - A deploy of the group, whether by hand, from CI or from the registry, moves every linked service to the same tag together. No service in the group is left on an old version once the deploy succeeds.
  - Services in a group may still use different images (a worker image with ffmpeg) if they are listed with their own image under the same group. One deploy then names a tag for each, or a shared tag.
- **The release step.** A group or service can have a release command (for example a migration command) that runs **once**:
  - in a one-off copy of the new image, with the new variables, **before any new copy starts**, as on Heroku and Render (the new version's health check usually needs the new database layout);
  - if it fails, nothing starts and the deploy fails with its output;
  - the old version keeps serving while it runs and until the switch, so **migrations must keep working with the old version**: add columns and tables, and remove them in a later release. The docs and the setting itself say so.
- **Compose import (my call):**
  - A Compose file is pasted or uploaded, with any small files it mounts (such as an nginx config). It is converted **once** into ordinary services in an environment: images, commands, variables, volumes, ports, health checks, start order (`depends_on`) and graceful stop periods.
  - `extends` is resolved; profiles are offered as a choice.
  - **Ready images only** in Phase 2: a `build:` entry is reported plainly ("build this image in CI, or wait for Git builds in Phase 3").
  - Networks that only exist on another platform (such as Dokploy's) are dropped with an explanation, because every environment has its own private network.
  - Anything not supported is listed, never silently dropped.
  - "Re-import" compares a new file with the services and offers the differences as staged changes. Keeping the file in charge (Compose from Git) comes with Phase 3.
- **Scheduled jobs** are app services with a schedule (cron syntax or plain words like "every day at 03:00") that run the image with a command, one at a time, with a timeout. Their runs are listed with exit status and output.

## 6. Variables and secrets (my call, owner agreed to the layering)

**Three layers.** Each service's settings page shows its final list, with where each value comes from.

| Layer | Entered | Examples |
|---|---|---|
| **Automatic** | By Stackstead | `DATABASE_URL` and `REDIS_URL` for linked databases; the service's public URL |
| **Environment (shared)** | Once per environment | `SMTP_*`, `S3_*`, `AUTH_SECRET`, API keys |
| **Service** | On the service; overrides a shared value with the same name | `PORT`, `WORKER_TYPE=media` |

- A shared variable can be limited to the services that need it.
- **Secret values** are encrypted at rest (spec 5.14). They are hidden in the UI unless revealed, and revealing one is logged. They are never written to logs, deployment records or Activity; records store names and a change marker only.
- **As a file:** any variable can also be mounted as a file, for images that read `*_FILE`.
- Changing a variable is a **staged change** (section 9) until deployed.
- **Build-time variables** (`NEXT_PUBLIC_*`) belong to the user's CI in Phase 2, because Stackstead does not build. Phase 3 brings them in.

## 7. Databases

**Real, full PostgreSQL and Redis**, created and connected by Stackstead.

- **Phase 2 manages them:**
  - create on the environment's server, with the version chosen (PostgreSQL 16–18; extensions such as pgvector through an image variant);
  - data on a persistent volume;
  - a private network, so only the environment's services can reach them;
  - connection strings filled in automatically for linked services;
  - a strong generated password, shown on request;
  - restarts, logs and basic metrics.
- **Redis:** each instance has its own settings (memory limit, eviction policy, persistence on or off), because one app needs two instances with different eviction settings.
- **MariaDB/MySQL** follows the same model if time allows (one surveyed app uses MariaDB). Otherwise it runs from the Compose import (section 10) until it is added.
- **Databases are always one copy at a time.** Version upgrades are explicit actions, never part of an app deploy, and are announced in the UI.
- **Later:** backups and point-in-time restore come in Phase 4; the console, users and slow queries in Phase 9.
- **Reaching a database from your computer:**
  - **The tunnel (Phase 2).** `stackstead db connect <database>` opens a local port (for example `localhost:5432`) that forwards through the helper's existing outbound connection. Nothing opens on the server. It is tied to the person's account and role, recorded in Activity, and closes when the command stops. This is for the owner's tools and coding agents during development, and it is enough for them. **Who may open one (my call):** owners and admins; developers only on databases where "allow developers to connect" is on (off by default), because a tunnel gives full access to the data.
  - **Public access, as a stretch.** One switch opens a dedicated port with encryption required, an optional IP allowlist and a self-test that says plainly whether it is reachable and why not. The owner does not need it, so it is built only if time allows.
  - **The `stackstead` command-line tool** starts in Phase 2 with `login`, `db connect` and `deploy`. The deploy command is the same call CI uses (section 8).

## 8. Deploy triggers (owner agreed)

1. **By hand:** a Deploy button on the service or group.
2. **From CI:**
   - CI calls one address with the image tag, using either a webhook URL with a rotatable token or an API token limited to "deploy this group" (the scoped token from spec 9).
   - The call **waits** for the result and returns success or failure with the reason, so a deploy that did not happen fails the CI run instead of passing silently.
   - An official GitHub Action and `stackstead deploy` wrap the call; plain `curl` works too. This is #32, moved into Phase 2 with this design.
3. **Watching a registry (my addition):**
   - a group can follow a tag (`latest`, where the image changes but the tag does not) or a version pattern (`v*`, `v2.*`);
   - Stackstead checks the registry every minute (configurable) and deploys new images by itself.
   - This covers apps whose CI pushes images but never calls a deploy, which the owner hit with Dokploy.
4. **The trigger log** on every service and group lists every deploy request and registry check with its result and reason. For example: "ignored: tag v1.2 does not match v2.*", "deployed v2.3.1 (from CI, run 4512)", "registry check failed: the GitHub registry token has expired".

## 9. Deploys: how a new version goes live

**Order of a deploy:**
1. **Pre-deploy checks** (below).
2. **Pull** the new images.
3. **Release step** (if any), once, while the old version keeps serving.
4. **Start** the new copies next to the old ones.
5. **Health checks pass.**
6. **Switch** traffic, and replace workers.
7. **Stop** the old copies after their graceful stop period.

A failure at any step leaves the current version running and says which step failed and why. A failure after the release step leaves the database migrated; the old version keeps working, because migrations only add.

**Downtime rules (my call, the owner asked me to decide):**
- **Services without volumes:** no downtime, always.
- **Services with volumes:** no downtime by default. Both copies share the volume for the overlap, which ordinary upload folders tolerate.
- **"One copy at a time" switch:** for services that must never run twice (a SQLite file, an app that takes a lock). They stop, then start. The UI says beforehand that this costs a few seconds of downtime.
- **Databases:** always one copy at a time (section 7).

**Health checks:**
- An HTTP path (status 200–399), a TCP port, or a command run inside the copy.
- If none is set and the image defines `HEALTHCHECK`, that is used. Otherwise "the process stays up for 10 seconds" is the fallback, flagged in the UI as weak.

**Graceful stop:**
- a stop signal, then a configurable wait (default 30 s, up to 60 min) before a forced stop;
- workers finish their current job when the image supports it.

**Pre-deploy checks: setup mistakes caught before anything changes.** Each is reported in the what / does it matter / what to do form:
- required variables that are not set. Stackstead knows which variables a service needs from three sources: its Compose file (`${VAR}`), links between services, and an optional "required variables" list on the service, which can be filled from an uploaded `.env.example`. A plain image does not say what it reads, so without that list this check stays quiet;
- the port the service listens on differs from the one configured (the helper checks what the new copy actually opens);
- the health check path does not answer on the new copy;
- the image cannot be pulled (wrong name, missing registry login, wrong platform such as an amd64-only image on an arm64 server);
- the domain does not point here (Cloudflare-aware, section 10);
- not enough memory or disk on the server for both copies during the overlap.

**Staged changes (spec glossary):**
- edited settings are saved but not live until deployed;
- a bar shows how many changes are pending, with a review that shows before and after (secret values hidden);
- one Deploy applies them together, and Discard drops them;
- staged changes belong to the environment, not to one person;
- **a deploy from CI or registry watching changes only the image version** (my call). Staged changes stay staged, and the trigger log says so ("2 staged changes were not included"). A deploy from the dashboard includes them.

**Rollback:**
- every deployment keeps its settings snapshot and image;
- Rollback redeploys the previous image with that deployment's settings, keeping the last 5 per service for 24 hours (spec 5.4);
- it does not undo database migrations, and the UI says so; the data snapshot before a release step comes with backups in Phase 4.

**Resources and copies:**
- CPU and memory limits per service;
- a number of copies (replicas) for web apps, balanced by the proxy, and for workers;
- databases always run one copy.

**Published ports:** an app can publish a raw TCP port on the server (for example SFTP on 2222), with a warning that it is open to the internet.

## 10. Web addresses and HTTPS (owner uses Cloudflare DNS, proxy on for some)

- **Caddy on each app server,** managed by the helper. Embedding Caddy in the helper or driving its admin API is the builder's call.
  - It handles HTTPS, HTTP/2 and 3, websockets, force-HTTPS, `www` to apex redirects, compression and basic auth.
- **Temporary addresses:** every web service gets one at once, for example `booking-api.2-29-115-157.sslip.io` with HTTPS, labelled "for testing" (spec 5.5). The workspace wildcard domain from the spec is supported once a DNS provider is connected.
- **Own domains, without connecting Cloudflare:**
  - Stackstead shows the exact record to add and checks DNS.
  - It **recognises Cloudflare's addresses**, so the status reads "proxied through Cloudflare", not "points elsewhere".
  - It gets the certificate with HTTP-01. If Cloudflare's SSL mode would block that, it says which setting to use ("Full (strict)").
- **Own domains, with a Cloudflare API token (optional, brought forward from Phase 10):**
  - Stackstead creates or fixes the DNS record itself, and proves ownership through DNS (DNS-01). This works whatever the proxy and SSL settings are.
  - It allows the wildcard workspace domain.
  - It never touches records it did not create (for example the owner's storage subdomains).
- **Certificate state is shown per domain:** issuer, days left, and failures with reasons.

## 11. Servers and helpers

- **The helper installer installs Docker Engine** from Docker's repository when it is missing, and offers swap on small servers without it (#51).
- **The helper keeps the desired state for its server:**
  - services, networks, volumes and Caddy routes;
  - it restarts crashed services by itself and applies new desired state when the control server sends it;
  - it reports what is actually running, so the dashboard shows the truth and drift is visible.
- **Helpers update themselves** from their control server, in stages, with an automatic way back (#52).
- **The Servers page** shows Docker and Caddy versions, and what runs on each server.

## 12. Acceptance (what "done" means)

On real servers (the test VPS, which also runs the control server, plus a second server), the owner can do the following, all through the dashboard, CI or the command-line tool:

1. **A web app with PostgreSQL:**
   - deployed from a private GitHub registry image;
   - a temporary address, then the owner's domain through Cloudflare with the proxy on, with valid HTTPS;
   - updated twice with no downtime, measured by requests sent continuously during the deploy;
   - rolled back.
2. **A web app with three workers, Redis, PostgreSQL and a migration release step:**
   - CI calls one deploy for the group, and all four services move to the same tag;
   - a migration that fails stops the deploy and leaves the old version serving;
   - registry watching deploys a newly pushed `latest`.
3. **A WordPress Compose stack** (WordPress, MariaDB or managed database, Redis, a cron sidecar):
   - imported from its Compose file and mapped onto services;
   - uploads survive a deploy.
4. **A small Compose app behind nginx,** built from ready images with its nginx config pasted alongside, imported with its Dokploy-specific network removed and explained.
5. **Moving data by hand:** the owner connects to a database with the tunnel from Claude Code and loads data.
6. **A staging environment** added to app 2. A version tested there is promoted to production unchanged.
7. **The shared machine:** apps on the test VPS run beside the control server. The dashboard keeps its address and HTTPS before, during and after the switch to the shared proxy.

Throughout: every action appears in Activity, every trigger appears in the trigger log, and no secret value appears in any log or record.

## 13. Left to the builder

- The data model and API shapes, within the existing action layer.
- The helper protocol messages for desired state, results and log streaming (backward compatible for one release, #52).
- Whether Caddy is embedded or run alongside the helper.
- Which Compose features are supported in Phase 2, beyond what section 12 needs. Unsupported keys are reported plainly, never silently dropped.
- Registry polling details, beyond respecting registry rate limits.
- The command-line tool's packaging, and how it signs in (it should reuse API tokens).
- Task order and phasing inside Phase 2. The screens follow demo v4: projects, project, service tabs, deployments.
- How much log viewing Phase 2 needs:
  - at least the deployment's own log, and a live tail of each service's output;
  - search and history stay in Phase 5.

## 14. Calls made in this design (for the owner to check)

The owner asked me to make these, or did not cover them. Each is marked "my call" above.
- **Service model:** separate services with deploy groups, shared variables and a release step (section 5). The owner agreed to the mix.
- **Release step order:** it runs before new copies start, so migrations must keep working with the previous version (sections 5 and 9).
- **Downtime rules:** no downtime by default, a "one copy at a time" switch, and databases always one copy (section 9).
- **CI and registry deploys** change only the image; staged changes stay staged (section 9).
- **Registry watching and the trigger log** (section 8).
- **Compose import** is a one-time conversion of ready images, with re-import offered as staged changes (section 5).
- **Required-variable checks** use Compose files, links and an optional list (section 9).
- **Access:** project-level access is built now. Tunnels are for owners and admins, and for developers only where allowed (sections 3 and 7).
- **Cloudflare:** the DNS connector is brought forward from Phase 10 (section 10).
- **Public database access** is a stretch goal (section 7).
- **Helpers:** self-update (#52) and swap on small servers (#51) are in Phase 2 (section 11).
- **Shared machine:** how the proxy takes over ports 80 and 443 is the builder's call, within the rules in section 3. Supporting both layouts is the owner's choice.
