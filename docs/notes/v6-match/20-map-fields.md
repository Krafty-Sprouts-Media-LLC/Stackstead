# G4: the map's per-part roles, icons and copies (audit item 17, the rest)

Owner ruling: the rest of item 17 is part of G4.

## Backend (read-only)
- The app map now sends each part's `role`: `web` (listens on a port), `job` (has a schedule), `database`, or `worker` (neither). Derived from the part's kind, port and schedule in `partRole` (`internal/api/app_map_handlers.go`), tested in `app_map_role_test.go`.
- It also sends `replicas`, the copies the part is set to run.

## Frontend
- Each part has its icon by role: a globe (web), a cog (worker), a clock (job), a database (database).
- Web parts with more than one copy show a pip per copy.
- Layers are unchanged: visitors, what runs code, what keeps data.

## Not in this PR (no data yet)
- **Proxy and cache/files kinds**: the backend has no such service kinds, so no part is drawn as one.
- **Exception flag**: exceptions are per project (`project_notes`), not per part, so no part is flagged.
- **Outside the server**: the backend has no external storage kind, so no part is marked outside.
These wait for the backend to record them. Questions for review are in the PR.

## Checks
- `go test ./internal/api -run 'Map|Role'` passes.
- `npx tsc -b`, `npx biome check .` (1 warning, 1 info, no errors), `npx vitest run` (62 files, 493 tests), `npm run build`.
- Screenshot: `20-map-fields-screens/after-parts-map.png` (telema, 1440x900 light).
