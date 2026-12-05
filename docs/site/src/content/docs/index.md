---
title: Stackstead
description: Run apps and databases on your own servers, with backups, monitoring and plain-language explanations.
---

Stackstead runs your apps and databases on servers you own, backs them up, watches them, and explains what is happening in plain words. You use it from a dashboard in your browser.

:::note[What works today]
You can install the control server, add servers and watch them, invite people with roles, and see every change in Activity. You can [add an app](/add-an-app/) from its GitHub repository, or [from a Compose file whose images your CI builds](/an-app-your-ci-builds/), [build apps from Git](/build-from-git/) on every push, [deploy from CI](/deploy-from-ci/), add [PostgreSQL, Redis and Valkey databases](/databases/), give apps [your own domains](/domains/) with certificates, and [import a Docker Compose file](/compose/). Apps and databases are [backed up](/backups/) and can be restored, and [alerts and uptime checks](/alerts-and-uptime/) tell you when something is wrong.
:::

## How it fits together

- **The control server** runs the dashboard and keeps track of everything. Install it once, on its own small server (about 2 vCPU and 4 GB of memory).
- **Servers** are the machines your apps run on. Each one runs a small **helper** that connects out to the control server, so you never open SSH or share passwords.
- **Workspaces** keep teams or clients apart. Each has its own servers, members and settings, and nobody sees across workspaces.

## Start here

1. [Install the control server](/install-control-server/) on a fresh Ubuntu or Debian server.
2. Open the setup link it prints, and create your account and first workspace.
3. [Add a server](/add-a-server/) with one command.
4. [Invite people](/people-and-roles/) and give each a role.

Something not working? [Troubleshooting](/troubleshooting/) lists the messages you may see and what to do about each.
