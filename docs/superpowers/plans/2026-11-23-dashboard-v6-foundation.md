# The v6 dashboard, part 1: the foundation — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `web/` takes v6's look (colours, type, corners) and v6's frame (sidebar and top bar), with a drift guard in CI from this first change, so each later release can swap old screens for v6 ones without the two styles drifting apart.

**Architecture:** v6's tokens replace the values behind the names `web/` already uses (`bg`, `surface`, `ink-2`, `brand`, `ok`, ...), so every screen, old or new, draws in v6's colours at once. New v6 pieces live in `web/src/v6/`. A vitest file scans the source: no raw colours anywhere, no arbitrary Tailwind values and no old kit in v6 files, no retired pieces, and a parity map that names every route with its state (`old` or `v6`). The frame (`shell.tsx`, `nav.ts`) is the first `v6` entry.

**Tech Stack:** React 19, TanStack Router and Query, Tailwind 4 (`@theme`), shadcn/ui on base-ui, vitest, Biome.

**Spec:** `docs/superpowers/specs/2026-11-23-dashboard-v6-design.md` (sections 5, 7, 8). The look: `redesign/v6/app.css` and `redesign/v6/app.js` (`chrome()`).

## Global Constraints

- Built on **main**; nothing is released until the owner says so. New features start a new minor version: this lands as 0.8.0.
- v6 **replaces**: an old screen is deleted in the change its v6 version lands, never kept beside it.
- Tailwind + shadcn/ui only; tokens are CSS variables in `web/src/styles.css`; no CDN.
- On screen the words are **app** and **part**; the API keeps project, service, database.
- Times in the viewer's time zone.
- Every task: `npm run check`, `npm run typecheck`, `npm test` in `web/` pass before its commit.

## Review Focus

1. **Dark mode:** `.dark` must get v6's dark values for every token, including the new ones; an old screen in dark must not show a light-only colour. Test: Task 1's token test reads both blocks.
2. **Old screens keep working:** they use `text-[13.5px]`-style arbitrary values; the guard must not fail them until they are marked `v6`. Test: Task 2's guard runs green on today's tree.
3. **A new route added later without a parity entry** must fail CI. Test: Task 2 `every route is in the parity map`.
4. **The sidebar on a phone:** under `md` the sidebar is hidden today and there is no way to open it except inside a thing; v6 has a menu button. Test: Task 3 `the menu button opens the sidebar on a narrow screen`.
5. **A viewer** must not see New or Settings entries they cannot use. Test: Task 3 keeps `a viewer sees no Setup and no Logs` passing and adds `a viewer sees no New button`.

---

### Task 1: v6's tokens

**Files:**
- Modify: `web/src/styles.css` (the `:root`, `.dark` and `@theme inline` blocks; remove the cobalt scale)
- Modify: the 4 files using `cobalt-*` (`auth/layout.tsx`, `routes/servers/AddServerDialog.tsx`, `routes/services/DeploymentsTab.tsx`, and the fourth from `grep -rln cobalt- web/src`): use `brand` / `brand-soft`
- Test: `web/src/test/tokens.test.ts`

**Interfaces:**
- Produces: Tailwind colours `bg surface side sunken fill-2 line line-strong ink ink-2 ink-3 brand brand-2 brand-soft ok ok-soft ok-ink warn warn-soft warn-ink err err-soft err-ink run run-soft run-ink idle idle-soft idle-ink part term term-ink`; font sizes `text-title text-ui text-note text-tag`; shadow `shadow-pop`.

- [ ] **Step 1: Write the failing test** `tokens.test.ts`: read `styles.css` as text (`fs.readFileSync(new URL('../styles.css', import.meta.url))`), then:
  - `it('light tokens are v6')`: `:root` block contains `--bg: #ffffff`, `--side: #f6f7f9`, `--sunken: #f3f4f7`, `--line: #e7e9ee`, `--line-strong: #d6d9e0`, `--ink: #12151c`, `--ink-2: #4a5160`, `--ink-3: #6f7686`, `--brand: #2b59e6`, `--brand-soft: #edf1ff`, `--ok: #108a56`, `--warn: #ad5f00`, `--err: #d03b3b`.
  - `it('dark tokens are v6')`: `.dark` block contains `--bg: #0d0f14`, `--side: #0a0c10`, `--ink: #eceef4`, `--brand: #7392ff`, `--ok: #44cf8f`, `--warn: #f0b34a`, `--err: #ff7d7d`.
  - `it('every light token has a dark value')`: the set of `--name:` in `:root` minus shadcn's mapped names (those whose value is `var(...)`) equals the set in `.dark`.
  - `it('the cobalt scale is gone')`: no `cobalt` in the file.
