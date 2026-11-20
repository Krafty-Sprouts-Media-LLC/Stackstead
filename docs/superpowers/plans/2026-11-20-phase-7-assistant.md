# Phase 7, second part: the assistant in the dashboard, Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A read-only AI assistant in the dashboard (a dock on every page, plus Explain, Investigate and Debug shortcuts) that answers with Stackstead's investigation tools as the person asking, on the workspace's own Anthropic or OpenRouter key, within a monthly cap.

**Architecture:**
- **`internal/assistant`** runs the model loop on the control server.
- **One `Provider` interface** with two implementations: Anthropic (official Go SDK) and OpenAI-compatible (official `openai-go`, OpenRouter preset).
- **The tools** are the investigation queries, run through `actions.Registry.Ask` as the person, and logged in the existing call log with `source = 'assistant'`.
- **The dashboard** POSTs a question and reads the answer as a stream from the same request.

**Tech Stack:**
- **Go:** 1.27, pgx v5, goose (next migration 00033).
- **AI SDKs:** `github.com/anthropics/anthropic-sdk-go` and `github.com/openai/openai-go`. Check each one's current major version and streaming and tool-use API at build time.
- **Schemas:** `github.com/google/jsonschema-go`, as `internal/mcp` uses it.
- **Dashboard:** React 19, TanStack, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-20-phase-7-assistant-design.md` (#332; tasks are the issues filed with this plan). Section 12 holds the settled calls; read it first.

## Global Constraints

- Earlier phases' rules hold:
  - one write path through `actions.Registry.Execute`;
  - source comments on every file and export;
  - Conventional Commits;
  - no em dashes anywhere a person reads;
  - show only what exists;
  - plain words.
- **It only looks.** The assistant gets the investigation queries and nothing else: no write tool, no action.
- **Every tool runs as the asking person** through `Registry.Ask` (`Actor.Kind = actions.ActorAssistant`, `Scope = nil`), so role, projects and the viewer and logs rules apply as in the dashboard.
- **Shortcuts send IDs, never screen text** (section 12.1). The context accepted from the browser is a fixed shape of IDs and ranges; anything else is refused.
- **The provider key** is sealed with `secrets.Box`, AAD `assistant-key:<workspace id>`. It is never returned, and it never reaches the browser.
- **Limits:**
  - per question: 12 tool calls and 4 minutes;
  - per person: one question at a time, 30 an hour;
  - follow-ups: older tool results become receipts past about 60 KB;
  - conversations are kept 90 days from their last message.
- **Defaults:**
  - **Off** per workspace until set up; the installation switch is **on**.
  - The cap is **$20** a month, required to turn the assistant on, measured in **UTC** months.
  - The Anthropic model is `claude-sonnet-5-5`, with `claude-opus-5-5` selectable.
  - Effort is low for the dock and Explain, high for Investigate and Debug.
- **The system prompt and every receipt** say that `untrusted_*` text is data.
- **Verification:** run the named package tests locally (`TESTCONTAINERS_RYUK_DISABLED=true`, then remove leftover test containers). The full suites run in CI on push; read its result.
- **Workflow:** commit every task on main; push only when the owner asks. One GitHub issue per task (`task` label, `status:` label, milestone "Phase 7: Assistant and MCP"); #332 is the umbrella.

## Review Focus

1. **A secret reaching the provider:**
   - through a shortcut's context, which must be IDs only;
   - through a follow-up's earlier tool results;
   - through an error message from a tool.

   Everything sent is a question, IDs or cleaned tool output. Pinned in Tasks 5, 6 and 8.
2. **A person seeing more through the assistant than in the dashboard:**
   - a viewer reading logs;
   - a member limited to some projects asking about another project's service by name.

   Pinned in Task 5.
3. **Money running away:**
   - two tabs asking at once;
   - a long tool loop;
   - an unknown price;
   - the cap lowered below the spend.

   Pinned in Tasks 4 and 6.
4. **The connection dropping mid-answer:** the run stops, what came before is saved with "Stopped", and nothing is asked again or billed again. Pinned in Tasks 6 and 7.
5. **A provider failing:**
   - a bad key, 401;
   - a rate limit;
   - a refusal;
   - an unreachable endpoint.

   Each says so plainly in the dock, and the usage of what did run is still counted. Pinned in Tasks 3 and 6.

---

### Task 1: The drawings

**Files:**
- Create: `redesign/v3/assistant-2.html`, `redesign/v3/ai-settings-2.html`, and their shots (light and dark)
- Modify: `redesign/README.md` (log entries)

- [ ] **Step 1:** Draw `assistant-2.html`.
  - **The dock,** open on booking-api's page:
    - the subject chip;
    - a question and a streamed answer;
    - the receipts ("Looked at 4 things, read only", expandable to tool, target and result);
    - Stop, New conversation and Recent conversations;
    - the footer line from design section 10.
  - **The shortcuts in place:** Explain on a chart, Investigate with AI on an alert, Debug with AI on a failed deploy step.
  - **The states:** not set up (for a member and for an admin), paused at the cap, provider refused the key, provider unreachable, stopped, too many steps, one question at a time.
- [ ] **Step 2:** Draw `ai-settings-2.html`.
  - Off by default, with what turning it on means.
  - The provider (Anthropic or OpenRouter), the key (written once, masked), the model, the monthly cap, and this month's spend ("at least" when a price is unknown).
  - What is sent and what never is.
  - The installation switch on This installation.
- [ ] **Step 3:** Take the shots, add the README log entries (verdict: waiting), and commit `design: the assistant, version 2`. Send them to the owner. **Tasks 9 and 10 wait for the owner's OK.**

### Task 2: Settings, switches and storage

**Files:**
- Create:
  - `internal/db/migrations/00033_assistant.sql`
  - `internal/assistant/settings.go`, `internal/assistant/actions.go`, `internal/assistant/settings_test.go`
- Modify: `internal/mcp/calls.go` (`Entry.Source`)

**Interfaces:**
- Produces:
  - **The migration:**
    - `workspaces` gains `assistant_on bool default false`, `assistant_provider text default ''` (`anthropic` or `openrouter`), `assistant_model text default ''`, `assistant_key_sealed bytea` and `assistant_cap_cents int default 2000`.
    - `instance` gains `assistant_enabled bool default true`.
    - `mcp_calls` gains `source text not null default 'mcp' check (source in ('mcp','assistant'))`.
    - New tables:
      - `assistant_conversations (id, workspace_id, user_id, title, created_at, last_at)`;
      - `assistant_messages (id, conversation_id, at, role, content jsonb)`;
      - `assistant_usage (id, workspace_id, user_id, at, model, input_tokens, output_tokens, cost_micros bigint, cost_known bool)`.
  - `type Settings struct{ On bool; Provider, Model string; CapCents int; KeySet bool; InstallationOn bool }` and `LoadSettings(ctx, q, ws) (Settings, error)`.
  - `OpenKey(ctx, q, box, ws) (string, error)`.
  - **Actions:**
    - `workspace.set_assistant` (admin+, `RiskNeverAI`): input `{on, provider, model, key, capCents}`. The key is optional on later saves, a cap is required to turn it on, and a provider and model are checked against the known lists.
    - `platform.set_assistant` (`InstanceLevel`).
  - `mcp.Entry` gains `Source string`; `Record` writes it.

- [ ] **Step 1: Write the failing tests:**
  - `TestAssistantOffByDefault`
  - `TestTurnOnNeedsKeyAndCap`
  - `TestKeySealedNeverReturned`, using the same pattern as `TestReleaseKeySealedNeverReturned`
  - `TestSaveWithoutKeyKeepsIt`
  - `TestUnknownProviderOrModelRefused`
  - `TestOnlyAdminsChangeIt`
  - `TestInstallationSwitch`
  - `TestCallLogSourceDefaultsToMCP`
- [ ] **Step 2: Run** `go test ./internal/assistant/ ./internal/mcp/`. Expected: FAIL.
- [ ] **Step 3: Implement.** The known models are a list in `settings.go`:
  - **Anthropic:** `claude-sonnet-5-5` (default) and `claude-opus-5-5`.
  - **OpenRouter:** its `anthropic/claude-sonnet-5.5` slug as the default, plus any model the provider lists when the settings are saved.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(assistant): settings, switches and storage`.

