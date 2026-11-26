# Phase 10 mail, task 5: the Stackstead way offers the workspace's mail

Issue: #671 (part of #664). Plan: Task 5. Design: section 4.

## What it does

- **Who is offered it.** An app part (kind app) is offered the workspace's mail on its app's Stackstead way tab when:
  - the workspace has a key for apps;
  - the part's switch is off;
  - the part sets its own mail variables (the `MAIL_*` and `SMTP_*` names Stackstead would fill), all on the part itself;
  - it has not been kept.
  - A part that only has a provider's API key (`ZEPTOMAIL_TOKEN`) is never offered it: its code calls the API, so mail settings would change nothing.
- **The words**: "Telema's web sets its own mail server (MAIL_HOST, MAIL_PASSWORD). The workspace's mail, ZeptoMail, can send for it instead and follow a change of provider by itself." With **Use the workspace's mail** and **Keep**.
- **Keep** (`apps.mail.keep`, developers and up) records the exception "Sends mail through its own mail server, not the workspace's mail." on that part, once; the offer goes away and the app's exceptions count it.
- **Use** (`apps.mail.use`, developers and up) asks first, naming what it removes: "At its next deploy this removes MAIL_HOST, MAIL_PASSWORD from web and fills the workspace's mail settings instead. Nothing else changes." It removes only those (staged for the next deploy; one that never went live goes at once) and turns the switch on. Other variables are kept.
- Routes: `GET …/projects/{id}/mail-offers`, `POST …/services/{id}/mail/keep`, `POST …/services/{id}/mail/use`.

## Where main differs from the plan

- **Shared mail variables.** When some of the part's mail variables are shared by the whole environment, it is not offered, and Use refuses ("Some of its mail variables are shared by the whole environment. Remove them there first."): removing them would change the other parts too, which this offer must not do.

## Who may do it, what is never recorded, how a failure leaves things

- Developers and up; viewers see the words without the buttons.
- No variable value is read or recorded; Activity names only the variables removed.
- Use is one transaction: on a failure nothing is removed and the switch stays off. What runs changes only at the next deploy.

## Tests

- `internal/apps/mail_offer_test.go`: needs a key; never for an API key; the words; Keep (roles, once, the exception); Use (staged, gone, kept, the switch); shared variables; another workspace.
- `web/src/routes/apps/apps.test.tsx`: the offer, Use's confirmation naming what it removes, Keep, no offer.
