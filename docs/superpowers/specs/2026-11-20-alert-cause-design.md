# Phase 8, first part: the cause on every alert: design

Status: written 2026-11-20, waiting for the owner's approval. Issue #392, milestone "Phase 8: Observe complete". Drawing: `redesign/v3/alert-cause.html` (approved 2026-11-20).

## 1. Why

Asked what he wishes Stackstead had told him when a site goes wrong, the owner answered: "the cause". Today every alert says what happened, whether it matters and what to do (Phase 5), but never why. A person then opens charts, logs and Activity and lines them up by hand. Stackstead already records most of what that takes: how each copy ended, memory against its limit, every deploy and change with its time, errors per minute, disks, certificates, and which database each app uses.

## 2. Goals

- Every alert that can have a cause shows one, worded by how sure Stackstead is:
  - **Cause:** Stackstead knows (Docker's out-of-memory kill, a full disk, its server stopped reporting, a certificate that expired, a deploy step's output that names the problem).
  - **Likely cause:** a match in time or a strong sign, said as timing, never as proof ("began 4 minutes after the deploy of 8c41f0e").
  - **No clear cause:** what was seen (the last exit code and what it means, that nothing changed, that memory was fine), and **Investigate with AI** first among the buttons.
- Two or three facts with times under it: the evidence.
- The open list shows each alert's cause in a few words.
- Email and Telegram messages carry the cause as one line.
- When one thing explains many alerts (a server that stopped reporting), each of its services' alerts names it, and their messages are not sent while it is open.

## 3. Non-goals (this part)

- The AI working out causes by itself. The assistant stays a button (Investigate with AI), run by a person, on their key.
- Alert rules that learn each site's normal, the metrics and logs explorers, routing to chosen channels, restore drills: later parts of Phase 8.
- Fixing anything. The cause says what to look at, with at most one suggested step and one button that goes there (8).

## 4. Anti-goals

- A confident wrong cause. Above all, "ran out of memory" only when Docker says so; exit code 137 alone means only that the copy was killed.
- Blaming a person. Changes are named with who made them because that is what Activity already shows, but the wording is timing ("2 minutes after Adaeze changed DATABASE_URL"), not fault.
- More to read. One line in the list, one block on the alert, one line in a message; the evidence is at most three facts.

## 5. Approaches (the owner chose the third, 2026-11-20)

1. **Rules only.** Free, instant, always on, for every member and every message; knows only the patterns taught to it.
2. **The assistant only.** Reasons about anything, including unexpected log lines; costs money per alert, needs a key and a cap, takes seconds, can be wrong, and would run without a person asking.
3. **Rules, with the assistant behind them (chosen).** The rules' line on every alert; where none fits, the alert says so and Investigate with AI is the next step.

## 6. What the references taught

