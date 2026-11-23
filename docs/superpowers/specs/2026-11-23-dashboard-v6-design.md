# The dashboard, reshaped to v6: design

Approved by the owner (2026-11-23), approach A, built on main (the owner, the same day: "main branch pauses, this is the only branch to be worked on"). The look is `redesign/v6/` (chosen 2026-11-22). The app standard is `2026-11-22-app-standard-design.md`.

## 1. Why

The owner chose v6, and it **replaces** the current dashboard's UI and UX: "i do not want a case were both are mixed, there must be a parity or whatever test to catch drifts and to make sure that we are using the classes, ids, tokens, etc... with tailwindcss + shadcnUI".

## 2. Goals

- Every screen of `web/` becomes its v6 version, built with Tailwind and shadcn/ui on v6's tokens.
- Old and new are never mixed in what the owner runs: no release has some screens old and some new.
- A drift guard, run with the tests in CI, keeps it that way afterwards.

## 3. Non-goals

- Changing what the control server does: the API stays; screens call what exists (new reads only where v6 shows something nothing serves yet, each named in its task).
- New features beyond what v6 draws. v6's gaps (section 6) are drawn first, then built like the rest.

## 4. The model: an app is a project

v6 says **app** where the product says **project**, and **part** for a service or a database:

| v6 | `web/` today | Route |
|---|---|---|
| An app (Telema) | A project | `/w/$ws/apps/$id` (was `/projects/$id`) |
| A part (Web, Worker, PostgreSQL) | A service or a database in the app's production environment | Opens in place on the app page; its own page at `/w/$ws/apps/$id/parts/$part` |
| The app's tabs | Project and service sections | `/w/$ws/apps/$id/$tab` |
| Environments (staging, previews) | Environments | **Gap**: drawn first (section 6) |

Old addresses (`/projects/…`, `/services/…`, `/databases/…`) redirect to their v6 place, so links and bookmarks keep working.

## 5. Approaches (the owner chose A, 2026-11-23, on main)

The owner then ruled (2026-11-23), in two steps: it is built on **main**, not on a branch of its own; and it is not switched all at once: "the priority now is the drawings, then a way to replace the old with the new then every new version carry the new piece by piece by then the old is gone". So the order is:

1. ~~**The drawings:** every gap of section 6, drawn in `redesign/v6` with the owner's OK.~~ Stopped after gap 1 (the owner, 2026-11-23: "we already have the structure and look of things (prototype) why can't we just begin implementations"). v6 already holds the look, the frame and the pieces; a gap gets a few lines of proposal and the owner's OK, then is built straight in `web/`.
2. **The way to replace:** v6's tokens, frame and shared components in `web/`, the drift guard and the parity map, so a v6 screen can take an old one's place cleanly.
3. **Piece by piece, one release at a time:** each new version carries more v6 screens; an old screen is deleted in the same change its v6 version lands, never kept beside it. The parity map shows what is still old, and it ends empty.

Fixes waiting on main (#437, #438 and the like) go out after this.

- **A. Built whole, switched once (my pick).** The v6 dashboard is built on its own branch, screen by screen, with the drift guard from the first commit. Main keeps today's UI and keeps shipping fixes. When every screen of the parity map is done, the branch replaces the old UI in one merge and one release, and the old screens are deleted in that same change. Nothing the owner runs is ever mixed. Cost: a long branch; fixes on main are merged into it as they land.
- **B. Tokens and frame first, then screen by screen on main.** The whole app takes v6's colours, type, sidebar and top bar at once, then each screen's layout is replaced in later releases. Faster to see, but between releases old layouts sit in the new skin: the mixing the owner does not want.
- **C. Area by area on main** (all app screens, then servers, then the rest), each released whole. Less mixing than B, still mixed between areas.

## 6. Before building: v6's gaps, drawn in v6

v6 does not yet draw these, and the live dashboard has them. Each gets a v6 screen first (one at a time, as before), then joins the parity map:

- The app's environments and previews (switch, copy, branch per environment).
- Domains across all apps; Uptime and check-ins across all apps.
- People and roles, tokens, Git, connections, notifications, the assistant's settings, the account (Settings sections beyond v6's).
- The rest of the settings (v6 has about 85 of the 219 PAAS listed).
- Moving in from Dokploy (the move, its report, pairing, copy, switch, finish).
- A database part's own page: snapshots, restore, upgrade, tunnel access.
- Alerts history; a restore's page; a deployment's own page.
- Setup, sign in, two-step code, invite and password reset.

## 7. How it is built

- **Tokens:** v6's colours, radii, shadows, type and spacing become the CSS variables in `web/src/styles.css` (light and dark) and the Tailwind theme. One source.
- **Components:** v6's pieces become components in `web/src/components/` on shadcn/ui: the parts map, a fix row (problem, cause, chosen fix, Undo), the changes bar, the ⓘ hint, the setting line, the live figure, the streaming deploy, the To do. Pages are assembled from these and shadcn's own.
- **Settings as data:** v6's (and PAAS's) one-line-per-setting engine, its list in one data file, drawn by one settings screen for every kind of thing.
- **Assistant:** the existing dock, reshaped to v6.
- **One screen at a time on main,** each with its tests (as today), checked in the browser against its v6 drawing, light, dark and phone.

## 8. The drift guard

Runs in CI with the dashboard's tests; any failure fails the build.

1. **Tokens only.** A test scans `web/src` and fails on raw colours (hex, `rgb(`, `oklch(` outside `styles.css`), arbitrary Tailwind values (`text-[#…]`, `w-[437px]`, `bg-[…]`), and inline style colours. Allowed exceptions are listed, each with a reason.
2. **Retired pieces.** Every old component and class v6 replaces goes on a retired list (`web/src/retired.ts`); a test fails if any file still uses one.
3. **The parity map.** `web/src/parity.ts` lists every v6 screen with its route and its state (`done` or `not yet`). A test fails when a route exists that the map does not name, when a `done` screen's route is missing, or (before the release that carries v6) when anything is still `not yet`.
4. **Shared pieces.** A test fails when a page builds by hand what a shared component exists for (a second fix row, a second setting line).
5. **Pictures.** Each `done` screen is opened in a headless browser with sample data and compared with its saved picture (light and dark); a change beyond a small threshold fails until the picture is renewed on purpose.

## 9. Acceptance (the owner)

1. Every screen in the parity map opens and works in the v6 look; no old screen is left.
2. The drift guard fails on purpose when a raw colour or a retired piece is added (shown once).
3. Happy and Telema, added and run through v6's screens.

## 10. Settled by me (the owner may overrule)

- "App" and "part" are the words on screen; the API keeps "project", "service", "database".
- Old addresses redirect.
- The gaps are drawn in v6 before they are built.