### Task 3: Providers

**Files:**
- Create: `internal/assistant/provider.go`, `anthropic.go`, `openai.go`, `provider_test.go`
- Modify: `go.mod`

**Interfaces:**
- Produces:
  - `type Message struct{ Role string; Text string; ToolCalls []ToolCall; ToolResults []ToolResult; Thinking json.RawMessage }`
  - `type ToolSpec struct{ Name, Description string; Schema json.RawMessage }`
  - `type ToolCall struct{ ID, Name string; Input json.RawMessage }`
  - `type ToolResult struct{ CallID, Content string; IsError bool }`
  - `type Event struct{ Text string; Call *ToolCall }`
  - `type Usage struct{ InputTokens, OutputTokens int; CostMicros int64; CostKnown bool }`
  - `type TurnRequest struct{ System string; Messages []Message; Tools []ToolSpec; Model string; Effort string }`, where Effort is "low" or "high"
  - `type Provider interface{ Turn(ctx, TurnRequest, func(Event)) (Message, Usage, error) }`
  - `NewAnthropic(key string, baseURL string) Provider` and `NewOpenRouter(key string, baseURL string) Provider`. The base URL is for tests; production passes "".
  - `ErrBadKey`, `ErrRateLimited`, `ErrRefused` and `ErrUnreachable`, each a plain sentence.

