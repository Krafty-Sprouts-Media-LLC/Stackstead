# Files (issue #815): server side

Status: drafted by the builder on 2026-11-28 from the owner's approved v6 drawing (approved 2026-11-28, the app's Files tab).
Parent: `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md`. Dashboard screen: a later piece, not this one. SFTP: a later piece.

## 1. What it does

An app's Files tab lists the named volumes of its parts first, then folders inside a volume. A person can upload, make a folder, download a file or a folder (as `.tar.gz`), read and edit text files in place, rename and delete. Every change is recorded in Activity with the volume and path, never the contents.

Files belong to a part's named volumes. Nothing outside a volume is reachable.

## 2. How the files are reached (protocol job)

The control server asks the helper with one job, `JobFiles` (`proto/files.go`), carrying a `FilesJob` (what to do, which service, which volume, a relative path, and any options). The helper:

1. Starts a short-lived one-off container (`internal/agent/docker` `RunOnce`) from a fixed image.
2. Mounts ONLY that one named volume, at a fixed path.
3. Runs as the part's own user: the service's `user` setting, else the image's `USER`, so ownership and permissions match what the app sees.
4. Performs the action inside, and removes the container.

This works while the app is stopped and when the image has no shell, because the helper's one-off container carries the file operation, not the app.

Image: `RsyncImage` (`internal/agent/rsyncimage.go`, Alpine 3.22, pinned by digest, already used by copies). The helper's own executable is bind-mounted read-only at `/stackstead-files` and runs `files <op> <path> [<to>]` inside `/stackstead-volume`, the one volume. Settled by the owner, 2026-11-28 (Q1).

Stream: uploads and downloads travel as binary frames on a stream id, as image copies do (`proto/build.go` `CopyStreamBase`); they are never held whole in memory on either side. Small operations (list, read, write, mkdir, rename, delete) are a plain job with a JSON result.

## 3. Actions (the only write path)

Registered in `internal/actions` (one write path). Read-only actions (list, read, download) are not Activity writes; the change actions are.

| Action | Minimum role | Activity |
|---|---|---|
| `files.list` | viewer (sees the app) | no |
| `files.read` (text, up to 1 MiB) | developer, or admin/owner for secret names | no |
| `files.download` | developer, or admin/owner for secret names | no |
| `files.write` (text) | developer; admin/owner for secret names | yes: volume, path |
| `files.upload` (streamed) | developer; admin/owner for secret names | yes: volume, path |
| `files.mkdir` | developer | yes |
| `files.rename` | developer; admin/owner for secret names | yes: volume, from, to |
| `files.delete` | developer; admin/owner for secret names | yes |

Delete's dashboard confirmation text, and its API error, says the file stays in last night's backup ("This file stays in last night's backup." for a file, and the same sentence for a folder).

A read-only volume (a mount the app declares read-only) takes no write, rename, delete or upload, and says so: "This volume is read-only, so nothing can be changed in it. Its files stay as they are."

## 4. API

Under the workspace and service, as the rest of the API:

- `GET    /api/v1/workspaces/{ws}/services/{id}/files?volume=<name>&path=<rel>` list (also `volume` alone lists the volume root; no `volume` lists the volumes)
- `GET    /api/v1/workspaces/{ws}/services/{id}/files/content?volume=&path=` read a text file (up to 1 MiB; `413` otherwise)
- `PUT    /api/v1/workspaces/{ws}/services/{id}/files/content?volume=&path=` write a text file (body is the text, up to 1 MiB)
- `PUT    /api/v1/workspaces/{ws}/services/{id}/files/upload?volume=&path=` upload, body streamed, with `Content-Length` checked against the volume's free space when known
- `GET    /api/v1/workspaces/{ws}/services/{id}/files/download?volume=&path=` download a file; a folder comes as `.tar.gz` (`path` is a folder)
- `POST   /api/v1/workspaces/{ws}/services/{id}/files/folders?volume=&path=` make a folder
- `POST   /api/v1/workspaces/{ws}/services/{id}/files/rename` body `{volume, from, to}`
- `DELETE /api/v1/workspaces/{ws}/services/{id}/files?volume=&path=` delete a file or folder

