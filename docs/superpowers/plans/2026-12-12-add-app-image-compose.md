# Add an app from an image or a Compose file Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an app gets two working choices beside GitHub, **An image** and **A Compose file**, which need no GitHub and end on Add an app's own proposal (#192, piece 1).

**Architecture:** An image becomes a one-service Compose file. Both go through the Compose reader Add an app already uses for a repository: `fromCompose` is split, so its body runs on a plan built from pasted text. A new proposal endpoint reads a source. `app.create` takes a `source` in place of `repo` and reads it again on the control server. The web adds the drawn first step and reuses the proposal page.

**Tech Stack:** Go 1.27, pgx, go-containerregistry (`internal/registry`); React + TypeScript, TanStack Query, Vitest; Biome.

**Spec:** `docs/superpowers/specs/2026-12-12-add-app-image-compose-design.md`. **Drawing:** `redesign/v7/views/add-source7.js` (open `redesign/v7/index.html#/new/app`, then **An image** or **A Compose file**). Both were approved by the owner on 2026-12-12.

## Global Constraints

- Owners and admins only (`tenancy.RoleAdmin`), as `app.create` and `GET .../apps/proposal` are today.
- The control server reads the source again in `app.create`. The browser's parts are never taken as they are.
- A Docker socket or any folder from the server's disk is never mounted. The import's existing refusals stay.
- A `build:` service is left out with the note `"<service> builds from source, which needs its repository: use GitHub for it."` If nothing is left to run, the read fails with that sentence.
- A file mounted from beside the Compose file is required. Deploy is refused until it is pasted, and the button names the first missing one.
- Images are pinned by digest at deploy, as image parts are today.
- An image's app has registry watching on, for its tag's line (`:1` watches `1.*`). A Compose file's app has its images watched and a new version announced, not deployed.
- Request-size limits are the same as the Compose import's plan (`decode`).
- Words follow AGENTS.md and the drawing. Activity reads "Added the app <name> from the image <ref> on <server>: …" or "… from a pasted Compose file on …".
- Work on a branch from the current `release/*` branch. Never push to `main` or `release/*`. Release only on the owner's word.

## Review Focus

1. **A registry that is down, rate-limited (Docker Hub anonymous) or needs a login the workspace hasn't saved:** the image step says which, offers a port box, and never guesses a port. Test in Task 2.
2. **A pasted file that is not YAML, is empty, or has no `services:`:** a plain message under the paste box, and nothing is read. Test in Task 3.
3. **A pasted file with `extends:`, `include:` or an `env_file` naming another file:** refused or noted as the Compose import does today, never a read of the control server's disk. Test in Task 3.
4. **The source edited between Read it and Deploy** (a different image tag, or the file changed in the box): `app.create` reads what is sent and refuses parts the new read lacks, as for a repository ("The file changed since it was read. Read it again, then deploy."). Test in Task 4.
5. **An image without a tag** (`louislam/uptime-kuma`): it is read as `:latest`, with the note from the drawing ("changes under you. Name a version"), and watching is off. Test in Task 2.

---

### Task 1: The Compose reader runs on a pasted file

**Files:**
- Modify: `internal/apps/compose.go` (`fromCompose`, ~line 44; the `compose.PlanWith` call ~line 63)
- Modify: `internal/compose/plan.go` (the Unsupported note for a bind mount, ~line 889), and `ImportPlan`
- Create: `internal/apps/source.go`
- Test: `internal/apps/source_test.go`, `internal/apps/testdata/plausible/compose.yml` (the file in `redesign/v7/views/add-source7.js`, `PLAUSIBLE_YAML`)

**Interfaces:**
- Produces:
  - `type NeedFile struct { Service, Path, Target string }` in `compose`. Add `ImportPlan.NeedFiles []NeedFile`, filled where a bind-mounted file is neither pasted nor in a repository.
  - `type Source struct { Kind string /* "image" | "compose" */; Image string; File string; Files map[string]string }` with json tags `kind`, `image`, `file`, `files`.
  - `func ReadSource(ctx context.Context, src Source, look ImageLook) (Proposal, error)`, where `type ImageLook func(ctx context.Context, image string) (registry.ImageConfig, error)` (Task 2 supplies it; tests pass a fake).
  - `Proposal` gains `Source *Source json:"source,omitempty"` and `NeedFiles []compose.NeedFile json:"needFiles,omitempty"`.

