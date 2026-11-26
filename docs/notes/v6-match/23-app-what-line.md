# G4: the app's "what" line

Audit item 17's sibling in the Overview header (`14-gap-audit.md`): the app's one-sentence description now shows under the app name in the app header.

## Change
- `web/src/routes/apps/app-header.tsx`: `AppHeader` takes an optional `description` and renders it as a muted line under the title when it is not empty.
- `web/src/routes/apps/AppTop.tsx`: passes `p.description` (from the project, set with `PUT .../projects/<id>/description`).

## Not in this step
- Editing the line from the UI. The admin edit path is a later step; until then the line shows only when set through the API.

## Checks
- `npx tsc -b` clean; `npx biome check .` no errors (one existing warning, one info); `npx vitest run src/routes/apps` 101 tests pass.
