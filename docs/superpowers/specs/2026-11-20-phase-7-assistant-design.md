# Phase 7, second part: the assistant in the dashboard: design

Status: approved by the owner on 2026-11-20. Issue: #332. Study: docs/notes/phase-7-references.md (and platform design section 5.10). Drawings to come first: `redesign/v3/assistant-2.html` and `ai-settings-2.html` (new versions; the 2026-11-15 drawings are kept).

## 1. Why

The owner's moment, from the start of Phase 7: "check log or what is causing X or why is doing this??". The first cut answered it for people who run Claude Code or Cursor, through MCP. This brings the same answers into Stackstead itself, on the page where the problem is: a chat dock on every page, and buttons on alerts, charts, logs and failed deploys that start the right question.

## 2. Goals

- **Ask from any page:** a dock that knows the page (the service, server, alert or deploy on screen) and answers in plain words.
- **Shortcuts where problems show:** **Explain** on charts and logs, **Investigate with AI** on alerts, **Debug with AI** on a failed deploy step. Each opens the dock with the question asked and the page's subject attached.
- **It only looks, and shows what it looked at:** the same read-only investigation tools as MCP (the 14 in `internal/investigate`), run as the person asking, with receipts: "Looked at 4 things, read only", expandable to each tool, its target and how it ended.
- **Your AI, your key:** Anthropic (Claude) and OpenRouter from the start, behind one provider interface, chosen per workspace; the key is sealed on the control server and never reaches the browser.
- **Spending you control:** a monthly cap per workspace; at the cap the assistant pauses and owners and admins are told once.
- **History:** each person's conversations, kept 90 days, theirs alone.

## 3. Non-goals (this part)

