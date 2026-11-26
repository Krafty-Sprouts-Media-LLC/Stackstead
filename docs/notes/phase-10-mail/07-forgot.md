# Phase 10 mail, task 7: Forgot your password?

Issue: #676 (part of #664). Plan: Task 7. Review Focus 2 and 3.

## What it does

- **Migration 00064** adds `password_resets.kind` (`admin` by default, `self` for these).
- **`tenancy.NewSelfLink`** makes a 30-minute link (`SelfLinkTTL`) for the account with that email, any case. It cancels (deletes) that person's earlier unused self links. An instance admin's 1-hour link is left alone. With no account it stores nothing.
- **`POST /api/v1/auth/forgot`** (public). The answer is always "If that address has an account, a link is on its way." It applies to:
  - an unknown address;
  - something that is not an address;
  - a request past the limit;
  - an installation with no mail service.
- **Who gets an email and an Activity entry.** Only a real account, under the limit, on an installation with a mail service. It gets:
  - a link;
  - the Activity entry "Asked for a password link by email" (`auth.password_link_self`, by that person);
  - an email.
- **The answer comes first** (local review on #677): after the limits, the request is answered at once, before the address is looked up. The lookup, the stored link, Activity and the email all happen afterwards in the background (a minute at most), so neither the time taken nor a database error tells an address with an account from one without (`TestForgotPasswordAnswersBeforeLookup` locks the tables and still gets the answer at once).
- **Limits.** 5 an hour per address and 5 an hour per IP (`ForgotLimit`, its own `auth.Limiter`). Both count every request, so the 6th in a minute gets the same answer and nothing is sent.
- **The email itself.** It goes only through the installation's mail service (`notify.SendPasswordLink`, `GetMail(ctx, q, nil)`), never a workspace's.
  - Subject: "Set a new password for Stackstead".
  - Body: "Someone asked for a link…", then "Open the link to set a new password. It works once, for 30 minutes. If you did not ask for it, ignore this email.", then the link.
- **Setting the password** is the existing `POST /api/v1/auth/reset`. It works once, signs out every earlier session, and leaves two-step sign-in on, so signing in afterwards still asks for the code.
- **Sign in.**
  - `GET /api/v1/setup/status` gains `forgot`.
  - With an installation mail service, Sign in shows a **Forgot your password?** link to `/forgot`, with the typed email carried over.
  - Without one: "Forgot your password? Ask an instance admin to set a new password."
- **`/forgot`** asks for the email, then shows the answer and "It works once, for 30 minutes. If nothing arrives, check the address, or ask an instance admin to set a new password."
- **The reset page** no longer says "for one hour". A used or expired link says: "30 minutes when you asked for one by email, one hour from an instance admin".
- **Guide.** People and roles and Troubleshooting mention Forgot your password.

## Who may do it, what is never recorded, how a failure leaves things

- **Who:** anyone, signed out. It never says whether an address has an account, and only the account's own mailbox gets the link.
- **Never recorded:**
  - the link or its token, in Activity or logs;
  - anything at all for an unknown address.
  - A failed send is logged as "forgot your password: the email could not be sent: <reason>", without the link or the address.
- **A failure leaves:**
  - the old password working;
  - the link unused, until it expires after 30 minutes.
  - A new request replaces the link.

## Where main differs from the plan

- `NewSelfLink` also returns the person (`token, u, ok, err`), for Activity and the address the email goes to (the stored one, not the typed one).
- The limit is 5 an hour, not 5 a minute. Review Focus 2 asks for the 6th request in a minute to be refused, and an hour also stops one address being sent more than 5 emails an hour. See question 1.

## Tests

- `internal/api/forgot_test.go`:
  - **`TestForgotPassword`:**
    - only a workspace mail service: not offered, no link, no Activity (Review Focus 3);
    - unknown address and non-address: no mail, no link, no Activity;
    - a real account gets one email through the installation's mail;
    - the link lasts 30 minutes;
    - a new request cancels the earlier self link but not the admin's;
    - the link works once;
    - an expired link is refused;
    - no token in Activity.
  - **`TestForgotPasswordKeepsTwoStep`:** old sessions are signed out and two-step is still asked.
  - **`TestForgotPasswordRateLimited`:** the 6th request by address, and by IP for another real account, sends nothing.
- `web/src/routes/auth/auth.test.tsx`:
  - the copy without a mail service;
  - the link with one, the email carried over, the one answer;
  - the expired-link words.
