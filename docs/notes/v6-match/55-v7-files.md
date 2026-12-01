# V7: an app's Files

Drawing: `redesign/v7/views/tools7.js` `tabFiles7` and `redesign/v7/views/files.js` at `#/app/teme/files` and `#/app/telema/files` (styles `.l7-*`, `.f7-*`, `.toast`, `.dlg` in `redesign/v7/app.css`). Owner, 2026-12-01: the live page must be the drawing, exactly, built on the Files API that exists (#815, `internal/api/files_handlers.go`); what is not built is not drawn.

## What changed

- **A Files tab** after Terminal (`web/src/routes/apps/AppFiles.tsx`), for everyone who sees the app: viewers look, developers change.
- **The rail**: "On {server}" lists the folders the app keeps on its server, one per volume, whichever parts mount it; a part off the server (file storage found from its variables, as the map finds it) under "Off the server", with a link to Variables; the note says they are kept through every deploy and how they are backed up, from the app's real backup policy.
- **One folder**: the path as crumbs and in full, Find in this folder, New folder and Upload; folders first, then files, each with its size, how long ago it changed, Download (a folder as .tar.gz) and Rename / Delete; a text file opens beside the list to edit and Save (up to 1 MB, not for images or archives). Files dropped on the list are uploaded there.
- **Asks first**: Delete asks, saying whether a backup still holds the file and for how long; an upload that would replace a file of the same name asks too.
- **Paths never leave the volume**: every path is built from names the listing gave, or one typed name that may not hold `/`, `\`, `.` or `..`; the control server refuses one anyway (`internal/files` `Clean`), and a new test sends `../` through every Files route and checks the helper is never asked.
- **Failures say so**: a folder that cannot be opened, a download or upload that fails, or a name that cannot be used each say what happened and that nothing was changed, in the control server's words where it gave some.
- Shared pieces: `RailGroup`, `RailItem`, `RailNote` (`web/src/components/rail.tsx`, identical to the Terminal PR's copy, so either merges first), `Toast7` and `say` (`web/src/components/toast7.tsx`, the drawing's toast through sonner), `Confirm7` (`web/src/components/confirm7.tsx`, the drawing's question box), the Files API client `web/src/api/files.ts`.
- New tokens: `--veil` (both themes), `--leading-toast`, `--leading-edit`, `--radius-9`, breakpoints `rail`, `rail-s`, `f7`; utilities `grid-cols-rail`, `grid-cols-f7`, `grid-cols-f7-open`, `w-f7-q`, `w-dlg`, `shadow-float`, `transition-rail`, `transition-try`.

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, `web/e2e/v7/files.mjs`) at 1536 and 1920, word by word and property by property: a volume list and a folder, a folder inside it, a text file open, an empty folder, an upload in progress, the question before deleting, an error, and an app with no files on its server. The dev seed's helpers do not run, so the Files API answers with the drawing's own folders, sizes and days, and the backup policy is the drawing's (each night at 02:00, kept 14 days).
- `go test ./internal/api -run TestFiles`, `tsc -b`, `biome check src`, `vitest run`, `npm run build`.

## Left out

- **SFTP** (the drawing's "SFTP for media" card, Turn on for 7 days): the backend has no SFTP, so the card is not drawn.

## Kept different, for the owner's OK

1. A folder's size is not shown, in the rail or on a folder's line: the helper lists names, and a folder's own entry size is not what it holds. Adding up a whole volume on each look would read every file in it.
2. The upload toast says "Keep this page open until it is done." with how far it is: the upload goes from this page, so the drawing's "Big files carry on if the connection drops. You can leave this page." would not be true.
3. The outside storage line takes where it is from the map, which reads the variables' names only (their values are sealed): Telema's S3_ENDPOINT and S3_BUCKET say "S3-compatible storage", not "Cloudflare R2". It names the variables by their shared first word ("S3_ variables"), or "storage variables" when they share none or the person cannot see variables.
4. A folder that cannot be opened says so in the list in the error colour (the drawing has no such state).
5. Viewers see the folders and files but get no Download, Upload, New folder, Rename or Delete (the API keeps those to developers).

## For the release notes

An app has a Files tab: the folders it keeps on its server, to browse, upload to, download, rename, delete (it asks first) and edit text files in place.