Studied 2026-11-20 across all 25 references (full notes in the issue): Zeabur (`crates/zeabur-gaps/src/diagnose.rs`) separates cause, why, fix and evidence and always has an honest unexplained result; Temps grades its wording by evidence ("ran out of memory" only with Docker's flag, "most likely" otherwise) and names exit signals; ServerOS reads deploy output with plain-word rules ("no space left on device", "address already in use", the pull rate limit) and splits a refused connection from a server error; Zeabur explains a node's outage once and marks its services' symptoms as consequences; Dokploy only hands logs to an AI with no evidence or certainty. None of the 25 ties a problem to a recent deploy or settings change: that is Stackstead's to add.

## 7. The cause

### 7.1 Shape

An alert gains a cause:

- `strength`: `known`, `likely`, `none`, or empty for kinds that do not take one (7.4).
- `text`: one sentence ("It ran out of memory. Docker stopped it each time at its 1 GB limit.").
- `short`: a few words for the list ("out of memory", "a settings change", "edge-01 stopped reporting").
- `facts`: up to three, each a time (optional) and a sentence.
- `causedBy`: optional, the id of another open alert that explains this one (7.5).

Text a person wrote (variable names, commit titles, service names) appears in it as data; the assistant and MCP read it as an `untrusted_` field, as they do alert text today. Variable values never appear.

### 7.2 When it is worked out

When an alert opens, and again whenever the rule raises it while open (the facts can grow: a third crash). It is kept when the alert ends, so ended alerts and the "Coming back" list keep their cause. A cause is worked out from what is stored; it never asks a helper.

### 7.3 The checks

Checks run in order for the alert's kind; the first that matches gives the cause. Times are relative to when the problem began (the first death, the first failing minute). "Recent" means within 30 minutes before it began; "nothing changed" looks back an hour.

**A service's copies crashing or stopped (`crashing`, `stopped`), and a scheduled run that failed (`run-failed`):**

1. Its server has an open `server-silent` alert: **known**, "Its server, edge-01, stopped reporting at 19:12" (7.5).
2. The newest death has Docker's out-of-memory flag: **known**, "It ran out of memory. Docker stopped it at its 1 GB limit." Facts: the deaths with times; the newest recent change, if any; its memory before that change.
3. Exit 137 without the flag and its memory was at 95% or more of its limit in the 5 minutes before: **likely**, "It was killed (exit 137) with memory at 99% of its 1 GB limit."
4. Exit 127: **known**, "The command that starts it was not found (exit 127)." Exit 126: **known**, "The command that starts it is not allowed to run (exit 126)."
5. A database it uses (database links) has an open `stopped` or `crashing` alert: **likely**, "Its database, shop-db, stopped at 18:29." (`causedBy` that alert.)
6. A recent change (7.6): **likely**, "Began 4 minutes after the deploy of 8c41f0e, \"Add image resizing\"."
7. Otherwise **none**. Facts: the last exit code and its meaning (0 "it finished", 1 "the app stopped with an error", 137 "it was killed", 139 "it crashed (segmentation fault)", 143 "it was asked to stop"); "Nothing changed in the hour before" or the newest change; memory as a share of its limit.

**A site failing or slow (`errors`, `slow`), and an uptime check down (`site-down`):**

1. Its server has an open `server-silent` alert: **known**.
2. Its service has an open `stopped` or `crashing` alert: **known**, "booking-api is not running: its copies keep crashing." (`causedBy` that alert.)
3. For `site-down`: its certificate has expired: **known**.
4. A database it uses has an open `stopped` or `crashing` alert: **likely**.
5. For `slow`: memory at 95% or more of its limit, or CPU held at its limit, through the window: **likely**, "It is at its limits: memory at 97% of 1 GB."
6. A recent change: **likely**.
7. Errors in its logs (log counts) rose with it: **none**, with the fact "Its logs have 140 error lines since 18:40" and the busiest repeated line if the helper has it (left to the builder whether this is in v1; see 11).
8. Otherwise **none**, with what was seen.

**A deploy that failed (`deploy-failed`):** plain-word rules on the failed step's stored output (the newest 200 lines), first match:

- "no space left on device": **known**, "{server}'s disk is full, so the build had no room." Fact: the disk's use now.
- "address already in use" / "EADDRINUSE": **known**, "Another program already uses port {port}."
- "toomanyrequests" / "pull rate limit": **known**, "Docker Hub refused: too many image downloads. Sign in to a registry or wait an hour."
- "manifest unknown" / "not found" on a pull: **known**, "The image {image}:{tag} was not found."
- "unauthorized" / "denied" on a pull or Git fetch: **known**, "The registry or Git refused the sign-in."
- Build output ending with exit 137 or "killed": **likely**, "The build ran out of memory."
- The health check step: "connection refused": **likely**, "The new version never listened on port {port}." An HTTP status of 500 or more: **likely**, "The new version answered {status} on {path}." Both say the old version keeps running.
- Otherwise **none**, with the step and the last output line.

**A server that stopped reporting (`server-silent`):** a helper update to it started in the 10 minutes before: **likely**, "Began 2 minutes after its helper was updated to 0.3.1." Otherwise **none**: "Stackstead cannot see inside it; its provider's console shows whether it is running."

### 7.4 Kinds that take no cause

Where what happened is already the cause, the block is left out: `disk-filling`, `disk-full`, `cert-expiring`, `backup-late`, `storage-full`, `run-missed`, `checkin-missed`, `platform-backup`, `control-offline`, `assistant-cap`. `backup-failing` keeps showing its reason as today.

### 7.5 One cause for many alerts

When an alert's cause is **known** and points to another open alert (`causedBy`: its server's, or its service's crash), the alert says so and links to it, and **its messages are not sent while that alert is open**; the one alert that explains them is sent once, as today. A **likely** cause (its database) never holds a message back: a wrong match must not silence a real outage. `causedBy` points to the nearest explaining alert (a site to its service's crash, the crash to its server), so each alert names what is next to it.

