# 00 Dev seed

Step 0 of the page order in `docs/notes/v6-rulings.md`: sample data, so each
page can be matched to its drawing with something on screen.

## What changed

- `go run ./tools/task dev` loads a sample workspace, "Krafty Sprouts Media",
  into an **empty** dev database and the sign-in page offers
  "Sign in as kingsley@kraftysprouts.example" (no password).
- The sample is `redesign/v6/data.js` in Go (`internal/devseed/sample.go`):
  11 apps with their parts, 3 servers, 15 deployments, 3 open and 3 solved
  alerts, and Telema's variables.
- `STACKSTEAD_DEV_SEED=0` in the shell keeps the database empty. A database
  that already has any project is left alone.

## Where

- `internal/devseed/` (new): `sample.go` data, `seed.go` the actions and servers,
  `history.go` deployments and alerts, `seed_test.go`.
- `cmd/brain/serve.go`: runs the seed after the registry is complete, and keeps
  the sample servers reporting while the dev server runs (`KeepOnline`).
- `internal/config/config.go`: `DevSeed`, honoured only where `DevSignIn` is
  (plain HTTP on localhost, loopback only). `tools/task/main.go`: `dev` sets it.
- `AGENTS.md` (the `dev` row) and `CHANGELOG.md`. No API, address or setting
  changed for installed control servers.

## How the seed writes

Through `actions.Registry.Execute`, as the owner (Activity records each):
`server.join_code.create`, `project.create`, `environment.create`,
`service.create`, `service.update_settings`, `database.create`,
`database.link`, `variable.set`, `domain.add`.

Three kinds of fact have no action because only a helper or the engine ever
reports them, so the seed writes them the way those do (see question 1):
- a server joining (the real `/join` handler, with a made certificate request),
  its hello and an hour of samples (`metrics.Insert`), then a heartbeat;
- first-time setup for the owner and workspace (`auth.Setup.Complete`);
- the engine's records: deployments (`deploys.Create`, `SetStatus`, then the
  drawing's times), "live" (`deploys.ApplyStaged`, `services.status`), and
  alerts (`alerts.Engine.Raise` and `Clear` with a set clock).

## How it was checked

- `go test ./internal/devseed` (new, written first): fills an empty installation
  (counts of servers, apps, databases, domains, deployments, alerts; everything
  live; servers online with samples; Activity exists for each action), a second
  run changes nothing, and a workspace that already has projects is left alone.
- `go test ./internal/config ./tools/task ./cmd/brain`.
- Ran `go run ./tools/task dev` on a fresh dev database and signed in:
  Home, Apps, Servers, Deployments, Alerts and Activity show the sample.
  Screenshots are in the pull request.

## Left as Coming soon

Nothing in the dashboard. What the seed cannot show, because only a running
helper can report it, so those parts of the drawing stay different until a
real server runs (listed as the PR's remaining differences):
- Requests, response times and "Up, last 30 days" (no traffic or checks).
- Part states other than running, and per-part memory and CPU use. The alert
  rules run on the live data and see no failing worker, so a minute after
  start the Telema alert is resolved and Home shows 2 things instead of 3.
- Activity times: every row is the moment the seed ran (an action cannot date
  itself in the past); deployments and alerts do carry the drawing's times.
- Backups, GitHub repositories, people beyond the owner, the To do and
  exceptions lists, and the control server's own server row.

## Rulings and questions

No new ruling. Questions are in the pull request under "Questions for review".

## For the release notes

Development machines get a sample workspace from `go run ./tools/task dev`
(11 apps, 3 servers, deployments and alerts). Installed control servers are
unchanged.

## Screenshots

1440x900, light theme, signed in by the dev sign-in, in `00-screens/`:
the drawing's Home ([drawing-home](00-screens/drawing-home.png)) and the live
[Home](00-screens/live-home.png), [Apps](00-screens/live-apps.png),
[Servers](00-screens/live-servers.png), [Deployments](00-screens/live-deployments.png),
[Alerts](00-screens/live-alerts.png) and [Activity](00-screens/live-activity.png).
