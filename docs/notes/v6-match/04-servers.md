# 04 Servers

Step 4 of the page order in `docs/notes/v6-rulings.md`: the Servers list, and
one server's Overview, Terminal and Settings, matched to `redesign/v6/views/servers.js`.
Before and after screenshots (1440x900, light theme) are in the pull request
description.

## What changed

Servers list:
- One sentence under the title, as drawn ("The control server runs Stackstead; your apps run on the others."). The "needs attention" word and the fleet sentence are gone.
- "Add a server" (was "Add server").
- A line for the control server at the top, linking to its page.
- Each line says how many apps run on it, then its size. State reads "Healthy", or "Running, disk 81% full" from 80%, as drawn. "Reported just now" is gone.

One server, head (all three tabs):
- The state sits beside the name as drawn ("Healthy", "Running, disk 85% full"). The sentence under it shows only when the server is not online.
- The facts line is apps, size and hostname. The Added date and the helper line moved out.
- A row of what the helper reports: Helper, Docker, Proxy (Docker "behind" turns amber). A check the helper has not reported is left out.

Overview:
- Four figures: CPU, Memory, Disk, Network (Load is gone).
- One chart with a CPU, Memory, Disk, Network switch instead of five charts (Load is gone). Disk keeps its 90% alert line. The range buttons stay. The owner ruled the Disk chart stays (PR question 2).
- A column of facts on the right: System, Security (links to Settings), Builds (links to Settings), Backups.
- "What runs here" is unchanged apart from the software versions, which now sit in the head.

Terminal: drawn as the dark terminal, greyed, with its first lines, "Everything typed here will be written to Activity" and Coming soon.

Settings: opens on Disk & clean-up. "General" is gone; renaming a server is the first line of the Danger zone (the name is in the address, so a rename changes the address). Disk & clean-up gained "When the disk passes" (70, 80, 90%) and "Keep logs for" has 7, 14 and 30 days, both Coming soon.

## Where

`web/src/v6/servers/`: `ServersPage.tsx`, `head.tsx` (new `serverState`), `ServerPage.tsx`, `ServerSection.tsx`, `ServerSettings.tsx`, and the tests beside them. No API, address or setting changed.

## How it was checked

- Tests updated for the new words and layout in `servers.test.tsx`, `server.test.tsx`, `peaks.test.tsx`, `builds.test.tsx`, `helper-updates.test.tsx`; the new control line and chart switch are asserted.
- `npx tsc -b`, `npx biome check src`, `npx vitest run`, `npm run build` in `web/`.
- Screenshots of the live dashboard on the dev seed next to the drawing, in the pull request.

## Left as Coming soon

- Terminal itself, and the Disk & clean-up lines (needs the helper).
- The Clear button on the disk warning and "What fills the disk" (needs the helper to measure the disk).
- Firewall and Updates in the head row, and Provider, IP, "Joined" and "full in about 21 days": the helper does not report them and there is no provider record.

## Rulings and questions

Rulings from the review of #467 (2026-11-24): keep the Disk chart in the switch; keep the range buttons; "The control server" line; Rename in Danger zone; the head row shows only what the helper reports. Recorded in `docs/notes/v6-rulings.md`.

## For the release notes

The Servers list and each server's page now follow the new design: the control server on the list, apps per server, what the helper reports, one chart you switch between CPU, Memory and Network, and a column of facts.
