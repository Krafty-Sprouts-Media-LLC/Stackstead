# Variables, one row for each name (#2478, #2479)

A clickable drawing on the app settings one. Sample data only: every value is made up. Approved by the owner on 2026-12-26, built in 3.3.2. The page is held to it by `web/e2e/match/app-tools.mjs`.

Kept from the page as it was, though not drawn: a button that copies a value, the strip of variables that need a value, and the warnings under a row.

Open `index.html`. Change `variables.js` or `variables.css`, then run `node redesign/variables/build.cjs`.

- One row for each name. One value says who reads it in a few words: "Every part", "web", "web and 3 others".
- A name with several values says how many. Opening it shows each value once, with every part that reads it.
- A part's empty value that hides the one set for every part says so, with "Use it". One press at the top does it for all of them, after showing the list.
- Changing a value asks which parts get it, so one change reaches all of them.
- A part chosen at the top shows only what that part reads, and whether it is its own.
- Every change waits for the next deployment and has Undo.
