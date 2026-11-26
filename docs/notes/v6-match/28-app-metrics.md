# G5: an app's Metrics, whole app (audit item 3)

## Done
- The Metrics tab opens with the whole app: memory and CPU of all its parts added up over 24 hours or 7 days, and a row per part with what it uses now.
- Each part's own requests, errors, limits and Suggest an alert stay below, under "Each part's own", until the part picker goes (item 19).

## Not done
- The requests and "Half answer within" charts for the whole app. The API gives them per part only; summing them needs the same aggregation as memory and CPU, after the picker step.
- "Against yesterday" stays on the part's own view, where the data is.

## Checks
- `npx tsc -b` clean; `npx biome check .` no errors (one existing warning, one info); full `npx vitest run`: 65 files, 497 tests pass.