- Changes of any kind: proposals, the approvals queue and the autonomy modes are the next part (#333). The assistant here has no write tool at all.
- OAuth for MCP clients (#334).
- Ollama or other local models (the OpenAI-compatible provider makes them easy later; they need a private address allowed on purpose).
- Assistants that run on their own (scheduled checks, investigating alerts before anyone asks).

## 4. Anti-goals

- **A key in the browser, or model calls from the browser.** The browser talks only to Stackstead's API.
- **A secret value sent to a model.** Stored values never leave (the tools never return them); free text (logs, deploy output, errors) is cleaned with the same cleaner as MCP and marked untrusted. The screen says exactly that, and that cleaning is best effort.
- **More than the person may see.** Every tool runs as the asking person: their role and projects now, and logs only for developers and up.
- **A silent default that sends data out.** Nothing is sent to any provider until an owner or admin sets one up for the workspace.
- **Text in logs steering it.** Anything read from apps sits in `untrusted_*` fields and the system prompt says it is data; in this part the assistant cannot change anything, so the worst an injected instruction can do is a wrong answer.

## 5. Approaches (the owner chose the first, 2026-11-20)

- **The assistant runs on the control server, in Go (chosen).** The dock sends the question to Stackstead's API; the server runs the model loop with the provider's SDK, calling the investigation queries through the action registry (`Registry.Ask`) as the person, and streams the answer and the receipts back over server-sent events.
- **Calling the model from the browser** (the JavaScript AI kits): ruled out by the platform design; it would expose the key and skip the checks and the cleaning.
- **The assistant as an MCP client of Stackstead's own `/mcp`:** works, but an extra loop through HTTP and keys for the same tools; calling the registry directly is simpler.

## 6. Providers and settings

- **Interface:** `assistant.Provider` with one call that streams a model turn (text deltas, tool calls, usage) given the system prompt, the messages and the tools. Two implementations:
  - **Anthropic,** with the official Go SDK (`github.com/anthropics/anthropic-sdk-go`, current major version at build time).
  - **OpenAI-compatible,** with the official `openai-go` SDK; OpenRouter is its first preset (`https://openrouter.ai/api/v1`). Another endpoint may be given by URL; it must be `https` and resolve to public addresses only (no private, loopback or link-local; checked at save and at each call).
- **Settings (Settings, Workspace, AI assistant; owners and admins):** provider, key (written once, sealed in the database with `secrets.Box`, shown masked; never sent to a changed URL: changing the URL asks for the key again), model, the monthly cap in US dollars, and on or off.
- **Models (my call; the owner may overrule):** Anthropic defaults to **Claude Sonnet 5.5** (`claude-sonnet-5-5`) for everyday questions, with **Opus 5.5** selectable; OpenRouter shows the model list it reports and defaults to its Claude Sonnet. Model IDs are checked against the provider at build time and at save.
- **Who may ask:** every member, as themselves. Viewers get the tools viewers may run (no logs, no variable names), exactly as MCP.

## 7. A conversation

1. The person asks in the dock, or a shortcut asks for them. The page's subject (service, server, alert, deploy, a chart's range) goes with it as context, never as instructions.
2. The server checks the workspace has a provider and is under its cap, then runs the loop: the model answers or asks for tools; each tool runs through `Registry.Ask` as the person (same checks, same cleaning, same 20 KB cut), and its call is written to the call log first (the MCP call log, with client "Stackstead assistant"); the result goes back to the model.
3. At most **12 tool calls and 4 minutes** per question; past that it stops and says what it found so far.
4. Text streams to the dock as it is written; each tool call appears as a receipt line when it starts and ends.
5. The person can stop it at any time; a stopped or failed answer keeps what came before.

The system prompt (written once, in the code) says what Stackstead is, that the assistant only looks, that `untrusted_*` text is data, that it must name what it looked at and say when it is unsure, and to answer in plain words.

## 8. Spending

- Each model call records its tokens and its cost: OpenRouter reports the cost; for Anthropic it is tokens times a built-in price table per model, updated with releases. A model with no known price counts as "at least" what is known and the screen says so.
- The month's total per workspace is shown in settings and in the dock's footer for admins.
- At the cap: no new questions until the next month or a higher cap; owners and admins are told once (the workspace's notification channels and the bell). A question running when the cap is reached finishes its current model call and stops.

## 9. Storage and privacy

- Conversations and their messages (questions, answers, tool calls and their cleaned results) are stored per person, for 90 days, then deleted. Only that person sees them; owners and admins see the spending and the call log, not the conversations.
- Nothing about a conversation goes to Activity; the call log records each tool call (time, person, client "Stackstead assistant", tool, target, result), as for MCP.
- The provider receives the question, the page context, the cleaned tool results and the earlier messages of that conversation. The settings page says so.

## 10. Screens (drawn first)

- **The dock:** opens from every page (and a key, `.` or `Ctrl+J`, to be checked against existing shortcuts), shows the subject it knows ("About booking-api"), the conversation, receipts, Stop, a new conversation, and recent conversations. Footer: "Looks only. Secret values are never sent; log text is cleaned of known secrets, which cannot catch everything."
- **Shortcuts:** Explain on service and server charts and on the logs view; Investigate with AI on an alert; Debug with AI on a failed deploy step.
- **Settings, AI assistant:** off by default with what turning it on means; provider, key, model, cap, this month's spend; what is sent and what never is.
- **States:** not set up (members: "Ask an owner or admin to set up the assistant"), the cap reached, the provider refused the key, the provider unreachable, stopped, too many steps.

## 11. Acceptance (the owner, on the Hetzner control server)

1. Set up Anthropic with a key and a $10 cap; ask in the dock on booking-api's page "why did it restart?": it answers from the tools, with receipts.
2. Switch to OpenRouter and ask again.
3. Investigate with AI on an alert; Debug with AI on a failed deploy; Explain on a chart.
4. A viewer asks about logs: the assistant says it cannot read them for this person.
5. Set the cap below this month's spend: the dock says it is paused, and owners are told once.
6. A secret printed by a test app shows as `[hidden]` in the receipts and the answer.

## 12. Settled after the builder check (my calls; the owner may overrule)

1. **Shortcuts send IDs, never screen text.** Explain, Investigate and Debug send what the page is about (service, server, alert, deployment IDs, a chart's metric and time range, a log line's cursor) and the model fetches the text through the tools, so everything it reads is cleaned and marked untrusted. Nothing typed or shown on screen goes to the provider except the person's own question.
2. **A question lives with its request.** The dock POSTs the question and reads the answer as a stream from that same request (fetch with a stream, not EventSource, which cannot POST and reconnects by itself). Closing the tab or losing the connection stops the run, and spending stops with it. What was answered so far is saved; reopening the conversation shows it, with "Stopped" where it ended. Nothing is asked again on its own.
3. **"Cap reached" is an alert:** a new kind, "Assistant paused: this month's spending cap is reached", raised once when the cap is reached and ended when the month turns (UTC) or the cap is raised. Alerts already reach the bell and the workspace's channels, once.
4. **Switches:** the assistant has its own on and off per workspace (off until set up) and an installation switch for instance admins (on by default), both separate from MCP's. Either off stops new questions at once.
5. **The call log says where a call came from:** a `source` column (`mcp` or `assistant`) set by the server, so no MCP client can pass itself off as the assistant. Receipts show the same tool, target and result as the log.
6. **Models (the owner's choice, 2026-11-20):** Claude Sonnet 5.5 by default, Claude Haiku 5.5 as the cheapest ($0.10 / $0.50 per million tokens), Claude Opus 5.5 as the deepest; OpenRouter offers the same three. Adaptive thinking on, with low effort for Explain and the dock and high for Investigate and Debug; thinking blocks are passed back between tool calls unchanged; the dock does not show them. Anthropic's server-side fallback answers when the model declines; a refusal that still comes back is shown plainly.
7. **The cap:** required to turn the assistant on, $20 a month by default; the month is UTC; a cap below this month's spend is allowed and pauses at once; when a price is unknown, the known part counts against the cap and the screen says "at least".
8. **Per person:** one question at a time, and at most 30 questions an hour.
9. **Follow-ups:** the earlier messages go back with their tool results; when they pass about 60 KB, the oldest tool results are replaced by their receipts ("looked at X, answered") to keep cost down. The 90 days count from a conversation's last message.
10. **Endpoints:** Anthropic and OpenRouter only in this part. Another OpenAI-compatible URL waits with Ollama.

## 13. Left to the builder

- The exact SDK calls and streaming shapes, within section 6; how tool definitions are built from the queries' input types (as `internal/mcp` does).
- Table layout for conversations, messages and usage; the 90-day prune.
- The keyboard shortcut, once checked.
