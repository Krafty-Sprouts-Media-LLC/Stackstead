# The GitHub App follows the control server — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** GitHub keeps sending an app's pushes to the right control server after an address change or a rebuild, and a fresh control server can take over an existing GitHub App.

**Architecture:** Three new GitHub client calls (hook config read/write, client-secret check, installations list) sit in `internal/github/client.go`; `internal/github/hook.go` holds the hook logic and its retry; two new instance-level actions (`github.hook.point`, `github.take_over`) and one workspace action (`github.link_taken_over`) go through the existing registry; the control server's `OnMoved` and start-up wire them in; Settings, GitHub shows the notes and buttons.

**Tech Stack:** Go 1.27, pgx, PostgreSQL migrations (goose), React + TanStack Query + Tailwind (V7 tokens), vitest.

**Spec:** docs/superpowers/specs/2026-12-09-github-app-reuse-design.md

## Global Constraints

- Never PATCH GitHub from a start-up: only from an own address change (`OnMoved`) or the person's **Send pushes here** / take-over.
- The hook URL is `control.Address.PublicURL()` + `/hooks/github`; compare after trimming one trailing slash, scheme and host case-insensitive.
- Secrets (private key, webhook secret, client secret) are sealed with `secrets.Box` and the `aad(id)` of `github_apps`, never logged or written to Activity.
- `github.hook.point` and `github.take_over`: instance admins, `RiskNeverAI`, re-authentication (password, and code with two-step), through `s.reauthed`.
- `github.link_taken_over`: `MinRole: tenancy.RoleOwner` of the workspace.
- Transient GitHub failures (network, 5xx) retry hourly and at start; 401, 403, 404 stop and show the permanent words.
- Migration number: the next free one on the branch it lands on (00178 on top of release/1.11.4).

## Review Focus

1. A rebuild rehearsal or test restore starting with the live app's key: nothing is sent to GitHub (Task 3 test `TestStartReadsHookAndNeverPatches`).
2. Take-over where the PATCH succeeds and the save fails: the person sees the try-again words and a second try succeeds (Task 4 test `TestTakeOverSaveFailsThenRetries`).
3. An installation on another account in a taken-over app: listed but never linkable (Task 5 test `TestLinkTakenOverRefusesOtherAccount`).
4. GitHub answers 404 for the app (deleted on GitHub): retries stop and Settings says replace or take over (Task 2 test `TestHookPermanentFailureStops`).
5. Address changed twice quickly: the last address wins on GitHub (Task 3 test `TestOwnAddressChangeLastWins`).

---

### Task 1: Migration and the GitHub client calls

**Files:**
- Create: `internal/db/migrations/00178_github_app_hook.sql`
- Modify: `internal/github/client.go`
- Test: `internal/github/client_test.go`

**Interfaces:**
- Produces:
  - columns `github_apps.hook_url text`, `hook_checked_at timestamptz`, `hook_error text not null default ''`, `callback_said text not null default ''`, `taken_over_at timestamptz`
  - `func (c *Client) HookConfig(ctx context.Context, appJWT string) (HookConfig, error)` — `GET /app/hook/config`
  - `func (c *Client) SetHookConfig(ctx context.Context, appJWT string, h HookConfig) error` — `PATCH /app/hook/config` (omit empty Secret)
  - `type HookConfig struct { URL string; ContentType string; Secret string }` (json `url`, `content_type`, `secret`)
  - `func (c *Client) AppInfo(ctx context.Context, appJWT string) (AppInfo, error)` — `GET /app`; `type AppInfo struct { ID int64; Slug, ClientID string; Owner struct{ Login string }; Permissions map[string]string; Events []string }`
  - `func (c *Client) ClientSecretOK(ctx context.Context, clientID, secret string) (bool, error)` — `POST /applications/{client_id}/token` with basic auth and body `{"access_token":"0000000000000000000000000000000000000000"}`: 404 → true, 401 → false, else error
  - `func (c *Client) AppInstallations(ctx context.Context, appJWT string) ([]Installation, error)` — `GET /app/installations?per_page=100`, every page by the Link header
  - `type StatusError struct { Code int }` returned for non-2xx, so callers can tell 401/403/404

