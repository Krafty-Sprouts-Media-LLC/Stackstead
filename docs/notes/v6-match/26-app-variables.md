# G5: an app's variables in one list (audit item 1, first step)

## Done
- The app's Variables tab opens with one list of every variable in the environment, grouped as v6 draws it: "Set by Stackstead", "Yours", "Keep their defaults", "Empty". Each row shows its name, where it comes from (the part it belongs to, or "Shared by the environment"), and its value; secrets show as dots.
- The part of a row comes from the app map, so the name is the part's name.

## Not done (later steps of G5)
- Stackstead and defaults groups stay empty. The live API reports whether a variable is set and whose it is, not whether Stackstead made it or it is a default from .env.example. That needs a source field on the variables API first.
- Editing still happens in the sections below the list (shared variables, each part's own). Moving edit into the list, with "Add one", comes with the part picker removal (audit item 19).

## Checks
- `npx tsc -b` clean; `npx biome check .` no errors (one existing warning, one info); `npx vitest run src/routes/apps` pass, including `AppVariables.test.ts`.
