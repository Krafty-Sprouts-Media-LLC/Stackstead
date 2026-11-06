# Stackstead: self-hosted, AI-native deployment platform

**Design document. Draft 2, 2026-11-05.** Reviewed once by an independent builder; its questions are resolved inline.
Working name: *Stackstead* (placeholder, see Open decisions).
Owner: Kingsley (KSM). Written for a capable builder who cannot ask the owner questions.

Companion material in this folder:
- `demo-v2/`: clickable prototype of the dashboard. **This is the visual and interaction spec.** Open `demo-v2/index.html`.
- `demo/`: first prototype. Rejected as too shallow; kept only as a record.
- `notes/control-centre-ia.md`: information architecture draft.
- `notes/stack-versions-2026-11-05.md`: verified versions of every part of the stack.
- 24 reference open-source platforms (Dokploy, Coolify, ZaneOps, Temps, Peon, Openship, HivePaaS and others) in the sibling folders. They are for study. See "Reference code and licences" before copying anything.

---

## 1. Intent

### Why this exists
The owner moved from managed panels (SpinupWP, ServerAvatar) to Dokploy and found it hard to trust:
- **Confusing structure.** Settings are scattered and unexplained. Dokploy has 21 ungrouped settings pages, and "Deployments" means two different things.
- **Weak monitoring.** On self-hosted Dokploy, rich monitoring is effectively switched off. Apps on remote servers get none, and there is no historical time range.
- **Backups you cannot reason about.** They are split across 5 places (database tab, compose tab, volume tab, web-server settings, overview). The owner could not tell whether "Dokploy, a volume or an application" was protected.
- **Important features behind a paywall.**

The goal is a **modern deployment platform and control centre** that a developer finds complete and a non-technical person can understand. AI is built in from the start, not bolted on.

### What "easy to understand" means here (owner's definition)
"So easy my granny can understand it" means **clarity, guidance and plain language**. It does **not** mean fewer features or hidden depth.

The first prototype hid depth and was rejected as "shallow, bare, not an admin control centre". The rule is: **full depth, explained.**

### Who it is for
1. **The owner first.** He runs his own and his clients' sites and apps: WordPress/WooCommerce, Laravel, Next.js, n8n and others, on Hetzner and DigitalOcean.
2. **Anyone, later, as a product.** It is designed as a product for any user, never around "the owner's sites". Possibly it will become a hosted service, the way Coolify Cloud or Dokploy Cloud run.
3. **People with different skills:**
   - Developers want everything visible: Docker, logs, terminal, env vars, deploy pipelines.
   - Non-technical owners and clients want to know "is it OK, is it backed up, what do I do".
   - Agencies need client workspaces.

### What success looks like
- The owner moves all his apps off Dokploy and stops worrying about backups.
- Any screen can be understood in a few seconds. Each page opens with a plain-language verdict, and every alert says what happened, whether it matters, and what to do.
- A developer never hits a missing control they would have in Dokploy or Coolify.
- Restoring a service is a calm, tested, routine action.

---

## 2. Goals, non-goals, anti-goals

### Goals (version 1)
1. Run services (apps and databases) on one or many servers, from Git, Docker images, Compose files or templates, with automatic HTTPS.
2. **Backups as one coherent system** covering each service's database, volumes and settings, plus the platform itself. It has policies, storage destinations, run history, a safe restore, and automatic weekly restore drills.
3. **Monitoring that is complete on self-hosted:** server and service metrics with time ranges, a log explorer, uptime checks, alert rules and notification channels.
4. **An assistant** that explains, investigates and proposes fixes, and can act within rules the user sets. Everything risky waits for human approval.
5. **A built-in MCP server**, so Claude Code, Cursor and other tools can work with the platform under the same permissions and approval rules.
6. **An importer from Dokploy**, so the owner can switch.
7. **Workspaces (multi-tenant) from day one**, so client workspaces and a future hosted service need no re-architecture.

### Non-goals (version 1)
- A general CI system that clones GitHub Actions. We build on push and run release commands; tests stay in GitHub Actions.
- Kubernetes support. Docker on plain VPSes only.
- Running a hosted public service, signup or billing. The architecture must allow it later (section 13).
- Email hosting, edge/CDN, error tracking (Sentry-style), session replay, product analytics.
- Windows servers, and Linux other than the supported list. **Supported in v1:** Ubuntu 26.04 LTS (recommended for new servers) and 24.04 LTS, and Debian 13 and 12, on x86-64 and arm64. Docker Engine supports all four. The firewall uses nftables (through ufw on Ubuntu), and updates use unattended-upgrades. Other distributions are v1.x and community-tested.

### Anti-goals (failure even if it technically works)
- **Hiding depth to look simple.** A rejected first prototype already made this mistake.
- **Putting safety behind a paywall.** Monitoring, logs, backups, alerts and restore are never premium features.
- **AI with a back door.** The assistant and MCP clients use exactly the same actions, permissions and audit trail as a person. They never see secrets. They never act on high-risk things without approval.
- **Backups split by technical type.** The user must never have to work out whether a database, a volume or the platform is covered: one view answers it.
- **Unexplained jargon in the default view.** Technical terms may appear (developers need them), but never without a plain explanation nearby.
- **Building around one person.** It is a product; the owner is user number one.

---

## 3. Product principles
1. **Full depth, explained.** Three layers sit on top of every screen:
   - a one-sentence **verdict**;
   - **hint text**, which the user can switch off ("Guidance hints");
   - an **Explain** button that opens the assistant with context.
2. **One home per concept.** Backups have a single hub. Env vars have one editor with visible inheritance. "Deployments" means one thing.
3. **Grouped by job.** The navigation groups are Overview, Ship, Data, Infrastructure, Observe and Assistant. Settings are grouped into Workspace, Integrations, Platform and You.
4. **Staged changes.** Editing service settings queues a diff. The user reviews it, then deploys or discards it all together. Every deployment stores a config snapshot plus its diff, so rollback is exact. This comes from ZaneOps.
5. **One action layer.** Every change goes through the same action layer: from the dashboard, the assistant, MCP, the CLI and the API. Each action is typed, permission-checked, risk-rated, audited and, where possible, undoable.
6. **Colour only means state.** There are five tones: ok, warn, error, idle and running. State is always shown as a dot plus a word, never colour alone.
7. **Every action shows its steps as it runs**, in plain words ("Snapshot taken… Health check passed… Traffic switched").
8. **Destructive confirmations say what is *not* deleted**, and offer an undo point where possible.

