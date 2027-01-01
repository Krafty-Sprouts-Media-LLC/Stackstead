# AGENTS.md

The guide for everyone, people and AI coding agents, who works on this repository. Read it before your first change.

## What this is
**Stackstead** is a self-hosted, AI-native deployment platform and control centre. It runs apps and databases on your own servers, backs them up, watches them, and explains everything in plain words.

It is a product for anyone, not built around one person's sites.
- Full design: `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md`.
- The UI reference: **the drawing in `redesign/v10`** (owner, 2026-12-22; open `redesign/v10/stackstead-v10.html`, it works offline). Read `redesign/v10/HANDOFF.md` before any screen work: its rules, colours, page list and order. Every dashboard page follows its drawing since 3.0.0, and CI compares each with it (`web/e2e/match.mjs`), with the menus, side panels and questions it opens. The owner's rulings (`docs/notes/v6-rulings.md`), the page-by-page comparison (`docs/notes/v6-drawing-audit.md`) and every other design note are in the private repository [Krafty-Sprouts-Media-LLC/stackstead-private](https://github.com/Krafty-Sprouts-Media-LLC/stackstead-private) since 2026-12-09, with the older drawings; v6 and v7, which some comments still name, are in this repository's history up to 2.23.0; the first designs (`docs/prototype`) and the drawing of the AI page (`redesign/3-2-0-ai`), which comments and older plans also name, are in it up to 3.3.2. Security findings are issues in that same private repository (labelled `security`) or a private advisory here, never a public issue. The owner's later drawing of some pages (2026-12-23) is `redesign/v10-refresh` (open `stackstead-v10-refresh.html`): a page it draws follows it. It was drawn from an older copy, so where the two disagree on what Stackstead does, `redesign/v10/HANDOFF.md` wins (memory is measured; nothing unknown is shown).

**It is not** a GitHub Actions clone, a Kubernetes platform, a mail host, or a simplified toy. "Easy to understand" means **full depth, explained**, never hidden features.

## Architecture in one minute
Three commands, one shared protocol, one write path, and one package per responsibility under `internal/`.

- `cmd/brain`: the **control server**. Dashboard, JSON API, helper port and scheduler, in one Go binary.
- `cmd/agent`: the **helper** on each server. It joins with a single-use code, then keeps an outbound, mutually authenticated connection.
- `cmd/stackstead`: the command-line tool. For example, `stackstead db connect` opens a local port to a managed database through the control server.
- `proto/`: messages between brain and helper.
- `internal/actions`: the **only write path**. Every change a person, the assistant or MCP can make is an action with a minimum role, a risk tier and an Activity record.
- `web/`: the React dashboard, embedded into the brain binary.
- `docs/decisions/`: decision records. Add one whenever you deviate from the design.

Every package under `internal/`, grouped by what it is for. `tools/task/agents_test.go` fails when a package is missing from this list.

