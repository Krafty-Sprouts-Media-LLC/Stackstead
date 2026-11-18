# Phase 6 Dokploy Importer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The owner moves a Dokploy project onto a fresh Stackstead server: its settings read through Dokploy's API, its data copied straight from the Dokploy server over a temporary SSH login, every service checked and run on a temporary address, then switched one at a time with a short final copy, leaving Dokploy running and untouched apart from the switched services.

**Architecture:**
- **Control server.** A new `internal/importer` package holds:
  - a typed Dokploy API client;
  - a pure mapping from Dokploy's model to a graded report and to Stackstead's projects, environments, services, databases, domains and variables;
  - a store for moves and their items;
  - the actions and the orchestration of copy, check, switch and finish.
- **The target server's helper** does all data work, as jobs. It is a Go SSH client with a pinned host key and the move's key. Over it the helper:
  - streams database dumps into the new databases;
  - copies volumes with rsync (in a pinned image on the target, the host's rsync on the Dokploy side), falling back to tar;
  - streams images with docker save and load;
  - counts both sides for the checks.
- **Small changes to earlier packages:**
  - databases can be created with chosen credentials;
  - services can carry extra network names;
  - the Compose import can take Dokploy's built images and bind-mount folders.

**Tech Stack:** Go 1.27, `golang.org/x/crypto/ssh` (already a dependency through `x/crypto`), PostgreSQL 18 (pgx v5, goose, next migration `00030`), Docker Engine API, a pinned rsync image, React 19 with TanStack Router and Query, shadcn/ui on Base UI, Tailwind 4, vitest (`web/src/test/app.tsx`: `mockApi`, `renderAt`, `ME`).

**Spec:** `docs/superpowers/specs/2026-11-18-phase-6-dokploy-importer-design.md` ("the design"), on the platform spec section 5.12. References: `docs/notes/phase-6-references.md` and `.references/dokploy-canary` (the Dokploy release the importer targets). Drawing: `redesign/v3/import-dokploy-2.html` (made in Task 1). Executors read the design before each task.

## Global Constraints

- Phase 1 to 5 constraints apply:
  - one write path through `actions.Registry.Execute`;
  - workspace scoping, with "not found" across workspaces;
  - `message` and `detail` on errors;
  - source comments on every file and export;
  - Conventional Commits;
  - no em dashes anywhere a person reads;
  - show only what exists.
- **Only owners import** (`tenancy.RoleOwner` on every `import.*` action).
- **Nothing is installed on the Dokploy server.** The only changes made there:
  - the move's line in `/root/.ssh/authorized_keys`, which the owner adds and the helper removes at finish;
  - stopping the services being switched, through Dokploy's API, at the owner's word;
  - restarting them with "Start it on Dokploy again".
- **The SSH key:**
  - ed25519, one pair per move;
  - the private half is sealed with the Box (AAD `import-move:<id>`) and sent only to the move's target helper, inside its jobs over the mutually authenticated link (as `RegistryAuth` is today);
  - the public line is `from="<target IP>",no-agent-forwarding,no-port-forwarding,no-X11-forwarding,no-pty ssh-ed25519 <key> stackstead-move-<move id>`;
  - removal is `sed -i '/stackstead-move-<move id>/d' /root/.ssh/authorized_keys`.
- **The host key is pinned per Dokploy server** after the owner confirms its SHA256 fingerprint. A different key at any later connection stops the job, saying so.
- **The API key** is sealed (AAD `import-api:<id>`) and deleted at finish.
- **Secret values never** reach the report, logs, Activity or job output. Variable values travel only in job inputs and are stored sealed as today.
- **Only the second check gates:** the one after the switch's last copy, with the Dokploy side stopped.
- **Before the switch,** only services with a domain start. Scheduled services, workers and converted Dokploy schedules start only at their switch.
- **Commands built from Dokploy values:**
  - container and volume names must match `^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`;
  - paths must be under `/var/lib/docker/volumes/` or the mount's own recorded host path;
  - every value is shell-quoted.
- **DNS:** Stackstead shows the records and checks them every minute. It changes only records it made (the Cloudflare connector's rule).
- Commit every task on main; push only when the owner asks. One GitHub issue per task (`task` label, `status:` label, milestone "Phase 6: Dokploy importer"); close it with the commit.

## Review Focus

1. **A busy site switched mid-write:**
   - every write made on Dokploy up to the stop arrives;
   - nothing written to the temporary copy survives (the new side was stopped, and rsync ran with `--delete`);
   - the gating check passes only on equal counts.

   Pinned in Tasks 9 and 11.
2. **The SSH key and host key:**
   - a changed host key stops the move;
   - the key works only from the target's address;
   - finish removes its line even after a failed switch;
   - no private key or variable value appears in a log, report or Activity entry.

   Pinned in Tasks 7 and 11.
3. **Hostile names from Dokploy** (a volume named `x; rm -rf /`, a path outside the volume root): refused before any command runs. Pinned in Task 7.
4. **An app connecting to its database by Dokploy's name and credentials** (`postgres://shop:pw@shop-db-x8k2:5432/shop`): it works unchanged on Stackstead. Pinned in Tasks 4 and 10.
5. **A switch that fails after the Dokploy service stopped:**
   - the new one is not started;
   - "Start it on Dokploy again" uses `compose.deploy` for a stack-kind compose and `*.start` otherwise.

   Pinned in Task 11.

---

### Task 1: Drawing of the importer, version 2

**Files:**
- Create: `redesign/v3/import-dokploy-2.html`
- Modify: `redesign/README.md` (the running log: the piece, what changed, the verdict pending)

The five steps of the design's section 8, changed from `import-dokploy.html` (kept as is):
- **Step 1:** the address and API key, the SSH line per Dokploy server with a copy button, and the fingerprint to confirm (no helper on the Dokploy server).
- **Step 2:** the report with the four grades, and the target project, environments and servers.
- **Step 3:** the copy progress and the information check, with each copy's time.
- **Step 4:** the switch, with the estimate and the TTL advice, then the DNS records checked every minute. There is no switch back.
- **Step 5:** finish.

- [ ] **Step 1:** Draw it in the v3 frame and style, with the state notes from the design (a mismatch blocking a start, DNS elsewhere, a newer Dokploy, a host key that changed, a server not answering, "Start it on Dokploy again").
- [ ] **Step 2:** Screenshot it light and dark into `redesign/shots/v3-import-dokploy-2*.png`; add the log entry.
- [ ] **Step 3: Commit** `docs(redesign): the Dokploy importer, version 2`. **Show it to the owner.** Task 13 waits for their OK; Tasks 2 to 12 do not.

### Task 2: The Dokploy API client

**Files:**
- Create: `internal/importer/dokploy/client.go`, `internal/importer/dokploy/types.go`, `internal/importer/dokploy/client_test.go`, `internal/importer/dokploy/testdata/*.json`

**Interfaces:**
- Produces:
  - `dokploy.Client{BaseURL, APIKey string; HTTP *http.Client}`. Every call is `GET <base>/api/<router>.<procedure>?<input>` with the `x-api-key` header.
  - `(c *Client) Version(ctx) (string, error)`, read from `settings.getDokployVersion`.
  - `Projects(ctx) ([]Project, error)`, from `project.all`.
  - `Application(ctx, id) (Application, error)`, `Compose(ctx, id) (Compose, error)`, `ComposeFile(ctx, id) (string, error)` (from `compose.getConvertedCompose`).
  - `Database(ctx, engine, id string) (Database, error)`, for engine in postgres, mysql, mariadb, mongo, redis or libsql.
  - `Registries(ctx) ([]Registry, error)`, `Schedules(ctx, serviceID, kind) ([]Schedule, error)`, `Stop(ctx, kind, id) error`, `Start(ctx, kind, id) error`.
  - Types carry exactly the fields the mapping needs, with the JSON names Dokploy's schema uses (read from `.references/dokploy-canary/packages/server/src/db/schema/*.ts`):
    - `Project{ProjectID, Name; Environments []Environment; Env string}`
    - `Environment{EnvironmentID, Name; Env string; Applications, Compose, Postgres, Mysql, Mariadb, Mongo, Redis, Libsql []ServiceRef}`
    - `Application{ApplicationID, Name, AppName, Env, BuildType, SourceType, Repository, Owner, Branch, DockerImage, Username, Password, RegistryURL, ServerID *string; Replicas int; MemoryLimit, CPULimit *string; HealthCheckSwarm json.RawMessage; WatchPaths []string; Domains []Domain; Mounts []Mount}`
    - `Compose{ComposeID, Name, AppName, Env, ComposeType /* docker-compose|stack */, SourceType, ServerID *string; Domains []Domain; Mounts []Mount}`
    - `Database{ID, Name, AppName, DockerImage, DatabaseName, DatabaseUser, DatabasePassword, DatabaseRootPassword, ServerID *string; Mounts []Mount}`
    - `Domain{Host, Path, Port, HTTPS, CertificateType, ServiceName, InternalPath, StripPath, CustomCertResolver ...}`
    - `Mount{Type /* bind|volume|file */, HostPath, VolumeName, MountPath, Content, FilePath, ServiceName}`
    - `Registry`, `Schedule{Name, CronExpression, Timezone, Command, ScheduleType, ServiceName, Enabled}`
  - An HTTP answer of 401 gives `ErrKey` ("Dokploy refused the API key"). Other failures carry the URL path, never the key.
- Test data: JSON copied from the shapes the schema files define (not invented fields).

- [ ] **Step 1: Write the failing tests:**
  - `TestClientSendsKeyHeader`
  - `TestProjectsDecodesEnvironmentsAndServices` (testdata `project.all.json`, two environments)
  - `TestApplicationDecodesDomainsAndMounts`
  - `TestDatabaseEachEngine`
  - `TestUnauthorizedIsErrKey`
  - `TestErrorsNeverCarryTheKey`
- [ ] **Step 2: Run** `go test ./internal/importer/dokploy/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(importer): read a Dokploy installation through its API`.

### Task 3: The mapping and the report

**Files:**
- Create: `internal/importer/mapping.go`, `internal/importer/mapping_test.go`, `internal/importer/variables.go`, `internal/importer/schedules.go`, tests beside them
- Modify: `internal/compose/plan.go` (use `variables.LooksSecret`), `internal/variables/variables.go`

**Interfaces:**
- Consumes: Task 2 types.
- Produces:
  - `variables.LooksSecret(name string) bool`: the compose regex `(?i)(PASS|SECRET|TOKEN|KEY|PRIVATE|CREDENTIAL)`, moved here and used by both.
  - `importer.Grade`: one of `comes`, `note`, `step`, `stays`.
  - `importer.Item{Key, Kind /* application|compose|postgres|redis|mysql|mariadb|mongo|libsql|volume|bind|file|domain|variable|schedule|backup|other */, Name, DokployID, DokployServerID string; Grade Grade; Note string; Becomes Becomes; SizeBytes int64}`
  - `Becomes{Kind /* app|database|volume|file|scheduled|none */, Name, Image, Tag, Engine, Version, Branch string; FromLastBuild bool; ...}`
  - `importer.Map(p dokploy.Project, details Details) (Report, error)`, where `Details` holds the fetched applications, composes and databases by id, and `Report{Items []Item; Environments []EnvPlan}` with `EnvPlan{DokployEnvID, Name, Branch string}`.
  - The rules are exactly the design's section 6 table and section 5a's branch rule:
    - the majority branch wins, with ties broken alphabetically;
    - every other Git app is `FromLastBuild`, **With a note** naming its branch.
  - `ResolveVariables(project, env, service string, values map) (vars []Var, stays []string)`: `${{project.X}}` and `${{environment.X}}` are resolved; `${{vault.*}}` gives a stays entry; a name `LooksSecret` makes the variable secret; database passwords are always secret.
  - `ConvertSchedule(cron, tz string) (utc string, note string, err error)`:
    - fixed hour and minute fields are shifted by the zone's offset at the current date;
    - the note names the daylight-saving shift when the zone has one;
    - a schedule whose day fields would cross midnight shifts the weekday or day-of-month too;
    - one that cannot convert exactly (a list of hours spanning midnight with day fields) is **With a note** to check by hand.

- [ ] **Step 1: Write the failing tests:**
  - `TestMapGitDockerfileAppComes`
  - `TestMapNixpacksAppKeepsLastBuild` (grade note, `FromLastBuild`)
  - `TestMapBranchMajority` (three apps on main, one on dev: env branch main, dev app note)
  - `TestMapPostgres14UpgradedNote`
  - `TestMapPostGISIsAppStep`
  - `TestMapMySQLIsAppStep`
  - `TestMapUnusedVolumeStays`
  - `TestMapDomainExtrasStay` (internal path and custom certificate named)
  - `TestMapBackupsStay`
  - `TestResolveProjectAndEnvReferences`
  - `TestVaultReferenceStays`
  - `TestSecretByName`
  - `TestConvertScheduleLagos` (`0 2 * * *` Africa/Lagos gives `0 1 * * *`)
  - `TestConvertScheduleLondonNotesDST`
  - `TestConvertScheduleCrossesMidnight` (`30 0 * * 1` Asia/Tokyo gives `30 15 * * 0`)
  - `TestServerSchedulesStay`
- [ ] **Step 2: Run** `go test ./internal/importer/ ./internal/compose/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/importer/... ./internal/compose/ ./internal/variables/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(importer): what each Dokploy item becomes, graded`.

### Task 4: Databases with chosen credentials, and extra network names

**Files:**
- Modify: `internal/databases/databases.go`, `internal/databases/databases_test.go`, `internal/agent/restore.go`, `internal/agent/snapshot.go`, `internal/agent/backup.go`, `internal/services/settings.go`, `internal/deploys/desired.go`, tests beside them

**Interfaces:**
- Produces:
  - `databases.Settings` gains `User, DBName string` (empty means `app`).
  - Every place that says `app` for Postgres reads them, through `databases.PostgresUser(d Settings) string` and `PostgresDB(d Settings) string`. Those places are the health check, `Automatic()`, the backup dump, the restore and the snapshot jobs. The helper gets them in the existing job inputs: `DBRef` gains `User, Name`.
  - `databases.CreateWith(ctx, tx, box, wsID, env, name string, d Settings, password string) (uuid.UUID, error)`: `Create` with a chosen password (Redis: written into `requirepass`). `Create` calls it with `Password()`.
  - Existing databases and their defaults are unchanged.
  - `services.Settings` gains `Aliases []string` (extra names on the environment network: the same character rule as service names, at most 5).
  - `deploys` desired state appends them: `Aliases: append([]string{s.Name}, st.Aliases...)`.

- [ ] **Step 1: Write the failing tests:**
  - `TestCreateWithChosenCredentials` (user `shop`, database `shop`, password kept: the Automatic URL uses them)
  - `TestDefaultStaysApp`
  - `TestBackupDumpUsesTheDatabasesUser` (agent: the dump command has `-U shop -d shop`)
  - `TestRedisChosenPassword`
  - `TestExtraAliasesInDesired`
  - `TestAliasRules` (bad characters and more than 5 refused)
- [ ] **Step 2: Run** `go test ./internal/databases/ ./internal/deploys/ ./internal/services/ ./internal/agent/ -run 'Chosen|Default|DatabasesUser|Redis|Alias'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -p 2 ./internal/databases/ ./internal/deploys/ ./internal/services/ ./internal/agent/... ./internal/backups/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(databases): keep an imported database's names and password; extra network names`.

### Task 5: The Compose import takes Dokploy's built images and folders

**Files:**
- Modify: `internal/compose/plan.go`, `internal/compose/import_test.go`

**Interfaces:**
- Produces: `compose.PlanWith(ctx, file []byte, files map[string][]byte, opt Options) (ImportPlan, error)`, where `Options{BuiltImages map[string]string /* compose service -> image the importer copies */; BindToVolume bool; StripDokploy bool}`. `Plan` calls it with zero `Options`.
  - **A built image:** a `build:` line with a built image runs on that image, and the report says so (level warn).
  - **BindToVolume:** each bind mount becomes a named volume `<service>-<n>` at the same path inside the container. The plan records `BindSources map[string]string /* volume -> host path */` for the copy.
  - **StripDokploy:** removes `dokploy-network` and the `traefik.*` labels before planning.

- [ ] **Step 1: Write the failing tests:**
  - `TestBuildWithBuiltImage`
  - `TestBindMountBecomesVolume`
  - `TestStripDokployNetworkAndLabels`
  - `TestPlanUnchangedWithoutOptions` (an existing fixture gives the same plan as before)
- [ ] **Step 2: Run** `go test ./internal/compose/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(compose): import a Dokploy stack's built images and folders`.

### Task 6: Moves, connecting, and the SSH lines

**Files:**
- Create: `internal/db/migrations/00030_imports.sql`, `internal/importer/store.go`, `internal/importer/keys.go`, `internal/importer/actions.go`, tests beside them

**Interfaces:**
- Produces tables:
  - `import_moves(id, workspace_id, created_by, dokploy_url, api_key_sealed, ssh_private_sealed, ssh_public, dokploy_version, dokploy_project_id, project_id null, target_server_id null, state /* connected|planned|copying|done|finished */, created_at, finished_at)`
  - `import_hosts(move_id, dokploy_server_id /* '' for the main one */, address, fingerprint null, confirmed_at null)`
  - `import_items(id, move_id, key, kind, name, dokploy_id, dokploy_server_id, grade, note, becomes jsonb, service_id null, state /* planned|copying|copied|switching|switched|stays|failed */, copied_at, size_bytes, detail)`
  - `import_logs(item_id, at, line)`
- Produces actions (owners only):
  - `import.connect {url, apiKey}`:
    - checks the key with `Version` and `Projects`;
    - makes the key pair;
    - returns `{id, version, projects[{id, name, servers[{id, name, address}]}]}`.
  - `import.choose {id, dokployProjectId, targetServerId, projectName}`:
    - records the hosts the project uses;
    - returns each host's SSH line and removal line, built by `importer.KeyLine(moveID, targetIP, public)` and `RemoveLine(moveID)`.
  - `import.confirm_host {id, dokployServerId, fingerprint}` (the fingerprint must equal the one the helper read, Task 7).
  - `import.cancel {id}`: before anything is copied; forgets the keys.

- [ ] **Step 1: Write the failing tests:**
  - `TestConnectChecksKeyAndSealsIt` (fake Dokploy httptest; the stored key is sealed and not readable as plain text)
  - `TestKeyLineRestrictedToTarget` (exact line from Global Constraints)
  - `TestOnlyOwnersImport` (an admin is refused)
  - `TestConfirmHostNeedsTheReadFingerprint`
  - `TestNoSecretInActivity` (the API key and private key never appear in the activity rows)
- [ ] **Step 2: Run** `go test ./internal/importer/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `feat(importer): connect to Dokploy, and the SSH line for each of its servers`.

### Task 7: The helper's SSH client: host key, survey, forget

**Files:**
- Create: `internal/agent/importssh.go`, `internal/agent/importssh_test.go`, `internal/agent/importsafe.go`, `internal/agent/importsafe_test.go`
- Modify: `proto/apps.go` (job kinds and `ImportJob`), `internal/agent/jobs.go`

**Interfaces:**
- Produces:
  - Job kinds `importHostKey`, `importSurvey`, `importCopy` (Task 8), `importCheck` (Task 9), `importForget`.
  - `Job.Import *ImportJob{Address string /* host:port, port 22 when absent */; PrivateKey []byte; Fingerprint string /* pinned; empty only for importHostKey */; MoveID string; Items []ImportItem; ...}` and `JobResult.Import *ImportResult{Fingerprint string; Survey []SurveyItem; Copied []CopyStat; Counts []Count}`.
  - `importHostKey`: connects, captures the host key, ends before authenticating, and returns its `SHA256:` fingerprint.
  - `importSurvey`:
    - checks with `command -v rsync` whether the Dokploy host has rsync;
    - sizes each volume and folder with `du -sb`;
    - finds each Dokploy service's running container (`docker ps --filter label=com.docker.swarm.service.name=<appName>` or `com.docker.compose.project=<appName>`).
  - `importForget`: runs the removal line.
  - `agent.SafeName(s string) error` and `SafePath(p, root string) error` (`importsafe.go`) are the only way a Dokploy value enters a command. Every command is built with `shellQuote`.
  - A host key that differs from the pinned one fails with "The Dokploy server's identity changed since you confirmed it. Nothing was copied." The test SSH server is `golang.org/x/crypto/ssh` in process.

- [ ] **Step 1: Write the failing tests:**
  - `TestHostKeyFingerprint`
  - `TestChangedHostKeyStops`
  - `TestSurveyFindsRsyncAndSizes` (in-process server that answers the commands)
  - `TestForgetRunsRemovalLine`
  - `TestSafeNameRefusesShell` (`x; rm -rf /`, `$(id)`, `../x` refused)
  - `TestSafePathStaysUnderRoot`
  - `TestPrivateKeyNotInOutput` (job output and errors never carry the key)
- [ ] **Step 2: Run** `go test ./internal/agent/ -run 'HostKey|Survey|Forget|Safe|PrivateKey'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/agent/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): reach a Dokploy server over a pinned SSH login`.

### Task 8: The helper copies data

**Files:**
- Create: `internal/agent/importcopy.go`, `internal/agent/importcopy_test.go`, `internal/agent/rsyncimage.go`
- Modify: `internal/agent/jobs.go`

**Interfaces:**
- Produces: `importCopy` for one item, streaming progress as `JobLog` lines:
  - **Postgres:**
    - `docker exec <ctr> pg_dumpall --globals-only -U <user>` over SSH, applied with `psql` in the new database's container, skipping the role that already exists;
    - then, for each database (`psql -Atc "select datname from pg_database where not datistemplate"`), `pg_dump -Fc` streamed into `pg_restore --clean --if-exists --no-owner --exit-on-error -U <user> -d <db>`. Databases other than the main one are created first.
  - **Redis:** `docker exec <ctr> redis-cli -a <pw> BGSAVE`, waited on with `LASTSAVE`, then the `dump.rdb` file from the volume is copied with the new Redis stopped.
  - **Files** (volumes, folders, and the data of databases that come over as apps): rsync over SSH, `rsync -a --delete --numeric-ids --info=progress2`.
    - On the target it runs in the pinned image `rsyncimage.Ref` (an image with `rsync` and `openssh-client`, pinned by digest the way `ResticImage` is). The target volume is mounted, and the key is passed through a temporary file in a tmpfs.
    - On the Dokploy side it runs as `--rsync-path=rsync`, reading `/var/lib/docker/volumes/<name>/_data` or the bind folder.
    - Without rsync there, it falls back to `tar -C <dir> -cf - .` over SSH into `tar -xf -` in a helper container, after emptying the target.
  - **Images:** `docker save <image>` over SSH into the local `docker load`.
  - The result gives `CopyStat{Bytes, Files int64; Seconds float64}`, which feeds the switch estimate.

- [ ] **Step 1: Write the failing tests** (the fake SSH server from Task 7, with a fake command runner; one integration test behind the existing Docker test tag):
  - `TestPostgresCopyStreamsEachDatabase`
  - `TestRedisCopyWaitsForSave`
  - `TestFilesUseRsyncWithDelete`
  - `TestFilesFallBackToTar`
  - `TestImageSaveLoad`
  - `TestCopyProgressLines`
  - `TestCopyRefusesUnsafeNames`
- [ ] **Step 2: Run** `go test ./internal/agent/ -run 'Copy|Redis|Files|ImageSave'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/agent/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): copy a Dokploy service's data straight to this server`.

