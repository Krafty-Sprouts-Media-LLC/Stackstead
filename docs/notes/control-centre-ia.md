# Stackstead control centre: information architecture (draft, 2026-11-05)

This draft draws on the four reference dashboards (Dokploy, Coolify, ZaneOps, Temps) and on their weak spots. Working name: Stackstead.

## Principles
1. **Full depth, explained.** Every setting a developer expects is there. Every page opens with a plain-language *verdict*, and metrics, settings and errors carry a short "what this means" note (Temps' record pattern: title, verdict, facts, main content, side panel).
2. **One home per concept.** Backups live in one hub; Dokploy has 5 places and Coolify 6. Env vars have one editor with clear scope inheritance. Dokploy's "Deployments" means two different things; ours means one.
3. **Grouped by job, not by database table.** Workspace nav: Overview / Ship / Data / Infrastructure / Observe / Assistant. Settings are grouped, unlike Dokploy's 21 flat items.
4. **Staged changes** (from ZaneOps). Setting edits queue up as a diff, so you can review, apply or discard them together. Every deployment keeps a snapshot of its config plus the diff, which makes rollback exact.
5. **Nothing paywalled that keeps you safe.** Monitoring, logs, backups and alerts are core. In Dokploy, full monitoring is effectively cloud-only.
6. **Dense but calm.** Tables, tabs and side panels. Monochrome with one accent; colour only means state (5 tones, always a dot plus a word).
7. **One action layer.** Dashboard, assistant, MCP and CLI call the same actions, with the same permissions and the same approval rules.

## Global shell
- **Sidebar.** The context swaps between workspace, project and server views, with a Back control (Temps). It collapses to icons.
- **Topbar.** Breadcrumb switchers (workspace / project / environment), a deployments-in-progress indicator, a ⌘K palette trigger, Assistant, notifications and user menu.
- **⌘K palette.** Search resources, settings and pages; `>` for actions; Tab opens actions for the highlighted resource (ZaneOps + Temps).
- **Assistant dock** on the right. "Explain" buttons on charts, logs and errors open it with context.

## Workspace navigation
- **Overview:** Home (verdict, attention queue, fleet health, recent deploys), Activity (audit log).
- **Ship:** Projects, Deployments (all + queue), Templates (one-click catalogue).
- **Data:** Databases, Backups (hub).
- **Infrastructure:** Servers, Domains & certificates.
- **Observe:** Metrics, Logs (explorer), Uptime & status pages, Alerts (rules, incidents, channels).
- **Assistant:** Approvals (actions waiting for OK), Conversations, Playbooks (what it may do on its own).
- **Footer:** Settings, Docs, user.

## App (service) page
- **Header:** icon, name, status, verdict sentence, facts (address, server, last deploy + commit, backup state, size).
- **Actions:** split button Deploy ▾ (Redeploy, Rebuild without cache, Restart, Stop), Open, Terminal, ⋯ (Clone, Move, Transfer server).
- **Pending-changes bar** when edits are staged.
- **Tabs:** Overview · Deployments · Logs · Metrics · Terminal · Backups · Settings.
- **Settings** is one long page with a scroll-spy table of contents:
  - Source & build
  - Domains & routing
  - Environment variables
  - Storage
  - Health check
  - Resources & scaling
  - Scheduled jobs
  - Workers
  - Networking
  - Preview environments
  - Notifications
  - Danger zone

## Server page
- **Tabs:**
  - Overview (charts: CPU, memory, disk, network, load; ranges 1h, 6h, 24h, 7d, 30d)
  - Apps
  - Docker (containers, images, volumes, networks, disk usage)
  - Proxy (Caddy, certificates, routes)
  - Security (firewall, SSH, brute-force protection, OS updates, maintenance window)
  - Maintenance (clean-up schedule)
  - Terminal
  - Settings

## Database page
- **Tabs:** Overview (connection info, size, connections, slow queries), Data (browse + query), Backups, Metrics, Logs, Users, Settings.

## Backups hub (single home)
- **Tabs:**
  - Overview: coverage matrix of every app × database / files / settings, plus the control server.
  - Policies: schedule + retention templates.
  - Destinations: S3-compatible storage.
  - Runs: history with size, duration and status.
  - Restore drills: weekly automatic test restores.
  - Restore wizard: a test copy first, then swap it in.

## Settings (grouped)
- **Workspace:** General, Members & roles, API tokens, Usage & billing.
- **Integrations:** Git providers, Registries, DNS providers, Notification channels, AI provider, MCP server.
- **Platform:** Control server, Updates, Security & SSO, Audit retention.
- **Profile.**