- [ ] **Step 1: Write the failing tests.** Each runs against an `httptest` server that replays a recorded streaming answer:
  - `TestAnthropicStreamsTextAndToolCall`: thinking is kept on the returned message so it can be passed back.
  - `TestOpenRouterStreamsTextAndToolCall`: the cost comes from OpenRouter's usage, `CostKnown=true`.
  - `TestAnthropicCostFromPriceTable`: `CostKnown=false` for a model not in the table.
  - `TestProviderErrorsArePlain`: 401 gives `ErrBadKey`, 429 gives `ErrRateLimited`, a refusal stop reason gives `ErrRefused`, and a closed port gives `ErrUnreachable`.
- [ ] **Step 2: Run** `go test ./internal/assistant/ -run 'Anthropic|OpenRouter|ProviderErrors'`. Expected: FAIL.
- [ ] **Step 3: Implement** with the official SDKs, streaming. Two parts of the Anthropic setup:
  - **Thinking:** adaptive thinking, with effort mapped to the SDK's effort setting.
  - **Prices:** a table in `prices.go` (dollars per million input and output tokens per model), updated with releases.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(assistant): Anthropic and OpenRouter providers`.

### Task 4: Spending and the cap

**Files:**
- Create: `internal/assistant/spend.go`, `spend_test.go`
- Modify: `internal/alerts/alerts.go` (`KindAssistantCap`), a small `internal/alerts/assistant.go`

**Interfaces:**
- Produces:
  - `RecordUsage(ctx, q, ws, user uuid.UUID, model string, u Usage) error`
  - `MonthSpend(ctx, q, ws, now time.Time) (cents int64, allKnown bool, err error)`, for the UTC month
  - `CheckCap(ctx, q, ws, now) error`, which returns `ErrCapReached`
  - `alerts.Assistant{E *Engine}` with `CapReached(ctx, ws)` and `CapCleared(ctx, ws)`; the subject is the workspace

- [ ] **Step 1: Write the failing tests:**
  - `TestMonthSpendUTC`: the 31st at 23:59 UTC and the 1st at 00:01 UTC fall in different months.
  - `TestUnknownPriceCountsKnownPartAndSaysAtLeast`
  - `TestCapBelowSpendPausesAtOnce`
  - `TestCapAlertOnceAndClearedOnRaise`: reaching the cap twice raises one alert, and raising the cap clears it.
  - `TestCapAlertClearedNextMonth`
- [ ] **Step 2: Run** `go test ./internal/assistant/ ./internal/alerts/ -run 'Spend|Cap'`. Expected: FAIL.
- [ ] **Step 3: Implement.** The alert text:
  - Title: "Assistant paused: spending cap reached".
  - What: "This month's AI spending reached the $X cap."
  - Matters: "Nobody can ask the assistant until the month turns or the cap is raised."
  - Todo: "Raise the cap in Settings, AI assistant, or wait for the next month."
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(assistant): monthly spending and the cap`.

### Task 5: The tools, as the person

**Files:**
- Create: `internal/assistant/tools.go`, `tools_test.go`

**Interfaces:**
- Consumes: `actions.Registry.Queries`, `CanAsk` and `Ask`; `mcp.Record` and `mcp.Finish` with `Source: "assistant"`.
- Produces:
  - `ToolsFor(reg *actions.Registry, actor actions.Actor) []ToolSpec`: only the queries this actor may run, with schemas from the query input types, as `internal/mcp` builds them.
  - `RunTool(ctx, deps ToolDeps, actor, ws uuid.UUID, call ToolCall) (ToolResult, Receipt)`
  - `type Receipt struct{ Tool, TargetKind, Target, Result, Reason string }`