### Task 9: The helper checks both sides

**Files:**
- Create: `internal/agent/importcheck.go`, `internal/agent/importcheck_test.go`

**Interfaces:**
- Produces: `importCheck` returns `Counts []Count{Item, What /* "<db>.<table>" or "files" */ string; There, Here int64; NewestThere, NewestHere string}`.
  - **Postgres:** per database and per table, `select count(*)`. For tables with a `timestamp` or `timestamptz` column, `max(<the first such column>)`. Both sides run the same query text.
  - **Files:** `find <dir> -type f | wc -l` and `du -sb` on both sides.
  - `importer.Equal(counts) (bool, []string /* plain differences */)` lives on the control server (Task 11).

- [ ] **Step 1: Write the failing tests:**
  - `TestCheckCountsEveryTable`
  - `TestCheckNewestRow`
  - `TestCheckFiles`
  - `TestCheckSameQueryBothSides`
- [ ] **Step 2: Run** `go test ./internal/agent/ -run Check`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/agent/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): count both sides of a copy`.

### Task 10: Building the project and copying

**Files:**
- Create: `internal/importer/build.go`, `internal/importer/run.go`, tests beside them
- Modify: `internal/importer/actions.go`, `cmd/brain/serve.go`

**Interfaces:**
- Consumes: Tasks 3 to 9; `projects.CreateEnvironment`, `services` and `databases` creates, `compose.PlanWith`, `variables.Insert`, `domains` add, `integration.registry.add`, `deploys.Engine.RunJob`.
- Produces:
  - `import.plan {id}` maps the project (Task 3) and stores the items.
  - `import.build {id, targets{dokployEnvId: serverId}}` creates, staged and not deployed:
    - the Stackstead project and environments, with their branches;
    - the databases with Dokploy's credentials (`CreateWith`);
    - the apps, with `Aliases: [<Dokploy appName>]`, their variables and domains;
    - the Compose stacks through `PlanWith`;
    - the scheduled services from Dokploy schedules;
    - the registry logins.
  - `import.copy {id, itemIds}` runs `importCopy` per item on the target helper:
    - the databases first, then the files, then the images;
    - then a deploy of the web services only (those with a domain), on their temporary addresses;
    - then `importCheck`, stored as the information check with its time.
  - Workers and scheduled services stay undeployed (staged).
  - `importer.Runner{Pool; Jobs; Engine; Box; Logf}` runs one move at a time per workspace.

- [ ] **Step 1: Write the failing tests** (fake jobs runner and fake Dokploy):
  - `TestBuildMakesProjectEnvironmentsAndBranches`
  - `TestBuildKeepsDatabaseCredentialsAndAlias` (Review Focus 4: the app's `DATABASE_URL` from Dokploy is kept as is; the database answers to Dokploy's name)
  - `TestBuildResolvesVariablesWithoutSharedOnes`
  - `TestCopyOrderDatabasesFilesImages`
  - `TestOnlyWebServicesDeployBeforeSwitch`
  - `TestInformationCheckDoesNotBlock`
- [ ] **Step 2: Run** `go test ./internal/importer/`. Expected: FAIL.
- [ ] **Step 3: Implement**, and wire the runner in serve.go.
- [ ] **Step 4: Run** `go test -p 2 ./internal/importer/ ./cmd/brain/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(importer): build the Stackstead project and copy each service`.

### Task 11: Switch, start on Dokploy again, DNS, finish

**Files:**
- Create: `internal/importer/switch.go`, `internal/importer/finish.go`, `internal/importer/dns.go`, tests beside them
- Modify: `internal/importer/actions.go`

**Interfaces:**
- Produces:
  - `import.switch {id, itemIds}`, after the confirmation: the design's switch steps 1 to 5, in that order. Stop the temporary copy; stop on Dokploy (`Stop`); the last copy; the gating check (`Equal`); start here with domains, schedules and workers.
    - On a check failure the item is `failed`, with the differences. The new service stays stopped; the Dokploy one stays stopped.
  - `import.start_on_dokploy {id, itemId}`: `compose.deploy` for a stack-kind compose, and `*.start` for everything else.
  - `importer.Estimate(stats []CopyStat) time.Duration`, for the confirmation.
  - `importer.Records(domains, targetIP) []Record` and `CheckRecords(ctx, resolver) ([]RecordState, error)`:
    - polled every minute per switched item until all point at the target;
    - Cloudflare-made records are changed through `Cloudflare.Ensure`;
    - the TTL is read and shown with the advice.
  - `import.finish {id}`, when every item is `switched` or `stays`:
    - `importForget` per host;
    - the sealed keys are deleted;
    - the report is kept in Activity (no secrets);
    - the state becomes `finished`.
    - If `importForget` fails, finish still completes, and the screen keeps the removal lines.

- [ ] **Step 1: Write the failing tests:**
  - `TestSwitchOrder` (the recorded calls: stop new, stop Dokploy, copy, check, start)
  - `TestWritesUpToStopArrive` (Review Focus 1, with a fake source changing between the first copy and the stop)
  - `TestTemporaryWritesDoNotSurvive` (rsync `--delete`)
  - `TestMismatchBlocksStart`
  - `TestStartOnDokployStackUsesDeploy` (Review Focus 5)
  - `TestStartOnDokployApplicationUsesStart`
  - `TestEstimateFromCopySpeed`
  - `TestRecordsAndCheck`
  - `TestOnlyOurCloudflareRecordsChange`
  - `TestFinishForgetsKeysEvenAfterFailure` (Review Focus 2)
  - `TestFinishNeedsEveryItemSettled`
- [ ] **Step 2: Run** `go test ./internal/importer/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -p 2 ./internal/importer/ ./internal/agent/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(importer): switch a service, and finish the move`.

### Task 12: The importer API

**Files:**
- Create: `internal/api/import_handlers.go`, `internal/api/import_handlers_test.go`
- Modify: `internal/api/router.go`

**Interfaces:**
- Produces (owners only):
  - Reads:
    - `GET .../imports` (the moves);
    - `GET .../imports/{id}`: the move with its hosts and SSH lines, its items with grades, notes, state, counts, copy time and logs, and the records with their state.
  - Writes:
    - `POST .../imports`: connect;
    - `POST .../imports/{id}/choose`;
    - `POST .../imports/{id}/hosts/{serverId}/confirm`;
    - `POST .../imports/{id}/plan`, `/build`, `/copy`, `/switch`, `/finish`, `/cancel`;
    - `POST .../imports/{id}/items/{itemId}/start-on-dokploy`.
  - `GET .../imports/{id}/report` downloads the report as plain text, with no secrets.

- [ ] **Step 1: Write the failing tests:**
  - `TestImportsOwnersOnly`
  - `TestImportShowsLinesAndGrades`
  - `TestReportDownloadHasNoSecrets`
  - `TestOtherWorkspaceNotFound`
- [ ] **Step 2: Run** `go test ./internal/api/ -run Import`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): the importer`.

