# Phase 7 (Assistant and MCP): what the references do

Read on 2026-11-18, for spec section 5.10. Code paths are under `.references/`. Facts about outside products come from their public docs on that date; anything marked "unconfirmed" could not be checked. Nothing was signed into.

## At a glance

"Approval" means a person says yes before a change runs. "Secrets" means how values are kept from the model.

| Product | Assistant in the panel | MCP server | Sign-in for MCP | Access levels | Approval | Secrets | Call log |
|---|---|---|---|---|---|---|---|
| ServerOS | Yes, dock ("Ask AI") plus a server agent ("Fixes") | Yes | OAuth with DCR, or API key | read / write / commands (commands needs 2FA) | Card per change; "approve all in this chat" for undoable ones | Redacted on the server before logs leave it; tool arguments hidden in the log | Yes, per call, with arguments redacted |
| Temps | Yes, dock, with external agent harnesses | Yes, off by default | API key only | `?groups=` and `?write=1` | Inline approval, stored encrypted; deletes never auto-approved | Secret handles (`secret_ref`), strong regex and entropy redaction | Audit per event |
| Openship | Yes, a page, runs Claude Code or Codex CLIs | Yes | OAuth 2.1, DCR, RFC 8707 and 9728, or PAT | Per-client grants with templates | None per call, scope only | Values never returned | Reads and failures, never arguments |
| HivePaaS | Designed, not built | Yes, official Go SDK | API key only | Five prebuilt servers by key | Plan, then apply, with a sealed single-use token | Values never returned, golden test | Yes; the call does not run if the log write fails |
| Coolify | No | Yes, about 80 tools | Sanctum tokens | Token abilities, tools hidden when not allowed | `confirm=true` on destructive tools | Key denylist plus a text redactor that fails closed | `mcp.tool.called` including refusals |
| Peon | Yes, chat | Yes | PAT | None (the abilities column is unused) | Approval card for every non-read tool in chat | Redacts what is stored, not what the model sees | Chat tool calls only |
| devpush | No | Yes | OAuth 2.1, DCR, or API key | read / deploy / manage, logs separate, per project | Typed confirmation argument | Values never returned | `api_audit` |
| Stormkit | No | Yes | API key | Key scope, read-only keys | Annotations only | Write-only secrets with placeholders | Not found |
| Windmill | Yes, chat in the editor | Yes | OAuth 2.1, DCR | Scopes per item, read-only modifier | Ask / auto-accept / "yolo" | Secret arguments redacted | Jobs tagged with the MCP client |
| Dokploy | One-shot "Analyze logs with AI" | No | n/a | RBAC on `ai` | None (no tools) | None: raw logs go to the model | Settings only |
| Vercel | Agent: dashboard chat, investigations | Yes | OAuth only, reviewed clients or CIMD | Same as the user's account | Scoped plan per task, approved once, expires | Prompt only ("must not repeat") | Activity log |
| Railway | Agent: chat panel, Slack, CLI | Yes | CLI login or OAuth with project picker | Chosen at consent | Destructive tools annotated; local mode needs `confirm` | Unconfirmed | Unconfirmed |
| Render | No | Yes | OAuth or API key, whole account | None | None; destructive tools left out on purpose | "Tries" to keep them out | Unconfirmed |
| Fly.io | No | Experimental (`flyctl mcp`) | Fly token | Unconfirmed | Unconfirmed | Unconfirmed | Unconfirmed |
| Cloudflare | No | Yes, "Code Mode" | OAuth with permission picker, or API token | What was granted | None | n/a | Unconfirmed |
| Supabase | No | Yes | OAuth with DCR, or PAT | `read_only`, `project_ref`, `features` | MCP elicitation for cost and destructive SQL | Secrets entered in the dashboard, not the chat | Unconfirmed |
| Sentry Seer | Yes, on the issue page | Yes | OAuth, or CLI login | Org or project in the URL | PR creation can be switched off | Unconfirmed | Unconfirmed |
| Datadog Bits AI | Yes, investigates alerts | Yes | OAuth (API keys per a third party) | RBAC per call, toolsets, write tools can be switched off org-wide | "Ask" or "Deny" per action and place | Server sees tool arguments, never prompts | Every call in Audit Trail |
| GitHub MCP / Azure SRE Agent | Azure SRE Agent | Yes | OAuth or PAT | Toolsets, `--read-only`, lockdown mode | Azure: ReadOnly / Review / Autonomous; deletes blocked | Unconfirmed | Unconfirmed for Azure |

