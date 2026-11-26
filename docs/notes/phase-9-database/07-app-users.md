# Phase 9, database tools, task 7: each linked app its own user, and the proof

Issue #643 (part of #628). Design: section 5.4. Plan: Task 7.

## What it does

- Every minute the control server (`databases.Users`, started in `cmd/brain/serve.go`) looks at each app linked to a running PostgreSQL database:
  - **Make.** An app with no user gets one, named by `databases.UserName` (`<app>_<part>`, lowercase, anything else turned into `_`; never starting with `pg_` or a digit; a kept word such as `user` gets `_app`; cut to 63 characters with a unique ending; a taken name gets `_2`, `_3`). A password is made and sealed like the other secrets. The helper job `dbUser` (`make`) creates the role as the database's owner user with the owner role's rights (it is granted the owner role and its sessions run as it, so everything it makes belongs to the owner role, as before). The password reaches PostgreSQL only as a SCRAM-SHA-256 verifier computed by the helper, so it is never in PostgreSQL's logs or statement text.
  - **Prove.** Right after it is made and then once an hour, the helper signs in with the user from the app's own private network: a one-off container (the database's image, 64 MB) on the app's network runs `psql -h <database> -U <user> -c "select current_user"`, with the password in a file only that container can read. A failed proof puts the user back (`ensure`: the role made again or its password set again, the rights given again) and tries once more. If that also fails, the alert `database-signin` (an outage for the app) says the app cannot sign in to its database and links to the database's part. It clears when a proof passes.
  - **Move the address.** `DATABASE_URL` (and the other automatic address variables) carry the app's own user only once that user was made and proved. Until then, and for the app's running copies until their next deploy, the shared owner user keeps working, so the app is never handed an address that does not work.
  - **Remove.** When a link goes away, the user is marked unlinked and is dropped once the app no longer runs with it: the app was deleted, is stopped, or a deploy succeeded after the unlink. Dropping ends its sessions, hands anything it owns to the owner user, and removes the role.
- Activity: "Made `<name>` in `<database>`, `<app>`’s own user. `<app>` signs in as it from its next deploy; until then it keeps the shared user." and "Removed `<name>` from `<database>`: `<app>` no longer uses it." Both are actions (`database.user.made`, `database.user.removed`) done by Stackstead itself.
- Migration `00057_database_users.sql`: `database_users` (workspace, database, app, name, sealed password, active, made, proof times and error, unlinked).

## Who may do it, what is never recorded, what a failure leaves

- **Who:** no person does it. Stackstead makes, proves and removes users on its own; the two actions refuse any actor but Stackstead itself. Changing a password (task 8) is for admins and owners.
- **Never recorded:** the password. It is sealed in `database_users`, sent to the helper inside the job, given to PostgreSQL only as a verifier and to the proof container only as a file. Errors from the helper have the verifier and the password masked before they are returned or stored as the proof error. Activity has the user's name, never its password.
- **On failure:** the app keeps the address it has. A user that cannot be made is retried after five minutes and the app keeps the shared user. A user that cannot be proved after being put back raises the alert; the app's running copies are not touched, and a new deploy uses the own user only if a proof passed. Removing waits until the app no longer uses the user, so nothing running loses its sign-in.

## Review Focus 3

An app that set its own address (`DATABASE_URL` or the link's address variable, at the app's own level or its environment, live or staged) gets no user: nothing is made and nothing moved (`TestOwnAddressLeftAlone`). The panel's wording for it is task 9.

## Where main differs from the plan

- The plan's table is keyed by `link_id`. Links are not a table of their own on main (a database is linked to an app by the app's settings), so `database_users` is keyed by the database and the app (`unique (database_id, service_id) where active`), and the unlink is noticed by the minute loop rather than at the moment of unlinking.
- The address moves only after the user is made **and proved** (the plan has it move at the next deploy). A user that does not work is never handed to an app.
- `Prove` is a helper job (`dbUser`, `prove`) run by the minute loop, not a function called with a link.
- Redis databases and stopped databases get no users; the same goes for MySQL and others until they have the same tools.
- The turn-taking partner name (`<name>_b`) is kept free now so that task 8 can make it later without a clash.

## Tests

- `internal/databases/username_test.go`: `TestUserNameRules` (the plan's table and more).
- `internal/databases/users_test.go`: `TestLinkMakesTheAppsOwnUser` (made, proved, the address carries it, Activity without a password), `TestNameTakenInTheDatabase`, `TestOwnAddressLeftAlone` (Review Focus 3), `TestProofFailsThenPasses` (put back, alert raised, alert cleared), `TestUnlinkRemovesOnceUnused`, `TestRedisAndStoppedDatabasesGetNoUsers`.
- `internal/agent/dbuser_integration_test.go` (real PostgreSQL 18): `TestAppUsers` (made with a verifier, signing in over the network works and a wrong password is refused, tables it makes belong to the owner role, the password is nowhere in the database's files, a taken name said as taken, ensure sets a new password and puts a dropped user back, a dropped user can no longer sign in, names and passwords the job would not write as they are refused).
