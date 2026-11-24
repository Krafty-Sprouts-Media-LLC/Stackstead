# 01 Home

Step 1 of the page order in `docs/notes/v6-rulings.md`. Depends on the dev seed (PR #461).
Before and after screenshots (drawing, before, after; light theme) are in the pull request description, not in the repo.

## What changed

- **Ask why** beside each item in "For you" (the drawing's sparkle button). It opens the Assistant about that alert, server, disk or failed deploy, passing ids only.
- **Now**: a running deploy is named by its app ("biobele is deploying f3a90c1"), not by its part ("web"), and shows how long it has run.
- **Empty server**: an online server with nothing on it gets the drawing's suggestion "test-01 joined 1 min ago and has nothing on it" with "Add its first app", and its lane says "Empty. Add its first app".

## Where

`web/src/v6/home/HomePage.tsx`, `web/src/v6/home/attention.ts` (new optional `about` on each item), `web/src/v6/home/home.test.tsx`. No address, setting or API changed. No shared component changed.

## How it was checked

- New unit test for `attention().about`. Ran `tsc -b`, `biome check`, full `vitest run` (396 pass) and `npm run build`.
- Screenshots of the drawing and the live dashboard on the seed, before and after (in the PR).

## Left as Coming soon / still different

- Inline fixes under each problem (memory sizes with "Apply and restart", "Give builds 2 GB and retry", "Clear 9.4 GB of old images", Approve/Not now suggestion): no action in the registry does these yet, so the row keeps its "Open it" button. See question 1.
- Traffic figures and chart, "Up, last 30 days": the dev seed has no traffic or address checks; they show a dash and say why.
- Control server row in "Where everything runs", "Update now" and "What changes?": needs the control server page (step 7). See question 2.
- Activity lines read "Alerts Telema's worker is back after 41 minutes." (real activity text); the drawing's "You deployed Telema" style needs the activity page's wording (step 8).
- Parts count (33, drawing 36) and times are seed data.

## Rulings and questions

No new rulings. Questions are in the PR description.

## For the release notes

Home: "Ask why" on what needs you, deploys named by app with how long they have run, and a suggestion to put an app on an empty server.
