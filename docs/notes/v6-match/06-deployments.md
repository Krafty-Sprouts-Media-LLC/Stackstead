# 06 Deployments and one deployment

Step 6 of the page order in `docs/notes/v6-rulings.md`. The drawing
(`redesign/v6/views/more.js` `VIEWS.deployments`, `apps.js` `depRow`, `app.js`
`depBody`) has one list and an in-place open; it has no page for one
deployment. Screenshots (drawing, before, after) are in the pull request.

## What changed

- **One list, no sections, no filter.** "Running now" and "Every deployment"
  headings and the state filter are gone. Show older pages back (the same
  default as Activity, ruling 2026-11-23) and appends, so Live and Replaced
  stay right across pages.
- **The line** follows `depRow`: the app in grey before the message, then state,
  mono commit, who or what started it with the time, and "took" (a running
  one shows its clock). A non-production environment is part of the grey name
  ("Telema · pr-142"). Parts, the right-hand "2 min ago" and the chevron are gone.
- **States.** Succeeded is "Live" until a newer succeeded deployment of the same
  service; then "Replaced" (muted tick). Cancelled has the ban icon. A failed
  line says "Failed at build".
- **Actions at the right:** Cancel (running), Explain (failed, only where the
  assistant is on), Roll back to this (Replaced, one service, developers and up,
  with the same confirmation text as the app's tab).
- **Opened in place:** a running deployment opens by itself. Steps are the
  drawing's rows (mark, name, time, indented 30 px), and the end of the log in
  the terminal block with the step named on each line. "Open the deployment"
  stays as a quiet link to the pipeline page.
- **One deployment** (`/$ws/deployments/$id`, the pipeline page) is not in the
  drawing and is left as it is.

## Where

- `web/src/v6/deployments/DeploymentsPage.tsx`, `deployments.test.tsx`.
- `CHANGELOG.md`. No address, setting or API changed.
- No shared component changed.

## How it was checked

`npx tsc -b`, `npx biome check src`, `npx vitest run` (all pass), `npm run build`.
Tests: one list without filter, a running one opens by itself, Replaced and the
single Roll back, Show older, empty state, steps and failed log. Screenshots at
1440x900, light theme, in the pull request.

## Left as Coming soon

Nothing the drawing shows is missing from the server. Left out because the
fixture is drawing-only: "Give builds 2 GB and retry" (the drawing's one-off
Beleteye fix); the failed line has Explain and the pipeline page has Retry.

## Rulings and questions

No new ruling. Questions (defaults built) are in the pull request.

## For the release notes

Deployments now shows one plain list like the drawing: what is live, what was
replaced, what failed, with Cancel, Explain and Roll back on each line.
