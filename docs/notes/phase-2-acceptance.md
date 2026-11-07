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
| 2 | Web app, three workers, Redis, PostgreSQL, release step | |
| 3 | WordPress Compose stack | |
| 4 | Compose app behind nginx | |
| 5 | Moving data through the tunnel | |
| 6 | Staging and promote | |
| 7 | The shared machine | |
| | No secret value in any log or record | |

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
