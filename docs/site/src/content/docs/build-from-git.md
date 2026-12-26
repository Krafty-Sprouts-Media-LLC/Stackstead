---
title: Build from Git
description: Connect GitHub, point a service at a repository, and deploy every push to the branch an environment follows, with GitHub checks, build limits, a snapshot before the release step, and rollback across servers.
---

**What you will do:** connect GitHub once, point a service at a repository, and let every push to the right branch build the image on your own server and deploy it. Building starts at once; going live waits for your GitHub checks. Each step is shown on the deployment's pipeline page, with its log.

## Before you start

- An instance admin of your control server connects GitHub, once. Owners and admins of a workspace then add the GitHub accounts and organisations whose code they build.
- The repository has a `Dockerfile`, or an app Railpack can build without one (see below).
- The server that runs the environment does the building. It needs Docker 24 or newer and room on its disk: builds keep a cache of their layers.

## Connect GitHub

1. As an instance admin, open **Settings, GitHub** and choose **Connect GitHub**. Say where your code is: **In one organisation** makes a private app on it, which only that organisation can add; **On my account, and maybe in organisations** makes a public app your account and each organisation can add (Stackstead builds only the repositories a workspace adds). GitHub creates an app for your control server from Stackstead's settings. It can read code and commit checks, and write checks and deployments. Nothing else: no pull request access and no comments.
2. As an owner or admin of the workspace, choose **Add an account or organisation**. On GitHub, pick the account and the repositories to share. You can change that choice on GitHub at any time.

If GitHub access is taken away (the app is uninstalled, or a repository is no longer shared), the services that build from it show **GitHub access was removed** and stop deploying on push. Their running version keeps running.

## Your GitHub app after a move or rebuild

GitHub sends the app's pushes to one address, so it has to know where your control server is.

- **You change the control server's address** (Settings, Control server): Stackstead tells GitHub the new address by itself, and says so in Activity.
- **You rebuild or restore onto another address:** **Settings, GitHub** says where GitHub sends the pushes. If this control server replaces that one, choose **Send pushes here**. Stackstead never does this by itself after a rebuild, so a rehearsal can't take your live server's pushes.
- **The callback URL:** GitHub doesn't let Stackstead change it. Before you install the app on more accounts, open the app on GitHub, set its Callback URL to the address **Settings, GitHub** shows, then choose **Done** there. The note comes back after the next address change.
- **The database is lost and there's no recovery kit:** on a fresh control server, choose **Use an app you already have** instead of **Connect GitHub**. On the app's page on GitHub (Settings, Developer settings, GitHub Apps), copy its App ID and Client ID, generate a new private key and a new client secret, and check that Webhook is **Active**. Paste them in. Before it changes anything, Stackstead checks them, and that the app has the permissions and events it needs. Then each workspace's owner links the app's existing installations on its owner's account with **Link to this workspace**, so nothing has to be installed again. An installation on another account is listed but never linked this way: install the app there again with **Add an account or organisation**.

## Point a service at a repository

Open the app, then **Settings**. Under **New versions**, on the **Where the code comes from** line, choose **Change** and pick **Its GitHub repository**.

- **Repository**: one the workspace's GitHub accounts share.
- **Dockerfile** and **Build folder**: where the Dockerfile is, and what the build sees (`.` is the whole repository).
- **Watch paths**: one per line. A push deploys the service only when it changes a matching file. `api/**` takes everything under `api`; `!api/docs/**` leaves the docs out. With no watch paths, every push deploys. A force push, or a push GitHub lists too many files for, counts as everything changed.
- **Build arguments**: one `NAME=value` per line. They stay in the image's history, so never put secrets here.
- **Secret build arguments**: the names of the service's secret variables the build may read. They reach the build as secrets and never end up in the image. In the Dockerfile, read one with `RUN --mount=type=secret,id=NPM_TOKEN`.

Save, then choose the source. Switching changes nothing until the next deploy; Stackstead offers **Deploy now**. The registry image and its settings are kept, so switching back loses nothing.

## Without a Dockerfile