- [ ] **Step 1: Write failing tests** against an `httptest` GitHub: `TestHookConfigReadsAndPatches` (PATCH body has url and content_type "json", no secret key when empty), `TestClientSecretOK` (404 → true, 401 → false, 500 → error), `TestAppInstallationsPages` (two pages joined), `TestStatusErrorCodes` (a 404 is a `*StatusError` with Code 404).
- [ ] **Step 2: Run** `go test ./internal/github/ -run "HookConfig|ClientSecretOK|AppInstallations|StatusError"` — FAIL (undefined).
- [ ] **Step 3: Implement** the types and calls in `client.go` with the existing `do`/`sendAs` helpers; write the migration (Up adds the columns, Down drops them).
- [ ] **Step 4: Run** the tests and `go test ./internal/db/...` — PASS.
- [ ] **Step 5: Commit** `feat(github): hook config, client secret check and installations calls (#1657)`.

### Task 2: Hook logic and its retry

**Files:**
- Create: `internal/github/hook.go`
- Test: `internal/github/hook_test.go`

**Interfaces:**
- Consumes: Task 1 calls, `LoadApp`, `App.JWT()`.
- Produces:
  - `func HookURL(publicURL string) string` — trimmed `publicURL` + `/hooks/github`
  - `func SameURL(a, b string) bool`
  - `func ReadHook(ctx context.Context, q db.Querier, a *App) (string, error)` — reads GitHub, stores `hook_url`, `hook_checked_at`, clears or sets `hook_error`
  - `func PointHook(ctx context.Context, q db.Querier, a *App, url string) (changed bool, err error)` — PATCH when different, stores the new url
  - `func Permanent(err error) bool` — a `*StatusError` with 401, 403 or 404
  - `type HookWatch struct { Pool *pgxpool.Pool; Box *secrets.Box; Client *Client; PublicURL func() string; Now func() time.Time; Logf func(string, ...any) }` with `Run(ctx)`: reads once at start, then hourly only while `hook_error` holds a transient error; never PATCHes

- [ ] **Step 1: Write failing tests**: `TestSameURL` (trailing slash and host case ignored, path case kept), `TestPointHookOnlyWhenDifferent`, `TestHookPermanentFailureStops` (404 → `hook_error` set to the permanent words, no further hourly read), `TestHookTransientRetries` (500 then 200 → cleared on the next tick).
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement**. Permanent words: "The app <slug> refused Stackstead's key, or was deleted on GitHub. Replace it, or use an app you already have."
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(github): read and point the app's webhook (#1657)`.

### Task 3: Wiring — own address change, start-up, Send pushes here

**Files:**
- Modify: `cmd/brain/serve.go` (`OnMoved`, start `HookWatch`), `internal/github/actions.go` (register `github.hook.point`), `internal/api/router.go` + the GitHub handlers file (route through `s.reauthed`)
- Test: `internal/github/hook_test.go`, `internal/api/github_handlers_test.go`

**Interfaces:**
- Consumes: Task 2.
- Produces: action `github.hook.point` (instance admin, re-auth) → `PointHook` with `HookURL(PublicURL())`, Activity "GitHub now sends pushes for the app <slug> to <new> (it sent them to <old>)."; `OnMoved` calls `hub.AnnounceAddress()` then, in a goroutine, loads the app and `PointHook`s with the new address (no app → nothing).

