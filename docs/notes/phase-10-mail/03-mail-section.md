# Phase 10 mail, task 3: Settings, Mail

Issue: #668 (part of #664). Plan: Task 3. Drawing: `redesign/compare-phase10-mail-v2.html`, piece 1, right-hand side.

## What it does

A Mail section in the workspace's Settings, after Where alerts go, on the settings engine. For owners and admins, in the drawing's order:

- **Provider**: the provider as people say it ("ZeptoMail", from the host; else the host), its state (Tested), and Change, which opens the existing mail service form.
- **Sends from**: the From domain (the full address in the ⓘ).
- **What Stackstead sends**: "Alerts, invitations, password resets"; without a mail service, "Invitations and resets are links you pass on". The ⓘ says resets go only through the installation's own mail service (design section 5).
- **For apps**: the key apps send with (login and From, never the password), or "No key yet", with Add a key / Change in a side panel; the ⓘ says "A separate key, so an app's settings can never send Stackstead's own mail." The panel can remove it.
- **Its records, checked**: "SPF ✓ · DKIM ✓ · DMARC not found (optional; set by whoever runs this domain's email) · Checked 2 h ago"; DKIM without a selector reads "not checked: name its selector". **Where to look** opens a side panel for the return-path domain and the DKIM selector, which says Stackstead only looks the records up. No button adds or changes a record.
- **Apps that send through it**: "None yet" until task 4 fills the list; an app deployed before the last change shows "(Not yet redeployed)".
- **Its limits**: "All of it shares ZeptoMail's limits for this account."
- **Send a test**: Send to you; the toast names the port that answered, or that the server's provider may block outgoing mail.

Developers and viewers see one line: "Owners and admins set up the workspace's mail."

Where alerts go keeps its Mail service line, with a **Mail** link to this section.

Backend: routes `PUT …/notifications/mail/apps` and `PUT …/notifications/mail/records` (and the installation's records route); the notifications answer gains `provider` and `appsUsing` (empty until task 4).

## Where main differs from the plan or drawing

- "Checked 2 hours ago" reads "Checked 2 h ago", the dashboard's usual way of saying it (`ago`).
- The drawing's Provider line says "Tested 2 days ago"; the email channel keeps no time of its last test, so it says "Tested".

## Tests

- `web/src/routes/settings/mail.test.tsx`: the lines in order, no button adding a record, no mail service, DKIM not checked, the apps key panel, where to look, the test's port words, a developer.
- `internal/api/notify_handlers_test.go` `TestMailSectionAPI`: the routes, roles, provider name, and no password in the answer.
