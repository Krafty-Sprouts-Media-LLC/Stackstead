# 0014: A preview copy for each pull request

Date: 2026-12-03. Issue: #1306. Drawing: `redesign/v7/views/envs7.js` and `environments.js` (Copies & previews).

Status: proposed. The owner reviews this design before the page is built. The back end is built first, in its own pull request.

## Context

The owner wants each pull request to get its own running copy of the app, at its own address, kept up to date as the pull request changes. The pull request is told the address. The copy goes away when the pull request closes.

The V7 drawings already show this in the app's "Copies & previews" settings group, with these rules:
- a switch;
- "Copied from";
- "Which parts";
- "Sleep when nobody visits";
- "Delete it";
- "Password on every preview";
- "At most at once";
- "From a fork";
- "Production's secret values never reach a preview".

Today an app can be copied by hand (`environment.copy`). A copy gets:
- the app's parts and settings;
- new, empty databases with their own passwords;
- the plain variables, but **no secret values**: those are listed as "secrets to set".

A copy can't be deleted yet. Pushes deploy through the GitHub App's `push` webhook.

## What a preview is

A preview is an ordinary copy (environment) of the app, named `pr-<number>`, made by the same code as `environment.copy`. It is marked as a preview and tied to its pull request.

Because it is an ordinary copy, everything that already works for copies works for it:
- deploys and logs;
- the address scheme;
- DNS records under the workspace's app domain;
- certificates;
- the copy switcher beside the app's name.

## The rules (per app, in Copies & previews)

| Rule | Values | Default | Built now |
|---|---|---|---|
| A preview for each pull request | on / off | off | yes |
| Copied from | one of the app's copies | the first copy that is not production, else production | yes |
| Which parts | Every part | Every part | "Every part" only (see question 3) |
| Delete it | when the pull request closes / 3 days after | when it closes | yes |
| Password on every preview | on / off | on | yes |
| At most at once | 1 to 6 | 3 | yes |
| From a fork | ask an owner or admin first / never | ask | yes |
| Sleep when nobody visits | — | — | **not built, so not shown** (question 4) |

Only admins and owners change these, the same people who can copy an app today.

## What starts one

GitHub sends a `pull_request` delivery to the existing webhook address. It is signed with the app's webhook secret and checked exactly as `push` is. Each delivery is recorded by its id, and a redelivery is never handled twice.

An app with previews on reacts to a pull request when:
- the base repository is the app's repository (by GitHub's repository id), and
- its base branch is the branch of the copy previews are copied from.

| GitHub action | What happens |
|---|---|
| `opened`, `reopened`, `ready_for_review` | A preview is made, or queued if over the limit or short of room (see Limits) |
| `synchronize` (a new push) | The preview deploys the new head commit. A fork's new commit waits for approval again |
| `closed` (merged or not) | The preview is deleted now, or 3 days later, per the rule |
| `edited` | The title shown is updated |

Draft pull requests get a preview like any other. Labels are not used.

### GitHub permissions

The GitHub App asks today for:
- contents: read;
- metadata: read;
- statuses: read;
- checks: write;
- deployments: write;
- the events `push`, `check_suite` and `check_run`.

Previews also need:
- **`pull_requests: write`**, to read pull requests and to write the one comment on each, through GitHub's issue comments API, which accepts this permission for pull requests;
- the **`pull_request`** event.

- **New installations:** the app manifest gains both.
- **Apps made before this change:** GitHub doesn't add permissions to an existing app by itself. The owner must:
  1. add both on the GitHub App's settings page;
  2. accept them on each installation.

  Stackstead reads what the installation has been granted (`GET /app/installations/{id}` returns `permissions` and `events`).
- **While either is missing:** the switch refuses to turn on. The group says which one is missing, with a link to the app's permissions page on GitHub.
- **If a permission is taken away later:** the group says so, and no new previews are made.

## The copy

