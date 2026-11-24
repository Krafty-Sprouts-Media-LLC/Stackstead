# 13 Databases fold into their apps

Step 13 of the page order in `docs/notes/v6-rulings.md`. The owner's ruling
(2026-11-24): a database is a part of its app, as in `redesign/v6`, with no
pages of its own. Screenshots (drawing, before, after, phone) are in the pull
request description.

## What changed

- **Removed:** the Databases list (`/<ws>/databases`) and a database's pages
  (`/<ws>/databases/<id>`, `/<id>/<section>`). No redirects (ruling
  2026-11-24): those addresses now show "Page not found".
- **Overview, the part panel** (drawing `partDetail`): a database part links to
  the app's Metrics, Logs, Settings tabs with `?part=<name>`, and to Backups.
  **How to connect** opens in the panel: host, port, database, user, the
  password (masked; Reveal for admins and owners, recorded in Activity), the
  address the app gets, and Connect from your computer (the CLI downloads,
  sign-in, `stackstead db connect`). The panel's links keep `&env=` when the
  environment shown is not the first.
- **Settings tab:** the part chooser now offers database parts. A database part
  gets its own sections on the settings engine:
  - Parts & resources: engine and version; the major version change (owners
    only); pgvector; the Redis memory limit, eviction policy and persistence;
    **Add a database** (owners and admins), which opens the add dialog in place
    (before, the line only pointed at the Overview).
  - Linked parts: the app's parts that get its address and the variable each
    gets; Link a part and Unlink (developers and up).
  - Connect from your computer: Allow developers to connect (admins and
    owners, confirmed before turning on).
- **Backups:** a PostgreSQL part's line on the Backups page also lists
  **Snapshots before deploys** (taken before each release step) with Restore
  for admins and owners, typed-name confirmation, and "also roll the app back"
  when the snapshot belongs to a deployment. The Backups page takes
  `?app=<app>&part=<name>` and opens that part; `app` may now be the app's
  short name as well as its id.
- **Links replaced:** the part panel (was "Open", "Backups", "Settings" on
  `/databases/`), search results (server side), Home's backup warnings (was a
  `/databases/<id>/backups` or `/services/<id>/backups` link, both dead),
  backup alerts (server side, was `/apps/<app>/backups`, a tab that does not
  exist), the breadcrumb (no "Databases" label), the sidebar's section map
  (`database` kind gone), the Assistant's page context, and the add dialog
  (opens the new part's Settings in its app instead of `/databases/<id>`).
- **New menu:** Database's line says "PostgreSQL or Redis, as a part of an
  app." (it promised MySQL "and others", which Stackstead does not run). Inside
  an app the menu now finds the app by its short name, so Database opens the
  add dialog there instead of sending you to Apps.
- Small fixes found on the way: the Connection rows show an imported database's
  own user and database name (they always said `app`); the tunnel output shows
  `<password>` until revealed instead of the URL-encoded mask.
- Words: inside an app the things a database is linked to are its parts, so
  "Linked apps" is "Linked parts" and "Link an app" is "Link a part".

## Roles and risk tiers (unchanged)

Every action keeps the role and risk tier the server gives it. The dashboard
hides or greys what a role cannot do, exactly as the old pages did.

| What | Action | Server's gate | Dashboard |
|---|---|---|---|
| Reveal the password | `variable.reveal` | admin, high | Reveal shown to admins and owners; others read "shown only to people allowed to reveal it" |
| Add a database | `database.create` | admin, medium | Enabled for admins and owners; greyed with the reason for others |
| Link / unlink a part | `database.link` | developer, medium | Shown to developers and up |
| Allow developers to connect | `database.set_tunnel_access` | admin, high | Switch for admins and owners, confirm before on; words for developers |
| Change the major version | `database.upgrade` | owner, high | Pick and Change version for owners; the version as text for others |
| Restore a snapshot | `database.restore_snapshot` | admin, high | Restore for admins and owners, typed name |
| Open a tunnel | `tunnel.open` | admin, or developer when allowed | Steps shown on the same rule; viewers never |

Where gating moved: only the place on screen. The Settings tab as a whole
still needs a developer (as the database's Settings tab did), and How to
connect is in the Overview panel, which everyone who may open the app sees
(as the database's Overview was); inside it the same per-role rules apply.

## Server-side changes

No new endpoint or read: everything shown was already exposed
(`GET .../services/{id}`, `.../environments/{id}/variables`,
`.../services/{id}/variables`, `.../databases/{id}/snapshots`). Two links that
the server builds changed:

- `internal/api/search_handlers.go`: a database result opens its app's
  Settings tab with the part chosen, or Metrics for a viewer (who has no
  Settings). Test: `TestSearch_DatabaseOpensOnItsApp`.
- `internal/alerts/backups.go`: backup alerts link to the Backups page with
  the app's line opened and the part chosen. The unused `backups` entry of
  `partTabs` (which built the dead `/apps/<app>/backups`) is gone. Test:
  `TestBackupAlertLinksToItsAppsLineOnBackups`.

## Where

- Removed: `web/src/routes/databases/DatabasesPage.tsx`, `DatabasePage.tsx`.
- Moved beside the part's other pieces: `routes/databases/{queries.ts,
  NewDatabaseDialog.tsx, address.test.ts}` to `routes/apps/part/database/`.
- New: `routes/apps/part/database/Connect.tsx` (how to connect),
  `Settings.tsx` (the part's settings), `Snapshots.tsx`, and
  `database.test.tsx` (was `databases.test.tsx`, rewritten for the app's tabs).
- Changed: `router.tsx`, `routes/apps/{AppSection,AppPage,part-panel}.tsx`,
  `routes/backups/{BackupsPage,ServiceBackups}.tsx`, `routes/home/attention.ts`,
  `shell/{things,nav,new-menu}.ts(x)`, `assistant/Dock.tsx`,
  `web/src/test/parity.ts` (three Databases routes gone; the new files listed
  under One app, An app's section and Backups).
- Docs: `docs/site/src/content/docs/databases.md` says where each thing is now.

## How it was checked

- `npx tsc -b`, `npx biome check src`, `npx vitest run`, `npm run build` in `web/`.
- `go test ./internal/api -run TestSearch` and `go test ./internal/alerts`
  (the new tests failed before the change).
- Web tests: the old addresses are not found; the panel's links; adding a
  database opens it in its app; developers cannot add one; the tunnel and
  password rules for viewer, developer (allowed and not), admin and owner;
  linked parts and linking; tunnel access with its confirmation; version
  change for owners only and the API's refusal; Redis settings; snapshots with
  Restore for admins and not for developers.
- Screenshots with Playwright at 1440x900, light theme, against the dev seed.

## Left as Coming soon

Nothing new. The drawing's database panel shows Disk and "Backed up last
night"; the helper does not report a part's disk yet, so the panel keeps its
"Reached from the internet" column (as for every part). The drawing's Terminal
inside a database stays Coming soon with the app's Terminal tab.

## Rulings and questions

Ruling recorded: "2026-11-24: A database is a part of its app (redesign/v6):
no Databases list or pages; its own settings, tunnel, upgrade and snapshots
live in the app's tabs for that part."

Questions are in the pull request under "Questions for review", each with the
default built.

## For the release notes

A database is now a part of its app: the Databases list and pages are gone,
and everything a database had is on its app's Overview, Settings tab and the
Backups page.
