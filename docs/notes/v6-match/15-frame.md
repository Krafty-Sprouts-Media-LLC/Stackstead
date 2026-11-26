# 15 The frame (gap G1)

Step G1 of the order in `docs/notes/v6-match/14-gap-audit.md` (the owner's
go-ahead, 2026-11-26). Items 11 to 13 of the audit, and part of 15 and 14.
Screenshots of the drawing and the live page are in the pull request
description.

## What changed

- **The window never scrolls; the page area does** (audit 11). The frame is
  the screen's height and `main` scrolls on its own, so the scroll bar sits
  beside the Assistant dock as in v6 (`redesign/v6/app.css` `.scroll`).
- **Where you are** (audit 13). The crumbs are v6's: "Apps › Telema" on an app,
  "Servers › control-01" on a server, "Control server" on the control server
  (it no longer says "Page not found"). The New pages read "Add an app" and
  "Add a server".
- **The deploying pill names the app** when one is deploying ("biobele
  deploying"), and links to that app's Deployments. Two or more say "N
  deploying" and link to Deployments.
- **A busy line under the top bar** moves while something deploys (v6's
  `.busy`).
- **The bell is a link to Alerts**, with the open count and red for an
  outage. Its popover is gone (the v6 bell is a link).
- **The sidebar's control server line** shows "Healthy, <version>" with a
  green dot, "Updating, <step>" while it updates, and a blue Update tag when
  a newer version is ready (audit 12). Its update text now comes from the
  update state, not "Update ready, …".
- **The changes bar floats** over an app's pages (v6's `.pending`): a dark bar
  at the bottom with Review, Discard all and Deploy (audit 15, on app pages).
- `pageLabel` knows `control`, so the control server's crumb reads "Control
  server".

## Where

- `web/src/shell/shell.tsx`: the frame, the top bar (`Crumbs`, `BellLink`,
  the busy line, the pill), and `ControlLine`.
- `web/src/shell/nav.ts`: the `control` label.
- `web/src/shell/Bell.tsx`: deleted (its popover is replaced by the link).
- `web/src/routes/apps/part/StagedBar.tsx`: the floating bar.
- Tests: `shell.test.tsx`, `routes/alerts/alerts.test.tsx`,
  `routes/imports/imports.test.tsx` (the breadcrumb is named "You are here"
  as in the drawing).

No address, setting or API changed.

## How it was checked

- `npx tsc -b`, `npx biome check src` (one warning in an untouched file,
  `autoFocus` in a dialog, not from this change), `npx vitest run` (62 files,
  491 tests), `npm run build`.
- New test: the top bar says "Control server" on the control server page, has
  no "Page not found", and the bell links to `/w1/alerts`.
- Changed tests: the control line (Healthy, and an Update tag rather than a
  text), the deploying link (`/w1/apps/<id>/deployments`), the bell as a link.
- In the dev server with the seed data: the window's scroll height equals the
  viewport (900 px) while the page area scrolls; the app page's crumbs read
  "Apps › Beleteye".

## G1b: the owner's answers (2026-11-26)

- **The control server line for everyone.** A new read, `GET /api/v1/control`
  (any signed-in member), gives its name, running version and whether a newer
  version is ready. The offer and progress stay with instance admins. The
  sidebar reads it for everyone; admins also see "Updating, <step>".
- **The control server's name.** A migration (`00051_control_name.sql`) adds
  `instance.control_name`, default "control-01", set at setup. This is the one
  schema change in G1b. Renaming it from Settings is G7 and not built here.
- **The changes bar on every page.** It moved out of the app pages into the
  frame (`web/src/shell/ChangesBar.tsx`). It reads each environment's staged
  changes through the existing staged endpoint, shows the app open now or the
  first app with changes, and names it: "in Customer Portal, production". The
  app pages no longer draw their own bar.

## Left as Coming soon or not done

- **"Updating, N%".** The update state gives a step (downloading, backing up,
  updating), not a percentage. The line shows the step.
- **Reading staged changes for every app** is one request per environment,
  not one workspace-wide endpoint. Fine at the current size.
- **The Assistant dock** still runs under the top bar, not the full height
  (v6). Part of G3.

## Rulings and questions

- Owner rulings on the three questions (2026-11-26): the control server line
  for everyone (name and running version; "a newer version is ready" only),
  the server's own name ("control-01", renamable in its Settings), and the
  changes bar on every page naming the app.
- Question for review: the workspace-wide staged read is built from the per-
  environment endpoint. Default built: that; a dedicated endpoint if preferred.

## For the release notes

The window no longer scrolls: each page scrolls in its own area, and the
top bar shows where you are, the deploy and the open alerts. The sidebar
shows the control server's state and an Update tag when a newer version is
ready.
