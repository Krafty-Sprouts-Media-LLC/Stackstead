# Add an app, its data from Dokploy: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Dokploy move can fill an app Add an app made: its data items are matched to the app's parts, then the importer's copy, check and switch run unchanged.

**Architecture:** A move gets an optional `into_project_id`. When set, the plan step does not make a project: `importer.Match` pairs the report's data items (PostgreSQL, Redis, volumes) and its applications with the app's parts, the page lets each pairing change, and `import.attach` stores the report with each item's `service_id` set to its part (unmatched items stay behind). Copy, check and switch already work per item by `service_id`. Add an app gets "Its data: start empty / bring it from Dokploy"; with Dokploy it deploys only the databases and opens the move.

**Tech Stack:** Go, pgx, goose; React, TanStack Query, vitest.

**Spec:** `docs/superpowers/specs/2026-11-21-add-an-app-data-from-dokploy-design.md` (approved 2026-11-21). Builds on `2026-11-21-add-an-app-design.md` and `2026-11-18-phase-6-dokploy-importer-design.md`.

## Global Constraints

- Nothing in copy, check, switch or finish changes.
- Only owners run moves (as the importer).
- A pairing joins items of a kind the part can take: PostgreSQL to a PostgreSQL part, Redis to Redis, a volume to a part with a volume at the same path, an application to a part built from the repository. A Compose stack is never paired (the importer cannot switch stacks).
- Found while reading Telema's DEPLOY.md: a Compose file's services can be for local work only (Telema's MinIO; production files are in R2). Add an app must let any image part be left out, not only proxies.

## Review Focus

1. **The app's server differs from the move's target:** the target is always the app's production environment's server; choosing another is refused. Pinned in Task 1 (`TestAttachTargetsTheAppsServer`).
2. **A part paired twice** (two Dokploy databases onto one PostgreSQL part): refused. Pinned in Task 1 (`TestAttachRefusesTwoOntoOne`).
3. **The app's web and worker start before the switch:** with data from Dokploy only the databases deploy. Pinned in Task 2's page test.
4. **An app already switched or with its own data:** attaching a second move into it is refused while one is open or has switched. Pinned in Task 1 (`TestAttachOnlyOnce`).

---

### Task 1: Match and attach

**Files:** Create `internal/importer/attach.go`, `internal/importer/attach_test.go`, `internal/db/migrations/00036_import_into.sql`. Modify `internal/importer/actions.go` (`import.choose` takes `IntoProjectID`), `internal/importer/store.go` (Move has `IntoProjectID`), `internal/api/` import routes (`POST /imports/{id}/attach`, the move's JSON gains `intoProjectId` and `pairings`).

**Interfaces:**
```go
type AppPart struct{ ServiceID uuid.UUID; Name, Kind, Engine string; Volumes []string } // Kind: app, database
type Pairing struct{ ItemKey, ItemName, ItemKind string; ServiceID *uuid.UUID; Part string } // ServiceID nil: stays behind
func AppParts(ctx context.Context, q db.Querier, ws, project uuid.UUID) ([]AppPart, error)
func Match(rep Report, parts []AppPart) []Pairing   // pure: proposes by kind, then closest name
// action "import.attach": {ID, Pairings map[itemKey]serviceId-or-""}
```
Migration: `import_moves.into_project_id uuid references projects on delete set null`.

- [ ] **Tests first:** `TestMatchTelema` (report items `postgres:telema-db`, `redis:telema-redis`, `application:telema-web`, `application:telema-worker`, `compose:x`; parts web, worker, postgres, redis → db↔postgres, redis↔redis, telema-web↔web, telema-worker↔worker, compose unpaired); `TestMatchKinds` (a MySQL item is never paired with a PostgreSQL part); `TestAttachSetsServiceIDs` (after attach, items' `service_id` are the parts', unpaired items' state is `stays`, the move's `project_id` is the app's project); `TestAttachTargetsTheAppsServer`; `TestAttachRefusesTwoOntoOne`; `TestAttachOnlyOnce`.
- [ ] Run `go test ./internal/importer/ -run 'Match|Attach' -count=1`: FAIL. Implement. Run: PASS.
- [ ] Commit `feat(importer): a move can fill an app Add an app made`.

### Task 2: Add an app offers the data from Dokploy

**Files:** Modify `web/src/routes/apps/AddAppPage.tsx`, `web/src/routes/apps/add-app.test.tsx`.

- [ ] **Tests first:** an image part can be left out ("Leave it out" switch), sent as `kind: 'left-out'`; choosing "bring it from Dokploy" deploys only the databases (no group deploy) and then goes to `/w/w1/imports?into=p1`; "start empty" deploys as before.
- [ ] Run `cd web && npx vitest run src/routes/apps`: FAIL. Implement. PASS.
- [ ] Commit `feat(web): Add an app can bring its data from Dokploy`.

### Task 3: The move into an app

**Files:** Modify `web/src/routes/imports/ImportsPage.tsx` (an `into` search value: the heading names the app; choosing a project sends `intoProjectId`; the server choice is the app's and not offered), `web/src/routes/imports/steps/Report.tsx` (when the move has `intoProjectId`: the pairings, each with a select of the app's parts of its kind or "Leave it behind", and **Use these** calling attach; otherwise as now), the router (`/imports` validates `into`), `web/src/routes/imports/imports.test.tsx`.

- [ ] **Tests first:** with `?into=p1`, the connect and choose steps send `intoProjectId` and no server choice is shown; the report of such a move lists the pairings, a pairing can be changed, and **Use these** posts `attach` with the map.
- [ ] FAIL, implement, PASS; `npx biome check src && npx tsc --noEmit -p .`.
- [ ] Commit `feat(web): a move from Dokploy into an app`.

### Task 4: Guide and changelog

- [ ] `docs/site/src/content/docs/add-an-app.md`: a section "Its data from Dokploy"; `move-from-dokploy.md`: a line pointing to it; CHANGELOG `[Unreleased]`. `cd docs/site && npm run build`: Complete. Commit.
