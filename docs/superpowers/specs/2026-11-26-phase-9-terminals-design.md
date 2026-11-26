# Phase 9, piece 1: terminals

Status: approved by the owner, 2026-11-26.
Drawing: `redesign/compare-phase9-terminal-v1.html` (owner's verdict 2026-11-26: "proposed"). Base drawing: `redesign/v6` (`views/apps.js` tabTerminal, `views/servers.js` srvTerminal).
References: the terminal study in `redesign/README.md` ("What the references do for a service's logs, metrics and terminal", 2026-11-10, every reference; ServerOS set against it later).
Parent spec: `docs/superpowers/specs/2026-11-05-stackstead-platform-design.md`, section 5.11 and phase 9 in section 11.

## 1. Why

The owner asked for a built-in terminal from the start: developers want everything visible, and a terminal is how they look inside a running part or a server when something is wrong. Today both Terminal tabs exist in the dashboard and say "coming soon".

The references' terminals are thin on safety (a role, sometimes a time limit). Stackstead's is the same size on screen as v6 draws it, and safer underneath: everything typed is recorded, dangerous commands are stopped before they run, sessions end by themselves, and an owner can switch terminals off for a server.

## 2. Goals, non-goals, anti-goals

Goals:
- An app's Terminal tab opens a shell inside a running part, chosen with the part switch v6 draws. A database part opens its own client (psql, redis-cli), as v6 draws.
- A server's Terminal tab opens a shell on the server, for owners only, with the drawing's warning.
- Everything typed is in Activity; dangerous commands are stopped first; sessions close after 15 minutes without input; terminals can be switched off per server.
- Copy and paste feel native (parent spec 5.11).

Non-goals (now): ready-made commands, a list of earlier sessions on the tab (Activity has them), a command in a fresh throwaway copy, plain words turned into commands (the Assistant does that), choosing the shell or the user on screen, a terminal on the control server itself.

Anti-goals:
- More on screen than the drawing's right-hand side.
- A secret in Activity: a password typed at a prompt, or a variable's value, must not be recorded.
- A terminal that opens a port on a server or needs SSH. It goes over the helper's existing connection.
- A dangerous-command check that blocks ordinary work (`rm` of one file, `DELETE ... WHERE`).
- A terminal still open after the person who opened it lost the right to it (removed, role lowered, terminals switched off).

## 3. Approaches

There is one sensible way, given what Stackstead already has: the browser talks to the control server over a WebSocket, and the control server carries the bytes to the helper as a stream on the helper's existing connection, exactly as database tunnels do (`internal/fleet/tunnel.go`, binary frames tagged with a stream id). Alternatives considered and dropped:
- SSH from the control server, or a port opened on each server: needs keys or open ports; the design never opens ports on servers.
- The helper serving its own terminal page: a second place to sign in, and no Activity.

The drawing settled the rest: the owner chose the proposed version over v6 alone and over v3's heavier page.

## 4. What a person sees

As drawn on the right of `compare-phase9-terminal-v1.html`.

An app's Terminal tab:
- The part switch (running parts only), and the sentence: "Opens inside the running part, on apps-01. Everything typed is in Activity. Files changed here go at the next deploy." (The last sentence is left out for a database or Redis part, whose data is on a volume.)
- The terminal, with a bar: "Connected · closes after 15 minutes without input" and **End**. It opens in the part's first running copy (v6: "copy 1 of 2").
- A part with no shell (a slim image): "This image has no shell (common for small images). Logs and Explain still work." No terminal.
- A stopped part is not in the switch; with none running: "Nothing is running, so there is nothing to open a shell in."

A server's Terminal tab:
- The warning: "This is the server itself, under every app on it. What you do here goes around Stackstead, and nothing undoes it. Owners only."
- The same bar and terminal, "A shell on apps-01 as the stackstead user."

A dangerous command: the line is not run. A box in the terminal: "**Stopped before it ran.** <what it would do>, and nothing undoes it from here." **Run it anyway** / **Leave it**. Run it anyway runs it once, and Activity says it was run after a warning.

Server Settings: **Terminals on this server** (on by default), owners only. Off closes the server's terminal and every app terminal on it, for everyone, owners too, and ends any open session at once.

When a terminal cannot open, one sentence each: the server is not connected; terminals are off for this server (who switched them off, and when); you may not open it (with the role needed); the part stopped; the session ended (why: End, 15 minutes without input, 4 hours, the server went away, terminals switched off, your access changed). After a reload: "The session ended when the page closed. Open a new one."

## 5. How it works

### 5.1 Who may open one

- An app terminal: developers and up, in apps they can see (parent spec role table: app terminal for developers, admins, owners).
- A server terminal: owners only.
- Checked when it opens, and again on every change to the person's access or the server's switch: a session whose right is gone is ended within seconds.

### 5.2 The connection

- Browser → control server: a WebSocket (`/api/v1/workspaces/{ws}/terminals`), signed in as for the rest of the API, origin checked. Input, output and resize travel on it.
- Control server → helper: a stream on the helper's existing connection, like a database tunnel: open, data frames, resize, close. Nothing opens on the server.
- Limits: 15 minutes without input closes it; 4 hours at most; 3 open at once per person. (My calls: the 15 minutes is in the drawing; 4 hours and 3 follow Openship's and Peon's limits.)

### 5.3 On the server

- An app terminal is a `docker exec` with a terminal in the chosen copy: bash if present, else sh. It runs as **the user the image says it runs as** (its `USER`), for every role; an image that names none runs as root, as most do and as the drawing shows (owner, 2026-11-26). A database part runs `psql` as the app's database user; Redis runs `redis-cli`. The person's own Stackstead variables are never added to the session.
- A server terminal is a shell on the host as a `stackstead` user the helper makes when it first starts (my call, as v6 draws "as the stackstead user"). It is in the docker group, so it can read Docker as the drawing's `docker ps` does; it has no password and no sudo. Being in the docker group is close to root, which is why the warning says nothing undoes it.

### 5.4 Recording (Activity)

- The session: who, which part and copy or which server, when it opened, how long, how it ended.
- Each command, as a line in Activity under the session. Output is never recorded.
- How a command is read, two ways at once (my call, after the builder check):
  - **Always:** every line as typed, the input up to each Enter, from every session. This is what makes "Everything typed is in Activity" true whatever the shell, including a line recalled with the up arrow (recorded as the keys typed) and SQL over several lines.
  - **In bash, also:** the command bash is about to run, from a hook the helper adds (`trap ... DEBUG`), so the record shows what really ran after line editing and history.
  - The hook can be switched off by the person (`trap - DEBUG`, `exec sh`). When it goes quiet, Activity says "Recording of the commands that ran stopped in this session; lines as typed are still recorded."
  - Full-screen programs (vim, top) are recorded as their start line; what is typed inside them is not split into commands.
- Activity stays a flat list: each command is its own entry naming its session (in its details), with no new screen. (My call.)
- Never recorded: anything typed while the terminal is not echoing (a password prompt: the helper reads the terminal's echo setting), and any value of the app's secret variables (masked with the same cleaner as logs).

### 5.5 Dangerous commands

- Checked before the command runs. In bash, the same hook holds the command and asks; elsewhere the control server holds the Enter of a line that matches.
- The list is plain data in the code, each entry with the words shown in the box. To start with:
  - `rm -r`/`rm -rf` of `/`, a volume's path, or the app's folder; `find ... -delete` at those paths;
  - `mkfs`, `dd of=/dev/...`, `shutdown`, `reboot`, `halt`, `poweroff`;
  - `docker rm`, `docker volume rm`, `docker system prune`, `docker compose down -v`;
  - SQL: `DROP DATABASE`, `DROP TABLE`, `DROP SCHEMA`, `TRUNCATE`, `DELETE FROM` or `UPDATE` with no `WHERE`;
  - Redis: `FLUSHALL`, `FLUSHDB`, `CONFIG SET dir`.
- A matching line on a part names what it would touch (the volume and its size when known).
- **Who may press Run it anyway** (owner, 2026-11-26): on a production copy, owners and admins only; a developer's box says "Only an owner or admin can run this on production." with Leave it. On any other copy, anyone who opened the terminal. On a server terminal, owners (the only ones who can open it). No approval flow.
- It can be beaten (a script that runs `rm -rf`, a line recalled and edited past the check). It is a guard against the common mistake, not a wall, and the guide says so. What it cannot stop, the recording still shows.

### 5.6 Copy and paste

As the parent spec, section 5.11: select to copy; Ctrl+Shift+C/V (Cmd+C/V on a Mac); Ctrl+C copies when text is selected and interrupts otherwise; a right-click menu with Copy, Paste, Select all; bracketed paste; a question before pasting more than 5 lines or a line on the danger list; clickable links; find in the terminal; the terminal fits its box. xterm.js 6 with its fit, web-links, search and clipboard add-ons (parent spec, section 9).

## 6. Constraints

- Every open, close, command, "run anyway" and switch change goes through an action, so it is in Activity.
- The settings engine for the server's switch. No new pages, no redirects. Pages in `web/src/routes/<area>/`.
- Helpers older than this release say "Update this server's helper to use terminals" instead of failing.
- Tests: Go unit and integration tests, the helper's tests with a fake exec, vitest for the web. CI runs them.

## 7. Decided by the owner

- 2026-11-26, after the builder check: an app terminal runs as the image's own user for every role (root when the image names none); on production only owners and admins may run a stopped command anyway.

- 2026-11-26: the proposed version (`compare-phase9-terminal-v1.html`): v6 plus the bar with the idle close and End, a dangerous command stopped, the server warning, terminals off per server; v3's heavier page left out.
- Earlier: a built-in terminal; copy and paste that feel native; less on screen; v6 is the drawing.

## 8. Settled after the builder check (2026-11-26)

A reviewer read this as a builder would and asked four questions. Two were the owner's (the shell's user; who may run a stopped command anyway), answered above. Two were the local session's calls, written into 5.4: every line is always recorded as typed, beside the bash hook, and Activity stays a flat list. Also settled from the code: the echo setting of a `docker exec` session is read through `/proc/<pid>/fd/0` by the helper (root on the host); access tokens cannot open terminals; a session whose right is gone is checked again every few seconds.

## 9. Left to the builder

- The frame format and message names for terminal streams (follow the tunnel's).
- How the bash hook is installed into the exec (an rc file passed at start, or `bash --rcfile`).
- The danger list's exact patterns, as long as the examples above match and ordinary commands do not.
- How the web terminal is split into components.
