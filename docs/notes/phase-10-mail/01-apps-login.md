# Phase 10 mail, task 1: the apps' login and the port test

Issue: #665 (part of #664). Plan: Task 1. Design: sections 3 and 5.

## What it does

- **A login for apps.** Migration 00061 adds `apps_username`, `apps_secret_sealed` and `apps_from` to `notification_mail`. The action `notify.mail.apps_key.set` (owners and admins of a workspace; the installation has no apps) saves the provider's second key: a login, a password and the address apps send from (left empty: the one it had, else the mail service's). The password is needed the first time, then kept when left empty. `remove: true` takes the login away. Activity: "Saved the mail key for apps (from noreply@example.com). Apps use it from their next deploy." with no password.
- **Sealed apart.** The apps' password is sealed under `notification-mail-apps:<id>`; the mail service's is under `notification-mail:<id>`. One cannot be opened as the other. Saving the mail service again leaves the apps' login alone.
- **`GetAppsLogin`** gives the mail service's host, port and encryption with the apps' own login and password, or false when there is none. Task 4 fills the app's variables from it. Stackstead's own password is never in it.
- **The dashboard** gets `mail.apps` (configured, login, from) in the notifications answer; never a password.
- **The port test.** `ProbePorts` tries 587 (STARTTLS), then 465 (TLS), 8 seconds each, from the control server. The mail test (Send a test) runs it first and returns its words as `ports`: "Port 587 (STARTTLS) answers.", "Port 465 (TLS) answers; the mail service is set to 587.", or "The server's provider may block outgoing mail on ports 587 and 465. Ask them to open it." The web shows them in task 3.

## Who may do it, what is never recorded, how a failure leaves things

- Owners and admins set or remove the apps' key; developers and viewers cannot.
- Neither password is ever returned, logged or written to Activity.
- A failed save changes nothing (one transaction). A failed port test only adds its words to the mail test; the send still runs on the configured port, so a provider on another port (2525) is not refused by it.

## Where main differs from the plan

- The plan says the test "uses ProbePorts first". It does, but it does not stop the send when both ports are closed: the configured port may be another one. The words are shown beside the result instead.

## Tests

`internal/notify/mail_apps_test.go`: the login sealed under its own label, kept across a mail service save, kept password, no password in JSON or Activity, removal; owners and admins only; `ProbePorts` with a fake dialer (both open, 587 blocked and 465 open, both blocked; Review Focus 5); the mail test says which port answered, and that the provider may block it.

`TestSMTPWorkspaceChannelRefusesInternalAddresses` fails in this container only because it has no IPv6 (`[::1]`); it is unchanged.
