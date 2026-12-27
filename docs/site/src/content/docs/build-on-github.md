---
title: Build on GitHub
description: Build every part of an app on GitHub Actions instead of on your server, and let Stackstead deploy the images in one step.
---

**What you will do:** tell Stackstead that an app builds on GitHub, let it open a pull request in your repository with a workflow, merge the pull request, and from then on every push to the branch builds each part on GitHub and deploys all of them together.

## Before you start

- The app is built from Git (see [Build from Git](build-from-git.md)), from one repository, with Dockerfile builds.
- You are a **developer, admin or owner**, signed in as a person.
- Your GitHub App installation has accepted the permissions below.

### Permissions existing installations must accept

Building on GitHub needs more than before: **packages: read**, **contents: write**, **workflows: write** and **pull requests: write**. A new GitHub App gets them automatically. An installation made earlier keeps its old permissions until GitHub's owner accepts the new request on the GitHub App's installation page. Until then, setting up stops with a message naming what is missing. Taking over an existing app does not require them.

## Steps

1. Open the app's **Settings**, **New versions**, and among its lines for experts, next to **Where it is built**, choose **Change**, then **Build on GitHub**. Each part switches to the image `ghcr.io/<owner>/<app>/<part>`. Only the production environment moves.
2. Choose **Open the pull request** (**Show the file** shows it first). Stackstead commits `.github/workflows/stackstead-<app>.yml` to the branch `stackstead/build-on-github-<app>` and opens a pull request. Everything is named for the app, so two apps can share one repository.
3. Merge the pull request.
4. Start the first build: push to the branch the app deploys from, or open the repository's **Actions** tab on GitHub, choose **Stackstead**, and **Run workflow** on that branch. GitHub builds each part and deploys them all.

The first deploy comes from GitHub. Until GitHub has built a part, there is no image to start, so the dashboard's **Deploy for the first time** says so and waits for the workflow instead of checking an image that does not exist.

If the workflow is already on the branch (an app deleted and added again with the same name, say), no pull request is opened. Setting up says so: the workflow is already on the branch, so push to it or run the Stackstead workflow on GitHub, and the first deploy starts.

## What the workflow does

One build job per part, each pushing its own image tagged with the commit, then one deploy job that calls Stackstead once for the whole app, with the digest of each image the run built. Ready-made parts (a database, say) are left alone, except on the app's first deploy: the ones that never started are started first, so the release step has its database. Later runs leave them alone. A new part you add to an app that already runs is the exception: its first deploy from GitHub also starts the new database it is linked to, before the part. If that database cannot start, only the deploy group (or part on its own) that holds a new part linked to that database waits for it, so fix the database and press **Retry**, which starts exactly the databases that deploy waited for. Every other group or part deploys as before, even when it is linked to the same database. The deployment shows **built on GitHub** and a link to the run.

No secret or token is kept in the repository. The deploy job has `permissions: id-token: write`, asks GitHub for a sign-in token for the run (for your control server's address) and sends it. Stackstead checks the token itself against GitHub's published keys.

## What is checked before a deploy

- The token is GitHub's, made for this control server, and not expired.
- It is for this app's own workflow file in its repository (the repository's id is kept when set-up runs; an app that was switched to GitHub but never set up deploys nothing), running on the branch the app deploys from, started by a push or by running the workflow on GitHub, for the commit the call names. A workflow on another branch, a pull request, a fork or another repository cannot deploy.
- The commit is the head of the deploy branch or behind it, and not older than the one running.
- Every part's image is in the registry with the digest the run reported. The app then runs `image:commit@digest`, so a tag pushed over afterwards changes nothing.
- The control server must be reached by `https`.

A refused call changes nothing.

## Good to know

- Setting up again updates the pull request (the branch is reset to Stackstead's file); an unchanged workflow opens nothing new.
- An app set up before 1.14.5 has a workflow that cannot be run by hand. Set up again and merge the new pull request to add **Run workflow**.
- Switching back to the server gives each part its earlier image back. The workflow stays in the repository (it can no longer deploy): remove it yourself.
- A deploy token for a service or deploy group of the app cannot deploy its production parts; they answer `builds_on_github`. An app is not a deploy token target.
- A push to Git builds nothing on the server while the app builds on GitHub.
- Parts built with Railpack, apps with several repositories, and parts with secret build arguments are refused.
- To build only the versions you tag, give the app **Deploy only tagged versions** (see [Build from Git](build-from-git.md#deploy-only-tagged-versions)), then choose **Open the pull request again** and merge it, so the workflow runs for tags and not for every push.
- If a part is added later, set up again so the workflow includes it.
- A private image is pulled with the GitHub App's token (for the repositories of apps that build on GitHub) when no `ghcr.io` login is saved.

## What remains

Anyone who can push to the deploy branch can deploy, the same as when the app builds on the server from that branch. Protect the branch. Stackstead no longer relies on who can read a secret or on pull requests from forks.

See [Deploy from CI](deploy-from-ci.md) for the deploy call itself.
