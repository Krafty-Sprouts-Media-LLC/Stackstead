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

## Review fixes (2026-12-02)

- **Safety (#1234), backend included.** An upload never replaces a file unless the person chose Replace: `PUT /upload` refuses a name that is there (409 `files_exists`) unless `replace=1`; the control server checks with a `stat` job before a byte is sent, and the helper checks again and renames with `RENAME_NOREPLACE`, so a name past the first 1,000 or one added since the list loaded is caught too; the tab then asks and sends those files again with Replace. A save sends the version it opened (sha256 of the text) and the helper refuses one changed or deleted since (409 `files_changed`); the tab says so and offers Reload. Uploads have a limit (`STACKSTEAD_FILES_UPLOAD_MAX`, default 5 GB, 413 `files_too_big`) and must leave 1 GiB free on the volume's disk (507 `files_space`). A file with CRLF line endings keeps them on save. A failed multi-file upload names the files that went through. Deleting or renaming a folder that holds a secret-looking file, or renaming to a secret-looking name, needs admin or owner, as opening that file does. A helper without the new `FilesGuard` capability gets no Files change ("Update this server's helper"). Tests were written first and seen failing; `go test -race` for internal/files, internal/filesvc, internal/agent (Files tests) and internal/api (Files tests); an Opus security review, whose points are fixed (the version is checked as 64 hex digits on both sides, a save without one is refused, the version is read and the file written through one handle, unknown refusal codes are only words, a disk whose free space cannot be read takes no upload).
- **Fidelity.** The upload toast names the full path ("uploads/2026"); the empty state always has its second line; Download's hint is the drawing's `data-tip` tooltip; clicking the dimmed page closes the question box, which fades and pops in as drawn.
- **The check.** No whole-block `@text` waivers on l7-fs, toast or toast-s: a volume's size, a folder's size, where an off-server app's files are kept, and the upload's percentage are each waived alone; new states compare the Rename/Delete menu, a non-text file open, and "Nothing here matches.".

## Second review fixes (2026-12-02)

- **Download's hint.** It is drawn: `data-tip` is what the drawing itself uses for its one tooltip (`#tip`, `app.js` showTip), and the live page's `TipLayer` (`web/src/components/tip.tsx`, mounted in `main.tsx`) draws any `[data-tip]` the same way. A new state, `download-tip`, hovers a row's Download on both sides and compares the drawing's `#tip` with the live tooltip, box and words ("Download as .tar.gz" on a folder).
- **Uploads are checked before their bytes are sent.** `GET /upload-check?volume&path&size[&replace=1]` gives the same 409 `files_exists`, 413 `files_too_big` and 507 `files_space` refusals as the upload, without a body, and the tab asks it before each file. The upload checks again and the helper checks once more as it writes, so a name added in between is still caught (and asked about). The browser check now uploads three 6 MB files, and a new state, `upload-there`, picks a 6 MB `robots.txt`: it fails unless the Replace question comes with no byte sent.
- **Words.** The room refusal counts in GB of 2^30 bytes, as the margin is, so the margin reads "1 GB".

## How it was checked

- `web/e2e/v7-match.mjs` (CI job `v7-match`, `web/e2e/v7/files.mjs`) at 1536 and 1920, word by word and property by property: a volume list and a folder, a folder inside it, a text file open, an empty folder, an upload in progress, the question before deleting, an error, and an app with no files on its server. The dev seed's helpers do not run, so the Files API answers with the drawing's own folders, sizes and days, and the backup policy is the drawing's (each night at 02:00, kept 14 days).
- `go test ./internal/api -run TestFiles`, `tsc -b`, `biome check src`, `vitest run`, `npm run build`.

## SFTP card (#815, 2026-12-06)

- **Built, as drawn** (`web/src/routes/apps/SftpCard.tsx`, design `docs/decisions/0021-sftp-one-volume.md`): "SFTP for {volume}" with Off, or "On until {date}", the drawing's words and Turn on for 7 days; once on, Host, Port, User and Sign in, and Turn off. The toasts are the drawing's ("SFTP on for media", "Until 5 December. Every login and change is in Activity."; "SFTP off for media", "Anyone connected was disconnected.").
- **Only owners and admins** get the buttons; everyone who sees the tab sees whether it is on.
- **The sign-in is shown once**, in the drawing's question box (`.dlg`): the private key to download, or the password to copy. The card never shows it again.
- The check compares the card off (in every state's rail) and on (state `sftp-on`).

## Left out

Nothing of the drawing.

## Kept different, for the owner's OK

1. A folder's size is not shown, in the rail or on a folder's line: the helper lists names, and a folder's own entry size is not what it holds. Adding up a whole volume on each look would read every file in it.
2. The upload toast says "Keep this page open until it is done." with how far it is: the upload goes from this page, so the drawing's "Big files carry on if the connection drops. You can leave this page." would not be true.
3. The outside storage line takes where it is from the map, which reads the variables' names only (their values are sealed): Telema's S3_ENDPOINT and S3_BUCKET say "S3-compatible storage", not "Cloudflare R2". It names the variables by their shared first word ("S3_ variables"), or "storage variables" when they share none or the person cannot see variables.
4. A folder that cannot be opened says so in the list in the error colour (the drawing has no such state).
5. Viewers see the folders and files but get no Download, Upload, New folder, Rename or Delete (the API keeps those to developers). The owner's ruling, 2026-12-02: viewers see the list only; opening and downloading need the developer role or higher.
6. A file over 1 MB says "Over 1 MB, so it is not shown here." (new words; the drawing has only "Not text, so it is not shown here.", which would not be true of a large text file).
7. Focus starts on Cancel in the question box (safer: Enter does not delete); the drawing focuses nothing.
8. A failure toast stays 8 seconds (others 4.2), so its words can be read.
9. A save that finds the file changed shows a line saying so and Reload in place of Save (not in the drawing, which has no such moment).
10. The upload toast's second line (`toast-s`) is not compared word for word: the drawing's words there are the untrue "Big files carry on if the connection drops. You can leave this page." (item 2). It is a named deliberate difference in `web/e2e/v7/files.mjs`, so the check reports the difference by name instead of failing; the percentage before it is waived as a number.
11. A save is not locked against the app itself writing the same file in the moment between the helper's version check and its write. The check and the write use one open file, so the window is tiny, but an app writing at that instant could still lose its change or ours. Taking a lock would not help, as apps do not take Stackstead's locks.
12. The question box pops in from 2% of its height lower, not 4px. This is the drawing's own `.dlg` motion (`@keyframes dlg-pop { from { transform: translate(-50%, -48%) scale(.98) } }`, `redesign/v7/app.css`: centred at -50%, so it starts 2% lower); the 4px is the drawing's menus and hints (`menu-pop`, `pop`). The live box is placed by flex rather than by translate(-50%), so it starts at `translateY(2%)`, which is the same distance.

13. The SFTP card shows two things the drawing doesn't, which the owner's brief asks for: the server's host key fingerprint (a "Host key" line, so FileZilla's first "unknown host" question can be checked), and a line under the details saying what it runs as and that the port is open only while it is on (a firewall in front of the server must allow it). When the server's helper has not started it, a line says why.
14. "or with a password", beside Turn on for 7 days: the password sign-in the design offers after the key (decision 0021, question 3). The drawing has the key only.
15. A server whose helper is too old for SFTP shows "Update this server's helper to use SFTP." in place of the button.
16. The "On until" day is written as every date in the dashboard is since #842 ("Dec 5"); the drawing's card has a fixed "5 Dec". After turning off, if the server may still answer (its helper is away, or has not stopped it yet), the card says so in place of nothing.

## For the release notes

An app has a Files tab: the folders it keeps on its server, to browse, upload to, download, rename, delete (it asks first) and edit text files in place. An owner or admin can turn on SFTP for one folder for 7 days, for FileZilla or a script, with a key (or a password) made for it and shown once.
