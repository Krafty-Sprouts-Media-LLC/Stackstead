# Phase 8, alert routing, task 7: the dashboard

Issue #433 (part of #426). Spec sections 9, 12 and 13. Plan Task 7.

Everything follows redesign/v6 and uses the settings engine (`Line`,
`SettingsPane`). No new pages and no redirects.

## Where it is

- **Settings, Where alerts go** (`routes/settings/ws/AlertsGo.tsx`, v6 `settings.js` section `notify`): the workspace's settings.
- **Settings, Your account** (`routes/settings/ws/Account.tsx`): your own choice for this workspace.
- **An app's Settings, Notifications** (`routes/apps/part/settings/Notify.tsx`, used by `routes/apps/AppSettings.tsx`): what the app hears.
- **Home** (`routes/home/attention.ts`): "An outage would reach nobody" under what needs you.
- The shapes and words the screens share are in `routes/settings/notify.ts`.

## Lines added (the owner OK'd them on 2026-11-24, with quiet hours made one line)

The drawing has Channels, Slack and Quiet hours in Where alerts go, and a
per-kind grid with "Send to" in an app's Notifications. Every other line is
new. Each one is drawn as a line of the section it sits in.

Where alerts go:

1. **Where an outage goes now**: the sentence from the API, in the warning colour when it reaches nobody. It comes first (spec section 12).
2. **Telegram** (one line per chat channel): where it sends and its state: Tested, Waiting for a test, Paused (with the reason), Not delivering. This replaces the drawing's "On / Off until a test arrives" words with the spec's.
3. **<channel> hears**: three switches, Wake me, Tell me today, Just keep it. Turning off the last one is refused with the server's words (a toast).
4. **Mail service**: host and from address, its state, and Set up or Change, which opens the mail form in the side panel. Saving sends a test to you.
5. **Other addresses**: the email channel's extra addresses (a shared inbox). A change sends the test again.
6. **Other addresses hear**: the email channel's levels (Wake me, Tell me today; email never takes Just keep it).
7. **Who gets email**: by role, in words ("Owners and admins: Everything. Developers and viewers: Only what is mine.").
8. **Quiet hours** (in the drawing, now working): None, 23:00 to 07:00, 22:00 to 08:00, and the saved window when it is another one. Its ⓘ says the rest in one sentence: "Quiet now until 07:00. In Europe/London." or "Starts at 23:00. In Europe/London." While quiet hours are on, its Time zone button opens the side panel to change the zone. The first time quiet hours are turned on, the browser's time zone is used.

Your account:

9. **Alerts by email**: Everything, Only what wakes me, Only what is mine, None. Its default (the dot and Reset) is your role's.

An app's Notifications:

10. **Where its outages go now**: the app's sentence.
11. **This app matters less**: a switch, off by default.
12. **Also tell**: the people added, each with a remove button, and "Add a person…" listing the workspace's members.
13. **Production is**: which copy is production.
14. **<environment> copy** (each other copy): Quiet (waits for the morning) or As loud as production.

Home:

15. **An outage would reach nobody**, with the sentence and "Choose where alerts go".

## Where main differs from the plan

- The plan names `NotificationsSettings.tsx`, `SettingsPage.tsx`, `AlertsChoice.tsx`, `routes/projects/ProjectNotifications.tsx` and `ProjectPage.tsx`. Since v6 the workspace's settings are `routes/settings/ws/*` lines, and an app's settings are `routes/apps/AppSettings.tsx`, so the lines live there. `NotificationsSettings.tsx` keeps the channel list in the side panel; its email form now asks for **Other addresses** (optional) instead of "To", and its states use the spec's words.
- Your account shows the choice for the workspace you are in (spec section 12 says "per workspace"); each workspace's Settings has its own. `GET /me/notifications` gives every workspace and is what the line reads.
- The v6 drawing of an app's Notifications has a switch per kind of alert and "Send to". The spec rejects per-kind switches (approach B, and an anti-goal), so the section now has the spec's lines instead. This is asked in the PR.
- Home's item is not counted as "could not be read" when the settings fail to load: it is simply left out.

## Tests

- `routes/settings/notifications.test.tsx`: the sentence first and its tone, the channel's state and three switches, a level change sent, a refused level shows the server's words, the quiet hours words and pick, who gets email, the mail form saves then tests, Your account's choice saved. The panel's words are now Tested and Waiting for a test.
- `routes/projects/projects.test.tsx`: an app's Notifications: its sentence, no per-kind switches, matters less, a copy made loud, a person added and removed.
- `routes/home/home.test.tsx`: the "reach nobody" item and its link.
