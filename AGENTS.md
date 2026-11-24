# AGENTS.md

The guide for everyone, people and AI coding agents, who works on this repository. Read it before your first change.

## What this is
**Stackstead** is a self-hosted, AI-native deployment platform and control centre. It runs apps and databases on your own servers, backs them up, watches them, and explains everything in plain words.

It is a product for anyone, not built around one person's sites.
- Full design: `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md`.
- The UI reference: the drawing in `redesign/v6` (open `redesign/v6/index.html` over any local HTTP server). Every dashboard page is rebuilt to its drawing, not restyled. The owner's rulings, one line each, are in `docs/notes/v6-rulings.md`; the page-by-page comparison is `docs/notes/v6-drawing-audit.md`. Older designs (`docs/prototype/demo-v4`, `demo-v2`, `redesign/v3`) are history only.

**It is not** a GitHub Actions clone, a Kubernetes platform, a mail host, or a simplified toy. "Easy to understand" means **full depth, explained**, never hidden features.

## Architecture in one minute
- `cmd/brain`: the **control server**. Dashboard, JSON API, helper port and scheduler, in one Go binary.
- `cmd/agent`: the **helper** on each server. It joins with a single-use code, then keeps an outbound, mutually authenticated connection.
- `proto/`: messages between brain and helper.
- `internal/actions`: the **only write path**. Every change a person, the assistant or MCP can make is an action with a minimum role, a risk tier and an Activity record.
- `internal/*`: one package per responsibility (tenancy, auth, pki, fleet, servers, metrics, api, agent, install).
- `web/`: the React dashboard, embedded into the brain binary.
- `docs/decisions/`: decision records. Add one whenever you deviate from the design.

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
| Activity | The audit log of every change. |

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
- **One write path.** State changes go through `actions.Registry.Execute`. Handlers never write tables directly. Exempt: sessions, helper hello and metrics ingest, and the signed-out paths (first-time setup, helper join and spending a password link), which still write Activity.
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
- **The dashboard follows the v6 drawing.** Screens follow `redesign/v6` (docs/superpowers/specs/2026-11-23-dashboard-v6-design.md). Colours, sizes and corners come from the tokens in `web/src/styles.css`, never raw values. Pages live in `web/src/routes/<area>/` beside their data, shared pieces in `web/src/components/`. Every route has an entry in `web/src/test/parity.ts`, and every file outside `components/ui` uses tokens and the shared pieces only (no `text-[13px]`, no Tailwind palette colours, no old `components/kit`). `web/src/test/drift.test.ts` enforces this in CI.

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
| `docs` | Builds the docs site (`docs/site`, Astro Starlight) into `docs/site/dist`. The build fails on any broken internal link. Edit pages in `docs/site/src/content/docs`. |
| `release` | Builds a complete release into `dist/release`: `stackstead-brain-linux-{amd64,arm64}` (dashboard built in), `stackstead-agent-linux-{amd64,arm64}`, `install-control.sh` and `SHA256SUMS`. Pushing a `v*` tag runs the same build in CI and publishes a private GitHub release (`-` in the tag marks a pre-release). |
| `deploy` | Installs or upgrades a control server over SSH: `make deploy HOST=<address> VERSION=<tag or local> [SSH_KEY=<key>] [SSH_USER=root] [ARGS="--domain ..."]`. Checks `SHA256SUMS`, copies only what the server needs, runs the installer (`--upgrade` when already installed) and cleans up on both ends. |
| `dev-db` | Starts PostgreSQL 18 for development (`deploy/dev/compose.yml`) on host port 5440, or `STACKSTEAD_DEV_PG_PORT`. |
| `dev` | Runs the control server on http://localhost:8080 (dev database, data in `.dev/brain`) and the dashboard's Vite dev server on http://localhost:5173 together. Stopping one stops the other. On an empty dev database it also loads the sample workspace from `redesign/v6/data.js` (`internal/devseed`) and signs you in without a password; `STACKSTEAD_DEV_SEED=0` keeps it empty. To start over, `docker compose -f deploy/dev/compose.yml down -v` and delete `.dev`. |
| `dev-agent` | Simulates a server on this machine: `make dev-agent N=1 CODE=<code> FP=<fingerprint>` joins once (state in `.dev/agent1`), then runs; later just `make dev-agent N=1`. Use another N for more servers. |

## Releases and dependency updates
- **Renovate** opens a pull request for every update, and CI tests it: Go modules, npm (`web`, `docs/site`), GitHub Actions, and the versions pinned in code (Caddy in `internal/agent/proxy.go` and `internal/install/install-control.sh`, the current Docker Engine in `internal/servers/docker.go`). Configuration: `renovate.json`; `tools/task/renovate_test.go` fails if a pin moves and the configuration no longer finds it.
- **Grouping:** minor and patch updates arrive together each Monday; security updates arrive on their own, at once, labelled `security`. A new Caddy waits 7 days (decision 0009).
- **Rhythm:** a security fix goes out in a patch release within days. Everything else is gathered into a regular release, about monthly. Helpers update themselves to the control server's version in stages; Caddy and the Docker Engine notice move with the release.
