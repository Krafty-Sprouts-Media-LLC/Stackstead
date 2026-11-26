# G4: the parts map (audit item 17)

## Done in this PR
- Traffic moves along each healthy wire (v6 `.flow`), animated with `wire-flow`; reduced motion keeps the still line.
- Each part's node has a tooltip: its state, and "Reached from the internet." or "Private, found by name."
- A key under the map says which parts are reached from the internet and that a part opens when clicked.

## Not done (blocked on the map API, not the frontend)
- Icons per kind (proxy, web, worker, job). The map API sends only `app` and `database`.
- Copies pips, the exception flag and "Outside the server" parts. The map API sends none of these.
- The proxy, web, worker and job layers. They need the kind detail above.
These need the map endpoint to carry more fields; the frontend waits on that.

## Checks
- `npx biome check src`: one warning in an untouched file.
- `npx tsc -b`, `npx vitest run` (62 files, 493 tests), `npm run build`.
- Screenshot: `19-parts-map-screens/after-parts-map.png` (telema, 1440x900 light).