---

## 4. Glossary (user-facing words)
These words are binding for UI copy, API names and docs. The default view never shows "container", "volume" or "compose" without context.

| Word | Meaning |
|---|---|
| **Workspace** | The private top-level account space: members, servers, projects, backups, settings. A client can have their own. Nothing is visible across workspaces. |
| **Project** | A group of services that work together (e.g. a shop, its database and its cache). |
| **Environment** | A copy of a project's services: `production`, `staging`, or a pull-request preview (`pr-142`). |
| **Service** | Anything that runs. Two kinds: **app** (website, API, worker, tool) and **database** (PostgreSQL, MySQL, MariaDB, Redis, MongoDB, ClickHouse). |
| **Server** | A machine services run on. A server can run apps, run builds only, or both. |
| **Helper** | The small agent on each server (in code: `agent`). |
| **Control server** | The machine running the platform itself: dashboard, API, assistant, MCP. |
| **Deployment** | One release of a service, with its pipeline, logs and config snapshot. |
| **Staged change** | An edited setting that is saved but not yet live. |
| **Backup policy** | A schedule and retention rule ("7 daily, 4 weekly, 6 monthly") attached to services. |
| **Storage destination** | Where backups go (S3-compatible, SFTP, another server). |
| **Restore drill** | An automatic test restore into a hidden copy that proves backups work. |
| **Alert** | An open problem, with severity **Outage**, **Action needed** or **Advisory**. |
| **Alert rule** | A condition that raises alerts. |
| **Approval** | A proposed risky action waiting for a person. |
| **Activity** | The audit log of every change, whether made by a person, the assistant, an MCP client, GitHub or the scheduler. |

*My call:* "service" is the umbrella word, with "app" and "database" as kinds. This replaces earlier conversation drafts that said "app" for everything.

---

## 5. Architecture

### 5.1 Components
```
                ┌────────────────────────────── control server ───────────────────────────────┐
 browser ──────►│ dashboard (React, embedded) ── API (HTTP+JSON) ── MCP server (/mcp)          │
 CLI / CI ─────►│        │                         │                     │                     │
                │        └──────────── ACTION LAYER (typed, permissioned, risk-rated, audited) │
                │                     │            │              │                            │
                │   PostgreSQL ◄── job runner   scheduler   assistant (LLM, BYOK)              │
                │   (state, audit, approvals,   (backups,   metrics + log query fan-out        │
                │    snapshots, metrics*)        drills, checks)                               │
                └───────────────▲────────────────────────────────────────────────────────────┘
                                │ outbound, mutually authenticated, long-lived connection
          ┌─────────────────────┼──────────────────────┬──────────────────────────┐
     server A (apps)        server B (apps)        server C (builds)
     helper + Docker        helper + Docker        helper + Docker + BuildKit
     + Caddy proxy          + Caddy proxy          + image registry
     + restic               + restic
```
\* The metrics store is the builder's choice; see 5.6.

### 5.2 Control server ("brain")
- **One Go binary.** It serves the embedded dashboard, the HTTP API, the MCP endpoint, the job runner, the scheduler and the assistant.
- **State** lives in PostgreSQL 18: workspaces, members, projects, environments, services, desired config, snapshots, deployments, staged changes, backup policies and runs, alerts, approvals, activity, tokens, and encrypted secrets.
- **Deployment layouts:**
  - **Separate (recommended):** a small control server (about 2 vCPU / 4 GB) plus app servers. If an app server dies, the dashboard still works and can help recover.
  - **All-in-one:** the control server and the apps on the same machine. This is for starting out.
  - Moving from all-in-one to separate must be a documented, supported migration.
- **The control server backs itself up hourly** (database plus encrypted secrets) to a storage destination. A documented "rebuild control server from backup" path must exist. Apps keep running while the control server is down, because helpers keep the last desired state.

### 5.3 Helper (agent)
- **One small Go binary per server.** It is installed by a one-line command with a single-use join code (expires in 1 hour). The installer also installs Docker if it is missing.
- **It connects out** to the control server over a mutually authenticated TLS connection: a per-helper certificate issued at join, rotatable. No inbound port, no SSH keys or passwords to share.
- **What it does:**
  - receives desired state and commands;
  - drives Docker, Caddy, BuildKit and restic;
  - streams logs, metrics and terminal sessions;
  - reports health every few seconds.
- **It works when the control server is unreachable.** It keeps services running, runs local health checks and auto-heal restarts, and buffers metrics and events for sync later.
- **Transport is the builder's call** (gRPC/Connect over HTTP/2, or WebSocket). It must support bidirectional streaming (terminal, logs), reconnect with backoff, and version negotiation.

### 5.4 Running services
- **Placement (my call, resolving a reviewer question): in v1, an environment lives on one server.** All its services, and all their replicas, run on that host and share a private Docker network.
  - Different environments and projects can sit on different servers.
  - Moving a whole environment to another server is a supported, guided action: copy volumes, start, switch.
  - This matches how the owner runs things today and keeps v1 free of cross-host networking.
  - **v1.x:** a WireGuard mesh between helpers, so one environment can span servers (e.g. a database on its own machine) and replicas can be spread out. The data model must allow `server` per service rather than per environment from day one; the v1 rule is enforced in the action layer, not baked into the schema.
- Docker Engine (29.x) runs containers.
- Each environment gets its own private Docker network. Services reach each other by name (`orders-db:5432`). Databases are never exposed publicly unless the user turns public access on.
- **Zero-downtime deploys:**
  1. start the new version next to the old one;
  2. pass the health check;
  3. switch proxy traffic;
  4. keep the old version for instant rollback (default 24 h; the last 5 images per service).
- Resource limits (CPU, memory) are set per service. Replicas are supported. Sleep-when-idle (wake on request) is v1.x.
- Workers (queue consumers, schedulers) are **processes of the same service**: same code and settings, different command. Scheduled jobs are per service, with cron or plain-words schedules.

