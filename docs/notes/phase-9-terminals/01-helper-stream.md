# Phase 9, terminals, task 1: the helper runs a terminal stream

Issue #519 (part of #518). Design: `docs/superpowers/specs/2026-11-26-phase-9-terminals-design.md`, sections 5.2 and 5.3. Plan: `docs/superpowers/plans/2026-11-26-phase-9-terminals.md`, Task 1.

## What it does

- New messages (`proto/terminal.go`): `termOpen`, `termResize`, `termClose` (either side, with a reason), `termEcho` and `termCommand` (helper to control server), and `termOpened` (helper to control server: which copy of how many, and as whom). Bytes ride the helper's existing connection as binary frames, exactly like database tunnels. Terminal stream ids start at `TermStreamBase` (2^30), between tunnels (below) and image copies (2^31 up), so a frame always names one kind of stream.
- `Hello.Caps.Terminals`: helpers from this release say they can run terminals. An older helper sends no caps, which the control server will turn into "Update this server's helper to use terminals" (task 2).
- An app terminal (`internal/agent/terminal.go`, `internal/agent/docker/terminal.go`) is a `docker exec` with a terminal in the part's chosen running copy (copies counted from 1 in name order; the first by default). It runs as the image's own `USER`; an image that names none runs as root. bash when the image has it (with the hook), else sh; no shell at all ends with `no-shell`; no running copy with `not-running`. A database part runs `psql -U <user> -d <db>` as the app's database user; Redis runs `redis-cli`, which reads the password from the config file inside the copy.
- A server terminal (`internal/agent/hostshell_linux.go`) is a shell in a new pseudo terminal on the server, as the `stackstead` user, with a clean environment (HOME, USER, PATH, LANG, TERM) and never the helper's own.
- The `stackstead` user (`internal/agent/hostuser.go`) is made when the helper starts as root: `useradd --system --create-home`, in the docker group when Docker is there, password locked (`usermod --lock`), never sudo. A later start only adds the docker group if Docker came later.
- Echo: the helper reads the terminal's settings (for an app, `/proc/<pid>/fd/0` of the exec, as root on the host; for the server, the pseudo terminal) after every piece of output and every 200 ms, and before passing on typed keys. A change is sent as `termEcho` before the output that follows it, so the control server knows a password prompt is up before the person sees it.
- The bash hook: bash starts with an rc file (through `--rcfile <(...)` from an environment variable, so nothing is written into the copy) that loads the usual start files and adds `trap ... DEBUG`. At the first command after each prompt, the hook writes the whole line from history as a private escape sequence carrying a per-terminal nonce; the helper takes it out of the output and sends `termCommand`. An empty Enter, the prompt's own commands and the commands of a loop add nothing.
- Ending: a closed stream hangs up the shell's session (SIGHUP, then SIGKILL after 2 seconds) and drops the exec. When the connection to the control server drops, every terminal on the server ends (Review Focus 4). A terminal closed while it was still starting, or opened after the connection went, never runs.

## How it keeps the design's rules

- **Who may open:** checked by the control server (task 2). The helper only opens what the control server asks on its mutually authenticated connection; it opens only copies Stackstead made (`inspectManaged`), and nothing listens on the server.
- **Which user it runs as:** an app terminal as the image's `USER` (root when it names none), the same for every role (owner, 2026-11-26); psql as the app's database user; the server terminal as `stackstead` (docker group, locked password, no sudo).
- **What is never recorded:** the helper sends no output anywhere but the person's terminal. It reports when echo goes off, so task 3 can leave those keys out. The person's own Stackstead variables are never added: an app terminal gets only TERM (and the hook for bash); the server terminal gets a clean environment. The Redis password stays in the copy's file.
- **Who may run a stopped command anyway:** not part of this task (task 4).

## Where main differs from the plan

- `Hello` had no `HelperCaps` yet; added as `Hello.Caps *HelperCaps` (nil from older helpers).
- Added `termOpened` (helper to control server), because the browser's `opened` message (task 2) shows the copy, how many there are, and the user, which only the helper knows.
- `TermOpen` also carries `Database` (`proto.DBRef`, user and name), the way backup jobs already name a database's user; the plan's fields alone could not say who psql connects as.
- The plan's hook writes to "a side file descriptor". A `docker exec` has no extra file descriptor to give, so the hook writes a private escape sequence (OSC 6973 with a per-terminal nonce) into the terminal instead, which the helper removes. Terminals ignore unknown OSC sequences, so one that slips through shows nothing.
- Echo: a line editor (readline in bash and psql, busybox sh) also turns echo off while it reads, and shows keys itself. So "not echoing" means echo off with whole-line reading (`ICANON` on), which is what `passwd`, `sudo`, `read -s` and `psql \password` use. Without this every shell prompt would look like a password prompt. A program that reads a secret key by key in raw mode would still count as echoing; the guide (task 7) says so.
- The helper's Docker side lives in `internal/agent/docker/terminal.go`, adapted to the helper by `internal/agent/terminal_docker.go` (the docker package cannot import the helper's types).
- New dependency `github.com/creack/pty` (the plan's "creack/pty or an equivalent").

## Tests

- `internal/agent/terminal_test.go` (fake exec): `TestTermOpenRunsAsImageUser`, `TestTermPicksBashThenSh`, `TestTermNoShellSaysSo`, `TestTermNothingRunningSaysSo`, `TestTermDatabaseRunsPsql`, `TestTermRedisRunsCli`, `TestTermResize`, `TestTermCloseEndsExec`, `TestTermExitReported`, `TestTermBrainDropEndsAll`, `TestTermEchoReported`, `TestTermHookSequenceTakenOut` (split across reads; a forged nonce is ignored), `TestTermClosedWhileStartingNeverRuns`, `TestHostUserMadeOnce`, `TestHostUserWithoutDocker`.
- `TestTermBashHookSendsCommand` runs the real hook in a real bash in a real pseudo terminal: `ls -la /` and `echo one | cat` come back as commands, an empty Enter adds nothing, the sequence never reaches the output, bash's line editor does not read as a password prompt, and `read -rs` does.
- `internal/agent/docker/terminal_test.go` (real Docker): an exec in a busybox copy runs as root, echo reads on at the shell and off at a hidden prompt, resize works, and the shell ends on Close.
- `proto/proto_v2_test.go`: `TestHello_OldHelperHasNoTerminals`, `TestTermMessagesRoundTrip`.
