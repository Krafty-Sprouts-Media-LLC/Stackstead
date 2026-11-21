# Routing alerts to channels: what the references do

Studied 2026-11-21 in the references' source under `.references/`, for Phase 8's routing piece. Stackstead today sends every alert to every channel that is on (`internal/notify/outbox.go`, `enqueue`). Version 3 drew a design for it: `redesign/v3/alert-channels.html`, `add-channel.html`, `service-notifications.html`.

## Compared

| Project | Channel kinds | How alerts are routed | Against noise | A new channel gets | Tests and failures |
|---|---|---|---|---|---|
| Openship | email, signed webhook, in-app, Slack, Discord, Teams, Telegram | About 25 categories in 11 groups, one "Notify me" per category for all of a person's channels; organisation defaults by channel kind; jobs, workflows and mail rules can override | Two agreeing observations; a message when it opens, escalates and recovers; one alert per server, not per app | Per category: failures on, successes off ("Off by default — most teams find it noisy.") | Gets nothing until a real test arrives; a changed destination needs a new test; delivery history; 5 tries |
| Coolify | email, Discord, Slack, Telegram, Pushover, webhook | 15 switches on each channel (90 in all); some events always sent | While a job or backup keeps failing, at most one message a day | Failures on, successes off; the channel itself off | Test; after 3 configuration failures in a row the channel turns off, and admins and the other channels are told |
| Dokploy | 12 kinds | 8 switches on each channel | None | Nothing | Test before saving; failures only logged |
| Zeabur | Slack, Discord, Telegram, email, webhook, ntfy | Event boxes on each channel; cluster channels and each project's own | Grouping (30 s, 5 min, 12 h); a resolved message for lasting states | Every failure, and crash loops | A real test through the alert rules; Active, Rejected or Waiting with how to fix it; one line saying whether alerts reach anyone |
| temps | email, Slack, webhook, Cloudflare | Severity ranges to destinations ("Routes apply to all projects."); a lowest severity per person | Repeats counted, not resent; the gap grows (15 min to 24 h for critical); a weekly digest | Everything | Route test per destination; "This rule won't notify anyone yet" |
| devpush | email | Four kinds per person; mute a team or a project for yourself | Once per incident; servers wait 5 minutes; disk at 90%, back below 85%; dropped if over before sending | All on, by role; a failed deploy also to whoever started it | Outbox with retries, rechecking who may receive |
| hivepaas | email, Slack, Discord, Telegram, Lark | Named bundles; each kind of event picks one for success and one for failure, or the default; set per project and app | The same result not resent within a set gap | The scope's default bundle | Tests on the credentials |
| Peon | email, Discord, Slack, Telegram, Pushover, webhook | 4 switches on each channel; one channel per kind | None | Nothing | Test |
| ServerOS | email to owners and admins, one webhook | Per person: Everything, Only problems, None; the workspace's list of kinds; a switch per monitor | Snooze a monitor; maintenance windows; a weekly summary; one-click unsubscribe | Everything | Webhook test |
| Windmill | Slack, Teams, email, a script | A workspace default; each schedule or flow can set its own or mute it; after N failures | Acknowledge; mute in the UI | – | Test every channel |
| Stormkit, CapRover, Convox | webhooks; NetData's own | One trigger per webhook; or everything to every channel | None | Everything | – |

No notifications at all: ZaneOps, seelf, open-source-sa, shokku, Reguant, Kamal, Dokku, piku, Capistrano, Deis, Flynn, Peas, RootPanel (only ticket emails).

## Worth taking

1. **A few kinds of problem in plain sentences, not a switch per event per channel** (Openship, ServerOS): "A deploy fails", "A machine stops reporting — And when it's back."
2. **A problem and its end go together**: nobody can choose the bad news only (Openship); the "back" message goes only where the problem went (devpush).
3. **No alerts to a channel until a test has arrived, and again after its address changes** (Openship), with one line saying whether alerts reach anyone (Zeabur).
4. **A failing channel turns itself off and the others say so** (Coolify): after 3 failures of its settings in a row, counted only for those, reset by a success or an edit.
5. **Once per problem, not once per check, with reminders that slow down** (Openship, devpush, Coolify, temps). Stackstead already does most of this.
6. **Quiet that belongs to the thing**: a snooze, a maintenance window (ServerOS), and a weekly summary (ServerOS, temps).
7. **Defaults with an override that falls back to them** (Openship, hivepaas): "Organization defaults apply when a member has not made an explicit choice".

## The common mistakes

- A grid of events by channels: Coolify's 90 switches, Dokploy's 8 and Peon's 4 per channel.
- A new channel that receives nothing (Dokploy, Peon), or everything from debug up (temps).
- Success and failure under one switch (Dokploy's backups).
- Failures only logged: no state on the channel, no history, nothing turns off (Dokploy, Peon, ServerOS, hivepaas).
- One channel per kind (Peon; ServerOS's one webhook).