**Timing (the owner's choice, 2026-11-20: send at once).** A server's alert opens after 5 minutes of silence, while a site's uptime check fails in about 2, so a site that goes down with its server is sent at once, as today: nobody waits to hear of an outage. The server's alert, when it opens, names the services and sites on it that are down. Only alerts that open after their explaining alert is open are held back. With 4 sites on a server that is up to 5 messages; that is accepted.

Activity records "Not sent: covered by edge-01's alert" (the alert's own story, drawn in `alerts.html`, is a later part). If the explaining alert ends while this one stays open, this one is sent then, with its own cause worked out again. An alert whose opening was never sent sends no "back" message when it ends.

### 7.6 Recent changes

What is recorded against the service in Activity, as `recent_changes` reads it today: its deploys (with commit and title), its variables and the environment's shared ones (names only), its settings, its domains, and its environment (a promote). Only changes count: entries made by a person or a token, and Stackstead's own deploys and rollbacks. The alert engine's own entries (`alert.*`), check-ins, scheduled runs, backups and restarts are not changes. The newest one before the problem began, within 30 minutes, is the one named, with who made it and when. A deploy that is still running is not a cause of its own service's alerts (the rules already wait while deploying).

A helper update is written to Activity against its server ("Updated the helper to 0.3.1"), so the server rule in 7.3 can read it.

### 7.7 How a copy ended: Docker's events

Today the helper notices a death when a copy's restart count goes up and reads the exit code from the copy Docker already started again, when Docker may have reset it (the builder check, 2026-11-20). The helper instead follows Docker's event stream for its containers: each `die` event carries the exit code, and an `oom` event just before it marks the out-of-memory kill. A death is reported with `exitCode` and `oomKilled` from those events; the restart count stays as the fallback when the stream was not being followed (the helper just started), with `exitCode` sent only when Docker still has it. `oomKilled` is stored on `service_deaths`. An older helper does not send it: those deaths read as not flagged, and check 3 (exit 137 with memory at its limit) still applies. This also makes the exit codes Stackstead already shows right.

## 8. Where it shows

- **What to do and the button:** each check that finds a cause carries one suggested step, which replaces the alert's What to do, and at most one button that opens the place to do it (the service's resources, the deploy, its variables, the server's build cache, the logs at that moment, the explaining alert). Does it matter stays as the rule wrote it. Facts in the drawing that no check in 7.3 produces (a server's last readings, how much of a disk is build images, a site's usual error rate) are illustration, not part of this work.
- **The alert (Alerts, and the bell's list):** under What happened, the block from the drawing: the tag (Cause, Likely cause, No clear cause), the sentence, the facts, and for `likely` the line "A match in time, not proof." when the cause is a change. With `causedBy`, a link "Open edge-01's alert". With `none`, Investigate with AI comes first among the alert's buttons.
- **The open list:** each row's right-hand side says the short cause ("Cause: out of memory", "Likely: a settings change", "No clear cause").
- **Messages (email, Telegram, webhook):** a line after What happened: "Cause: it ran out of memory (1 GB limit)." or "Likely cause: a change to its variables 2 minutes before." Nothing for `none`. Webhooks get the cause's fields.
- **The assistant and MCP:** `list_alerts` returns the cause as `untrusted_cause` with its strength, so Investigate with AI starts from it.

## 9. Storage

`alerts` gains `cause_strength`, `cause_text`, `cause_short`, `cause_facts` (jsonb) and `caused_by` (uuid, nullable). `service_deaths` gains `oom_killed boolean not null default false`. Nothing else is stored: a cause is worked out from what is already kept (deaths 30 days, samples, Activity, deployment steps).

## 10. Acceptance (the owner, on a real server)

1. Deploy a test app that uses more memory than its limit: its Crashing alert says **Cause: it ran out of memory**, names the deploy before it, and the message carries the line.
2. Change a variable to something wrong (a bad database address) on a working app: its Errors alert says **Likely cause**, names the change and who made it, and does not show the value.
3. Stop the helper on a server with sites on it (or switch the server off): each site's Site down message arrives within about 2 minutes; about 3 minutes later the server's message names them; on the dashboard the sites' alerts say **Cause: its server stopped reporting**; an alert that opens after the server's sends nothing of its own.
4. Fill a server's disk and deploy: the failed deploy says **Cause: the disk is full**.
5. An app that exits with an error and nothing changed: **No clear cause**, with what was seen and Investigate with AI first.

## 11. Settled by me (the owner may overrule)

1. "Recent" is 30 minutes before the problem began; "nothing changed" looks back an hour.
2. "At its limit" is 95% of the memory limit in the 5 minutes before.
3. Consequences do not send their own messages while their cause is open (7.5).
4. The cause is worked out again each time the rule raises the alert; it is kept when the alert ends.

5. Calls from the builder check (2026-11-20): only known causes hold messages back, `causedBy` names the nearest alert, an unsent alert sends no "back" message, only people's changes and Stackstead's deploys count as changes, helper updates go to Activity, suppression is recorded in Activity (the alert story is later), and deaths come from Docker's events (7.7).

## 12. Left to the builder

- The exact SQL and where the checks live (`internal/alerts/cause.go` is the expected home), and how each rule passes when the problem began.
- Whether the busiest repeated log line (7.3, site rules, step 7) is in this part: only if the helper's stored counts already carry it; otherwise the fact is the count alone.
- Wording within the sentences above, kept as plain as these.
