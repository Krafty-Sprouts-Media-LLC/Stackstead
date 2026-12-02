# V7: an app's Variables

Drawing: `redesign/v7/views/vars7.js` (version b) at `#/app/telema/variables` (styles `.v7-*` in `redesign/v7/app.css`). Owner, 2026-12-01: the live page must be the drawing, exactly.

## What changed

- **Variables** (`web/src/routes/apps/AppVariables.tsx`) uses the page's full width: a bar with the part picker (Every part, then each part that runs code), Show as List or .env file, and Find a variable; under it one line saying how many variables go to how many parts.
- "N variables need a value before the app can deploy": a strip with a box and Set for each.
- One table: Name, Value, Goes to; the add row on top (a name, or a pasted .env, its value and where it goes); then Yours, Set by Stackstead (DATABASE_URL, REDIS_URL, PUBLIC_URL, PORT, then the rest, read-only with a lock) and Kept from .env.example. A row shows its notes, "Changed, not live yet (was …)" with Undo, Show for a secret, Copy for a plain value, and Change; Remove is inside Change.
- The .env file view: the part's file with line numbers, Copy and Download, and under it what is not in the file (secrets, names with no value yet, the ones set by Stackstead), then Save changes. Secrets are named there, no longer as comment lines in the file.
- Weak-secret words cover `unmasked` (#1173).
- New tokens for the table's columns, the gutter, the warn line and the row and file line heights.

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, `web/e2e/v7/variables.mjs`): every element matches on Every part, Worker, the .env file and at 800px, every row, need and group compared in turn. New harness flag `hide`: boxes left out of the whole comparison (words, icons and sizes).
- `tsc -b`, `biome check .`, `vitest run`, `npm run build`.

## Kept different, for the owner's OK

1. The drawing's sample notes (why a variable is there) are not kept by the server; rows show only the notes the server knows (where it comes from, its own value over the shared one).
2. Stackstead's own secrets (DATABASE_URL, REDIS_URL) have no Show: the server has no way to reveal them.
3. The Mail switches (Phase 10) stay under the table; the drawing came before them.
