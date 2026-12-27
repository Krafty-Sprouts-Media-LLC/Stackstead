---
title: Move from Dokploy
description: Move a Dokploy project onto a Stackstead server, service by service, with its data, checked on both sides before anything switches.
---

> **An app you can build from its repository?** Add it with [Add an app](add-an-app.md) and choose **Bring it from Dokploy**: the app is made the Stackstead way from its repository, and only its data moves from Dokploy.


**What you will do:** connect Stackstead to your Dokploy, choose a project and the Stackstead server it moves to, read the report of what comes over, copy everything while Dokploy keeps serving, then switch each service on its own and point your domains at the new server. Nothing is installed on the Dokploy server, and Dokploy keeps running untouched until you shut it down yourself.

## Before you start

- You are an **owner** of the workspace. Only owners move projects in.
- The Stackstead server the project moves to is joined (see [Add a server](add-a-server.md)) and is not the Dokploy server.
- You can run one command as root on each Dokploy server the project uses.
- You have a Dokploy API key: in Dokploy, **Settings, Profile, API**. Stackstead only reads with it, except to stop each service at its switch. Dokploy's keys can also change Dokploy, so you may make one just for the move. Stackstead keeps it encrypted and deletes it when the move ends.

## 1. Connect

Open **Dokploy migrations** (from **Add an app**, choose **Dokploy**), and choose **Start a move**. In the panel that opens, paste Dokploy's address and the API key and choose **Connect**, then choose the project and its destination server, and **Review project**.

The move has a page of its own. **Migration progress** beside it says which of the five steps you are on; you can leave and come back, and every move is listed under **Dokploy migrations**.

Stackstead then shows, for each Dokploy server the project uses, one line to run there as root. It adds a key that only your Stackstead server can use (it is limited to that server's address), for this move only, with no terminal and no forwarding. The line that removes it is shown beside it; Stackstead runs it for you when you finish.

After you add the line, choose **I added it: check**. Stackstead shows the identity (host key fingerprint) your server saw. Compare it by running this on the Dokploy server:

```bash
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
```

Confirm only if they match. If the identity ever changes during the move, the move stops and copies nothing.

## 2. Review the source

Stackstead reads the project and grades every item under **Source report**:

- **Comes over:** made in Stackstead as it is (an app, a Postgres or Redis database with its name, user and password, a volume).
- **With a note:** comes over with one thing to know, such as an app Dokploy builds with Nixpacks, which runs the image Dokploy last built until you switch it to Railpack.
- **Data needs a step:** MySQL, MariaDB, MongoDB and LibSQL come over as apps on the same image, their files copied with the database stopped at the switch. Stackstead backs them up as files, not as a dump.
- **Stays behind:** not copied, with the reason: unused volumes, Dokploy's own backup schedules, domain extras Stackstead does not have, schedules that run on the Dokploy server itself.

**Download report** gives it as plain text. It never holds a password or a variable's value.

Apps keep answering to their Dokploy names, so an app that connects to `postgres://shop:pw@shop-db-x8k2:5432/shop` works unchanged.

## 3. Copy

Choose **Make <project name> and copy**. Stackstead makes the project and its environments, staged, then copies each service's data straight from the Dokploy server to yours: databases first (Postgres by a dump, Redis by its saved file), then volumes and folders (a Compose stack's named volumes included), then the images Dokploy built. Only the services with a domain start, on temporary addresses, so you can try them; workers and scheduled jobs wait for their switch, so nothing runs twice. Dokploy still serves every visitor.

Each copy is counted on both sides (rows per table, newest row, files and their size), shown under **Verify the copy**, for information.

## 4. Switch

Under **Switch services**, choose **Choose what to switch** and tick the services. Switch an app together with its databases: Stackstead refuses to move an app ahead of the database it writes to. The confirmation says what stops and about how long, from the first copy's speed.

In order, Stackstead:

1. stops the temporary copy here;
2. stops the apps on Dokploy;
3. copies each database one last time and counts both sides, then stops it on Dokploy;
4. copies the files again (what the temporary copy wrote is replaced);
5. starts the services here, with their domains and schedules, only if the counts match.

If the counts differ, the service is not started and the page says what differs. It is stopped on both sides: **Start it on Dokploy again** brings the old one back, and it stays on Dokploy.

There is no switching back: where your domain points is your choice. Stackstead shows the exact records to set at your DNS host and checks them every minute. It changes Cloudflare records only if it made them itself. HTTPS starts once a name points to the new server.

## 5. Finish

When every service is switched or left on Dokploy, choose **Finish the move**. Stackstead removes its line from each Dokploy server and deletes the move's keys and the API key. If a line could not be removed, the page shows the command to run. Dokploy and everything on its servers are left as they are, with the switched services stopped: shut it down when you are sure. The move's report stays in Activity.

## Not yet

- Compose stacks are made and their named volumes are copied, each read from the Docker volume Dokploy made for it (found by its Compose labels, never by guessing its name). Stackstead does not switch a stack yet: switch it by hand, or leave it on Dokploy. A stack's bind folders and its anonymous volumes are not copied; copy them by hand.
- Registry logins are not made for you: add them in Settings, General, under Registry logins.
- An app that reaches a database in another Dokploy environment cannot reach it after the move: each Stackstead environment has its own network.
- Every environment moves to the one server you chose.