### 5.5 Proxy, HTTPS and temporary addresses
- **Caddy 2.11 on each app server**, configured by the helper through Caddy's admin API, or embedded in the helper (builder's call).
- **Per-domain settings:** force HTTPS, redirects (www to apex), compression, basic auth, path prefix.
- **Certificates, three ways, chosen automatically:**
  1. **Normal domains (default):** ACME HTTP-01 from Let's Encrypt, with ZeroSSL as automatic fallback. Issued as soon as DNS points at the server and renewed about 30 days before expiry with no user action. Needs port 80 open (it is by default).
  2. **Wildcard certificates** (`*.apps.example.com`, preview domains): ACME DNS-01 through a connected DNS provider (5.13). One certificate covers every temporary and preview address.
  3. **Custom certificates:** upload a certificate and key (for companies with their own CA). Expiry is monitored like any other.
  - Certificate state, issuer and days left are shown per domain. Failures (rate limits, wrong DNS, port 80 blocked) become alerts in the what / does it matter / what to do form.
- **Temporary addresses**, so a service is reachable before the user has a domain:
  - **Preferred: a workspace wildcard domain** chosen at setup, e.g. `*.apps.harbourpine.example` with one wildcard A record. New services get `<service>-<env>.apps.harbourpine.example` with a real wildcard certificate. Clean and private, with no shared rate limits.
  - **Zero-setup fallback:** IP-based free hostnames (sslip.io style, `<service>.<ip-dashed>.sslip.io`) with per-host certificates. Works immediately on a fresh server. Documented as "for testing", because shared public hostnames can hit Let's Encrypt rate limits and look untrustworthy to customers.
  - **Future hosted service:** KSM-operated `*.<product-domain>` subdomains with wildcard TLS, so hosted customers never touch DNS.
  - Preview environments use the same mechanism, optionally password-protected and marked `noindex`.
- **DNS checks:** the control server resolves each domain and raises an alert if it points elsewhere, showing the exact record to fix with copy buttons. With a connected DNS provider it can create or fix records, after approval.

### 5.6 Metrics and logs
- **Metrics:**
  - per server: CPU, memory, disk, network, load, disk I/O;
  - per container: CPU % of limit, memory vs limit, network, disk I/O;
  - per app, from the proxy: requests, status classes, p50/p95/p99 latency.
- **Collection** every 15 s. Kept for 30 days by default, configurable.
- **Storage is the builder's call**, within these constraints:
  - it runs on a 2 vCPU / 4 GB control server alongside everything else;
  - it answers 1 h, 6 h, 24 h, 7 d and 30 d ranges quickly;
  - it supports per-service and cross-service comparison.

  Acceptable options: a lightweight TSDB (e.g. VictoriaMetrics single-node), or PostgreSQL with downsampled rollups. The choice must be recorded in a decision record.
- **Logs:**
  - kept on each server, 14 days by default;
  - the log explorer queries helpers in parallel (fan-out) and merges the results;
  - search supports free text plus `key:value` filters (`level:error service:booking-api`), level/service facets with counts, a histogram, and "lines around this one";
  - optional log drains (S3, HTTP, Loki-compatible) are v1.x.
- **Uptime checks:**
  - v1: probes from the control server (plus, optionally, other servers) for every public address;
  - cron "check-ins" (heartbeat URLs) for scheduled jobs;
  - external multi-region probes belong to the future hosted service.

### 5.7 Builds
- **Build methods:**
  - Railpack (auto-detect, pinned exact version because it is pre-1.0);
  - Dockerfile;
  - static files;
  - prebuilt Docker image;
  - Docker Compose (each compose service becomes a platform service in one environment).
- **Build location:** builds run on a server with the "builds" role when one exists, otherwise on the app server. Images are pushed to a built-in registry on the build server, or an external registry.
- **Pipeline stages, visible in the UI:** Queued, Clone, Build, Release (release command, e.g. migrations), Start & health check, Switch traffic.
  - Failure at any stage leaves the current version running.
  - A data snapshot is taken before the release command when the service has a linked database (configurable, on by default).
- **Git:**
  - GitHub App first, then GitLab/Gitea/Bitbucket (v1.x).
  - Deploy on push, optionally waiting for GitHub checks. Status is reported back to GitHub.
  - Watch paths.
  - A deploy webhook with a rotatable token, plus an official GitHub Action and a CLI for teams that build in their own CI.
- **Pull-request preview environments are v1.x.** Rules: address pattern, what to copy, sleep when idle, delete after close, password protect, max at once. The demo shows the intended UI.

### 5.8 Backups (core differentiator)
- **The unit of backup is the service**, covering three parts:
  - **Database**, via a logical dump suited to the engine. PostgreSQL also gets continuous WAL archiving for point-in-time restore over the last 7 days.
  - **Volumes and files**, via restic snapshots: encrypted, deduplicated, incremental.
  - **Settings**: the service's full config snapshot, including encrypted env vars.
- **The platform itself** (control server database and secrets) is backed up hourly and appears as its own row in the backups hub.
- **Policies:**
  - named schedules plus retention in restic style (hourly/daily/weekly/monthly);
  - attached to services; defaults are applied automatically to every new service;
  - one or more destinations each (e.g. primary B2 plus offsite R2 copy);
  - an automatic snapshot before each deploy;
  - an alert if a run fails or nothing has succeeded in 26 h.
- **Encryption and who holds the key** (my call, resolving a reviewer question):
  - restic needs the key to *write* as well as read, so the key must be available to unattended jobs. It therefore lives **with the workspace's helpers**, on the user's own servers, encrypted to each helper's own key pair. It never lives on the control server.
  - The control server only relays the wrapped (encrypted) copy when a new helper joins, so it can never read it.
  - Every backup, drill and restore job runs **on a helper**. The control server orchestrates the jobs but never touches backup data.
  - The owner gets a **recovery kit** (key plus instructions) at setup, with a logged "show recovery key" action. Rebuilding everything from scratch on new servers needs that kit.
  - Result: on self-hosted, everything stays on the owner's machines. On the future hosted service, the operator *cannot* read customer backups, because the hosted control server never holds the key.
  - The platform's own hourly self-backup is the exception: it is encrypted with the **instance** key, held by the instance admin (5.2, 10). On a hosted service that is the operator's own data.
- **Restore is a state machine**, matching the demo:
  1. **Choose** the point and the parts (database, volumes, settings).
  2. **Prepare.** Default: restore into a password-protected **test copy** at a temporary address.
  3. **Check.** Automatic smoke checks (HTTP 200, row counts, login page).
  4. **Apply.** Swap the copy in, after taking an undo snapshot of the live state.

  "Replace the live service directly" is offered but marked high risk.
