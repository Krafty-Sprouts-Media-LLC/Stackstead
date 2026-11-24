# Phase 8, alert routing, task 3: a mail service per workspace, and email to people

Issue #429 (part of #426). Spec section 8 (and 13 for who may change what). Plan Task 3.

## What it does

- **One mail service per workspace** (`notification_mail`), and one for the installation. Actions `notify.mail.save` and `notify.mail.test` (and the `notify.instance.mail.*` pair), admin. Saving it makes sure the workspace has its one email channel, which waits for a test. The test goes to the person testing (and the other addresses), whatever the levels. The password is sealed and never returned.
- **The email channel** keeps only "Other addresses" (`config.others`). Its levels apply to them only. Saving a second email channel edits the one there is. The form from before still works: an email channel saved with a mail server saves the mail service too.
- **People choose for themselves** (`notify.choice.set`, any member, their own choice only; `notify.instance.choice.set` for instance admins): Everything, Only what wakes me, Only what is mine, None. Owners and admins start at Everything, developers and viewers at Only what is mine.
- **What is theirs** (`Route.Mine`): whoever started a failed deploy, and the people added to the app (`project_people`), for every alert of that app. Everything and Only what wakes me include it; only None stops it.
- **Whoever started a deploy** is stored as `deployments.started_by_user`: a person in the dashboard, with their own token, or through the assistant. A deploy token, GitHub and the registry name nobody.
- **Queueing:** one outbox row per person (`user_id`, `recipient`, `mine`), plus one for the other addresses. **At send time** a person who left, or whose choice no longer takes the row, gets nothing. "It is back" reaches a person only if they got the problem.
- **The installation's alerts** go to instance admins, at their choice (Everything by default).
- **What an app hears** (`project.notify.set`, developers and up who can see the app): matters less, the people added to it (members only), which environment is production (one of its own), which others are as loud.

## Storage (migration 00041)

`notification_mail`, `notification_choices`, `notification_outbox.user_id`, `recipient`, `mine`, `deployments.started_by_user`.

Moving today's email channels, per workspace: the first email channel's server becomes the mail service, and every email channel of the workspace becomes one (the first), with all their addresses in "others", on if any was on, levels Wake me and Tell me today. Waiting messages move to it. The mail service takes the first channel's id, so its sealed password still opens (`legacy_aad`); the next save seals it under the mail service's own label.

Down puts the server back on the remaining email channel, with the others as its recipients. A password saved since the move cannot be carried back, and must be entered again.

## Where main differs from the plan

- Migration 00041, not 00038.
- The plan re-seals the password in the migration; SQL cannot reach the master key, so the mail row keeps the channel's id and label until its next save (`legacy_aad`), as above.
- `SMTP.Send` is unchanged: the outbox gives it a channel whose settings are the mail service's and whose `to` is the row's recipient.
- The outbox also stores `mine` per row, so a send-time check of "their choice still takes it" counts what is theirs.
- `project.notify.set` lives in `internal/notify/apps.go`, and checks the app with `projects.Get`, so a developer changes only apps they can see.
- The dashboard only changes the email channel's line ("To people by their choice, and ..."). The mail service form and the choices come in task 7.

## Tests

`internal/notify/people_test.go`: `TestRoleDefaults`, `TestRecipientsByLevel`, `TestPersonWhoLeftGetsNothing` (Review Focus 1), `TestEmailChannelOthersByLevel`, `TestInstanceAlertsToInstanceAdmins`, `TestAppSettingsAction`, `TestEmailChannelsMoveOntoTheMailService` (the migration). `internal/alerts/route_test.go`: `TestDeployStarterHears`, `TestAppPeopleHear`. `internal/deploys/person_internal_test.go`: `TestPersonBehind`.
