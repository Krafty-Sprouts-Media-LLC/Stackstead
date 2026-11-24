# Phase 8, alert routing, task 6: the API, and where an outage goes now

Issue #432 (part of #426). Spec sections 9, 12 and 13. Plan Task 6.

## Routes

- `GET /api/v1/workspaces/{ws}/notifications`: `outage` (where an outage goes now: channels, people, other addresses, `nobody`, `sentence`), `quiet` (the window, `now`, `next`, and `says`: "Quiet now until 07:00." or "Not quiet now. It starts at 23:00."), `mail` (configured, host, port, tls, username, from, hasSecret, and the email channel's status), `channels`, `roleDefaults`, `admin`. Below admin only `outage.nobody`, `outage.sentence`, `quiet` and `roleDefaults`: who else gets what stays with admins, as the channel list already did.
- `PUT .../notifications/channels/{id}/levels`, `PUT .../notifications/quiet`, `PUT .../notifications/mail`, `POST .../notifications/mail/test`.
- `PUT .../notifications/me` `{choice}`: the caller's own choice (there is no way to name someone else).
- `GET /api/v1/me/notifications`: `{workspaces: [{workspaceId, name, role, choice, default}]}`, plus "This installation" for instance admins.
- `GET`/`PUT /api/v1/workspaces/{ws}/projects/{id}/notifications`: `{mattersLess, people, productionEnvId, environments: [{id, name, loud, quiet}], outageSentence}`; the `PUT` goes through `project.notify.set`.
- The installation's own: `GET /api/v1/instance/notifications`, levels, mail, mail test and `PUT /api/v1/instance/notifications/me`, for instance admins.

Every change goes through an action, so it is in Activity.

## The sentence

`notify.Overview`: "An outage reaches Krafty ops on Telegram and email to owner@example.com, at any hour." When nothing would hear it: "An outage reaches nobody: no channel is on and email is not set up." (or which of the two is missing). An app's sentence starts "An outage of this app reaches ...", or, when it matters less, "This app matters less: after quiet hours, its outages reach ... Data at risk still wakes, at any hour."

## Where main differs from the plan

- People have no names in Stackstead, only email addresses, so the sentence names their address ("email to owner@example.com"), not "Kingsley".
- The workspace settings answer carries `admin`, so the screen knows what it may show.
- MCP and the assistant read no notification settings today, so no tool changed shape.

## Tests

`internal/notify/overview_test.go`: `TestOverviewSentence`, `TestOverviewReachesNobody` (Review Focus 3), `TestQuietState`. `internal/api/notify_handlers_test.go`: `TestNotificationSettingsAPI` (a viewer cannot set levels; an empty level list is refused with the action's words; below admin no channel list; a developer sets their own choice and an app's matters less; a viewer cannot).
