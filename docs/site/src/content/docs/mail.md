---
title: Mail
description: One mail service per workspace sends Stackstead's alerts and invitations, and, with a separate key, your apps' email.
---

**What you will do:** set up the workspace's mail once, give your apps their own key, let an app send through it, and check the domain's records.

## Two kinds of sending, two logins

A workspace has one **mail service**: your provider's SMTP details (ZeptoMail, Resend, Postmark, Amazon SES, Mailgun or any SMTP server). It sends two kinds of mail, each with its own login:

- **Stackstead's own mail**: alerts and invitations, with the login you entered for the mail service. It is never given to an app.
- **Your apps' mail**, with a **key for apps**: a second login from the same provider (ZeptoMail and the others let you make several). An app's settings can never send Stackstead's own mail, and you can take the apps' key back without touching alerts.

Both passwords are stored sealed and never shown again.

## Before you start

- You are an **owner or admin** of the workspace.
- The mail service is set up: **Settings**, **Where alerts go**, **Mail service** (see [Notifications](/notifications/)).
- A second key from your provider for apps, if apps should send through it.

## Steps

1. Open **Settings**, then **Mail**.
2. Next to **For apps**, choose **Add a key**, and enter the key's login, its password, and the address apps send from (left empty: the mail service's address).
3. Choose **Send a test**. It also says which port the control server reached: "Port 587 (STARTTLS) answers.", or "Port 465 (TLS) answers; the mail service is set to 587.", or "The server's provider may block outgoing mail on ports 587 and 465. Ask them to open it."
4. For each app that should send through it: open the app's **Variables** and, under **Send email through the workspace's mail**, turn on the switch of each part that sends email. Redeploy the app.

## What you should see

- **Settings, Mail** lists the provider, the address it sends from, the key for apps, the domain's records, and the apps that send through it. An app shows **Not yet redeployed** until a deploy after the switch, or after the mail service last changed.
- The app's switch says, for example, "ZeptoMail, from noreply@example.com. Takes effect at its next deploy."
- After the deploy the app has its mail settings filled in, with the password as a secret:
  - Laravel: `MAIL_MAILER`, `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD`, `MAIL_ENCRYPTION`, `MAIL_SCHEME`, `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME`.
  - Node: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM`, and the names many Node apps read instead: `SMTP_PASSWORD` (the password again), `EMAIL_FROM` and `MAIL_FROM` (the sender again).
  - Anything else: both sets.
  - WordPress sends through them only with an SMTP plugin, such as WP Mail SMTP.

### An app that sets its own mail settings

If a part, or its environment, sets **any** of those names itself, Stackstead fills **none** of them, not even the password beside your own server. The same goes for the other names apps read for a server or login of their own, which Stackstead never fills: `SMTP_SERVER`, `SMTP_HOSTNAME`, `SMTP_USERNAME`, `SMTP_LOGIN`, `SMTP_URL`, `EMAIL_HOST`, `EMAIL_HOST_USER`, `EMAIL_HOST_PASSWORD`, `EMAIL_SERVER` (and its `_HOST`, `_USER`, `_PASSWORD`), `MAIL_SERVER`, `MAIL_USER`, `MAIL_PASS`, `MAILER_DSN` and `MAIL_URL`. `EMAIL_FROM` and `MAIL_FROM` are the exception: they only name the sender, so an app that sets one keeps its own, the rest is still filled, and the switch says it sends from its own address (the provider must accept it). The switch says "Telema sets its own mail settings; the workspace's are not used." A Laravel part sends from `MAIL_FROM_ADDRESS`, which is filled, so its own `EMAIL_FROM` changes nothing.

A value **Add an app** copied from the repository's `.env.example` is not the app's own: it never stops the fill. A mail server or login copied that way (`MAIL_SERVER`, `EMAIL_HOST_USER`) is left empty while the workspace's mail is filled, so the password never goes to the example's server.

If a part with the switch on starts setting one of these names itself, its next deploy fills none of the workspace's mail. That is never silent: the deploy dialog and the deploy log say which variable blocks it, and the part gets a **Mail stopped** alert. It ends at the next deploy that fills the workspace's mail again, and it closes at once (without saying the mail is back) when the switch is turned off or **Keep** is pressed.

The app's **Stackstead way** page (opened from its setup line under Architecture on Overview) offers the workspace's mail to a part that has its own mail server, and to a part with the switch on whose own mail variable stops the fill. **Use the workspace's mail** removes only those variables (with its own `EMAIL_FROM` and `MAIL_FROM`) and turns the switch on; the next deploy fills the workspace's mail. **Keep** records it as an exception, turns the switch off, and the offer goes away. A mail server or login shared by the whole environment is not removed (Use names it, to remove there first); a shared `EMAIL_FROM` or `MAIL_FROM` stays, and the offer says the part sends from it (its own one, if it has one too, is still removed). A part that sends through a provider's API key (such as `ZEPTOMAIL_TOKEN`) is not offered it.

### The domain's records

**Its records, checked** shows SPF, DKIM and DMARC for the address mail is sent from, checked every hour and when you save. Stackstead only looks the records up; it never adds or changes one. Whoever runs the domain's DNS sets them, from your provider's instructions.

- **SPF** is looked up on the return-path domain when you name one under **Where to look**, else on the From domain.
- **DKIM** is checked only at the selector you name (for example `zmail`). Without one it reads "not checked: name its selector", never "not found".
- **DMARC** is optional, and set by whoever runs the domain's email.

## Invitations and password resets by email

- **Invitations** are emailed through the workspace's mail service, or the installation's when the workspace has none. The dialog says **Sent to** the address and still shows the link to copy. If the email could not be sent, it says why; pass the link on yourself. Each invitation goes to one address. Through the installation's mail service, a workspace can email at most 20 invitations an hour; past that, the invitation is still made and you pass on the link. See [People and roles](/people-and-roles/).
- **Forgot your password?** is on Sign in only when the installation has its own mail service (**Settings**, **This installation**). It emails a link that works once, for 30 minutes, and gives the same answer whether or not the address has an account. A workspace's mail service is never used for it. Two-step sign-in is still asked afterwards. Without it, Sign in says to ask an instance admin, whose password link still works for one hour.

## When something goes wrong

- **"Add a key for apps in Settings, Mail"** on an app's switch: there is no key for apps yet.
- **The app does not get the settings**: check for its own `MAIL_*` or `SMTP_*` variables, which win, and that it was redeployed after the switch.
- **"The server's provider may block outgoing mail"**: many hosting providers block ports 587 and 465 until asked. Ask them to open it.
- **A record reads "not checked"**: the lookup failed or no DKIM selector is named. It is looked up again within the hour.
- **An invitation says "Could not send the email"**: the reason follows. Pass on the link, and check the mail service with **Send a test**.
