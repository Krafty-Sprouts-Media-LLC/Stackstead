# Security

Stackstead runs with root access on the servers it manages and holds keys for their backups, so security reports are taken seriously and handled first.

## Reporting a vulnerability

**Do not open a public issue, discussion or pull request about it.**

Report it privately to Krafty Sprouts Media LLC:
- If you have access to this repository, open a draft security advisory: **Security** tab, then **Advisories**, then **New draft security advisory**. Only the maintainers can see it.
- Otherwise, contact the maintainers directly through your usual private channel.

Please include:
- what an attacker can do, and what they need first (for example a signed-in viewer, a helper on another server, or nothing);
- the steps to reproduce, and the version or commit;
- any logs or requests that show it, with secrets removed.

You get an acknowledgement within 3 working days, and an assessment with a planned fix date within 10. Please give us a reasonable time to fix it before telling anyone else.

## Supported versions

Only the latest release, and the latest commit on `main`, receive security fixes.

## Scope

In scope: the control server (`cmd/brain`), the helper (`cmd/agent`), the dashboard (`web/`), the installers (`internal/install/`), and the hosted Stackstead service once it exists.

Out of scope: the design demos in `docs/prototype/` (sample data only), and problems that need root on the managed server or the control server.
