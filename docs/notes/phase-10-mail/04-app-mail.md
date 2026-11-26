# Phase 10 mail, task 4: send email through the workspace's mail, per app

Issue: #669 (part of #664). Plan: Task 4. Design: sections 3 and 5. Drawing: piece 2.

## What it does

- **The switch.** Migration 00063 adds `services.use_workspace_mail` and `workspace_mail_at` (when it was turned on), and `notification_mail.apps_changed_at` (when the server, the encryption or the key for apps last changed). `service.mail.set` (developers and up) turns it on or off. Turning it on needs a key for apps. Activity: "Turned on the workspace's mail for Telema. It takes effect at its next deploy."
- **What is filled** (`AppMailAutomatic`, added to the deploy-time composer after the linked databases and addresses):
  - Laravel: `MAIL_MAILER=smtp`, `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD` (secret), `MAIL_ENCRYPTION` (`tls` for STARTTLS, `ssl` for TLS) and `MAIL_SCHEME` (`smtp` or `smtps`), `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME` (the From's name, else the app's).
  - Node: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS` (secret), `SMTP_FROM`.
  - Not known: both sets.
  - The login and password are the workspace's **key for apps**. Stackstead's own password is never in them.
- **Its own variables win, all of them.** If the part, or its environment for every part (a shared one limited to other parts does not count), sets any of these names, now or staged, none is filled (Review Focus 1). The switch's line says "Telema sets its own mail settings; the workspace's are not used." and each own name reads "Your MAIL_HOST replaces the workspace's".
- **The switch's line**: "ZeptoMail, from noreply@kraftysprouts.com. Takes effect at its next deploy."; without a key for apps, "Add a key for apps in Settings, Mail" (the switch is off and greyed). A WordPress part adds "WordPress sends through these settings only with an SMTP plugin, such as WP Mail SMTP."
- **Settings, Mail** lists the parts with the switch on ("Telema", or "Telema's web" when the app has several parts), with "Not yet redeployed" until a deploy succeeds after the switch was turned on and after the mail service last changed. Nothing redeploys by itself.
- Routes: `GET` and `PUT /workspaces/{ws}/services/{id}/mail`.

## Where main differs from the plan

- **How the framework is known** (design section 9, the builder's choice): Stackstead keeps no record of what Railpack or a Dockerfile found, so the part's image name decides: `wordpress`; `laravel` or `php`; `node`, `next` or `bun`. Anything else fills both sets, as the design allows when unsure. Reading the repository at each deploy would make deploys depend on GitHub answering.

## Who may do it, what is never recorded, how a failure leaves things

- Developers and up turn the switch on or off; viewers cannot. Owners and admins manage the key for apps (task 1).
- The password is filled as a secret variable: shown as "set", masked in logs, never in Activity.
- A failure to read the key fails the deploy's variables as a database link would, and leaves what runs as it was. Removing the key fills nothing at the next deploy.

## Tests

- `internal/notify/appmail_test.go`: off; Laravel's names and values, only the password secret, never Stackstead's password, Activity; Node; unknown (both); own `MAIL_HOST` fills none; shared variables (limited elsewhere, and for all); no key; the line words with WordPress; roles; the list and "Not yet redeployed".
- `web/src/routes/apps/part/settings/variables-mail.test.tsx`: the line and the switch, an own variable, no key.