Under **How to build**, choose **Without a Dockerfile (Railpack)**. [Railpack](https://railpack.com) looks at the build folder's files (Node, Python, Go, PHP, Ruby, Java and more) and works out how to build the app; the image is built on the server like any other, inside the same build limits. Stackstead uses one release of Railpack at a time, checked against its published checksum, and moves to a newer one a week after it comes out.

If a switch to Git fails because there is no Dockerfile, Stackstead offers **Build without a Dockerfile (Railpack)**. A Dockerfile left in the build folder is ignored, and the switch says so. When Railpack finds nothing it knows how to build, the build step says what to do: add a Dockerfile, or point the build folder at the app.

## The branch each environment follows

Each environment follows one branch: `main` unless an owner or admin changes **Git branch** on the environment. A push to that branch deploys the environment's services that build from Git. Production can follow `main` while staging follows `develop`. A copy of an environment starts with the same repository, branch and tags as the original, so a push deploys both until you change its **Git branch**.

### Deploy only tagged versions

By default every push to the branch deploys. To push freely and deploy only the versions you choose, owners and admins open the app, **Settings**, **New versions**, and among its lines for experts give **Only marked versions** a pattern, such as `v*`. Then:

- Pushing a tag that matches, such as `v1.4.0`, builds and deploys its commit. A push alone does nothing.
- The tag must be on a commit of the branch the environment follows, and not older than what runs. To go back to an older version, roll back from the dashboard.
- `*` is the only wildcard. Leave the box empty to deploy on every push again.

A delete of a branch, or a push of any other tag, deploys nothing. A commit whose message has `[skip ci]` or `[skip deploy]` is not deployed either; each case is written in the service's trigger log.

## What happens on a push

Open the deployment from the service's **Deployments** section. The pipeline page shows each step on one time line, waiting drawn apart from running:

1. **Build**: each image builds on the server, side by side, as many at once as the server's build slots allow. Parts built from the same commit, Dockerfile, target and build arguments (a web part and its workers, say) are built once, and each runs that image.
2. **GitHub checks**: going live waits for the commit's checks to pass. With no checks, it waits 30 seconds for one to appear. A failed check stops the deploy, names the check and links to it, and nothing changes. After 30 minutes the deploy stops and says so. Owners and admins can **Go live without waiting**, which is recorded in Activity. Turn the wait off for a service with **Wait for GitHub checks before going live**.
3. **Snapshot**: before a release step, each linked PostgreSQL database is copied (see below).
4. **Release step, start and check, switch, stop old**: as for any deploy. A failure at any step leaves the current version running.

GitHub shows a check for each service on the commit, and a deployment to the environment once it is live. GitHub being slow or down never fails a deploy.

A newer push to the same branch replaces a deploy still waiting its turn, and stops a running one from waiting for its checks. A deploy that failed offers **Retry from the release step** (or whichever step failed): the images already built are used again, not rebuilt.

## Build limits

Builds run inside limits, so the apps on the server keep their share. Each server's page shows them in **Settings, Builds**, beside the defaults for its size:

| Limit | Default |
|---|---|
| CPU | half the server's CPUs, at a low priority |
| Memory | 40% of the server's memory, at most 12 GB |
| Builds at once | one for every 4 GB of build memory, between 1 and 4 |
| Build cache | 10% of the disk, at most 40 GB |

Owners and admins change them or **Reset to defaults**. A build that runs out of memory says how much it had and where to raise it. **Clear the build cache** frees the disk; the next builds take longer. It runs on the server, after any build running now, and Activity says what it freed. Turning builds off removes the cache too.

## The snapshot before a release step, and restoring it

When a deploy has a release step (database migrations, usually), Stackstead first copies each PostgreSQL database linked to its services, on the same server. The last three snapshots of each database are kept. A database over 10 GB is not copied: the deploy waits and asks to continue without a snapshot or cancel. A snapshot that fails asks to retry, go on without it, or cancel.

If a migration went wrong, the failed deploy's page offers **Restore the snapshot**. Owners and admins confirm by typing the database's name. The apps linked to the database stop, the database goes back to how it was in one transaction (a restore that fails changes nothing), the apps start again, and the app can go back to the version before. Activity says how it went. A snapshot is a quick undo, not a backup.

## Moving off builds in GitHub Actions

If your workflow builds an image and calls Stackstead to deploy it, remove the deploy step once the service builds from Git. A deploy call for a service that builds from Git is refused with a message saying so, so you will not deploy twice by mistake. Your test jobs can stay: they are the checks the deploy waits for.

## Rollback and promote, across servers

Each service's live image and the one built before it are kept on its server, whatever their age. **Roll back** runs the exact image that ran, by its ID, even if the service now uses a registry image. If that image has been cleaned up, Stackstead offers to copy it from another server that still has it, or to rebuild that commit. A rebuild is labelled as not the original image. It is never rebuilt without asking.

**Promote** to an environment on another server copies the exact image there through Stackstead's own connections: only the layers the other server lacks travel, compressed, and the receiving server checks the image before using it. No registry is needed.

If you would like every build in a registry too, an owner or admin saves a registry login in **Settings, General**, under **Registry logins**, to take builds into one repository. Each build is pushed under its own tag, never `latest`, and a pushed tag never changes.
