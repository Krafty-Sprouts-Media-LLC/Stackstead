# 10 Databases

Step 10 of the page order in `docs/notes/v6-rulings.md`. The drawing
(`redesign/v6`) has no Databases page, so there is nothing to match. This note
lists what a Databases page would need, so the owner can decide whether to
build one. **No code changed.** Nothing here is a screenshot comparison.

## Where things stand

- The drawing treats a database as a **part of an app**: "PostgreSQL 18" and "Redis 8" are parts on the app's map, marked "Run by Stackstead", with their address, memory and disk (`redesign/v6/data.js`, `views/apps.js`). `DATABASE_URL` and `REDIS_URL` are set for you. The only other databases in the drawing are in "Add an app" (what comes with an app) and the environment steps ("start new and empty").
- A ruling already says: "A part has no page of its own; it is chosen on its app's tabs (`?part=`)" (2026-11-23).
- The live dashboard still has a Databases list (`/$ws/databases`) and a page per database (`/$ws/databases/$id`, `/$id/$section`), kept from before the redesign. `parity.ts` marks all three `v6`, but they were not matched to a drawing. They use `@/components/confirm`, `@/components/ui/*` and `routes/databases/queries.ts`, and the app map's part panel links to them ("Open", "Backups", "Settings"). The breadcrumb and the New menu know about Databases; whether the sidebar shows a Databases link was not checked.

So the real question is not "what would a page need" from nothing, but **whether Stackstead should keep a workspace-level Databases page at all**, given that the drawing and the ruling put databases inside apps. Question 1 below.

## What the server already exposes

All of it is already used by the live pages.

| Need | Exists | Where |
|---|---|---|
| List every database in the workspace | Yes, as services with `kind: database` in the project list (name, status, image, tag, project, environment, server name) | `GET .../projects`; `allDatabases` in `web/src/routes/databases/queries.ts` |
| Engine, version, pgvector, Redis settings, user, database name, developer-tunnel switch | Yes | `databases.Settings` (`internal/databases/databases.go`), service settings |
| Create | Yes, admin and up, medium risk | action `database.create`, `POST .../environments/{id}/databases` |
| Link to an app and the variable it gets | Yes, developer and up | `database.link`; `GET .../services/{id}/variables` |
| Apps linked to a database | Yes in Go (`databases.LinkedApps`) | shown on the database page |
| Tunnel from your computer (`stackstead db connect`) | Yes, with a 4-tunnel limit and an Activity record | `tunnel.open`, `database.set_tunnel_access` (admin, high risk) |
| Upgrade the version | Yes, owner only, high risk | `database.upgrade` |
| Snapshots taken before a deploy (PostgreSQL only) | Yes, list and restore | `GET .../databases/{id}/snapshots`, `database.restore_snapshot`; `KeepSnapshots`, `SnapshotMaxBytes` |
| Backups: policy, run now, runs | Yes, per service | `PUT .../services/{id}/backup`, `POST .../backup/run`, `GET .../services/{id}/runs`; Backups page |
| Memory, CPU, logs, deployments | Yes, per service | `.../services/{id}/metrics`, `/logs`, `/deployments` |
| Search | Yes, databases are a search group | `search_handlers.go` |

Secrets follow AGENTS.md: the password is sealed, never logged and shown only to roles allowed to reveal it.

## What is missing

1. **List-level facts.** The project list carries only name, status, image and tag. Engine and version are guessed from the image (`engineOf`). A list that shows size on disk, memory against its limit, last backup and whether it is linked to anything needs one more call per database, or a new list endpoint (`GET .../databases`) that returns them in one go. There is no such endpoint today.
2. **Disk size of a database.** The drawing shows `diskGb` per part. Whether the helper reports a volume's size per database is not confirmed; the dev seed says per-part CPU and memory cannot be seeded without a real helper. Needs checking before promising a "Size" column.
3. **Last backup and "not backed up" per database.** The Backups page has the coverage table, but not as a list a Databases page can reuse without its own query.
4. **Connection count, slow queries, tables, row counts.** Nothing reports them. `proto/backup.go` has a table row count for restore checks only. A "Data" view is not possible yet (the drawing's terminal for a database part is greyed, "Coming soon").
5. **Redis and PostgreSQL only.** No MySQL, MariaDB or MongoDB. Any page copy that lists engines should say only these two.
6. **No dev seed for databases on their own.** The seed (13 databases) has them only through apps, so a list page can be compared with the drawing's parts, not with a drawing of its own.
7. **Restore into a copy** and **import** exist for apps and the Dokploy import; a database-only import or "restore as a new database" is not an action.

## How it would fit the v6 pieces and tokens

If a page is built, it uses only what exists in `web/src/v6/` (the drift test requires this) and no new look:

- Page frame and title: the same `mx-auto max-w-270 py-3` head the live list uses, `text-title`, one sentence under it.
- A list: the `Table` piece, one row per database, the way Apps and Servers are drawn: name (mono, links to the app's part), engine and version, "in <app>, <environment>" with the server, state as `ToneWord`, memory against limit and disk where the helper reports them, last backup. Same greying rule for anything the server cannot report: "Coming soon", never invented numbers.
- Empty state: `Empty`, in the message style (what happened, does it matter, what to do). Today's wording is close; no em dashes.
- State words: `serviceState` and `partState` already give the tone and word the drawing uses ("Healthy", "Failing").
- New database: the existing dialog, rebuilt on v6's dialog and form pieces. It is also reachable from "New" and from Add an app, so it should stay a single piece.
- One database: do **not** give it a page of its own, as ruled. Open it as the part on its app's tabs (`/<workspace>/apps/<app>?part=<name>`), which is what the drawing's part panel does; its Connection, Linked apps, Connect from your computer, Version and Redis sections move into the part's panel and Settings tab.
- Colours, sizes, corners: tokens from `web/src/styles.css` only; no `text-[13px]`, no palette colours.
- Phone: a stacked list like the Apps list.

## Open questions for the owner

Each has the default if nothing is said.

1. **Keep a Databases page, or retire it?** The drawing and the 2026-11-23 ruling put databases inside apps. Default: keep a small list (it is what the New menu and search lead to) and make each row open the part on its app, as the ruling says; remove `/$ws/databases/$id` and `/$id/$section` as pages (no redirects, per the 2026-11-24 ruling, so every link is replaced).
2. **A database shared by several apps.** The server links one database to many apps (`LinkedApps`), but the drawing shows a part inside one app. Which app does a row open? Default: the app it was created in; the others are listed in its panel.
3. **Where do Version upgrade and Connect from your computer go** if the page goes? Default: the part panel's Settings tab, owner and admin only, as today.
4. **Columns.** Default: Database, Engine, App and environment, State. Size, memory and last backup are added only once the server reports them (items 1 to 3 above); until then they are not shown, not greyed, to keep the page small ("clearer means less on screen").
5. **Do we need a database-only import or "restore as a new database"?** Default: not now; the Backups restore and the Dokploy import cover it.
6. **Should the Databases page show Redis?** Default: yes, as in the drawing's parts.

## Left as Coming soon

A data view (tables, rows, a query box), connection and slow-query figures, a database-only import, and engines other than PostgreSQL and Redis.

## For the release notes

None: nothing changed.