Errors follow the message style (what happened, does it matter, what to do). Cross-workspace access returns not found.

## 5. Safety

- Every path is relative to the volume. It is cleaned, then refused if it is absolute, contains NUL, or leaves the volume through `..`. Empty means the volume root.
- Inside the one-off container, each path component is opened with `openat` and `O_NOFOLLOW`: a symlink is never followed, so nothing outside the volume is reached through one. A symlink is listed as a symlink and cannot be read, written or entered.
- Read-only volumes take no writes (above).
- Limits: text read and write 1 MiB; a download of a folder is streamed; upload is streamed with no whole-file buffer; a listing is paged past 1,000 entries.
- Secret-looking names (`.env`, `.env.*`, `*.key`, `*.pem`, `wp-config.php`) need admin or owner for read, download, write, rename and delete. Everyone who sees the app still lists their names and sizes.
- The helper never logs contents.

## 6. Activity

Each change writes one Activity entry naming the workspace, the service, the volume and the path (both paths for a rename). Never contents, never the file's text.

## 7. Tests

- Unit (no database): path cleaning and refusal (`..`, absolute, NUL, leading slash, `a/../../b`), secret-name matching, the role table.
- Helper: fake backend tests for each operation and the read-only refusal.
- dbtest (CI): the actions and the API, workspace scoping and role refusals.

## 8. Status

Built in the first PR for #815: path rules, the in-container operations (`internal/files`, `internal/agent/files.go`), the job (`proto/files.go`), the change actions and the list/read/write/mkdir/rename/delete routes (`internal/filesvc`, `internal/api/files_handlers.go`), tests, and the docs section.

Streamed transfers (second commit on the branch):

- **Download (get, tar):** the helper runs the in-volume program and pipes its stdout into binary frames on the job's stream (`proto.FilesStreamBase` up, `3<<30`, so image copies below it and tunnels above it never clash). An empty frame ends it. The control server routes frames into a per-download pipe (`filesvc.Streams`); the first Read decides the answer, so a refusal (a folder given as a file, a server that is off) is still answered with its words.
- **Upload (put):** the control server sends the job first. The helper prepares the stream when the job arrives, before the next frame is read (`run.go`), so no byte can outrun it. The bytes follow as frames and an empty frame ends them. The job carries `Size`: the helper replaces the file only when exactly `Size` bytes arrived, through a temporary file renamed into place. The API requires `Content-Length`, so a dropped connection cannot replace a file with a short one.
- **Archive (tar):** built in the container, with links stored as links and never followed. Secret-looking names are left out unless the caller is an admin or owner (`IncludeSecret`).
- **Activity:** an upload records `files.upload` after it succeeded. A download is a read and is not recorded.
- **Limits:** no size cap on upload or download (the disk is the limit). Each transfer times out after one hour (`filesvc.StreamTimeout`).

Routes: `GET .../files/download?volume&path`, `GET .../files/archive?volume&path`, `PUT .../files/upload?volume&path` (body is the file; `Content-Length` required).

Not built: resumable uploads (Q2), the dashboard screen and SFTP.

## 9. Open questions (for the owner, in the PR and the issue)

- **Q1. Which image runs the file operations?** Settled 2026-11-28: the helper's own executable, mounted into `RsyncImage` (Alpine, pinned by digest). Shell-level checks were rejected because they cannot stop a symlink being followed.
- **Q2. Resumable uploads** are a later step (brief). Uploads that break off must be sent again whole.
- **Q3. Read-only volumes** are settled: the service's volume list already carries `ReadOnly` (`proto.Mount`, #730), and Files reads it from there.
