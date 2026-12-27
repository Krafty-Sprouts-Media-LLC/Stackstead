---
title: An app your CI builds
description: Run an app whose image GitHub Actions builds and pushes to a registry. A compose.yaml names the image of each part, with its database, required variables, a release step, registry watching and signed webhooks.
---

**What you will do:** keep building your app's image in CI, as you do now, and let Stackstead pull it instead of building it on your server. You add one `compose.yaml` to the repository that names the image of each part, add the app with [Add an app](add-an-app.md), and then choose how a new image reaches the server: by registry watching, by a signed webhook, or by a deploy step in CI.

For a single ready-made image with no repository, **Docker image** on Add an app is quicker; this guide is for an app whose repository you keep. Add an app reads the repository's Compose file, and a service in it that has `image:` and no `build:` is pulled, not built.

## Before you start

- A [server](add-a-server.md) shows **Online**.
- GitHub is connected and shares the repository (see [Build from Git](build-from-git.md), *Connect GitHub*).
- Your CI builds the image and pushes it to a registry the server can pull from, for example `ghcr.io/your-org/shop`. For a private image, save a registry login for that registry in Stackstead first. Stackstead picks the login by the registry in the image's name and uses it by itself.
- You are an **owner or admin**: Add an app makes the app and its databases.

## Steps

### 1. Write the `compose.yaml`

Put a file called `compose.yaml` at the top of the repository. Add an app looks for these names, in this order: `compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml`. A file named for production, `compose.prod.yaml` or `docker-compose.production.yml`, is read before any of them. Only files at the top of the repository are read.

Give each part an `image:` with a plain tag, and no `build:`:

```yaml
services:
  web:
    image: ghcr.io/your-org/shop:latest
    ports:
      - "8000:8000"
    environment:
      SECRET_KEY: ${SECRET_KEY:?set a long random secret}
      STRIPE_API_KEY: ${STRIPE_API_KEY:?your Stripe secret key}
    depends_on:
      - db

  worker:
    image: ghcr.io/your-org/shop:latest
    command: ["python", "worker.py"]
    environment:
      SECRET_KEY: ${SECRET_KEY:?set a long random secret}
    depends_on:
      - db

  db:
    image: postgres:17
```

- **The image and its tag.** Write a plain tag (`:latest`, `:v2.3.1`) and no variable in the image's name. Stackstead takes the tag from each deploy, so what the file says only decides the first one. The app's parts deploy together as one deploy group, so the web part and the worker never run different versions.
- **The first port** becomes the app's port, served at its address with HTTPS. A part with no port, such as the worker, gets no address.
- **The database.** A `postgres` or `redis` image becomes a database that Stackstead runs: backed up by the workspace's default backup policy, with its own password. Apps that `depends_on` it get `DATABASE_URL` or `REDIS_URL` by themselves, so leave a development address out of the file. See [Databases](databases.md).
- **Variables the app cannot start without** are written `${NAME:?why}`. Add an app lists them under **What it needs** as **Needed**, and the first deploy waits until each has a value. The app's own secrets with no value, such as `SESSION_SECRET`, `ENCRYPTION_KEY` or `OWNER_PASSWORD`, are made for you as random secrets; a key another service gives you, such as `STRIPE_SECRET_KEY`, is asked for. See [Declare its variables](make-your-app-ready.md#declare-its-variables).

### 2. Keep local-only files under another name

A `compose.yaml` that starts a local database, test containers or published database ports describes your laptop, not production, and Add an app reads it as production. Keep that file under a name Stackstead does not read, for example `docker-compose.local.yml`, and run it with `docker compose -f docker-compose.local.yml up`. See [Make your app ready](make-your-app-ready.md).

If a file that looks like a local setup is read anyway, Add an app says so in an amber note that names what it saw: a database that publishes its port, the source mounted over the app (`./:/app`), a `test` or `dev` profile, a mail catcher such as MailHog. Read it before you choose **Deploy**.

- **`docker-compose.override.yml` is not applied.** Compose merges it into `docker-compose.yml` on your laptop; Add an app reads one file, and says the override was not applied. Put what production needs in the file it reads.
- **Services only in a profile are left out**, as `docker compose up` leaves them out, unless a service that runs needs one. They are listed under **Only in a profile**, each with a switch to keep it, for a production part such as a `worker` with `profiles: [prod]`. A part kept from there is made as it was read.
- **`COMPOSE_PROFILES` in the `.env` beside the file is honoured:** the profiles it names are started, and **What Stackstead found** says which.

### 3. Add the app

