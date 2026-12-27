---
title: Deploy from CI
description: Deploy a new image tag from GitHub Actions or any CI with a deploy token, or let Stackstead watch your registry and deploy new images by itself.
---

**What you will do:** make a deploy token for one service or deploy group, store it as a secret in your CI, and add one step that asks Stackstead to deploy the tag your CI just pushed. The step waits for the deploy to finish, so a deploy that fails also fails the CI run. If you would rather not touch CI, Stackstead can watch your registry instead.

## Before you start

- The service has been added in Stackstead (see [Run an app](run-an-app.md)). It may or may not have been deployed yet; a first deploy from CI takes all of its own staged settings and variables. It does not make the environment's shared variable changes live for the other parts: it reads the shared variables as they run now (one nothing has live yet is read as staged and goes live), and a shared change you staged stays staged until you deploy it.
- You are a **developer, admin or owner**. Viewers cannot make deploy tokens.
- Your CI builds the image and pushes it to a registry the server can pull from (with a registry login saved in **Settings, General**, under **Registry logins**, for a private image).
- There is no official GitHub Action yet. The steps below use `curl` or the `stackstead` command.

## Steps

### Make a deploy token

1. In the dashboard, open **Settings, Your account**, then **Manage** beside **Your tokens**, and choose **New token**.
2. Choose **Deploy** (*For GitHub Actions or another CI. It can only start deploys of one thing.*).
3. Give it a **Name** after where it is used, for example `GitHub Actions deploy`.
4. Choose after how long it **expires**: 30 days, 90 days, a year, **Never**, or **Other** for a number of days up to 3650.
5. Under **What it may deploy**, find your app: type part of its name or a part's, or press the app to see its parts and deploy groups. Choose one part, or a deploy group to deploy its parts together. The token can start deploys of this and nothing else: no logs, settings or other apps. Then **Create token**.
6. Copy the token (it starts with `ss_d_`). It is shown once: *Copy it now: it is not shown again.*

If the service is in a deploy group, make the token for the **group**. The group's services deploy together, with its release step, so they never run different versions. A ready-made part in the group, such as ClickHouse or MinIO, keeps its own tag: only images kept where the group's image repository is, or under the owner of the app's Git repository, take the tag your CI sends. A token made for one service of a group is refused, because it would deploy more than it was made for.

### Store it in GitHub

In your repository on GitHub, open **Settings, Secrets and variables, Actions** and add a repository secret named `STACKSTEAD_DEPLOY_TOKEN` with the token as its value.

### Add the deploy step

After the step that pushes the image, add:

```yaml
- name: Deploy to Stackstead
  env:
    STACKSTEAD_URL: https://panel.example.com
    STACKSTEAD_TOKEN: ${{ secrets.STACKSTEAD_DEPLOY_TOKEN }}
    TAG: ${{ github.ref_name }}
  run: |
    curl --fail-with-body --silent --show-error --max-time 1900 \
      -X POST "$STACKSTEAD_URL/api/v1/deploy" \
      -H "Authorization: Bearer $STACKSTEAD_TOKEN" \
      -H "Content-Type: application/json" \
      -H "X-Stackstead-CI-Run: ${{ github.server_url }}/${{ github.repository }}/actions/runs/${{ github.run_id }}" \
      -d "{\"tag\": \"$TAG\"}"
```

- `STACKSTEAD_URL` is your dashboard's address.
- `tag` is the image tag your CI pushed, for example `v2.3.1`. The image name is the one the service already has.
- `Content-Type: application/json` is required; without it the call is refused.
- `X-Stackstead-CI-Run` is optional. Set to the run's address, it is added to the reason in the deploy requests, so you can find the run that asked for a deploy.

## What you should see

The call waits for the deploy, up to 30 minutes. When it succeeds, it answers `200`:

```json
{"deploymentId": "...", "status": "succeeded", "tag": "v2.3.1", "url": "https://panel.example.com/w/.../services/...?tab=deployments"}
```

`url` opens the service's **Deployments** section. In the dashboard, the deployment shows **From** `CI`, and Activity says *Deploy of booking-api to v2.3.1 requested from CI*.

When the deploy fails, the call answers `422`, so `curl --fail-with-body` fails the CI step:

```json
{"error": {"code": "deploy_failed", "message": "booking-api did not answer on port 8080 within 5 min. It listens on 8000: set the port to 8000.", "detail": "Failed at health. The current version keeps running."}, "deploymentId": "...", "status": "failed", "url": "..."}
```

