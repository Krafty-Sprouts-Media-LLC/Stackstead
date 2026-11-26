# Phase 10, the last piece: mail for apps, and Stackstead's own mail

Status: approved by the owner 2026-11-26 (drawing v2 and the four builder-check additions).
Drawing: `redesign/compare-phase10-mail-v2.html` (owner's verdict 2026-11-26: "design approved"; v1 replaced: the records are not Stackstead's work, and Stackstead's own mail must cover more than alerts).
References: "The mail service" in `redesign/README.md` (every reference: none lets apps use the platform's mail; only temps manages records, with SES).
Parent spec, section 5.13: transactional email for apps through one connection per workspace, "use workspace mail" filling `MAIL_*`/`SMTP_*` with framework-aware names, sending-domain status; platform email (alerts, invites, password resets) through the same connection. Sending only.

## 1. Why

Each app today needs its own mail settings typed in (Telema keeps a `ZEPTOMAIL_TOKEN`). Stackstead already has one mail service per workspace for its alerts. Letting apps use it means mail is set up once, and a change of provider follows to every app. Stackstead's own invitations are links to pass on by hand and there is no way back in after a forgotten password; with a mail service, both arrive by email.

## 2. Goals, non-goals, anti-goals

Goals:
- A Mail section in workspace Settings: the provider, what Stackstead sends, the sending domain's records as a check, which apps use it, a test.
- Per app: **Send email through the workspace's mail**, filling the mail variables under the names the app's framework reads, following provider changes.
- Stackstead's own mail: invitations emailed, and **Forgot your password?** by email, when a mail service is set; links as today when it is not.
- The Stackstead way offers the switch to an app that keeps its own mail key.

Non-goals: hosting mailboxes, receiving mail, adding or changing any DNS record, managing bounces and complaints, provider APIs beyond SMTP (ZeptoMail, Resend, Postmark, SES, Mailgun and Brevo all offer SMTP), newsletters.

Anti-goals:
- Stackstead changing a domain's records (SPF, DKIM, DMARC, return path): they belong to the domain and its provider, and DMARC affects all mail on the domain.
- Silently replacing an app's own mail settings.
- A password reset that lets someone learn which emails have accounts, or that skips two-step sign-in.

## 3. Outside systems (what this assumes, is it true, is it ours)

- **The provider's SMTP**: assumed reachable on 587 (STARTTLS) or 465 (TLS). **Not always true:** Hetzner Cloud blocks outgoing 25 and 465 by default; DigitalOcean blocks 25, 465 and 587 on new accounts. The test tries 587, then 465, and says which worked and, when both fail, that the server's provider may block outgoing mail and how to ask them to open it.
- **The sending domain's records**: assumed to be set already by whoever set up the provider (providers refuse to send until verified). Stackstead **only looks them up** and shows the result. **Not found is not always missing:** SPF is often checked on the provider's return-path subdomain, not the From domain, and DKIM selectors are often unique per domain. So: SPF is looked up on the return-path domain the person names (or the From domain), DKIM only with the selector the person names, and a record Stackstead cannot look up shows "Not checked: name its selector" rather than "not found". Not ours to add; a missing one is said, with whom to ask.
- **Framework names**: Laravel reads `MAIL_MAILER`, `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD`, `MAIL_ENCRYPTION`, `MAIL_FROM_ADDRESS`; WordPress needs a plugin to use SMTP (the switch says so); Node has no standard, so `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM`. Detection reads the app's own files (as Add an app already does); when unsure, both sets are filled.
- **Sharing one provider account**: all apps send under one account's limits and reputation; the Mail section says so ("All of it shares ZeptoMail's limits for this account").

## 4. What a person sees

As drawn on the right of `compare-phase10-mail-v2.html`.
- **Settings, Mail**: Provider (Change opens the existing mail form), Sends from (domain), What Stackstead sends ("Alerts, invitations, password resets"; without a mail service: "invitations and resets are links you pass on"), Its records, checked ("SPF ✓ · DKIM ✓ · DMARC not found (optional; set by whoever runs this domain's email) · Checked 2 hours ago"), Apps that send through it, Send a test. "Where alerts go" keeps its Mail service line, now pointing here.
- **An app's Variables, Set by Stackstead**: the switch "Send email through the workspace's mail" with "ZeptoMail, from noreply@<domain>. Takes effect at its next deploy."; on, the filled variables (password masked); a variable the app sets itself wins, and its line says "Your MAIL_HOST replaces the workspace's".
- **The Stackstead way tab**: only for an app that sets its own **SMTP** mail variables (`MAIL_*`, `SMTP_*`): "Telema sets its own mail server …" with Keep / Use the workspace's mail, which lists the variables it would remove and removes only those, at its next deploy. An app that uses a provider's API key (like `ZEPTOMAIL_TOKEN`) is not offered the switch: its code calls the API, so mail settings would change nothing.
- **Invitations**: emailed when a mail service is set ("Sent to bea@example.com"), with the link still copyable.
- **Sign in**: "Forgot your password?" sends a link when a mail service is set; when none is set: "Ask an owner of your workspace to send you a new invitation."

## 5. How it works

- **Two kinds of sending, two credentials** (after the builder check): Stackstead's own mail (alerts, invitations) uses the workspace's mail service as built; **apps use a separate login of the same provider**, entered once in the Mail section ("For apps: a separate key, so an app's settings can never send Stackstead's own mail"). The per-app switch needs it. ZeptoMail and the other providers allow several keys.
- **Password resets go through the installation's mail service only**, never a workspace's: a workspace owner controls that workspace's mail server, and must never see another person's reset link. Without an installation mail service, "Forgot your password?" is not offered: "Ask an instance admin to set a new password." (The admin's existing reset link stays.)
- **Per app**: a switch on the app (developers and up; an action in Activity). `Automatic` variables (as `DATABASE_URL` is filled) add the mail variables at deploy, with the **apps' key**, never Stackstead's own. **If the app sets any mail variable itself, Stackstead fills none of them** (the whole set, so the apps' password is never paired with the app's own host), and the line says "Telema sets its own mail settings; the workspace's are not used." Laravel gets both old and new names (`MAIL_ENCRYPTION` and `MAIL_SCHEME`, plus `MAIL_FROM_NAME`); the password is filled from the sealed mail password, never shown in the app's variables page in plain form. A change of provider takes effect at each app's next deploy, and the Mail section lists apps not yet redeployed.
- **Records check**: an hourly DNS lookup from the control server (TXT records only; no change), kept with its time.
- **Forgot your password?**: its own kind of reset link (separate from the admin's 1-hour link), single use, 30 minutes; a new request cancels earlier unused ones; sent only if the address has an account; the page answers the same either way ("If that address has an account, a link is on its way."); rate limited per address and per IP (the existing limiter); setting a new password signs out other sessions; two-step sign-in is still asked after it. Recorded in Activity.
- **Invitations by email**: the existing invite token, sent through the mail service; the dialog still shows the link.

## 6. Constraints

- Sending only; no DNS change; every action in Activity; no new pages (the Mail section is a settings section on the engine; the reset is one page beside Sign in, as Sign in is).
- Tests: framework detection; a user's own variable winning and saying so; the reset flow's same answer for unknown addresses, expiry, single use, rate limit, sessions ended, two-step still asked; the records check parsing SPF/DMARC/DKIM.

## 7. Decided by the owner

- 2026-11-26: v2 of the drawing ("design approved"): records only checked; Stackstead's own mail covers alerts, invitations and password resets.
- Parent spec: ZeptoMail is the owner's provider; sending only.

## 8. Settled after the builder check (2026-11-26)

An Opus reviewer asked seven questions; all were settled as the local session's calls, written above: resets only through the installation's mail (a workspace's mail server must never see another person's reset link); a separate key for apps; an app's own mail variables replace the whole set; the offer only for apps on SMTP settings, removing only the listed variables; the port test (587, then 465) and the hosts that block them; records that cannot be looked up said as "not checked"; Laravel's old and new names; a separate 30-minute reset link that cancels earlier ones.

## 9. Left to the builder

- How the framework is detected (reuse Add an app's detection).
- Which DKIM selectors are tried when the person names none.
- Where the switch is stored.
