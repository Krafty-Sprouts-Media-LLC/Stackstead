---
title: A server's disk
description: See what fills a server's disk, and clear what nothing uses with one asked-first step that never touches your data.
---

**What you will do:** see what fills a server's disk, and free the space that old images and builds take, without touching any app's data.

## Before you start

- Anyone who can open the server can see its disk. **Clear** is for **owners and admins**.
- The server's helper must be 1.6.1 or later.

## What fills the disk

Open the server's Overview and look for **What fills the disk**, beside the main column. It shows one bar for the whole disk and a line for each group, with its size and how much is **Free**:

- **Apps' data**: your apps' volumes and databases.
- **Images kept for rolling back**: the older versions Stackstead keeps so a rollback is quick.
- **Old images nothing uses**: images no part runs and no rollback needs.
- **What other software left**: Docker's other leftovers.
- **Build cache**.
- **Backups waiting to upload**.
- **System**: the operating system and everything else.

While it measures, the page says "Measuring the disk…". It looks again every few minutes.

## Clear

When something can be cleared, the page shows **Clear** and how much it frees (for example **Clear 4.2 GB**).

1. Choose **Clear**. A dialog lists exactly what will be removed and asks first.
2. Confirm. The button reads **Clearing…** while it works.
3. When it is done, the page says it cleared old images on the server. Activity lists what was removed.

What Clear never does: it removes **images only**. It never removes a volume, a database, a backup or an image an app or a rollback uses. The page says that data and the images kept for rolling back were not touched.

If it says "It takes longer than usual", the clear is still going: Activity says what was removed once it is done. If something was kept, Activity says why: a deploy started using it, or it could not be removed.

## If a disk fills anyway

A full disk stops deploys and backups. [Alerts](/alerts-and-uptime/) warns before that. If **Clear** frees too little, the big groups are your apps' own data (shrink or move it) or build cache.
