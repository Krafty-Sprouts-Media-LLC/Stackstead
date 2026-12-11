# 0022: Build on GitHub

Date: 2026-12-11. Issue: #1800. Built for 1.14.0.

Status: built, for the owner's review. Rewritten after review round 2: GitHub's own sign-in (OIDC) replaces the repository secret.

## What it is for

The owner (2026-12-11): "I want builds to happen on GitHub, just like I was doing on Dokploy." An app can choose **where it builds**: on its own server, from Git (today, and the default for every app), or on GitHub, where a workflow Stackstead writes builds each part, pushes `ghcr.io/<owner>/<app>/<part>:<commit>` and calls Stackstead once.

## The choices

### The setting is the app's, and the parts keep both sources

- `projects.build_where` (`server` or `github`, default `server`, migration 00182). It is the app's, not a part's: one workflow builds one repository.
- A part already keeps a Git source and a registry source side by side (`services.source`). Switching the app to GitHub makes each built part's registry source the active one, with the image `ghcr.io/<owner>/<app>/<part>` (the app and the part are separate path segments, so `foo` with `bar-baz` and `foo-bar` with `baz` are never one image); its Git source (Dockerfile, target, context, build arguments) is kept, and so is the image and tag the part had before. Switching back makes the Git source active again, gives the part that image and tag back and clears the repository id and pull request link. Nothing is lost either way, except that the workflow stays in the repository (Stackstead does not push to it to remove it), where it can no longer deploy because the app no longer builds on GitHub, and a part that is a ready-made image is never touched.
- **A push stops building on the server** with no new rule for the push itself: the push webhook only builds parts whose active source is Git. One more guard keeps it true when someone later puts one part back on Git: the push query skips the production environment of an app that builds on GitHub, and `service.switch_source` refuses to put such a part back on Git by itself.
- Only the app's **production** environment moves. Other environments and previews keep building on their server: a preview builds a pull request's commit, which the workflow (which runs on pushes to the deploy branch) does not.

### One deploy for the whole app, and no deploy token for an app

`deploy.request` takes a `projectId`: it deploys the production environment's built parts as **one batch**, the same machinery as "Deploy" on the whole app (#901): one deployment per deploy group and one per part on its own, run one after another, the commit as the tag of each built part and each part's own image. A built part in a deploy group deploys with its group; a ready-made part in no group is left alone.

The first version gave the app a deploy token as the target. That is **dropped**: a token would be a secret in the repository, and it would let a call skip the checks below. The app's deploy call comes only from its workflow, signed in with GitHub (below), or from `deploy.request` by a person or action. A deploy token for a service or group of such an app is refused (`builds_on_github`) for the app's production parts, so an older token cannot go around the checks.

### The GitHub App needs more permissions, and asks for them where it is asked for

Added to the manifest: `packages: read` (to pull private images with an installation token), `contents: write`, `workflows: write`, `pull_requests: write` (already there). GitHub never adds a permission to an app that exists; the owner adds them on the app's page, then **each installation accepts them**. Until then, Build on GitHub says which permission the installation lacks (`MissingForBuild`).

The take-over of an existing GitHub App (`missingNeeds`) is **not** made to require them: an instance that only builds on its server does not need them, and refusing its app would break it. They are asked for in the manifest of a new app, and checked when Build on GitHub is used.

### Pulling private images

When no registry login is saved for `ghcr.io`, the pull uses the app's GitHub installation token for the image's owner, as username `x-access-token` (an installation token with `packages: read`). A saved login always wins.

### The workflow, and how it signs in

Written by a pure function from the app's parts; shown to the dashboard before it is added, and added as a **pull request**, never a push to the branch. Everything is named for the app, so two apps in one repository share nothing: the file `.github/workflows/stackstead-<app>.yml`, the branch `stackstead/build-on-github-<app>` and the concurrency groups. Setting up resets that branch to the base branch's head, so the pull request holds exactly Stackstead's file. Set-up locks the project row, so two clicks do not race. No secret is made, so there is no half-done set-up to repair.

The deploy job has `permissions: id-token: write`, asks GitHub for a token with the audience set to the control server's https origin, and sends it as the bearer of `POST /api/v1/deploy` with `{"tag": sha, "run": url, "digests": {"<part>": "sha256:..."}}`. Each build job keeps its image digest as an artifact, and the deploy job merges them. It waits up to 20 minutes while another deploy runs (409 `deploy_running`) and fails unless the status is `succeeded`. The control address must be `https`; `http` is written only for a loopback control server.

### Checking GitHub's token

The control server verifies the token itself with the standard library: RS256 against GitHub's keys (`token.actions.githubusercontent.com/.well-known/jwks`, kept, read again when an unknown key id appears). It checks the issuer, audience (the control origin), and expiry with some skew. Then it checks the claims: `repository_id` equals the id kept at set-up (an app with no id, set up from the dashboard never, matches nothing: the repository's name is never enough, and the app's parts must come from that repository through a live installation of its own workspace), `ref` is `refs/heads/<deploy branch>` with ref type branch, event `push`, `sha` equals the tag, and `job_workflow_ref` begins with `<owner>/<repo>/.github/workflows/stackstead-<app>.yml@refs/heads/<branch>`. The app is found by repository plus workflow file. `job_workflow_ref` is required. The actions in the workflow are pinned to commits, and the build cache is used only when the deploy branch is the repository's default branch. The key set is read at most once a minute, outside any lock, even when a read fails. A run from another branch, a fork's pull request or another workflow in the repository is refused, and so is a token for another audience.

The deploy then checks the branch the old way, but with the branch's head asked for by name (a branch named like a tag cannot be mistaken for it): the commit must be the head or behind it (`<head>...<tag>` is `identical` or `behind`), not older than the live commit, and the image must be in the registry.

### Digest pinning

The workflow passes each part's build digest. The server refuses a call missing a built part's digest or naming one that is not a part, reads the digest the registry has for `image:tag`, refuses if it differs, and deploys `image:tag@digest`. A tag pushed over afterwards (GITHUB_TOKEN of any workflow can write the package) cannot change what runs.

### Narrow tokens

An installation token made with no body has every permission the installation has, on every repository. Tokens that leave Stackstead or write are made for what they do: registry pulls get `packages: read` only, for the repositories of the workspace's apps that build on GitHub (or none, which means an anonymous pull); a builder's clone and the commit check get `contents: read` on one repository; and only `PublishWorkflow` holds the write permissions (`contents`, `workflows`, `pull_requests`), for its repository alone. They are kept by installation, permissions and repositories.

### What remains

Anyone who can push to the deploy branch can deploy from it, the same as when the app builds on the server from that branch. Protect the branch. No secret exists to be read by another branch's workflow, a workflow on another branch or from a fork is refused, and a tag pushed over the commit's image cannot change what is deployed.

Not supported yet, and refused with the reason: a part built with Railpack, parts from more than one repository, and build secrets.

### What a deployment records

`deployments.built_on` (`github`) and `deployments.ci_run` (the link the call's `run` field, or the `X-Stackstead-CI-Run` header, gave). The Deployments page says "built on GitHub" with the link. A link is kept only if it is an http(s) address, so it can be shown as a link.

## What was not chosen

- One deploy group for every built part (above).
- A repository secret holding a deploy token (the first version), or a deploy token as the app's target.
- Pushing the workflow straight to the branch: the owner chose a pull request.
- Keeping the workflow in step automatically when parts are added: setting up again rewrites the file as a new pull request.
