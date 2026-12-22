# Building the dashboard to v10

For whoever builds it, a person or an agent. **v10 replaces v7** (owner, 2026-12-22): it is the one drawing new screen work follows. v6 and v7 stay in the repository only for the checks of pages not rebuilt yet, and go when the last one is.

Open `redesign/v10/stackstead-v10.html?now=1` in a browser; it works offline. **Always with `?now=1`**: that is the drawing with only what Stackstead has. Without it, the drawing also shows what is planned. `IMPLEMENTATION.md` says how each piece behaves, `AGENTS.md` (repository root) how work is done here, and issue #2046 holds the plan. Where they disagree, this file wins for the redesign.

## The rules

1. **Screens only.** Change `web/`. Do not change the Go services, the API, the database or the helper. A screen that needs data it does not have gets an issue labelled `task` and is built without that piece.
2. **Never show what Stackstead does not know.** No sample numbers, no guesses. Everything in #2091 is for later: `?now=1` hides it. Do not build it.
3. **Nothing is lost.** Every action, setting, state and message the dashboard has today is still there after a page is rebuilt. If v10 does not draw something, keep it, in v10's components. Say in the pull request where each moved.
4. **Short words.** A label, a number, one plain sentence where it is needed. No paragraph explaining how something works; that goes in a tooltip or the guides. Keep today's messages unless the drawing has a shorter one that is as true.
5. **Memory is measured.** Room for new apps is `roomBytes` from the API. A limit is a ceiling, shown as "used / limit". Nothing is "set aside" or "reserved", and an app whose limits are more than the room is said to be **Tight**, never refused (#2050).
6. **Roles.** The drawing shows an owner. Viewers, developers and admins keep exactly what they can see and do today; the server decides, and the screen hides what it would refuse.
7. **Every state.** Loading, empty, no match, error with a way to try again, server not connected, long names. The Design System page (`design-system.html`, without `?now=1`) draws their look.
8. **Light, dark, 390 px to 1920 px, keyboard only, reduced motion.** All of them, on every page.
9. **Tokens and shared pieces only.** Colours, sizes and corners come from `web/src/styles.css`; shared pieces live in `web/src/components/`. Do not copy the drawing's CSS or its class names. `web/src/test/drift.test.ts` enforces it.

## The order

One pull request at a time, each a release of its own, so the dashboard is never half in one look for long.

| Step | What | Done when |
|---|---|---|
| 1. Foundation | The tokens below, then the shared pieces: buttons, fields, switch, segments, table, badge, panel, menu, dialog, drawer, toast, tooltip, charts | Every page wears the new colours and pieces, no layout has moved, every check passes |
| 2. The frame | Workspace menu, the app's and the server's own sidebar, top bar, search, phone menu | Every page is reachable as today, by mouse, keyboard and phone |
| 3. Overview | Home, and the first run | |
| 4. An app | Overview with Orbit, Map and List; Deployments and one deployment; Metrics, Logs, Terminal, Files; Variables, Addresses; environments | |
| 5. Servers | The list, a server, the control server, Add a server | |
| 6. Settings | App, server, workspace, control server | |
| 7. The rest | Apps, Add an app, Deployments, Backups and restores, Alerts, Activity, Addresses, imports, signing in | |
| 8. Goodbye v7 | Delete `redesign/v6`, `redesign/v7`, their specs and checks | No page names v7 |

**Step 1 decides everything after it.** Get it right before any page: it is reviewed and released on its own.

## Step 1: the tokens

`web/src/styles.css`, the same names the screens already use. In the **same** pull request give `redesign/v7/app.css` the same values for the names it shares, so the pages still held to v7 keep being compared like with like.

| Token | Light | Dark | In the drawing |
|---|---|---|---|
| `--bg` (the page) | `#f6f7fb` | `#10121c` | `--canvas` |
| `--surface` (panels, fields, menus) | `#ffffff` | `#191d2b` | `--bg` |
| `--sunken` | `#f4f5f9` | `#222637` | `--fill` |
| `--fill-2` | `#e9ebf2` | `#30364a` | `--fill-2` |
| `--line` | `#e6e8ef` | `#2a3042` | `--line` |
| `--line-strong` | `#d9dce7` | `#383e51` | `--line-2` |
| `--ink` | `#191c2c` | `#f1f3fc` | `--ink` |
| `--ink-2` | `#52596e` | `#c0c5d8` | `--ink-2` |
| `--ink-3` | `#60687f` | `#9ca4bf` | `--ink-3` |
| `--brand`, `--run`, `--data` | `#6250eb` | `#a092ff` | `--brand` |
| `--brand-2` | `#5040d4` | `#b9afff` | `--brand-2` |
| `--brand-soft`, `--run-soft` | `#f0eeff` | `#302d53` | `--brand-soft` |
| `--brand-ink` | `#ffffff` | `#18132b` | `--brand-ink` |
| `--ok` | `#13ab79` | `#44cf8f` | `--ok` |
| `--ok-ink` | `#06714e` | `#44cf8f` | `--ok-t` |
| `--ok-soft` | `#e5f8f0` | `#0f2a1f` | `--ok-soft` |
| `--warn` | `#ee9819` | `#f0b34a` | `--warn` |
| `--warn-ink` | `#985307` | `#f0b34a` | `--warn-t` |
| `--warn-soft` | `#fff3df` | `#2d2410` | `--warn-soft` |
| `--err` | `#e6495f` | `#ff7d7d` | `--bad` |
| `--err-ink` | `#ba2e47` | `#ff7d7d` | `--bad-t` |
| `--err-soft` | `#ffebee` | `#351819` | `--bad-soft` |

New names: `--rail` `#171a29` (dark `#141723`), `--rail-text` `#c3c8d9`, `--rail-label` `#929ab3`, `--rail-line` `#2c3041`: the workspace menu is dark in both themes. `--compare` `#acb2c6` (dark `#656e8a`) is the earlier period on a chart. Panels have 15 px corners, fields and buttons 9 px. A focused control has a 2 px outline in `--brand`, 2 px away. `truth.cjs` fails when this table and the drawing disagree.

Two traps:

- **Today `--bg` and `--surface` are both white, so nobody noticed which one a screen used.** In v10 the page is grey and panels are white. Go through every `bg-bg` and give what is a panel, field or menu `bg-surface`.
- Text on a soft background uses the `-ink` colour, not the plain one, or it fails contrast.

| Text | Size / line | Weight |
|---|---|---|
| Page heading | 28 / 35 | 600 |
| Section heading | 16 / 22 | 600 |
| Body | 14 / 21 | 400 |
| Label, help | 13 / 18 | 400 to 500 |
| Caption | 12 / 18 | 400 |
| Code, ids, commits | Geist Mono 13 / 20 | 400 |

## Every page, and where it is drawn

Routes and files are in `web/src/test/parity.ts`. Open the drawing at `#/<place>`.

| Page | Drawing | Not drawn: keep it from today |
|---|---|---|
| Home | `#/`, first run `#/home-empty` | |
| Apps | `#/apps` | |
| An app | `#/app/bingegy`, `#/app/telema` (a part failing) | The part panel's MariaDB, MySQL, Redis and ClickHouse differences; Look inside; changing data |
| Environments | `#/app/telema/environments` | Previews' rules and passwords |
| Its tabs | `#/app/telema/deployments`, `metrics`, `logs`, `terminal`, `files`, `variables`, `domains` | SFTP; Only this path on an address; upload limits |
| App settings | `#/app/telema/settings` | Every line in `AppSettings.tsx` and `part/settings/`; moving to a managed database; backups to any second |
| Add an app | `#/new/app`, or `add-app.html` alone: source, configure, deploy | A Compose file with more than four services, or that builds; running a database as written instead of managed, and its files; shared variables; which Compose file is read, when there are several; the To do an app starts with; looking for data an earlier run left; Import a Compose file again |
| Deployments, one deployment | `#/deployments`, `#/deploy/d-3118` | The plain words of what happened (below) |
| Servers, a server | `#/servers`, `#/server/apps-01`, `/logs`, `/terminal`, `/settings` | Volumes nothing uses (Review); updates of the helper; a server that is away |
| Control server | `#/server/control-01`, `/logs`, `/activity`, `/settings` | Moving it; its recovery; an update that failed; no update source set |
| Add a server | `#/new/server`: copy the command to see it wait, then connect | An error making the command; who may add one |
| Backups, a restore | `#/backups`, `#/restore/telema` | Restore tests; kept restore points; deleted apps |
| Alerts, Activity, Addresses | `#/alerts`, `#/activity`, `#/addresses` | |
| Workspace settings | `#/settings` | Passkeys and two-step; the backup key and recovery kit |
| Imports | `#/moves` | Every step and refusal under `imports/`: the drawing shows a short sample |
| Look inside a database | `#/app/telema/database/pg` | MariaDB, MySQL, Redis and ClickHouse; the owner's window for changes; the real SQL rules |
| Signing in | `#/signin`, `/wrong`, `/nomail`, `/code`; `#/forgot`, `/sent`; `#/reset/k7q`, `/used`; `#/setup`; `#/invite/m3x`, `/account`, `/used` | Signed in as someone else on an invitation; setup already done; no workspace yet |
| Back from GitHub | `#/github/made`, `/added`, `/waiting`, `/failed` | The reason the control server gives for a failure |

**One deployment.** v10 draws steps and a log. Since #1794 the page tells what happened in plain sentences, which the owner approved on 2026-12-11. Build v10's layout exactly, with nothing added to it: choosing a step shows its sentence (`deployments/plain.ts`) as one line above the log.

**Orbit** shows declared links between parts, never traffic. Its dots are decoration: never call them requests. Above ten parts, open on List.

## Words the drawing uses about itself

"Simulated deployment", "Preview", "sample", "example", "No server changes", and the "Drawing" row of links on top of the signing-in and GitHub pages: the drawing says these because nothing in it is real. Never copy them into the dashboard. Use today's words there.

## Checking your work

```
cd web && npm ci
npm run check && npm run typecheck && npx vitest run
node redesign/v10/truth.cjs          # from the repository root: the drawing says nothing untrue
```

**Every rebuilt page is measured against v10.** Its spec in `web/e2e/v7/` gets `drawing: 'v10'`, v10's selectors, and `data-v7="<name>"` on the live elements (the attribute's name stays until step 8). It then compares styles, words, icons and order at 1440, 1920 and 390 wide:

```
go run ./tools/task dev-db && go run ./tools/task dev     # the dashboard on sample data, :5173
python3 -m http.server 5320 --bind 127.0.0.1 -d redesign  # the drawings
cd web && node e2e/v7-match.mjs <page>                    # and again with THEME=dark
```

A difference kept on purpose goes in the spec's `deliberate`, with its reason. A page with no spec today (Servers, Backups, Alerts, Activity, Apps, Deployments, imports, signing in) gets one when it is rebuilt.

In the pull request: pictures of the page in light, dark and at 390 px beside the drawing, what moved where (rule 3), and the checks' result. If the drawing is wrong, fix the drawing in the same pull request and say so; never make the page differ silently.
