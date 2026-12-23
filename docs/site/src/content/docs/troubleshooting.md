---
title: Troubleshooting
description: Messages you may see in Stackstead, what they mean, and what to do.
---

Each entry says what happened, whether it matters, and what to do.

## Lost the setup link

**What happened:** the one-time link from the installer is gone, and nobody has set up the control server yet.

**Does it matter:** nobody can sign in until setup is done. The link still works if it was never used.

**What to do:** on the control server, print it again:

```sh
sudo sh -c 'set -a; . /etc/stackstead/brain.env; stackstead-brain setup-link'
```

Do not run the installer again: it stops with *Stackstead is already installed on this server*. If the setup page says **Setup is already done**, someone finished setup already; sign in with that account.

## The browser warns that the connection is not private

**What happened:** the dashboard is using its private certificate, because the free Let's Encrypt certificate could not be issued yet. The installer said: *Could not get a free HTTPS certificate yet (port 80 seems blocked).*

**Does it matter:** the connection is still encrypted, but your browser cannot check who it is talking to until the free certificate arrives.

**What to do:** open ports **80 and 443** to the internet in your provider's firewall. Stackstead keeps trying on its own; the warning goes away once the free certificate is issued.

## Visitors cannot reach a server

**What happened:** every 5 minutes, and right after a helper connects, the control server checks each server from outside: it connects to ports 80 and 443 and asks the web proxy for a page on port 80. Two failures in a row, 30 seconds apart, open the alert *Visitors cannot reach ss1 on ports 80 and 443*. The server's page and each app on it say **Running, but visitors cannot reach it**.

**Does it matter:** the apps keep running and nothing is lost, but nobody can open their addresses, and new https certificates cannot be issued. When no app on the server has an address yet, the alert waits for the morning (Tell me today); otherwise it wakes you.

**What to do,** in this order (the alert names the likely one):
1. **Your provider's firewall.** In your provider's control panel, allow incoming TCP 80 and 443 (and UDP 443) to the server.
2. **The server's own firewall.** Stackstead opens ufw itself (below). Another firewall (firewalld, nftables) needs 80 and 443 allowed there.
3. **Stackstead's web proxy.** If it is not running, the server's page offers **Restart it**. Activity says how the restart went.

A server Stackstead knows only by a private address (the helper reaches the control server over a private network) is not checked.

## The server's own firewall

Some providers switch on the server's own firewall (ufw) with only SSH allowed, so visitors cannot reach your apps even though they run.

**What Stackstead does:** when the helper starts on a server (after joining, and after each update), and ufw is on, it adds three rules: **80/tcp**, **443/tcp** and **443/udp**. It adds only those that are missing, and Activity on the server says which. It never turns ufw off, never removes or changes another rule, and never touches SSH's rule.

**Another firewall** (firewalld, or nftables rules of your own) is left exactly as it is. If it closes ports 80 and 443, open them there yourself; Stackstead does not change it.

## Signing in

| What you see | Does it matter | What to do |
|---|---|---|
| *That email and password don't match. Check for typos, or ask your workspace owner to reset access.* | The email or password is wrong. Stackstead does not say which, so nobody can find out which emails have accounts. | Check both. If you forgot the password, use **Forgot your password?** on Sign in when it is there, or ask an instance admin for a password link. |
| *Too many attempts. Wait 15 minutes, then try again.* | Sign-in is paused for this email to stop password guessing. | Wait 15 minutes. Addresses you signed in from before are not blocked by guesses made from elsewhere. |
| *That code didn't match. Check the time on your phone and try the newest code.* | Two-step codes change every 30 seconds and depend on your phone's clock. | Use the code showing now, and make sure your phone sets its time automatically. |
| Lost the phone with your authenticator app | You cannot finish signing in. | An instance admin resets your two-step sign-in in **Settings, People**. |

## A server shows Reconnecting…

**What happened:** its helper has been quiet for under 3 minutes: *Not reporting for a moment*. This is usually a short pause on the network. Apps on it keep running, no alert is sent, and Docker and the proxy are greyed with the time they were last reported.

**What to do:** nothing, at first. If it is still there after 3 minutes it becomes Offline; see below.

## A server shows Offline

**What happened:** its helper stopped reporting. The server page says since when: *Not reporting since 14:05 (12 minutes). Apps on it may still be running. Check that the server is on and can reach the control server.*

**Does it matter:** the dashboard cannot see the server, so it shows no numbers rather than guessing. Apps on it may well still be running.

**What to do:**

1. Check that the machine is on, at your provider.
2. On the server, check the helper: `systemctl status stackstead-agent`, and its log with `journalctl -u stackstead-agent -n 50`.
3. Check that the server can reach the control server on port **7443**.

The helper reconnects by itself as soon as it can, and the server turns Online again.

## Stackstead's own logs

Stackstead's own side has a log too, in the dashboard, so you need no SSH for it:

- **The control server's log**: the control server's page, **Logs**. Instance admins only.
- **A server's helper log**: that server's page, **Logs**. Admins and owners of the workspace. The helper keeps it on its server, so it shows only while the helper is connected; when it is not, use `journalctl -u stackstead-agent -n 50` on the server.

Both work like an app's logs: **Find in log**, **Live**, the lines around one, and a download button to copy what is shown or save it as text or a table. Each keeps 14 days, and secrets are replaced with `[hidden]` before a line leaves the control server.

## The control server is not answering

The dashboard shows **The control server is not answering** with **Try again**, or the address does not open at all.

On the control server:

```sh
systemctl status stackstead-brain
journalctl -u stackstead-brain -n 50
```

The last lines of the log say what went wrong. Its settings are in `/etc/stackstead/brain.env` and its data in `/var/lib/stackstead`.

## Where things live

| On the control server | |
|---|---|
| Service | `stackstead-brain` |
| Settings | `/etc/stackstead/brain.env` |
| Data | `/var/lib/stackstead` |
| Database | PostgreSQL 18, database `stackstead` |

| On each server | |
|---|---|
| Service | `stackstead-agent` |
| Data | `/var/lib/stackstead-agent` |