## The panels in `.references/`

### ServerOS (closest to Stackstead's plan)

- **Offers:** an "Ask AI" dock (`panel-main/resources/js/components/workspace/AssistantPanel.vue`) with "Follow along" (it opens the page it is talking about), New chat, Expand and Stop. A separate server agent writes a diagnosis with at most four steps, from a fixed list (restart, start, stop, reload, repair, command inside a managed container), shown on a Fixes page to approve (`app/Support/Fixes/FixActions.php`, `FixDiagnoser.php`). Its prompt says "You never run anything yourself" and "propose nothing rather than guess".
- **One tool layer:** the assistant calls the same MCP tools in process (`app/Support/Assistant/AssistantAgent.php` calls `McpServer::execute`). A core set of ten read tools is loaded first; the model loads others when needed, up to 24, to keep the prompt small.
- **Access:** three scopes, `workspace:read`, `workspace:write`, `workspace:commands` (`app/Mcp/Scopes.php`). Read is always included; commands need write and two-factor sign-in. The role is checked as well, and `tools/list` only shows what the connection can use (`app/Mcp/ToolRegistry.php`). Refusals are worded for the model: "This connection is read-only. To let it make changes, reconnect and allow Make changes".
- **Approval:** every write asks in the chat, with Approve, "Approve all in this chat" (only for changes that can be undone) and Decline. A list of tools always asks even after that (installs, ports, reboots, deploys, domains, invites). Declining tells the model not to retry; later queued steps are skipped. Over MCP, the instructions tell the client to ask first and destructive tools need a `confirm` argument.
- **Secrets:** the helper redacts logs before they leave the server (`daemon-main/crates/daemon-core/src/redact.rs`: key=value, Authorization headers, user:pass in URLs, GitHub and Stripe keys, AWS keys, PEM blocks). The call log hides secret-looking arguments (`McpServer::redact`).
- **Log and limits:** each call records workspace, person, token, tool, redacted arguments, ok, error, duration. Assistant messages are limited per hour (30, or 150 with your own key), 12 turns and 20 tool calls per message. MCP calls are counted per month.
- **Connect page** ("AI and MCP"): an "Experimental" badge, a "Before you connect an AI app" list to accept, the server URL with client snippets, OAuth or API key, "Keys and connected apps" with last used and Revoke, "Recent activity". The consent screen names the app, where access goes ("an app on this computer" for loopback), the workspace, what it may do, and asks for the 2FA code when commands are asked for.
- **Bad:** the free tier uses a hosted model (Groq) unless you bring a key, so logs leave for a third party by default. Free-text redaction is pattern-based only.

### Temps (the strictest tool policy)

- **Offers:** a dock and debug chat, an autofixer, and a separate MCP server that is off by default.
- **Tool policy:** a test makes every API operation sit in exactly one place, an allowlist or an exclusion with a written reason; a new endpoint that is not classified fails CI (`temps-cli/src/commands/serve/console/ai_tool_policy.rs`). Many GET endpoints return decrypted secrets, so reads are opt-in too.
- **Human-only gate:** a marker that only the in-process caller can set means the AI can never confirm a pending action, change the permission mode, or read or write secrets (`temps-core/src/ai_tool_call.rs`, `require_human_caller`). A test fails if the guard is removed.
- **Approval:** the model prepares a write, which is stored encrypted with a redacted copy for review, and waits for a person; it then runs as the approver. Steps of a plan are confirmed in order. "Auto" never approves deletes or writes that use a stored secret, because the model chooses the other fields and could point your key at its own host.
- **Secrets:** the model asks for a secret, the person types it into a card, and the model only sees `secret_ref:v1:<id>`, bound to one person, chat, operation and field, with a time limit. Redaction covers keys, known token shapes, database URLs and high-entropy strings.
- **Providers:** Anthropic, OpenAI-compatible and local (Ollama, vLLM, llama.cpp, LM Studio). Provider URLs are checked against SSRF. Spend shows "at least $X" when some prices are unknown.
- **Bad:** its MCP confirm token is relayed by the model and confirmed by another MCP call, so the agent can approve itself. API key only, scope chosen in the query string.

### Openship