1. Choose **Create**, then **App**, and pick the repository under **Where its code is** (**GitHub**).
2. Under **Read just now**, check that it read the Compose file you meant. When the repository has more than one, it says which it read.
3. Under **What it is**, check the parts: `web` and `worker` are ready images, `db` is a database run by Stackstead.
4. Under **What it needs**, fill in the values tagged **Needed**. Values tagged **Optional** can stay empty.
5. Under **Release step**, type the command that makes your tables, for example `python manage.py migrate`. See below.
6. Choose **Deploy**.

**Nothing is built on your server.** When no part has `build:` and the parts run your own images, Add an app adds no part built from the repository, and **What Stackstead found** says *Every part runs an image your CI builds; nothing is built here*. Your own images are those under the repository's owner: `ghcr.io/your-org/…` or `your-org/…` for `your-org/shop`, or the owner's own registry at Azure or JFrog, such as `your-org.azurecr.io/…`. Images of software the app uses, such as `postgres`, `redis`, `minio` or `nginx`, do not change that. Any other image, such as `phpmyadmin/phpmyadmin` or another owner's, means the repository may still hold the app, so the part built from it is proposed as before; remove it if you do not want it. A part built from the repository only in a profile is offered left out, and the same line names it. An app added with 1.6.0 may have an extra part named like the repository: delete it at the end of that part's **Settings**.

### 4. Set the release step

A release step is a command that runs once per deploy, in the new image and before any new copy starts, while the old version keeps serving. It is where database migrations go. See [Databases](databases.md#run-migrations-with-the-release-step).

Add an app asks for it before **Deploy**, under **Release step**, and saves it on the app's deploy group. It suggests one when it finds migrations in the repository (Prisma, Rails, Django, Laravel, a `migrate` script) or reads one from `x-stackstead: release-step` in your Compose file. With only ready images there is nothing to find in the images, so type the command yourself. Leave it empty for none.

To change it later, open the app, **Settings**, and under **New versions**, among the lines for experts, edit **Command to run before each new version**. **Change** on the **Parts that change together** line opens the **Deploy group** panel, which has **Commands around a deploy** (the release step) and **How new versions arrive** (registry watching). The step belongs to the deploy group, so the parts that deploy together run it once.

Without one, a migration your new image needs never runs, and the app starts against tables that do not exist.

### 5. Choose how a new image deploys

CI pushes an image; something has to tell Stackstead. Pick one:

- **Registry watching.** Nothing to add to CI. Stackstead checks the registry and deploys a new image by itself, either a tag such as `latest` pointing at a new image, or the newest version matching a pattern such as `v*`. In the **Deploy group** panel (**Settings**, **New versions**, **Change** on **Parts that change together**), under **How new versions arrive**, choose **When a new image is published**, write what to follow under **Watch for**, choose how often to **check every**, then **Save how new versions arrive**. See [Deploy from CI](deploy-from-ci.md#watch-the-registry-instead).
- **A signed webhook.** The registry or GitHub tells Stackstead the moment it publishes a release or a package. The webhook proves itself with a secret, and no token goes in its address. See [Deploy from CI](deploy-from-ci.md#github-and-gitlab-webhooks) for the secret and the events that deploy.
- **A deploy step in CI.** The workflow calls Stackstead after its push and waits for the deploy, so a deploy that fails also fails the run. See [Deploy from CI](deploy-from-ci.md).

Whichever you pick, a deploy of a new image changes only the image. Changes you staged in the dashboard wait for a deploy from there.

## What you should see

After **Deploy**, the page follows the first deploy step by step. The log shows a pull, not a build:

```text
Downloading ghcr.io/your-org/shop:latest
Running the release step in web: python manage.py migrate
Starting 1 new copy of web
Checking web is healthy
Switching traffic to the new version
```

When CI pushes a new image, the **Deployments** tab lists a new deployment, with its source (the registry, CI or the webhook), and the **Trigger log** says what was deployed and why.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| The proposal has four parts, one of them built from your repository | It would be built on your server at the first deploy. | Delete the part on the app's **Settings** tab, as above. |
| Add an app lists eight parts, with a local database and test containers | It read your development Compose file as production. | Rename the development file (`docker-compose.local.yml`) and put the production one at the top as `compose.yaml`. The amber note on Add an app names what looked local. |
| A part you need is missing | It was only in a profile, so it was left out. | Choose to keep it under **Only in a profile**. |
| `The image ghcr.io/your-org/shop:v2.4.1 cannot be found. Check its name and tag.` | The server cannot download it. | Check the name and tag, and that CI has pushed it. For a private image, save a registry login for `ghcr.io`. |
| A new image was pushed and nothing deployed | Registry watching or the webhook is not set up, or follows another tag. | Open the **Trigger log** on the **Deployments** tab: each request and why it did nothing is listed. |
| The app starts and its pages fail on missing tables | The release step never ran. | Set the **Release command** as above, then deploy again. |

More in [Troubleshooting](troubleshooting.md).
