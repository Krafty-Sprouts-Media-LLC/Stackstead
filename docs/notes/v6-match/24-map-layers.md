# G4: the map's kinds, exception flag and outside node

Follows the map backend (#610), which sends each part's role (web, worker, job, database, cache, search, files, proxy), its exception, and outside parts.

## Drawn now (web/src/routes/apps/parts-map.tsx)
- One icon per role: web (globe), worker (cog), job (clock), database (database), cache (zap), search (magnifier), files (folder), proxy (network).
- Exception flag: a warning triangle on the part, with its text as the accessible name and in the tooltip.
- Outside the server: a dashed outline with no state dot; its state reads "Outside the server" and its tooltip gives where it is.

## Not drawn yet
- The proxy as its own layer in front of the web parts. The proxy sits in the "Runs its code" column for now.
- The Overview blocks (Visitors, Deploys, Code/Image, Backups, Variables, Sizes and copies). These are the next G4 PR, which closes G4 with this one.

## Checks
- `npx tsc -b` clean; `npx biome check .` no errors (one existing warning, one info).
- `npx vitest run src/routes/apps`: 103 tests pass, including `parts-map.test.tsx` (exception flag, outside node, cache icon row, proxy column).