- [ ] **Step 1: Write failing tests**: `TestStartReadsHookAndNeverPatches` (a fake GitHub records no PATCH after `HookWatch.Run`'s first read), `TestOwnAddressChangeLastWins` (two calls in a row, the second URL is what GitHub holds), `TestHookPointNeedsInstanceAdminAndReauth` (API: no re-auth → refused; non-instance-admin → forbidden; good → 200 and Activity).
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement** the wiring.
- [ ] **Step 4: Run** `go test ./internal/github/ ./internal/api/ -run "Hook"` — PASS.
- [ ] **Step 5: Commit** `feat(github): the app follows an own address change; Send pushes here (#1657)`.

### Task 4: Take over an app you already have

**Files:**
- Create: `internal/github/takeover.go`
- Modify: `internal/github/actions.go` (register `github.take_over`), the API route through `s.reauthed`
- Test: `internal/github/takeover_test.go`

**Interfaces:**
- Consumes: Tasks 1-2, `SaveApp` (extended to take the webhook secret and set `taken_over_at`).
- Produces: `github.take_over` with input `{appId int64, clientId, privateKey, clientSecret string}`; checks in order (key and IDs via `AppInfo`; `ClientSecretOK`; `Permissions` and `Events` present in `AppInfo`, naming the missing ones); then, in the action's before-step outside the transaction: a fresh 32-byte hex webhook secret and `SetHookConfig{URL: HookURL(PublicURL()), ContentType: "json", Secret: s}`; then the save in the transaction. Activity: "Took over the GitHub app <slug> (owner <login>): its pushes now come to this control server. If another control server still used it, its pushes have stopped."

- [ ] **Step 1: Write failing tests**: `TestTakeOverRefuses` (table: wrong key, another app's ID, bad client secret, missing `checks: write`, missing `push` event, an app already saved — each its plain words, and no PATCH sent), `TestTakeOverSavesSealedAndPatches` (saved; PATCH has url, json, a 64-hex secret equal to the sealed one; no secret in Activity or logs), `TestTakeOverSaveFailsThenRetries` (the save step fails once → "GitHub now sends pushes here but the app could not be saved: try again"; a second call succeeds with a new secret).
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement**.
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(github): use a GitHub App you already have (#1657)`.

### Task 5: Link a taken-over app's installations

**Files:**
- Modify: `internal/github/actions.go` (register `github.link_taken_over`), API route
- Test: `internal/github/takeover_test.go`

**Interfaces:**
- Consumes: Task 1 `AppInstallations`, `LinkInstallation`.
- Produces: `github.link_taken_over` input `{installationId int64}`; refused unless `taken_over_at` is set, the installation is in `AppInstallations`, and its account login equals the app owner's; then `Installed` + `LinkInstallation` as today. A GET route lists the app's installations with account, repositories and `linkable` (owner account and not linked elsewhere).

- [ ] **Step 1: Write failing tests**: `TestLinkTakenOverByWorkspaceOwner` (owner links; admin refused), `TestLinkTakenOverRefusesOtherAccount`, `TestLinkTakenOverRefusesLinkedElsewhere`, `TestLinkTakenOverOnlyForTakenOverApps`.
- [ ] **Step 2-4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `feat(github): link a taken-over app's installations (#1657)`.

### Task 6: Settings, GitHub

**Files:**
- Modify: `web/src/routes/settings/GitHub.tsx`, `web/src/api/` (the GitHub types), the settings API JSON (`hookUrl`, `hookError`, `hookIsHere`, `callbackSaid`, `takenOver`)
- Test: `web/src/routes/settings/github.test.tsx`

**Interfaces:**
- Consumes: Tasks 3-5 routes.
- Produces: the notes and buttons of the spec, V7 settings rows: the "GitHub sends this app's pushes to <url>…" note with **Send pushes here** (re-auth dialog, as the backup key's); "Checking where GitHub sends pushes…" before the first read; the permanent words; the callback note with **Done** (sets `callback_said` to the current address); the Webhook Active note; **Use an app you already have** (form with its steps and link, re-auth); the installations list with **Link to this workspace** for linkable ones.

- [ ] **Step 1: Write failing tests**: `shows where GitHub sends pushes and sends them here`, `shows checking before the first read`, `shows the permanent words`, `callback note goes on Done and comes back after an address change`, `use an app you already have refuses and then saves`, `links only linkable installations`.
- [ ] **Step 2-4:** run (FAIL), implement, run (`tsc -b`, Biome, vitest on the file) (PASS).
- [ ] **Step 5: Commit** `feat(web): Settings, GitHub follows the control server (#1657)`.

### Task 7: Docs and the whole-branch review

**Files:** `docs/site/src/content/docs/` (the GitHub page and the rebuild guide: "Your GitHub App after a move or rebuild"), `CHANGELOG.md` [Unreleased].

- [ ] **Step 1:** write the docs section (Send pushes here; Use an app you already have; the callback URL and Active steps).
- [ ] **Step 2:** run `go test ./internal/github/ ./internal/api/ ./internal/control/ ./cmd/brain/`, golangci-lint, `tsc -b`, Biome, vitest — all PASS.
- [ ] **Step 3:** whole-branch review on Opus (security: keys, takeover, linking), then PR into the 1.12 release branch.
