# G8 item 28: Addresses (certificate and DNS)

Gap audit item 28: no certificate fix ("Let Stackstead's proxy answer it, and renew", Ask why), and no "not pointing here yet" state with the DNS record.

## What changed

- An address opened in place whose certificate ends in under 30 days now shows a warning box. It says the certificate ends in N days and that it should have renewed by itself at 30 days, so renewal is failing. Its action, "Let Stackstead's proxy answer it, and renew", is greyed and marked Coming soon, because the server has no endpoint that forces a renewal.
- New test: a certificate that should have renewed shows the warning and the greyed action.

## Not built

- "Ask why". The Addresses page has no link to the assistant for this question, so it is left out rather than drawn as a dead button.
- "Not pointing here yet" with the DNS record. The uptime check reports only up, down, failing or unknown. It does not carry DNS. The Domains part already shows each address's DNS status and its fix, under the app's own Domains tab. Showing the state here needs the uptime API to return DNS for each check, which is a server change, so it is a follow-up.

## Checks

- `tsc -b` passes.
- `vitest run src/routes/addresses` passes (9 tests, one new).
- `biome check` is clean on the addresses folder.
