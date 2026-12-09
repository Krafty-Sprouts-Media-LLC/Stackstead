# The GitHub App follows the control server (#1657)

Status: written 2026-12-09, builder-checked, waiting for the owner's approval. A 1.12 feature.

## Why

The owner is moving a 15-year business onto Stackstead. If a control server is lost, moved or rebuilt, its apps must keep deploying from GitHub on push without making a new GitHub App and installing it on every repository again.

What is true today (internal/github):

- Each control server makes its own GitHub App from a manifest (`ManifestFor`), named after its address ("Stackstead 15-204-87-3.sslip.io"). Its ID, private key, webhook secret and client secret are sealed in `github_apps` (one row; `SaveApp` refuses a second). `github_apps.base_url` is GitHub's own address (github.com or an Enterprise host), not Stackstead's.
- One app sends its webhooks to exactly one address. Two control servers running at once can't share one app; each makes its own, and that is right.
- A rebuild from the recovery kit restores the database and the master key, so the app comes back with it.
- **Nothing ever tells GitHub when the control server's address changes.** After `control.set_address`, or a rebuild onto a new address, GitHub keeps sending pushes to the old address: deploys on push stop, silently. The install flow's return address (callback URL) also still names the old address.
- If the database is lost (no kit), there is no way to give a fresh control server the app the repositories already have: Connect only ever makes a new app.

## Goals

1. **The app follows the address.** When this control server changes its own address, GitHub is told by itself. After a rebuild or restore onto another address, the person is told where GitHub sends pushes and sends them here with one click.
2. **Use an app you already have.** A fresh control server (database lost, no kit) can take over the existing app, so the repositories it is installed on keep working without installing again.
3. **Say what GitHub won't let Stackstead change** (the callback URL, the webhook's Active switch), exactly.

## Non-goals

- Two control servers sharing one app at the same time.
- Moving installations from one app to another (GitHub ties installations to their app).

## Anti-goals