- **MCP:** OAuth 2.1 with PKCE, DCR, the `resource` parameter forced to this instance, path-aware protected-resource metadata, and a stored receipt per token so a disconnect works at once (`apps/api/src/auth/mcp-token.handler.ts`, `lib/mcp-resource.ts`). Tools are generated from routes that opt in; token and auth routes are never exposed, so an agent cannot mint itself a wider token. Calls re-enter the full API with the caller's token.
- **Access:** grants per client with templates (agent, read only, full, custom); re-scoping applies on the next call without reconnecting; widening needs an explicit confirm (`components/permissions/mcp-access-templates.ts`, `McpAccessEditor.tsx`).
- **Log:** tool, route template, status, client, token, IP. Arguments are never stored.
- **Assistant:** a page that runs Claude Code or Codex in a clean environment whose only tool is Openship's own MCP connection. "Investigate" and "Fix" buttons on deployments, issues and health carry only ids.
- **Bad:** no per-call approval and no spend cap.

### HivePaaS (Go, official MCP Go SDK)

- **One tool layer, two doors:** a tool replays the dashboard's own HTTP request in process, carrying the verified caller, so permissions, validation, audit and masking are the same as the UI. An earlier version called the use cases directly and skipped checks that lived in the handlers; the spec records why it was dropped (`docs/superpowers/specs/2026-09-26-mcp-server-design.md`).
- **Plan, then apply:** `plan_*` tools change nothing and return a diff and a token, sealed with AES-GCM for 10 minutes, single use, bound to person and key; apply checks nothing changed since (`repository/cacherepository/mcp_plan_repo.go`). No delete tools at all.
- **Secrets:** names only, no reveal tool, a golden test that no output holds a stored value. Answers capped at 64 KB.
- **Log:** every call, allowed or denied; if the log write fails the call does not run. The settings page shows the last 20 calls and a "check this key" tool.
- **Bad:** a key with no actions listed is not limited. API keys only; OAuth deferred.

### Coolify

- **MCP only**, about 80 tools, two prompts ("explain failed deploy", "troubleshoot application"). When logs show the app is not running, the answer suggests the next tools so the agent does not loop.
- **Access:** token abilities `read, read:sensitive, write, write:sensitive, deploy, delete, root`; tools the token cannot use are not registered. Kill switches for the instance (404) and the team (403).
- **Writes go through the REST API** as internal sub-requests, with a blocklist (MCP settings, teams, enable/disable).
- **Redaction:** a key denylist on responses, plus a text redactor that replaces the resource's real secret values, known token shapes and passwords in URLs, and prints `[LOG SUPPRESSED: REDACTION FAILED]` if it fails (`app/Services/Security/SensitiveDataRedactor.php`). Tests cover env values in logs and errors.
- **Log:** `mcp.tool.called` with outcome success, error or denied. Deployments started over MCP are flagged and can be filtered.
- **Bad:** no OAuth; the client is only a token.

### Peon

- One tool catalog with kinds `read`, `mutating`, `secret-write`, used by both chat and MCP (`src/lib/mcp/catalog/types.ts`). Chat asks for every non-read tool with an approval card (`src/components/chat/approval-card.tsx`) and stores each call with redacted input and output and its approval state.
- **Bad:** redaction applies to what is stored, not to what the model sees. Hosted MCP has no read-only mode, approvals or call log.

### devpush

- OAuth 2.1 with DCR; opaque tokens so they can be revoked at once; `resource` must match. Scopes `read`, `deploy`, `manage`, `logs`, with **logs a separate opt-in** that warns they may contain secrets. The consent screen picks team or projects and an access preset; grants are listed under Connected apps with Revoke. Destructive tools need a typed confirmation argument; deletes need the name too.

### Stormkit, Windmill, Dokploy, others

- **Stormkit:** read-only keys see only read tools; resources out of scope answer 404, not 403, so nothing can be probed. Secrets are write-only: reads give a placeholder, sending it back keeps the value, and changing an SMTP host requires the password again so a stored credential cannot be pointed elsewhere.
- **Windmill:** OAuth server with refresh-token families (reusing an old refresh token revokes the family). A past bug resolved an MCP connection's secret references as admin, letting any member decrypt any secret; fixed by resolving with the caller's rights (`backend/tests/mcp_token_exfil.rs`). Chat autonomy: Ask permission / Auto-accept edits / Yolo, with diff cards.
- **Dokploy:** "Analyze logs with AI" in the log viewer and deployment view, sending the last lines raw. Good: the stored AI key is always shown masked and is only reused if the URL is unchanged, so it cannot be sent to another host. Bad: no redaction, key stored in plain text.
- **Zeabur, ZaneOps:** no AI code. Zeabur's rule is worth keeping: secret values never appear in listings, plans, MCP answers or logs, and a masked value is never written back.
- **CapRover, Dokku, Kamal, seelf and the older tools:** nothing relevant.

