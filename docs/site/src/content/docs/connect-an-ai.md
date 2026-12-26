---
title: Connect an AI
description: Let Claude, ChatGPT, Claude Code, Codex, Cursor or another MCP client look at a workspace and ask for changes, which you approve one by one.
---

**What you will do:** turn AI clients on for a workspace, connect one by signing in or with a key, choose what it may do, and approve or decline the changes it asks for. An AI never changes anything by itself.

## Before you start

- You are a **member** of the workspace. To turn AI clients on or off you need to be an **owner or admin**.
- The client supports MCP over streamable HTTP. Claude, ChatGPT, Claude Code, Codex, Cursor and VS Code do.
- For Claude and ChatGPT on the web, your control server must be reachable from the internet over HTTPS, at an address without a port.
- AI clients must be on for the installation. They are to begin with; an instance admin can turn them off under **Control server**, **Settings**.

## Turn AI clients on

Every workspace starts with AI clients off.

1. Open **AI** in the sidebar, then **Connect**.
2. Beside the address, choose **Turn on**.

**Turn off** stops every client at its next call. What is connected is kept, and works again when you turn it back on. The assistant inside Stackstead goes on.

## Connect a client

The **Address** is always on the page. It is your control server's address with `/mcp`.

1. On **AI**, **Connect**, choose your client. The page shows its steps, with the command or the file to copy.
2. Choose **Sign in**, or **Use a key** where the client takes one.

**Signing in:** the client opens Stackstead in your browser, which asks what it may do. Choose, then press **Connect**, and you go back to the client. A sign-in ends when it is not used for 90 days.

**With a key:** choose **Make a key**, give it a name, choose what it may do and when it ends, and copy it. The key is shown once. The address and the steps stay on the page.

For example, for Claude Code (your address will differ):

```sh
claude mcp add --transport http stackstead https://panel.example.com/mcp
```

## What it may do

For each client you choose:

- **Look, and ask to make changes**, or **Look only**.
- **All my apps**, or **Chosen apps**.
- Whether it may read logs. Known secrets are hidden first.

It acts as you, never with more rights than you have now. A viewer's AI only looks. Under **Connected** you see every client, with **Change** and **Disconnect**.

## Approve or decline a change

When an AI wants to change something, it waits for you on **AI**, **Waiting for you**, and in the bell. You are also told by the workspace's notifications. Each request shows:

- why, in the AI's own words;
- what changes, from what to what, worked out by Stackstead;
- what it means for your visitors, and how to undo it.

Choose **Approve** or **Decline**. You can say why you decline, and the AI reads it. A plan of several changes is approved once, as a whole. An approved change runs as you, with the same checks as if you had made it on the page, and **Activity** says who asked and who approved.

- **A secret:** the AI names it and you type the value. The AI never sees it.
- **A warning,** such as a restore over live data, must be ticked first.
- **Something changed since it asked:** Stackstead works the request out again and shows you the new one before it runs.
- **It fails:** what it had already changed is put back where that is possible, and the request says what stays.

Whoever may make a change on the page may approve it. A request nobody decides ends after a week.

## Choose what an AI may ask for

**AI**, **What it may do** lists every change, and each asks you first. An owner or admin can turn any of them off. Two are off to begin with: reading data in a database, and running a command inside an app.

No AI can ever delete an app, a database, a server or a backup, see a secret value, manage people, keys or connections, add a server, update Stackstead, or approve its own request.

## See what it did

**AI**, **What it did** lists every change an AI asked for and how it ended, with **Undo** where one button can take it back. **Everything it looked at too** adds each look: which client, what it looked at, and whether it was answered. What came back is never stored. Looks are kept for 90 days.

A client may make 60 calls a minute and run two log searches at once.

## What an AI can and cannot see

It sees what you see in the dashboard for the apps you chose: apps and their state, metrics, deploys, alerts, settings, servers, uptime and backups. Of variables it sees the **names**, never the values. A **viewer** does not read logs, so a viewer's AI does not either.

**Cleaning is best effort.** Values Stackstead stores as secrets are never sent. Text your apps print is cleaned of the known ones, shown as `[hidden]`. That cannot catch everything an app prints.

## If something is wrong

| What you see | Why | What to do |
| --- | --- | --- |
| *AI clients are off in this workspace.* | Every workspace starts off. | Ask an owner or admin to turn them on under **AI**, **Connect**. |
| *AI clients are off for this whole Stackstead.* | An instance admin turned them off. | Ask them to turn them on in the control server's settings. |
| *Stackstead does not know this AI client.* | The client was connected long ago, or to another Stackstead. | Remove the connection in the client, add it again, and sign in from there. |
| The client says it is not signed in | It was disconnected, ended, or its key is wrong. | Sign in again, or make a new key. |
| The client cannot change anything | It may only look. | Choose **Change** beside it under **Connected**. |