- [ ] **Step 1: Write the failing tests** (a world with two projects, a developer, a viewer, a secret, and logs through a fake helper):
  - `TestViewerGetsNoLogTools`
  - `TestToolRunsAsThePerson`: a member limited to project A asks for B's service by name and gets "Not found among what this person may see."
  - `TestToolResultIsCleanedAndUntrusted`
  - `TestToolErrorTextHasNoSecret`
  - `TestToolCallLoggedAsAssistant`: `source = 'assistant'`, `token_id` null, the client is "Stackstead assistant".
  - `TestAnswerCutAt20KB`
- [ ] **Step 2: Run** `go test ./internal/assistant/ -run Tool`. Expected: FAIL.
- [ ] **Step 3: Implement.** Reuse `internal/mcp`'s target reading and cut. Factor them into `mcp` exports if needed: `mcp.Target(raw)` and `mcp.Cut(text, max)`.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(assistant): the investigation tools, as the person asking`.

### Task 6: The conversation loop

**Files:**
- Create: `internal/assistant/runner.go`, `context.go`, `history.go`, `runner_test.go`

**Interfaces:**
- Consumes: Tasks 2 to 5.
- Produces:
  - `type PageContext struct{ ServiceID, ServerID, AlertID, DeploymentID *uuid.UUID; Metric string; From, To *time.Time; LogCursor string; Kind string }`. Kind is `dock`, `explain`, `investigate` or `debug`. Decoding is strict: unknown fields are refused.
  - `type Runner struct{ Pool; Box; Registry; Providers func(Settings, key string) Provider; Now; Logf }`
  - `(*Runner) Ask(ctx, actor actions.Actor, ws uuid.UUID, conversationID *uuid.UUID, question string, pc PageContext, emit func(StreamEvent)) (uuid.UUID, error)`
  - `type StreamEvent struct{ Type string; Text string; Receipt *Receipt; Error string; ConversationID string }`. Type is `text`, `receipt.start`, `receipt.end`, `done`, `stopped` or `error`.
  - `ErrBusy` ("A question of yours is still running."), `ErrTooMany` ("That is 30 questions this hour; wait a little."), `ErrNotSetUp` and `ErrPaused`.
  - `Prune(ctx, q, now)`, which deletes conversations whose last message is more than 90 days old.

- [ ] **Step 1: Write the failing tests** (a fake `Provider` that scripts turns):
  - `TestAnswersWithReceipts`
  - `TestStopsAfter12ToolCalls`: says what it found so far.
  - `TestStopsAfter4Minutes`: uses a fake clock.
  - `TestOneQuestionAtATimePerPerson`: a second concurrent Ask gives `ErrBusy`.
  - `TestThirtyAnHour`
  - `TestCancelledContextSavesStopped`: the messages so far are stored with "Stopped", and usage is recorded once.
  - `TestFollowUpTrimsOldToolResults`: past 60 KB, older results become receipts.
  - `TestContextIsIDsOnly`: a context with extra text fields is refused; the system message carries only names and IDs fetched server-side.
  - `TestPausedAtCap`
  - `TestOffSwitchesStopNewQuestions`
  - `TestProviderErrorSaysSoAndCountsUsage`
  - `TestPruneAfter90Days`
- [ ] **Step 2: Run** `go test ./internal/assistant/ -run 'Answers|Stops|Question|Thirty|Cancelled|FollowUp|Context|Paused|Off|ProviderError|Prune'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - **The system prompt** is a constant in `runner.go`, from design section 7.
  - **The page context** becomes one short opening line, built from the names Stackstead looks up for the IDs: for example "The person is looking at booking-api (production, Customer Portal), the memory chart from 17:40 to 18:10."
  - **Effort** is high for `investigate` and `debug`, low otherwise.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(assistant): the conversation loop`.

### Task 7: The API

**Files:**
- Create: `internal/api/assistant_handlers.go`, `assistant_handlers_test.go`
- Modify: `internal/api/router.go` (`Deps.Assistant *assistant.Runner`), `cmd/brain/serve.go` (the Runner, the alert hook, the hourly prune)