- [ ] **Step 2: Run** `npx vitest run src/test/tokens.test.ts` — FAIL.
- [ ] **Step 3: Replace the values.** Light, from `redesign/v6/app.css` `:root`: `bg #ffffff`, `surface #ffffff`, `side #f6f7f9`, `sunken #f3f4f7` (v6 `fill`), `fill-2 #e9ebf0`, `line #e7e9ee`, `line-strong #d6d9e0` (v6 `line-2`), `ink #12151c`, `ink-2 #4a5160`, `ink-3 #6f7686`, `brand #2b59e6`, `brand-2 #1d44c4`, `brand-soft #edf1ff`, `ok #108a56`, `ok-soft #e4f5ec`, `ok-ink #108a56`, `warn #ad5f00`, `warn-soft #fff3dc`, `warn-ink #ad5f00`, `err #d03b3b` (v6 `bad`), `err-soft #fdecec`, `err-ink #d03b3b`, `run`/`run-ink` = brand, `run-soft` = brand-soft, `idle #6f7686`, `idle-soft` = sunken, `idle-ink` = ink-2, `part #f8f9fb`, `term #0f1218`, `term-ink #d2d7e2`, `data` = brand, `shadow-pop` = v6 `--shadow`. Dark from `:root[data-theme='dark']` the same way (`err #ff7d7d`, `idle #8a91a3`, ...). `--radius: 0.5625rem` (9 px, v6's buttons and inputs). Add to `@theme inline`: `--color-side`, `--color-fill-2`, `--color-brand-2`, `--color-part`, `--color-term`, `--color-term-ink`; `--text-title: 27px` with `--text-title--line-height: 1.15`, `--text-ui: 13.5px`, `--text-note: 12.5px`, `--text-tag: 11.5px`. Delete the cobalt lines and fix its 4 users.
- [ ] **Step 4: Run** the test — PASS; then `npm run check && npm run typecheck && npm test`.
- [ ] **Step 5: Commit** `feat(web): v6's colours, type and corners as the dashboard's tokens`.

### Task 2: The drift guard and the parity map

**Files:**
- Create: `web/src/v6/parity.ts`, `web/src/v6/retired.ts`, `web/src/v6/drift.ts`
- Test: `web/src/test/drift.test.ts`

**Interfaces:**
- Produces:
  - `type Screen = { path: string; name: string; state: 'old' | 'v6'; files: string[] }` and `export const PARITY: Screen[]` — one entry per `path:` in `router.tsx` (paths written as in the router, e.g. `'/w/$ws/servers/$id'`); `files` are the source files that draw it, relative to `web/src`.
  - `export const RETIRED: { find: string; why: string }[]` — starts with `{ find: 'cobalt-', why: 'v2 accent, replaced by brand (v6)' }`.
  - `export const COLOUR_OK: { file: string; why: string }[]` — files allowed raw colours (start: `styles.css`, `shadcn.css`; add any found today with the reason, e.g. a chart palette).
  - in `drift.ts`: `rawColours(src: string): string[]` (matches `#[0-9a-fA-F]{3,8}\b` inside quotes or class strings, `rgb(`, `rgba(`, `hsl(`, `oklch(`), `arbitraryValues(src: string): string[]` (matches Tailwind classes with `-[`…`]`, e.g. `text-[13px]`, `w-[232px]`, `bg-[…]`), `routePaths(routerSrc: string): string[]` (every `path: '…'`, joined to its parent when the route is nested under `wsRoute`: prefix `/w/$ws`).
  - `V6_FILES`: every `files` entry of a `v6` screen, plus every file under `src/v6/` and `src/shell/` (the frame).

- [ ] **Step 1: Write the failing tests** in `drift.test.ts`:
  - `it('finds a raw colour')`: `rawColours("className='text-[#ff0000]'")` → `['#ff0000']`; `rawColours('color: oklch(0.5 0.1 20)')` has one hit; `rawColours("id='#a1'")` → `[]` (an anchor is not a colour: require 3, 4, 6 or 8 hex digits and a colour context: a class, `style`, `color`, `fill`, `stroke`, or a CSS value).
  - `it('finds an arbitrary value')`: `arbitraryValues('className="w-[232px] text-ink"')` → `['w-[232px]']`.
  - `it('no raw colours in the dashboard')`: walk `src/**/*.{ts,tsx,css}` except `COLOUR_OK` files and `*.test.*`; expect no hits, listing file:line on failure.
  - `it('v6 files use tokens only')`: for each file in `V6_FILES`, `arbitraryValues` is empty and it does not import `@/components/kit`.
  - `it('no retired piece is used')`: no file under `src` (except `v6/retired.ts` and tests) contains a `RETIRED.find`.
  - `it('every route is in the parity map')`: `routePaths(router.tsx)` and `PARITY.map(s => s.path)` are the same set, each listed once.
  - `it('every file the map names exists')`.
- [ ] **Step 2: Run** `npx vitest run src/test/drift.test.ts` — FAIL (modules missing).
- [ ] **Step 3: Implement** `drift.ts`, `retired.ts`, and `parity.ts` with every route `state: 'old'` (names in the product's words: "Home", "Apps", "One app", "A part", "Servers", …). Do not mark the frame as a screen: it is covered by `src/shell/` in `V6_FILES`, so this test fails until Task 3 — mark that one `it.todo` here and switch it on in Task 3.
- [ ] **Step 4: Run** — PASS (with the shell rule pending); full `npm test`.
- [ ] **Step 5: Commit** `test(web): the drift guard and the parity map (v6)`.

### Task 3: v6's frame

**Files:**
- Modify: `web/src/shell/shell.tsx`, `web/src/shell/nav.ts`, `web/src/shell/new-menu.tsx`, `web/src/shell/account-menu.tsx`, `web/src/shell/Bell.tsx`, `web/src/shell/thing-nav.tsx`
- Test: `web/src/shell/shell.test.tsx`, `web/src/shell/new-menu.test.tsx`; switch on Task 2's `src/shell/` rule

**Interfaces:**
- Consumes: Task 1's tokens; `updatesQuery` from `@/api/updates` (owner/admin only) for the control server line.
- Produces: `AREAS` in v6's order and words (below); `Shell` unchanged as an export.

The look is `redesign/v6/app.js` `chrome()` and `app.css` `.side`, `.nav`, `.top`:
- **Sidebar** (`bg-side`, 248 px): the workspace (tile and name, "Stackstead, self-hosted" under it, the switcher as today); "Find anything" with `Ctrl K`; a full-width dark **New** button (the existing `NewMenu`, hidden for viewers); then `Home`, `Apps` (to `/w/$ws/projects` until the apps screens land; count of apps), `Deployments` (count running, brand); **Infrastructure**: `Servers` (count), `Backups`; **Watching**: `Alerts` (count of open alerts, err), `Uptime`, `Activity`; **Help**: `Assistant` (opens the dock). Footer: the control server (a dot, "control-01" or its name, "Healthy, 0.8.0" or "Update ready", linking to Settings → updates) for owners and admins; `Settings`; the signed-in person (initials, name, role) opening today's account menu.
- **Top bar:** on narrow screens a menu button that slides the sidebar in over a veil; the breadcrumb ("Apps › Telema"); the deploying pill; the bell; a light/dark button (moved out of the account menu, which keeps hints and Sign out); the Assistant button.
- Inside a thing the second column (`ThingNav`) stays until that thing's v6 screen lands; it takes the tokens, nothing else changes there.
- No arbitrary values: sizes from Tailwind's scale and `text-ui`, `text-note`, `text-tag`.

- [ ] **Step 1: Write the failing tests** in `shell.test.tsx`:
  - update `lists only built areas` to the order above: `['Home', 'Apps', 'Deployments', 'Servers', 'Backups', 'Alerts', 'Uptime', 'Activity', 'Assistant']`, groups `Infrastructure`, `Watching`, `Help`.
  - `it('Apps is the word, projects the address')`: the Apps link's href is `/w/w1/projects`.
  - `it('the menu button opens the sidebar on a narrow screen')`: at `window.innerWidth = 390`, clicking `Open the menu` shows the navigation `Stackstead`; clicking the veil hides it.
  - `it('a viewer sees no New button')`.
  - `it('owners see the control server line')`: with `updatesQuery` answering a current version `0.8.0` and no update, the footer reads `Healthy, 0.8.0`; with an update available it reads `Update ready`.
  - `it('the theme button switches light and dark')`: pressing it toggles `document.documentElement.classList.contains('dark')`.
- [ ] **Step 2: Run** `npx vitest run src/shell` — FAIL.
- [ ] **Step 3: Implement** the frame as above; drop arbitrary values from the shell files; switch on the `src/shell/` drift rule.
- [ ] **Step 4: Run** `npm run check && npm run typecheck && npm test` — PASS.
- [ ] **Step 5: Check in the browser** (dev server against the dev database): Home, a project, a service, Settings, in light, dark and at 390 px; compare with `redesign/v6/index.html` side by side. Save pictures `redesign/shots/web-v6-frame{,-dark,-phone}.png`.
- [ ] **Step 6: Commit** `feat(web): v6's frame: sidebar, top bar, theme button`.

### Task 4: Ready for 0.8.0

**Files:**
- Modify: `CHANGELOG.md` (an `Unreleased` entry: v6's look and frame; the guard), `AGENTS.md` (one paragraph: web screens follow `redesign/v6`; v6 files are token-only; a new route needs a `PARITY` entry; an old screen is deleted when its v6 version lands)

- [ ] **Step 1:** Write both entries.
- [ ] **Step 2:** Show the owner the guard failing on purpose once (spec acceptance 2): add `text-[#ff0000]` to `shell.tsx`, run `npx vitest run src/test/drift.test.ts`, keep the failing output for the report, revert.
- [ ] **Step 3: Commit** `docs: v6's foundation in the changelog and AGENTS.md`.

---

## After this plan

Each later release swaps screens, one plan per release, each screen to `v6` in `PARITY` with its old file deleted in the same commit, and a v6 piece in `web/src/v6/` the first time a screen needs it (a line, a setting line, a problem with its fix, an in-place panel, the parts map, the streaming deploy). Proposed order, by what the owner uses most: Home; Apps and one app (with its tabs, parts in place, environments); Deployments; Servers and one server; Alerts and Uptime (as Addresses, if the owner approves that proposal); Backups; Settings (settings as data); getting in; moving in from Dokploy. The picture comparison (spec 8.5) comes with the first screen, when there is a v6 screen to compare.
