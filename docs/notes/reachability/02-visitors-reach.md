# Reachability, piece B: tell the person when visitors cannot reach a server

Issue #455. Seen 2026-11-23 on ss1: an app showed Running, its address timed out, nothing answered on 80 or 443 from outside, and Stackstead said nothing.

## What it does

- **The check** (`internal/reach`): every 5 minutes, and 5 seconds after a helper connects (`fleet.Deps.OnHello`, so right after a server joins), the control server looks at each connected server's public address (the address its helper connects from). Port 443: a TCP connect. Port 80: a TCP connect, then `GET /.well-known/stackstead/reach`; the web proxy answers every path on port 80 (a redirect for a known address, an empty page otherwise), so any HTTP answer counts. Each port is `open`, `refused` (the server answered that nothing listens) or `blocked` (nothing came back).
- A failed look is tried again 30 seconds later; only two in a row count. Nothing is checked while the alerts gate is shut (the control server cut off), and a private or local address is skipped: Stackstead cannot see such a server from outside.
- **Reached:** a server that serves an app (a running app part with a port, not a scheduled job) must answer on both ports. A server with nothing to serve yet runs no web proxy, so a refusal is expected there; only a blocked port counts, since it will stop the first app.
- **Stored** on the server (`servers.reach`, migration 00045) and returned as `reach` with the server.
- **The alert** `unreachable`: "Visitors cannot reach ss1 on ports 80 and 443" (or one port). Level as routing does: severity outage, so **Wake me**, while apps are affected; severity action (**Tell me today**) when no app has an address yet. What to do lists the three causes in the owner's order (provider's firewall, server's firewall, web proxy), each with what to do, no terminal. The cause line:
  - **Cause: Stackstead's web proxy is not running on ss1** (known) when a port is refused on a server that serves apps, or its helper reports the proxy does not answer. Its button: **Restart it**, linking to the server's page.
  - **Likely cause: ss1's own firewall closes them** when its helper found one (piece A, #456), with the helper's sentence.
  - **Likely cause: the provider's firewall** otherwise.
  - It ends when both ports answer; the recovery says "Visitors reach ss1 again".
- **Restart it** (`server.proxy.restart`, developer and up, `POST /servers/{id}/proxy/restart`, 202): Activity says it started; the helper (`JobProxyRestart`) removes the proxy container (its certificates stay in their volume) and loads every route again; a second Activity record says how it went; a good restart checks reach again at once.

## Where it sits (redesign/v6)

- **Server head:** the drawing's checks line already has `Proxy · Answers from outside` and `Firewall · 22, 80, 443` (views/servers.js). Proxy now says *Answers from outside* or *Visitors cannot reach ports 80 and 443* (red when apps are affected). Firewall shows what the helper found: *ufw, 80 and 443 open* or *firewalld, 80 and 443 closed*. The state beside the name says **Running, but visitors cannot reach it**, in the drawing's "Running, ..." style.
- **Apps:** the app's state (its page and the Apps list) says **Running, but visitors cannot reach it**, from its server's open outage, the drawing's appState style.
- **Not in the drawing, added for the owner's OK:** on the server's Overview, under the head, one v6 problem row (the drawing's `.prob`, `components/problem.tsx`): title, what it means plus the cause sentence, **Restart it** when the proxy is the cause, and the three steps as a short numbered list under it.

## Tests

- `internal/reach/reach_test.go`: blocked server gets an outage (Wake me) with the provider's firewall as likely cause, after a recheck; the server's firewall from the helper is the likely cause; proxy not running is a known cause with Restart it; reaching again clears it; one failed look raises nothing; a server without apps minds only blocked ports, at Tell me today; private addresses are not checked; one-port title and the order of what to do; the real probe against local listeners.
- `internal/servers/proxy_test.go`: Restart it is for developers and up, scoped to the workspace, needs the helper connected, and records how it went.
- `internal/agent/reconcile_test.go`: `TestJobProxyRestartRestartsAndReloads`, `TestJobProxyRestartWithoutRoutesSaysSo`.
- Web: `routes/servers/server.test.tsx` (state word, Proxy and Firewall lines, the problem row, Restart it), `routes/apps/reach.test.ts` (Running, but visitors cannot reach it).