**Interfaces:**
- Produces:
  - `POST /api/v1/workspaces/{ws}/assistant/ask`, with body `{conversationId?, question, context}`. It answers `text/event-stream` on the same request; each event is a JSON `StreamEvent`. A client disconnect cancels the context.
  - `GET .../assistant/conversations`: the person's own.
  - `GET .../assistant/conversations/{id}`: theirs only; 404 otherwise.
  - `DELETE .../assistant/conversations/{id}`.
  - `GET` and `PUT .../assistant/settings`. GET is for every member and shows on, provider, model, cap, spend and `allKnown`. PUT is for admins and goes through the action.
  - `PUT /api/v1/platform/assistant`, for instance admins.

- [ ] **Step 1: Write the failing tests:**
  - `TestAskStreamsAndSaves`
  - `TestAskDisconnectStops`
  - `TestConversationsAreTheirs`: another member gets 404.
  - `TestSettingsNeverReturnKey`
  - `TestMemberCannotChangeSettings`
  - `TestAskRefusedWhenOff`
- [ ] **Step 2: Run** `go test ./internal/api/ -run Assistant`. Expected: FAIL.
- [ ] **Step 3: Implement.** Write events as they come and flush after each one.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): ask the assistant, conversations and settings`.

### Task 8: Shortcut context, checked on the server

**Files:**
- Modify: `internal/assistant/context.go`, `runner_test.go`

- [ ] **Step 1: Write the failing tests:**
  - `TestContextForAnotherProjectRefused`: the IDs are resolved through `projects.VisibleTo` for the person, and "not found" is the answer when they may not see it.
  - `TestLogCursorOnlyForLogReaders`
  - `TestExplainChartNamesMetricAndRange`
- [ ] **Step 2: Run, implement, run.** Expected: FAIL, then PASS.
- [ ] **Step 3: Commit** `feat(assistant): what the page is about, checked for the person`.

### Task 9: The dock and the shortcuts

Waits for the owner's OK on Task 1's drawings.

**Files:**
- Create:
  - `web/src/api/assistant.ts`, with `askStream(ws, body, onEvent, signal)` using `fetch` and `ReadableStream`
  - `web/src/assistant/Dock.tsx`, `web/src/assistant/useAssistant.ts`, `web/src/assistant/assistant.test.tsx`
- Modify: `web/src/shell/shell.tsx` (the dock and its key), the charts (`Explain`), the alerts (`Investigate with AI`), the failed deploy step (`Debug with AI`), and the logs view (`Explain` on a line)

- [ ] **Step 1: Write the failing tests:**
  - `the dock streams an answer with receipts`
  - `stop ends the answer and keeps what came`
  - `a shortcut opens the dock with the subject and asks`
  - `not set up says ask an admin`
  - `paused at the cap says so`
  - `recent conversations reopen`
  - `one question at a time`
- [ ] **Step 2: Run** `cd web && npx vitest run src/assistant/`. Expected: FAIL.
- [ ] **Step 3: Implement from the drawing.** The page subject comes from the current route's params and the shortcut's props; IDs only.
- [ ] **Step 4: Run** the same, `npx biome check` and `npx tsc -b --noEmit`; look in the browser beside the drawing. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): the assistant dock and its shortcuts`.

### Task 10: The settings screen

Waits for the owner's OK on Task 1's drawings.

**Files:**
- Create: `web/src/routes/settings/AssistantSettings.tsx`, `assistant-settings.test.tsx`
- Modify: the settings section list (`ai-assistant` under Workspace), and This installation (the switch)

- [ ] **Step 1: Write the failing tests:**
  - `off by default explains what turning on means`
  - `turning on needs a key and a cap`
  - `the key is written once and never shown`
  - `spend shows at least when a price is unknown`
  - `members see it but cannot change it`
  - `the installation switch`
- [ ] **Step 2: Run, implement from the drawing, run, lint, look in the browser.** Expected: FAIL, then PASS.
- [ ] **Step 3: Commit** `feat(web): AI assistant settings`.

### Task 11: Guide, changelog and the acceptance run

**Files:**
- Create: `docs/site/src/content/docs/the-assistant.md`
- Modify: `docs/site/astro.config.mjs`, `CHANGELOG.md`

- [ ] **Step 1:** Write the guide in plain words:
  - setting up Anthropic or OpenRouter (where to get a key, the cap);
  - asking;
  - the shortcuts;
  - what it can and cannot see;
  - what is sent to the provider;
  - that cleaning is best effort;
  - the cap and its alert;
  - turning it off.

  Build the site.
- [ ] **Step 2:** Post the acceptance run (design section 11) on #332 as a checklist.
- [ ] **Step 3: Commit** `docs: the assistant`. Push when the owner asks; read CI's result.
