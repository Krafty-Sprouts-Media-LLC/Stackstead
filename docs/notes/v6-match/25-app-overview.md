# G4: an app's Overview blocks (audit item 16)

Closes the last G4 item after the map (#610, #611), the what line (#609) and the restart wiring (#555).

## Done
- Latest deploys: the app's three newest deploys in the environment shown, with "All" to its Deployments tab.
- Code and image: the app's name, and a push to the environment's branch deploys it, with "Change" to its Settings.
- Variables: a link to the app's Variables tab.
- Backups: a link to the Backups page.
- Sizes and copies: a link to the app's Settings, under the parts map.
- Visitors: a block that says "Coming soon" under the map. The server keeps no visitor counts yet, so there are no figures or chart to draw.

## Not done
- The visitor figures, range segment and chart. They need a visitor data source on the server first.
- Live's Environment block and "Import a Compose file" button are already on the page; nothing changed there.

## Checks
- `npx tsc -b` clean; `npx biome check .` no errors (one existing warning, one info); `npx vitest run src/routes/apps` 104 tests pass, including `overview-blocks.test.tsx`.
