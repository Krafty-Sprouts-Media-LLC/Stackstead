---
title: Move an app to another server
description: Move one environment of an app to another server through your backup storage, with a short read-only time, and what happens if the old server's read-only time ends after the switch.
---

**What you will do:** move one environment of an app (its parts, databases, volumes and addresses) from the server it runs on to another of your servers.

## Before you start

- Moves are for **owners**.
- Both servers must be connected, with helpers of 1.9.2 or later.
- You need a [backup storage](backups.md) that is not on the server the app leaves. The data travels through it.
- One environment moves at a time. While it moves, it is locked: no deploys, restores or other changes.

## How a move works

The move copies everything through your backup storage onto the new server and checks it there, as a restore test does, before anything switches. Your data is always whole in at least two places.

At the end there is a short **quiet time**: the old server's databases are read-only and parts with a volume are stopped, so nothing written is lost. The last changes are copied, the app switches to the new server, and the old server forwards the app's addresses to it for a while (at most 14 days), so visitors whose DNS still points at the old server reach the new one. Addresses whose DNS Stackstead keeps move to the new server by themselves.

The old server's copy (its volumes) is kept after the move until you remove it. Nothing is deleted by itself.

**Stop** ends a move that has not switched yet, at any step: the old server's quiet time ends and the new server's copies go. Nothing changes where the app runs.

## If the quiet time ends after the switch

Rarely, the old server's quiet time ends after the switch is written but before the old server confirms it: someone ran `stackstead-agent move end` on it, its helper no longer holds the quiet time, or a Redis part restarted. The old server may then have taken writes while the new one did too.

Stackstead does not guess. The app is stopped on both servers, the owners get the alert **Keep the copy on (the new server)**, and the move waits for you. Nothing is deleted on either server.

There is **one choice: keep the copy on the new server.** An owner keeps it by typing the app's name. The app then runs on the new server, and the old server's copy is kept, as after any move, until you remove it.

Why only that one: the old server's databases were read-only during the move, so the copy on the new server has all their data. At most a cache's or a session store's last writes (Redis, for example) are not in it. Staying on the old server after an interrupted switch is not offered yet.

While the move waits, there is nothing to do on the old server. Do not run `stackstead-agent move end` there; its own message says the same. If the old server's helper could not reach Stackstead before it heard that the move waits, it may still say to run `move end`: do not, and keep the copy in the dashboard instead.
