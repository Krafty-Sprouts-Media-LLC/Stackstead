# G9: the last smaller gaps, checked against main

Audit items 8 to 10 and the extra Settings lines, read against main on 2026-11-26.

## Already matching the drawing

- Item 8, Find anything. The dialog now shows Go to and Do before anything is typed, and Apps, Parts and Servers once typed. "Ask the assistant" appears when few things match. The audit's "Waiting for you" and "Recent" groups are gone from the code.
- Item 9, the New menu. It is the flat list of three items the drawing shows: App, Server, Database for an app. Items a person may not use stay greyed, with who can.

## Owner questions, default kept

- Item 10, Home's first run. The drawing draws no first run. The default is to keep "Getting started" as it is, because removing a working list needs the owner's call. The PR asks.
- Extra Settings lines (Cloudflare, Registry logins, the Assistant's model and limit, tokens, AI clients). The default is to keep them, because the 2026-11-23 rulings still need confirming. Nothing is removed.

## Small wording difference left

- The database choice in the New menu says "PostgreSQL or Redis". The drawing also lists Valkey. Adding Valkey needs a server engine that is not there yet, so it is not changed here.

## Checks

- Read-only: no code changed in this report.