## Outside products that set the bar

- **Vercel Agent:** read-only by default. Any change needs a scoped plan (targets, operations, risk) that an authorised person approves; the approval covers only that plan and ends with it, and a new target means a new plan. The Activity log records elevations and approvals. Weak spot: it can read env values and is only told not to repeat them. Vercel MCP is OAuth only, clients reviewed or identified by a Client ID Metadata Document, with consent per client; it has the user's full account access. A read-only mode and project-scoped URLs are unconfirmed.
- **Railway:** the MCP server reuses the CLI login or OAuth; at consent the person picks which workspaces and projects; project tokens are refused because a person must be behind every call. Its agent investigates failed deploys automatically and acts with each person's own access in Slack and Discord. Approvals and secret handling in the agent are unconfirmed.
- **Render MCP:** whole-account access, no scopes, but it cannot change or delete existing resources except deploys and env vars. It "tries" to keep connection strings out of the model.
- **Fly.io:** `flyctl mcp` is experimental; tools, scoping and confirmations are unconfirmed.
- **Cloudflare:** "Code Mode": three tools (search, execute, docs) and the model writes code against the whole API in a sandbox, about 1K tokens of tool definitions instead of over a million. Scope is whatever the OAuth consent granted; there is no read-only mode documented.
- **Supabase MCP:** `read_only=true` runs queries as a read-only database user (enforced below the model); `project_ref` limits it to one project; `features` turns on only chosen tool groups. It uses MCP elicitation to confirm cost and destructive SQL, and asks for secrets in the dashboard instead of the chat. It wraps query results with a warning to ignore instructions inside them, and says plainly these are "guardrails, not guarantees". A 2025 incident (a support ticket carrying instructions, read by an agent with full database rights, leaked tokens) is why.
- **Sentry Seer:** root cause and suggested fix panels on the issue page; Autofix plans, writes code and can open a PR (which can be switched off). Sentry MCP is scoped by org or project in the URL. Seer pricing moves to usage credits on 2026-12-08 (not opened directly).
- **Datadog:** Bits AI investigates alerts by itself. Remediation goes through "Bits Guardrails" (preview): admins choose which actions are allowed where, in "Ask" mode (named people or roles approve, then one click Run) or "Deny" (recommend only). The MCP server checks the person's permission on every write call, admins can switch off write tools org-wide or per AI client, and **every tool call is in the Audit Trail** with tool, arguments, person and client. The server never sees prompts.
- **GitHub MCP:** toolsets as an allowlist, `--read-only` that removes writes even when named, and "lockdown mode" that hides public content from people without push access, which GitHub itself calls best effort, not a security boundary. The 2025 "toxic agent flow" (a malicious public issue made an agent with a broad token leak private code into a public PR) is the standard example of prompt injection through read data.
- **Azure SRE Agent:** permission level (Reader or Privileged) is separate from run mode (ReadOnly, Review, Autonomous). In Review only admins approve. Deletes are blocked entirely, and resource locks are respected.
- **The MCP spec (2026-07-28 and the current draft):** HTTP servers that authorise follow OAuth 2.1 with PKCE, publish protected-resource metadata, require the `resource` parameter and check the token is for them. Client ID Metadata Documents are now the preferred way for clients to identify themselves; dynamic client registration is kept for older clients and marked deprecated in the draft (whether the released version already deprecates it is unconfirmed). A missing scope answers 403 `insufficient_scope` so the client can ask for more. Elicitation has a form mode (never for secrets) and a URL mode, where the person enters a sensitive value on the server's own page and it never reaches the client or the model.

## What Stackstead should take

