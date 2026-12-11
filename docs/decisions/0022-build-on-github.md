# 0022: Build on GitHub

Date: 2026-12-11. Issue: #1800. Built for 1.14.0.

Status: built, for the owner's review.

## What it is for

The owner (2026-12-11): "I want builds to happen on GitHub, just like I was doing on Dokploy." An app can choose **where it builds**: on its own server, from Git (today, and the default for every app), or on GitHub, where a workflow Stackstead writes builds each part, pushes `ghcr.io/<owner>/<app>/<part>:<commit>` and calls Stackstead once.

## The choices

### The setting is the app's, and the parts keep both sources

- `projects.build_where` (`server` or `github`, default `server`, migration 00182). It is the app's, not a part's: one workflow builds one repository.
- A part already keeps a Git source and a registry source side by side (`services.source`). Switching the app to GitHub makes each built part's registry source the active one, with the image `ghcr.io/<owner>/<app>/<part>` (the app and the part are separate path segments, so `foo` with `bar-baz` and `foo-bar` with `baz` are never one image); its Git source (Dockerfile, target, context, build arguments) is kept, and so is the image and tag the part had before. Switching back makes the Git source active again, gives the part that image and tag back, and revokes the app's deploy token. Nothing is lost either way, except that the workflow stays in the repository (Stackstead does not push to it to remove it), where it can no longer deploy because its token is revoked, and a part that is a ready-made image is never touched.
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

Written by a pure function from the app's parts; shown to the dashboard before it is added, and added as a **pull request**, never a push to the branch. The deploy token is made fresh for each set-up (the one before is revoked) and goes into the repository's secret `STACKSTEAD_TOKEN_<APP>`, sealed with the repository's public key; it is never logged, stored or returned. Everything is named for the app, so two apps in one repository do not share a thing: the file `.github/workflows/stackstead-<app>.yml`, the secret, the branch `stackstead/build-on-github-<app>` and the concurrency groups. If a step after the secret was changed fails, the new token is kept (the secret holds it), the old one is revoked, and the call answers that set-up must run again; a failure before that changes nothing.

The control address in the workflow must be `https`; `http` is written only for a control server on the same machine (loopback), because the deploy token travels to it. The workflow waits a little when another deploy of the app is running (409 `deploy_running`), and fails unless the answer's status is `succeeded`.

### Narrow tokens

An installation token made with no body has every permission the installation has, on every repository. Tokens that leave Stackstead or write are now made for what they do: registry pulls get `packages: read` only, a builder's clone and the commit check get `contents: read` on that one repository, and only `PublishWorkflow` holds the write permissions (`contents`, `workflows`, `pull_requests`, `secrets`), for its repository alone. They are kept by installation, permissions and repositories.

### Only the deploy branch deploys, and what is left of the risk

Before an app deploy call creates anything, it checks that the commit is on the app's deploy branch (GitHub's compare says `identical` or `behind` the branch), that it is not older than the one running, and that every built part's image is in the registry. A refusal is a 422 and changes nothing. This stops a workflow that runs from another branch (or a fork's pull request that can read the secret) from deploying its own commit.

**What remains:** the deploy token is a repository secret, so a workflow on any branch that can read secrets can read it, and anyone who can do that can call the deploy for a commit that is on the deploy branch (it deploys what is already there, not their code), or fill the registry with images. It cannot deploy an off-branch commit or another app. Protect the deploy branch and keep the repository's Actions settings for pull requests from forks closed.

Not supported yet, and refused with the reason: a part built with Railpack, parts from more than one repository, and build secrets (BuildKit secrets would have to be kept on GitHub).

### What a deployment records

`deployments.built_on` (`github`) and `deployments.ci_run` (the link the call's `run` field, or the `X-Stackstead-CI-Run` header, gave). The Deployments page says "built on GitHub" with the link. A link is kept only if it is an http(s) address, so it can be shown as a link.

## What was not chosen

- One deploy group for every built part (above).
- A separate token for each part (what the issue says is the pain today).
- Pushing the workflow straight to the branch: the owner chose a pull request.
- Keeping the workflow in step automatically when parts are added: setting up again rewrites the file as a new pull request.