- [ ] **Step 1: Write failing tests**
  - `TestReadPastedPlausible`: a `ReadSource` of the testdata file gives 3 parts: `plausible` public on port 8000, `plausible_db` a managed PostgreSQL 16, `plausible_events_db` a plain part with 2 volumes. `NeedFiles` lists `clickhouse/logs.xml`, `clickhouse/ipv4-only.xml` and `clickhouse/low-resources.xml`, with their targets. The `env_file` is noted.
  - `TestReadPastedWithFilesNeedsNone`: the same, with the three files in `Files` → `NeedFiles` empty, and each file becomes a variable mounted as a file on that part.
  - `TestReadPastedBuildIsLeftOut`: a file with `web: build: .` and `db: image: postgres:17` → `web` is `KindLeftOut` with the exact sentence from Global Constraints. With only `web` → an `actions.Invalid` error carrying that sentence.
  - `TestReadPastedRefusesSocketAndFolders`: `/var/run/docker.sock:/var/run/docker.sock` and `/srv/data:/data` → refused with the import's existing words; the part is not made with them.
  - `TestReadPastedBadFile` (Review Focus 2): `""`, `"not: [yaml"`, and `"version: '3'"` each give an `actions.Invalid` that says what is wrong.
  - `TestReadPastedNoOutsideFiles` (Review Focus 3): `extends:` with `file: ../x.yml`, and `include:` → refused or noted, as `compose.Plan` does; no file is read from disk.
- [ ] **Step 2:** Run `go test ./internal/apps/ -run 'TestReadPasted'` in the golang:1.27 container (AGENTS.md). Expected: FAIL, `ReadSource` undefined.
- [ ] **Step 3: Implement.**
  - Split `fromCompose` at its `compose.PlanWith` call. Everything after it becomes `fromPlan(ctx, p *Proposal, plan compose.ImportPlan, file []byte, …) (bool, string)`, used by both paths.
  - The repository path keeps `Options{FromRepo: true, …}`. The pasted path calls `compose.PlanWith(ctx, file, files, compose.Options{StripDokploy: true})`.
  - Set `p.Name` from the file's `name:`, else the first public service.
  - Set `p.Found` lines in the drawing's words.
- [ ] **Step 4:** Run the package's tests: `go test ./internal/apps/ ./internal/compose/`. Expected: PASS. The repository tests must still pass unchanged.
- [ ] **Step 5: Commit** `feat(apps): read a pasted Compose file into Add an app's proposal (#192)`.

### Task 2: An image becomes a one-service proposal

**Files:**
- Modify: `internal/registry/check.go` (`Ports`, ~line 269)
- Modify: `internal/api/router.go` (`ImagePorts`, ~line 83) and the place in `cmd/brain/serve.go` that sets it
- Modify: `internal/apps/source.go`
- Test: `internal/registry/check_test.go`, `internal/apps/source_test.go`

**Interfaces:**
- Consumes: `ReadSource`, `ImageLook` (Task 1).
- Produces:
  - `type ImageConfig struct { Ports []int; Volumes []string; Platforms []string; Version string }` in `registry`.
  - `func (c Client) Config(ctx context.Context, ref string, auth *proto.RegistryAuth, platform string) (ImageConfig, error)`. `Ports` becomes a wrapper around it.
  - `Volumes` comes from `cf.Config.Volumes`, sorted. `Version` comes from the label `org.opencontainers.image.version` when set.
  - The router field `ImageConfig func(ctx, ws uuid.UUID, image string) (registry.ImageConfig, error)` replaces `ImagePorts`. `GET .../images/port` keeps answering as today.