1. **One action layer, entered the same way by everyone.** Tools call the same code path as the dashboard with the caller attached, so permissions, validation, redaction and the audit log cannot drift (HivePaaS, Openship, Coolify, ServerOS). HivePaaS learned the hard way that calling deeper code skips checks.
2. **Every action classified, enforced by a test.** Each action is in the AI allowlist with a risk tier or excluded with a reason; a new action without a class fails CI (Temps). Reads are classified too, because some reads return secrets.
3. **The AI can never approve its own work.** Approving, declining, changing the autonomy mode, reading secret values and minting keys are human-only, checked in code with a marker the wire cannot set (Temps, Openship). This must hold for MCP clients too.
4. **Approval happens in Stackstead, not in the client.** An MCP client's risky call goes into the approvals queue and returns "waiting for approval"; the person approves in the dashboard (or by a URL elicitation that opens Stackstead's own page). Not a token the model relays (Temps' and HivePaaS' weak point).
5. **Plans, not session-wide permission.** An approval covers one proposal with its exact targets and expires; apply checks nothing changed since (Vercel, HivePaaS). "Approve all in this chat" only for changes that can be undone, and never for the high tier (ServerOS).
6. **Secrets by structure first, redaction second.** Values are never returned by any read; secrets are write-only with placeholders (Stormkit, Zeabur); when the AI needs to set one, the person types it into a Stackstead card and the model holds a short-lived handle (Temps, Supabase, URL elicitation). Then a redactor for free text that knows each resource's real values (Coolify), runs on the helper before logs leave the server (ServerOS), and fails closed.
7. **Logs as their own permission.** Logs can carry secrets and injected instructions, so reading them is a separate choice at consent (devpush), and a client that reads logs with write rights should be noted as the risky combination it is.
8. **Consent screen with project scope.** App name, where access goes (loopback shown as "an app on this computer"), workspace and projects, access level, logs yes or no, 2FA for the top level (ServerOS, devpush, Railway). Then a Connected apps list with last used and Revoke, and re-scoping that applies without reconnecting (Openship).
9. **OAuth done to the current spec.** PKCE, the `resource` parameter checked, protected-resource metadata, Client ID Metadata Documents with DCR kept for older clients, revocable opaque tokens or stored receipts, refresh-token families (Openship, devpush, Windmill).
10. **A call log that is complete and safe.** Every call, including refusals, with time, client, person, tool, target and result; arguments stored redacted or not at all; the call does not run if the log cannot be written (HivePaaS, Coolify, Datadog). Changes made through MCP or the assistant are marked as such in Activity and on deployments (Coolify).
11. **Kill switches.** MCP off for the instance or a workspace, write tools off for a workspace or per client (Coolify, Datadog).
12. **Small prompts.** A core set of read tools, others loaded on demand (ServerOS), and refusal and error text written for the model, saying what to do next (ServerOS, HivePaaS, Coolify).
13. **Provider key care.** The key always shown masked; a stored key is never sent to a changed URL; provider URLs checked for SSRF; spend shown as "at least" when prices are missing (Dokploy, Temps).

## What to avoid

- A confirmation token the model passes back itself (Temps MCP, HivePaaS): the agent can approve itself.
- Keys with no scope meaning full access (HivePaaS), and whole-account grants (Render, Vercel MCP).
- Protection that lives only in the prompt ("must not repeat secrets", Vercel) or content filters that the vendor admits are not a boundary (GitHub lockdown, Supabase's result wrapping). Useful as extra layers, never as the rule.
- Redacting what is stored but not what the model sees (Peon), and sending raw logs (Dokploy).
- Resolving secrets with more rights than the caller has (Windmill's bug).
- Tokens that cannot be revoked at once (Stormkit's stateless access tokens).
- Session-wide "yes to everything" switches that also cover destructive actions.
- A hosted model as the silent default, so logs leave the server without the owner choosing it (ServerOS free tier).

## Where this pushes on section 5.10

- **"Secrets are never sent to any model"** holds only for stored values (env, keys). Free-text logs can always carry a secret the redactor does not recognise; every reference that tried says so. The UI should promise what is true: stored values are never sent; logs are redacted on a best-effort basis that fails closed; logs are a separate permission.
- **The safe tier acting without asking.** Vercel, Azure (Review), Datadog (Ask) and ServerOS all ask before any change by default. 5.10's default ("fix safe things, ask for the rest") is bolder than all of them. It may still be right for restarts and retries, but the reason should be stated, and every safe action must be undoable and shown in Activity.
- **Approvals from MCP clients** need a stated mechanism: the call waits in the queue and the person approves in Stackstead, or Stackstead opens its own page by URL elicitation. A confirm argument or relayed token is not an approval.
- **Human-only actions** are missing from 5.10: approving, changing the autonomy mode, revealing or setting secrets, and creating keys must be refused to the assistant and MCP in code.
- **Prompt injection** is not mentioned. Logs, commit messages, issue text and page content read by the model are untrusted; the defence is that a model reading them can only propose, and the person approves (with "logs" as its own scope).
- **OAuth:** add Client ID Metadata Documents and the `resource` check; DCR alone is the older route. Consent should choose projects, not only the access level.
- **"Look plus safe actions" per MCP client** matches the references, but most add a project scope and a separate logs scope; 5.14 already scopes API tokens by project, so the consent screen should too.
