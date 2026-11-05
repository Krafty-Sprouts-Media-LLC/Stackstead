# Phase 1: Foundation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A control server and a helper you can run for real.
- One installer command sets up the control server with **automatic HTTPS and no domain needed**, at a free address made from its IP.
- The instance admin completes first-time setup and signs in. Two-step sign-in (2FA) is **optional**: recommended, never forced.
- The admin creates a client workspace, manages people and roles, and adds a server with one command.
- The server reports live CPU, memory, disk, load and network, viewable over 1 h to 30 d ranges.
- Every change is recorded in Activity.

**Architecture:**
- **Control server:** one Go binary (`cmd/brain`). It serves a JSON API and the embedded React dashboard on the HTTP port.
- **Helper port:** a separate mutually authenticated TLS port, using an internal certificate authority (CA) that the control server owns.
- **Helper:** a Go binary (`cmd/agent`) that joins with a single-use code, pins the CA by fingerprint, then keeps an outbound WebSocket open and sends JSON messages.
- **Single path for changes:** every change goes through one action layer, which checks the role and risk tier and writes Activity in the same database transaction.
- **Data:** state and Phase-1 metrics live in PostgreSQL 18.

**Tech Stack:**
- Backend: Go 1.27, PostgreSQL 18 (`pgx` v5, `goose` migrations), `coder/websocket`, `gopsutil` v4, `pquerna/otp`, `golang.org/x/crypto/argon2`, `google/uuid` (v7 ids), `testcontainers-go`.
- Dashboard: React 19, Vite 8, TypeScript, Tailwind 4, TanStack Router / Query / Table, Vitest + Testing Library, Biome.

**Spec:** `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md`. Phase 1 is section 11, Milestone A item 1. This plan argues from sections 3, 4, 5.2, 5.3, 5.6, 5.14, 7, 8, 9 and 10, so executors read both.

**Later phases** each get their own plan, written once the previous phase lands. They are 2 (Run services), 3 (Build from Git), 4 (Backups), 5 (Basic observe) and 6 (Dokploy importer).

## Global Constraints