### Task 13: The importer screens

Waits for the owner's OK on Task 1's drawing.

**Files:**
- Create: `web/src/api/imports.ts`, `web/src/routes/imports/ImportPage.tsx`, `web/src/routes/imports/ImportsPage.tsx`, `web/src/routes/imports/steps/*.tsx`, `web/src/routes/imports/imports.test.tsx`
- Modify: `web/src/shell/new-menu.tsx` (an "Import from Dokploy" item, owners only), `web/src/router.tsx` (`/w/$ws/imports` and `/w/$ws/imports/$id`)

**Interfaces:**
- Produces the five steps from `import-dokploy-2.html`. The page follows the move's state: connect, choose, confirm hosts, report, copy and check, switch, records, finish.
  - Polls every 5 s while copying or switching.
  - The SSH lines have copy buttons.
  - The fingerprint is confirmed by typing nothing: a button with the fingerprint shown, and the command to compare it on the server.
  - There is no "Switch back".

- [ ] **Step 1: Write the failing tests:**
  - `only owners see Import from Dokploy`
  - `connect shows each server's SSH line with a copy button`
  - `the report groups by grade with notes`
  - `a mismatch says what differs and offers Start it on Dokploy again`
  - `the switch confirmation names what stops and the estimate`
  - `records are shown until they point here`
  - `finish lists what was removed and what was left`
- [ ] **Step 2: Run** `cd web && npx vitest run src/routes/imports`. Expected: FAIL.
- [ ] **Step 3: Implement** from `import-dokploy-2.html`.
- [ ] **Step 4: Run** the web suite (`--testTimeout=30000`), typecheck and check; look in the browser beside the drawing. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): move a project in from Dokploy`.

### Task 14: Docs, parked issues and the acceptance run

**Files:**
- Modify: `CHANGELOG.md`, `docs/site` (a "Move from Dokploy" guide), `docs/site/astro.config.mjs`

- [ ] **Step 1: File the parked issues** (design section 13).
- [ ] **Step 2: Write the guide** in plain words: what is copied and how; the SSH line and how to remove it; what each grade means; the switch and DNS. Build the site (`npm --prefix docs/site run build`).
- [ ] **Step 3: Post the acceptance run** (design section 12) as a checklist on this task's issue for the owner.
- [ ] **Step 4: Run** `go test -p 4 ./...` and the web suite. Expected: PASS.
- [ ] **Step 5: Commit** `docs: the Dokploy importer guide; Phase 6 changelog`.
