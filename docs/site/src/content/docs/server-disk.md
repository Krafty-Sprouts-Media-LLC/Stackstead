---
title: A server's disk
description: See what fills a server's disk, clear old images with one asked-first step, and review the volumes nothing uses.
---

**What you will do:** see what fills a server's disk, and free the space that old images and builds take, without touching any app's data.

## Before you start

- Anyone who can open the server can see its disk. **Clear** is for **owners and admins**.
- The server's helper must be 1.6.1 or later.

## What fills the disk

Open the server's Overview and look at **Disk space**. When the disk is 80% full or more, **Review clean-up** at the top of the page takes you there. It shows a ring for the whole disk, with what is free in the middle, and each group with its size:

- **Apps' data**: your apps' volumes and databases. The largest apps are named under the ring; **See each app** lists every one with what takes the room, and what deleted or moved apps left.
- **Images kept for rolling back**: for each part built from Git, the version before the live one, so rolling back to it is quick. Older versions, and older registry images, are downloaded or rebuilt when a rollback needs them. The images running now count here too.
- **Old images nothing uses**: images no part runs and no rollback needs. The image of a deploy that failed is removed by itself a day after its download.
- **Volumes nothing uses**: volumes no container mounts and nothing Stackstead keeps names. Owners and admins see this group.
- **What other software left**: Docker's other leftovers.
- **Build cache**.
- **Backups waiting to upload**.
- **System**: the operating system's and other programs' own files. An older helper does not measure them, and the line then says **System, and what is not measured**.
- **Not accounted for**: shown when more than 1 GB is used that no file explains. Most often a program still holds open a file that was deleted; restarting that program gives the space back.

The page shows the last measure at once and says when it was. When that is over 10 minutes old, it measures again behind it ("Measuring again…"). The first measure of a server with much data can take some minutes. Each server is also measured once a day.

## What grew

From the daily measures, **See each app** says how much each app and each of its volumes grew this week, for example "+40 GB this week". An app's **Metrics** page has the same for that app alone, under **Disk**, with a chart of the last 30 days.

**Files outside its volumes** is what a part wrote inside its container. The next deploy throws it away. If the files matter, give their folder a volume in the app's settings. From 5 GB on, an [alert](alerts-and-uptime.md) says so.

## Clear

When something can be cleared, **Disk space** shows **Clear** and how much it frees (for example **Clear 4.2 GB of unused images**).

1. Choose **Clear**. A dialog lists exactly what will be removed and asks first.
2. Confirm. The button reads **Clearing…** while it works.
3. When it is done, the page says it cleared old images on the server. Activity lists what was removed.

**Older images of your apps.** When the server holds older versions of images your apps run that Stackstead has no record of downloading, a line says how many. **See them** lists them and asks before removing them: most were left by deploys that failed, but other software on the server may have brought one, and would then download it again.

What Clear never does: it removes **images only**. It never removes a volume, a database, a backup or an image an app or a rollback uses. The page says that data and the images kept for rolling back were not touched.

If it says "It takes longer than usual", the clear is still going: Activity says what was removed once it is done. If something was kept, Activity says why: a deploy started using it, or it could not be removed.

## Volumes nothing uses

Under the bar, owners and admins see one line such as "12 volumes nothing uses, 4.3 GB. Review". These are often left behind by an image that keeps a folder (a `VOLUME` line) when nothing named it, or by other software such as Dokploy or Docker Compose.

A volume is listed only when no container mounts it, no Swarm service names it, it is not one Stackstead uses, and no part, backup, restore point, restore or database upgrade names it. If Stackstead cannot check any of that, it lists nothing.

What a deleted app left, or an app that moved to another server, is listed too, with the app's name and the day it was deleted (apps deleted before 3.3.3 may have no name). Its backups in your storage are not touched. While a move can still go back, its volumes are not listed.

1. Choose **Review**. The panel lists them largest first, with each one's size, what it seems to hold, when it was made and when it last changed, and its labels.
2. For each, choose **Keep** to take it off the list for good (undo it from **Kept**), or tick it to remove it.
3. Choose **Remove**. The button says how many volumes and how much space, for example "Remove 3 volumes, 2.1 GB". A dialog names each volume and its size. For a volume of another tool's app (a Compose project or a Swarm stack) it names the app too, and says that the app is stopped and its data goes with the volume, or that nothing on this server uses it now.
4. Confirm. Right before each volume goes, the control server and then the server's helper check again that nothing uses it and that it has not grown. Activity says what was removed, and why any was kept.

Removing a volume deletes its data for good. Nothing is removed on a schedule, and removing needs the server's helper to be connected.

**Held back** lists what cannot be removed yet, and why: a container, a restore or a database upgrade still uses it, or it may be a stopped part's data. A volume made while a part that is now stopped existed may be that part's data. It leaves that group once the part is deployed again or deleted for good.

**On a Swarm worker** (or a Swarm whose services cannot be read) nothing is offered: the panel says why, and the bar shows **Volumes nothing mounts** instead.

## Folders an image keeps

Many images (PostgreSQL, MySQL, Redis and others) keep a folder with a `VOLUME` line. A part's settings list each such folder that none of its volumes covers: "The image keeps `/data`".

- **Keep it** (the default) gives the folder a volume of its own, reused by every deploy and backed up with the others. Every copy would write the same folder, so the part runs one copy at a time, and running two or more copies is refused.
- **Don't keep** starts the folder empty in each new copy, and its volume is removed with the old copy.

If the part already ran on this server, its data may already be in an unnamed volume. The deploy finds it and keeps using it. When it cannot tell which volume holds the data, the deploy stops before it makes anything and asks: answer **Which volume holds /data?** in the part's settings, then deploy again.

## If a disk fills anyway

A full disk stops deploys and backups. [Alerts](alerts-and-uptime.md) warns before that. If **Clear** frees too little, look at **Volumes nothing uses**; otherwise the big groups are your apps' own data (shrink or move it) or build cache.
