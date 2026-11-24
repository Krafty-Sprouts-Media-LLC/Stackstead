# 09 Settings

Step 9 of the page order in `docs/notes/v6-rulings.md`. Drawing:
`redesign/v6/settings.js` (`SETTINGS.workspace`, `SETTINGS.app`, `SETTINGS.server`)
and the engine at its foot. Pages: `web/src/v6/settings/ws/WorkspaceSettings.tsx`,
`web/src/v6/apps/AppSettings.tsx`, `web/src/v6/servers/ServerSettings.tsx`, all on
`web/src/v6/settings/engine.tsx`. Screenshots (drawing, before, after; 1440x900
light) are in the pull request description, not in the repository.

## What changed

The engine (Find a setting, Only what I changed, dot and Reset, the ⓘ card,
Coming soon) and every section of the three Settings pages already followed the
drawing. This step compared them line by line, on the dev seed, and closed the
lines that were missing:

| Page | Drawing line | Before | Now |
|---|---|---|---|
| App, Deploy behaviour | A newer push replaces an older one | Missing | Greyed, Coming soon |
| App, Scheduled jobs | If a job is still running when the next is due | Missing | Greyed, Coming soon |
| App, Notifications | Slow or failing requests, A deploy went live, Send to | Missing | Greyed, Coming soon |
| App, Danger zone | Stop every part | Missing | Greyed, Coming soon |

## Where

`web/src/v6/apps/AppSettings.tsx`, `routes/services/service.test.tsx`,
`CHANGELOG.md`. No address, setting or API changed. Server settings are done in
#467 (Rename in the Danger zone, opens on Disk & clean-up) and untouched here.
No auth, secret or write-path code is touched.

## How it was checked

- Test added in `service.test.tsx`: Deploy behaviour shows the new push line as Coming soon, and the Danger zone has Stop every part.
- In `web/`: `npx tsc -b`, `npx biome check src`, `npx vitest run`, `npm run build`. No Go changed.
- Every label of the drawing's app and workspace sections was compared with the live page on the dev seed.

## Left as Coming soon / still different

- **A part chooser above an app's Settings** (web / worker). The drawing's Settings are for the app as a whole; the server keeps them per part. Same cause as question 1 of #468.
- **Lines that follow the app's own source.** The drawing shows Repository, Branch, Release command, Build cache for a repository app and Image, Version, Registry login for an image app; the live page shows the set that fits the app, and Telema on the seed is an image app.
- **Real data instead of the drawing's lines**, kept because they work: Health check (the four kinds), Run on a schedule, Name of this part, Delete a part, Deploy group, Published ports, Start command.
- **Workspace, Where alerts go and Backups** list real channels, storages and policies where the drawing has Email, Telegram, "Every night at" and "Kept for" switches. Those are the same settings, set on the channel or the policy.
- **The Suggested banner** ("Worker memory 1 GB, Apply") is the Assistant's; it is not part of Settings.

## Rulings and questions

No new rulings. Questions are in the pull request description.

## For the release notes

An app's Settings show every line the drawing does, with the ones the server cannot keep yet greyed and marked Coming soon.
