# V7: an app's Addresses

Drawing: `redesign/v7/views/domains7.js` (version b, `tabDomains7b`) at `#/app/telema/domains` (styles `.dm7-*` in `redesign/v7/app.css`). Owner, 2026-12-01: the live page must be the drawing, exactly; Addresses with the "No password on this address" switch from #1181.

## What changed

- **Addresses** (`web/src/routes/apps/AppDomains.tsx`) uses the page's full width, in two tables.
- "From the internet": the main address first, marked Main ("Visitors land here"), then each other address saying what it does (sends visitors to the main one, or serves the app too), its certificate's days left and its DNS. The add row is the table's first row, with "Make it the main address" (checked unless the main address is already a domain of yours). While a new domain's DNS is not there yet, its row says the record to add and checks every few seconds. Make main, and a menu with Send visitors to the main address or Serve the app here too, and Remove. Under the table, the largest upload for every address and the certificate words.
- The switch "No password on this address" (#1181) is in an address's menu when the app has a password, the address has none of its own and does not send visitors on. The address then says "No password, on purpose".
- "Inside the server": each part's private address (its name on the server's network and its port), who reaches it, and whether the internet can; a part off the server says where it is.
- An app with no part reached from the internet says so, as drawn.
- New tokens for the two tables' columns, the main row's tint and the command line.

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, `web/e2e/v7/addresses.mjs`): every element matches on the drawing's Telema, with a new domain waiting for its DNS, the menu open, and at 800px; every row and cell compared in turn.
- `tsc -b`, `biome check .`, `vitest run`, `npm run build`.

## Kept different, for the owner's OK

1. A part says what it does under its name; the drawing says its framework, which the server does not know.
2. The Stackstead address's HTTPS says "Renewed by itself": the server keeps no date for its certificate.
3. A part's private address is its own name on the network (`web:3000`), not the drawing's sample (`telema-web:3000`).
4. The add row has no More options: a path, www, Cloudflare proxying and an address's own password are no longer offered when adding (the app's password covers every address since #1181).