When a pull request opens, Stackstead makes copy `pr-<n>` of the "Copied from" copy, on the same server, in one transaction. Nothing is left half-made on failure. It uses the same code as `environment.copy`.

**Parts and settings:** every part, with its settings.

**Databases:** each starts **new and empty**, with its own password. Data is never copied from production.

**Plain variables:** copied from the "Copied from" copy.

**Secret values** (all three rules apply):
1. **Production's secret values never reach a preview.** When previews are copied from production, no secret value is copied.
2. When previews are copied from another copy, such as staging, its secret values are copied, except any marked **"Not in previews"** on Variables. This is a new switch per secret. It is off by default, so values stay as they are today.
3. **A pull request from a fork never gets any secret value**, whatever the rules above say.

A part that needs a secret the preview doesn't have doesn't start. The preview then shows "Needs a value for X", and admins can set it on the preview's Variables like any copy's.

**Own domains:** never copied. A preview answers only at its Stackstead address.

**Deploy:** the copy deploys the pull request's **head commit** at once. It builds from the base repository with the installation's token, fetching that commit by its SHA, which GitHub serves for pull requests (`refs/pull/<n>/head`), forks included. No branch is followed. Each `synchronize` deploys the new head, through the same queue as pushes: a newer commit replaces a queued older one.

## The address

A preview is a copy named `pr-<n>`, so its parts get the existing copy addresses:
- with a workspace app domain: `<part>-pr-<n>.<app domain>`, such as `web-pr-12.kraftysprouts.app`. Stackstead makes its DNS record in Cloudflare, as for any copy;
- otherwise `<part>-pr-<n>.<server-ip>.sslip.io`.

HTTPS works as for any copy.

The drawing shows `pr-58-telema.<domain>`. I kept the existing copy scheme, `<part>-<copy>`, so one wildcard still covers everything and nothing about addresses changes (question 1).

**Password on every preview (default on):**
- When previews turn on, Stackstead makes one password for the app's previews.
- Admins can see or change it in the group.
- Every preview address asks for it.
- It is never written in the pull request comment.
- A fork's preview always has the password, whatever the rule says.

**Search engines:** every preview address answers with `X-Robots-Tag: noindex`.

## What the pull request is told

There is **one comment** per pull request. Stackstead writes it once and edits it as things change, so a busy pull request isn't flooded. It says:
- the address of the app's main part (with a password note when there is one);
- the state:
  - waiting for room (with why);
  - waiting for an owner or admin (a fork);
  - building;
  - ready;
  - failed (with the reason in a sentence);
  - deleted;
- a link to the deployment log in the dashboard.

It never shows a password, a secret or a variable value.

## Cleanup when the pull request closes

When the pull request closes (merged or not), now or 3 days later per the rule, the preview copy is deleted:
- its parts stop and are removed, with their containers and volumes;
- its databases are removed with their data. Previews take no backups, so nothing is kept;
- its DNS records under the app domain are removed;
- its certificates are dropped;
- its comment then says "Deleted".

Nothing of the "Copied from" copy or of production is touched: deletion is by the preview copy's own id only.

**A safety net:** once a day, Stackstead asks GitHub which pull requests with a preview are still open. Any that closed without a delivery reaching Stackstead (a missed webhook) are cleaned up as above.

An admin can also delete a preview by hand. It comes back only on the next push or reopen.

Deleting a copy doesn't exist yet. This builds it for previews only. A hand-made copy keeps having no delete until its own issue.

## Limits

**At most N previews at once** (1 to 6, default 3). A pull request over the limit **waits**, as the drawing says, rather than removing an older one. Its comment says "Waiting: 3 previews are running, the most this app allows. It starts when one closes." The oldest waiting one starts first (question 2: the issue said "oldest removed first").

**Room on the server**, checked before a copy is made:
- memory: the server's free memory, less what other copies hold, must cover the "Copied from" copy's memory limits;
- disk: free disk must be at least that copy's image sizes plus 1 GB.

Short of room, the preview waits and its comment says so ("Waiting for room on apps-01"). It is checked again when another preview goes, and every 10 minutes.

