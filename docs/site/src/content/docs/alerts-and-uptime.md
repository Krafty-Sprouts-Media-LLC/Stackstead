---
title: Alerts and uptime
description: Hear about a broken app before a visitor does, once when it starts and once when it is back; check every address every minute; and have jobs inside apps check in.
---

**What you will do:** see what Stackstead watches, read an alert, quiet one or turn a rule off, and make a check-in for a job that runs inside an app.

## Before you start

- A channel that is on, or the mail service, so alerts reach you by Telegram or email. See [Notifications](notifications.md) and [Who hears about it](#who-hears-about-it). Without one, alerts still show in the bell and on **Alerts**.
- Nothing else. Every rule below is on from the start, with its own points.

## What Stackstead watches

| Rule | It starts when | It ends when |
|---|---|---|
| **Site down** | an address fails two checks in a row, 30 seconds apart | one good check |
| **Many more requests fail than usual** | the share of an app's requests that fail with a server error (5xx) over 5 minutes is 3 times its usual for this hour and at least 2%, with at least 20 requests. **Over 5% is an outage**, whatever the usual | under 1.5 times its usual, or under 2% |
| **Much slower than usual** | half of an app's requests take 3 times its usual for this hour and at least half a second, over 10 minutes, with at least 20 requests | under 1.5 times its usual |
| **Visitors stop coming** | an app gets under a third of its usual requests for this hour over 15 minutes, when that hour usually has 60 or more | half its usual |
| **Crashing** | copies of an app stop 3 times in 15 minutes | 15 minutes without one |
| **Stopped** | an app that should run has no running copy for 3 minutes | it runs |
| **Out of memory** | a part loses at least one process to the out-of-memory killer in 5 minutes, at its own memory limit or when its server ran out, while the part keeps running | 30 minutes without one |
| **Server out of memory** | the kernel kills a process because the whole server ran out of memory, in 5 minutes. A kill at any memory limit (an app's, one of Stackstead's own jobs', or another program's) does not count | 30 minutes without one |
| **Memory keeps growing** | one copy of an app rises steadily for 6 hours (after its first hour), without levelling off and without repeating the same hours on an earlier day, the same weekday a week before or the same day a month before, and at that pace reaches its memory limit, or with none runs its server out of memory, within 48 hours. Checked every 10 minutes; it must hold on two checks an hour apart | the copy restarts, or a day without a pass once its last 3 hours stop growing |
| **Keep the copy on (the new server)** | after a move switched, the old server's quiet time ended before it confirmed the switch, so both servers may have writes; the app runs on neither. See [Move an app](move-an-app.md#if-the-quiet-time-ends-after-the-switch) | an owner keeps the copy on the new server |
| **Not reporting** | a server sends nothing for 5 minutes | it reports |
| **Every site on a server down** | every address checked on one server, at least 2, fails at the same time | one of them answers for 5 minutes |
| **A disk will be full soon** | at its pace over the last 7 days, a server's disk will be full within 14 days (wakes within 3 days). It says the pace, and the app whose data grew most this week | more than 21 days away, and under 90% |
| **Writing outside its volumes** | a part has written 5 GB or more in its container, outside its volumes. It fills the server's disk, and the next deploy throws it away. Measured once a day, and when someone opens the server's page or the app's Metrics | under 4 GB, or a deploy replaced the container |
| **Disk nearly full** | over 95% | under 90% |
| **Memory nearly full** | a server's memory stays over 90% full for 10 minutes; it names the parts using the most | at or under 85% |
| **Deploy failed** | a deploy does not finish. When a step that runs once for the whole app fails (the release step, a download, a backup before it), you get one alert for the app, not one for each part | the next one succeeds |
| **A deploy is waiting for you** | a deploy has waited over an hour for a choice (its question is in the alert); it holds the app's deploys and the control server's automatic update | it goes on, is stopped or ends |
| **Scheduled run failed or missed** | a scheduled service's run fails, or has not run 10 minutes after it was due | the next run succeeds |
| **Check-in missed or failed** | a job does not check in on time, or reports a failure | its next good call |
| **Certificate ending** | an address's certificate ends in under 14 days | it is renewed |
| **Backups** | a backup fails or is late, or a storage is nearly full | backups work again |
| **Restore test** | a restore test of a backup fails (wakes), is skipped (kept), or no test has passed in 35 days | a test passes |
| **Your own limit** | a measure you chose stays past your number for the minutes you chose | it is back under for 5 minutes |

Until an app has a usual for an hour (below), Errors and Slow use fixed numbers: over 5% failing, and over 3 seconds (ending under 1.5 seconds). Visitors stop coming waits for a usual.

A rule ends at a lower point than it starts, so a value that hovers near the line does not open and close an alert again and again.

**When a whole server is down**, you get one alert about the server instead of one per app. While a server is unreachable (ports 80 and 443 fail from outside) or every site on it is down, each app's own Site down, Errors and Slow alerts wait under the server's alert. They are sent if they are still open when the server's alert ends. A site whose failure began more than 15 minutes before the others does not count as stopping with them. The server's alert wakes you if any app on the server would; otherwise it goes at the highest level among them. An address whose Site down is turned off does not count; with all of them off, it is still sent, but never wakes you. Uptime checks run from the control server, so they see a server go down only when the control server runs on another machine.

**During a deploy**, an app's Errors, Stopped, Crashing and Out of memory wait until it ends: a deploy stops copies on purpose.

**Out of memory, once.** A copy that dies of memory is told by Crashing, which names the cause. While Crashing is open for a part, its Out of memory waits, and Server out of memory does not fire for kills that are all in such parts. Each server's helper reads the containers' own memory counters, the kernel's count and, when it can, the kernel log for each process's name, so the alert can say "shop-web hit its 1 GB memory limit and lost 23 processes to the out-of-memory killer in 5 minutes" or "edge-01 ran out of memory: the kernel killed 3 processes in 5 minutes: shop-web's node ×2 (no memory limit), redis-server ×1 outside Stackstead's apps". Out of memory links to the part's memory limit, and Server out of memory to the server's memory, where each app's limit shows. When one of Stackstead's own jobs (a backup, a database archive, a restore or a file change) runs out of memory at its cap, the job fails and its error says so: "The backup tool ran out of memory at its 512 MB cap."

**Memory keeps growing** names the copy that grows, its server, how far it rose and when it reaches its limit. A morning climb, a Monday ramp or a month-end batch that falls back afterwards repeats an earlier day and does not count; a cache that fills and then stays flat levels off and does not count. Copies with no limit share their server's free memory, so their time is the server's, at their combined pace. It waits during a deploy and while Crashing or Out of memory is open for the part.

**When the control server itself is cut off** from the internet, every site would look down from it. So Site down, Not reporting, Stopped and Crashing wait until it is back, and for two minutes more while servers reconnect. A cut of over 10 minutes is told once afterwards, to the installation's channels.

## What "usual" means

Stackstead learns what is usual for each app, **hour by hour of the week, in your workspace's time zone**: what Monday 09:00 looks like, and what Saturday 03:00 looks like. For each of the 168 hours it takes the middle value (the median) of that hour over the **last 4 weeks**, so one bad hour cannot move it. An hour is left out while the app had an alert open (its Down checks too), was being deployed, or its server had stopped reporting, so an outage is never learned as normal. An hour needs **2 weeks** of good values before it has a usual; until then the fixed numbers above apply. Usuals are worked out again every hour.

So a report page that always takes 2 seconds is not slow at 2.5, a quiet night is not "visitors stopped", and a busy Monday morning raises nothing, while the same numbers on a quiet Sunday would.

**Floors.** Slower than usual needs at least half a second, and more failing than usual needs at least 2%, so a tiny usual (2 ms, 0.01%) cannot turn noise into alerts. Visitors stop coming needs an hour that usually has 60 requests in 15 minutes.

**Nothing got quieter.** Usual levels only add alerts or keep the old line. Over 5% failing is still an outage, at once, and an alert already open about failing requests that crosses 5% is sent again straight away as an outage. Without a usual, Slow is still over 3 seconds.

**Visitors stop coming** waits while something else already explains it: the app is being deployed or ended a deploy in the last 15 minutes, it has no running copy, it is stopped or crashing, its site is down, its server is not reporting or unreachable, or every site on it is down. It also waits while the server's own samples do not cover the whole 15 minutes, since missing numbers are unknown, not zero. One cause wakes you once.

**A disk will be full soon** looks at the disk's daily use over the last 7 days, leaving out days it shrank, and needs 3 days of history with 2 that grew. The server's **Disk** figure says it too: "130 of 160 GB, full in about 21 days", or "not filling". **Disk nearly full** at 95% is unchanged.

## What an alert tells you

Each alert opens once and says **what happened**, **whether it matters** and **what to do**, with the technical line and a link (for errors and crashes, to the app's logs at the moment it started). While it lasts you are reminded: an alert that wakes you after an hour, then once a day; anything else once a day. When it ends you get one message saying how long it lasted, such as "shop-web is back after 12 minutes." A problem that ends before its message goes out sends nothing at all.

Open alerts are in the **bell** at the top of every page and on **Alerts**, worst first. **Resolved** lists what ended in the last 90 days, with how long it lasted. Overview lists open alerts first, at the top of the page.

**Each app has its own Alerts page**, in its menu. It shows what is open now, what ended in the last 90 days, and what keeps coming back. Alerts about the server it runs on are there too. Press one that ended to read why it happened, when it began, who was told, how it ended and the log from then. A message about an app opens that alert, also after it ended. Who was told is kept for 30 days, and logs for 14.

## Fix it in place

When one change cures an alert and your role may make it, the alert carries the fix: a **memory** alert (a part killed for running out of memory) offers sizes to give the part, with one suggested; a **build ran out of memory** alert offers more memory for builds on that server. It shows on **Alerts** and on Overview.

1. Choose the size, then the button (**Give … and restart**, or **Give builds … and retry**).
2. A dialog says what changes before anything does: which part, from what to what, that the part is down for a moment while it restarts, and that its data is not touched. A build's memory applies to every app that builds on that server.
3. If other changes are already waiting on that part, the dialog lists them and asks: **Deploy everything waiting**, or **Only the memory change** (the rest stays waiting). Stackstead never deploys changes you were not shown. If what is waiting changes while the dialog is open, it asks you to check the list and apply again.
4. Choose **Apply and restart** (or **Apply and retry**, or **Apply**). The same change is made as in the part's settings, as you, and Activity records it as yours.

## Why it happened

Under **What happened**, an alert says why, as far as Stackstead can tell, with up to three facts and their times:

- **Cause**: Stackstead knows. Docker stopped the app for using too much memory; its server stopped reporting; the disk is full; its certificate expired; the deploy's output names the problem.
- **Likely cause**: a strong sign, or a match in time. For example *Began 4 minutes after GitHub: Deployed "Add image resizing" (8c41f0e)*. A match in time is **not proof**, and the alert says so. Every deploy counts, however it started (the dashboard, a push, CI, a new image, a rollback). A variable or setting you changed counts only once a deploy makes it live, as that deploy; adding or removing a domain counts when you do it.
- **No clear cause**: nothing Stackstead checks explains it. The alert says what it saw instead (how the app's last copy ended, whether anything changed in the hour before, its memory), and **Investigate with AI** comes first, when the assistant is set up (see [The assistant](the-assistant.md)).

The cause is also one line in the email or Telegram message, and a few words beside each alert in the list and the bell. It stays the same while the problem lasts: it is worked out from when the problem began, not from the last few minutes. Its first button goes where you act on it: the app's memory, the deploy, its variables, the server's build cache.

**One cause, one message.** When a known cause is another open alert (an app's server stopped reporting, or the app itself is crashing), the alerts it explains are not sent on their own; they say which alert covers them. If that alert ends first and the problem stays, they are sent then. A site that goes down before its server's alert opens (about 5 minutes of silence) is still sent at once, so you hear of an outage quickly.

Some alerts take no cause, because what happened is the cause: a disk filling up, a certificate about to expire, a late backup, a missed scheduled run.

"Ran out of memory" needs a helper from version 0.4.0 on; an older helper's crashes say *it was killed* instead. When Docker restarts a copy before Stackstead sees how it ended, the crash shows as *restarted by Docker* rather than an exit code. Helpers update by themselves.

## Your own limits

An app's **Settings**, **Tell me when** can hold limits you set (**My own alerts**): "Requests above 400 a minute for 5 minutes, Tell me today". Choose **Add a limit**, or **Suggest an alert** on a spike in Metrics.

- **What to watch:** requests a minute, response time (half answer within), errors (the share of requests that fail with a server error), CPU or memory (a part's share of its limit). Requests, response time and errors are added up over the app's parts that serve a site, so the copy needs one.
- **Which copy:** the one its Metrics tab showed, production by default. An alert about another copy names it ("Telema's requests on staging went above 400 a minute").
- **How loud:** **Tell me today** or **Wake me**. Quiet hours, an app that matters less and quiet copies still apply.
- **The alert:** "Telema's requests went above 400 a minute (850 for 6 minutes)". Its cause says your limit and who set it. It ends when the value is back under for 5 minutes.
- **Who:** developers and above add, change and remove limits, each recorded in Activity. Removing a copy removes its limits.

## Who hears about it

Not every alert is worth waking someone. Each one has a **level**:

| Level | What falls in it | Where it goes |
|---|---|---|
| **Wake me** | An outage: a site down, an app stopped or crashing, visitors stopped coming, over 5% of requests failing, a server not reporting or out of memory, a disk nearly full or full within 3 days. And **data at risk**: backups failing or late, a backup storage nearly full, a database stopped. | Every channel that takes it, and email, at any hour. |
| **Tell me today** | What can wait for the morning: a failed deploy, slower than usual, more requests failing than usual (under 5%), a scheduled run failed or missed, a check-in missed, a disk full within 14 days, a part out of memory. | Every channel that takes it, and email. During quiet hours it waits for the morning. |
| **Just keep it** | What Stackstead handles itself, such as a certificate it renews. | The bell and **Alerts**. A channel may take it; email never does. |

**Data at risk always wakes**, whatever else is set. The tag beside an alert on the Alerts page (**Wake me**, **Tell me today** or **Just keep it**) is the level it was sent at, so a failing backup shows **Wake me**.

**Channels.** In **Settings, Where alerts go**, each channel has three switches, one per level. A Telegram chat starts with Wake me and Tell me today. A channel is used once its test message arrives. If it fails three times in a way trying again will not fix (a refused token or login, a chat that does not exist), it **pauses** itself and says why, and a **Not delivering** alert goes through your other channels. Put it right and send a test to turn it back on.

**Email.** A workspace has one **mail service** (any SMTP server: ZeptoMail, Resend, Postmark, SES, Mailgun). Each person chooses how much they get by email, under **Settings, Your account, Alerts by email**: **Everything**, **Only what wakes me**, **Only what is mine** (outages of apps they were added to, and deploys they started), or **None**. Owners and admins start at Everything, developers and viewers at Only what is mine. **Settings, Where alerts go** has a line, **Your own alerts by email**, that shows your choice and leads there. If your choice cannot be read, the line in Your account says so and offers **Try again**. **Other addresses**, such as a shared inbox, can be added beside the people.

**Quiet hours.** Choose a window, such as 23:00 to 07:00, in your time zone. During it, Tell me today waits; at the end, what is still going on is sent once, as one message: "Overnight: 2 problems still going on". What started and ended during the night sends nothing. Wake me always comes through.

**An app.** In an app's **Settings**, **Tell me when**:

- **It can wait for the morning**: its outages wait for the morning like Tell me today. Data at risk still wakes. For a side project whose downtime can wait.
- **Who else is told**: people for whom this app's alerts are theirs.
- **Which copy is the real one** (among the lines for experts): the copy whose outages wake people. It is a stored mark, not a name: only an owner moves it, and renaming a copy never does (see [Copies of an app](run-an-app.md#which-copy-is-production)). Every other copy (staging, a preview) is **quiet** by default and waits for the morning; you can make one **as loud as production**.

**Where an outage goes now** is said in one sentence at the top of **Where alerts go** and in each app's **Tell me when**. When an outage would reach nobody, it says so in the warning colour, and Overview lists it under what needs you.

## Quiet an alert, or turn a rule off

- **Quiet for an hour, a day, or until it ends** (developers and above): the alert stays on the page, but no more messages are sent about it.
- **Turn this rule off for** an app or server (owners and admins): that rule raises nothing more for it until an admin turns it back on. The open alert ends without a message. Every other rule keeps working.

## Uptime

**Addresses** lists every public address of every app, made for you: each domain, or the app's temporary address when it has none. Each is checked every minute from the control server, with a 10-second limit and without following redirects. Any answer below 500 counts as up, except 404 and 410, which say the page is not there.

Each address shows its state now, a bar a day for the last 90 days (grey days were not checked), its share of time up and its last answer. The ones that need you come first, and **Needs attention** shows only those. Press an address to open its incidents and its last day of checks under it. **Owners and admins** can set the **path** it asks for (such as `/health`) and **a word the page must hold**. A new address of a part starts with the path and word another address of the part has, or else with the path of the part's health check.

Addresses on a private or local network are not visited.

## Check-ins for jobs inside apps

Stackstead knows when its own scheduled services run. A job that runs **inside** an app (a worker's nightly import, WordPress cron, a queue) can tell it too:

1. On **Uptime**, under **Jobs that check in**, choose **Add a check-in** (owners and admins).
2. Name it, and say how often it runs: every so many minutes, once a day at a time in your time zone, or on a schedule: 5 cron fields in your time zone, such as `0 6 1 * *` for 06:00 on the 1st of each month. Leave the grace empty for the usual: a tenth of the rhythm, at least 5 minutes.
3. Choose **Make it**, and give the job the URL. At the end of the job: `curl -fsS <url>`. If it fails, call `<url>/fail` instead.

**What you should see:** the check-in shows **Waiting for its first call**, then **On time**. If no call comes within its rhythm and grace you get a **Check-in missed** alert; the next good call ends it. Runs missed while the control server was down make one alert, not one per run. The URL is a secret: admins can see it again on the page, and **New URL** replaces it.

## If it doesn't work

- **No messages arrive:** read the sentence at the top of **Settings, Where alerts go**. Check that a channel shows **Tested** and takes the level you expect, and that the mail service is set up. Alerts still show in the bell.
- **A channel shows Paused:** its reason is beside it (a refused token or password, a removed bot). Put it right in the side panel, then **Send test**.
- **A slow site or a failed deploy arrived in the morning, not at night:** that is quiet hours. Only Wake me comes through at night.
- **No "slower than usual" or "visitors stop coming" yet:** an hour needs 2 weeks of history first. Until then Slow and Errors use the fixed numbers, and Visitors stop coming is off.
- **A staging outage did not wake you:** copies other than production are quiet by default. Make it **as loud as production** in the app's **Settings**, **Tell me when**.
- **An address shows Not checked:** it is on a private network, or the control server was cut off at the time.
- **A check-in shows Missed though the job ran:** check the job calls the URL with `curl -fsS`, and that the server running it can reach the control server's address.
