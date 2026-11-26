# G4: restart wired into the app and the part panel (audit items 18 and 21)

The restart endpoints (#551) are on main. This wires them in.

- **Restart every part**: the app's More menu runs `POST /api/v1/workspaces/{ws}/environments/{id}/restart` for the environment shown. It shows an error toast with the server's sentence when it cannot run (nothing deployed, a deploy under way, the server offline).
- **Restart** in a part's panel runs `POST /api/v1/workspaces/{ws}/services/{id}/restart` for that part. A scheduled job or paused part answers with a sentence, shown as a toast.
- Both are enabled for developers, as the endpoints require.

## Checks
- `npx tsc -b`, `npx biome check .` (one warning, one info, no errors), `npx vitest run` (62 files, 493 tests), `npm run build`.
- No screenshot in this PR: the dev page did not load in this session when I tried to capture it. The change is a button that calls the endpoint.