## Pull requests from forks

A fork's code can read its preview's variables, and its build runs commands on the server. So, for a fork:
- **"Ask an owner or admin first" (default):** the preview waits. The group shows "#61 from a fork waits for you", with **Allow this once** and **Decline**. Allowing it builds that commit only. A new push from the fork waits again.
- **"Never":** nothing is made. The comment says previews are not made for forks here.
- Either way: no secret values, the password always on, and no other part of the app is reachable from it beyond what any copy reaches.

## When each step fails

| Step | What fails | What happens |
|---|---|---|
| Delivery | Bad signature | Refused (401), as for `push`. Nothing is made |
| Delivery | Stackstead down or busy | GitHub retries or the owner redelivers. The daily check catches a missed close |
| Permissions | `pull_requests` or the event missing | The switch can't turn on, or the group says previews stopped, with the link to fix it on GitHub |
| Copy | A name clash, a missing server or a database that can't be made | The transaction rolls back. The preview shows "Failed" with the reason, and the comment says so. It is tried again on the next push |
| Room | Not enough memory or disk | It waits, as in Limits |
| Build or deploy | Build error, health check, release step | The preview shows "Failed" with the deployment's own reason and log link, the same in the comment. The copy is kept for the next push |
| Comment | GitHub refuses or is down | The preview carries on. The group shows "Comment not posted: <reason>", and it is retried at the next state change |
| Cleanup | The helper is offline | The preview shows "Deleting". It is retried until the helper confirms, and the DNS records go once its routes are gone |
| Cleanup | Cloudflare refuses a record delete | Noted on the DNS problems line as today. The record is retried by the existing sweep |

## Outside assumptions

| Assumption | True? | If it isn't |
|---|---|---|
| GitHub sends `pull_request` deliveries signed with the app's webhook secret (`X-Hub-Signature-256`) | Yes, the same as `push` | Unsigned or wrongly signed deliveries are refused |
| The issue comments API (`POST /repos/{o}/{r}/issues/{n}/comments`, `PATCH .../issues/comments/{id}`) works with `pull_requests: write` for pull requests | Yes, GitHub documents pull requests as accepting either `issues` or `pull_requests` write for comments | The comment step fails as in the table. The preview still works |
| A fork's head commit can be fetched from the base repository by SHA | Yes, GitHub keeps `refs/pull/<n>/head` in the base repository | The build fails with git's reason |
| `pull_request` payloads say whether the head repository is a fork (`head.repo.id` differs from `base.repo.id`, or `head.repo` is null when the fork was deleted) | Yes | A null head repository counts as a fork |
| Let's Encrypt and Cloudflare rate limits allow a certificate and a record per preview | Yes for a few a day | Over the limit the certificate waits as today, and the preview answers on HTTP until it has one |

## Not built now

- **"Sleep when nobody visits"** (waking on the next visit needs the proxy to hold the request while the parts start).
- **"Only its code"** (a preview using the copied-from databases).
- **"Copy the data".**
- **Deleting hand-made copies.**

None of these is shown on the page until it is built.

## Questions for review (each with the default built)

1. **Address:** `<part>-pr-<n>.<app domain>` (the existing copy scheme), not `pr-<n>-<app>.<domain>` as drawn. *Built: the existing scheme.*
2. **Over the limit:** a new pull request waits until one closes (the drawing), instead of the oldest being removed (the issue). *Built: it waits.*
3. **Which parts:** only "Every part" for now (new, empty databases). *Built: "Every part"; the "Only its code" line is not shown.*
4. **Sleep:** not built, so not shown. *Built: previews run until deleted.*
5. **Preview secret values:** from a non-production "Copied from" copy unless marked "Not in previews", and from production never (the drawing's "values you set for previews on Variables" becomes the copied-from copy's values plus the per-preview Variables page). *Built that way.*
6. **A fork's new push** waits for approval again. *Built: yes, each commit.*
