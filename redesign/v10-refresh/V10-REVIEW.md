<!-- Scope and repeatable checks for the V10 offline prototype. -->
# V10 walkthrough and coverage

Open `stackstead-v10.html` in Chrome. Each portable HTML file runs its own sample workspace. Stay in one tab to see changes carry over between screens. Reloading resets deployments, files, migrations and database previews. Use sample data only.

## What to try

| Start here | Actions and results |
| --- | --- |
| Apps / Add an app | Search by GitHub account, try a tagged Docker image or import sample Compose YAML. Choose a server, adjust memory, assign an icon, check the public service and port or keep the app private. Check the address, health checks and backup schedule before deploying. |
| Plantnimals repository | Choose GitHub or a server for builds, enter a release command and choose whether to wait for checks. Start with an empty database or match a sample Dokploy database. Return to the picker during a migration to resume it. After switching, inspect the new app and its build settings. |
| Templates | Browse 18 examples, filter, sort, mark favourites and review the service breakdown. Use a template to open the same configuration flow. |
| Telema / App settings / Manage parts | Choose Add a part. Add a managed database, tagged image, background worker, GitHub service or Compose services. Review memory, links and naming conflicts. Inspect the result in settings and the Architecture map or list. |
| Telema / App settings / Code & build | Choose Show the step. Inspect the GitHub Actions example, reveal an inert token or switch to the webhook instructions. All addresses and credentials are examples. |
| Telema / Database | Browse sample PostgreSQL tables, search by column, sort, inspect a row and copy its JSON. Structure lists columns and null counts. The SQL tab evaluates simple SELECT examples locally. Teme also has an analytics database. |
| Database / Engine & version | Choose Try on a copy. Compare matching counts or simulate a mismatch. Only a matching trial can switch. Reopen the panel to restore the previous version. When there is no higher sample version, the panel labels the trial as a simulated patch. |
| Database / Who reaches it | Open a tunnel to inspect the command and preview a local address. Reopen it and close the session. The sample allows four sessions and illustrates the 30-minute idle and eight-hour total limits. No network port opens. |
| Apps / Add an app / Dokploy | Inspect Happy or start a sample project. Match databases, review counts, switch a service or leave it on Dokploy, include it again and download a report. Web-only switches can be reversed for seven days or until the move is finished. Data switches have no undo action. |
| Teme / Files | Create a folder and upload a sample text file. Edit, save, download, rename or delete it. Try the SFTP preview. The browser keeps uploaded content in memory. |

## Repository comparison

The comparison used `main` in [Stackstead](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead), especially the following screens under `web/src/routes/`.

- `apps/AddAppPage.tsx`, `apps/AddAppSource.tsx`, `apps/AddAppParts.tsx`, `apps/AppSettings.tsx` and `apps/NewServiceDialog.tsx`
- `apps/part/database/NewDatabaseDialog.tsx`, `Inside.tsx`, `Connect.tsx` and `Update.tsx`
- `apps/AppFiles.tsx` and the migration pages and steps under `imports/`

The database picker includes PostgreSQL 16, 17 and 18 with optional pgvector, MariaDB 11.8 and 12.3, MySQL 8.4, Redis 8, Valkey 9 and ClickHouse 26.3 and 26.8. Redis and Valkey have persistence, eviction policy and an optional data limit separate from the service allocation. The choices represent the repository snapshot. They do not query a registry.

## Limits

- The PostgreSQL browser uses generated rows and illustrative sizes. No queries reach a database. It supports a small subset of SELECT with equality, grouped counts and limits. It excludes writes, the owner change window and the production SQL engine. New empty PostgreSQL parts have no fixture rows.

- This is an offline design preview. It runs no commands, builds, authentication, backups, database updates or DNS changes. It never connects to GitHub, Dokploy or a live server. Sample plans and example CI snippets require validation against a real installation.
- The sample GitHub readings have fixed branches and repository contents. The Compose reader supports one to four image services in a small indented example. It does not reproduce arbitrary YAML, multiple discovered Compose files or every conflict and shared-variable decision in the production importer.
- Sample projects in the general migration planner demonstrate service decisions and reports. Only a migration paired with Add an app creates a dashboard app. Counts, copies, addresses and time limits are illustrative. The preview shares the app's parts across its sample environments.
- Files accepts a batch up to 5 MB in the listed formats. Text editing applies to supported text files. Downloading a folder exports a listing. Some bundled binary examples have metadata only.
- Theme, pins, icons and template favourites may persist in browser storage. Never enter real credentials or upload private data.

## Verification

See `README.md` for commands. `workflows.cjs` exercises the actions above, including failed validation, a mismatched test copy, restore, a resumed migration, file editing and narrow-screen menus. `creation.cjs` covers source selection through deployment. `review.cjs` checks 167 routes at four widths, including light and dark themes, control names, links, overflow and Orbit connections. The checks cover selected interactions in offline Chrome. They do not establish full backend parity or verify every possible workspace state.

## Older screen layouts

The live view comparison found V7 renderers still serving the control server and app server overviews (`servers7.js`), Add a server (`servers.js`), sign-in, setup, password recovery and invitations (`signin.js`), and the return from GitHub (`github.js`). Environments, Addresses, Variables and Terminal retain earlier sections inside the newer navigation and tool layouts. Sharing an old file on disk alone does not establish which view the browser displays.

Open `update.html` to review the separate control server update proposal. The built-in progress strip in `stackstead-v10.html` remains available for comparison. The new preview illustrates the release lifecycle, simulated backup and automatic recovery, server helpers and settings. It uses a sample source and never requests access keys. The preview selector and pause control are for demonstrations only.
