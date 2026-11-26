# Phase 10 mail, task 8: guide, changelog and the acceptance list

Part of #664. Plan: Task 8. Acceptance: #679.

- **Guide.** A new page, Mail (`docs/site/src/content/docs/mail.md`), under Keep it running, after Notifications. It covers:
  - the two logins and why;
  - Send a test and its port words;
  - the per-app switch, what it fills for Laravel and Node, and WordPress;
  - the own-variables rule (any one, none filled);
  - the Stackstead way offer;
  - the records check (only looked up, who sets them, return-path and selector);
  - invitations by email;
  - Forgot your password?, which needs the installation's mail service and never uses a workspace's.
- **Other guide pages.** People and roles and Troubleshooting were changed with tasks 6 and 7.
- **CHANGELOG [Unreleased], Added:** mail for your apps, Settings, Mail, invitations by email, Forgot your password?. There is nothing under "Before you update", because nothing changes for anyone until a key or a mail service is added.
- **Acceptance list:** #679, for the owner on a real server.
