# G4: an app's page (audit items 16 to 18, 21)

Step G4 of the v6 gap order. This is the first of several PRs for G4; the parts map and the part panel follow.

## Done in this PR

- **More menu (item 21).** "Restart every part" and "Move to another server" show greyed with "Coming soon" in an app's More menu. Neither endpoint exists yet: a restart-all endpoint and a move endpoint. "Move to" still needs its fits-on-server check. Both wire in when the backend lands.

## Not done yet (G4, next PRs)

- The app header's "what" line (needs a project description field; an Opus thread builds it, then a small follow-up wires it in).
- An app's Overview: Visitors, Deploys, and the side column's Code/Image, Backups and Variables blocks (item 16).
- The parts map (item 17) and the part panel (item 18).

## Checks

- `npx tsc -b`, `npx vitest run src/routes/apps` (10 files, 101 tests), `npm run build`.