**People and access**
- `internal/tenancy`: people, workspaces, memberships, invites and instance admins.
- `internal/auth`: sign-in: passwords, sessions, two-step codes, the login limiter and first-time setup.
- `internal/tokens`: API tokens, shown once; revoke and rotate.
- `internal/selfupdate`: the deploy token of a part that updates its own app, worked out from the master key and never kept.
- `internal/activity`: the audit log: every change, who or what made it, and when.
- `internal/api`: the control server's JSON HTTP API, used by the dashboard.
- `internal/assistant`: the dashboard's AI assistant and its settings (on or off, provider, model, monthly cap).
- `internal/investigate`: the read-only tools AI clients use to answer "why is it doing this?"
- `internal/airequests`: what an AI asks to change (#2452): the catalogue of changes, the plan each makes, and a person approving, declining or undoing it. Add a change an AI may ask for here.
- `internal/mcp`: the MCP server: AI clients sign in with the browser or a key, run read-only queries, and ask for changes.
- `internal/keywrap`: wraps the workspace's backup key to a helper's or a browser's public key.
- `internal/pki`: the control server's private certificate authority: client and server certificates for helpers.
- `internal/tlsx`: serves the dashboard over HTTPS (Let's Encrypt, or the internal certificate until then).
- `internal/control`: the dashboard's own address and the switch to its own domain.

**Projects, services and variables**
- `internal/projects`: projects, environments, and who may see them.
- `internal/previews`: a preview copy of an app for each pull request (#1306, decision 0014): an app's preview rules, and the previews.
- `internal/services`: apps and databases, deploy groups, and required variables.
- `internal/variables`: environment variables and secrets in three layers, sealed at rest and masked in any text.
- `internal/databases`: managed PostgreSQL and Redis, and the owner's timed change windows.
- `internal/dbupdates`: once a day, looks for a newer minor version of each database.
- `internal/compose`: imports a Compose file once, as ordinary services.
- `internal/importer`: moves a Dokploy project into Stackstead.
- `internal/files`: the rules for the Files tab: which paths are allowed, which names look secret, who may do what.
- `internal/filesvc`: the control server's side of the Files tab.
- `internal/sftpaccess`: SFTP to one volume (#815): who turned it on, its sign-in, the desired state it adds, when it ends, and its Activity.
- `internal/sftpd`: the SFTP program the helper runs in a container for one volume: SFTP only, every path inside the volume.
- `internal/terminals`: terminal sessions on the control server, holding dangerous commands until the person answers.
- `internal/danger`: the list of commands nothing undoes, shared by the control server and the helper.
- `internal/links`: turns dashboard links written with ids into links with names.

**Deploys, domains and registries**
- `internal/deploys`: staged changes, deployments, their logs, and the deploy engine.
- `internal/devseed`: fills a development installation with sample history.
- `internal/diskuse`: keeps what fills each server's disk, measured once a day and when looked at, and says what grew.
- `internal/domains`: web addresses for services, and certificates through DNS (DNS-01).
- `internal/integrations`: the Cloudflare connector: DNS records for its own domains only.
- `internal/registry`: reads image registries (exists, platform, tags, digests); never pulls.
- `internal/reach`: checks that visitors can reach each server on ports 80 and 443.
- `internal/uptime`: checks every public app address once a minute, and takes check-ins from jobs.
- `internal/bucketrules`: flags a backup bucket's lifecycle rules that would delete backups.

**Helpers and servers**
- `internal/servers`: machines in each workspace, join codes, rename and remove.
- `internal/fleet`: the control server's side of the helper connection: one live WebSocket per server.
- `internal/agent`: the helper's code: joining, running jobs, and sending metrics.
- `internal/install`: serves the install script, the internal CA certificate and the helper binaries.
- `internal/icons`: the icons people choose for apps and servers, and the workspace logo; uploads are redrawn as a small PNG before they are kept.
- `internal/backups`: backups of services: where they go, when they run, what they keep; the helpers run restic.
- `internal/rehearsal`: checks a rehearsed rebuild of the control server on a spare machine and writes the report the owner keeps; it only reads (#1307).
- `internal/logs`: searches a service's kept output on its helper, with every line cleaned first.
- `internal/logkeep`: keeps lines on disk, a day file each, and searches them: services' output on a helper, and the control server's and each helper's own log.
- `internal/loglevel`: works out how serious a line of app output is.
- `internal/metrics`: stores the samples helpers send, and the control server's samples of its own machine, and answers range queries for the charts.
- `internal/machine`: reads the machine it runs on (CPU, memory, disk, network); the helper and the control server both use it.
- `internal/moves`: the record of moving an environment to another server (#546) and the lock that holds its backups, deploys, restores and database work while it moves.
- `internal/movecheck`: the check before a move starts: room on the new server, storage, what is under way, the quiet time's estimate, and a look inside the databases on the old one.
- `internal/room`: a server's room for new apps (#2050): its memory less the most it really used in the last 7 days (builds left out) and the margin kept for the system and builds; nothing is set aside per app. Add app, moves, previews and alerts' memory fixes count by it.
- `internal/alerts`: one row per problem, said through the notification outbox.
- `internal/notify`: email and Telegram messages in the four-field style.

**GitHub and builds**
- `internal/github`: GitHub App access for the rest of Stackstead, without holding the app's key.
- `internal/apps`: adds an app from its repository in one go; nothing from the repository runs while it is read.

**Plumbing**
- `internal/config`: the control server's settings, read from environment variables.
- `internal/db`: the PostgreSQL pool and the embedded SQL migrations.
- `internal/secrets`: seals small secrets with the master key (AES-256-GCM).
- `internal/controlsecrets`: lists every kind of secret the control server keeps sealed, for masking its own log and for a rehearsal to open.
- `internal/update`: the control server's self-update: versions, signed manifests and the root one-shot that applies them.

### How a deploy travels
1. An action (through `actions.Registry.Execute`) records a queued deployment in `internal/deploys`.
2. The deploy engine (`internal/deploys/engine.go`) runs its steps in a fixed order: pre-deploy checks, pull, release step, start, health checks, switch, stop the old copies. One deploy per service at a time.
3. The engine sends each step to the helper through `internal/fleet`; the helper runs it (`internal/agent/jobs.go`) and reports back.
4. A failure at any step leaves the current version running and says which step failed and why.


## Glossary (binding for UI copy and API names)
| Word | Meaning |
|---|---|
| Workspace | Private top-level space: members, servers, projects, backups. Nothing is visible across workspaces. |
| Project | Services that work together. |
| Environment | A copy of a project's services: production, staging, `pr-142`. |
| Service | Anything that runs. Kinds: **app** and **database**. |
| Server | A machine services run on. |
| Helper | The small program on each server (package `agent`). |
| Control server | The machine running Stackstead itself. |
| Deployment | One release of a service. |
| Activity | The audit log of every change, and of who read or downloaded Stackstead's own logs. |

Never say "agent", "node" or "container" in the default UI.

## Message style
Applies to every error, alert, empty state and confirmation:
1. What happened.
2. Does it matter.
3. What to do.
4. Optionally, a technical detail line, shown smaller.

Further rules:
- Name the thing.
- Never blame the user.
- Say what is *not* lost.
- Give numbers meaning ("81% full, about 21 days left").
- No em dashes in UI copy.

## Hard rules
- **One write path.** State changes go through `actions.Registry.Execute`. Handlers never write tables directly. Exempt: sessions, helper hello and metrics ingest, the Activity records of who read or downloaded Stackstead's own logs (#880; they change nothing), and the signed-out paths (first-time setup, helper join and spending a password link), which still write Activity.
- **Workspace scoping.** Every query on a workspace-owned table filters by `workspace_id`. Cross-workspace access returns *not found*.
- **Secrets.**
  - Never logged, never returned after creation, never sent to an AI model.
  - Passwords use argon2id.
  - Tokens and codes are stored as SHA-256 hashes.
  - The TOTP secret and the CA key are sealed with the master key.
- **Never** use `InsecureSkipVerify` outside tests. CI enforces this.
- **Never put safety behind a paywall.** Monitoring, logs, backups, alerts and restore are core features.
- **Comments.** Every file starts with a header comment saying what it is for. Every exported Go identifier and every TS export has a doc comment. Comments explain *why*.
- **Tests first.** Write the failing test, watch it fail, then make it pass.
- **Dependencies.** Add with `@latest`; never pin a version from memory.
- **Commits.** Use Conventional Commits.
- **The dashboard follows the v10 drawing.** Screens follow `redesign/v10` and its `HANDOFF.md`. A new page, menu, side panel or question gets a spec in `web/e2e/match/`, and its elements carry `data-match`. Colours, sizes and corners come from the tokens in `web/src/styles.css`, never raw values. Pages live in `web/src/routes/<area>/` beside their data, shared pieces in `web/src/components/`. Every route has an entry in `web/src/test/parity.ts`, and every file outside `components/ui` uses tokens and the shared pieces only (no `text-[13px]`, no Tailwind palette colours, no old `components/kit`). `web/src/test/drift.test.ts` enforces this in CI.

## Tracking work
Work is tracked in GitHub issues on `Krafty-Sprouts-Media-LLC/Stackstead`, filed as it happens rather than afterwards.
- **One issue per piece of work.** File one for each plan task, each bug or security finding (including automated review findings), and each change of plan the owner asks for.
- **Log first, don't detour.** A finding that does not block the task at hand is filed as an issue (`status: planned`, with what happened and why it matters) and left for later; the current task carries on. Fix it on the spot only when it blocks the current task: its tests cannot pass, or the build is broken. The owner decides when logged issues get scheduled.
- **Labels.**
  - Exactly one status label: `status: planned`, `status: in progress`, `status: done`, `status: deferred`, or `status: blocked`.
  - A type label: `task`, `bug`, `security`, or `enhancement`.
  - The phase milestone, for example "Phase 1: Foundation".
- **Moving status.**
  - Set `status: in progress` when work starts.
  - When finished, switch to `status: done` and close the issue as completed, with a comment naming the commit(s).
  - For `deferred` or `blocked`, the issue says when or on what it moves.
- **Issue text** follows the message style: what happened, whether it matters, what was done or what "done" means. Name the tests that prove it.
- **Branches and pull requests.** Each piece of work (one dashboard page, one fix) goes on its own branch and ends in a pull request. A pull request is ready when the GitHub Actions `ci` workflow is green; questions for review go in its description under "Questions for review", numbered, each with the default already built. The agent that opened a pull request squash-merges it itself once `ci` is green and its own review of the diff finds nothing open, then deletes the branch (owner, 2026-11-24); it stops and asks in the PR only for an owner decision (behaviour the spec does not settle, anything destructive or security-sensitive beyond the plan, or a release). Releases are a tag on `main`, cut only when the owner asks.
- **Where tests run.** Heavy work (dev servers, PostgreSQL containers, full test suites) runs in the cloud session or in CI, never on the owner's computer.

## Commands
The task runner is cross-platform Go, so it works on Windows without make: `go run ./tools/task <target>`. On Linux and macOS, `make <target>` does the same.

| Target | What it does |
|---|---|
| `test` | `go test ./...`. Docker must be running: tests start PostgreSQL 18 in a container. |
| `lint` | golangci-lint. Install with `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`. |
| `build` | Builds the dashboard (`web/`, needs Node 24) into `web/dist`, then both binaries into `bin/`; the control server embeds the dashboard. |
| `web-check` | Dashboard checks: Biome (format and lint), the TypeScript type check, and the Vitest tests. |
| `docs` | Builds the docs site (`docs/site`, Astro Starlight) into `docs/site/dist`. The build fails on any broken internal link. Edit pages in `docs/site/src/content/docs`; link to another guide by its file (`backups.md#restore`), so the link works on GitHub too. A merge into main puts them on GitHub Pages (`guides.yml`). |
| `release` | Builds a complete release into `dist/release`: `stackstead-brain-linux-{amd64,arm64}` (dashboard built in), `stackstead-agent-linux-{amd64,arm64}`, `install-control.sh` and `SHA256SUMS`. Pushing a `v*` tag runs the same build in CI and publishes a private GitHub release (`-` in the tag marks a pre-release). |
| `prune` | Prunes the release bucket: keeps the channel indexes, the newest 3 final releases, the newest pre-release and what those need first; removes every other `releases/<version>/` folder and its index entries (indexes re-signed first). Dry run unless `DRY_RUN=false`. Needs `STACKSTEAD_SIGNING_KEY`, `RELEASE_BUCKET`, `RELEASE_ENDPOINT`, `RELEASE_KEY_ID` and `RELEASE_KEY_SECRET`. Publishing a release runs it too; by hand: Actions, release, Run workflow. Never touches GitHub releases. |
| `deploy` | Installs or upgrades a control server over SSH: `make deploy HOST=<address> VERSION=<tag or local> [SSH_KEY=<key>] [SSH_USER=root] [ARGS="--domain ..."]`. Checks `SHA256SUMS`, copies only what the server needs, runs the installer (`--upgrade` when already installed) and cleans up on both ends. |
| `dev-db` | Starts PostgreSQL 18 for development (`deploy/dev/compose.yml`) on host port 5440, or `STACKSTEAD_DEV_PG_PORT`. |
| `dev` | Runs the control server on http://localhost:8080 (dev database, data in `.dev/brain`) and the dashboard's Vite dev server on http://localhost:5173 together. Stopping one stops the other. On an empty dev database it also loads the sample workspace (`internal/devseed`) and signs you in without a password; `STACKSTEAD_DEV_SEED=0` keeps it empty. To start over, `docker compose -f deploy/dev/compose.yml down -v` and delete `.dev`. |
| `dev-agent` | Simulates a server on this machine: `make dev-agent N=1 CODE=<code> FP=<fingerprint>` joins once (state in `.dev/agent1`), then runs; later just `make dev-agent N=1`. Use another N for more servers. |

## Releases and dependency updates
- **Renovate** opens a pull request for every update, and CI tests it: Go modules, npm (`web`, `docs/site`), GitHub Actions, and the versions pinned in code (Caddy in `internal/agent/proxy.go` and `internal/install/install-control.sh`, the current Docker Engine in `internal/servers/docker.go`). Configuration: `renovate.json`; `tools/task/renovate_test.go` fails if a pin moves and the configuration no longer finds it.
- **Grouping:** minor and patch updates arrive together each Monday; security updates arrive on their own, at once, labelled `security`. A new Caddy waits 7 days (decision 0009).
- **Rhythm:** a security fix goes out in a patch release within days. Everything else is gathered into a regular release, about monthly. Helpers update themselves to the control server's version in stages; Caddy and the Docker Engine notice move with the release.
