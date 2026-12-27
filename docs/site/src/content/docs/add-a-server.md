---
title: Add a server
description: Connect a server to Stackstead with one command, then watch its CPU, memory, disk and network.
---

**What you will do:** name the server in the dashboard, then run one command on it. A small helper is installed, connects out to the control server, and the server appears in your dashboard. You never open SSH to Stackstead or share a password.

## Before you start

- You are an **owner or admin** of the workspace. Developers and viewers do not see **Add server**.
- The server runs **Ubuntu 26.04 or 24.04, or Debian 13 or 12** with systemd, on x86_64 or aarch64.
- The server can reach the control server on ports **443** and **7443**. Nothing needs to be opened on the server itself.

## Steps

1. In the dashboard, choose **Create**, then **Server** (or open **Servers** and choose **Add a server**).
2. Under **Server details**, enter a **Server name**, for example `app-02`. Use lowercase letters, numbers and hyphens. The name is shown in the dashboard; the machine's own hostname is not changed.
3. Under **Run this on it, as root**, the page shows the install command as soon as the name is valid. You get a command like this:

   ```sh
   curl -fsSL https://49-12-188-31.sslip.io/install.sh | sudo sh -s -- --control https://49-12-188-31.sslip.io:7443 --join K7QM-4WZP --ca-sha256 9f2c41d7...
   ```

   Copy it with **Copy**. The join code in it works once and stops working after one hour.

4. On the server, run the command as root.

## What you should see

On the server:

```text
Bringing the system up to date (security fixes included)...
Security updates now install by themselves every night; the server is never restarted for them. (Skip this with --no-auto-updates.)
Downloading the Stackstead helper for amd64...
Joining the control server...
Connected. This server now appears in your dashboard.
```

The installer first brings the system up to date, keeping your existing configuration files, and turns on nightly security updates (Ubuntu's and Debian's own `unattended-upgrades`, security fixes only). It never restarts the server; when an update needs a restart, it says so. To leave automatic updates as they were, add `--no-auto-updates` after `sh -s --`.

In the dashboard, the page moves on by itself: it says *app-02 called in.*, and offers **Add its first app** and **Open app-02**. Within a minute the server page shows CPU, memory and disk use, with charts for the last hour up to the last 30 days.

Each server shows one of four states:

- **Online**: the helper checked in recently, and the numbers are live.
- **Reconnecting…**: the helper has been quiet for under 3 minutes, most likely a short pause on the network. The page says *Not reporting for a moment*, Docker and the proxy are greyed with the time they were last reported, and no alert is sent. It goes back to Online by itself.
- **Waiting for helper**: the server is known but its helper has not called in yet.
- **Offline**: the helper has stopped reporting. The page says since when, for example *Not reporting since 14:05 (12 minutes). Apps on it may still be running. Check that the server is on and can reach the control server.* While a server is offline the dashboard shows no numbers rather than zeros, and its charts leave a gap.

## Read a server's page

- **Memory allocation** shows what uses the server's memory now: each app, Stackstead itself (its helper, its web proxy, its builds and Docker; a helper older than 1.7.0 does not say), the system, what is kept free, and **Room** for new apps: the server's memory, less the most it really used in the last 7 days, less what is kept free for the system and builds. See [Memory: limits and room](make-your-app-ready.md#memory-limits-and-room).
- **Capacity planner** says how many copies of a size would still fit. It is an estimate, and it reserves nothing.
- **Hosted apps** shows each app's state, CPU, memory used / limit and its share of the server's memory, with its logs one press away. **Find an app** narrows the list.
- **Resource usage** shows its CPU, memory, disk and network now. Press one for its chart over the last hour, 24 hours or 7 days.
- **System details** says what the server is and what its helper reports: Docker, the proxy and the firewall. Under **Operating system** it says which system the server runs, and under it when security updates install: **Security updates at 04:10 your time** (the time of the next nightly run, in your time zone), **Security updates run by themselves** (on, but the time is not known or has passed), or **Security updates are off on this server**. Stackstead only looks: it never changes the server's settings. "On" is said only when `unattended-upgrade` is installed, apt's setting turns it on, and the systemd timer that runs it is enabled. Nothing is said when the helper cannot tell (a system that is not apt-based, or has no systemd), or when the helper is older than 1.7.0.
- To see what fills the disk, see [A server's disk](server-disk.md).

## Rename or remove a server

On the server page, open **Settings**:

- **Rename** (owners and admins): changes the name in the dashboard only.
- **Remove server** (owners only): type the server's name to confirm. Its helper can no longer connect, and the helper on the machine stops by itself. The machine itself is not deleted at your provider.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| `This join code was already used or has expired. Create a new one in Servers, Add server.` | Join codes work once, for one hour. | Choose **Add server** again for a new command. |
| `The control server's certificate does not match the join command. Copy the command again from Servers, Add server.` | The helper refused to connect, so nothing it sent could be intercepted. | Copy the whole command again; a part was probably cut off. |
| `Could not download the helper from … Check that this server can reach the control server, then run the command again.` | The server cannot reach the control server. | Check that the server can open the dashboard address, and that port 443 is open on the control server. |
| The dialog keeps saying **Waiting** | The helper has not connected. | Check that port **7443** is open on the control server, then look at the helper's log with `journalctl -u stackstead-agent -n 50`. |

More in [Troubleshooting](troubleshooting.md).
