# Phase 9, database tools, task 9: a database's users on screen

Plan: Task 9 (`docs/superpowers/plans/2026-11-26-phase-9-database-tools.md`). Drawing: `redesign/compare-phase9-database-v1.html`, the right-hand side of pieces 1 and 3. Builds on task 7's list (`GET …/databases/{id}/users`) and task 8's change (`POST …/users/{app}/password`); this task is web only.

## What it shows

- **The part panel** (under the numbers): one line per linked PostgreSQL part, for example "web signs in as shop_web, its own user · signed in 2 min ago". A part that set its own address says so instead. Nothing is shown until a user exists.
- **Settings, Users** (its own section, after Linked parts): each linked part's user name, its sign-in words, and Change password for admins and owners. A developer or viewer sees the list only. No password is ever shown.
- **Progress:** while a change is under way the button is off and the state reads "Changing its password…". The list is asked again every two seconds until the change ends.
- **Failure:** a change that ends with the same user name did not go through; the part is still on its first user, and the words say so, pointing to Activity for the reason. A new name is announced with a toast.
- **Sign-in states**, in one place (`userState` in `web/src/routes/apps/part/database/Users.tsx`): not made yet; waiting for its first sign-in check; signed in (time from the last good check); could not sign in, with the reason from the proof; changing; uses an address it set itself.

## Decisions taken without the owner

- The part name (not the app name) is the one that signs in, so the line reads "web signs in as …" in a multi-part app. The drawing shows a single-part app.
- Change password has no confirmation dialog. It does not cut the app off (task 8 keeps the first user until the second one is proved), and it needs admin or owner rights, which the server checks.
- The UI never shows the password. The new user's name is shown only after a change goes through.

## Tests

`web/src/routes/apps/part/database/users.test.tsx`: the state words, the Settings list with no password in it, developers without the button, admins' change with its progress, and a change that did not go through.

## Checks

- `npx tsc -b`, `npx biome check src`, `npx vitest run` (68 files, 522 tests), `npm run build`: all pass locally.
