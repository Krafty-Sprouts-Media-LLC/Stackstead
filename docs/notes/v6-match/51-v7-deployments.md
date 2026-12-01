# V7: an app's Deployments, and the frame made exact (#1039, #1173)

Drawing: `redesign/v7/views/deploys7.js` at `#/app/telema/deployments` (styles `.d7-*` in `redesign/v7/app.css`). Verdict: "Next", taken as accepted, 2026-11-30. Owner, 2026-12-01: the live page must be the drawing, exactly.

## What changed

- **Deployments** (`web/src/routes/apps/AppDeployments.tsx`): what is live now first with today's numbers (Today, Failed, Usually takes) and Deploy; one line per deploy in lined-up columns (Version, State, Parts with a dot each, By, At, Took); the chosen deploy opens beside the list from 1240px of room, under its row below that (`hooks/use-width.ts` decides, so the detail exists once); its steps, a failed part's sentence and last lines, Cancel, Explain, Roll back to this with what changes, Every step and log; "What asked for a deploy" as the drawing's table. The tab now uses the page's full width.
- **The frame from #1165, corrected to the drawing**: sidebar 248px with its border inside (was 249); the workspace block (Stackstead's mark, no chevron, the drawing's sizes and greys); Find box ("Find", outline, .14s transitions, the kbd's line); rows 32/30px with weight 450, the current one's shadow; counts 11px pills; app tiles 18px and 46px with weight 650; the top bar no longer sticky or blurred (the page scrolls under it, as drawn); page padding 32px (22px/16px under 761px); the sidebar folds below 1001px (was 1024px); the app header 12px higher; tabs' colour transition.
- **Shared pieces**: buttons (`components/ui/button.tsx`) are the drawing's `.btn`, `.btn.primary`, `.btn.ghost`, `.sm`, `.icon`; the switch (`seg.tsx`) and the part picker (normal size, as `partPick`); the number line (`page-sum.tsx`, no wrap, 18px figures at -.01em); the problem strip (`.prob` grid, fix at the right from 1100px); the chart card (14px corners, its outline, the red outline when bad); the facts strip (14px corners, outer line, note style).
- **Overview**: 34px under the tabs (28 + 6), four charts from 881px and two from 561px, the map beside What happened from 1060px.
- **#1173**: "Domains" is "Addresses" in Find and in Settings; a deploy line's pieces have stable keys.
- New tokens, each named once in `styles.css`: radii 5–16px and a pill, `text-lead`, `text-mono`, `text-mini`, `text-tile-xs`, `text-tile-lg`, `tracking-lead`, `tracking-tile`, `tracking-figure`, `font-row`, `font-tile`, `leading-term`, `leading-ws`, `leading-side`, shadows (`lift`, `edge`, `focus`, `seg`, `on`, `line`, `ring`, `kbd`, `bad-edge`), the container widths and two breakpoints. The drift guard is unchanged except that a size the theme names (`--text-*`) counts as a size, not a colour.

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`): the drawing and the dev seed at 1536 and 1920, every listed element compared on 45 computed properties (and where the page starts). Every element matches; the differences kept on purpose are listed in `web/e2e/v7/*.mjs` with their reasons.
- `tsc -b`, `biome check src`, `vitest run` (all), `npm run build`.

## Kept different, for the owner's OK

1. An app's tile hue comes from its name; the drawing's sample apps carry their own.
2. A person's email in the By column ends in … (the drawing's names are short).
3. The line under Live now says how new versions really arrive (from each part's source, #890) rather than the drawing's sample sentence.
