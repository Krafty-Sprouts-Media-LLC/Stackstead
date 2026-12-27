---
title: Rebuild the control server
description: If the server running Stackstead's control server is lost, rebuild it on a new server from Stackstead's own backup and its recovery kit. Your apps keep running meanwhile.
---

**What you will do:** get ready now, so a lost control server can be rebuilt; and, if it happens, rebuild it on a new server in one command.

## What keeps running when the control server is lost

Your apps keep running. Each server's helper keeps what it was told to run, its web proxy keeps serving your sites with their certificates, and it keeps trying to reach the control server.

What stops until the control server is back: the dashboard, deploys, and the backups it schedules.

## Get ready now

Three things decide whether a rebuild works. **Settings, This installation** warns you when one is missing.

1. **Your own domain for the dashboard.** Your servers find the control server by its address. An address made from the server's IP (like `49-12-188-31.sslip.io`) is gone with that IP. A rebuilt control server gets a new IP, so every server would have to be joined again. With your own domain, you move its DNS record to the new server and the servers follow by themselves. Set it under **Settings, Control server**.
2. **Stackstead's own backup.** Every hour it backs up its database and its data folder to a storage you choose. Set it under **Settings, Stackstead's own backup**, and check that it says **Covered**.
3. **The platform recovery kit, kept somewhere else.** Under **Stackstead's own backup**, choose **Get the platform recovery kit** and save the file in your password manager or another safe place, never only on the control server. Also keep the backup storage's access key ID and secret key somewhere safe: the kit doesn't hold them.

## Rebuild

You need: a new server (Ubuntu 26.04 or 24.04, Debian 13 or 12), the recovery kit file, and the storage's access key ID and secret key.

1. **If you use your own domain, point it at the new server.** Change the domain's A record to the new server's IP. Do it first: the new control server gets its certificate for that name.
2. **Copy the release and the kit to the new server.** On your computer, in the repository folder, `make release` puts the files in `dist/release` (see [Install the control server](install-control-server.md)). Copy that folder and the kit to the new server, for example to `/root/release` and `/root/kit.txt`.
3. **On the new server, run the installer with the kit:**

   ```sh
   sudo sh /root/release/install-control.sh --from /root/release --restore-from /root/kit.txt --domain panel.example.com
   ```

   Leave out `--domain` if you didn't use your own domain. Use the same release as the lost control server, or a newer one. Run it in a terminal on the server: it asks for the storage's access key ID, secret key and, if the storage needs one, its region; the secret isn't shown as you type or kept in your shell's history.

   It installs everything a new control server needs, then puts back the newest hourly backup: the database and the data folder from the same hour. It checks the kit's master key against the backup's before it touches the database, and loads the database all at once or not at all.

   To put back an earlier backup, add `--at "2026-11-29 14:00"` (UTC).

4. **Sign in as before**, at the new server's address. Your account, workspaces, apps, servers and settings are back as they were at that backup. The installer says the lost server's address and this one's.
5. **Check your servers.** With your own domain, each server reconnects by itself within a few minutes of the DNS change: **Servers** shows them online again. Without one, join each server again (**Servers, Add a server**).
6. **Delete the kit file from the new server** once you're done: `rm /root/kit.txt`.

7. **Turn Stackstead's own backup back on.** A rebuilt control server starts with it off, so a rehearsal never writes into your real backup history. Once you're sure this is now your control server, open **Settings, Stackstead's own backup** and choose the same storage again. Then get a new recovery kit and keep it, as before.

8. **Send GitHub's pushes here.** If the new control server has another address, GitHub still sends the app's pushes to the old one. **Settings, GitHub** says where they go; once you're sure this is now your control server, choose **Send pushes here** (it asks for your password again). A rehearsal never does this by itself. See [your GitHub app after a move or rebuild](build-from-git.md#your-github-app-after-a-move-or-rebuild).

Anything done after that backup, up to an hour, is not on the rebuilt control server. A deploy made in that time is still running on its server; deploy it again to see it in the dashboard.

## If the rebuild stops

The installer says why and starts nothing. Common reasons:

- **"is not a Stackstead recovery kit"**: the file isn't the kit. Get it again from a copy you saved.
- **"could not list the backups"**: the storage's keys are wrong, or the storage can't be reached from this server.
- **"has no data folder backup from the same hour"**: the newest backup was cut short. Pick an earlier one with `--at`.
- **"the restored master key is not the kit's"**: the kit belongs to another installation, or to an older master key. Nothing was put in the database.

To try again on the same server, remove what the first try made: `/etc/stackstead/brain.env`, the data folder `/var/lib/stackstead`, then the database and its user (`sudo -u postgres dropdb stackstead; sudo -u postgres dropuser stackstead`). Then run the installer again.

It can also wait quietly for a while at "Reading the backups": the lost server may have left a lock on the backups, and restic waits until it counts as stale.

## Rehearse it

A rebuild you've never tried is a guess. Rehearse it on a spare server (any small one running a supported system, with nothing else on it): it rebuilds from your backup there, checks the copy, writes a report and removes the copy again. Nothing outside the spare server changes while it runs: your real control server and your servers aren't contacted, no DNS record, email, alert, webhook or deploy is sent, and your backups are only read, never written.

Copy the release and the kit to the spare server as for a rebuild, using the release that made your newest backup (the version in **Settings**; the installer stops and names the right one if it differs), then run:

```sh
sudo sh /root/release/install-control.sh --from /root/release --rehearse-from /root/kit.txt
```

It asks for the storage's keys as the rebuild does. Then it:

1. checks that the release is the one that made the newest backup (a backup made before 1.7.0 doesn't say, and is rehearsed with the release you copied);
2. puts back the database and the data folder, and checks the kit's master key against the backup's;
3. brings the database up to date, without starting the control server;
4. checks the copy: how many workspaces, apps, parts, variables, servers, backup storages, policies and restore points it holds; that every secret opens with the restored key; that each workspace's backup storage answers and holds its restore points;
5. prints the report, keeps it in `/var/lib/stackstead-rehearsal/`, and removes the copy: its database, `/var/lib/stackstead`, the settings file and the program. PostgreSQL stays installed.

The report ends with **Passed**, or **Failed** and how many checks failed, and says how long each step took. Keep it. A restore point the backup recorded but the storage no longer holds is named in the report: keep rules remove points every day, so that alone doesn't fail the check. A missing point kept for good does, and so does a storage that holds none of them.

However it ends (passed, failed, Ctrl-C or a dropped connection), the installer removes what it set up and shreds the kit on the spare server (a kit reached through a link, or on a USB stick or another disk, is left, as it may be your own copy), so keep your own copy elsewhere. Then **delete the spare server** (or wipe its disk): the restored backup was on it. If the machine was switched off part way, remove what is left with `install-control.sh --remove-rehearsal`. It only works on a machine that holds a rehearsal, never on a control server.

Never run `stackstead-brain rehearse` on your control server: it refuses there and changes nothing.
