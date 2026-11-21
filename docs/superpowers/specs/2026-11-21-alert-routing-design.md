# Phase 8, second part: who hears about which alert: design

Issue: to be filed with the plan. References: `docs/notes/alert-routing-references.md`. Drawings this builds on: `redesign/v3/alert-channels.html`, `add-channel.html`, `service-notifications.html`.

## 1. Why

The owner runs about 16 apps and does not want to be spammed with everything; an outage must reach his phone (owner, 2026-11-21). What he fears most is losing data, so a warning that data is at risk must never be missed or buried. Others in the workspace (the team, the company) should hear too, each as much as suits them.

Today every channel that is on gets every alert (`internal/notify/outbox.go`, `enqueue`): an outage, a slow site and a certificate notice arrive the same way, at any hour. Email channels each carry their own mail server and a typed list of addresses.

## 2. Goals

- What hurts now reaches a phone at any hour: outages, and data at risk.
- Everything else is quieter: it waits through the night, or stays in the dashboard.
- People are told by their role and their own choice, not by a typed list of addresses that goes stale.
- A channel that cannot deliver is noticed at once, not discovered after an outage nobody heard about.
- The defaults are right for one person with many apps; nobody has to set anything up beyond adding a channel.

## 3. Non-goals (this part)

- New kinds of channel. Slack, Discord, WhatsApp and the signed "address of your own" (webhook) come later; the platform design lists the webhook for version 1, so it is the next channel kind, in its own piece.
- The weekly summary by email (v3 drew one). Later.
- Maintenance windows for a server. Later; quieting an alert and an app's "matters less" cover the common cases now.
- On-call rotas, escalation from one person to another, acknowledging an alert by replying to it.
- Changing which alerts exist or when they open (Phase 8's baseline rules do that).

## 4. Anti-goals

- A grid of alert kinds by channels (Coolify's 90 switches): the very chore the owner wants gone.
- A new channel that silently receives nothing, or a channel that silently stopped working.
- A warning about data that waits for the morning, or is muted along with the noise.
- Quiet hours that hold back an outage.
- Routing nobody can read: it must be possible to say in one sentence where an outage goes right now.

## 5. Approaches (the owner chose A, with people, 2026-11-21)

- **A. Three levels of loudness; each channel takes the levels it wants; people by role and their own choice.** Three decisions, made once, with defaults already right. Chosen.
- **B. A switch per kind of alert on each channel** (Coolify, Dokploy, Peon). Most flexible; 15 or more switches per channel, and a grid per person once people are added. Rejected: it is the spam-management chore itself.
- **C. Routing rules** ("severities from X through Y go to these channels", temps). Powerful, but a layer to read and keep right that pays off only for teams with on-call rotas. Rejected.

## 6. The three levels

Every alert falls into one level, worked out from its kind, its severity and its app:

| Level | What falls in it | Where it goes by default |
|---|---|---|
| **Wake me** | Every Outage alert (site down, errors, crashing, stopped, server not reporting, control server offline) and every alert about **data at risk**, whatever its severity: backup failing, backups late, backup storage full, Stackstead's own backup failing, a disk full, and a database stopped or crashing (already Outage). | Telegram and email, at any hour, quiet hours or not. |
| **Tell me today** | Every Action alert that is not about data: a failed deploy, slow, a scheduled run failed or missed, a check-in missed, a disk filling, the assistant's cap. | Telegram and email; during quiet hours it waits for the morning. |
| **Just keep it** | Advisory alerts: a certificate ending soon (Stackstead renews it itself). | The dashboard only: the bell and the Alerts page. |

- Data at risk is a fixed list of kinds in code (`backup-failing`, `backup-late`, `storage-full`, `platform-backup`, `disk-full`, and `stopped` or `crashing` of a database service). An alert's severity stays as it is on the page; only where it goes changes.
- An app marked **matters less** (section 9) has its Wake me alerts treated as Tell me today, **except data at risk**, which stays Wake me for every app.
- **Copies other than production are quiet by default** (the owner, 2026-11-21): a staging or preview environment's alerts are treated as if its app mattered less. Data at risk still wakes. Each app has one environment marked **production**: when this ships, the one named "production", or else the first one made; the owner can move the mark, and can make another environment as loud as production.
- "It is back" goes to the same channels and people that got the problem, and only to them; a problem that ended before anyone was told sends nothing.

## 7. Channels

- Each channel has three switches, one per level. A Telegram channel starts with Wake me and Tell me today on, Just keep it off. Any channel may turn Just keep it on (some like a quiet Telegram group for everything).
- Channels are of two kinds of reach. A **chat channel** (Telegram now; more later) sends to one place, and its levels decide what it gets. **Email** is one channel per workspace: it reaches people by their own choice (section 8) and any **Other addresses**, which get what its levels say. Its levels never limit a person's own choice.
- **A channel gets nothing until a test has arrived.** Adding a channel ends with Send a test; the channel is used once that message is delivered. Changing where it sends (a Telegram chat, an address) asks for a new test. A test always goes out, whatever the levels.
- **A channel that fails turns itself off.** Senders tell two kinds of failure apart. A **setup failure** says the channel is wrong (Telegram refuses the token or does not know the chat; the mail server refuses the login or the from address): 3 in a row pause the channel. A **passing failure** (no answer, a timeout, a busy server) is retried as today, but the first tries come quickly (about 5 over 10 minutes, as the add-channel drawing says) before the longer waits. Either way, when a Wake me message to a channel has not been delivered 15 minutes after it was queued, the channel counts as not delivering.
- A paused or not-delivering channel opens a Wake me alert, **Channel not delivering**, with the reason and how to fix it. It goes through every other channel (and email, unless email is the one failing). When no other way works, it is still in the bell and on Home, in the warning colour. A success, or editing the channel, resets the count. Turning a paused channel back on asks for a test.
- Existing channels: a channel that has delivered at least one message keeps working as tested; one that never delivered asks for a test. Their levels start at the defaults above, so on the first day after the update a slow site stops reaching Telegram at night; the changelog says so.

## 8. People and email

- **One mail service per workspace**, connected once (host, port, encryption, login, from address), used for alerts now and for invitations and password resets later. The installation has its own, for its own alerts. Today's email channels move onto it: the first email channel's mail server becomes the workspace's mail service, and each email channel's typed addresses stay as **Other addresses** that get alerts at that channel's levels. Nothing that was being sent stops.
- **Each person chooses how much they hear by email, for themselves, per workspace:** **Everything** (Wake me and Tell me today), **Only what wakes me**, **Only what is mine**, or **None**. The default follows their role: owners and admins start at Everything, developers and viewers at Only what is mine. Anyone may move up or down; their role only sets where they start. Someone who joins is told from their default; someone who leaves stops. The installation's own alerts go to instance admins, at their choice.
- **What is mine:** a deploy they started that fails, and every alert of an app they were added to (below), at the Everything level. Everything and Only what wakes me include what is theirs too. Only None stops it.
- **Whoever started a deploy** is the person behind it: a deploy started from the dashboard or with a person's token names that person; one started by GitHub, CI or the registry names nobody.
- **An app can add a person** (a member of the workspace); that app's alerts are then theirs. Just keep it is never emailed.
- Quiet hours apply to email as to every channel.

## 9. Per app

"An app" is a project, such as Telema with all its parts. On an app's settings (its Notifications section):

- **This app matters less:** its outages wait for the morning like Tell me today. Data at risk still wakes. Off by default. For a side project whose downtime can wait.
- **Also tell:** people added for this app (section 8).
- **Which copy is production,** and for each other environment whether it is quiet (the default) or as loud as production.

The section opens with where this app's outages go right now, in one sentence.

## 10. Quiet hours

- One window per workspace, in the workspace's time zone: off by default; when turned on, 23:00 to 07:00 is suggested.
- During it, Tell me today waits. At the end of the window, what is **still open** is sent once, together, as one message per channel or person: "Overnight: 2 problems still going on", each with its line and link. What started and ended during the night is not sent; the dashboard and Activity keep it.
- Wake me is never held.
- "It is back" for a Tell me today problem that ends during the night waits too: the morning message says it ended ("Slow since 18:10, back at 03:02"), so what was sent the day before is closed without a message at 03:00.
- The Notifications page says whether it is quiet now, and when it starts or ends.

## 11. Reminders

- Wake me: one reminder an hour after it opened if nobody has quieted it, then every 24 hours.
- Tell me today: every 24 hours, as now (`RemindAfter`).
- A reminder that falls in quiet hours for Tell me today waits for the morning message.

## 12. Where it is set, and what it says

- **Settings, Notifications** (workspace): first a line saying where an outage goes right now ("An outage reaches the Telegram group Krafty ops and email to Kingsley, at any hour"), or, in the warning colour, that it reaches nobody. Then the channels, each with its three levels and its state (Tested, Waiting for a test, Paused with the reason), quiet hours, who gets email by role, and the mail service.
- **Your account, Alerts:** your choice per workspace (Everything / Only what wakes me / None).
- **An app's settings, Notifications:** section 9.
- **Home:** when an outage would reach nobody, it says so under what needs attention.
- The look follows the v3 drawings named above, without what is a non-goal here (webhook, weekly summary).

## 13. Who may change what

- Channels, levels, quiet hours, the mail service, email by role: owners and admins.
- An app's "matters less" and "also tell": owners, admins, and developers.
- Each person's own choice: that person only.
- Every change is in Activity. The mail service's password and a Telegram token are sealed like today's channel secrets and never shown again.

## 14. Acceptance (the owner, on a real server)

1. With a Telegram channel and email, stop an app: Telegram and email arrive at once, at night too.
2. Make a site slow during quiet hours: nothing arrives; at 07:00 one message lists it if it is still slow.
3. Make a backup fail: it arrives at once, though its severity on the page is Action needed.
4. Stop a staging copy of an app at night: nothing until the morning.
5. Mark a side project "matters less", stop it at night: nothing until the morning; make its backup fail: it arrives at once.
6. Break the Telegram token: after 3 failed messages the channel is paused and the email says so.
7. Set your own choice to Only what wakes me: a failed deploy you did not start sends you nothing; one you started does.

## 15. Settled by me (the owner may overrule)

- The list of data-at-risk kinds (section 6), including a full disk.
- The default levels per channel and that Just keep it is never emailed.
- 3 failed messages in a row pause a channel (Coolify uses 3).
- Wake me reminds after an hour, then daily.
- Today's email channels become the workspace's mail service plus "Other addresses", rather than asking the owner to set it up again.
- "Matters less" never quiets data at risk.
- "An app" is a project; "matters less" is set on the whole project.
- Quiet hours are off until turned on.
- One email channel per workspace; its levels apply to Other addresses only (reviewer's question 1).
- Setup failures pause a channel after 3; a Wake me message undelivered for 15 minutes marks a channel not delivering; quicker first retries (question 2).
- Each person's choice is stored, starting from their role's default; Only what is mine is the developers' and viewers' default (question 3).
- A Tell me today "back" during the night goes into the morning message (question 5).

## 16. Left to the builder

- A time zone for the workspace (it has none today); the owner's browser's zone is the suggested one.
- The storage: columns or tables for channel levels, tested state, the mail service, people's choices, per-app settings, quiet hours, and the morning message's bookkeeping.
- How the outbox decides recipients at queue time and at send time (a person who left, a choice changed, quiet hours ending), keeping today's ordering and lease rules.
- How the morning message is put together and sent once per channel and person.
- Moving existing channels in the migration, and its way back.
- The MCP and assistant tools that read notification settings, if any change shape.
