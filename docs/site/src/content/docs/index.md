---
title: Stackstead
description: Run apps and databases on your own servers, with backups, monitoring and plain-language explanations.
---

Stackstead runs your apps and databases on servers you own, backs them up, watches them, and explains what is happening in plain words. You use it from a dashboard in your browser.

## What you can do

- [Add an app](add-an-app.md) from its GitHub repository, an image or a [Compose file](compose.md), and have it [built on every push](build-from-git.md) or [deployed from CI](deploy-from-ci.md).
- Add a [database](databases.md): PostgreSQL, MariaDB, MySQL, Redis, Valkey or ClickHouse.
- Give apps [your own domains](domains.md), with certificates that renew by themselves.
- [Back up](backups.md) apps and databases, and restore into a test copy before anything live changes.
- Get [alerts](alerts-and-uptime.md) that say what is wrong and what to do.
- [Ask the assistant](the-assistant.md), or [connect an AI of your own](connect-an-ai.md), and approve each change.
- [Move from Dokploy](move-from-dokploy.md).

## How it fits together

- **The control server** runs the dashboard and keeps track of everything. Install it once, on its own small server (about 2 vCPU and 4 GB of memory).
- **Servers** are the machines your apps run on. Each one runs a small **helper** that connects out to the control server, so you never open SSH or share passwords.
- **Workspaces** keep teams or clients apart. Each has its own servers, members and settings, and nobody sees across workspaces.

## Start here

1. [Install the control server](install-control-server.md) on a fresh Ubuntu or Debian server.
2. Open the setup link it prints, and create your account and first workspace.
3. [Add a server](add-a-server.md) with one command.
4. [Invite people](people-and-roles.md) and give each a role.

Something not working? [Troubleshooting](troubleshooting.md) lists the messages you may see and what to do about each.
