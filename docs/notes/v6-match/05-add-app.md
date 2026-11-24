# 05 Add an app

Step 5 of the page order in `docs/notes/v6-rulings.md`: both steps of Add an
app (`redesign/v6/views/add-app.js`), and the first deploy that follows on the
same page. Screenshots (drawing, before, after) are in the pull request.

## What changed

Step 1, Add an app:
- "Where its code is" is the drawing's four-way switch (GitHub, An image, A
  Compose file, From Dokploy). The image and Compose ways are greyed and marked
  Coming soon; Dokploy opens the move, as before.
- The repository list is the drawing's rows (icon, name, owner/name, chevron)
  under a search box with its icon, instead of the old bordered picker.

Step 2, Add \<name\>:
- The chosen repository is the drawing's filled line with "Choose another".
- "What it is" shows each part as an icon tile, name, a mark (Public, Run by
  Stackstead, Private, Exception), what it is, and memory as the drawing's
  switch (128 MB to 1 GB, only what fits the chosen server) with "suggested".
- "Left out, the Stackstead way" is one card per part with the switch "Keep it
  anyway" and, in a filled box, each thing it did beside where it goes now,
  with the drawing's icons. "Its To do" is no longer a section of its own: the
  To do sits in that box, and the Summary still counts it ("Clearer means less").
- "Where it runs" is the drawing's cards with "Fits. N left after".
- "Its address" is a switch (A Stackstead address, My own domain); "Its data"
  likewise. "What it needs" has the count line, key beside value, the empty
  value outlined, and "Show all N". "Decided for you" has the three switches.
- The Summary's button is outline while something is missing and takes the
  person to it, as the drawing's does; Deploy is the dark button.
- First deploy: the page's own heading says Deploying, "is live" or "did not
  deploy"; each step with its time, the last log lines, Open it, Add another
  app, and the app's To do.

## Where

- `web/src/v6/apps/AddAppPage.tsx` (step 1, step 2), new `AddAppParts.tsx`
  (parts and left-out cards) and `AddAppDeploy.tsx` (the first deploy).
- Shared piece, flagged: `web/src/v6/seg.tsx` now takes any content as a
  choice's name (an icon, a Coming soon mark) and a `disabled` list. Other
  uses are unchanged.
- No address, setting or API changed. `web/src/v6/apps/add-app.test.tsx`
  updated, with two tests added.

## How it was checked

`npx tsc -b`, `npx biome check src`, `npx vitest run` (397 tests) and
`npm run build` in `web/`. Screenshots at 1440x900 of the drawing, the page
before and after, with the dev server and the GitHub calls (repositories and
proposal) answered by Playwright with Happy's data from the drawing, since the
cloud machine has no GitHub installation.

## Left as Coming soon

- An image and A Compose file as ways in (ruling 2026-11-24 keeps them greyed).
- The three "Decided for you" switches: the create action cannot take them
  yet, so they show the default, locked, marked Coming soon.

## Not in the live page, because the server cannot say it

- Each repository's one-line description, "pushed N ago", and "Already here".
- "None, keep it private" as an address.
- The one-CPU note ("built on apps-01, runs here"), and the URL itself in the
  Stackstead address line (the proposal does not carry the workspace domain).
- Each left-out line's original configuration (`gzip on`); the server sends the
  job and where it goes, so those are shown.

## Rulings and questions

No new ruling. Questions are in the pull request description.

## For the release notes

Add an app follows the drawing: a four-way "where its code is" switch, repository rows, parts with a memory switch, "left out" cards showing where each job went, server cards, and a first deploy that shows its steps.
