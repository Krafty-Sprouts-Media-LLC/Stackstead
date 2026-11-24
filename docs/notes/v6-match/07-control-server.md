# 07 The control server and Add a server

Step 7 of the page order in `docs/notes/v6-rulings.md`.
Before and after screenshots (drawing, before, after; light theme) are in the pull request description, not in the repo.

## What changed

- **Control server head:** the dark tile of the drawing instead of the blue update icon; the line under the name reads "Control server, Runs Stackstead <version>, address"; an "Ask" button (shown once the Assistant is set up) like the other server pages.
- **Control server Overview:** the drawing's two columns, with the side column saying "Runs only Stackstead" (moved out of the head line). A ready update has "What changes?" (opens the Assistant) and "Update now" (to Settings, Updates), as in the drawing.
- **Add a server:** "Name it, and what it will do" with the three choices of the drawing; the name starts as the next free one (apps-03 after apps-02) instead of empty; the page sits in the same column as the other pages, with the form at the drawing's width.

## Where

`web/src/v6/settings/ws/ControlPage.tsx`, `web/src/v6/servers/AddServerPage.tsx`, `web/src/v6/servers/addserver.test.tsx` (new). No address, setting or API changed.

## How it was checked

- New test for Add a server (next free name, the greyed choices). Ran `tsc -b`, `biome check`, the full `vitest run` and `npm run build`.
- Screenshots of the drawing and the live dashboard on the dev seed, before and after (in the PR).

## Left as Coming soon / still different

- The control server's own CPU, memory, disk and network, its provider and its database size: the control server does not report them yet (the drawing shows them for "control-01"). Shown greyed with "Coming soon".
- The control server's Terminal tab: already "coming soon"; there is no shell from the browser yet.
- Health strip under the head (Helper, Docker, Proxy, Firewall, Updates): no data for the control server yet; left out rather than invented.
- Choosing what a new server does (builds and apps): the join command carries no choice yet; shown greyed.
- Add a server: the drawing shows the command at once and a countdown, and a joining checklist (called in, what it is, system updated, Docker, checked from outside). Live needs "Get the command" because the code is single use and made on request; it shows the expiry time and "Waiting for … to call in". The checklist and "Or have Stackstead create one at Hetzner" are not built.
- Settings tab: the live one is a superset of the drawing's four sections (it adds People, Workspaces, AI), and Updates is the real schedule and release source rather than three lines, as the rulings put people and workspaces under the control server's Settings. The live page is named "The control server", not "control-01", since that is a seed name.

## Rulings and questions

No new rulings. Questions are in the PR description.

## For the release notes

The control server page and Add a server follow the new design: the head and columns match, and what Stackstead cannot show yet is marked Coming soon.