- **Never let a copy take the webhooks.** A rebuild rehearsal (`rehearse`, #1307) or a test restore runs a copy of the control server, with the same app key, at another address. It must never point the app at itself by itself, or it would silently take the live server's pushes.
- Never store or show the private key or secrets in plain text; they are sealed as today.
- Never let a workspace link an installation on another account.

## Approaches considered

- **Piece 1.** (a) Update GitHub at every start when the address differs: rejected by the anti-goal (a rehearsal or test restore would take the live server's webhooks). (b) **Update by itself only when this running server changes its own address; after a start on a different address, ask the person with one button** — chosen. (c) Only on address change: a rebuild onto a new address would stay silent.
- **Piece 2.** (a) **The owner pastes the app's ID, a new private key and a new client secret made on GitHub's app page; Stackstead checks them and takes the app over** — chosen. (b) A manifest flow: GitHub's manifests only create new apps. (c) A new app and moving the installations: not possible on GitHub.

## Design

"The address" below is `control.Address.PublicURL()` (scheme, host and port, as the dashboard is reached), and the hook URL is that plus `/hooks/github`. URLs are compared after trimming one trailing slash; scheme and host are compared case-insensitively.

### Piece 1: the app follows the address

- `App.HookURL(ctx) (string, error)`: `GET /app/hook/config` with the app's JWT, its `url`.
- `App.PointHook(ctx, url string) error`: `PATCH /app/hook/config` with `url` and `content_type: json` (the secret stays).
- **Own address change:** after `control.set_address` commits, its `OnMoved` path (which must not block) starts a goroutine that calls `PointHook` with the new hook URL when `HookURL` differs. Activity: "GitHub now sends pushes for the app <slug> to <new> (it sent them to <old>)."
- **At start:** once the app loads, Stackstead reads `HookURL` and stores it in `github_apps.hook_url` (and `hook_checked_at`). It changes nothing on GitHub.
- **Settings, GitHub** shows, when the stored hook URL is not this server's: "GitHub sends this app's pushes to <hook_url>, not to this control server. If this control server replaces that one, choose **Send pushes here**." The button (instance admins, re-authentication) calls `PointHook`, stores the new URL and writes Activity. Before the first read there is no warning ("Checking where GitHub sends pushes…").
- **Failures:** a transient failure (network, 5xx) is logged and the read or PATCH is tried again at the next start and hourly; a permanent one (401, 403, 404: the key refused or the app deleted on GitHub) stops the retries and is shown on Settings, GitHub with what to do ("The app <slug> refused Stackstead's key, or was deleted on GitHub. Replace it, or use an app you already have.").
- **Callback URL:** GitHub has no API for it. Settings, GitHub shows "Before installing this app on more repositories, set its Callback URL on GitHub to <address>/api/v1/github/installed", with a link to the app's settings page, until the person chooses **Done**; `github_apps.callback_said` records the address it was told for, so the note returns after the next address change.
- **Webhook Active:** the PATCH cannot switch a webhook on. When GitHub reports the hook's url empty, or the person says pushes still don't arrive, the page says "On the app's page on GitHub, under Webhook, tick Active."
- Migration: `github_apps` gains `hook_url text`, `hook_checked_at timestamptz`, `callback_said text`, `taken_over_at timestamptz`.

### Piece 2: use an app you already have

- Settings, GitHub, when no app is connected: beside **Connect GitHub**, **Use an app you already have**. Instance admins, re-authentication (password, and code when two-step is on).
- The person enters the app's ID, a private key and a client secret they generate on the app's GitHub page (GitHub never shows existing ones again), and its client ID. The steps are shown, with a link to the app's settings page and "make sure Webhook is Active".
- Checks, in order, before anything changes on GitHub:
  1. the key signs a JWT that `GET /app` accepts, for that app ID and client ID;
  2. the client secret is right: `POST /applications/{client_id}/token` with basic auth (client ID and secret) and a made-up token answers 404 for a good secret and 401 for a bad one;
  3. the app has the permissions and events Stackstead needs (`Permissions`, `Events` in internal/github): missing ones are named, and the person adds them on GitHub first (refused until then).
- Then, as one step that can be tried again whole: a fresh webhook secret is made; `PATCH /app/hook/config` sets it with this server's hook URL; the app is saved sealed (as `SaveApp`), with `taken_over_at` set. The PATCH runs in the action's before-step, outside the transaction. If saving then fails, the person sees "GitHub now sends pushes here but the app could not be saved: try again", and trying again repeats the whole step (a new secret, PATCH, save), so the two never stay apart.
- Activity: "Took over the GitHub app <slug> (owner <login>): its pushes now come to this control server. If another control server still used it, its pushes have stopped."
- **Its installations:** `GET /app/installations`, every page. Each is shown with its account and repositories. An installation whose account is not the app's owner is shown as "installed on another account: not linked" and can't be linked. One on the owner can be linked to a workspace by **that workspace's owner** with **Link to this workspace** (`github.link_taken_over`, a new action): taking over the app with its private key already proves control of the owner's installations, so the #160 per-person check is not needed for these. Linking refuses an installation another workspace already has, as today. Installations made later go through the normal install flow (with its #160 check), which needs the callback URL set (piece 1).
- If the database already has an app: refused, as today ("Replace it from Settings first").

### Outside assumptions (owner rule)

- GitHub lets an app change its own webhook URL and secret with its JWT (`GET`/`PATCH /app/hook/config`): documented. If refused, the page gives the manual step.
- GitHub has no API for the callback URL or the webhook's Active switch: true today; the notes cover both.
- `POST /applications/{client_id}/token` tells a good client secret from a bad one by 404 against 401: documented behaviour of the token check; if GitHub changes it, the check falls back to "not checked" with a note, and the first install would show a bad secret.
- A rebuild from the kit restores `github_apps` with the master key: true (the control server's own backup holds both).

## Tests the builder must include

- Own address change: same URL → no PATCH; different → PATCH and Activity; GitHub down → retried; 401/403/404 → stopped and shown.
- At start: reads and stores the hook URL and never PATCHes; Settings shows the warning when it differs; **Send pushes here** PATCHes (instance admin, re-authentication) and clears it; a rehearsal or test restore changes nothing on GitHub.
- Use an app you already have: a wrong key, another app's key, a wrong client secret, missing permissions or events, and a second app are refused in plain words; a good one sets a fresh secret and the hook URL, is saved sealed, and nothing secret reaches Activity or logs; a save failure after the PATCH is said and trying again works.
- Linking a taken-over app's installation: the workspace owner only; another account's installation refused; one another workspace has refused.

## Left to the builder

- Where the notes sit on Settings, GitHub, following the V7 drawing's settings rows.
- The home of the hourly retry.
- Exact wording beyond the lines above.