When another deploy of the same service is still under way (from the dashboard, a rollback or an earlier CI run), the call is refused at once with `409`, code `deploy_running`, and nothing is started. `deploymentId` and `url` are the deploy that is running, so a tool can follow that one (`GET /api/v1/deploy/<deploymentId>`) instead of guessing from the words. A deploy token gets them only when it can read that deploy (one made for its own service or deploy group); for another, such as one part's deploy started by hand under a group's token, the answer has no `deploymentId` or `url`:

```json
{"error": {"code": "deploy_running", "message": "A deploy of booking-api is already running. Wait for it to finish, then try again. If it is stuck, cancel it from Deployments first.", "deploymentId": "..."}, "deploymentId": "...", "status": "refused", "url": "..."}
```

A request that is wrong in itself (a body that is not JSON, or a personal token that doesn't say what to deploy) is still refused with `422`, code `invalid`. Run the step again once the running deploy has finished. A deploy watched from the registry, or one from a push, waits its turn instead.

If the deploy is still running after 30 minutes, the call answers `202` with `"status": "running"` and the message *The deploy is still running after 30 minutes. Follow it at the address given.*

### Without waiting

Add `?wait=false` to the address (`$STACKSTEAD_URL/api/v1/deploy?wait=false`) to start the deploy and return at once. The answer is `202` with `"status": "queued"` and the `url`. To learn how it went, read it later with the same deploy token: `GET $STACKSTEAD_URL/api/v1/deploy/<deploymentId>` answers its `status` (queued, running, succeeded, failed), each part with its `tag`, and for a failed deploy an `error` with why and at which step. A token reads only its own target's deploys.

Each part in that answer also says how it is **now**, as its server last told Stackstead:

```json
{"name": "web", "tag": "v2.3.1", "health": "unhealthy", "reason": "curl: (7) Failed to connect to localhost port 3000", "lastSeenAt": "..."}
```

- `health` is `healthy`, `starting` (a copy is still being checked), `unhealthy`, `stopped` (no copy runs, or the part is paused), or `unknown` while its server hasn't reported since the control server started. A part without a health check of its own counts as `healthy` while it runs, since it passed Stackstead's check when it was deployed.
- `reason`, only when `unhealthy`: the first line of the failing health check's output, at most 200 characters, with the part's variable values (secret or not) and its databases' passwords hidden; or a sentence such as *It keeps restarting (last exit code 1).* Never log lines or variable values.
- `lastSeenAt` is when the server last reported (every 30 seconds while connected, and after each change it applies), so an old time means the helper is offline.
- Read it again later to check again: it is always the current state, whichever deployment id you read it through.

### List the recent deploys

A tool that lost the id it started, or wants to see a deploy someone started by hand, lists its target's newest deploys with the same deploy token:

```text
GET https://panel.example.com/api/v1/deploy?limit=20
Authorization: Bearer ss_d_...
```

```json
{"deployments": [{"deploymentId": "...", "status": "succeeded", "tag": "v2.3.1", "startedAt": "...", "finishedAt": "...", "startedBy": "thisToken"}]}
```

- Newest first. `limit` is 1 to 50 (more is read as 50); without it, 20.
- `startedBy` says only what kind of starter it had, never who: `thisToken`, `anotherToken` (any other API token; CI deploys from before Stackstead 1.7.0 count here too), `person` (the dashboard, a rollback or a promote) or `automatic` (a push, the registry, or a restore).
- Only the token's own service or deploy group: `?target=` may name it, and any other id answers `404`, the same as an id that doesn't exist.

### An app that updates itself

An app with an **Update** button of its own, such as Teme, needs no token from you. Open the app's **Settings**, **New versions**, and turn on **This app may update itself**. For an app Stackstead does not know, choose there the part that does the updating, as its maker says. Then deploy once, so the part gets its token.

- The token can deploy this app and nothing else, so one site's **Update** never touches another. Only the part you chose gets it.
- The part reads it from a variable: `STACKSTEAD_DEPLOY_TOKEN`, or the name your app uses. Teme's is filled in for you. To change it, open the lines for experts: **Where it reads its key**. A variable of that name that you set yourself is used instead, so remove one you made before.
- It belongs to nobody, so it keeps working when people leave. It ends as soon as you choose **No**. To replace it, choose **No**, then the part again, and deploy.
- A copy of the app gets one of its own. A preview of a pull request gets none.
- It does not deploy a part Stackstead or GitHub builds from your code: those deploy on push.

**For the app's maker:** call `POST $STACKSTEAD_PANEL_URL/api/v1/deploy?wait=false` with the token and the tag, then read how it went. In a Compose file, `self-update` in the part's `x-stackstead` block switches it on when the app is added ([Compose](compose.md)).

**A site that already updates with a token you pasted:** choose the part as above and deploy. The new token is used before one saved in Teme's admin. Then revoke the old one under **Your tokens**.

### What a deploy token can read, and what it cannot

A deploy token has two reads, both with the same `Authorization: Bearer ss_d_...` header, and both only for the service or deploy group it was made for:

```sh
# the newest deploys of its target (newest first, 20 unless ?limit=1..50)
curl -sS -H "Authorization: Bearer $STACKSTEAD_TOKEN" "$STACKSTEAD_URL/api/v1/deploy?limit=5"

# one deploy: its status, each part's tag and how the part is now
curl -sS -H "Authorization: Bearer $STACKSTEAD_TOKEN" "$STACKSTEAD_URL/api/v1/deploy/$DEPLOYMENT_ID"
```

The second answers:

```json
{"deploymentId": "...", "status": "failed", "tag": "v2.3.1",
 "parts": [{"name": "web", "tag": "v2.3.1", "health": "unhealthy", "reason": "curl: (7) Failed to connect to localhost port 3000", "lastSeenAt": "2026-12-04T09:41:12Z"}],
 "startedAt": "...", "finishedAt": "...",
 "error": {"message": "web did not answer on port 3000 within 5 min.", "failedAt": "health"}}
```

`error` is there only when the deploy failed. While a part's server has not reported since the control server started, the part's `health` is `unknown` and its `lastSeenAt` is `null`. If a health reason cannot be shown safely (the part's values could not be loaded to hide them), it says only "Its health check fails."

What it cannot read or do:

- **Anything of another service, group or app.** An id that is not its own target's, in the address or as `?target=`, answers `404`, the same as an id that does not exist, so ids cannot be probed.
- **Log lines, variables, settings, backups, people.** A health reason is one line of the health check's output, at most 200 characters, with the part's variable values hidden; never log lines. `startedBy` is a kind, never a name or an email.
- **Anything at all once its maker can no longer deploy there.** If the person who made the token is no longer a developer or above, every call answers `401`; ask a developer to make a new token.
- A `limit` that is not a whole number from 1 up answers `422`.

## What a CI deploy changes

A deploy from CI changes only the image tag. Settings and variables staged in the dashboard stay staged and wait for a deploy from the dashboard. The deploy requests list says how many were left out, for example *deployed v2.3.1; 1 staged change was not included*. The tag deployed from CI becomes the tag later dashboard deploys use.

## Other ways to call it

### The stackstead command

The control server hands out a small command-line tool at `/downloads/cli/<os>/<arch>`, where `<os>` is `linux`, `darwin` (macOS) or `windows`, and `<arch>` is `amd64` or `arm64`. The Windows file is `stackstead.exe`. In CI it reads `STACKSTEAD_URL` and `STACKSTEAD_TOKEN` from the environment, and in GitHub Actions it sets the `X-Stackstead-CI-Run` header by itself:

```yaml
- name: Deploy to Stackstead
  env:
    STACKSTEAD_URL: https://panel.example.com
    STACKSTEAD_TOKEN: ${{ secrets.STACKSTEAD_DEPLOY_TOKEN }}
  run: |
    curl -fsSL -o stackstead "$STACKSTEAD_URL/downloads/cli/linux/amd64"
    chmod +x stackstead
    ./stackstead deploy --tag "${{ github.ref_name }}"
```

It prints `Deploying v2.3.1...`, then `Deployed v2.3.1.` and the link, and exits with 0. When the deploy fails it prints `The deploy failed:` with the reason and exits with 1, which fails the step. When another deploy is still running it prints `Not started:` with why and the running deploy's link, and also exits with 1. `--no-wait` starts the deploy and returns. With a personal token instead of a deploy token, add `--target` with the deploy group or service id.

### The webhook form

The webhook takes the token in the `Authorization` header, the same way as the call above, and any token that may deploy the target works there:

```text
POST https://panel.example.com/hooks/deploy/<target>
Authorization: Bearer ss_d_...
```

`<target>` is the id of the token's service or deploy group (a service's id is the last part of its page address in the dashboard). Send the same JSON body, `{"tag": "v2.3.1"}`, with `Content-Type: application/json`. It answers the same way, `409` `deploy_running` included.

### GitHub and GitLab webhooks

A GitHub or GitLab webhook cannot set the `Authorization` header, so it proves itself with a **webhook secret** instead, and no token goes in its address:

1. In **Settings, API tokens**, choose **Webhook secret** beside the deploy token for the service or deploy group. Copy the secret: it is shown once.
2. Point the webhook at `https://panel.example.com/hooks/deploy/<target>`, with nothing after it.
3. Make the webhook on the app's own repository, not on its organisation or group: an organisation webhook would deploy a tag pushed in any of its repositories. On GitHub, put the secret in the webhook's **Secret** box (either content type works) and choose **one** of the release, push or package events, so a tag deploys once. GitHub signs each delivery with it (`X-Hub-Signature-256`). On GitLab, put it in **Secret token** and choose tag push or release events; GitLab sends it with each delivery (`X-Gitlab-Token`).

What deploys:

| Event | Deploys |
|---|---|
| GitHub release, published | its tag (`tag_name`); a pre-release deploys nothing |
| GitHub or GitLab push of a tag | that tag; a deleted tag deploys nothing |
| GitHub package (container image), published | the image's tag |
| GitLab release, made | its tag |

Any other event, a branch push or GitHub's ping, deploys nothing and is answered with why. A delivery is answered at once with the deployment queued, because GitHub gives up after 10 seconds; the deployment's page shows how it goes. A delivery whose signature or secret is missing or wrong is refused with the same answer whatever was wrong, though a sender who knows the address can tell whether the app has a webhook secret: without one, a delivery is refused before its body is read. A signed GitHub delivery is read up to 25 MB, GitHub's own limit, so a release with many assets or a package with a long README still deploys; a GitLab delivery larger than 1 MB is not read. GitHub signs no time, so an old signed delivery stays valid: Stackstead takes the same delivery once a day (sent again within a day, even through GitHub's Redeliver, it deploys nothing and says so), but after a day, after Stackstead restarts, or once very many other deliveries have come in, anyone holding it (from the delivery log, which the repository's admins can read) could send it again and redeploy that tag. Keep the webhook secret and the delivery log to the people who may deploy. Making a new webhook secret stops the old one at once; revoking the token stops both.

### The old form: a token in the address

Webhooks made before signed deliveries carry the deploy token in their address, `/hooks/deploy/<target>?t=ss_d_...`. They keep working, but an address ends up in proxy logs and in the provider's delivery log. **Settings, API tokens** marks each deploy token still sent that way, with when it was last used. To switch: make a webhook secret as above, take `?t=...` off the webhook's address, then **Rotate** the token, since the old one may be in logs. Rotating clears the mark.

## Watch the registry instead

Stackstead can check your registry and deploy new images by itself, with nothing in CI. Watching belongs to a deploy group.

1. Open the app, **Settings**, and under **New versions**, among the lines for experts, choose **Change** on the **Parts that change together** line. In the **Deploy group** panel, under **How new versions arrive**, choose **When a new image is published**, and give the group an image repository (for example `ghcr.io/your-org/booking-api`). If the part is in no group yet, choose **Make a group** first, with its image repository, then reopen the panel's **How new versions arrive**. A part that is already in a group skips this. The panel's other two choices only explain: **When I push to GitHub** (an app built from Git) and **When my CI says so** (a deploy token, above).
2. Write what to follow under **Watch for**. Stackstead suggests a pattern from the running tag: `1.*` when it runs `1.2.0`, `v2.*` when it runs `v2.4.0`:
   - a tag, such as `latest`: a new image is deployed whenever the tag points at a new one;
   - a version pattern, such as `v*` or `v2.*`: the newest release version that matches and is newer than the running one is deployed. Pre-releases (`v2.4.0-rc.1`) are skipped.
3. Choose how often to **check every**: 1 minute (the default) up to 1 hour. Then choose **Save how new versions arrive**.

A sentence says what happens now, for example *New 1.x images of ghcr.io/your-org/booking-api deploy by themselves, checked every minute.* A new major version (a `2.0.0` while you follow `1.*`) is skipped, and the trigger log on **Deployments** lists it when nothing matching is newer. Like a CI deploy, it changes only the image; staged changes wait for a deploy from the dashboard. **Stop watching** ends it.

A pattern stops at its major version. With `v2.*`, a `v3.0.0` image is left alone and the trigger log says *ignored: tag v3.0.0 does not match v2.\**. To move to a new major version, deploy it once from the dashboard, then change **Watch for** to `v3.*`. A pattern such as `v*` (or `*` for tags without a `v`) follows every release, major versions included. Write the pattern the way your tags are written: tags like `1.4.0` need `1.*`, not `v1.*`.

## The trigger log

Every request to deploy is listed under **Deploy requests**, below **Release history** on the app's **Deployments** page (press **Show deploy requests**), with what happened and why, including requests that changed nothing. The last 500 are kept.

- **Source**: Dashboard, CI, Registry, Rollback or Promote.
- **Outcome**:
  - **Deployed**, for example *deployed v2.3.1*, or from watching *deploying v2.4.0, the newest version matching v2.\**;
  - **Nothing new**, for example *latest has not changed* or *no version newer than v2.4.0 matches v2.\**;
  - **Ignored**, for example *ignored: tag v3.0.0 does not match v2.\**;
  - **Queued**: *waiting for the deploy that is running to finish*;
  - **Failed**, with the step and the reason.

When a deployment was started, **See the deployment** opens it.

## Rotate or revoke a token

In **Settings, API tokens**:

- **Rotate** gives a new token with the same name and access. The old one stops working at once. Put the new one in your CI secret.
- **Revoke** stops it for good: anything using it stops working now.

A deploy token acts with its creator's access as it is now. If that person leaves the workspace or becomes a viewer, the token stops working.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| `401` `Send a deploy token: Authorization: Bearer ss_d_... (create one in Settings, API tokens).` | No token reached Stackstead; nothing was deployed. | Check that the secret name in the workflow matches the one in GitHub. |
| `401` `This API token is not valid. It may have been revoked or have expired. Create a new one in Settings, API tokens.` | Nothing was deployed. | Make a new deploy token and update the CI secret. |
| `401` `The person who made this deploy token can no longer deploy here. Ask a developer to make a new one.` | Its creator left or is now a viewer. | A developer, admin or owner makes a new token. |
| `415` `Send changes as JSON, with the header Content-Type: application/json, even when there is no body.` | The call was refused. | Add `-H "Content-Type: application/json"`. |
| `422` `booking-api deploys together with the rest of deploy group booking, so this token, made for booking-api alone, cannot deploy it. Make a deploy token for the group in Settings, API tokens.` | The service joined a deploy group after the token was made. Nothing was deployed. | Make a deploy token for the group and put it in your CI secret. |
| `422` `Give the image tag to deploy, for example v2.3.1.` | A CI deploy always names a tag. | Send `{"tag": "..."}`. |
| `404` `We couldn't find that. It may have been removed, or it belongs to a workspace you're not in.` | The target is not the token's own, or was deleted. | A deploy token deploys only its own target. Check the webhook's `<target>`, or make a token for the right one. |
| `422` with `deploy_failed` | The deploy failed; the current version keeps running. | Read `message` and `detail`, or open `url`. See [Run an app](run-an-app.md#if-it-doesnt-work). |
| Registry watching: *registry check failed: ...* in the trigger log | Nothing was deployed. | Check the image repository and the registry login in **Settings, General**, under **Registry logins**. |
| `Set the deploy group's image repository first, for example ghcr.io/your-org/app.` | Watching needs to know which repository to check. | Give the group its image repository. |
| `Check the registry every 1 minute at least, and at most every hour.` | Nothing was changed. | Pick an interval from the list. |

More in [Troubleshooting](troubleshooting.md).

## An app that builds on GitHub

An app that builds on GitHub is not deployed with a deploy token (see [Build on GitHub](build-on-github.md)). Its workflow signs in with GitHub's own token for the run, which Stackstead checks itself, so no secret is kept in the repository. The workflow sends `{"tag": "<sha>", "run": "<run URL>", "digests": {"<part>": "sha256:..."}}`: the tag must be the commit's full id, and every built part needs the digest of the image the run built. The commit must be on the app's deploy branch and not older than the one running, and every image must be in the registry with that digest, or the call is refused with `422` and nothing changes. While another deploy of the app runs, the call answers `409` `deploy_running`. A deploy token for a service or deploy group of such an app answers `409` `builds_on_github` for its production parts.

