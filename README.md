# Stackstead

**Run your apps and databases on your own servers, from one dashboard that explains itself in plain words.**

Stackstead puts your code online, gives it an address with HTTPS, backs up its data, watches it, and tells you what went wrong and what to do about it. The servers are yours, from any provider.

[Latest release](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/releases/latest) · [Guides](https://krafty-sprouts-media-llc.github.io/Stackstead/) · [What changed](CHANGELOG.md) · [Contribute](CONTRIBUTING.md) · [Report a security problem](SECURITY.md)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/screenshots/app-dark.png">
  <img alt="An app in Stackstead: its website, worker, database and storage drawn as a map, with a notice that the worker ran out of memory" src=".github/assets/screenshots/app-light.png">
</picture>

## Is it for you?

| You want to | Start here |
|---|---|
| Put an app from GitHub online | [Add an app](docs/site/src/content/docs/add-an-app.md) |
| Run a ready-made image, or a Compose file you already have | [Import a Compose file](docs/site/src/content/docs/compose.md) |
| Move off Dokploy | [Move from Dokploy](docs/site/src/content/docs/move-from-dokploy.md) |
| Be sure your backups work before you trust them | [Prove it](docs/site/src/content/docs/prove-it.md) |
| Let Claude, ChatGPT or Cursor help, and approve each change | [Connect an AI](docs/site/src/content/docs/connect-an-ai.md) |

## What it does

- **Deploys.** From a GitHub repository on every push, a Docker image or a Compose file, with or without a Dockerfile. If a new version does not answer, visitors stay on the old one.
- **Databases.** PostgreSQL, MariaDB, MySQL, Redis, Valkey and ClickHouse, added in a few clicks and linked to your apps.
- **Addresses.** A temporary address at once, then your own domains, with certificates that renew by themselves.
- **Backups.** To S3-compatible storage you choose, with a test restore every week. A PostgreSQL database can go back to any second.
- **Alerts.** By email or Telegram: what happened, why, and what to do.
- **People.** Separate workspaces for teams or clients, a role for each person, and a record of every change.

### Everyday settings, in everyday words

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/screenshots/settings-dark.png">
  <img alt="An app's settings: give it more memory, add an address, go back to an earlier version" src=".github/assets/screenshots/settings-light.png">
</picture>

### A restore you can look at first

Restore into a test copy, open it, and only then apply it to the live app. You can undo it afterwards. [How restoring works](docs/site/src/content/docs/backups.md#restore)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/screenshots/backups-dark.png">
  <img alt="Backups: the last 14 nights, the weekly restore tests, and what is backed up" src=".github/assets/screenshots/backups-light.png">
</picture>

### Alerts that say what to do

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/screenshots/alerts-dark.png">
  <img alt="Alerts: a worker out of memory, a build that needs more memory, and a disk filling up, each with what to do" src=".github/assets/screenshots/alerts-light.png">
</picture>

*The pictures show made-up apps.*

## Install

**Stackstead works best with a server of its own**, separate from the ones your apps run on. A busy app then can't slow down the dashboard, and if an app server fails, Stackstead is still there to tell you and to restore it. It also keeps your apps away from Stackstead's own keys and settings. One small server is enough, however many app servers you add. You can run apps on the same machine, but it is off until you allow it: [how, and the risk](docs/site/src/content/docs/install-control-server.md#apps-on-the-control-servers-own-machine).

For the control server you need a fresh machine with Ubuntu 26.04 or 24.04, or Debian 13 or 12, about 2 vCPU and 4 GB of memory, and ports 80, 443 and 7443 open. If its firewall allows only SSH, as some providers set it, run `sudo ufw allow 80,443,7443/tcp` first. Then run:

```sh
curl -fsSL https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/releases/latest/download/install-control.sh | sudo sh
```

It prints a link. Open it to create your account, then [add the server your apps will run on](docs/site/src/content/docs/add-a-server.md). You don't need a domain to start. [The full install guide](docs/site/src/content/docs/install-control-server.md)

New versions show in the dashboard, under **Settings**, **Control server**, with an **Update** button. You can also run the installer again with `--upgrade`:

```sh
curl -fsSL https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/releases/latest/download/install-control.sh | sudo sh -s -- --upgrade
```

## How it fits together

- **The control server** runs the dashboard, best on a small machine of its own. Your apps keep running if it is lost, and it can be [rebuilt from its own backup](docs/site/src/content/docs/rebuild-control-server.md).
- **Your servers** run the apps. Each has a small helper that connects out to the control server, so you never hand over SSH access.

## What it can't do yet

- An app runs on one server. It does not spread over a cluster.
- It builds from GitHub only. Code kept elsewhere comes in as an image your own CI builds.
- Alerts go to email and Telegram only.
- There is no catalogue of ready-made apps.

## Remove it

Move or delete the apps on a server, then open the server's **Settings** and choose **Remove server**. Its helper stops; the server itself is not deleted. The control server has no uninstaller: delete the machine it runs on.

## Contribute

Bug reports, ideas and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) says how to start and how to run Stackstead on your computer.

## Licence

Stackstead is open source under the [Apache License 2.0](LICENSE): use it, change it and share it, for your business or your clients. It comes without a warranty, and help is given as time allows. Work by others in this repository is listed in [NOTICE](NOTICE).
