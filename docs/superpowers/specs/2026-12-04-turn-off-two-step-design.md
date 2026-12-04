# Turning off your own two-step sign-in (#36): design

Status: design for review. Nothing is built until it is reviewed.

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

1. **Both a password and a current code are required.** The issue says either one is
   enough. The brief asks for both, and both is safer: a stolen open session knows
   neither. The password is checked with `VerifyPassword`. The code is checked with
   `TOTP.check`, which accepts each step once, so a code seen over a shoulder cannot be used again.
2. **The same limits as signing in.** Wrong answers count against the person's sign-in rate
   limit (`errRateLimited`), so this cannot be used to guess a password.
3. **What the rule requires.** There is no rule yet, so today nothing refuses here.
   When the rule is built, turning off is refused for the people it covers, with:
   "Two-step sign-in is required for owners on this installation. An instance admin can
   change that in Control server settings, Address & signing in." The check sits in the same
   action, so the rule only adds one condition. (Question 1.)
4. **One transaction** (`internal/actions`, new action `user.disable_2fa`, `RiskNeverAI`)
   does the following:
   - clears `totp_secret_sealed`, `totp_enabled` and `totp_last_step`, using
     `update … where id = $1 and totp_enabled`, so two presses cannot both run;
   - ends **every other session** of the person and their personal and AI-client tokens.
     This is the same reach as an admin reset: a person turning it off may be doing so
     because the phone is gone. The session making the request stays, so they are not
     thrown out mid-step. Deploy tokens stay, as with a reset, because they each deploy
     one app and ending them would stop CI;
   - writes Activity: "Turned off their own two-step sign-in. Their other sessions were
     signed out and N keys ended." The target is the person;
   - tells the owners (next section).

## Telling an owner

After the transaction commits, the action enqueues one message for each workspace the person
belongs to. It goes to that workspace's **owners** (the person too, if they are an owner) through
the existing outbox (`internal/notify/outbox.go`).

- The message: "Two-step sign-in turned off: <email> turned off their own two-step sign-in at
  <time>. If this was not them, reset their password in Settings, People."
- It goes through the channels owners already get security mail on. It does not raise an
  alert, because nothing needs fixing.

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
- The admin reset stays. This is the path for someone who still has their phone.
- Recovery codes do not exist today, and this does not add them.

## Tests (when built)

- **Refusals:** a wrong password, a wrong code, a reused code, and a session that has not
  passed MFA are each refused, and nothing changes.
- **Success:** the secret is gone; other sessions, personal tokens and MCP tokens are ended;
  the caller's session and deploy tokens stay; there is one Activity line; one outbox
  message goes to each workspace's owners.
- **Races:** two requests at once lead to one change and one Activity line.
- **Limits:** wrong answers count toward the sign-in rate limit.
- **Web:** the panel shows Turn off only while two-step sign-in is on; the dialog needs both
  fields; an error keeps the dialog open; success shows "Off".

## Questions for review

1. The rule that requires two-step sign-in (Everyone / Owners / Nobody) is drawn but not built.
   Should #36 also build it (a control-server setting, enforced at sign-in and here), or wait
   for its own issue? Default: wait. This design leaves room for one check.
2. Both password and code, or either one (as the issue says)? Default: both, as the brief asks.
3. Should the person's own other sessions be signed out, or every session including the one
   making the request? Default: keep the current one.
