# 0022: Build on GitHub

Date: 2026-12-11. Issue: #1800. Built for 1.14.0.

Status: built, for the owner's review.

## What it is for

The owner (2026-12-11): "I want builds to happen on GitHub, just like I was doing on Dokploy." An app can choose **where it builds**: on its own server, from Git (today, and the default for every app), or on GitHub, where a workflow Stackstead writes builds each part, pushes `ghcr.io/<owner>/<app>-<part>:<commit>` and calls Stackstead once.

## The choices

### The setting is the app's, and the parts keep both sources

- `projects.build_where` (`server` or `github`, default `server`, migration 00182). It is the app's, not a part's: one workflow builds one repository.
- A part already keeps a Git source and a registry source side by side (`services.source`). Switching the app to GitHub makes each built part's registry source the active one, with the image `ghcr.io/<owner>/<app>-<part>`; its Git source (Dockerfile, target, context, build arguments) is kept. Switching back makes the Git source active again. Nothing is lost either way, and a part that is a ready-made image is never touched.
- **A push stops building on the server** with no new rule for the push itself: the push webhook only builds parts whose active source is Git. One more guard keeps it true when someone later puts one part back on Git: the push query skips the production environment of an app that builds on GitHub, and `service.switch_source` refuses to put such a part back on Git by itself.
- Only the app's **production** environment moves. Other environments and previews keep building on their server: a preview builds a pull request's commit, which the workflow (which runs on pushes to the deploy branch) does not.

### One deploy for the whole app: a token target of "the app", not a deploy group

The design said to reuse the deploy group if an app's built parts can be one group. They cannot, cleanly:

- A deploy group is optional and the person's: parts can be in several groups, in none, or in a group with a ready-made part (a worker group with its Redis). Putting every built part into one group would change how an app deploys (one release step, one version for parts that deploy on their own now), and would take the ready-made parts along.
- A deploy group is also per environment and has its own image repository, which the registry watcher reads; one group cannot say that every part has its own repository.

So a deploy token's target may be an **app** (its project id; `api_tokens.target_id` was never constrained, so no migration). `deploy.request` takes a `projectId`: it deploys the production environment's built parts as **one batch**, the same machinery as "Deploy" on the whole app (#901): one deployment per deploy group and one per part on its own, run one after another, the commit as the tag of each built part (a per-part tag, as promote already uses), and each part's own image. A built part in a deploy group deploys with its group, so its release step still runs once; the group's ready-made members are redeployed unchanged with it, as for any group deploy. A ready-made part that is in no group is left alone.

The first deploy after the switch takes each part's image as set now (`ownImage`); the part's other staged settings and variables stay staged, as for every CI deploy.

### The GitHub App needs more permissions, and asks for them where it is asked for

Added to the manifest: `packages: read` (to pull private images with an installation token), `contents: write`, `workflows: write`, `pull_requests: write` (already there), `secrets: write` (the repository secret). GitHub never adds a permission to an app that exists; the owner adds them on the app's page, then **each installation accepts them**. Until then, Build on GitHub says which permission the installation lacks (`MissingForBuild`).

The take-over of an existing GitHub App (`missingNeeds`) is **not** made to require them: an instance that only builds on its server does not need them, and refusing its app would break it. They are asked for in the manifest of a new app, and checked when Build on GitHub is used.

### Pulling private images

When no registry login is saved for `ghcr.io`, the pull uses the app's GitHub installation token for the image's owner, as username `x-access-token` (an installation token with `packages: read`). A saved login always wins.

### The workflow

Written by a pure function from the app's parts; shown to the dashboard before it is added, and added as a **pull request**, never a push to the branch. The deploy token is made fresh for each set-up (the one before is revoked) and goes into the repository's secret `STACKSTEAD_TOKEN`, sealed with the repository's public key; it is never logged, stored or returned.

Not supported yet, and refused with the reason: a part built with Railpack, parts from more than one repository, and build secrets (BuildKit secrets would have to be kept on GitHub).

### What a deployment records

`deployments.built_on` (`github`) and `deployments.ci_run` (the link the call's `run` field, or the `X-Stackstead-CI-Run` header, gave). The Deployments page says "built on GitHub" with the link. A link is kept only if it is an http(s) address, so it can be shown as a link.

## What was not chosen

- One deploy group for every built part (above).
- A separate token for each part (what the issue says is the pain today).
- Pushing the workflow straight to the branch: the owner chose a pull request.
- Keeping the workflow in step automatically when parts are added: setting up again rewrites the file as a new pull request.