- **Name and module.** The product name is undecided. Use the Go module path `stackstead`, binaries `brain` and `agent`, and environment variable prefix `STACKSTEAD_`. A later rename is a single find-and-replace, so keep the name out of any user-facing string except `web/src/brand.ts`.
- **Repository.** A new git repository. Location: `C:\Users\kings\Downloads\Projects\biokpo` (the folder keeps its working name; the product is Stackstead). Remote: `https://github.com/Krafty-Sprouts-Media-LLC/Stackstead`. Research folders (`.references/`, `demo/`, `demo-v2/`, `notes/`) are git-ignored and never pushed.
- **Versions.** Go `1.27` in `go.mod`, PostgreSQL `18`, React 19, Vite 8, Tailwind 4, TanStack Router 1.x, Query 5.x, Table 9.x. TypeScript 7.x if Vite and Biome accept it, otherwise 6.x; record which in `docs/decisions/0004-dashboard-toolchain.md`.
- **Adding dependencies.** Add with `go get <pkg>@latest` or `npm i <pkg>@latest`. The resolved version is recorded by `go.mod` and `package-lock.json`. Never pin from memory.
- **Helper platforms.** The helper targets Linux `amd64` and `arm64`. The install script accepts Ubuntu 26.04 or 24.04 and Debian 13 or 12 only, and refuses anything else with a plain message.
- **Glossary.** UI copy and API names use exactly: workspace, project, environment, service, server, helper, control server, Activity. The default view never says "agent", "node" or "container". In code the helper package is `agent`.
- **Message style.** Every user-facing error has `message` (plain words: what happened and what to do) and an optional `detail` (technical). No em dashes in UI copy.
- **One write path.** Every state change a person, the assistant or MCP can trigger goes through `actions.Registry.Execute`. Handlers never write tables directly. Exempt: auth sessions and helper ingest of hello and metrics.
- **Workspace scoping.** Every query on a workspace-owned table has `workspace_id` in its `WHERE` clause. Cross-workspace access returns "not found", never "forbidden" (so it doesn't reveal what exists).
- **Secrets.** Secrets are never logged and never returned by the API after creation. Passwords use argon2id. Session tokens, join codes and invite tokens are stored as SHA-256 hashes. The TOTP secret and the CA private key are sealed with the master key (AES-256-GCM).
- **Source comments.**
  - Every Go and TS file starts with a header comment stating its purpose.
  - Every exported Go identifier has a doc comment; golangci-lint `revive` `exported` is on.
  - Every exported TS symbol has a TSDoc comment.
- **Commits** follow Conventional Commits.
- **Ports.** Production control server: `:80` (certificate checks plus redirect to HTTPS) and `:443` (dashboard and API), with `STACKSTEAD_TLS=auto`. Development: plain HTTP on `:8080` with `STACKSTEAD_TLS=off`. Helper port `:7443` (`STACKSTEAD_HELPER_ADDR`). App servers open no inbound ports.
- **2FA is optional.** It is never required by default. The dashboard shows a dismissible "Turn on two-step sign-in" banner until it is enabled. A per-workspace "require 2FA" switch is a later phase (spec 5.14).
- **Timings.**

  | Setting | Value |
  |---|---|
  | Metrics interval | 15 s |
  | Server shows "offline" after | 45 s without a message |
  | Join code | expires after 1 h, single use |
  | Helper certificate | valid 90 days |
  | Session | 14 days |
  | Login lockout | 5 failures per email+IP within 15 min |
  | Metrics retention | 30 days |
  | Reconnect backoff | 1 s, doubling to 60 s, ±20% jitter |

- **Metric ranges.** Each range returns a fixed number of points (spec 5.6 and demo):

  | Range | Points | One point per |
  |---|---|---|
  | `1h` | 60 | 1 min |
  | `6h` | 72 | 5 min |
  | `24h` | 96 | 15 min |
  | `7d` | 84 | 2 h |
  | `30d` | 90 | 8 h |

## Review Focus

1. **A member of workspace A requests a server, metrics or Activity of workspace B** by guessing the id. Expect 404 with no data. The instance admin is not a member of client workspaces either. (Tests in Tasks 4, 7, 12, 18, 20.)
2. **A join code is reused, expired, or sent to a removed server.** Expect join to fail with a plain message ("This join code was already used or has expired. Create a new one in Servers, Add server."). A removed server's certificate can no longer connect. (Tests in Tasks 10, 11, 20.)
3. **The control server restarts or the network drops.** The helper reconnects with backoff, the server row is not duplicated, samples taken while offline arrive afterwards, and status returns to online within one interval. (Tests in Task 13.)
4. **Someone reaches `/setup` after setup is done, or without the token printed in the log.** Expect 409 or 403 with no account created. (Tests in Tasks 6, 7.)
5. **A server stops reporting.** Status flips to offline after 45 s. Charts show a gap (null points), never fake zeros. (Tests in Tasks 11, 12, 15.)

---

## File Structure

```
stackstead-platform/
  AGENTS.md                      rules for humans and AI agents (spec section 8)
  CLAUDE.md                      one line: "Read AGENTS.md."
  Makefile                       build, test, lint, dev, release-agents
  go.mod                         module stackstead
  .golangci.yml
  .github/workflows/ci.yml
  docs/decisions/0001..0004-*.md decision records
  cmd/brain/main.go              control server entry: serve, migrate
  cmd/agent/main.go              helper entry: join, run
  proto/                         package proto: brain <-> helper messages
  internal/config/               env config
  internal/secrets/              master key + sealing
  internal/db/                   pool, migrations, dbtest helper
  internal/db/migrations/        *.sql (goose)
  internal/tenancy/              users, workspaces, memberships, invites
  internal/actions/              registry, risk tiers, Execute
  internal/activity/             insert + list
  internal/auth/                 passwords, sessions, TOTP, limiter, setup
  internal/pki/                  internal CA, helper certs, helper-port TLS
  internal/fleet/                join + connect handlers, hub, status
  internal/servers/              server store + actions
  internal/metrics/              ingest, range queries, pruning
  internal/api/                  HTTP router, JSON errors, middleware, handlers
  internal/agent/                helper: join, run loop, collectors
  internal/install/              install.sh template + downloads handler
  internal/e2e/                  end-to-end foundation test
  web/                           React dashboard (embedded via web/embed.go)
  deploy/dev/compose.yml         local PostgreSQL for development
```

---

### Task 1: Repository, AGENTS.md, decision records, CI

**Files:**
- Create: `go.mod`, `Makefile`, `.golangci.yml`, `.gitignore`, `AGENTS.md`, `CLAUDE.md`, `README.md`
- Create: `docs/decisions/0001-helper-transport.md`, `0002-phase1-metrics-in-postgres.md`, `0003-charts-hand-rolled-svg.md`, `0004-dashboard-toolchain.md` (filled in Task 15)
- Create: `.github/workflows/ci.yml`, `deploy/dev/compose.yml`
- Create: `cmd/brain/main.go`, `cmd/agent/main.go` (print version, exit 0)
- Test: `cmd/brain/main_test.go`

**Interfaces:**
- Produces: `make test`, `make lint`, `make build`, `make dev-db` (starts `postgres:18-alpine` on host port 5440 from compose; `STACKSTEAD_DEV_PG_PORT` changes it), and `var Version = "dev"` in both `main` packages (set by `-ldflags`).

- [ ] **Step 1:** `git init` at the chosen location. `go mod init stackstead`. Set `go 1.27`.
- [ ] **Step 2: Write the failing test.** `TestVersionFlag` runs `brain version` via `exec.Command(os.Args[0])` with the helper-process pattern and asserts stdout is `dev\n`.
- [ ] **Step 3:** Run `go test ./cmd/brain/ -run TestVersionFlag -v`. Expected: FAIL (no version subcommand).
- [ ] **Step 4:** Implement `main()` in both binaries. Dispatch on `os.Args[1]`: `version` prints `Version`; unknown subcommands print usage to stderr and exit 2.
- [ ] **Step 5:** Run the test. Expected: PASS.
- [ ] **Step 6: Write AGENTS.md.** It must contain:
  - what the product is and is not (spec sections 1 and 2, short);
  - the glossary table (spec section 4);
  - the message style (spec section 7);
  - the hard rules (spec section 8 plus this plan's Global Constraints);
  - how to run tests and dev (`make dev-db`, `make dev`, `make dev-agent`);
  - "never put safety behind a paywall".
- [ ] **Step 7: Write decision records 0001 to 0003** (Context / Decision / Consequences, about 10 lines each):
  - **0001:** the helper uses WebSocket plus JSON envelopes over mutually authenticated TLS on a dedicated port. The CA is pinned by fingerprint at join. Rejected: gRPC, because codegen on Windows dev machines adds friction for AI-agent workflows.
  - **0002:** Phase 1 metrics live in a PostgreSQL table bucketed with `date_bin`. Revisit before Phase 5 if 30-day queries over 20 servers exceed 300 ms.
  - **0003:** charts are hand-rolled SVG ported from `docs/prototype/demo-v2/js/ui.js`, so there is no chart dependency and the styling is consistent.
- [ ] **Step 8: Write CI.**
  - Go job: setup-go `1.27`, `golangci-lint` (official action, latest), `go test -race ./...` (ubuntu-latest has Docker for testcontainers).
  - Web job: Node LTS, `npm ci`, `npx biome ci`, `npx tsc --noEmit`, `npx vitest run`, `npm run build`; working directory `web`.
  - Shellcheck job: `internal/install/install.sh`.
  - Guard job: `! grep -rn --include='*.go' --exclude='*_test.go' InsecureSkipVerify .`
  - Add `.golangci.yml` enabling `govet`, `errcheck`, `staticcheck`, `revive` (rule `exported`), `gofmt`.
- [ ] **Step 9:** Run `make lint && make test`. Expected: both pass.
- [ ] **Step 10:** Commit: `chore: scaffold repository, AGENTS.md, decision records and CI`.

### Task 2: Config and secret sealing

**Files:**
- Create: `internal/config/config.go`, `internal/secrets/box.go`
- Test: `internal/config/config_test.go`, `internal/secrets/box_test.go`

**Interfaces:**
- Produces:
  - `config.Load() (config.Config, error)`, where `Config{DatabaseURL, DataDir, HTTPAddr, HelperAddr, PublicURL, HelperPublicURL string}`. Environment variables: `STACKSTEAD_DATABASE_URL` (required), `STACKSTEAD_DATA_DIR` (default `/var/lib/stackstead`), `STACKSTEAD_HTTP_ADDR` (`:8080`), `STACKSTEAD_HELPER_ADDR` (`:7443`), `STACKSTEAD_PUBLIC_URL` (required, e.g. `https://control.example.com`), `STACKSTEAD_HELPER_PUBLIC_URL` (default: `PublicURL` host with port 7443, scheme `https`).
  - `secrets.LoadOrCreateKey(path string) (*secrets.Box, error)`.
  - `(*Box).Seal(plaintext []byte, aad string) ([]byte, error)` and `(*Box).Open(sealed []byte, aad string) ([]byte, error)`.
  - `secrets.ErrTampered`.

- [ ] **Step 1: Write the failing tests.**
  - `TestLoad_RequiresDatabaseURL`: error message contains `STACKSTEAD_DATABASE_URL`.
  - `TestLoad_Defaults`: `HTTPAddr == ":8080"`, `HelperAddr == ":7443"`, and `HelperPublicURL == "https://control.example.com:7443"` when `PublicURL` is `https://control.example.com`.
  - `TestBox_RoundTrip`.
  - `TestBox_WrongAADFails`: `errors.Is(err, ErrTampered)`.
  - `TestBox_FlippedByteFails`.
  - `TestLoadOrCreateKey_CreatesFile0600AndReuses`: 32-byte file; the second call returns a box that opens the first box's output. Skip the mode assertion on Windows.
- [ ] **Step 2:** Run `go test ./internal/config/ ./internal/secrets/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement `Box` with AES-256-GCM and a random 12-byte nonce prepended to the output. Write the key with `os.WriteFile(path, key, 0o600)` after `os.MkdirAll(dir, 0o700)`.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(config,secrets): env config and master-key sealing`.

### Task 3: Database, migrations, test database helper

**Files:**
- Create: `internal/db/db.go`, `internal/db/migrations/00001_foundation.sql`, `internal/db/dbtest/dbtest.go`
- Test: `internal/db/db_test.go`

**Interfaces:**
- Produces:
  - `db.Open(ctx context.Context, url string) (*pgxpool.Pool, error)`.
  - `db.Migrate(ctx context.Context, pool *pgxpool.Pool) error`, using goose with embedded `migrations/*.sql`.
  - `type db.Querier interface { Exec(...); Query(...); QueryRow(...) }`, with pgx signatures. Both `*pgxpool.Pool` and `pgx.Tx` satisfy it. Every store method that may run inside an action takes a `db.Querier`.
  - `dbtest.New(t testing.TB) *pgxpool.Pool`: one `postgres:18-alpine` testcontainer per test binary (`sync.Once`), a fresh database per call (`CREATE DATABASE t_<random>`), migrated, dropped in `t.Cleanup`.
- **Schema** (`00001_foundation.sql`, all ids `uuid`, timestamps `timestamptz`):
  - `instance(id int primary key check (id = 1), setup_completed_at, ca_cert_pem text, ca_key_sealed bytea)`
  - `users(id, email text not null, password_hash text not null, totp_secret_sealed bytea, totp_enabled bool not null default false, is_instance_admin bool not null default false, created_at)`, with a unique index on `lower(email)`.
  - `workspaces(id, name text not null, organization_id uuid null, created_at)`
  - `memberships(workspace_id references workspaces, user_id references users, role text not null check (role in ('owner','admin','developer','viewer')), created_at, primary key(workspace_id, user_id))`
  - `sessions(token_hash bytea primary key, user_id, mfa_passed bool not null, created_at, expires_at)`
  - `invites(token_hash bytea primary key, workspace_id, email text, role text, created_by uuid, expires_at, accepted_at)`
  - `servers(id, workspace_id, name text not null, hostname, os, os_version, arch text, cpu_count int, mem_total_bytes bigint, disk_total_bytes bigint, agent_version text, cert_serial text, last_seen_at, created_at, removed_at)`
  - `join_codes(code_hash bytea primary key, workspace_id, server_name text not null, created_by uuid, expires_at, used_at, server_id uuid null)`
  - `activity(id bigserial primary key, workspace_id uuid null, at timestamptz not null default now(), actor_kind text not null, actor_id uuid null, actor_label text not null, action text not null, target_kind text, target_id text, summary text not null, detail jsonb not null default '{}', tag text)`, with an index on `(workspace_id, at desc)`.
  - `server_metrics(server_id uuid not null, at timestamptz not null, cpu_pct real, mem_used_bytes bigint, disk_used_bytes bigint, load1 real, load5 real, load15 real, net_rx_bps bigint, net_tx_bps bigint, primary key(server_id, at))`
  - Seed: `insert into instance(id) values (1)`.

- [ ] **Step 1: Write the failing tests.**
  - `TestMigrate_FromEmpty`: after `dbtest.New`, `select count(*) from instance` = 1.
  - `TestMigrate_Idempotent`: calling `db.Migrate` again returns nil.
- [ ] **Step 2:** Run `go test ./internal/db/... -v`. Expected: FAIL.
- [ ] **Step 3:** Implement `Open` (pgxpool with a 5 s connect timeout and ping), `Migrate`, and `dbtest.New` (testcontainers-go postgres module; read the admin URL from the container).
- [ ] **Step 4:** Run the tests. Expected: PASS. Docker must be running; note this in AGENTS.md.
- [ ] **Step 5:** Commit: `feat(db): pool, foundation schema and per-test databases`.

### Task 4: Tenancy store (people, workspaces, memberships, invites)

**Files:**
- Create: `internal/tenancy/tenancy.go`, `internal/tenancy/store.go`
- Test: `internal/tenancy/store_test.go`

**Interfaces:**
- Consumes: `dbtest.New`.
- Produces:
  - `type Role string`, with constants `RoleViewer, RoleDeveloper, RoleAdmin, RoleOwner` and `func (r Role) AtLeast(min Role) bool` (order: viewer < developer < admin < owner).
  - Types `User{ID uuid.UUID; Email string; TOTPEnabled, InstanceAdmin bool}`, `Workspace{ID uuid.UUID; Name string}`, `Membership{Workspace Workspace; Role Role}`.
  - `tenancy.NewStore(pool) *Store`, with methods:
    - `CreateUser(ctx, q db.Querier, email, passwordHash string, instanceAdmin bool) (User, error)`
    - `UserByEmail(ctx, email) (User, string, error)`, where the second return is the password hash.
    - `CreateWorkspace(ctx, q, name) (Workspace, error)`
    - `AddMember(ctx, q, wsID, userID, role) error`
    - `Memberships(ctx, userID) ([]Membership, error)`
    - `Membership(ctx, wsID, userID) (Membership, error)`
    - `ListWorkspaces(ctx) ([]WorkspaceSummary, error)`, instance-admin only at the API layer. `WorkspaceSummary{Workspace; Owners []string; Servers int}`.
    - `CreateInvite(ctx, q, wsID uuid.UUID, email string, role Role, by uuid.UUID) (token string, err error)` (expires 7 days)
    - `AcceptInvite(ctx, q, token, password string) (User, Workspace, error)`
  - Errors: `ErrNotFound`, `ErrNotMember`, `ErrEmailTaken`, `ErrInviteInvalid`.

- [ ] **Step 1: Write the failing tests.**
  - `TestRole_AtLeast`: table of all 16 pairs.
  - `TestCreateUser_EmailCaseInsensitiveUnique`: `A@x.com` then `a@x.com` gives `ErrEmailTaken`.
  - `TestMembership_OtherWorkspace`: a user who is a member of A asking for B gets `ErrNotMember`.
  - `TestInvite_SingleUseAndExpiry`: accept works once; the second accept gives `ErrInviteInvalid`; an expired invite gives `ErrInviteInvalid`. Set `expires_at` in the past via SQL.
  - `TestAcceptInvite_ExistingEmailJoinsWorkspace`: if the email already has an account, the membership is added and the password is ignored.
- [ ] **Step 2:** Run `go test ./internal/tenancy/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement with plain SQL via pgx. Ids are `uuid.Must(uuid.NewV7())`. The invite token is 32 random bytes, base64url; store `sha256(token)`.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(tenancy): people, workspaces, memberships and invites`.

### Task 5: Action layer and Activity

**Files:**
- Create: `internal/actions/actions.go`, `internal/activity/activity.go`
- Test: `internal/actions/actions_test.go`, `internal/activity/activity_test.go`

**Interfaces:**
- Consumes: `tenancy.Role`, `dbtest.New`.
- Produces:
  - **Risk tiers** (spec 5.10): `type Risk int` with `RiskSafe, RiskLow, RiskMedium, RiskHigh, RiskNeverAI`.
  - **Actors:** `type ActorKind string` with `ActorPerson="person"`, `ActorAssistant="assistant"`, `ActorMCP="mcp"`, `ActorGitHub="github"`, `ActorSystem="system"`. `type Actor{Kind ActorKind; UserID uuid.UUID; Label string; Role tenancy.Role; InstanceAdmin bool}`.
  - **Definition:** `type Definition{Name string; Risk Risk; MinRole tenancy.Role; InstanceLevel bool; Run func(ctx context.Context, tx pgx.Tx, c Call) (Result, error)}`.
  - **Call and result:** `type Call{Actor Actor; WorkspaceID uuid.UUID; Input json.RawMessage}` and `type Result{Output any; Activity activity.Entry}`.
  - **Registry:** `actions.NewRegistry(pool) *Registry`; `(*Registry).Register(Definition)` panics on a duplicate name; `(*Registry).Execute(ctx, name string, c Call) (any, error)`.
  - **Errors:** `ErrUnknownAction`, `ErrForbidden`, `ErrNeedsApproval`.
  - **Activity:**
    - `activity.Entry{WorkspaceID *uuid.UUID; ActorKind, ActorLabel string; ActorID *uuid.UUID; Action, TargetKind, TargetID, Summary, Tag string; Detail map[string]any}`
    - `activity.Insert(ctx, q db.Querier, e Entry) error`
    - `activity.List(ctx, q db.Querier, wsID uuid.UUID, f Filter) ([]Row, error)` with `Filter{ActorKind string; Limit int /*default 100, max 500*/; Before int64 /*id cursor*/}`. `Row` embeds `Entry` and adds `ID int64` and `At time.Time`.
- **Execute rules, in this order:**
  1. Unknown name gives `ErrUnknownAction`.
  2. `InstanceLevel` actions require `Actor.InstanceAdmin`.
  3. Workspace actions require `Actor.Role.AtLeast(MinRole)`; otherwise `ErrForbidden`.
  4. A non-person actor with `Risk > RiskSafe` gets `ErrNeedsApproval`. The approvals queue arrives in a later phase; Phase 1 only refuses.
  5. Begin a transaction, `Run`, `activity.Insert(result.Activity)` with the actor fields filled in by Execute, commit. If `Run` errors, roll back and write nothing.

- [ ] **Step 1: Write the failing tests.**
  - `TestExecute_UnknownAction`
  - `TestExecute_RoleTooLow`: viewer on a `MinRole: RoleAdmin` action gives `ErrForbidden`, and Activity stays empty.
  - `TestExecute_AssistantNeedsApprovalAboveSafe`
  - `TestExecute_InstanceLevelRequiresInstanceAdmin`
  - `TestExecute_WritesActivityInSameTx`: success gives one Activity row with `actor_label` set.
  - `TestExecute_RunErrorRollsBack`: `Run` inserts a workspace and then errors; no workspace row and no Activity row remain.
  - `TestActivityList_ScopedAndFiltered`: rows from workspace B never appear in A's list; `ActorKind` filter works; `Limit` is capped at 500.
- [ ] **Step 2:** Run `go test ./internal/actions/ ./internal/activity/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(actions): single write path with risk tiers and Activity`.

### Task 6: Auth (passwords, sessions, TOTP, login limiter, first-time setup)

**Files:**
- Create: `internal/auth/password.go`, `sessions.go`, `totp.go`, `limiter.go`, `setup.go`
- Test: `internal/auth/*_test.go`

**Interfaces:**
- Consumes: `tenancy.Store`, `actions.Registry`, `secrets.Box`, `dbtest.New`.
- Produces:
  - **Passwords:** `auth.HashPassword(pw string) (string, error)` with argon2id `m=64MiB, t=3, p=2, keyLen=32` and a 16-byte salt, PHC string format. `auth.VerifyPassword(hash, pw string) (bool, error)`. `auth.ValidatePassword(pw string) error`: minimum 12 characters; the message reads "Use at least 12 characters. A short sentence works well."
  - **Sessions:** `auth.NewSessions(pool) *Sessions`, with methods:
    - `Create(ctx, userID uuid.UUID, mfaPassed bool) (token string, err error)`: 32 random bytes, base64url; stores the sha256; expires in 14 days.
    - `Lookup(ctx, token) (Session, error)`, where `Session{UserID uuid.UUID; MFAPassed bool; ExpiresAt time.Time}`.
    - `MarkMFA(ctx, token) error` and `Delete(ctx, token) error`.
    - Constant `CookieName = "stackstead_session"`.
  - **TOTP:** `auth.NewTOTP(box, pool) *TOTP`, with `Begin(ctx, userID, email) (otpauthURL string, err error)` (stores the sealed secret, `totp_enabled=false`), `Confirm(ctx, userID, code string) error` (sets `totp_enabled=true`) and `Verify(ctx, userID, code string) (bool, error)` (±1 step skew).
  - **Login limiter:** `auth.NewLimiter(max int, window time.Duration, now func() time.Time) *Limiter`, with `Allow(key string) bool` and `Fail(key string)`. Key = `lower(email)+"|"+ip`; max 5 per 15 min.
  - **Setup:** `auth.NewSetup(pool, store, now) *Setup`, with:
    - `EnsureToken(ctx) (token string, needed bool, err error)`: when no users exist, generate a token, write it to `<DataDir>/setup-token` (0600), and log `First-time setup: open <PublicURL>/setup?token=<token>`. It reuses an existing file on restart, and `Complete` deletes the file. `brain setup-link` prints the URL so the installer can show it.
    - `Complete(ctx, token, email, password, workspaceName string) (tenancy.User, tenancy.Workspace, error)`: in one transaction, create the instance-admin user, the workspace, the owner membership, set `instance.setup_completed_at`, and write Activity "Instance set up".
    - Errors `ErrSetupDone` and `ErrSetupToken`.

- [ ] **Step 1: Write the failing tests.**
  - `TestHashVerify_RoundTripAndWrongPassword`
  - `TestValidatePassword_Min12`
  - `TestSessions_LookupExpired` (set `expires_at` in the past via SQL; expect an error)
  - `TestSessions_StoredHashed` (no row contains the raw token)
  - `TestTOTP_BeginConfirmVerify` (generate a code with `totp.GenerateCode`)
  - `TestTOTP_SecretSealedAtRest` (the column bytes do not contain the base32 secret)
  - `TestLimiter_FiveFailuresBlocksThenWindowResets` (fake `now`)
  - `TestSetup_WrongTokenRejected` (`ErrSetupToken`, no user created)
  - `TestSetup_SecondCallRejected` (`ErrSetupDone`)
  - `TestSetup_CreatesAdminWorkspaceOwnerAndActivity`
- [ ] **Step 2:** Run `go test ./internal/auth/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement with `golang.org/x/crypto/argon2`, `github.com/pquerna/otp/totp` and `crypto/subtle` for comparisons.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(auth): argon2id passwords, sessions, TOTP, login limiter, first-time setup`.

### Task 7: HTTP API core (router, errors, middleware, auth and workspace endpoints)

**Files:**
- Create: `internal/api/router.go`, `errors.go`, `middleware.go`, `auth_handlers.go`, `workspace_handlers.go`, `activity_handlers.go`
- Test: `internal/api/*_test.go`

**Interfaces:**
- Consumes: `auth.*`, `tenancy.Store`, `actions.Registry`, `activity.List`.
- Produces:
  - `api.Deps{Pool; Store *tenancy.Store; Sessions *auth.Sessions; TOTP *auth.TOTP; Limiter *auth.Limiter; Setup *auth.Setup; Actions *actions.Registry; Secure bool; Now func() time.Time}`.
  - `api.NewRouter(d Deps) *http.ServeMux` (Go 1.22+ patterns). Later tasks add routes via `api.Mount(mux, ...)` functions in their own files.
- **Error JSON:** `{"error":{"code":"<snake>","message":"<plain words>","detail":"<optional>"}}`.

  | Code | Status |
  |---|---|
  | `not_found` | 404 |
  | `forbidden` | 403 |
  | `needs_approval` | 409 |
  | `invalid` | 422 |
  | `rate_limited` | 429 |
  | `unauthenticated` | 401 |
  | `setup_done` | 409 |
  | `internal` | 500, message "Something went wrong on the control server. It has been logged.", with no detail |

  `api.WriteError(w, err)` maps known errors; unknown errors are logged with a request id and returned as `internal`.
- **Middleware:**
  - `RequireSession`: cookie to `Session`; rejects sessions with `MFAPassed=false` unless the route is on the 2FA allow-list.
  - `RequireWorkspace`: reads path value `{ws}` and loads the membership. Non-members get **404 `not_found`**. Puts `actions.Actor{Kind: ActorPerson, ...}` in the context.
  - `RequireInstanceAdmin`.
- **Routes:**

  | Route | Behaviour |
  |---|---|
  | `GET /api/v1/setup/status` | `{"needed":bool}` |
  | `POST /api/v1/setup` | `{token,email,password,workspaceName}` gives 201 and sets the session cookie |
  | `POST /api/v1/auth/login` | `{email,password}` gives `{"mfa_required":bool}` and sets the cookie (session `mfa_passed=!totp_enabled`) |
  | `POST /api/v1/auth/2fa` | `{code}` marks MFA |
  | `POST /api/v1/auth/logout` | |
  | `GET /api/v1/me` | `{"user":{id,email,instanceAdmin,totpEnabled},"workspaces":[{id,name,role}]}` |
  | `POST /api/v1/me/2fa/begin` | gives `{otpauthUrl}` |
  | `POST /api/v1/me/2fa/confirm` | `{code}` |
  | `GET /api/v1/admin/workspaces` | instance admin only |
  | `POST /api/v1/admin/workspaces` | action `workspace.create` (InstanceLevel, RiskNeverAI) with input `{name, ownerEmail}`. Creates the workspace and an owner invite; returns `{workspace, inviteUrl}`. The creating admin is **not** added as a member. |
  | `POST /api/v1/workspaces/{ws}/invites` | action `member.invite` (MinRole admin, RiskNeverAI) with input `{email, role}`; returns `{inviteUrl}` |
  | `POST /api/v1/invites/accept` | `{token,password}` |
  | `GET /api/v1/workspaces/{ws}/activity?actor=&before=&limit=` | |

  Invite URL format: `<PublicURL>/invite/<token>`.
- **Login failures:** always return 401 with message "That email and password don't match. Check for typos, or ask your workspace owner to reset access." Never reveal whether the email exists. Feed `Limiter`; when blocked, return 429 "Too many attempts. Wait 15 minutes, then try again."

- [ ] **Step 1: Write the failing tests** (`httptest`, real database via `dbtest`):
  - `TestSetupFlow_StatusThenComplete`
  - `TestLogin_WrongPasswordGeneric401`
  - `TestLogin_LockoutAfterFive`
  - `TestLogin_With2FARequiresCode`: `/api/v1/me` returns 401 until `/auth/2fa` succeeds.
  - `TestWorkspaceRoute_NonMember404`
  - `TestAdminWorkspaces_NonAdmin403`
  - `TestAdminCreateWorkspace_AdminNotMemberAndInviteWorks`: the admin's `/me` does not list the new workspace; accepting the invite makes the invitee the owner.
  - `TestActivity_ListsOwnWorkspaceOnly`
  - `TestErrors_InternalHidesDetail`
- [ ] **Step 2:** Run `go test ./internal/api/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. Register `workspace.create` and `member.invite` in `internal/api/actions_tenancy.go` through `actions.Registry`, with Activity summaries "Created workspace Okafor Bakeries" and "Invited chidi@... as Viewer".
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(api): auth, setup, workspaces, invites and Activity endpoints`.

### Task 8: Internal CA and helper certificates

**Files:**
- Create: `internal/pki/ca.go`
- Test: `internal/pki/ca_test.go`

**Interfaces:**
- Consumes: `secrets.Box`, the `instance` table.
- Produces:
  - `pki.LoadOrCreateCA(ctx, pool, box) (*CA, error)`: ECDSA P-256, valid 10 years, CN "Stackstead internal CA". Stores the PEM certificate and the sealed key (aad `"ca-key"`) in `instance`.
  - `(*CA).Fingerprint() string`: lowercase hex SHA-256 of the CA certificate DER.
  - `(*CA).CertPEM() []byte`
  - `(*CA).SignHelperCSR(csrPEM []byte, serverID uuid.UUID, validFor time.Duration) (certPEM []byte, serial string, err error)`: CN `helper:<serverID>`, ExtKeyUsage ClientAuth, ignores CSR-requested names.
  - `(*CA).HelperPortTLS(hosts []string) (*tls.Config, error)`: issues a server certificate for those hosts (and IPs), sets `ClientAuth: tls.VerifyClientCertIfGiven` and `ClientCAs` = CA, minimum TLS 1.3.
  - `pki.ServerIDFromCert(c *x509.Certificate) (uuid.UUID, error)`.

- [ ] **Step 1: Write the failing tests.**
  - `TestCA_PersistsAcrossLoads` (same fingerprint)
  - `TestCA_KeySealed` (`ca_key_sealed` does not start with `-----BEGIN`)
  - `TestSignHelperCSR_CNAndClientAuth`
  - `TestSignHelperCSR_IgnoresRequestedSANs`
  - `TestHelperPortTLS_AcceptsSignedClientRejectsForeign`: an in-process TLS handshake with a client certificate signed by another CA leaves `PeerCertificates` unverified (`VerifiedChains` empty).
- [ ] **Step 2:** Run `go test ./internal/pki/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement with stdlib `crypto/x509` and `crypto/ecdsa`. Serial numbers are 128-bit random.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(pki): internal CA, helper certificates, helper-port TLS`.

### Task 9: Helper protocol package

**Files:**
- Create: `proto/proto.go`
- Test: `proto/proto_test.go`

**Interfaces:**
- Produces (package `proto`, imported as `github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto`):
  - `const Version = 1`
  - `type Envelope{V int \`json:"v"\`; Type string \`json:"type"\`; Body json.RawMessage \`json:"body"\`}`
  - Message type constants: `TypeHello="hello"`, `TypeWelcome="welcome"`, `TypeMetrics="metrics"`, `TypePing="ping"`, `TypePong="pong"`, `TypeBye="bye"`.
  - `type Hello{AgentVersion, Hostname, OS, OSVersion, Arch string; CPUCount int; MemTotalBytes, DiskTotalBytes uint64}`
  - `type Welcome{ServerID string; MetricsIntervalSec int}`
  - `type Metrics{At time.Time; CPUPct float64; MemUsedBytes, DiskUsedBytes uint64; Load1, Load5, Load15 float64; NetRxBps, NetTxBps uint64}`
  - `type Bye{Reason string}` (e.g. `"server removed"`)
  - Join messages: `type JoinRequest{Code string; CSRPEM string; Hello Hello}` and `type JoinResponse{ServerID, CertPEM, CAPEM, ConnectURL string}`
  - `proto.Encode(typ string, body any) ([]byte, error)` and `proto.Decode(b []byte) (Envelope, error)`
  - `proto.ErrUnsupportedVersion` when `V != Version`. Unknown `Type` values decode fine; receivers ignore them for forward compatibility.

- [ ] **Step 1: Write the failing tests.** `TestEncodeDecode_RoundTrip` (each type), `TestDecode_RejectsOtherVersion`, `TestDecode_UnknownTypeIsNotAnError`.
- [ ] **Step 2:** Run `go test ./proto/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(proto): versioned brain-helper message envelope`.

### Task 10: Servers store, join codes and the join endpoint

**Files:**
- Create: `internal/servers/store.go`, `internal/servers/actions.go`, `internal/fleet/join.go`
- Test: `internal/servers/store_test.go`, `internal/fleet/join_test.go`

**Interfaces:**
- Consumes: `actions.Registry`, `pki.CA`, `proto.JoinRequest/JoinResponse`, `config.Config.HelperPublicURL`.
- Produces:
  - **Types:** `servers.Server{ID, WorkspaceID uuid.UUID; Name, Hostname, OS, OSVersion, Arch, AgentVersion string; CPUCount int; MemTotalBytes, DiskTotalBytes int64; LastSeenAt *time.Time; CreatedAt time.Time; RemovedAt *time.Time; CertSerial string}`.
  - **Store** `servers.NewStore(pool) *Store`:
    - `List(ctx, wsID) ([]Server, error)` (excludes removed)
    - `Get(ctx, wsID, id uuid.UUID) (Server, error)`
    - `GetAny(ctx, id) (Server, error)` (fleet use only, unscoped)
    - `ApplyHello(ctx, id, proto.Hello, now time.Time) error`
    - `Touch(ctx, id, now) error`
  - **Actions:**

    | Action | Risk | Min role | Input | Output |
    |---|---|---|---|---|
    | `server.join_code.create` | `RiskNeverAI` | admin | `{name}` | `{code, expiresAt, command}` |
    | `server.rename` | `RiskLow` | admin | `{serverId, name}` | |
    | `server.remove` | `RiskHigh` | owner | `{serverId}` | sets `removed_at`; Activity "Removed server edge-01. Its helper can no longer connect. The machine itself was not deleted at the provider." |

    - The join code is 8 characters from `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, shown as `XXXX-XXXX`. It is stored hashed and expires in 1 h.
    - The command is exactly: `curl -fsSL <PublicURL>/install.sh | sudo sh -s -- --control <HelperPublicURL> --join <CODE> --ca-sha256 <fingerprint>`.
  - **Join endpoint:** `fleet.JoinHandler(d FleetDeps) http.Handler`, served on the helper port at `POST /join`. In one transaction it:
    1. validates the unused, unexpired code (otherwise 422 with message "This join code was already used or has expired. Create a new one in Servers, Add server.");
    2. creates the server row (name from the code, facts from the hello);
    3. signs the CSR for 90 days and stores `cert_serial`;
    4. marks the code used;
    5. writes Activity "Server <name> joined" with `actor_kind="system"`, label "Helper on <hostname>".

    It returns a `JoinResponse` whose `ConnectURL` is `<HelperPublicURL>/connect` with scheme `wss`.

- [ ] **Step 1: Write the failing tests.**
  - `TestJoinCode_FormatAndHashedAtRest`
  - `TestJoinCode_CommandContainsFingerprintAndControl`
  - `TestJoin_HappyPath_CreatesServerAndActivity`
  - `TestJoin_CodeReuseRejected`
  - `TestJoin_ExpiredCodeRejected`
  - `TestServersList_ScopedToWorkspace`
  - `TestServerRemove_OwnerOnly` (admin gets `ErrForbidden`)
- [ ] **Step 2:** Run `go test ./internal/servers/ ./internal/fleet/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. Register the server actions from `servers.RegisterActions(reg *actions.Registry, d servers.ActionDeps)`, where `ActionDeps{Store *Store; CA *pki.CA; PublicURL, HelperPublicURL string; OnRemove func(serverID uuid.UUID)}`. `OnRemove` is called after the remove transaction commits; it is wired to `Hub.Disconnect` in Task 14.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(fleet): join codes and helper join endpoint`.

### Task 11: Helper connection hub, status and metrics ingest

**Files:**
- Create: `internal/fleet/hub.go`, `internal/fleet/status.go`, `internal/metrics/ingest.go`
- Test: `internal/fleet/hub_test.go`, `internal/fleet/status_test.go`

**Interfaces:**
- Consumes: `servers.Store`, `pki.ServerIDFromCert`, `proto.*`, `github.com/coder/websocket`.
- Produces:
  - `metrics.Insert(ctx, q, serverID uuid.UUID, m proto.Metrics) error` (`on conflict do nothing`).
  - `fleet.NewHub(d FleetDeps) *Hub`, where `FleetDeps{Pool; Servers *servers.Store; CA *pki.CA; Now func() time.Time; MetricsInterval time.Duration /*15s*/}`.
  - `(*Hub).ConnectHandler() http.Handler`, on `GET /connect` on the helper port. It:
    - requires a verified client certificate;
    - looks up the server id from the certificate; the server must exist, not be removed, and have a matching `cert_serial` (otherwise 403 and the hub sends `Bye{"server removed"}` if already connected);
    - accepts the WebSocket and reads `Hello`, then `ApplyHello`;
    - sends `Welcome{ServerID, MetricsIntervalSec: 15}`;
    - loops: `Metrics` triggers `metrics.Insert` plus `Touch`; `Ping` gets a `Pong`;
    - keeps at most one live connection per server, so a newer connection closes the older one.
  - `(*Hub).Disconnect(serverID uuid.UUID)` sends `Bye{"server removed"}` and closes the socket. It is passed as `servers.ActionDeps.OnRemove` (Task 10).
  - Status:
    - `fleet.StatusOf(s servers.Server, now time.Time) Status`, where `Status` is a string type with values `"waiting"` (never seen), `"online"` (seen ≤ 45 s ago) and `"offline"`.
    - `fleet.StatusSentence(s, now) string`, written per spec section 7:
      - online: "Online. The helper checked in 3 s ago."
      - offline: "Not reporting since 14:02 (4 min). Apps on it may still be running. Check that the server is on and can reach the control server."
      - waiting: "Waiting for this server to call in. Run the join command on it."

- [ ] **Step 1: Write the failing tests** (in-process: `httptest.NewUnstartedServer` with `HelperPortTLS`, and a client using a certificate from `SignHelperCSR`):
  - `TestConnect_NoClientCert403`
  - `TestConnect_RemovedServer403`
  - `TestConnect_HelloUpdatesFactsAndWelcomeSent`
  - `TestConnect_MetricsStored`
  - `TestConnect_SecondConnectionReplacesFirst`
  - `TestStatus_Transitions` (fake now: never, then online at +10 s, then offline at +46 s)
  - `TestStatusSentence_NoEmDash`
- [ ] **Step 2:** Run `go test ./internal/fleet/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(fleet): helper connection hub, status and metrics ingest`.

### Task 12: Metrics range queries, server API and retention

**Files:**
- Create: `internal/metrics/query.go`, `internal/metrics/prune.go`, `internal/api/server_handlers.go`
- Test: `internal/metrics/query_test.go`, `internal/api/server_handlers_test.go`

**Interfaces:**
- Consumes: `servers.Store`, `fleet.StatusOf/StatusSentence`, `actions.Registry`.
- Produces:
  - `metrics.ParseRange(s string) (Range, error)` for `1h|6h|24h|7d|30d`, where `Range{Points int; Step time.Duration}` takes the values in Global Constraints.
  - `metrics.Query(ctx, q, serverID uuid.UUID, r Range, now time.Time) (Series, error)`:
    - `Series{Times []time.Time; CPUPct, MemUsedBytes, DiskUsedBytes, Load1, NetRxBps, NetTxBps []*float64}`;
    - exactly `r.Points` entries, oldest first;
    - each point is the average over its `date_bin(step, at, epoch)` bucket;
    - empty buckets are `nil`.
  - `metrics.Prune(ctx, q, olderThan time.Time) (int64, error)`, run hourly by the brain with `now-30d`.
  - **Routes:**
    - `GET /api/v1/workspaces/{ws}/servers` returns `[{...server, status, statusSentence, latest:{cpuPct, memUsedBytes, diskUsedBytes, load1}}]`.
    - `GET .../servers/{id}`
    - `GET .../servers/{id}/metrics?range=24h`
    - `POST .../servers/join-codes`, which runs action `server.join_code.create`.
    - `PATCH .../servers/{id}`, which runs action `server.rename`.
    - `DELETE .../servers/{id}`, which runs action `server.remove`.

- [ ] **Step 1: Write the failing tests.**
  - `TestParseRange_AllFiveAndInvalid`
  - `TestQuery_ExactPointCountAndGapsAreNil`: insert samples into only half the buckets.
  - `TestQuery_AveragesWithinBucket`
  - `TestPrune_DeletesOnlyOlder`
  - `TestServerAPI_OtherWorkspace404`
  - `TestServerAPI_ListIncludesStatusSentence`
  - `TestServerAPI_ViewerCannotCreateJoinCode403`
- [ ] **Step 2:** Run `go test ./internal/metrics/ ./internal/api/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. Generate buckets with `generate_series` left-joined to the averaged `date_bin` buckets.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(metrics): range queries with gaps, retention, server API`.

### Task 13: Helper binary (join, run loop, system collector)

**Files:**
- Create: `internal/agent/join.go`, `run.go`, `collector.go`, `state.go`; modify `cmd/agent/main.go`
- Test: `internal/agent/agent_test.go`

**Interfaces:**
- Consumes: `proto.*`, the helper port from Tasks 10 and 11.
- Produces:
  - **State:** `agent.State{ControlURL, ServerID string}`, saved as `<stateDir>/state.json` along with `agent.key` (0600), `agent.crt` and `ca.crt`. Default state directory `/var/lib/stackstead-agent`.
  - **Collector:** `agent.Collector` interface `{ Hello() (proto.Hello, error); Sample(ctx context.Context) (proto.Metrics, error) }`. `agent.NewSystemCollector(diskPath string) Collector` uses gopsutil v4: `cpu.Percent` over 1 s, `mem.VirtualMemory`, `disk.Usage(diskPath)`, `load.Avg`, and `net.IOCounters` rate computed between samples.
  - **Join:** `agent.Join(ctx, JoinOptions{ControlURL, Code, CASHA256, CAFile, StateDir string; Collector Collector}) error`.
    - Reads `CAFile` (the PEM the install script fetched from `<PublicURL>/ca.pem`) and refuses unless `sha256(DER) == CASHA256`, with the message "The control server's certificate does not match the join command. Copy the command again from Servers, Add server."
    - Generates an ECDSA P-256 key and a CSR, then POSTs `JoinRequest` to `<ControlURL>/join`.
    - **Standard TLS verification:** `RootCAs` = that CA only; `ServerName` = the host of `ControlURL`; minimum TLS 1.3. **Never** `InsecureSkipVerify`. CI greps the module for `InsecureSkipVerify` and fails if it appears outside `_test.go`.
    - Saves the state files.
    - On a 422 it returns an error carrying the server's plain message.
  - **Run:** `agent.Run(ctx, RunOptions{StateDir string; Collector Collector; Backoff func(attempt int) time.Duration}) error`.
    - Loads the state, dials `ConnectURL` with the client certificate and the CA pool, sends `Hello`, then reads `Welcome` for the interval.
    - Ticks `Sample` and `Metrics`, and sends `Ping` every 30 s.
    - On disconnect it reconnects with backoff. The default is 1 s doubling to 60 s with ±20% jitter, and it resets after 60 s connected.
    - **Keeps working offline** (spec 5.3): while disconnected, samples go into an in-memory ring buffer of the last 240 samples (1 h at 15 s). The buffer is sent oldest-first after `Welcome` on reconnect. The hub's `on conflict do nothing` makes resends harmless.
    - On `Bye` it logs the reason and exits 0 without retrying.
    - It returns when `ctx` is done.
  - **CLI:** `agent join --control URL --join CODE --ca-sha256 FP --ca-file PATH [--state DIR]` and `agent run [--state DIR]`.

- [ ] **Step 1: Write the failing tests.** These run the in-process brain helper port from Tasks 10 and 11 against `dbtest` with a `fakeCollector`.
  - `TestJoin_WrongFingerprintRefusesBeforeSendingCode`: the server-side handler records no request.
  - `TestJoin_WrongHostnameFailsTLS`: the helper-port certificate is issued for `control.test`, the agent dials `127.0.0.1`, and join fails with a TLS error.
  - `TestJoin_SavesStateFiles`
  - `TestRun_SendsHelloAndMetrics`: within 2 s with a 100 ms test interval, at least 3 metric rows exist.
  - `TestRun_ReconnectsAfterServerRestart`: close and restart the listener on the same address; rows resume; still exactly one server row.
  - `TestRun_BufferedSamplesFlushedAfterReconnect`: samples taken while the listener is down appear in `server_metrics` with their original timestamps.
  - `TestRun_ByeStopsWithoutRetry`
  - `TestDefaultBackoff_BoundsAndJitter`: attempt 0 is in [0.8 s, 1.2 s]; attempt 10 is ≤ 72 s.
- [ ] **Step 2:** Run `go test ./internal/agent/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. The tests inject the interval through `Welcome`: in tests the hub is built with `MetricsInterval: 100*time.Millisecond`, and `Welcome` carries milliseconds via an extra field `MetricsIntervalMs` added to `proto.Welcome`. Update Task 9's test to cover it.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(agent): helper join with pinned CA, run loop, system collector`.

### Task 14: Install script, helper downloads, brain wiring

**Files:**
- Create: `internal/install/install.sh` (template), `internal/install/handler.go`; modify `cmd/brain/main.go` (subcommands `serve` and `migrate`)
- Test: `internal/install/handler_test.go`, `cmd/brain/serve_test.go`

**Interfaces:**
- Consumes: everything above.
- Produces:
  - **Install routes:** `install.Handler(publicURL, dataDir string, ca *pki.CA) http.Handler` serves:
    - `GET /install.sh`;
    - `GET /ca.pem` (the internal CA certificate; public, so serving it is safe);
    - `GET /downloads/agent/linux/{arch}` (`amd64|arm64`, read from `<dataDir>/downloads/agent-linux-<arch>`; 404 with a plain message if missing).

    The script downloads `ca.pem` into `/var/lib/stackstead-agent/ca.crt` and passes `--ca-file` to `join`.
  - **The install script:**
    - `set -eu`;
    - requires root;
    - reads `/etc/os-release` and accepts only `ID=ubuntu VERSION_ID=26.04|24.04` or `ID=debian VERSION_ID=13|12`; otherwise prints "This server runs <PRETTY_NAME>. Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12." and exits 1;
    - maps `uname -m` `x86_64|aarch64` to `amd64|arm64`;
    - downloads the binary to `/usr/local/bin/stackstead-agent` (0755);
    - runs `stackstead-agent join "$@"`;
    - writes the systemd unit `/etc/systemd/system/stackstead-agent.service` (`ExecStart=/usr/local/bin/stackstead-agent run`, `Restart=always`, `RestartSec=5`);
    - runs `systemctl enable --now stackstead-agent`;
    - prints "Connected. This server now appears in your dashboard."
    - Docker installation is **not** in Phase 1; it arrives in Phase 2.
  - **`brain serve`:**
    1. `config.Load`, then the secrets key at `<DataDir>/master.key`, then `db.Open` and `Migrate`.
    2. `LoadOrCreateCA`, then `Setup.EnsureToken`, which logs the setup URL if needed.
    3. Starts the HTTP server: API, install handler and embedded web (Task 15).
    4. Starts the helper-port server with `HelperPortTLS(hosts from HelperPublicURL)` serving `/join` and `/connect`.
    5. Starts the hourly `metrics.Prune`.
    6. Shuts down gracefully on SIGINT/SIGTERM with a 10 s timeout.
  - **`brain migrate`** runs migrations and exits.
  - **`make release-agents`** cross-compiles `cmd/agent` for `linux/amd64` and `linux/arm64` into `$(STACKSTEAD_DATA_DIR)/downloads/`.

- [ ] **Step 1: Write the failing tests.**
  - `TestInstallScript_RefusesUnsupportedOSMessage`: render the template; assert it contains the exact supported-list sentence and no `--no-verify` or `curl -k`.
  - `TestDownloads_UnknownArch404`
  - `TestServe_StartsBothListenersAndShutsDown`: start with random ports against `dbtest`; GET `/api/v1/setup/status` returns 200; a TLS dial to the helper port succeeds; cancel the context and both servers stop within 10 s.
- [ ] **Step 2:** Run `go test ./internal/install/ ./cmd/brain/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. Embed the script with `//go:embed install.sh` and render it with `text/template` (`{{.PublicURL}}`).
- [ ] **Step 4:** Run the tests, then `shellcheck internal/install/install.sh` (CI). Expected: PASS.
- [ ] **Step 5:** Commit: `feat(brain): serve and migrate commands, install script and helper downloads`.

### Task 15: Dashboard scaffold, design tokens, API client, embedding

**Files:**
- Create: `web/` (Vite React TS), `web/embed.go` (package `web`, `//go:embed dist`), `web/src/brand.ts`, `web/src/api/client.ts`, `web/src/api/types.ts`, `web/src/ui/{Status,Verdict,Facts,Card,Table,Tabs,RangeSelector,Chart,Meter,Empty}.tsx`, `web/src/styles.css`, `docs/decisions/0004-dashboard-toolchain.md`
- Test: `web/src/ui/*.test.tsx`, `web/src/api/client.test.ts`

**Interfaces:**
- Consumes: the API from Tasks 7 and 12.
- Produces:
  - **Embedding:** `web.Handler() http.Handler` serves `dist` with SPA fallback to `index.html` for non-`/api` paths. It is wired into `brain serve`.
  - `brand.ts`: `export const PRODUCT_NAME = "Stackstead"` (placeholder; the only place the name appears).
  - **API client:** `client.ts`: `api<T>(path: string, init?: RequestInit): Promise<T>` (credentials `include`, JSON). It throws `ApiError {code: string; message: string; detail?: string; status: number}`.
  - **UI components**, ported from `docs/prototype/demo-v2/js/ui.js` with the same tokens: zinc neutrals, one cobalt accent, Geist/Geist Mono, 8 px radius.
    - `<Status tone="ok|warn|err|idle|run" label />` (dot plus word)
    - `<Verdict tone>{children}</Verdict>`
    - `<Facts items={[label, node][]} />`
    - `<Card title hint actions>`
    - `<Table>` (TanStack Table; empty, loading and failed states)
    - `<RangeSelector value onChange />` (`1h|6h|24h|7d|30d`)
    - `<Chart series={{name, values: (number|null)[]}[]} labels unit max threshold />`: SVG; **null values break the line** (gap); hover tooltip.
    - `<Meter pct warnAt errAt />`
    - `<Empty icon title text action />`
  - `vite.config.ts` proxies `/api` to `http://localhost:8080` in dev.

- [ ] **Step 1:** Scaffold with `npm create vite@latest web -- --template react-ts`. Add `tailwindcss @tailwindcss/vite @tanstack/react-router @tanstack/react-query @tanstack/react-table @phosphor-icons/react`; dev dependencies `vitest @testing-library/react @testing-library/user-event jsdom @biomejs/biome`. Fill decision record 0004 (TypeScript version chosen and why).
- [ ] **Step 2: Write the failing tests.**
  - `Chart.test.tsx` "renders a gap for null values": the polyline is split into two paths when `values=[1,2,null,4]`.
  - `Status.test.tsx` "always renders the word".
  - `client.test.ts` "throws ApiError with message from error body".
- [ ] **Step 3:** Run `npm --prefix web exec vitest run`. Expected: FAIL.
- [ ] **Step 4:** Implement the components and the client. Implement `web.Handler` and `go:embed`. `make build` runs `npm --prefix web ci && npm --prefix web run build` before `go build`.
- [ ] **Step 5:** Run the web tests and `go test ./web/`. `TestHandler_SPAFallback` (`/servers/x` returns index.html; `/api/nope` is not handled by the web handler). Expected: PASS.
- [ ] **Step 6:** Commit: `feat(web): dashboard scaffold, design tokens, API client, embedding`.

### Task 16: Dashboard screens (setup, sign-in, 2FA, invite)

**Files:**
- Create: `web/src/routes/{__root,setup,login,login.2fa,invite.$token}.tsx`, `web/src/auth/useMe.ts`
- Test: `web/src/routes/*.test.tsx`

**Interfaces:**
- Consumes: `api`, `ApiError`, the Task 7 endpoints.
- Produces:
  - `useMe(): {data?: Me; isLoading; error}` (TanStack Query key `["me"]`).
  - **Root guard:** with no session, redirect to `/login`; if `GET /setup/status` reports `needed`, redirect to `/setup`.
- **Copy (exact):**
  - Setup title: "Set up your control server"; help line: "Paste the setup link from the control server's log. This page only works once."
  - Login error: show `ApiError.message`.
  - 2FA prompt: "Enter the 6-digit code from your authenticator app."
  - Invite: "You've been invited to <workspace> as <role>. Choose a password to continue."

- [ ] **Step 1: Write the failing tests** (MSW or a fetch mock):
  - "setup submits token from query string"
  - "login shows server message on 401"
  - "login with mfa_required navigates to 2FA"
  - "invite shows workspace and role"
- [ ] **Step 2:** Run `npm --prefix web exec vitest run`. Expected: FAIL.
- [ ] **Step 3:** Implement with TanStack Router file routes.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(web): setup, sign-in, 2FA and invite screens`.

### Task 17: Dashboard screens (shell, servers, server overview, Activity, admin, 2FA settings)

**Files:**
- Create: `web/src/shell/{Sidebar,Topbar,WorkspaceSwitcher}.tsx`, `web/src/routes/{w.$ws.index,w.$ws.servers.index,w.$ws.servers.$id,w.$ws.activity,w.$ws.settings.security,admin.workspaces}.tsx`, `web/src/servers/AddServerDialog.tsx`
- Test: `web/src/**/*.test.tsx`

**Interfaces:**
- Consumes: the Task 12 server API, the Task 7 Activity and admin APIs, and the Task 15 UI.
- Produces:
  - **Sidebar.** Same groups as `demo-v2`. Phase 1 enables Home, Servers, Activity and Settings. Entries for later phases are **not shown**: an entry that leads nowhere would break "every collection state is designed".
  - **Instance admin.** When `me.user.instanceAdmin`, an "Instance" section shows **Workspaces** (`/admin/workspaces`).
- **Screens:**
  - **Home** (`/w/$ws`):
    - verdict, e.g. "All 2 servers are online." or "1 of 2 servers is not reporting.";
    - a servers table with Status, CPU, Memory and Disk meters;
    - the latest 5 Activity rows.
  - **Servers** (`/w/$ws/servers`):
    - table with Name, Status, Size (`cpu, RAM, disk`), CPU %, Memory %, Disk %, Helper version and Last seen;
    - an "Add server" button (hidden for viewers) that opens `AddServerDialog`.
    - `AddServerDialog`: name input, then the command in a copy box with the expiry time. It polls the servers list every 3 s and shows "Connected" when a server with that name appears.
  - **Server overview** (`/w/$ws/servers/$id`):
    - header and facts (OS, size, IP if known, uptime, load, helper);
    - verdict from `statusSentence`;
    - a range selector;
    - 2-column charts for CPU %, Memory %, Disk % (with threshold 85) and Network in/out;
    - Rename and Remove (owner only) under a "Danger zone" card. Remove requires typing the server name, and the confirm copy is the Activity sentence from Task 10.
  - **Activity** (`/w/$ws/activity`): actor filter chips (Everything, People, Scheduled) and a table.
  - **Settings, Security** (`/w/$ws/settings/security`): enable 2FA (QR from the otpauth URL rendered with a QR library added `@latest`, then a code confirm).
  - **Admin, Workspaces:** a table (Name, Owners, Servers) and "New workspace" (name plus owner email, then the invite link shown once with a copy button).
- **Collection states.** Every table implements loading (skeleton), empty ("No servers yet. Add one with a single command." plus an Add server action), failed (message plus Retry) and populated.

- [ ] **Step 1: Write the failing tests.**
  - "viewer does not see Add server"
  - "server chart range change refetches with range param"
  - "empty servers list shows add action"
  - "remove requires typing name"
  - "admin sees Instance section; non-admin does not"
  - "workspace switcher lists memberships only"
- [ ] **Step 2:** Run `npm --prefix web exec vitest run`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(web): shell, servers, server overview, Activity, admin workspaces, 2FA settings`.

### Task 18: People and roles (member management, instance people admin)

**Files:**
- Create: `internal/db/migrations/00002_people.sql`, `internal/api/member_handlers.go`, `internal/api/admin_people_handlers.go`, `web/src/routes/w.$ws.settings.members.tsx`, `web/src/routes/admin.people.tsx`
- Modify: `internal/tenancy/store.go`
- Test: `internal/tenancy/members_test.go`, `internal/api/member_handlers_test.go`, `web/src/routes/w.$ws.settings.members.test.tsx`

**Interfaces:**
- Consumes: `tenancy.Store`, `actions.Registry`, `auth.Sessions`.
- **Migration `00002_people.sql`:** adds `users.last_login_at timestamptz`, plus table `password_resets(token_hash bytea primary key, user_id uuid not null, expires_at timestamptz not null, used_at timestamptz)`.
- **Store additions:**
  - `ListMembers(ctx, wsID) ([]Member, error)`, where `Member{UserID uuid.UUID; Email string; Role Role; TOTPEnabled bool; LastLoginAt *time.Time; JoinedAt time.Time}`
  - `SetRole(ctx, q, wsID, userID, role) error`
  - `RemoveMember(ctx, q, wsID, userID) error`
  - `CountOwners(ctx, q, wsID) (int, error)`
  - `ListPendingInvites(ctx, wsID) ([]Invite, error)` and `RevokeInvite(ctx, q, wsID uuid.UUID, tokenHashHex string) error`
  - `ListUsers(ctx) ([]UserSummary, error)`, where `UserSummary{User; Workspaces int; LastLoginAt *time.Time}` (instance admin; workspace **count** only, never names of workspaces the admin is not in)
- **Actions:**

  | Action | Level | Rule |
  |---|---|---|
  | `member.set_role` | workspace, MinRole admin, RiskNeverAI | Only an owner may grant or remove the owner role. |
  | `member.remove` | workspace, MinRole admin, RiskNeverAI | Admins cannot remove owners. |
  | `member.leave` | workspace, MinRole viewer | |
  | `invite.revoke` | workspace, MinRole admin | |
  | `user.reset_2fa` | InstanceLevel, RiskNeverAI | Clears the TOTP secret, deletes all that user's sessions, writes instance-level Activity. |
  | `user.password_link` | InstanceLevel, RiskNeverAI | Returns a single-use link `<PublicURL>/reset/<token>`, valid 1 h. |
  | `user.set_instance_admin` | InstanceLevel, RiskNeverAI | |

  - **Last-owner protection:** removing or demoting the last owner, or the last owner leaving, fails with "A workspace needs at least one owner. Make someone else owner first."
  - **Last-instance-admin protection:** "This installation needs at least one instance admin."
- **Routes:**
  - Workspace: `GET /api/v1/workspaces/{ws}/members`, `PATCH .../members/{userId}` `{role}`, `DELETE .../members/{userId}`, `POST .../leave`, `GET .../invites`, `DELETE .../invites/{id}`.
  - Instance admin: `GET /api/v1/admin/users`, `POST /api/v1/admin/users/{id}/reset-2fa`, `POST /api/v1/admin/users/{id}/password-link`, `PATCH /api/v1/admin/users/{id}` `{instanceAdmin}`.
  - `POST /api/v1/auth/reset` `{token,password}`.
  - Login sets `last_login_at`.
- **Screens:**
  - **Settings, Members:**
    - a table (Person, Role selector, 2FA, Last active, Remove);
    - pending invites (copy link, revoke);
    - an invite dialog (email, role, with each role explained in one line);
    - a "Leave workspace" button.
    - Controls the current role may not use are hidden, not disabled.
  - **Instance, People:** all accounts (email, number of workspaces, 2FA, instance admin, last sign-in) with Reset 2FA, Password link and Make/remove instance admin.
- **Role descriptions** (exact copy, used in the invite dialog and the role selector):
  - Owner: "Everything, including removing servers and deleting the workspace."
  - Admin: "Everything except removing owners, removing servers and deleting the workspace."
  - Developer: "Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations."
  - Viewer: "See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values."

- [ ] **Step 1: Write the failing tests.**
  - `TestSetRole_AdminCannotGrantOwner`
  - `TestRemove_LastOwnerRejected`
  - `TestLeave_LastOwnerRejected`
  - `TestRemove_RemovedMemberGets404NextRequest`
  - `TestDeveloperCannotListMembers403`
  - `TestReset2FA_DeletesSessionsAndClearsSecret`
  - `TestPasswordLink_SingleUseAndExpires`
  - `TestLastInstanceAdminProtected`
  - `TestAdminUsers_ShowsCountsNotWorkspaceNames`
  - Web: "viewer sees no role selectors" and "role descriptions match copy"
- [ ] **Step 2:** Run `go test ./internal/tenancy/ ./internal/api/ -v` and `npm --prefix web exec vitest run`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(people): member roles, removal, invites, instance people admin`.

### Task 19: Control-server installer and automatic HTTPS (no domain needed)

**Files:**
- Create: `internal/tlsx/control.go`, `internal/install/install-control.sh`, `internal/api/control_address_handlers.go`, `internal/db/migrations/00003_control_hosts.sql`
- Modify: `internal/config/config.go`, `cmd/brain/main.go` (subcommand `setup-link`; serve wiring), `internal/install/handler.go` (serve `install-control.sh`)
- Test: `internal/tlsx/control_test.go`, `internal/api/control_address_handlers_test.go`, `internal/install/control_script_test.go`

**Interfaces:**
- Consumes: `config.Config`, `pki.CA`, `actions.Registry`.
- **Config additions:**
  - `TLS string` from `STACKSTEAD_TLS`: `auto|internal|off`; default `off` when `PublicURL` starts with `http://`, else `auto`.
  - `ACMEEmail string` from `STACKSTEAD_ACME_EMAIL` (optional).
- **Default address:** `tlsx.DefaultPublicURL(ip net.IP) string` turns `49.12.188.31` into `https://49-12-188-31.sslip.io` (IPv6: dashes, and `--` for `::`).
- **Serving:** `tlsx.Serve(ctx, cfg, handler http.Handler, hosts func() []string) error`:
  - `auto`: uses `github.com/caddyserver/certmagic` (added `@latest`, Caddy's ACME library). It covers HTTP-01 on `:80` (which also redirects to HTTPS), the dashboard on `:443`, certificates stored under `<DataDir>/certs`, automatic renewal, and Let's Encrypt with ZeroSSL fallback.
  - `internal`: a certificate from the internal CA. This is for servers that cannot reach Let's Encrypt; the dashboard shows a browser warning, and the installer says so plainly.
  - `off`: plain HTTP on `HTTPAddr`.
  - Session cookies get `Secure` whenever TLS is not `off`.
- **Migration `00003_control_hosts.sql`:** `instance.public_hosts text[] not null default '{}'` (the first entry is the primary address).
- **Action `control.set_address`** (InstanceLevel, RiskNeverAI), input `{host}`:
  1. Resolves `host` (A/AAAA) through an injectable `Resolver` and requires one of this server's public IPs. Otherwise it fails with "<host> points to <ip>, not this server (<ourIP>). Add an A record for <host> pointing to <ourIP>, then try again."
  2. Obtains the certificate before switching.
  3. Makes `host` primary. The old addresses keep working and 301-redirect to it.
  4. Helpers keep using their original helper-port address, so nothing breaks.
- **Route:** `POST /api/v1/admin/control/address`. UI: **Instance, Control server** card "Dashboard address" with the current address and an "Use your own domain" form.
- **`install-control.sh`** (served at `/install-control.sh`; until releases exist it is run from the repository):
  1. Checks the OS the same way as the helper script.
  2. Installs PostgreSQL 18 from the official PostgreSQL apt repository, then creates role `stackstead` with a random 32-character password and database `stackstead`.
  3. Downloads `brain` to `/usr/local/bin`.
  4. Finds the public IP: the `--ip` flag, else `curl -fsS https://api.ipify.org`, else the first global address from `ip -4 addr`.
  5. Writes `/etc/stackstead/brain.env` (0600) with `STACKSTEAD_PUBLIC_URL` = `--domain` if given, else `DefaultPublicURL(ip)`.
  6. Runs `brain migrate`, writes and enables the systemd unit `stackstead-brain.service`, and waits up to 60 s for `/api/v1/setup/status`.
  7. Prints:
     ```
     Your control server is ready.
     Open this link to create your account (it works once):
       https://49-12-188-31.sslip.io/setup?token=...
     Later you can switch to your own domain in Instance, Control server.
     ```
  8. If the HTTPS certificate cannot be issued within 60 s (port 80 blocked), it falls back to `STACKSTEAD_TLS=internal` and says: "Could not get a free HTTPS certificate (port 80 seems blocked). Using a private certificate for now: your browser will warn once. Open port 80 and run `stackstead-brain retry-https` to fix."

- [ ] **Step 1: Write the failing tests.**
  - `TestDefaultPublicURL_IPv4AndIPv6`
  - `TestServe_OffServesPlainHTTP`
  - `TestServe_InternalServesCAIssuedCert`
  - `TestSetAddress_RejectsWhenDNSPointsElsewhere` (fake resolver; message contains both IPs)
  - `TestSetAddress_KeepsOldHostRedirecting`
  - `TestCookieSecureUnlessTLSOff`
  - `TestControlScript_PrintsSetupLinkAndSupportedOSCheck` (render the template and assert key lines)
  - shellcheck in CI
- [ ] **Step 2:** Run `go test ./internal/tlsx/ ./internal/api/ ./internal/install/ -v`. Expected: FAIL.
- [ ] **Step 3:** Implement. Real ACME issuance is not unit-tested; it is covered by the manual check in Task 20, using Let's Encrypt staging (`STACKSTEAD_ACME_STAGING=1`).
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(install): control-server installer with automatic HTTPS on an IP-based address`.

### Task 20: End-to-end foundation test and local multi-server dev

**Files:**
- Create: `internal/e2e/foundation_test.go`; modify `Makefile` (`dev`, `dev-agent`), `README.md`
- Test: `internal/e2e/foundation_test.go`

**Interfaces:**
- Consumes: all previous tasks.
- **Make targets:**
  - `make dev` runs `brain serve` with `STACKSTEAD_DATA_DIR=.dev/brain` and `STACKSTEAD_PUBLIC_URL=http://localhost:8080`, plus Vite.
  - `make dev-agent N=1 CODE=XXXX-XXXX FP=...` runs `agent join` then `agent run` with `--state .dev/agent$(N)`, so two terminals simulate two servers on one machine.

- [ ] **Step 1: Write the failing test** `TestFoundation_InstallJoinReport`. The steps:
  1. Start the brain in-process (random ports, `dbtest`).
  2. Complete setup through the API.
  3. Create workspace "Okafor Bakeries" through the admin API and accept the owner invite.
  4. As that owner, create a join code.
  5. Run `agent.Join` and `agent.Run` with a fake collector and a 100 ms interval.
  6. Assert, within 5 s: the server status is `online`; `GET metrics?range=1h` has 60 points with at least one non-null; Activity contains "Server ... joined".
  7. Assert the instance admin's `GET .../workspaces/<okafor>/servers` returns **404**.
  8. Remove the server as owner. The agent exits on `Bye` within 2 s, and reconnecting with its certificate gets 403.
- [ ] **Step 2:** Run `go test ./internal/e2e/ -v`. Expected: FAIL until all wiring is correct; fix wiring only, not the behaviour under test.
- [ ] **Step 3:** Run `make lint && make test && npm --prefix web exec vitest run && make build`. Expected: all pass.
- [ ] **Step 4: Manual check** (record the result in the PR description):
  1. Run `make dev-db`, then `make dev`, and open the setup link from the log.
  2. Create the admin. Turn on 2FA from the banner and confirm that sign-in then asks for the code; also confirm sign-in works without 2FA for a second account.
  3. **Real server check (optional):** on a fresh Ubuntu 26.04 VPS, run `install-control.sh` with `STACKSTEAD_ACME_STAGING=1`. Confirm the printed `https://<ip>.sslip.io/setup?token=...` link opens over HTTPS.
  3. Add a server; run `make dev-agent N=1 ...` and `N=2` in two terminals.
  4. Both appear online with live charts.
  5. Stop one; it shows "Not reporting" after 45 s.
- [ ] **Step 5:** Commit: `test(e2e): foundation join-and-report scenario; dev targets`.

### Task 21: Docs site and Phase 1 guides

**Files:**
- Create: `docs/site/` (Astro Starlight, added `@latest`), pages `docs/site/src/content/docs/{index,install-control-server,add-a-server,people-and-roles,troubleshooting}.md`
- Modify: `.github/workflows/ci.yml` (docs job: `npm ci && npm run build` in `docs/site`)
- Test: the docs build plus Starlight's internal link validation (`starlight-links-validator`, added `@latest`)

**Interfaces:**
- Consumes: the exact UI copy and commands from Tasks 14, 17, 18 and 19.
- Produces: `docs/site` builds to static HTML. Each page follows the message style: what you will do, steps, what you should see, and "if it doesn't work" (the what / does it matter / what to do form).

- [ ] **Step 1:** Scaffold Starlight in `docs/site` and add the links validator. Run `npm --prefix docs/site run build`. Expected: PASS on the empty site.
- [ ] **Step 2:** Write the 5 pages. Commands and copy are taken verbatim from the code: the install command, the setup-link output, the role descriptions, and the port-80 fallback message.
- [ ] **Step 3:** Run `npm --prefix docs/site run build`. Expected: PASS with no broken links.
- [ ] **Step 4:** Commit: `docs: docs site and Phase 1 guides`.
