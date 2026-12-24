---
title: Prove it before you move your business
description: A step-by-step rehearsal, on your own servers, that your sites come back from their backups and that Stackstead itself can be rebuilt. Do it once before you move anything that earns money.
---

Stackstead tests your backups by itself every week. This page is different: **you** watch your own sites come back. Do it once before you move anything that earns money, then again every few months.

**Time:** about an afternoon (3 to 4 hours), mostly waiting.
**Cost:** two small spare servers for a few hours (about €1 at Hetzner). Delete them at the end.
**What you prove:**

1. A site's data comes back from its backup, and you can undo it.
2. A site comes back on a new server when its server is lost.
3. Stackstead itself can be rebuilt when its own server is lost.

Tick each step as you go. If something does not happen as written, **stop**, take a screenshot, and report it. Do not move your business until every step passed.

## Before you start

- [ ] **Use a test site, not a real one.** For example a StacksteadPress site at a spare address (`test.yourdomain.com`), with a few posts and an uploaded image. Write down one post's title and the image's name: you will look for them later.
- [ ] **Backups are on.** Open the site's app, then **Backups**. It says **Covered**, and it has at least one backup from today. If not, choose **Back up now** and wait until it says **Succeeded**.
- [ ] **Stackstead's own backup is on.** **Settings, This installation, Stackstead's own backup** says **Covered**.
- [ ] **You have the platform recovery kit and the storage keys** somewhere other than Stackstead, such as your password manager ([Rebuild the control server, Get ready now](/rebuild-control-server/#get-ready-now)).
- [ ] **Your servers' helpers are on the newest version.** **Servers** shows no "update the helper" note.

## Part 1: a site's data comes back, and you can undo it

Here you break the test site on purpose, then bring it back.

1. [ ] **Break it.** In the test site's WordPress admin, delete the post you wrote down and the image. Check that they are gone from the site.
2. [ ] **Open the backup.** In Stackstead open the site's app, then **Backups**. Under **Moments you can go back to**, choose **Restore** on the backup from before you deleted them.
3. [ ] **Restore into a test copy.** Tick everything, and choose **Restore into a test copy**. Wait until it says **Ready to look at**. This takes a few minutes. Your live site is not touched.
4. [ ] **Look at the copy.** Note the password shown, as it is shown only once. Open the copy's address, and sign in with the user name `restore` and that password. **The post and the image are there.**
5. [ ] **Read the Checks.** Every line is green: the app started and the database restored, with its tables.
6. [ ] **Apply it.** Choose **Apply**. Wait until it says **Applied**. Open your live test site: **the post and the image are back.**
7. [ ] **Undo it.** On the same restore page choose **Undo**. When it is done, the live site is as it was before the restore: the post is gone again.
8. [ ] **Apply again**, by restoring once more as in steps 2 to 6, so the test site is whole for Part 2.

**Passed if:** the copy had your data, Apply brought it back, and Undo took it away again.

## Part 2: a site comes back when its server is lost

Here you pretend the test site's server died.

**Before you start this part:** put the test site on a spare server of its own, so nothing real is on it.
- If it is not on one, add a small spare server (**Servers, Add a server**).
- Move the test site to it (open the app, then its menu at the top, **Move to another server**), and wait until the move ends.
- Then take a fresh backup (**Back up now**) and wait for **Succeeded**.

1. [ ] **Write down the site's settings that are secret**: its database password and any keys in its variables (**its app, Variables**). In this test they come back by name only, so you will type them again.
2. [ ] **Kill the server.** In your provider's console (Hetzner), **delete** the spare server. Within a few minutes Stackstead's **Servers** shows it **Offline**, and you get an alert.
3. [ ] **Remove the dead server from Stackstead**: **Servers**, the dead server, **Settings**, **Remove server**, and type its name. Removing a server is for owners.
4. [ ] **Delete the test site's app, keeping its backups**: its app, **Settings**, **Stop or delete**, **Delete**, and keep **Keep its backups for 30 days** chosen.
5. [ ] **Bring it back on another server.** Open **Backups, Deleted apps**, then the test site, and choose **Restore into a new app**. Choose a server that is alive and give the new app a name. Wait until it says it is done.
6. [ ] **Set the secrets again.** Open the new app's **Variables**. Every secret is listed by name with no value. Type in each value you wrote down in step 1, then **Deploy**.
7. [ ] **Point the address at it.** Add `test.yourdomain.com` to the new app (**Domains**). If Stackstead does not keep that address's DNS, point its A record at the new server.
8. [ ] **Look at the site.** It loads, with your post and your image.

**Passed if:** the site is whole on the new server.

**Why this part has hand steps:** the secret values and the address do not come back by themselves today. A proper "server lost: bring its apps back somewhere else" button is planned ([#1565](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1565)). Until it exists, this is the way, and it is worth rehearsing once so it is not new on a bad day.

## Part 3: Stackstead itself comes back

Here you rebuild Stackstead on a spare server without touching your real one. Stackstead calls this a **rehearsal**.

1. [ ] **Make a spare server** with nothing on it: Ubuntu 24.04 or 26.04, or Debian 12 or 13.
2. [ ] **Follow [Rebuild the control server, Rehearse it](/rebuild-control-server/#rehearse-it)** exactly. It asks for the storage keys from your password manager.
3. [ ] **Read the report.** It ends with **Passed**. Keep it: it is in `/var/lib/stackstead-rehearsal/` on the spare server. Copy it to your computer before the next step.
4. [ ] **Delete the spare server** in your provider's console. Your restored backup was on it.

**Passed if:** the report says **Passed**, and your real Stackstead never noticed.

## When every part passed

- Delete the spare servers you made, and the test site if you no longer need it.
- Start with **small sites** for two or three weeks. Watch **Backups** turn **Covered** for each, and the weekly **Restore tests** pass.
- Then move the sites that earn money, one at a time, each with a fresh backup before its move.
- Do this rehearsal again every few months, and after any big Stackstead update.
