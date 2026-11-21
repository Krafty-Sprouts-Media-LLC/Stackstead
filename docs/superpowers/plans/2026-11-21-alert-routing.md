# Who hears about which alert: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Route each alert by how loud it is (Wake me, Tell me today, Just keep it) to the channels and people that want it, with quiet hours, a mail service per workspace, people's own choices, quiet non-production copies, and channels that report their own failure.

**Architecture:** The alerts engine works out each alert's **route** (its level, its app, whether quiet hours may hold it, and the people it is "theirs" for) and hands it to `notify`. `notify` decides at queue time which channels and people get a row in the outbox (one row per channel, and per person for email), holds Tell me today rows to the end of quiet hours, and at send time folds held rows into one morning message per recipient. Senders tell setup failures from passing ones; channel trouble is reported back through a hook the brain wires to the alerts engine, so `notify` never imports `alerts`.

**Tech Stack:** Go (pgx v5, goose migrations, testcontainers Postgres in tests), React with TanStack Query, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-21-alert-routing-design.md` (approved by the owner 2026-11-21). References: `docs/notes/alert-routing-references.md`. Look: `redesign/v3/alert-channels.html`, `add-channel.html`, `service-notifications.html`.

## Global Constraints

- Levels, in code and API: `wake`, `today`, `keep`. On screen: **Wake me**, **Tell me today**, **Just keep it**.
- Data at risk (always `wake`, whatever the app or copy): `backup-failing`, `backup-late`, `storage-full`, `platform-backup`, `disk-full`, and `stopped` or `crashing` of a database service.
- Severity `outage` is `wake`; `action` is `today`; `advisory` is `keep`, unless data at risk.
- An app is a project. An app marked **matters less**, and every environment that is not the project's production and not marked loud, turn `wake` into `today` (data at risk excepted).
- Default channel levels: `{wake, today}`. `keep` is never emailed.
- People's choices: `all`, `wake`, `mine`, `none`; on screen **Everything**, **Only what wakes me**, **Only what is mine**, **None**. Defaults: owner and admin `all`; developer and viewer `mine`. Instance alerts go to instance admins (default `all`).
- Quiet hours: off by default; suggested 23:00 to 07:00 in the workspace's time zone. `wake` is never held. The installation (workspace nil) has no quiet hours.
- Setup failures pause a channel after **3** in a row. A `wake` row not delivered **15 minutes** after it was queued marks its channel not delivering. First retries: 1, 1, 2, 3, 3 minutes, then 30 minutes, then 2 hours (8 tries in all).
- Wake me reminds **1 hour** after opening, then every 24 hours; Tell me today every 24 hours (`RemindAfter`).
- Secrets (mail password, Telegram token) are sealed as today's channel secrets are, and never returned.
- Copy follows AGENTS.md's message style: plain words, no jargon, sentences that say what happens.
- Migrations are numbered after `00035`; each has a working `-- +goose Down`.

## Review Focus

1. **A person who left the workspace, or whose choice changed, after a message was queued:** they get nothing. Pinned in Task 3 (`TestPersonWhoLeftGetsNothing`).
2. **Quiet hours that cross midnight, and a time zone with a DST jump:** 23:00 to 07:00 holds a 02:00 alert to 07:00 local, also on the night clocks change. Pinned in Task 4 (`TestQuietWindowAcrossMidnightAndDST`).
3. **A workspace with no channel on and no one emailable:** the overview says an outage reaches nobody, and Home shows it. Pinned in Task 6 (`TestOverviewReachesNobody`) and Task 7.
4. **The mail service failing:** email is paused, the "Channel not delivering" alert goes through Telegram and not through email. Pinned in Task 2 (`TestTroubleSkipsTheFailingChannel`).
5. **An alert that opens and resolves during quiet hours:** nothing is sent at all, not even in the morning. Pinned in Task 4 (`TestOpenedAndEndedOvernightSendsNothing`).

---

### Task 1: The level of an alert

**Files:**
- Create: `internal/alerts/route.go`, `internal/alerts/route_test.go`
- Create: `internal/db/migrations/00036_alert_routing_apps.sql`
- Modify: `internal/alerts/alerts.go` (`say` passes the route; new kind `KindChannelFailing = "channel-failing"` in `Kinds`)
- Modify: `internal/notify/outbox.go` (`EnqueueFor` takes a `Route`)

**Interfaces:**
- Produces (in `notify`, so both packages share it):
  ```go
  type Level string // "wake", "today", "keep"
  type Route struct {
      Level     Level
      ProjectID *uuid.UUID   // the app, when the alert is about one
      Mine      []uuid.UUID  // users it is "theirs" for: a deploy's starter, people added to the app
      Skip      *uuid.UUID   // a channel not to use (the one a Channel not delivering alert is about); set in Task 2
  }
  func (d *Deps) EnqueueFor(ctx context.Context, q db.Querier, ws *uuid.UUID, m Message, alertID uuid.UUID, role string, r Route) error
  ```
- Produces (in `alerts`): `func LevelOf(kind, severity string, isDatabase, quietApp bool) notify.Level` (pure) and `func (e *Engine) route(ctx context.Context, q db.Querier, a Alert) notify.Route` (looks up the app, its production mark, matters less, the database flag, and `Mine`; Task 3 fills `Mine`).
- Migration: `projects.matters_less boolean not null default false`, `projects.production_env_id uuid references environments(id) on delete set null` (filled: the environment named `production`, case-insensitive, else the first created), `environments.loud boolean not null default false`, table `project_people (project_id uuid references projects on delete cascade, user_id uuid references users on delete cascade, primary key (project_id, user_id))`.

- [ ] **Step 1: Write the failing tests** in `route_test.go`:
  - `TestLevelOf` table: `("site-down","outage",false,false)→wake`; `("slow","action",false,false)→today`; `("cert-expiring","advisory",false,false)→keep`; `("site-down","outage",false,true)→today`; `("backup-failing","action",false,true)→wake`; `("disk-full","outage",false,true)→wake`; `("stopped","outage",true,true)→wake`; `("deploy-failed","action",false,false)→today`.
  - `TestRouteQuietsNonProduction`: a service in environment `staging` of a project whose production is `production` → `route(...).Level == today` for `stopped`; the same service after `environments.loud = true` → `wake`; a service in `production` → `wake`.
  - `TestRouteMattersLess`: `matters_less = true` → `stopped` is `today`, `backup-failing` stays `wake`.
  - `TestRouteForServerAlert`: `server-silent` on a server → `wake`, `ProjectID == nil`.
- [ ] **Step 2: Run** `go test ./internal/alerts/ -run 'TestLevelOf|TestRoute' -count=1` and see them fail (undefined).
- [ ] **Step 3: Write the migration** (Up and Down) and `LevelOf` / `route`. A service's database flag: `services.kind = 'database'`. A `check` subject resolves through `uptime_checks.service_id`; `backup-storage`, `server`, `installation` have no app.
- [ ] **Step 4: Change `EnqueueFor`** to take the route and store its level on each outbox row (new column in this migration: `notification_outbox.level text not null default 'today'`). Today's channel selection stays (every channel on) until Task 2. `say` calls `e.route(...)`.
- [ ] **Step 5: Run** `go test ./internal/alerts/ ./internal/notify/ -count=1`: PASS.
- [ ] **Step 6: Commit** `feat(alerts): every alert has a level: wake, today or keep`.

### Task 2: Channels take their levels, and report their own failure

**Files:**
- Create: `internal/db/migrations/00037_channel_levels.sql`
- Modify: `internal/notify/channels.go`, `internal/notify/outbox.go`, `internal/notify/senders.go`
- Modify: `internal/alerts/alerts.go` (the trouble hook's target), `cmd/stackstead/...` or wherever `notify.Deps` is built (wire the hook)
- Test: `internal/notify/outbox_test.go` (new or existing `channels_test.go`, `senders_test.go`), `internal/alerts/alerts_test.go`

**Interfaces:**
- Consumes: `Route`, `Level` (Task 1).
- Produces:
  ```go
  // channels
  Channel.Levels []Level            // json "levels"
  Channel.PausedAt *time.Time       // json "pausedAt"; Status() "paused"
  // senders
  type SetupError struct{ Reason string } // implements error; plain-words reason
  // deps
  Deps.Trouble func(ctx context.Context, ch Channel, reason string) // opens or keeps Channel not delivering
  Deps.Fine    func(ctx context.Context, ch Channel)                // clears it
  // actions
  "notify.channel.levels" / "notify.instance.channel.levels": input {id, levels: []Level}, admin
  ```
- Migration: `notification_channels.levels text[] not null default '{wake,today}'`, `paused_at timestamptz`, `setup_fails int not null default 0`.

- [ ] **Step 1: Write the failing tests:**
  - `TestEnqueueByLevel`: channel A levels `{wake}`, B `{wake,today}`: a `today` route queues only to B; a `keep` route queues to neither.
  - `TestSetupFailuresPause`: a fake sender returning `SetupError{"Telegram does not know this chat"}` three times → channel `paused_at` set, `Status() == "paused"`, `Trouble` called once with that reason; a fourth message is not queued to it.
  - `TestPassingFailuresRetryQuickly`: a fake sender returning a plain error: `next_at` after tries 1..5 are now+1m, +1m, +2m, +3m, +3m; no pause.
  - `TestWakeUndeliveredFor15Minutes`: a `wake` row still unsent 15 minutes after `created_at` → `Trouble` called ("not delivered in 15 minutes"); a `today` row the same age → not.
  - `TestTroubleSkipsTheFailingChannel` (Review Focus 4): with email paused and Telegram on, the Channel not delivering alert's rows go to Telegram only.
  - `TestTelegramSetupErrors` (senders_test): Telegram answering 401 and 400 "chat not found" and 403 → `SetupError`; 502 and a timeout → plain error. SMTP: auth refused (535) and sender refused (550/553 on MAIL FROM) → `SetupError`.
  - `TestEditingResetsAndAsksForATest`: saving a paused channel clears `paused_at` and `setup_fails`, and leaves it off until a test arrives (today's rule).
- [ ] **Step 2: Run** `go test ./internal/notify/ -count=1`: FAIL.
- [ ] **Step 3: Implement:** `enqueue` selects channels `where is_on and paused_at is null and $level = any(levels)`; `backoff` per Global Constraints; `Deliver` counts `SetupError`s in `setup_fails` (reset on success), pauses at 3 and calls `Trouble`; a check at the end of each `Deliver` finds channels with a `wake` row unsent for 15 minutes and calls `Trouble` once per channel (not again while its alert is open); a success calls `Fine`. The levels action rejects an empty list ("A channel needs at least one level. To stop it, turn it off.").
- [ ] **Step 4: Wire the hook** where the brain builds `notify.Deps` and `alerts.Engine`: `Trouble` raises `KindChannelFailing` (subject kind `notification-channel`, severity `outage`, so `wake`; title "Not delivering: <name>"; what "<name> could not deliver: <reason>."; matters "Alerts that should reach you there are not arriving."; todo "Open Settings, Notifications, put it right and send a test."); `Fine` clears it. The alert's enqueue excludes the failing channel through `Route.Skip`.
- [ ] **Step 5: Run** `go test ./internal/notify/ ./internal/alerts/ -count=1`: PASS.
- [ ] **Step 6: Commit** `feat(notify): channels take levels, pause on setup failures, and say so`.

### Task 3: A mail service per workspace, and email to people

**Files:**
- Create: `internal/db/migrations/00038_mail_people.sql`, `internal/notify/people.go`, `internal/notify/people_test.go`, `internal/notify/mail.go`
- Modify: `internal/notify/outbox.go`, `internal/notify/senders.go` (`SMTP.Send` to an explicit list), `internal/notify/channels.go` (email channel shape), `internal/deploys/store.go` and `engine.go` (`started_by_user`), `internal/alerts/route.go` (`Mine`)

**Interfaces:**
- Consumes: `Route` (Task 1), channel levels and pause (Task 2).
- Produces:
  ```go
  type Mail struct{ Host string; Port int; TLS string; Username string; From string } // + sealed secret
  func GetMail(ctx context.Context, q db.Querier, ws *uuid.UUID) (*Mail, error)  // nil when none
  type Choice string // "all", "wake", "mine", "none"
  func ChoiceOf(ctx context.Context, q db.Querier, ws *uuid.UUID, user uuid.UUID) (Choice, error) // stored, else the role's default
  func Recipients(ctx context.Context, q db.Querier, ws *uuid.UUID, r Route) ([]Person, error)   // Person{UserID, Email}
  // actions: "notify.mail.save", "notify.mail.test" (+ instance), admin;
  //          "notify.choice.set" input {choice}, any member, for themselves;
  //          "project.notify.set" input {projectId, mattersLess?, people?, productionEnvId?, loudEnvIds?}, developer
  ```
- Migration: table `notification_mail (workspace_id uuid unique null references workspaces on delete cascade, host, port, tls, username, from_addr, secret_sealed bytea)` (one row with `workspace_id null` for the installation); table `notification_choices (workspace_id uuid null, user_id uuid references users on delete cascade, choice text check in ('all','wake','mine','none'), unique (workspace_id, user_id) nulls not distinct)`; `notification_outbox.user_id uuid` and `recipient text not null default ''`; `deployments.started_by_user uuid references users on delete set null`. Data move: per workspace, the first email channel's host, port, tls, username, from and sealed secret become its `notification_mail` row (re-sealed under the mail row's own AAD); every email channel of that workspace is merged into one, whose `config.others` holds all their `to` addresses and whose levels are `{wake,today}`. Down puts the first channel's server settings back on the remaining email channel.

- [ ] **Step 1: Write the failing tests** (`people_test.go`):
  - `TestRoleDefaults`: owner and admin → `all`; developer and viewer → `mine`; a stored `none` wins.
  - `TestRecipientsByLevel`: `wake` route → owners/admins with `all` or `wake`; `today` → only `all`; a developer in `Route.Mine` with `mine` → included for both; anyone with `none` → never; `keep` → nobody.
  - `TestPersonWhoLeftGetsNothing` (Review Focus 1): a row queued for a member who then leaves, or whose choice becomes `none`, is dropped at send time.
  - `TestDeployStarterHears`: a deploy started from the dashboard by a developer fails → `route.Mine` holds that developer; one started by GitHub holds nobody.
  - `TestAppPeopleHear`: a viewer added to the project gets that app's `today` alert.
  - `TestEmailChannelOthersByLevel`: other addresses get only what the email channel's levels say; people are unaffected by those levels.
  - `TestInstanceAlertsToInstanceAdmins`: a workspace-nil alert goes to instance admins only.
  - Migration test (in `internal/db` or `notify`): two email channels with different `to` → one mail row, one email channel with both addresses, still on.
- [ ] **Step 2: Run** `go test ./internal/notify/ ./internal/deploys/ -count=1`: FAIL.
- [ ] **Step 3: Implement** `people.go` (choices, defaults, `Recipients`), `mail.go` (mail row, sealing, test), the email channel's send: one outbox row per person (`user_id`, `recipient` = their email) plus one row for the others list; `SMTP.Send` takes the recipients from the row; at send time a person row is dropped when they are no longer a member or their current choice would not include the row's level (or `mine`). `stale` treats `(channel_id, recipient)` as the place for the "resolved only where opened" rule. `started_by_user` is set from the actor's `UserID` when the actor is a person or a person's token; `route` adds it to `Mine` for `deploy-failed`, and adds `project_people` for every alert of the app.
- [ ] **Step 4: Run** `go test ./internal/notify/ ./internal/deploys/ ./internal/alerts/ ./internal/db/ -count=1`: PASS.
- [ ] **Step 5: Commit** `feat(notify): one mail service per workspace; people choose how much they hear`.

### Task 4: Quiet hours and the morning message

**Files:**
- Create: `internal/db/migrations/00039_quiet_hours.sql`, `internal/notify/quiet.go`, `internal/notify/quiet_test.go`
- Modify: `internal/notify/outbox.go`

**Interfaces:**
- Consumes: levels (Task 1), recipients (Task 3).
- Produces:
  ```go
  type Quiet struct{ On bool; From, Until string /* "23:00" */; Zone string /* IANA */ }
  func QuietOf(ctx context.Context, q db.Querier, ws *uuid.UUID) (Quiet, error) // the installation: Quiet{On: false}
  func (z Quiet) HeldUntil(t time.Time) (time.Time, bool) // the window's end when t is inside it
  // action "notify.quiet.set" input {on, from, until, zone}, admin
  ```
- Migration: `workspaces.time_zone text not null default 'UTC'`, `quiet_on boolean not null default false`, `quiet_from text not null default '23:00'`, `quiet_until text not null default '07:00'`; `notification_outbox.morning boolean not null default false`.

- [ ] **Step 1: Write the failing tests:**
  - `TestQuietWindowAcrossMidnightAndDST` (Review Focus 2): Europe/London, 23:00 to 07:00: 02:00 local → held until 07:00 local the same morning, including on the last Sunday of March and of October; 12:00 → not held; `On: false` → never held.
  - `TestTodayHeldWakeNot`: during the window a `today` row gets `next_at` = window end and `morning = true`; a `wake` row is due now.
  - `TestMorningMessageOnePerRecipient`: three held rows for one channel → one message at 07:00, subject "Overnight: 2 problems still going on" (when two are still open), each line its title and link; a problem sent the day before that ended at 03:02 adds "Slow since 18:10, back at 03:02"; the individual rows are marked sent.
  - `TestOpenedAndEndedOvernightSendsNothing` (Review Focus 5): opened 01:00 and resolved 02:00 → nothing at 07:00.
- [ ] **Step 2: Run** `go test ./internal/notify/ -run 'Quiet|Morning|Overnight|Held' -count=1`: FAIL.
- [ ] **Step 3: Implement** `quiet.go`; `enqueue` holds `today` rows (and Tell me today reminders and "resolved" rows) to the window's end; `Deliver` groups due `morning` rows per `(channel_id, recipient)` into one message and drops the stale ones by today's rules before composing. Times in the message are in the workspace's zone, written `15:04`.
- [ ] **Step 4: Run** `go test ./internal/notify/ -count=1`: PASS.
- [ ] **Step 5: Commit** `feat(notify): quiet hours hold Tell me today for one morning message`.

### Task 5: Wake me reminds after an hour

**Files:**
- Modify: `internal/alerts/alerts.go` (the reminder check at `RemindAfter`)
- Test: `internal/alerts/alerts_test.go`

**Interfaces:**
- Consumes: `LevelOf` / `route` (Task 1).
- Produces: `const WakeRemindFirst = time.Hour`.

- [ ] **Step 1: Write the failing test** `TestWakeRemindsAfterAnHour`: a `wake` alert raised at T, raised again at T+59m → no reminder; at T+61m → one reminder row; at T+2h → none; at T+25h → one. A `today` alert at T+61m → none; at T+24h → one. A snoozed `wake` alert → none.
- [ ] **Step 2: Run** `go test ./internal/alerts/ -run TestWakeReminds -count=1`: FAIL.
- [ ] **Step 3: Implement:** the reminder is due when `last_sent_at` is the opening and `now - opened_at >= WakeRemindFirst` for `wake`, else `now - last_sent_at >= RemindAfter`.
- [ ] **Step 4: Run** `go test ./internal/alerts/ -count=1`: PASS.
- [ ] **Step 5: Commit** `feat(alerts): an alert that wakes you reminds after an hour`.

### Task 6: The API: settings, and where an outage goes now

**Files:**
- Modify: `internal/api/notify_handlers.go`, `internal/api/project_handlers.go` (or where projects' routes live)
- Create: `internal/notify/overview.go`, `internal/notify/overview_test.go`
- Test: `internal/api/notify_handlers_test.go`

**Interfaces:**
- Consumes: Tasks 2 to 4's actions and reads.
- Produces (routes):
  - `GET /api/v1/workspaces/{ws}/notifications` → `{outage: {channels: [{id,name}], people: [{userId,email}], nobody: bool, sentence: string}, quiet: Quiet & {now: bool, next: time}, mail: {configured, host, from, status}, channels: [Channel], roleDefaults}` (and `/api/v1/instance/notifications`).
  - `PUT .../notifications/channels/{id}/levels`, `PUT .../notifications/quiet`, `PUT .../notifications/mail`, `POST .../notifications/mail/test`.
  - `GET /api/v1/me/notifications` → `[{workspaceId, choice, default}]`; `PUT /api/v1/workspaces/{ws}/notifications/me` `{choice}`.
  - `GET /api/v1/workspaces/{ws}/projects/{id}/notifications` → `{mattersLess, people, productionEnvId, environments:[{id,name,loud,quiet}], outageSentence}`; `PUT` the same through `project.notify.set`.
  - `func Overview(ctx, q, ws *uuid.UUID) (OutageReach, error)`; `OutageReach{Channels, People, Nobody bool, Sentence string}`.
- [ ] **Step 1: Write the failing tests:**
  - `TestOverviewSentence`: Telegram "Krafty ops" on with `wake`, owner Kingsley with `all` → sentence "An outage reaches Krafty ops on Telegram and email to Kingsley, at any hour."
  - `TestOverviewReachesNobody` (Review Focus 3): no channel on, no mail service → `nobody: true`, sentence "An outage reaches nobody: no channel is on and email is not set up."
  - API tests: a viewer cannot set levels (403); a developer can set their own choice and a project's matters less; nobody can set another person's choice.
- [ ] **Step 2: Run** `go test ./internal/notify/ ./internal/api/ -run 'Overview|Notif' -count=1`: FAIL.
- [ ] **Step 3: Implement** the routes over the actions (every change in Activity, as today) and `Overview`.
- [ ] **Step 4: Run** `go test ./internal/notify/ ./internal/api/ -count=1`: PASS.
- [ ] **Step 5: Commit** `feat(api): notification settings and where an outage goes`.

### Task 7: The dashboard

**Files:**
- Modify: `web/src/routes/settings/NotificationsSettings.tsx`, `web/src/routes/settings/queries.ts`, `web/src/routes/settings/SettingsPage.tsx` (Your account, Alerts), `web/src/routes/home/attention.ts`
- Create: `web/src/routes/settings/AlertsChoice.tsx`, `web/src/routes/projects/ProjectNotifications.tsx`
- Modify: `web/src/routes/projects/ProjectPage.tsx` (its settings show the Notifications section)
- Test: `web/src/routes/settings/notifications.test.tsx`, `web/src/routes/projects/projects.test.tsx`, `web/src/routes/home.test.tsx`

**Interfaces:**
- Consumes: Task 6's routes.
- Look: `redesign/v3/alert-channels.html` (status line, channels with levels and state, quiet hours, who gets email) and `service-notifications.html` (per app), without the webhook and the weekly summary.

- [ ] **Step 1: Write the failing tests:**
  - Notifications page shows the outage sentence first, in the warning tone when `nobody`; each channel shows three switches labelled Wake me, Tell me today, Just keep it and its state (Tested, Waiting for a test, Paused: <reason>); turning off the last level is refused with the API's message; quiet hours show "Not quiet now. It starts at 23:00." or "Quiet now until 07:00."; the mail service form saves and tests.
  - Your account, Alerts: one row per workspace with the four choices and "(your role's default)" beside the default.
  - Project notifications: matters less switch, also tell (members picker), which environment is production, and per other environment "Quiet (waits for the morning)" or "As loud as production".
  - Home: when `nobody`, a needs-attention item "An outage would reach nobody" linking to Settings, Notifications.
- [ ] **Step 2: Run** `cd web && npx vitest run src/routes/settings src/routes/projects src/routes/home.test.tsx`: FAIL.
- [ ] **Step 3: Implement** the screens with the existing kit components and query helpers.
- [ ] **Step 4: Run** the same command, then `npx biome check src && npx tsc --noEmit -p .`: PASS. Check the page in the browser beside the v3 drawing, light and dark.
- [ ] **Step 5: Commit** `feat(web): who hears about which alert`.

### Task 8: Guide, changelog and the acceptance list

**Files:**
- Modify: `docs/site/src/content/docs/alerts-and-uptime.md` (a section "Who hears about it"), `CHANGELOG.md` (`[Unreleased]`, Added: Phase 8, second part), the routing issue (acceptance checklist from the spec's section 14).

- [ ] **Step 1:** Write the guide section: the three levels and what falls in each, data at risk, quiet hours, people's choices, an app's matters less and its quiet copies, a channel that pauses itself, and "If it doesn't work". The changelog says that after updating, a slow site no longer reaches Telegram at night, and that email channels became one mail service.
- [ ] **Step 2: Run** `cd docs/site && npm run build`: Complete.
- [ ] **Step 3: Commit** `docs: who hears about which alert`.

---

## Left to the implementer

- Channels that are on today were tested (a channel turns on only when its test arrives), so they keep working; nothing to move for the spec's "existing channels" rule beyond the levels default.

- Where `notify.Deps` and the alerts engine are built and wired (follow how `Cause` was wired for the prober).
- Indexes for the new outbox columns, if a query plan needs them.
- The exact layout of the morning message beyond its subject and lines.