- **Restore drills:** each week, rotate through services, restore into hidden copies, run checks, record pass/fail in the hub and in Activity, and raise an alert on failure.
  - **Where drills and test-copy restores run** (my call): on a server with the "builds" role if there is one, otherwise on the service's own server. They have hard CPU and memory caps, run in the maintenance window, and check free disk space first (the restored size plus a 20% margin).
  - If there isn't enough room, the drill is **skipped, not forced**. It raises an *Advisory* ("Drill for orders-db skipped: build-01 needs 6 GB free, has 4 GB. Free space or add a drill server.").
  - Large databases (> 20 GB) are drilled monthly instead of weekly by default.
- **The backups hub** shows: a coverage matrix (service × database / volumes / settings, plus the platform row), runs, policies, storage destinations (usage vs quota, test connection), drills, and the encryption key.
- **Quota awareness:** warn before a destination fills up. The sample data's "B2 quota full" scenario is exactly the failure the owner fears.

### 5.9 Alerts and notifications
- **Severities:**
  - **Outage:** visitors are affected now.
  - **Action needed:** will become a problem.
  - **Advisory:** worth knowing.
- **Typed kinds:** backup failing, disk filling up, slow responses, error spike, deploy failed, DNS not pointing here, certificate expiring, server unreachable, crash loop, update available.
- **Every alert stores four fields:** *what happened*, *does it matter*, *what to do*, and a technical detail line. This is the message style guide in data form.
- **Alert rules** prefer baselines ("p95 > 3× its 7-day baseline for 10 min") over fixed numbers. Disk alerts use forecasts ("full within 30 days").
- **Channels for v1:** email, Telegram and generic signed webhook. Then WhatsApp, Slack, Discord and others (v1.x). Routing is by severity, and every channel has a test button.
- Alerts can be snoozed, are auto-resolved when the condition clears, and are kept in a history.

### 5.10 Assistant and MCP
- **One action layer, three ways in:** the dashboard, the assistant, and MCP/API/CLI.
  - Every action declares an input schema, a required permission and a **risk tier**:
    - **safe:** read, restart a stuck service, retry a backup, renew certificates, prune past-retention backups;
    - **low:** clear build cache or unused images;
    - **medium:** change limits or replicas, deploy, roll back, run a release command;
    - **high:** migrations or write queries, restore over live data, change domains;
    - **never-by-AI:** delete anything, spend money, add servers, change billing.
  - Each action also declares an undo path and an audit record.
- **Autonomy modes**, workspace setting:
  - **Always ask first.**
  - **Fix safe things, ask for the rest.** This is the default and recommended mode.
  - **Fix what it can, report after.** Even here, high-risk actions still ask, and never-by-AI actions are refused.
  - The per-action table is visible in the UI. The owner tentatively accepted this split and wants it re-confirmed during the build (see Open decisions).
- **Approvals queue:**
  - Each proposal shows why, the exact diff or commands, the effect, how to undo it, and a risk badge.
  - Approve, decline, or ask a question.
  - Proposals from MCP clients are labelled with the client and the person behind it.
- **Secrets are never sent to any model.** Values are replaced with `••••` before any assistant or MCP response. The UI says so.
- **Tool receipts:** each assistant answer shows what it looked at ("Looked at 4 things, read only"), expandable.
- **Entry points:**
  - "Explain" on charts, logs and errors;
  - "Investigate with AI" on alerts (starts read-only);
  - "Debug with AI" on failed deployment stages;
  - the dock is aware of the current page.
- **Where the AI code lives (my call): on the control server, in Go. Not in the browser.**
  - Neither the Vercel AI SDK nor TanStack's AI library is used for the assistant. Both are JavaScript, and running the model calls in the dashboard would bypass the action layer, the secret redaction and the approval rules, and would expose provider keys.
  - The dashboard only streams the assistant's answers from our own API (server-sent events), handled with TanStack Query.
  - **SDKs:**
    - Anthropic models use the official Anthropic Go SDK, `github.com/anthropics/anthropic-sdk-go/v2` (v2.6.0 on 2026-11-05). It covers streaming, tool use, the tool runner (per-turn hooks are where approval gates plug in) and refusal fallbacks.
    - Every OpenAI-compatible endpoint (OpenRouter, Ollama, others) uses the official `openai-go` SDK (v3.95.0).
    - Both sit behind our own thin `assistant.Provider` interface, so adding a provider never touches assistant logic.
  - **Claude defaults:**
    - Default model `claude-opus-5-5` with adaptive thinking. Set effort per route: low for "Explain" and chat, high for investigations.
    - Handle the `refusal` stop reason, and enable server-side fallbacks.
    - Workspaces can choose Sonnet or Haiku in Settings to lower cost.
    - Model IDs and API shapes change quickly, so the builder must check the current Claude API docs when implementing.
- **Providers:** bring your own key. Anthropic first, then OpenRouter, any OpenAI-compatible endpoint, and local (Ollama).
  - Model choice is per workspace, defaulting to the current recommended Claude model. Verify model IDs at build time.
  - A monthly spending cap pauses the assistant and notifies.
- **MCP server:**
  - Built with the official Go SDK (1.x) at `/mcp`, over streamable HTTP.
  - Sign-in: OAuth 2.1 browser approval (preferred), or a scoped access key.
  - Access per client: look only / look plus safe actions / everything with risky asking.
  - Tools mirror the action layer.
  - A **recent MCP calls** log records time, client, person, tool, target and result (answered / waiting for approval / refused).

### 5.11 Terminal
- **Service terminal:**
  - a shell inside a chosen replica or worker;
  - choice of shell (sh/bash) and user (root only for owners);
  - streamed over the helper connection;
  - web terminal via xterm.js 6.
- **Server terminal:** root shell on the server through the helper, owners only, with a clear warning banner.
- **Safety:**
  - Every command is recorded in Activity.
  - Commands matching a danger list (`rm -rf`, `DROP DATABASE`, `mkfs`, `dd`, reboot, recursive 777 and similar) are **stopped before running**, with an explanation and a safer alternative.
  - Plain-English input proposes a read-only command plus an explanation, and runs only on click.
