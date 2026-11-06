---
title: Stackstead
description: Run apps and databases on your own servers, with backups, monitoring and plain-language explanations.
---

Stackstead runs your apps and databases on servers you own, backs them up, watches them, and explains what is happening in plain words. You use it from a dashboard in your browser.

:::note[What works today]
This is **Phase 1**. You can install the control server, sign in (with two-step sign-in if you want it), add servers and watch their CPU, memory, disk and network, invite people with roles, and see every change in Activity. Running apps, builds and backups arrive in the next phases.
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
