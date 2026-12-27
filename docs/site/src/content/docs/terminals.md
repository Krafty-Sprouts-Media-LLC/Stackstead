---
title: Terminals
description: Open a shell inside a running part of an app, or on a server itself, see what is recorded, and switch terminals off for a server.
---

**What you will do:** open a terminal inside a running part of an app, or on a server itself, to look around or fix something by hand. Everything typed is recorded in Activity, and commands that cannot be undone are stopped first.

## Before you start

- An app's terminal needs the **developer** role or higher. Viewers cannot open one.
- A server's own terminal is for **owners** only.
- The server's helper must be from this version or later. A server whose helper has not updated yet says so on its **Terminal** tab. Helpers update themselves.
- A terminal opens only in the dashboard, signed in as yourself. Access tokens and AI clients cannot open one. An AI can ask to run one exact command inside an app, if an admin allows it; you see the command and approve it first ([Connect an AI](connect-an-ai.md)).

## Open an app's terminal

1. Open the app, then **Terminal**.
2. It opens in the first running part. To use another, choose it over the terminal, for example `web` or `orders-db`. A part that is not running cannot be chosen.
3. The terminal connects. Its first line says where it is, for example `A shell inside web (copy 1 of 2), as root.`

What you get depends on the part:

- **An app part** opens bash when the image has it, otherwise sh. It runs as the image's own user (its `USER`), or as root when the image names none. This is the same for every role.
- **A PostgreSQL part** opens `psql`, signed in as the app's database user.
- **A Redis part** opens `redis-cli`.
- An image with no shell at all (common for small images) says so. Logs and Explain still work.

Files you change in an app part go away at the next deploy, because each deploy starts from the image. A database keeps its data on a volume, so changes there stay.

## Open a server's terminal

1. Open **Servers**, then the server, then its **Terminal** tab.
2. Read the warning. This is the server itself, under every app on it, and what you do here goes around Stackstead.
3. The shell runs as the `stackstead-term` user. It can use Docker but has no sudo.

## What is recorded

Every line typed in every terminal is in **Activity**, with who typed it and where:

- **Each line as typed.** Backspace and clearing the line are applied first. A line brought back with the arrow keys is recorded as "(recalled line)" plus anything typed after it.
- **Each command bash ran.** In bash, Stackstead also records the command bash actually ran, so a recalled line shows in full.
- **Opening and ending a session**, with why it ended.

What is **never** recorded:

- **Output.** What the terminal prints is shown only to you.
- **What you type while the terminal hides it**, such as a password at a `sudo`, `passwd` or `psql` prompt. The whole line is left out.
- **Secret values.** Variables marked secret, and database passwords, are masked in every line. Common shapes such as `PASSWORD=...` are masked too.

In a full-screen program such as `vim` or `top`, only the line that started it is recorded.

If someone turns the bash hook off (for example with `trap - DEBUG` or `exec sh`), Activity says "Recording of the commands that ran stopped in this session; lines as typed are still recorded."

## Commands that are stopped first

Some commands cannot be undone. Stackstead stops them before they run and asks:

- Deleting `/`, a volume, the app's folder, or a folder above one of them (`rm -rf`, `find ... -delete`).
- On a server, deleting Docker's data (`/var/lib/docker`) or Stackstead's own folders (`/var/lib/stackstead`, `/etc/stackstead`).
- Wiping a disk or shutting the machine down: `mkfs`, `dd` to a device, `shutdown`, `reboot`, `halt`, `poweroff`.
- Removing containers or volumes with Docker: `docker rm`, `docker volume rm`, `docker system prune`, `docker compose down -v`.
- In SQL: `DROP DATABASE`, `DROP TABLE`, `DROP SCHEMA`, `TRUNCATE`, and `DELETE` or `UPDATE` with no `WHERE`.
- In Redis: `FLUSHALL`, `FLUSHDB`, `CONFIG SET dir`.

The box says what the command would do. Choose:

- **Leave it** to drop the line. Nothing ran.
- **Run it anyway** to run it once. This is recorded in Activity as "Ran after a warning in the terminal".

Who may choose **Run it anyway**:

| Where | Who |
|---|---|
| A production environment (the copy marked production, whatever its name) | Owners and admins. A developer sees "Only an owner or admin can run this on production." and can only leave it. |
| Any other environment | The person who opened the terminal. |
| A server's own terminal | Its owner (the only role that opens one). |

:::caution
This check is a guard against the common mistake, not a wall. It can be beaten: a script that deletes files, a variable (`rm -rf $DIR`), a relative path (`cd /; rm -rf *`), or switching the bash hook off. Activity still shows every line as it was typed, so you can see what happened.
:::

## Limits

- A terminal closes after **15 minutes without input**, and after **4 hours** in any case. Open a new one to keep going.
- Each person can have **3 terminals** open at once.
- A terminal does not survive a reload. After one, the page says "The session ended when the page closed. Open a new one."
- A session ends at once when your access changes (you are removed, or your role is lowered), when the server's helper goes away, or when terminals are switched off for the server.

## Switch terminals off for a server

Owners can switch terminals off for a server, for example while something sensitive runs on it.

1. Open **Servers**, the server, then **Settings**, **Security**.
2. Turn off **Terminals on this server**.

Off closes the server's terminal and every app's terminal on it, for everyone, owners too. New ones are refused with who switched them off and when, for example "Terminals are off for apps-01 (owner@example.com, 26 Nov 2026 08:00 UTC)." Turn the line on again to allow them. Both changes are recorded in Activity.

## Copy and paste

| To | Do |
|---|---|
| Copy | Select text. Or Ctrl+Shift+C (Cmd+C on a Mac). Ctrl+C copies when text is selected, and interrupts the command otherwise. |
| Paste | Ctrl+V or Ctrl+Shift+V (Cmd+V on a Mac). |
| More | Right-click for **Copy**, **Paste** and **Select all**. |
| Find | Ctrl+Shift+F. |

Before pasting more than 5 lines, or a line that would be stopped, Stackstead asks first. Each line of a paste runs as it arrives.

Links in the output can be clicked. The terminal fits its box when the window changes size.

## If something goes wrong

- **"Update this server's helper to use terminals."** The server's helper is from before terminals. Helpers update themselves. Check the server's page in **Servers**.
- **"apps-01 is not connected."** The server's helper is not connected. Nothing changed on the server. Check it in **Servers**.
- **"Nothing is running, so there is nothing to open a shell in."** Start or deploy the app first.
- **"You already have 3 terminals open."** End one with **End**, then open the new one.