- [ ] **Step 1: Write failing tests**
  - `TestConfigReadsVolumes` (registry, using the package's existing test registry): an image with `EXPOSE 3001` and `VOLUME /app/data` → `Ports [3001]`, `Volumes ["/app/data"]`.
  - `TestReadImageUptimeKuma` (apps, fake look returning 3001 and `/app/data`): `ReadSource({Kind:"image", Image:"louislam/uptime-kuma:1"})` gives one public part named `uptime-kuma`, on port 3001, with a volume at `/app/data`. Watching is on, for `1.*`.
  - `TestReadImageNoTag` (Review Focus 5): `louislam/uptime-kuma` → read as `:latest`, a warning containing "changes under you", and watching off.
  - `TestReadImageRegistryFails` (Review Focus 1): the look returns `registry.ErrNotFound`, then an auth error, then a 429. Each gives a proposal with port 0, a warning naming the cause, and `p.NeedPort = true`, never a guessed port.
- [ ] **Step 2:** Run; expected FAIL.
- [ ] **Step 3: Implement.** The image becomes `services:\n  <name>:\n    image: <ref>\n` plus `ports` and `volumes` from the look. It then goes through Task 1's path, so every check is the same. `<name>` is the repository name's last segment, lower case.
- [ ] **Step 4:** Run `go test ./internal/registry/ ./internal/apps/ ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(apps): read an image into Add an app's proposal (#192)`.

### Task 3: The proposal endpoint for a source

**Files:**
- Modify: `internal/api/app_handlers.go` (`mountApps`, ~line 25; beside `appProposal`)
- Test: `internal/api/app_handlers_test.go` (or the file holding `appProposal`'s tests)

**Interfaces:**
- Consumes: `apps.ReadSource`, `apps.Source`, `apps.FreeName`, `apps.Fits`, `apps.TakenNames`.
- Produces: `POST /api/v1/workspaces/{ws}/apps/proposal/source`, body `{source: Source, name?: string}`, answering `{proposal, servers, takenNames}` exactly as `GET .../apps/proposal` does.

- [ ] **Step 1: Write failing tests**
  - `TestSourceProposalCompose`: an admin posts Plausible's file → 200, 3 parts, `servers` listed, `needFiles` length 3.
  - `TestSourceProposalNeedsNoGitHub`: a workspace with no GitHub installation → 200.
  - `TestSourceProposalRole`: a developer and a viewer → 403.
  - `TestSourceProposalBadBody` (Review Focus 2): `kind: "zip"`, an empty file and an empty image → 400 with plain words.
- [ ] **Step 2:** Run; expected FAIL.
- [ ] **Step 3: Implement** `func (s *server) appSourceProposal(w, r)`, mirroring `appProposal`: role check first, `decode` (its size limit applies), `ReadSource`, then `FreeName` (using `name` when given), `Fits` and `TakenNames`.
- [ ] **Step 4:** Run `go test ./internal/api/ -run SourceProposal`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): Add an app's proposal from an image or a Compose file (#192)`.

### Task 4: `app.create` from a source

**Files:**
- Modify: `internal/apps/create.go` (`CreateInput` ~line 34; `create` ~line 248; the activity summary ~line 536; `src := services.Source{…Git…}` ~line 656)
- Test: `internal/apps/create_test.go`

**Interfaces:**
- Consumes: `Source`, `ReadSource` (Tasks 1–2). `ImageLook` is passed into the action's registration beside the `Reader`.
- Produces: `CreateInput.Source *Source json:"source,omitempty"`. Exactly one of `Repo` and `Source` is set; both, or neither, is `actions.Invalid`.

- [ ] **Step 1: Write failing tests**
  - `TestCreateFromImage`: Uptime Kuma is made on the chosen server as one image part (no git source), with a volume at `/app/data` and registry watching on, for `1.*`. Activity says "Added the app Uptime Kuma from the image louislam/uptime-kuma:1 on …".
  - `TestCreateFromCompose`: Plausible with its three files is made: a managed PostgreSQL linked, ClickHouse with the three files mounted, and its images watched with announce-only.
  - `TestCreateFromComposeMissingFile`: one file missing → `actions.Invalid` naming `logs.xml`. Nothing is made.
  - `TestCreateFromSourceRereads` (Review Focus 4): the browser sends a part the source doesn't have → "The file changed since it was read. Read it again, then deploy." For an image: "The image changed since it was read. Read it again, then deploy."
  - `TestCreateFromSourceRefusesSocket`: a file with a Docker socket sent straight to `app.create` (no proposal first) → refused. Nothing is made.
  - `TestCreateRepoAndSource`: both set → Invalid.
- [ ] **Step 2:** Run; expected FAIL.
- [ ] **Step 3: Implement.**
  - In `create`, branch first: with `Source`, call `ReadSource` and skip `SharedRepo` and `Read`. Everything after (`apply`, release step, shared variables, fit, making the parts) is shared.
  - Parts get image sources, not a git source.
  - Watching: image → on, its tag's line; Compose → announce only, using the existing registry-watch settings.
  - The "nothing to make" message for a source: "There is nothing to make: every service in the file builds from source. Use GitHub for it."
- [ ] **Step 4:** Run `go test ./internal/apps/ ./internal/deploys/`. Expected: PASS, apart from the known failures AGENTS.md lists.
- [ ] **Step 5: Commit** `feat(apps): make an app from an image or a Compose file (#192)`.

### Task 5: The page

**Files:**
- Create: `web/src/routes/apps/AddAppSource.tsx`
- Modify: `web/src/routes/apps/AddAppPage.tsx` (the `Seg` labelled "Where its code is", ~line 179; the proposal query; the Summary's Deploy button), `web/src/api/types.ts` (Proposal: `source`, `needFiles`, `needPort`)
- Test: `web/src/routes/apps/add-app-source.test.tsx`

**Interfaces:**
- Consumes: `POST .../apps/proposal/source` (Task 3), `app.create` with `source` (Task 4), `GET .../images/port` for the look-up while typing.

- [ ] **Step 1: Write failing tests**, with the drawing's exact words:
  - The Seg shows GitHub, An image, A Compose file and From Dokploy. **From Dokploy** still goes to `/{ws}/imports`.
  - **An image:** typing `louislam/uptime-kuma:1` shows "Public on Docker Hub." with the port; **Read it** posts `{source:{kind:"image", image}}`. Then "Add Uptime Kuma", with no "Where it builds" section, and "Deploys a new 1.x version when the image gets one" switched on.
  - **A Compose file:** pasting Plausible's file shows "32 lines, 3 services. Nothing runs until you choose Deploy." After **Read it**, "Files it reads 3 to paste" appears and the Deploy button reads "logs.xml still needs pasting". Pasting all three enables "Deploy Plausible", which posts `source.files` with the three paths.
  - **Errors:** a 400 shows its message under the paste box. `needPort` shows a port box, and Deploy waits for it.
  - **Other choices:** a workspace with no GitHub still offers the two new choices, with GitHub showing its usual "Connect GitHub".
- [ ] **Step 2:** Run `npx vitest run src/routes/apps/add-app-source.test.tsx`. Expected: FAIL.
- [ ] **Step 3: Implement** to the drawing (`redesign/v7`, approved). Use the existing components and tokens and no new styles. Text boxes are controlled, so a filled example shows in the box. The paste box is monospace and at least 200 px tall (340 px once filled).
- [ ] **Step 4:** Run `npx biome check --write`, `npx tsc -b` and `npx vitest run`. Expected: PASS, apart from the known Windows-only failures. The v7-match check must stay green.
- [ ] **Step 5: Commit** `feat(web): Add an app from an image or a Compose file (#192)`.

### Task 6: Guides and changelog

**Files:**
- Modify: `docs/site/src/content/docs/add-an-app.md` (step 2), `run-an-app.md` (line ~25: remove "greyed … Coming soon"), `compose.md` (a line pointing to Add an app for a new app), `CHANGELOG.md` (`[Unreleased]`)

- [ ] **Step 1: Update the guides.** `add-an-app.md` step 2 lists the four choices. A new short section, "From an image or a Compose file", covers the paste box, **Files it reads**, `build:` services left out, and watching.
- [ ] **Step 2: Add the CHANGELOG line:** "Add an app starts an app from an image or a pasted Compose file, with no GitHub needed, and shows the same proposal as for a repository (#192)."
- [ ] **Step 3:** Run the docs site build per AGENTS.md. Expected: success.
- [ ] **Step 4: Commit** `docs: Add an app from an image or a Compose file (#192)`.