- Terminal access can be switched off per server.
- **Copy and paste must feel native** (owner asked specifically): select-to-copy; `Ctrl+Shift+C/V` (Windows/Linux) and `Cmd+C/V` (macOS); plain `Ctrl+C` copies when text is selected and sends interrupt when nothing is selected; right-click menu with Copy / Paste / Select all; bracketed paste so multi-line pastes do not run line by line; a confirmation before pasting more than ~5 lines or anything matching the danger list. Clickable links (`@xterm/addon-web-links`), find-in-terminal (`addon-search`), auto-resize (`addon-fit`), and OSC 52 clipboard support (`@xterm/addon-clipboard`) so tools inside the shell can copy too. A "Copy last output" button for non-technical users. Requires HTTPS for the browser clipboard API (always true here).

### 5.12 Importers
- **How the importer reaches the data** (my call, resolving a reviewer question):
  - The Dokploy API gives settings only.
  - Volume contents and database dumps come from installing our helper on each Dokploy host in **migration mode**. In this mode it runs no proxy and opens no ports; it only reads volumes and runs engine-native dumps, streaming them over its outbound connection.
  - Migration mode is removed when the move finishes. Dokploy's Traefik keeps ports 80 and 443 until the user switches.
  - The importer targets the Dokploy release current at build time, checked against the `dokploy-canary` reference checkout, and records the version it supports.
  - Whether migrations go to fresh servers or reuse the Dokploy servers is an owner decision (section 14).
- **v1: Dokploy.** Its API exposes `project.all`, `application.one`, `compose.one`, the per-engine `*.one` database endpoints, `domain.byApplicationId` and `mounts.*`, confirmed in the reference code. The flow:
  1. **Connect** with a URL and API key. Read-only; nothing in Dokploy is changed.
  2. **Scan**, then show a mapping of each Dokploy item to a platform service, with plain notes. Unused volumes are flagged and left behind by default.
  3. **Copy:** settings and env vars; databases by dump and restore; volumes by streaming; Git apps rebuilt from the same branch.
  4. **Run everything on temporary addresses** and check it.
  5. **Switch** per service, which moves the domain. Dokploy stays untouched until the user removes it.
- **v1.x:** Coolify, CapRover, raw docker-compose files, and a WordPress server over SSH (SpinupWP / ServerAvatar / cPanel style).

