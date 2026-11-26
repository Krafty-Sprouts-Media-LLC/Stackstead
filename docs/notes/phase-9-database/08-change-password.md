# Phase 9, database tools, task 8: change a password without cutting the app off

Issue: see the PR (part of #628). Design: section 5.4. Plan: Task 8. Builds on task 7 (#645).

## What it does

- `POST …/databases/{id}/users/{app}/password` runs `database.user.password` (admins and owners). It checks that the app has a user of its own and that no change of it is under way, records "Changing the password of shop_web, web’s user in orders-db: a second user takes over, web starts again with it one copy at a time, then shop_web is removed. Until then web keeps working as it is." and answers 202 at once. The change then runs in the background (`Users.ChangePassword`):
  1. The second user, the first's name with `_b` (or without it, the next time), is made with a new password. One Stackstead made before is put back with the new password; a user of that name Stackstead did not make is left alone and the change stops. The new user signs in from the app's own network.
  2. The app's address carries the new user from now on.
  3. The app's part is deployed again as it runs (`deploys.Engine.RestartWithVariables`, trigger `refresh`): the same image and live settings, variables read again, no build, no release step, nothing staged deployed or dropped. Like any deploy, new copies start and pass their checks before old ones stop.
  4. The new user signs in again (the proof, recorded), and the first user is removed.
- How it went is recorded in Activity, as the person who asked: "Changed the password: web now signs in as shop_web_b, with a new password. shop_web was removed." or the reason it did not.
- `GET …/databases/{id}/users` lists each linked app with its user (name, made, last proof and its error), whether it set its own address, and whether a change is under way. For task 9's screen. No password.
- Migration `00058_database_password_change.sql`: the deploy trigger `refresh`; `database_users.changing_since` (one change at a time; a change the control server lost ends by itself after 30 minutes) and `retired_at` (when a user stopped being the one the address carries).

## Who may do it, what is never recorded, what a failure leaves

- **Who:** admins and owners, signed in (high risk: assistants, MCP and API keys are refused). Developers and viewers are refused.
- **Never recorded:** either password. The new one is sealed, sent to the helper inside the job, given to PostgreSQL as a SCRAM verifier and to the proof container as a file. Errors have it masked. Activity names users, never passwords.
- **On failure (Review Focus 2):** before step 4, the first user is never touched and keeps working. If making or proving the second user fails, or the deploy fails, the address goes back to the first user and the second is removed: "Could not start web again with the new password: web did not pass its health check in 2 minutes. web keeps signing in as shop_web, which still works. shop_web_b was removed." A failed deploy keeps the copies that ran, so no copy ever runs with an address that does not work. If even putting the address back fails, both users are kept, since both work. A user that could not be removed is removed later, once a deploy has succeeded since it stopped being used.

## Where main differs from the plan

- The plan has a helper job "restart with current variables". A restart keeps a container's settings, so the new address would not reach it; instead the control server deploys the part again as it runs, which starts copies one at a time with health checks and keeps the old ones on failure.
- `{linkId}` is `{databaseId, serviceId}` (no link table on main, as in task 7).
- The list endpoint for task 9 is here, so task 9 needs only the web.

## Tests

- `internal/databases/password_test.go`: `TestPasswordChangeTakesTurns` (made, proved, the app started with the new address, the first removed, the next change takes the first name back, no password in Activity), `TestPasswordChangeRestartFails` (Review Focus 2), `TestPasswordChangeNewUserCannotSignIn`, `TestPasswordChangeLeavesAStrangersUserAlone`, `TestPasswordChangeWhoMay` (developer and assistant refused; one at a time), `TestLinkedUsersSaysWhoSignsInAsWhom`, `TestLeftBehindUserRemovedLater`.
- `internal/deploys/refresh_test.go`: `TestRestartWithVariables` (never deployed: nothing; the new address, the live image and settings, no staged variable or setting, no release step, staged changes kept, trigger and label; a failure says why).
- `internal/api/database_users_handlers_test.go`: `TestDatabaseUsersThroughTheServer` (list without passwords, no user: 422, developer 403, 202 and handed over, a second at once refused).
