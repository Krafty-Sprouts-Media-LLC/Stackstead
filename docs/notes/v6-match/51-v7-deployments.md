# V7: an app's Deployments, and the frame made exact (#1039, #1173)

Drawing: `redesign/v7/views/deploys7.js` at `#/app/telema/deployments` (styles `.d7-*` in `redesign/v7/app.css`). Verdict: "Next", taken as accepted, 2026-11-30. Owner, 2026-12-01: the live page must be the drawing, exactly.

## What changed

- **Deployments** (`web/src/routes/apps/AppDeployments.tsx`): what is live now first with today's numbers (Today, Failed, Usually takes) and Deploy; one line per deploy in lined-up columns (Version, State, Parts with a dot each, By, At, Took); the chosen deploy opens beside the list from 1240px of room, under its row below that (`hooks/use-width.ts` decides, so the detail exists once); its steps, a failed part's sentence and last lines, Cancel, Explain, Roll back to this with what changes, Every step and log; "What asked for a deploy" as the drawing's table. The tab now uses the page's full width.
- **The frame from #1165, corrected to the drawing**: sidebar 248px with its border inside (was 249); the workspace block (Stackstead's mark, no chevron, the drawing's sizes and greys); Find box ("Find", outline, .14s transitions, the kbd's line); rows 32/30px with weight 450, the current one's shadow; counts 11px pills; app tiles 18px and 46px with weight 650; the top bar no longer sticky or blurred (the page scrolls under it, as drawn); page padding 32px (22px/16px under 761px); the sidebar folds below 1001px (was 1024px); the app header 12px higher; tabs' colour transition.
- **Shared pieces**: buttons (`components/ui/button.tsx`) are the drawing's `.btn`, `.btn.primary`, `.btn.ghost`, `.sm`, `.icon`; the switch (`seg.tsx`) and the part picker (normal size, as `partPick`); the number line (`page-sum.tsx`, no wrap, 18px figures at -.01em); the problem strip (`.prob` grid, fix at the right from 1100px); the chart card (14px corners, its outline, the red outline when bad); the facts strip (14px corners, outer line, note style).
- **Overview**: 34px under the tabs (28 + 6), four charts from 881px and two from 561px, the map beside What happened from 1060px.
- **#1173**: "Domains" is "Addresses" in Find and in Settings; a deploy line's pieces have stable keys.
- New tokens, each named once in `styles.css`: radii 5–16px and a pill, `text-lead`, `text-mono`, `text-mini`, `text-tile-xs`, `text-tile-lg`, `tracking-lead`, `tracking-tile`, `tracking-figure`, `font-row`, `font-tile`, `leading-term`, `leading-ws`, `leading-side`, shadows (`lift`, `edge`, `focus`, `seg`, `on`, `line`, `ring`, `kbd`, `bad-edge`), the container widths and two breakpoints. The drift guard is unchanged except that a size the theme names (`--text-*`) counts as a size, not a colour.

## Second pass, after the review of 2026-12-01

- Steps in the drawing's words: Built from Git or Pulled the image, Backed up the databases, Release step, Started <part>, Visitors moved. The engine's own steps fold into these (checks, clone, build and pull into the first; snapshot; before and release; start and health per part; switch, stop and after into Visitors moved); Visitors moved is skipped (minus mark) when every part failed.
- Row icons as drawn: okc green for live, okc grey for replaced, alert in the warn colour for partly failed, badc for failed, a spinner while running. All icons are now the drawing's own shapes (`components/glyph.tsx`, generated from `redesign/v7/icons.js`), in the frame too.
- "The last lines" for every deploy with lines ("Its last lines" when it failed); no "It wrote nothing" line.
- The detail title is the commit message for a built deploy, else the tag · short digest; Live now shows the tag · short digest (the commit for a built one). A rollback's line says "to <short version>"; its steps say "back to 3a9d0b1" or "already on it".
- Deploy is always "Deploy", off while one runs, with the drawn tooltip; no extra sentences. Cancel cancels, with no extra panel.
- The roll-back confirm groups the parts: the app parts on one line, the databases on another, then Variables.
- "You" for the person looking, in the line and in the detail; times in the drawing's form (9:15 PM; "40 s ago" and "Started 40 s ago" while running). The failed part's sentence is the drawing's ("Worker kept the 9:07 PM version.", "Nothing was live for Web before, so it is not running.", "Built here from Git.").
- Part dots, counts and marks in the sidebar use the page's one tooltip (`components/tip.tsx`, the drawing's `#tip`), not the browser's title.
- The registry line is the drawing's sentence ("New versions come from <image>, tag <tag>, checked every minute."), names in mono, when the app only watches a registry; with Git or CI the earlier sentence (#890) stays. The trigger log's last column is the server's sentence alone.
- Usually takes is the middle of the deploys that ran to their end (a partly failed one too).
- Shadows are single box-shadows as drawn (no empty Tailwind layers): the shadow tokens became plain utilities. Transitions list each property's duration as drawn. Icons in small buttons are 16px, as drawn.
- The sidebar's Update tag shows to owners and admins only (owner's decision).

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, now its own job): the drawing and the live page at 1536 and 1920 (and 1280 for the layout under a row). For Deployments the live page is given the drawing's own deploys (`web/e2e/v7/deploys-data.mjs`), so every element is compared on 45 computed properties, its words, its icons and the order of the elements, in each drawn state: running (the default), failed, partly failed, rolled back, built from Git, the detail under its row, the roll-back confirm and the empty list. Only left/start and Geist/Geist Variable are evened out. In the frame and Overview, the boxes that hold the dev seed's own data (apps, counts, the problem, the numbers) are marked as such, with the reason; their words, icons and height follow that data, every other property is compared. Every element matches.
- `tsc -b`, `biome check src`, `vitest run` (all 918), `npm run build`.

## Kept different, for the owner's OK

1. An app's tile hue comes from its name; the drawing's sample apps carry their own.
2. A person's email in the By column ends in … (the drawing's names are short).
3. With Git or CI, the line under Live now still says how new versions arrive (#890); the drawing only shows the registry case.
4. The Files tab arrives with its own pull request (Terminal and Files).
5. A viewer gets no Deploy button and the sentence from #989, a state the drawing does not show.

## Questions for the owner

1. The drawing's commit message in a line picks up the chat bubble's `.msg` rule (padding 9px 12px, 13px corners, 92% widest). It is built that way, exactly as drawn; say if the bubble's rule should not apply there.