### 5.13 Integrations (connectors)
- **One connector framework.** Each integration is a connector that declares typed **capabilities** (e.g. `dns.records`, `cert.dns01`, `mail.send`, `storage.s3`, `notify.send`, `git.source`, `registry.pull`, `cloud.servers`, `secrets.read`). Features ask for a capability, not a vendor, so adding a provider never changes feature code. Credentials are workspace-scoped, encrypted, testable ("Test connection" button), and shown with what they are used by.
- **DNS** (v1: Cloudflare; v1.x: Route 53, Hetzner DNS, DigitalOcean DNS, Porkbun, Namecheap, OVH): create/fix A/AAAA/CNAME records after approval, wildcard certificates via DNS-01, DNS checks, and **email DNS records** (SPF, DKIM, DMARC, return-path) when a mail provider is connected. Never edits records it did not create without an approval showing the before/after.
- **Mail, sending only.** Hosting mailboxes is a non-goal (deliverability and IP reputation are a product of their own, and Hetzner/DigitalOcean block outbound port 25 by default). Instead:
  - **Transactional email for apps:** connect ZeptoMail (Zoho; owner's choice, so it is a v1 connector), Resend, Postmark, Amazon SES, Mailgun, Brevo or any SMTP relay once per workspace; any service can "use workspace mail", which injects `MAIL_*`/`SMTP_*` env vars (framework-aware names for WordPress, Laravel, Node) and, with a DNS connector, adds the provider's DNS records. Shows sending-domain verification status.
  - **Platform email** (alerts, invites, password resets) uses the same connector.
  - WordPress smart template sets up SMTP so WooCommerce order emails do not land in spam.
- **Other connectors:** Git providers (GitHub App first), container registries, S3-compatible storage (backups, log drains), cloud providers (Hetzner first; create servers in the user's account), notification channels (email, Telegram, webhook first), AI providers (BYOK), and v1.x: secret managers (Infisical, HashiCorp Vault), observability export (OpenTelemetry metrics/logs, log drains), Cloudflare Tunnel (servers behind NAT/no public IP), outgoing webhooks for every Activity event.
- Integrations live under Settings → Integrations; each service shows which integrations it uses.
- **Built to be extended** (owner asked for this explicitly). There are five ways in, without touching the core:
  1. **New connectors:** a Go package implementing one or more capability interfaces, registered in one place. Each has a contract test suite that every connector must pass.
  2. **Custom connectors over HTTP** (v1.x): a documented webhook contract, so anyone can add a provider for a capability (e.g. a DNS host we don't support) by running a small HTTP service, with no change to our code.
  3. **Templates as data:** smart templates (WordPress, Laravel, n8n, ...) are versioned YAML files in `templates/`, not code, so new ones can be added by contribution.
  4. **Public API, CLI and MCP:** every action is reachable from outside, so other systems can drive the platform.
  5. **Outgoing webhooks and events:** every Activity event can be sent to other systems (v1.x).

  Rule for the builder: features depend on capabilities and the action layer, never on a specific vendor.

### 5.14 Security model
- **Roles:**
  - **Owner:** everything, including billing and high-risk approvals.
  - **Admin:** everything except billing and deleting the workspace.
  - **Developer:** deploy, settings, terminal and logs in assigned projects.
  - **Viewer:** read only, aimed at clients.
  - Members can be scoped per project.
  - **Who sees what** (binding; added in draft 3). ✓ = allowed, ✗ = not allowed:

    | | Instance admin (not a member) | Owner | Admin | Developer | Viewer |
    |---|---|---|---|---|---|
    | List workspaces, user accounts, platform settings and updates | ✓ (names, owners, counts only) | ✗ | ✗ | ✗ | ✗ |
    | Look inside a client workspace | ✗ (must be invited) | ✓ | ✓ | assigned projects | assigned projects |
    | Status, charts, uptime, backup status | ✗ | ✓ | ✓ | ✓ | ✓ |
    | Logs, deploy logs, env var names | ✗ | ✓ | ✓ | ✓ | ✗ |
    | Reveal secret values (logged) | ✗ | ✓ | ✓ | ✓ | ✗ |
    | Deploy, roll back, change app settings, app terminal | ✗ | ✓ | ✓ | ✓ | ✗ |
    | Add servers, integrations, backup policies | ✗ | ✓ | ✓ | ✗ | ✗ |
    | Invite people, change roles (not owners) | ✗ | ✓ | ✓ | ✗ | ✗ |
    | Make owners, remove servers, server terminal, delete workspace, recovery key, approve high-risk | ✗ | ✓ | ✗ | ✗ | ✗ |
    | Reset a user's 2FA or send a password link | ✓ (logged) | ✗ | ✗ | ✗ | ✗ |

    - The assistant and MCP clients act **as the person who connected them**, never with more rights, and are further limited by the risk rules in 5.10.
    - Rules: a workspace always keeps at least one owner, and an installation at least one instance admin.
- **Sign-in:** 2FA is **optional by default** (the owner's decision): recommended with a banner, never forced. An owner can require it for their workspace (v1.x). Passkeys are supported. SSO (OIDC) is v1.x.
- **First access:** the control-server installer gives the dashboard a free address made from the server IP (e.g. `https://49-12-188-31.sslip.io`) with an automatic Let's Encrypt certificate, so HTTPS works from the very first login with no domain. The owner can switch to their own domain later in Instance, Control server.
- **API tokens and MCP keys:** scoped by ability and project, with expiry, revocable, and last-used shown.
- **Secrets:** env vars marked secret, provider tokens, the AI key and the backup key are encrypted at rest. They are never written to logs, are redacted from build logs and downloads, and revealing one is logged.
- **Confirmations:** high-risk actions require typing the resource name.
- **Servers:** firewall management (default allow 22 from listed IPs, 80 and 443), SSH hardening toggles, brute-force blocking, nightly unattended security updates, and reboots only in a maintenance window.
- **Activity:** the audit log is immutable from the UI and retained for 1 year by default.

---

## 6. Dashboard (the interaction spec is `demo-v2/`)
The prototype is the reference for layout, density and behaviour. The builder must match its **information and flows**, not its throwaway code.

| Area | Must include (see the demo for the exact form) |
|---|---|
| **Shell** | Grouped sidebar. Project context block listing environment services. Topbar breadcrumb switchers (workspace / project / environment). "N deploying" indicator. Alerts bell. Assistant button. Ctrl/Cmd+K palette: search resources, pages and individual settings; `>` for actions. Guidance-hints toggle. Light/dark mode. Mobile drawer. |
| **Home** | Verdict line. Key facts strip. **Needs attention** (top alerts in what/matters/todo form). **Waiting for approval.** **Deploying now.** Traffic and errors chart. Servers table with meters and sparklines. Recent deployments. Backup summary. |
| **Projects & environments** | Project cards. Environment switcher. Services table with bulk Deploy/Restart/Stop. "How these services connect". Shared variables with scope precedence. Preview rules. Project settings. |
| **Service** | Header: status, environment, Open, Terminal, Deploy split menu. Facts strip. Verdict. Tabs: Overview, Deployments (list and detail with pipeline stages, build log, settings snapshot and diff, rollback, Debug with AI), Logs, Metrics (range selector, CPU/memory/latency/status classes/network/disk), Terminal, Backups (coverage tiles, restore points, policy), Settings (one page with scroll-spy table of contents: source and build, domains, env vars with inheritance and credential checks, storage, health check, resources and scaling, workers and scheduled jobs, networking, deploy behaviour, notifications, danger zone). **Staged-changes bar** with review/discard/deploy. |
| **Databases** | List with size and connections. Detail tabs: Overview (connection strings, connections and QPS charts, slow queries, largest tables), Data (table list, query console, read-only by default, "write a query for me"), Backups (point in time for PostgreSQL), Metrics, Logs, Users (password rotation updates linked services), Settings. |
| **Backups hub** | Coverage, Runs, Policies, Storage (with encryption key and recovery kit), Restore drills. Restore wizard. |
| **Servers** | Control-server card. Server table. Detail tabs: Overview charts with forecast, Services, Docker (containers, images, volumes, build cache), Proxy & certificates, Security (firewall, SSH, updates, maintenance window), Maintenance (clean-up rules, disk breakdown), Terminal, Settings. Add-server modal (join command, or create at a provider with the user's API key). |
| **Domains & HTTPS** | All domains with DNS status, certificate, redirect, and a "Fix DNS" helper with copyable records. |
| **Observe** | Metrics explorer (metric × services × range, summary table, "suggest alerts"). Log explorer (query, facets, histogram, saved searches, line detail with surrounding lines and Explain). Uptime (90-day bars). Alerts (open, rules, channels, history). |
| **Assistant** | Approvals queue. Conversations with tool counts. Autonomy modes plus per-action table. MCP clients and recent calls. Chat dock with tool receipts, inline charts, and approval or safe-action cards. |
| **Settings** | Workspace: General, Members & roles, API tokens, Usage & costs. Integrations: Git, Registries, DNS, Cloud providers, Notifications, AI provider, MCP. Platform: Control server, Updates, Security, Retention. You: Profile. |
| **Activity** | Filter by actor (people, assistant, MCP, GitHub, scheduled). Export. |

**UX rules that apply everywhere:**
- **Six collection states**, each designed, never a blank table: loading (skeleton), none yet, no matches, failed (retry), not configured (names the missing setup and links to it), and populated.
- Background refresh never blanks rows.
- Tab and filter state lives in the URL.
- Page widths: a full-width layout for lists and dashboards, and a narrow form layout for settings.
- Every create button carries a keyboard-shortcut hint. Shortcuts are accelerators only, never the only way in.

**Visual language (my call, from the demo):**
- Restrained monochrome (zinc) with one accent (cobalt).
- Geist and Geist Mono.
- Bordered surfaces, no nested cards, 8px radii.
- Colour carries state only.

The final brand can change.

---

**Scope rule** (my call, resolving a reviewer question): this document decides scope; the demo shows *how* things look and behave.
- Anything the document marks v1.x is v1.x even if the demo shows it: PR previews, sleep-when-idle, autoscale, the Usage & costs page, SSO, log drains, extra importers.
- **Database detail pages adapt per engine.** In v1 they get:
  - **PostgreSQL / MySQL / MariaDB:** all tabs.
  - **MongoDB:** Overview, collection browser, Backups, Metrics, Logs, Users, Settings (no SQL console).
  - **Redis:** Overview, key browser (read-only), Metrics, Logs, Settings, with settings-only backup by default (it is a cache) and an opt-in persistence backup.
  - **ClickHouse:** Overview, SQL console, Backups, Metrics, Logs, Settings.
  - Tabs that don't apply are hidden, not shown empty.

## 7. Message style guide
Every error, alert, empty state and confirmation answers, in plain words:
1. **What happened.**
2. **Does it matter**: who is affected, and how badly.
3. **What to do**: one primary action, with alternatives.
4. A **technical detail** line for experts: the raw error, shown smaller.

Rules:
- Use the glossary words. Name the thing ("bakery-shop uploads"), not the mechanism ("volume backup job 9061").
- Never blame the user. Say what will *not* be lost or touched.
- Numbers come with meaning ("81% full, about 21 days left at this rate").
- Do not use em dashes in UI copy (house style used in the prototype).

---

## 8. Repository, conventions and AGENTS.md
**Monorepo layout** (builder may refine names):
```
cmd/brain      control server
cmd/agent      helper
cmd/cli        command-line client
internal/      domain packages: workspaces, projects, services, deploys, builds, proxy,
               backups, metrics, logs, alerts, assistant, mcp, actions, audit, auth, importers
proto/         brain <-> helper protocol
web/           dashboard (React 19, Vite 8, TypeScript, Tailwind 4, TanStack Router)
templates/     smart templates (WordPress, Laravel, n8n, Ghost, databases ...)
docs/          specs, decision records (docs/decisions/NNNN-title.md), user guide, glossary
AGENTS.md      the single guide for humans and AI agents; CLAUDE.md just points to it
```

**AGENTS.md must contain:**
- what the product is and is not;
- the architecture map;
- how to build, test and run locally (including a local multi-server dev setup);
- the glossary and message style guide;
- the hard rules:
  - every change goes through the action layer;
  - risky actions need approval and undo;
  - never put safety behind a paywall;
  - never log secrets, never send them to a model;
  - user-facing copy follows section 7.

**Comments and file headers:**
- Every file starts with a short header comment saying what it is for.
- Every exported Go identifier and TypeScript export has a doc comment, enforced by linters (golangci-lint, Biome or ESLint).
- Comments explain *why*, not *what*.

**Commits** use Conventional Commits.

**Decisions** that deviate from this document get a decision record.

**Testing expectations** (builder sets the detail):
- unit tests for the action layer and risk rules;
- integration tests that drive a real Docker daemon;
- an end-to-end test that joins a helper, deploys a service, backs it up, restores it into a test copy, and rolls back.

---

## 9. Stack (verified 2026-11-05; re-verify before pinning)
| Part | Choice | Version seen |
|---|---|---|
| Control server, helper, CLI | Go | 1.27.3 |
| Runtime | Docker Engine | 29.9.3 |
| Proxy and TLS | Caddy | 2.11.9 (released the day of checking; pin the previous patch for production) |
| Source builds | Railpack (pin exact version, pre-1.0) | 0.43.0 |
| Backups | restic | 0.19.1 |
| Platform database | PostgreSQL | 18.6 |
| MCP | Official MCP Go SDK | 1.8.0 |
| AI providers (server side) | Anthropic Go SDK (`anthropic-sdk-go/v2`), OpenAI Go SDK for compatible endpoints | 2.6.0 / 3.95.0 |
| Dashboard | React / Vite / Tailwind / TypeScript / TanStack Router | 19.3.1 / 8.3.6 / 4.3.4 / 7.0.2 / 1.170.46 |
| Dashboard data, tables, long lists, forms | TanStack Query / Table / Virtual / Form | 5.106.1 / 9.3.1 / 3.14.26 / 1.33.5 |
| Web terminal | xterm.js (+ addons: fit, web-links, search, clipboard 0.2.0) | 6.0.0 |

TanStack roles (my call): **Router** for typed URL state (tabs, filters, ranges live in the URL); **Query** for all server data, caching and live refresh without blanking rows; **Table** for every dense table (sorting, column toggles, bulk select); **Virtual** for the log explorer, terminal-adjacent lists and large tables; **Form** for settings forms and the staged-changes diff. Charts are not TanStack: pick a small, theme-able chart library (or hand-rolled SVG as in the demo) in a decision record.

**Stack decision:** I recommended the stack and the owner accepted it ("am fine with it"). Go was chosen over Rust because Docker, Caddy and restic are Go-native: Caddy can be embedded, and it is faster to build and maintain. PostgreSQL was chosen over SQLite because of multi-tenancy and the future hosted service.

TypeScript 7 is the new Go-native compiler. Confirm the dashboard toolchain supports it, or use 6.x.

---

## 10. Multi-tenancy and the future hosted service
- **Workspaces are enforced in the data model and the action layer from the first commit.** Every row is owned by a workspace, and every query is scoped to it.
- **Tenancy hierarchy** (my call, resolving a reviewer question):
  - **Instance:** one installation.
    - It has **instance admins**: the person who installed it, and anyone they promote.
    - Instance admins own *Settings → Platform*: the control server, updates, instance backup and its key, and retention limits.
    - They can create workspaces, but they **cannot see inside a workspace unless they are also a member of it**.
  - **Workspace:**
    - Owns its servers (a server belongs to exactly one workspace), projects, backups, integrations, tokens and members.
    - Workspace roles are Owner, Admin, Developer and Viewer, as in 5.14.
  - **People:** one person can belong to many workspaces, with a different role in each. The workspace switcher lists them.
  - **Agencies in v1:** an agency is simply a person or team who is a member of each client's workspace.
    - In v1.x an optional **organization** groups workspaces for agency billing, white-label and a cross-client overview.
    - The schema reserves a nullable `organization_id` on workspaces now, so this needs no rewrite.
  - **Hosted service later:** the operator is the instance admin; customers are workspace owners. Section 5.8 explains why the operator cannot read customer backups.
- **The money model** (confirmed by the owner on 2026-11-06; decision 0008):
  - Stackstead first runs the owner's own systems; then it is sold as a **hosted control panel**, priced per connected server, where customers bring their own servers and install helpers; managed hosting may follow for one niche only if the panel shows demand;
  - **no free self-hosted edition for now**, and the source stays private under a proprietary licence (if a free edition comes later, the preferred licence is FSL);
  - add-ons: managed backup storage, external multi-region uptime probes, AI allowance, team and agency features (client workspaces, white-label);
  - **monitoring, backups, alerts and restore are never paywalled.**
- **Server provisioning:** v1 uses the user's own provider API key (Hetzner first, then DigitalOcean and Vultr), creating servers in **their** account. Reselling servers from a KSM account is later and needs fraud and payment controls, plus a check of each provider's reseller terms.
- Billing, signup and the operator console are out of scope for v1, but nothing in v1 may assume a single tenant or a single operator.

---

## 11. Phased delivery
**Owner's priority: get off Dokploy first.** The owner builds this himself with AI coding agents, so:
- every phase is cut into small tasks;
- each task has automated checks: unit tests, plus integration tests against a real Docker daemon;
- each phase ends with a demo on real servers before the next starts;
- AGENTS.md (section 8) is written in phase 1, so agents follow the rules from the first task.

**Milestone A: "Move off Dokploy"**, onto **fresh servers** (owner's decision), running side by side with Dokploy until each service is switched:
1. **Foundation.** Control server with PostgreSQL, instance/workspace/people model, auth and 2FA, the action layer, Activity. Helper join over the outbound mutually authenticated connection. Heartbeat and server metrics. AGENTS.md, repo layout, CI.
2. **Run services.** Deploy from image and Compose, Caddy routes with HTTPS (HTTP-01), workspace wildcard and sslip temporary addresses, env vars and secrets, volumes, health checks, zero-downtime switch, rollback, staged changes and snapshots.
3. **Build from Git.** GitHub App, Railpack/Dockerfile builds on a build server, registry, pipeline view, deploy on push, release command, pre-release snapshot.
4. **Backups (essential cut).** Policies, S3 destinations, restic plus database dumps, the key held by helpers plus a recovery kit, runs, restore into a test copy and swap, platform self-backup, failure alerts by email and Telegram.
5. **Basic observe.** Service and server charts with time ranges, service log viewer, uptime checks from the control server, alerts in the what/matters/todo form, the core rules (down, disk, backup failed, deploy failed).
6. **Dokploy importer.** Helper "migration mode" on Dokploy hosts, scan and map, copy, temporary addresses, per-service switch. **The owner moves his own services and keeps a fix list.**

The dashboard in Milestone A covers the screens these phases need, in the demo's style: shell, Home, projects, services, servers, backups hub, alerts.

**Milestone B: "Full v1"**
7. **Assistant and MCP.** Provider abstraction, tool receipts, autonomy modes, approvals queue, redaction, MCP server with OAuth and keys, call log.
8. **Observe complete.** Metrics explorer, log fan-out explorer with facets and histogram, baseline alert rules, channel routing, restore drills.
9. **Terminal and databases.** Service and server terminals with the safety layer and native copy/paste; database console, users, slow queries, PostgreSQL point-in-time restore.
10. **Integrations and polish.** Connector framework, Cloudflare DNS (DNS-01 wildcard certificates, record fixes, email records), mail-sending connectors. Dashboard completeness against `demo-v2/`: palette, hints, verdicts, every collection state.

---

## 12. Decisions so far

**Owner's decisions:**
- Build a new, modern engine, not a fork of a 5-year-old one, assembled from proven parts.
- The stack in section 9 (owner: "am fine with it").
- It is a product for anyone, never shaped around the owner's own sites. The owner is the first user, and it may become a hosted service.
- "Granny-easy" means clarity and guidance, not fewer features. A dense, full admin control centre.
- The control server can run separately on a small server, or all-in-one. More servers can be added at any time.
- A built-in MCP server.
- A built-in terminal.
- Import from Dokploy (and others).
- Autonomy line, tentatively: safe things automatic, risky things ask. Re-confirm (see section 14).
- Demo v2 replaces demo v1 as the reference; v1 is kept untouched.
- Migrate from Dokploy onto **fresh servers**, side by side, switching service by service.
- Build order: **get off Dokploy first** (Milestone A), then the assistant, MCP and the rest (Milestone B).
- Built by the owner **with AI coding agents**.

**My calls** (the owner did not object; flag if wrong):
- "Service" as the umbrella word, with "app" and "database" kinds.
- Not cloning GitHub Actions: build on push, release commands, and a GitHub Action/CLI for external CI.
- Provider API key model before server reselling.
- Uptime probes from the control server in v1; external probes are a hosted-service feature.
- PR previews, autoscale, sleep-when-idle, SSO, log drains and extra importers are v1.x, not v1.
- The visual language in section 6.
- The `AGENTS.md`, comment and file-header conventions in section 8.
- Owner-held backup encryption key with a recovery kit.

**Left to the builder:**
- The metrics storage engine (within the constraints in 5.6).
- The brain-to-helper transport (gRPC/Connect or WebSocket).
- Caddy embedded in the helper vs a separate process.
- The built-in registry implementation.
- Internal package boundaries.
- The test framework details.
- Exact default numbers not stated here: timeouts, intervals and the like. Record each in config with a one-line rationale.

---

## 13. Reference code and licences
Study freely. Copy code only from permissive licences, with attribution:
- **Copy with attribution:** Coolify (Apache-2.0), Temps (Apache-2.0/MIT), Peon (MIT), HivePaaS (Apache-2.0), Openship (Apache-2.0), devpush (MIT), Reguant (MIT).
- **Ideas only, never paste code:** seelf and Kubero (GPL), Shokku and RootPanel (AGPL).
- **Ideas only, never copy:** Dokploy has proprietary parts (`LICENSE_PROPRIETARY.md`). ZaneOps and CapRover use custom licences.

The final licence of this product is undecided (section 14). Until then, assume it may be closed or source-available and keep copied code permissive-only.

---

## 14. Open decisions (owner)
1. **Product name.** "Stackstead" is a placeholder.
2. **Licence:** open source, source-available with a no-reselling clause, or closed. This decides whether others can host the code as a competing service.
3. **Repository:** a new GitHub repo, private or public. This document and the demos will move there.
4. **Autonomy line:** confirm the per-action risk table in 5.10.
5. **Money model:** confirm section 10, or change it.

**Reviewer-resolved calls added in draft 2** (owner to check): backup key held by helpers, not the control server (5.8); one server per environment in v1 (5.4); instance → workspace → people hierarchy with instance admins (10); importer helper "migration mode" (5.12); scope rule and per-engine database tabs (6); supported OS list (2); drill placement and skip rules (5.8).
