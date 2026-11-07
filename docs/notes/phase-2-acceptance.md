# Phase 2 acceptance run

Plan Task 28, against design section 12. Written as the run goes.

## Setup

- **Control server and apps:** the test VPS `2.29.115.157` (Hetzner, 2 vCPU, 4 GB, Ubuntu), dashboard `https://2-29-115-157.sslip.io`, running this branch (`make deploy VERSION=local`, 2026-11-07), apps beside the control server through the shared Caddy proxy (enabled in Task 6).
- **Second server:** not used. The owner chose to run on the test VPS alone; the two-server part is left for a later run.
- **Own domain through Cloudflare:** not used this run (owner's call: domains and Cloudflare get their own round of testing later). Apps use their temporary `sslip.io` addresses, with HTTPS.
- **Sample apps:** the private repository `iamkingsleyf/stackstead-acceptance-samples`: one anonymised Go app (`web`, `worker`, `migrate` roles), a WordPress Compose stack and an nginx Compose stack. GitHub Actions builds `ghcr.io/iamkingsleyf/stackstead-acceptance-samples` (private) as `:latest` from `main` and `:v1.0.0`, `:v1.1.0`, `:v1.2.0`, `:v1.3.0-badmigration` (its release step fails on purpose) from tags.
- **Registry login:** added by the owner in Settings, Integrations (`ghcr.io`, a token with only `read:packages`); the test with `:latest` passed.
- **Who did what:** the owner signed in to the dashboard and entered every token; Claude drove the dashboard in the owner's session, ran the measurements from its machine, and checked logs and the database over SSH.

### Found while setting up

- The helper does not update itself between two `dev` builds (rollouts skip `dev`), so after `make deploy VERSION=local` the helper binary was replaced by hand. Expected for dev builds; real releases roll out.
- GitHub Actions does not start workflows when more than three tags are pushed at once, and the first push of a new private package can be refused ("denied") once. Both are GitHub behaviour, not Stackstead's.

## Results

| # | Item | Result |
|---|---|---|
| 1 | Web app with PostgreSQL | Passes (own domain through Cloudflare not run). Dropped requests at the switch found and fixed ([#125](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/125)): 2,372 of 2,372 requests answered through six deploys |
| 2 | Web app, three workers, Redis, PostgreSQL, release step | Passes for the group deploy, the failing migration and registry watching. The CI deploy of the group was not run (owner's call) |
| 3 | WordPress Compose stack | Passes after fixing `${VAR}` values the import dropped |
| 4 | Compose app behind nginx | Passes after fixing temporary addresses shared between projects |
| 5 | Moving data through the tunnel | Not run (owner's call); the command-line tool downloads from the control server |
| 6 | Staging and promote | Passes: 282 of 282 requests answered during the promote |
| 7 | The shared machine | Passes with a brief interruption at the one-time switch (Task 6: 4 of 300 requests in a 9 s handover); none from deploys since |
| | No secret value in any log or record | Passes: 32 secret values, none in the database, logs or proxy log |

## Item 1: a web app with PostgreSQL

Project **Notes**, environment `production` on `server1`, made in the dashboard: PostgreSQL 18 `notes-db` (New service, Database) and the app `notes` from the private image at `v1.0.0`, port 8080, linked to `notes-db` (Linked apps, Link an app), health check `http` on `/health`.

- **First deploy** (staged bar, Deploy, both services): the dialog said *Nothing runs yet, so nothing is interrupted*; checks passed. `notes` succeeded in 6 s (04:35:10 to 04:35:16), `notes-db` in 9 s. The private image was pulled with the saved registry login.
- **Temporary address:** `https://notes.2-29-115-157.sslip.io` answered `sample v1.0.0: 1 visits`, then 2, 3 (the count lives in PostgreSQL); `/health` 200; certificate issued by Let's Encrypt (YE2), valid to 5 Feb 2027.
- **Own domain through Cloudflare:** not run (see Setup).
- **Updates:** v1.1.0 (Deploy a tag in the dashboard, 3.6 s) and v1.2.0 (3.5 s), measured with continuous requests (one new connection per request, about 1.5 a second, from Claude's machine over the internet):
  - v1.1.0: 94 of 95 answered; 1 failed (no response).
  - v1.2.0: 115 of 115 answered.
- **Rollback** to v1.1.0 from the Deployments tab: the dialog said *Database changes are not undone, and variables keep their current values*; done in 2.6 s, trigger `rollback`.
- **More deploys to measure the drop:** four more deploys (v1.2.0 and v1.1.0 in turn) with the rollback: 338 of 342 answered; 4 failed, each about a second before a deploy finished (3 empty replies, one 502 after 3.5 s).
  - **Cause 1, fixed** (`05dd6c1`): the stop of the old copies did not wait for the helper to apply the switch, so an old copy could stop while the proxy still sent it requests.
  - **After that fix**, six deploys: one empty reply, at the switch.
  - **Cause 2, found:** with six clients over the internet, ten plain Caddy config reloads (no deploy) dropped 37 of 395 requests: every request in flight at a reload, even plain HTTP redirects; none from the server itself. Caddy opens new listening sockets on every reload (their inodes change), and connections still arriving from a distant visitor are reset or closed without an answer. Each deploy reloaded Caddy, because routes named each version's container addresses.
  - **Cause 2, fixed** (`c270f92`, `1ee8b4d`): routes name each app by a stable name (`ss-<service>.stackstead.internal`) that the helper answers on `127.0.0.1:931` (a privileged port, so only the helper can take it), and Caddy looks it up every second. A switch changes the answer, waits for Caddy to look again, then the old copies stop; Caddy's configuration does not change. Domain changes still reload it.
  - **Measured again**, six deploys (v1.2.0 and v1.1.0 in turn, 08:22 to 08:27) with six clients sending requests continuously from Claude's machine: **2,372 of 2,372 answered**, no Caddy reload. Deploys take about 4.5 s (the switch waits 2 s for Caddy).
- **Linked apps** on the database page still said *No apps linked* right after linking (the list is worked out from the app's variables; see #115).

### Found in item 1

- **[#125](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/125):** requests dropped at the proxy switch, as above. Fixed.
- **Layout:** at about 800 px wide with the sidebar open, the project page is wider than the window, so the staged bar's buttons are cut off on the right.

## Item 2: a web app with three workers, Redis, PostgreSQL and a release step

Project **Orders**: PostgreSQL 18 `orders-db`, Redis 8 `orders-cache`, `web` (port 8080, http health check) and `worker-emails`, `worker-reports`, `worker-imports` (command `worker`), all four apps in deploy group `orders` with the release step `migrate`. Set up through the dashboard's API in the owner's session (item 1 had gone through each screen by hand).

- **First deploy** (staged bar): the databases came up. The group's release step first failed because Claude typed `/sample migrate`; the image's entrypoint is already `/sample`, and the release command replaces the image's command. Nothing changed. With `migrate`, migrations ran once, then all four started, were checked and switched together (08:51:54 to 08:52:11). Each visit is counted in PostgreSQL and queues a job in Redis; all three workers took jobs.
- **A migration that fails:** `v1.3.0-badmigration` to the group gave *Failed at release: The release step exited with code 1. Nothing was changed; the current version keeps running.*, with the app's own line in the log. 80 of 80 requests were answered by v1.0.0 throughout.
- **Registry watching** of `latest` on the group: the first check only noted where `latest` pointed (*now following latest (770ad3579f8d)*). A commit to `main` rebuilt `latest` in GitHub Actions; Stackstead deployed it by itself about a minute later, release step included (*deployed latest@sha256:e8348cab...*, 10:09:58).
- **CI deploy of the group:** not run; the owner chose to skip it this round. The deploy endpoint's group behaviour is covered by tests (TestDeploy_ServiceInGroupDeploysTheGroup, TestDeployToken_ForServiceInGroupIsRefused).

Found: the deploy dialog says *Deploy 3 services* for two databases and a group of four, and uses the running-version wording on a first deploy with a group ([#130](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/130)). While watching, the trigger log gains a *nothing new* line every minute and keeps only 500 ([#131](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/131)).

## Item 3: a WordPress Compose stack

Project **Blog**, Import Compose file in the dashboard, with the WordPress, MariaDB, Redis and cron stack (Dokploy style, `${DB_PASSWORD}` for both passwords).

- **The report** explained the dropped `dokploy-network` and Traefik labels and that `depends_on` does not order starts, showed no values, and offered Redis as a managed database (chosen). Imported 4 services, staged.
- **Found and fixed:** the import dropped `WORDPRESS_DB_PASSWORD: ${DB_PASSWORD}` and `MARIADB_PASSWORD: ${DB_PASSWORD}`, so WordPress could not reach its database. Variables can now refer to others (`${NAME}`, filled in at deploy, `1ccccaf`). The security review of that change found that a value built from a secret was shown in the variable list and that masking could fail open; fixed in `5c9bd0b`, `3d2ef9f`, `569e862` and `6471956`, each with a test.
- **Import again** with the same file added the two variables, but also staged removing the port and health check set in Stackstead ([#127](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/127)) and claimed an unchanged secret differed ([#128](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/128)). Those settings changes were discarded.
- **MariaDB** had set itself up on its first start without the password (before the fix), so its `wp` user did not exist. It was created inside the container from the container's own variables; a fresh import does not need this.
- **WordPress** then answered (302 to its setup page). Its Compose service lists no ports, so the import gave it none and said nothing ([#129](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/129)); port 80 was set by hand.
- **Uploads survive a deploy:** a file written to `wp-content/uploads` was still there in the new copy after a deploy that replaced it, and the cron sidecar saw the same file.

## Item 4: a small Compose app behind nginx

Project **Shop**: nginx 1.29 with its `nginx.conf` pasted alongside, in front of `traefik/whoami`, on Dokploy's network. The report dropped the network with its explanation; the config became a file mounted at `/etc/nginx/conf.d/default.conf`.

- **Found and fixed:** its `web` got the same temporary address as the Orders project's `web` (`web.2-29-115-157.sslip.io`), and the proxy sent both to one app. A later service with the same name and environment in another project now gets its project's short id (`web-cf2e36...`); the first keeps its address (`60b8352`).
- After the fix, `/health` answered `ok` from nginx's own config, and `/` reached the API container through nginx by name.

## Item 6: staging and promote

- **Add environment** `staging` as a copy of Orders `production`: new empty PostgreSQL and Redis, the four apps and their own deploy group; no secrets to set (production's are automatic). Deployed at v1.2.0 (its own migration ran), at `web-staging.2-29-115-157.sslip.io`.
- **Promote** from the staging `web` page (Deploy menu, Promote to another environment): the dialog explained that the exact image goes live and only the image changes. Production got `v1.2.0@sha256:d7709fde...`, the digest staging runs, with its release step first, for all four services. 282 of 282 requests to production were answered during it (196 by v1.0.0, then 86 by v1.2.0).

## Item 7: the shared machine

Everything above ran on the test VPS beside the control server, behind the shared Caddy proxy. The one-time switch to the shared proxy (Task 6) dropped 4 of 300 dashboard requests in a 9-second handover. Since #125, deploys do not reload the proxy, so they do not interrupt the dashboard; adding a domain still reloads it ([#126](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/126)).

## No secret value in any log or record

32 secret values were read from the running containers (database passwords, Redis passwords, `DB_PASSWORD`, MariaDB's root password) and searched for in the control server's whole database dump (894 KB: deployment logs, trigger log, Activity and the rest), its log, the helper's log and the proxy's log: **none found**.

## Item 5: moving data through the tunnel

Not run; the owner chose to skip it this round (it needs the owner's personal token in the command-line tool). The tool's six builds are served by the control server (`/downloads/cli/linux/amd64` answered 200), and the tunnel is covered by tests (TestTunnel_* in the helper, fleet and API, and TestDbConnect_ListensAndRelays).

## Left for a later round

- Item 1 with the owner's own domain through Cloudflare (proxy on).
- A second server.
- Item 2's CI deploy of the group, and item 5's tunnel from Claude Code.
