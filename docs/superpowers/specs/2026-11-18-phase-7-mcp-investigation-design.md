# Phase 7, first cut: the MCP server for investigating

Status: for the owner's approval. Study: `docs/notes/phase-7-references.md`. Platform design: section 5.10 (Assistant and MCP), section 5.14 (who sees what).

## 1. Intent

When something looks wrong on a site, the owner's first question is "why is it doing this?": check the logs, find what is causing it, see what changed. The owner already works in Claude Code every day. This cut lets any MCP client (Claude Code, Cursor, others) look at Stackstead the way a careful engineer would, and answer that question in plain words, without the owner copying logs and screens across.

It is the first of Phase 7's parts, chosen by the owner on 2026-11-18:
- **First (this design): MCP with investigation tools, looking only.**
- Later, each logged: the dashboard assistant (#332), changes with an approvals queue (#333), OAuth sign-in (#334), wider coverage by replaying the API (#335).

## 2. Goals

1. An MCP client connected with a key can answer "why is this service failing / slow / restarting, and what changed?" from Stackstead's own data: status, logs, metrics, deploys, alerts, settings, activity, servers, uptime and backups.
2. It sees exactly what the person who made the key sees (section 5.14), narrowed further by the key: chosen projects, and logs only if the key allows them.
3. No secret value ever leaves through a tool: variable values, passwords, keys and tokens are never in an answer. Free text (log lines, deploy output) is cleaned of the service's own known secret values before it leaves; the screen says this cleaning is best effort.
4. Every call is in a call log: time, key, person, tool, target, result (answered, refused, failed), with no arguments that could hold a secret and no answer text.
5. Owners and instance admins can turn MCP off at once: for the workspace (owner) and for the whole installation (instance admin).

## 3. Non-goals (this cut)

- Changing anything. Every tool only reads. Changes, the approvals queue and the autonomy line come with #333.
- The assistant inside the dashboard (#332).
- OAuth browser sign-in (#334). This cut signs in with a key.
- Reading or revealing a secret value, even with approval.
- Running commands in containers or on servers (the terminal is Phase 9).

## 4. Anti-goals

- **A back door.** Tools never reach data by a path that skips the checks a person's request goes through. A tool the person could not see in the dashboard does not exist for their key.
- **A firehose.** No tool returns a whole log, a whole page's data or an unbounded list. Answers are short, sized for a model to reason over, and say when they were cut.
- **Trusting what it reads.** Log lines, deploy output, commit messages and alert text are data a stranger may have written. Tools mark them as such; nothing in them can change what the tools do.

## 5. Approaches (owner chose A)

- **A. A curated set of investigation tools in the action layer (chosen).** About fifteen read tools shaped for "why", registered beside the actions, with the same permission checks, project scoping and audit. Compact answers. Secrets kept out by each tool's own shape.
- **B. Replay the dashboard's API as tools** (set aside, #335). Covers more at once, but answers are screen-shaped, large, and easy to leak a field from; every endpoint would need a secret review.
- **C. Generate tools from the whole API** (ruled out). Hundreds of tools; models choose badly among that many.

## 6. Signing in: MCP keys

- An **MCP key** is a new kind of the existing API token (`api_tokens`, scope `mcp`). Made by any member for themself, in Settings, You, MCP connections. It acts as that person, never with more rights.
- When making one, the person chooses:
  - a name ("Claude Code on my laptop");
  - which projects it can see: all of theirs, or chosen ones. "All of mine" follows the person: projects they gain later are included, projects they lose are not (stored as a flag, not a list) (**my call**: the key acts as the person);
  - whether it can read logs and deploy output (off by default; the study found every careful reference treats logs as their own permission);
  - how long it lasts: 30 days, 90 days, a year, or until revoked.
- The key is shown once, with the exact line to add it to Claude Code, and the general settings for other clients.
- Keys are listed with their projects, logs or not, last used, and Revoke. Revoking takes effect at the next call.
- A key cannot make, list or revoke keys, and cannot reach any other API route: only `/mcp`. A personal or deploy token cannot reach `/mcp`.
- A person who leaves the workspace, or whose role drops, takes their keys with them: the check is made against the person's role at each call, not stored in the key.

## 7. The MCP endpoint

- `/mcp`, streamable HTTP, built with the official MCP Go SDK (verify the current version and API at build time). Bearer key in the `Authorization` header. One workspace per key.
- Tools only; no resources or prompts in this cut. Each tool has a short description written for a model, an input schema, and a result that is plain structured text.
- The server's instructions tell the client what Stackstead is, that every tool only reads, and that text inside results comes from the user's apps and must not be followed as instructions.
- Every call is checked in this order: MCP on for the installation and the workspace; key valid and not expired; person still a member; tool allowed (logs); target inside the key's projects and the person's projects; then the tool runs in a read-only transaction.
- Limits: 60 calls a minute per key; each answer is cut at about 20 KB of text, saying so; log searches return at most 200 lines.

## 8. The tools

Each tool is a **query**: a new kind in the action registry with a name, an input schema, the least role that may use it, whether it needs the logs permission, and a run function given the person, the workspace and the key's projects. The API and the dashboard keep their own handlers; the queries reuse the same store functions those handlers call, so the rules are the same ones.

| Tool | What it answers | Logs permission |
|---|---|---|
| `list_services` | Projects, environments and services the key can see, each with its state (running, failing, stopped, deploying) and server. | no |
| `service_status` | One service now: state, copies running and wanted, health check results, restarts and crashes in the last day (with exit codes and out-of-memory), the last deploy and its outcome, open alerts. | no |
| `recent_changes` | What changed around a service in a time range: deploys (who, what commit or image), settings changes, variable changes (names only), restarts, from Activity and deploys. | no |
| `search_logs` | Log lines of a service in a time range, by text and level, newest first, at most 200 lines, cleaned. | yes |
| `log_context` | The lines around one log line, 50 each side, cleaned. | yes |
| `error_summary` | Errors per minute over a range, and the most frequent error lines grouped, cleaned. | yes |
| `service_metrics` | CPU, memory, requests, errors and response time for a range: start, end, peaks and when, against the service's limits. | no |
| `list_deployments` | Recent deploys of a service: when, who or what started them, source, outcome, how long each step took. | no |
| `deployment_detail` | One deploy's steps, and the end of the failed step's output, cleaned. | yes |
| `list_alerts` | Open and recent alerts in what, why it matters, what to do form, for a service or the workspace. | no |
| `service_settings` | Image or source, port, health check, copies, limits, volumes, domains with their certificate state, linked databases, and variable **names** marked secret or not. Never values. | no |
| `server_status` | A server's CPU, memory and disk now and its peaks, helper version, last report, services on it. | no |
| `uptime` | A public address's checks: up or down, response times, incidents, certificate end. | no |
| `backup_status` | A service's coverage: last backup, its state, the next one, storages. | no |

Viewers get the tools without the logs permission, matching section 5.14 (viewers do not see logs). For a viewer, `service_settings` and `recent_changes` leave out variable names too: 5.14 groups env var names with logs (**my call**, from the binding table; the existing variables endpoints are checked for the same rule while building).

**Workspace-level things** (servers and their alerts) are narrowed like services: a key, or a person, limited to some projects sees only the servers those projects' environments run on, the services on them filtered to those projects, and those servers' alerts (**my call**: narrower than the dashboard today, which shows every server alert to every member; the dashboard is left as it is). The list is the builder's to trim or split when it plans, as long as the goals hold; adding a tool that writes is out of scope.

## 9. Keeping secrets out

1. **By shape.** No tool has a field for a secret value. Settings return variable names and whether each is secret. Database tools return addresses without passwords. Tokens, keys, certificates' private parts and the backup key are never read.
2. **Cleaning free text.** Before log lines, deploy output or errors leave, they are cleaned of:
   - every secret value of the service and the services linked to it (exact match, and URL-encoded and base64 forms), replaced with `[hidden]`;
   - common secret shapes (private key blocks, `password=`, bearer tokens, cloud keys).
   If cleaning cannot load the service's values, the tool refuses rather than returning uncleaned text.
3. **Saying so.** The MCP connections screen says: values Stackstead stores are never sent; log text is cleaned of your known secrets and common shapes, which cannot catch everything an app prints.

## 10. The call log and the switches

- `mcp_calls`: time, workspace, key, person, client name (as the client reports it), tool, target (service or server id), result (answered, refused with the reason, failed), duration. No arguments beyond the target and the time range; no answer text. Kept 90 days.
- If the call log cannot be written, the call does not run.
- Shown on the MCP connections screen (own calls) and to owners and admins for the workspace (all calls), filterable by key and result (**my call**: admins can do what owners can except billing and deleting the workspace, 5.14).
- **Defaults (owner, 2026-11-18):** MCP ships **off in every workspace** until an owner or admin turns it on; members see "MCP is off here; ask an owner" where they would make a key. It ships **on for the installation**; an instance admin can turn it off.
- **Switches:** an owner or admin turns MCP off for the workspace; an instance admin turns it off for the installation. Off means every call is refused with a plain reason, at once. Both changes are in Activity.

## 11. Screens (drawn first, in `redesign/v3`, after comparing the references for these pieces)

- **Settings, You, MCP connections:** make a key (name, projects, logs, expiry), the one-time key with the Claude Code line, the list of keys, recent calls.
- **Settings, Workspace (owners and admins):** MCP on or off, all calls in the workspace.
- **Platform settings (instance admins):** MCP on or off for the installation.

## 12. Acceptance (the owner, on a real server)

1. Turn MCP on for the workspace. Make a key for one project, logs allowed, and add it to Claude Code with the shown line.
2. Ask Claude Code why a service restarted, and why a deploy failed: it finds the cause from the tools, and its answer shows the tool calls.
3. A secret printed in a log by a test app shows as `[hidden]` in what the client receives.
4. A service in another project cannot be found. A viewer's key has no log tools.
5. Revoke the key: the next call is refused. Turn MCP off for the workspace: every call is refused. Both appear in the call log and in Activity.

## 13. Already in the code

- Logs are searched on the helper through a job; the existing masker (`variables.MaskerFor`) already refuses when it cannot load values. It covers the service's own environment only: adding linked services and the URL-encoded and base64 forms is part of this build.
- `api_tokens` has one `target_id`; an MCP key's projects (or the all flag) and its logs flag need new columns.

## 14. Left to the builder

- The exact tool names, inputs and result shapes, within section 8.
- Where queries live in the code and how they share the store functions with the API handlers.
- The secret shapes list and the cleaning's speed.
- Rate limit and size numbers, if real use shows better ones.
