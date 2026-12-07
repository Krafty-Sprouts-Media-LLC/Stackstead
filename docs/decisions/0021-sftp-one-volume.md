# 0021: SFTP access to one volume

Date: 2026-12-06. Issue: #815. Drawing: `redesign/v7/views/tools7.js` (the Files tab's rail, the SFTP card). Built for 1.10.0 (release/1.10.0).

Status: proposed. The owner reads this before the code (security work).

## What it is for

Tools like FileZilla, an editor or a script can read and change the files of **one volume of one part**, and nothing else. An owner or admin turns it on for that volume; it is off by default, ends by itself after 7 days (as the drawing says), and can be turned off at once.

## The choices

### Where it runs

- On the server the part runs on, in a **container of its own for each volume that has SFTP on**: `stackstead-sftp-<id>`. The helper starts it from the server's desired state and removes it when SFTP is off. Nothing runs while SFTP is off.
- Image: `RsyncImage`, the one Files already uses. It is pinned by digest. Its entrypoint is replaced by the helper's own program, mounted read-only, run as `sftp`. Its own sshd is never started.
- The program is written in Go:
  - the SSH layer is `golang.org/x/crypto/ssh`, which is already a dependency;
  - the SFTP protocol is `github.com/pkg/sftp`, the usual Go SFTP library (BSD-2-Clause, new dependency). Only its request-server side and its client (in tests) are used.

### Port

- **Each server picks one port per volume: the lowest free port from 2222 to 2299.** A port another volume's SFTP uses, or that an app on the server publishes, is not free. The port is chosen when SFTP is turned on and kept while it is on. The card shows it.
- **Inside the container**, the program listens on 2222.
- **On the server**, Docker publishes the chosen port to it only while the container exists. Docker's own firewall rules open the port (its NAT and forwarding rules). They are made with the container and removed with it, so the port is open exactly while SFTP is on.
  - Stackstead adds no ufw, firewalld or nftables rule. ufw doesn't stop ports that Docker publishes, so none is needed.
  - A provider's firewall in front of the server (a security group) must allow the port. The card says so.

### What it runs as

- **The program runs as the owner of the volume's top folder (uid:gid).** The helper reads that owner from the volume on disk, so files are made with the same owner and rights the app already uses.
- If the top folder belongs to root, the program runs as uid 0, with no capabilities and the limits below (question 1).
- **Container limits:**
  - read-only root filesystem;
  - **all capabilities dropped** and `no-new-privileges`;
  - at most 64 processes, 128 MiB of memory and half a CPU.
- **Network:** a bridge network of its own, `stackstead-sftp`. No app is on it, so the container can't reach an app's containers by their network.
- **Mounts, and nothing else:**
  - the volume, at `/stackstead-volume`, read-only when the volume is read-only;
  - the helper's program, read-only;
  - its settings file, read-only.

### Nothing outside the volume

Three layers, each enough on its own for the cases tested:

1. **SSH:**
   - **Accepted:** only `session` channels, and in them only the `sftp` subsystem.
   - **Refused:** shell, exec, pty, env, X11 and agent forwarding, and port forwarding both ways (`direct-tcpip`, `tcpip-forward`). Any other channel or global request is refused too.
2. **SFTP paths:**
   - Every file operation goes through Go's `os.Root` opened at `/stackstead-volume`. `os.Root` refuses any path that leaves the folder, whether by `..` or through a symlink that points outside, including one made by the app itself.
   - **Creating links is refused,** symbolic or hard. A symlink already in the volume can be listed. It can be followed only when it stays inside.
3. **The container:** even if a path got past the first two layers, the container holds only the volume.

**Read-only:** a read-only volume is mounted read-only, and the program refuses every write before it reaches the file system.

**Appending is refused** (owner's decision, 2026-12-07). The SFTP server runs a handle's writes several at once, so appends that each write at the file's end would overwrite one another, and a resumed upload (`reput`, `put -a`) would arrive damaged with no error. The client is told: "resuming an upload is not supported here: upload the whole file again".

**The server's disk:** a write that would leave the volume's disk with less than 1 GiB free (`proto.FilesUploadMargin`, as the Files tab's uploads) is refused. This is checked when a file is opened for writing, on every write (against the bytes it writes, so a file made long and empty first is still checked as it is filled), and when setstat makes a file longer. The container's memory limit does not limit disk, and the disk is shared with every app on the server (owner's review of #1474).

### Sign-in

- **Off by default.** An owner or admin turns it on for one volume. The sign-in is made for it, never a person's own Stackstead sign-in, and is shown once.
  - **A key (the default):** Stackstead makes an Ed25519 key pair and gives the private key once, to download. Only the public key is kept.
  - **A password:** 24 random characters, shown once. Only its hash is kept (bcrypt).
- **User name:** `<part>-<volume>`, shown on the card.
- **Turning on again** makes a new sign-in; the old one stops working.
- **Server identity:** each volume's SFTP has its own Ed25519 host key, made by the control server and stored sealed. The card shows its fingerprint, so the first "unknown host" question in FileZilla can be checked.
- **What reaches the server:** the public key or password hash, and the host key. They travel in the helper's desired state, as an app's secrets do. The helper writes them to a settings file readable only by root and the container's user, and mounts it read-only. They are never in the container's environment or command line.
- **Limits:**
  - 3 sign-in tries per connection;
  - a 1-second pause after each wrong one;
  - at most 4 connections at once.

### Turning it off

- **Turn off:** removes the container at once, so every open session ends. The same happens:
  - after 7 days;
  - when the part or the volume is removed;
  - when the app moves to another server.
- **A server whose helper is too old** to know SFTP is refused with a sentence asking to update the helper.
- **The program ends itself** at the end of its 7 days, from its own settings, even if the helper never hears that SFTP was turned off (a control server that is down). Docker doesn't start it again; the helper starts it again only while it is listed and not ended.
- **The card says when it isn't running:** the helper reports each listed SFTP as running, or why not (a port another program holds), and the card shows it.

### Activity

- **Recorded in Activity:**
  - turning SFTP on and off, by whom, and when it ends by itself;
  - every sign-in, with the address it came from;
  - every file changed: upload or overwrite, folder made, rename, delete, folder removed, rights changed. Each entry gives the path, never the contents.
- **How it gets there:** the program writes one line per event. The helper follows those lines and sends them to the control server, which records them for the app's workspace.
- **Refused sign-ins** are recorded too, at most one entry a minute for each volume, with the count. A stranger's guessing can't flood Activity.

## Tests

- **A session can't leave the volume:**
  - `..` paths;
  - an absolute path;
  - a symlink in the volume to `/etc` and to a parent folder: reading, writing, listing and renaming through it are all refused;
  - making a symlink or a hard link is refused;
  - shell, exec and port forwarding are refused.
- **A read-only volume refuses** upload, mkdir, rename, delete and setstat.
- **Turning off ends sessions:**
  - the helper removes the container of a volume whose SFTP is no longer wanted;
  - the program closing ends an open client session.
- **A wrong key or password is refused,** and so is the right key with the wrong user.
- **Activity records** a sign-in and a change, and turning on and off. Refused sign-ins are grouped.

## Questions for review (each with the default that is built)

1. **A volume whose top folder belongs to root:** SFTP runs as uid 0 with every capability dropped. That is what the app itself writes as. Default: allowed. The other choice is to refuse SFTP for such a volume.
2. **7 days, then off by itself, as the drawing says.** Default: 7 days, fixed.
3. **Password sign-in is offered beside the key.** Default: offered, with the key first.
