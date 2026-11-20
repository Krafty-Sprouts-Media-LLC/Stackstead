---
title: Connect an AI
description: Let Claude Code, Cursor or another MCP client look at a workspace with a key, without changing anything or seeing secret values.
---

**What you will do:** turn MCP on for a workspace, make a key for yourself, add it to Claude Code or another client, and see what it can look at. The client only looks: nothing it asks changes anything.

## Before you start

- You are a **member** of the workspace. To turn MCP on or off for the workspace you need to be an **owner or admin**.
- The AI client you want to use supports MCP over streamable HTTP with a bearer token (Claude Code, Cursor and others).
- MCP must be on for the installation. It ships on; an instance admin can turn it off under **Settings, This installation**.

## Turn MCP on

Every workspace starts with MCP off. Members see *MCP is off in this workspace; ask an owner.* until an owner or admin turns it on.

1. Open **Settings, AI clients**.
2. Choose **Turn on for the workspace**.

**What you should see:** the page says **On in this workspace**, and you can make a key.

Owners and admins can choose **Turn off for the workspace** later. Every key in the workspace stops answering at its next call. The keys are kept, and work again when MCP is turned back on.

An instance admin who turns MCP off for the whole installation under **Settings, This installation** stops every workspace at once. The panel there is **AI clients on this installation**.

## Make a key

Any member makes a key for themself. It acts as that person, never with more rights, and only reaches `/mcp`.

1. On **Settings, AI clients**, find the **Make a key** form beside the calls.
2. Enter a **Name**, for example `Claude Code on my laptop`.
3. Under **Sees**, choose **All my projects** or **Chosen projects**. All my projects follows you: projects you gain later are included; projects you lose are not.
4. Optionally tick **Logs and deploy output**. It is off unless you tick it. Logs can hold what your apps print, cleaned of your known secrets.
5. Under **Ends**, choose **In 90 days**, **In 30 days**, **In a year**, or **When revoked**.
6. Choose **Make the key**.

**What you should see:** a **Key made** dialog, shown once. Copy the Claude Code line, or the key itself, before you close it. The key is not shown again.

Your keys are listed under **Your keys** (owners and admins see **Keys in this workspace**): what each sees, whether it can read logs, last used, when it ends, and **Revoke**.

## Add it to Claude Code

The dialog shows the exact line. It looks like this (your address and key will differ):

```sh
claude mcp add --transport http stackstead https://panel.example.com/mcp --header "Authorization: Bearer ss_m_…"
```

For other clients: use streamable HTTP at the control server's `/mcp` address, with the key as a bearer token in the `Authorization` header (`Authorization: Bearer <key>`).

## What the AI can and cannot see

The client only looks. Every tool reads; nothing changes settings, deploys, or data.

It can see what you can see in the dashboard for the projects the key allows: services and their state, metrics, deploys, alerts, settings (variable **names**, not values), servers those projects run on, uptime and backups. If the key has **Logs and deploy output**, it can also search logs and read deploy output.

It never sees secret values: passwords, keys, tokens, or variable values. A **viewer** never gets log tools, even if someone ticks logs on a viewer's key: viewers do not read logs.

A service outside the key's projects cannot be found. A personal or deploy token cannot reach `/mcp`; an MCP key cannot reach any other API route.

## Cleaning is best effort

Values Stackstead stores are never sent. Free text that leaves through a tool (log lines, deploy output, errors) is cleaned of the service's known secret values and common secret shapes, replaced with `[hidden]`. That cannot catch everything an app prints. The AI clients page says so.

## The call log

Every call is recorded: when, which key, what was looked at, and the result (**Answered**, **Refused** with a reason, or **Failed**). Arguments that could hold a secret and the answer text are not stored.

- Everyone sees **Your calls**.
- Owners and admins see **Recent calls** for everyone in the workspace.

Calls are kept for 90 days. A key may make 60 calls a minute and run two log searches at once; past that, calls are refused with *Too many calls: wait a minute.*

## Revoke a key or turn MCP off

- **Revoke** on a key's row: the AI client using it is refused from its next call. This cannot be undone; make a new key instead.
- **Turn off for the workspace** (owners and admins): every key in the workspace stops answering at its next call until MCP is turned on again.
- **AI clients on this installation** (instance admins): off means no AI client can connect to any workspace.

Revoking a key and turning MCP off are kept in Activity. The calls refused afterwards are in the call log.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| *MCP is off in this workspace; ask an owner.* | Every workspace starts off. | Ask an owner or admin to open **Settings, AI clients** and choose **Turn on for the workspace**. |
| *MCP is off for this Stackstead installation.* | No workspace can connect clients. | Ask an instance admin to turn it on under **Settings, This installation**. |
| *Refused: your role does not allow this: this key cannot read logs* | The key was made without **Logs and deploy output**. | Make a new key with that box ticked, if your role may read logs. |
| *Refused: Not found among what this key may see.* | The service is outside what the key sees. | Make a key that includes that project, or use **All my projects**. |
| The client is refused after **Revoke** or turning MCP off | Expected: the next call stops. | Make a new key, or turn MCP back on. |

More in [Troubleshooting](/troubleshooting/).
