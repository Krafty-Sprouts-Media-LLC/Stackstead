# 0013: One main address per app

Date: 2026-11-30. Issues: #1089, #1161.

## Context

An app answered on its temporary (Stackstead) address and on every own domain alike. Apps that build links from one address (Better Auth's `BETTER_AUTH_URL`, cookies, OAuth callbacks) misbehave on the others, and search engines see the same site under several names. The www switch only sent `www.example.com` to `example.com`, never the other way.

## Decision (the owner's)

- Each own domain has a **role**: `main`, `redirect` or `serves`. The database allows one `main` per app (`domains_one_main`, a unique index on `service_id` where `role = 'main'`; an app is one service in one environment).
- The temporary address is not stored, so it has no row: it is main when no own domain is, and otherwise follows `services.temporary_role` (`redirect` by default, or `serves`). It is never removed.
- An app's first own domain is main; later ones redirect; one with a path prefix serves and cannot be main. Making an address main makes the previous main one redirect. The main address cannot stop being main except by making another one main, or by removing it (the oldest other domain without a path, else the temporary address, becomes main).
- A redirect is a 301 to `https://<main><path and query>`. Plain HTTP to HTTPS on the same name (308) comes first when HTTPS is forced.
- The other addresses redirect only while the main domain works over HTTPS (the proxy reports a valid, unexpired certificate for it); until then they serve the app, so nobody is sent to a broken address. When that changes, the server's routes are pushed again at once.
- The www switch adds the domain's other www name as its own route that redirects: `www.example.com` to `example.com`, or `example.com` to `www.example.com`. It goes straight to the main address when the domain itself redirects.
- Redirect targets come only from the app's own addresses as stored by the control server; the helper also refuses any target that is not a plain host name. Nothing a visitor sends (Host, headers) picks the target.
- Migration 00082 keeps today's domains working: each app's first own domain without a path becomes main, the others serve, the temporary address redirects. Domains moved from Dokploy do the same.

## Consequences

- `PUBLIC_URL` is the main address (it was the first own domain). It changes with the next deploy, as before.
- Uptime checks skip domains that redirect; the main one is checked.
- An older helper does not know `redirectTo` and serves the app on those addresses, as before, until it updates.
