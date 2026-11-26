# G5: an app's domains in one list (audit item 2, first step)

## Done
- The app's Domains tab opens with one list of the addresses of all its parts: each row gives the address, the part it reaches, what DNS says, and the certificate's state (temporary addresses show their note).
- Adding a domain still happens in "Each part's own" below, because the add form is per part.

## Not done (later steps of G5)
- The app-level rows with the lock, "Uploads up to" 10/40/100 MB switch, and the inline CNAME record for "Add your own domain" (v6 apps.js:499-517). The switch needs a server setting per address.
- Adding from the app level, once the part picker is removed (item 19).

## Checks
- `npx tsc -b` clean; `npx biome check .` no errors (one existing warning, one info); `npx vitest run src/routes/apps` 105 tests pass.
