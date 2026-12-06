# Turning off your own two-step sign-in (#36): design

Status: **approved by the owner (2026-12-05, "approved both").** Built in #1380.

## What exists today

- `POST /me/2fa/begin` and `/me/2fa/confirm` turn two-step sign-in on (`internal/auth/totp.go`).
  `Begin` refuses while it is on (issue 46), so nobody can quietly swap an authenticator.
- The only way to turn it off is an instance admin's `user.reset_2fa`. It forgets the secret,
  ends every session of that person and every personal and AI-client token (`EndAccessForUserIn`),
  and writes an Activity line.
- There is **no rule requiring two-step sign-in**. The control server's drawing has
  "Address & signing in: Two-step sign-in: Everyone / Owners / Nobody", and the
  account drawing says "Required for owners". Neither is built, and nothing enforces them.

## What a person does

On **Settings, Your account, Two-step sign-in**, the panel that shows "On" gets a
**Turn off** button. The button opens a dialog:

> **Turn off two-step sign-in?**
> Signing in will need only your password. Your other sessions are signed out, and your personal and AI keys stop working.
> Password `[ ]` · Code from your app `[ ]` · **Turn off** / Cancel

No new line is drawn: the button sits in the existing panel, as the V7 rules (#1039) place an
action on a built line. Nothing else is drawn.

## The server: `POST /api/v1/me/2fa/disable`

The request is `{ "password": "…", "code": "123456" }`, sent from a full session (MFA passed).

The server checks, in order:

1. **The limits first.** The request takes one attempt from its **own** key, `2fa-off|<user>`
   (five tries in fifteen minutes, like sign-in). It does not use sign-in's keys: someone holding
   a stolen session could otherwise spend `2fa|<user>` with wrong answers and lock the real owner
   out of the sign-in code step. When the key is used up the request is refused with
   `errRateLimited`, so it cannot be used to guess the password or the code. A success resets it.
2. **The password, then the code.** Both are required. The issue says either one is enough, but
   the brief asks for both, and a stolen open session knows neither.
   - The password is checked first, with `VerifyPassword`. If it is wrong, the request stops
     there and **the code is never checked**, so a valid code is not used up by a wrong password.
   - The code is checked only after the password passes, with `TOTP.check`, which accepts each
     step once. A code seen over someone's shoulder cannot be used again.
3. **What the rule requires.** There is no rule yet, so today nothing refuses here.
   When the rule is built, turning off is refused for the people it covers, with:
   "Two-step sign-in is required for owners on this installation. An instance admin can
   change that in Control server settings, Address & signing in." (Question 1.)
   - The rule is read **inside the action's transaction** with `for share`, so an admin
     cannot change it between the check and the change.
4. **One transaction** (`internal/actions`, new action `user.disable_2fa`, `RiskNeverAI`)
   does the following:
   - clears `totp_secret_sealed`, `totp_enabled` and `totp_last_step`, using
     `update … where id = $1 and totp_enabled`, so two presses cannot both run;
   - ends **every other session** of the person, and their personal and AI-client tokens.
     This is the same reach as an admin reset: turning it off weakens the account, so anything
     that may have been signed in elsewhere has to sign in again.
     - The session making the request stays, so the person is not thrown out mid-step. This
       needs a new helper, `EndAccessForUserExceptIn(ctx, q, userID, keepTokenHash)`.
       `EndAccessForUserIn` (`sessions.go:106`) deletes every session, so it can't be used as is.
       The new helper deletes `sessions where user_id = $1 and token_hash <> $2`, then ends
       password links and tokens exactly as `EndAccessForUserIn` does. Both share that second
       half.
     - Deploy tokens stay, as with a reset, because each one deploys a single app and ending
       them would stop CI;
   - writes Activity: "Turned off their own two-step sign-in. Their other sessions were
     signed out and N keys ended." The target is the person;
   - tells the owners (next section).

## Telling an owner

`notify.Enqueue` can't be used as it is. It posts to **every chat channel** that takes the level
(`outbox.go:100-104`), so a shared Slack channel would hear it. It also emails only the people
who hear that level (`people.go:155`), so an owner who muted it would not.

The action therefore uses a new, **owner-only route**: `notify.ToOwners(ctx, tx, ws, msg)`.
It works the way invitations do (`invite.go:41-56`), not through channels:

- **Which mail.** It picks mail the way `SendInvite` does: the workspace's own mail first, then
  the installation's own mail. With neither set up, it queues nothing and Activity notes "no
  mail set up", as invitations do. Stackstead's own mail is used **only for this notice**, which
  is the case its rules allow: a notice about the installation's own accounts, sent to the
  account's owners. Apps never get that mail.
- **The queue.** `notification_outbox.channel_id` is `not null` (`00019_backups.sql:127`), and
  `enqueueEmail` sends nothing without an email channel (`outbox.go:144-148`). So the migration
  (1.8.0 numbering, 00120 or later) does two things:
  - it makes `channel_id` **nullable**;
  - it adds `mail_scope` (the workspace, or null for the installation's own mail).
    `recipient` already exists (since 00041) and is used as it is.

  Each row without a channel is one email to one owner, through the chosen mail. Today
  `Deliver` would never send it, so the delivery code changes in three places:
  - **Claim and load.** `Deliver` claims and loads rows with an inner join on
    `notification_channels` (`outbox.go:219`, `:245`). A second claim/load query takes rows
    where `channel_id is null`, with no join, and sends each to `recipient` through
    `mail_scope`'s mail.
  - **No `stillHears`.** `stillHears` (`outbox.go:287`) drops a row when the person's choice
    does not take its level. It is skipped for level `security`.
  - **Failure bookkeeping on the row.** Failures are recorded today on the channel, by
    `it.ch.ID` (`outbox.go:388`). For a channel-less row, tries, the last error and the next
    try time are kept on the outbox row itself.

  When a security notice gives up after `maxTries`, it is not pruned silently: it writes an
  Activity line ("Could not tell <owner> that two-step sign-in was turned off") and raises an
  alert for the workspace, so someone sees the notice never arrived.
- **Who.** One row for each **owner** of the workspace (the person too, if they are an owner),
  to their own sign-in email. It runs in the same transaction, once for each workspace the
  person belongs to. A person in **no workspace** (an instance admin, for example) still gets a
  notice: then it goes to every **instance admin** other than them, through the installation's
  own mail.
- **No chat channels.** It adds no chat-channel rows.
- **The level.** It uses a new level, `security`:
  - the outbox's level check (`00039_alert_routing_apps.sql:26-27`) is widened to allow it;
  - no person's level setting or mute applies to it;
  - it goes out at once, past quiet hours and the morning digest. This needs **no change** to
    `d.hold`: it already sends at once every level but Today (`outbox.go:124`).

  Nobody can turn it off: it is only for changes to the security of someone's account.

The message:
> **Two-step sign-in turned off**
> <email> turned off their own two-step sign-in at <time>. Their other sessions were signed out.
> If this was not them: an instance admin can reset their password and two-step sign-in in
> Control server, People; a workspace owner can remove them from this workspace in
> Settings, People.

It does not raise an alert, because nothing needs fixing.

**What it assumes and whether that is true**
- It assumes the workspace has a working mail route: its own, or Stackstead's own. That is true
  wherever invitations work.

**What happens on failure**
- When mail fails, the outbox retries as it does for every message.
- The Activity line is written in the same transaction as the change, so a record exists even
  when no mail arrives.
- Turning off never waits on mail.

## What is not changed

- `Begin` and `Confirm` stay as they are. Turning it on again later is the normal setup.
- The admin reset stays. It is **the only path for someone who has lost their phone**: this
  flow needs a current code, so it cannot help them. A sole instance admin who loses their
  phone is locked out; that is filed as #1367 and is not part of this design.
- Recovery codes do not exist today, and this does not add them.

## Tests (when built)

- **Refusals:** a wrong password, a wrong code, a reused code, and a session that has not
  passed MFA are each refused, and nothing changes.
- **Order:** a wrong password with a valid code leaves that code usable afterwards.
- **Success:** the secret is gone; other sessions, personal tokens and MCP tokens are ended;
  the caller's session and deploy tokens stay; there is one Activity line; one outbox
  message goes to each workspace's owners.
- **Races:** two requests at once lead to one change and one Activity line.
- **Limits:** wrong answers use `2fa-off|<user>` only; after the limit this action is refused,
  and sign-in's password and code steps still work.
- **Delivery:** a channel-less row is claimed, sent and retried with its failures kept on the
  row; a person who muted everything still gets it; after `maxTries` there is an Activity line
  and an alert. A person in no workspace leads to a notice to the other instance admins.
- **Owners:** only owners' email gets the message, a shared chat channel gets nothing, and an
  owner who muted everything still gets it, during quiet hours too, and not in a digest.
- **Mail:** the message goes through the workspace's mail when it has its own, otherwise the
  installation's. It is retried after a failure. With no mail set up, nothing is queued and
  Activity says so.
- **Web:** the panel shows Turn off only while two-step sign-in is on; the dialog needs both
  fields; an error keeps the dialog open; success shows "Off".

## Questions for review

Answered by the owner on 2026-12-04, "All as recommended":
1. There is no rule requiring two-step sign-in here; it gets its own issue. The check in step 3
   waits for it.
2. Both the password and a current code are required.
3. The session making the request is kept, and every other one is signed out.
