# Phase 6 (Dokploy importer): what the references do

Read on 2026-11-18. Paths are under `.references/`.

## What a Dokploy API key gives

- Every tRPC procedure is also REST at `/api/<router>.<procedure>`, with the key in the `x-api-key` header (`dokploy-canary/packages/server/src/lib/auth.ts`). Temps uses exactly this (`temps-main/crates/temps-import-dokploy/src/client.rs`).
- Settings, complete: `project.all`, `application.one` (with domains and mounts), `compose.one` and `compose.loadServices`, each engine's `*.one` (postgres, mysql, mariadb, mongo, redis, libsql), `mount.*`, `registry.*`, `destination.*`, `backup.*`, `volumeBackups.*`.
- Environment variables and database passwords come back in plain text: env is decrypted on read; `databasePassword` is a plain column.
- No export bundle. `project.duplicate` copies inside one Dokploy only.
- Dokploy's own server-to-server transfer stops the source and pipes `tar -czf -` of each volume and bind directory over SSH (`apps/dokploy/server/api/routers/transfer.ts`, `packages/server/src/services/transfer.ts`).

## Dokploy's own backups

- Database dumps go to S3 with `rclone rcat`, unencrypted (`packages/server/src/utils/backups/utils.ts`):
  - Postgres: `pg_dump -Fc --no-acl --no-owner | gzip` (custom format despite the `.sql.gz` name).
  - MySQL: `mysqldump --single-transaction`.
  - MariaDB: `mariadb-dump --single-transaction --databases`.
  - Mongo: `mongodump --archive --gzip`.
  - libsql: a tar.
  - **Redis: no dump.**
- Volume backups exist since about mid-2025: one uncompressed `.tar` per named volume, taken live unless `turnOff` stops the app first. **Bind mounts are not covered.**
- The API can create backups, run one now (`backup.manualBackup*`, `volumeBackups.runManually`), list files (`backup.listBackupFiles`) and give download URLs.

## How other platforms import

- **Temps** imports from Dokploy over the API key only. It copies no volumes. It copies a database only when Dokploy exposes the database's external port; otherwise it prints manual dump commands (`temps-main/crates/temps-import-dokploy/src/importer.rs`).
- **Openship** adopts any Docker host (Coolify, Dokploy, Dokku, plain Docker) over SSH. There is no agent and no panel API (`openship-main/packages/platform/src/engine/modules/migration/`):
  - It runs a state machine: adopt, then quiesce (stop the originals), rsync volumes and bind mounts server to server, deploy, verify, wait for the user to confirm, then tear down. Rollback restarts the originals.
  - Each run gets a temporary SSH key and pins the host key.
  - Images move with `docker save | ssh docker load`.
- **Coolify** moves a server's settings between Coolify instances with no data, and imports databases from an uploaded dump.
- **CapRover** backs up its own configuration only.
- **ServerOS, seelf, HivePaaS, ZaneOps, Dokku:** no importers. ZaneOps adapts Dokploy compose templates only.

## What Stackstead takes

1. **Settings from Dokploy's API.** They are exact: Git source and branch, build settings, domains, environment variables, database credentials.
2. **Data over a temporary SSH login, copied server to server:**
   - It covers Redis, bind mounts and anything else on disk.
   - rsync allows a small final catch-up just before switching.
   - Nothing is installed on the Dokploy server.
3. **The switch per service, Openship's shape:**
   - Copy everything while the old service runs.
   - Stop the old service.
   - Copy what changed since.
   - Start on Stackstead.
   - Move the domain.
   - Keep the Dokploy copy stopped but intact, to go back.
