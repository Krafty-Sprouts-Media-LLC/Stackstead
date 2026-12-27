---
title: Notifications
description: Get told by email or Telegram when something breaks, once when it starts, at most once a day while it lasts, and once when it is back.
---

**What you will do:** add an email or Telegram channel to a workspace, send it a test message, and see what it tells you.

## What reaches you

Every alert: a site down, an app erroring, slow, crashing or stopped, a server not reporting or filling up, a failed deploy or scheduled run, a missed check-in, a certificate ending, and backups that fail, are late or fill a storage. See [Alerts and uptime](alerts-and-uptime.md) for each rule.

Each problem is sent once when it starts, then at most once a day while it lasts, and once more when it is fixed, saying how long it lasted. Every message says what happened, whether it matters, what to do, and the technical detail, with a link. The same problems always show in the bell, on **Alerts** and on **Overview**, with or without a channel.

## Before you start

- You are an **owner or admin** of the workspace.
- For email: your mail provider's SMTP details (server, port, encryption, login and password). ZeptoMail, Resend, Postmark, Amazon SES, Mailgun or any SMTP server works. A workspace's channel must use the provider's public address.
- For Telegram: a bot made with BotFather (its token), added to the chat or group you want, and that chat's ID (a group's starts with `-100`).

## Steps

1. Open **Settings**, then **Notifications**.
2. Choose **Add email** or **Add Telegram**.
3. Fill in the details. A password or bot token is stored sealed and never shown again.
4. Choose **Save and send a test**.

## What you should see

- The test message arrives in your inbox or chat.
- The channel shows **On**. A channel is used only after its test message has arrived.

If it shows **Off until a test arrives**, the reason is shown under it. Put it right and choose **Send test**.

## When something goes wrong

- **"Not delivering"**: the last three messages could not be sent. The reason is shown. Messages wait and are tried again for some hours, so nothing is lost in a short outage.
- **"That mail server's address is not allowed"**: a workspace's channel cannot use a private or local address. Use your provider's public SMTP address.
- **"A login needs an encrypted connection"**: choose STARTTLS (usually port 587) or TLS (usually port 465).
- **Telegram says "chat not found"**: add the bot to the chat first, and check the chat ID.

## Stackstead's own backup

Instance admins add channels for the installation itself in **Settings**, **This installation**. They hear when Stackstead's own hourly backup fails. See [Backups](backups.md).
