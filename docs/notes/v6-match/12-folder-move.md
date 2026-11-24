# 12 Folder move: `web/src/v6/` into ordinary folders

Step 12, the last of the page order in `docs/notes/v6-rulings.md`. The name "v6"
only marked new screens apart from old ones during the replacement; the old
views are gone, so the folders now carry ordinary names. Nothing on screen
changes. Spot-check screenshots (before and after) are in the pull request.

## What changed

- Every screen folder moved, with `git mv` so history follows: `web/src/v6/<screen>/`
  is now `web/src/screens/<screen>/` (activity, addresses, alerts, app, apps,
  auth, backups, databases, deployments, home, imports, misc, part, servers, settings).
- The shared pieces that sat loose in `v6/` (dot, empty, figures, form, hint,
  lane, line-chart, link, meter, pairs, problem, section, seg, state, table,
  tabs, tag, copy, ranges) moved to `web/src/components/`, beside `confirm.tsx`
  and `metric-chart.tsx`.
- The drift guard (`drift.ts`, `retired.ts`) and the parity map (`parity.ts`)
  moved to `web/src/test/`.
- The signed-out frame is now the real `web/src/auth/layout.tsx`; the old
  one-line re-export that pointed at `v6/auth/layout.tsx` is gone.
- The old views the screens replaced were already deleted in steps 1 to 11, so
  no old screen file was left to remove. The only leftover was that re-export.
- Relative imports in moved files became `@/` imports, so a file's place in the
  tree no longer changes how it imports.
- The parity map lost its `state` field (`old` or `v6`): no route is old any
  more. The drift test's matching check now reads "a screen names its files".
- The CSS hooks `v6-hue-tile` and `v6-lane-*` lost the prefix (`hue-tile`,
  `lane-*`), in `styles.css`, the two components and the tokens test.
- "v6" still names the drawing (`redesign/v6`) and the design spec, which keep
  their names.

## Where

- `web/src/screens/**`, `web/src/components/*`, `web/src/test/{drift,retired,parity}.ts`,
  `web/src/auth/layout.tsx`, and the imports in about 120 files.
- `web/src/router.tsx`, `web/src/test/drift.test.ts`, `web/src/styles.css`.
- Docs: `AGENTS.md`, `docs/notes/v6-rulings.md` (new ruling line, step 12 marked
  done), `docs/notes/v6-drawing-audit.md`.
- The reports 01 to 11 and the 2026-11-23 plans keep their old `web/src/v6/...`
  paths: they record what happened at the time.
- No address, setting, API or visible style changed.

## How it was checked

- In `web/`: `npx tsc -b`, `npx biome check src`, `npx vitest run` (55 files,
  411 tests pass) and `npm run build`. The drift test and the parity map's
  "every file it names exists" check cover the moved paths.
- Spot-check screenshots of the same pages on `main` and on this branch, in the
  pull request description.
- The full Go suite, golangci-lint, the release build and the docs build are left to ci.

## Left as Coming soon

Nothing; this step changes no screen.

## Rulings and questions

- Ruling added: the folder names above (2026-11-24, in `docs/notes/v6-rulings.md`).
- Question for review (in the pull request), default built: pieces went to
  `components/` and screens to `screens/`.

## For the release notes

Internal: the dashboard's source folders were reorganised and the temporary "v6" name dropped. Nothing changes on screen.
