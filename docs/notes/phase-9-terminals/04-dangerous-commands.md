# Phase 9, terminals, task 4: dangerous commands are stopped first

Issue #522 (part of #518). Design: `docs/superpowers/specs/2026-11-26-phase-9-terminals-design.md`, section 5.5. Plan: `docs/superpowers/plans/2026-11-26-phase-9-terminals.md`, Task 4.

## What it does

- `internal/danger` is the list, as plain data with its words. It reads a shell line the way a shell would, closely enough for the common mistake: quotes, backslashes, `;`, `&&`, `|`, comments, and wrappers such as `sudo`, `env` and `VAR=x` in front.
  - `rm -r`/`-rf` (and `find ... -delete` or `-exec rm`) of `/`, `/*`, a volume's path, or the app's folder, or a folder above one of them. A folder inside a volume is ordinary work and passes.
  - `mkfs*`, `dd of=/dev/...`, `shutdown`, `reboot`, `halt`, `poweroff`, `systemctl reboot|poweroff|halt`, `init 0|6`.
  - `docker rm`, `docker container rm|prune`, `docker volume rm|prune`, `docker system prune`, `docker compose down -v` (and `docker-compose`).
  - SQL, case-insensitive: `DROP DATABASE|TABLE|SCHEMA`, `TRUNCATE`, `DELETE FROM` or `UPDATE` with no `WHERE`. This covers the psql client, `psql -c`, `mysql -e`, and psql's `\!` shell escape. Comments and string literals are taken out first, so `where note = 'drop table'` passes.
  - Redis: `FLUSHALL`, `FLUSHDB`, `CONFIG SET dir`, in redis-cli and in `redis-cli ... FLUSHALL` typed in a shell.
  - On a server terminal it also protects `/var/lib/docker`, `/var/lib/stackstead` and `/etc/stackstead`.
- `internal/terminals/danger.go` has the plan's `Dangerous(line, DangerContext)` and the box's words: "<what it would do>, and nothing undoes it from here." The browser puts "Stopped before it ran." in front, in bold (task 5).
- **Bash: the hook holds.** The control server asks for a hold (`TermOpen.Hold`) and sends the part's volumes (`TermOpen.Protect`).
  - The helper makes a named pipe, `/tmp/.stackstead-term-<nonce>`, mode 0600. For an app terminal it is made through the copy's `/proc/<pid>/root` and handed to the shell's own user once the shell runs. The hook (`shopt -s extdebug`, DEBUG trap) opens the pipe, writes the line with a `w;` mark, and waits for the answer.
  - The helper checks the line against the same list. A line that passes is answered at once. A stopped line goes to the control server (`TermAsk`), and the person's answer comes back (`TermAnswer`).
  - A dropped line skips the rest of that line's commands. The line is recorded as run only if it ran.
- **Everything else: the control server holds the Enter.** This covers sh, psql, redis-cli, and bash whose hook is off or did not answer the last line. The control server sends the keys up to the Enter, keeps the Enter and anything typed after it, and shows the box. While the box is up, keys go nowhere.
  - **Run it anyway:** sends the Enter, then the rest, checked again.
  - **Leave it:** sends Ctrl+U and drops the rest.
  - In psql, lines are kept until a statement ends with `;` (or a line is a backslash command), and the whole statement is checked. After Leave, psql still holds the statement, so a second `;` is stopped again.
- **Run it anyway is the action `terminal.run-anyway`** (risk high): "Ran after a warning in the terminal <where>: <line>". A held line is also recorded as `terminal.line` with `how: stopped`. A line run anyway from the control server's box is not asked about again by the hook within 30 seconds.
- The WebSocket gets `{"type":"stopped","words","canRun","why"}` out, and `runAnyway` and `leave` in. A refused run anyway gets `{"type":"refused","words"}`.

## How it keeps the design's rules

- **Who may open:** unchanged (task 2).
- **Which user it runs as:** unchanged. The hook's pipe belongs to the shell's own user, and if it cannot be handed over the hook does not hold (the control server holds the Enter instead). An app's own processes running as that same user could write to the pipe; that is the same trust the shell already has.
- **What is never recorded:** unchanged. The stopped and run-anyway lines go through the same secret cleaner. A line typed while echo was off is never checked or recorded.
- **Who may run a stopped command anyway** (owner, 2026-11-26):
  - On a production copy, owners and admins only. The role is read again when the box is shown and in the action. A developer's box says "Only an owner or admin can run this on production." with no Run button (`canRun:false`).
  - On any other copy, the person who opened the terminal (the action checks the session is theirs).
  - On a server, its owner (the only role that opens one).

## Where main differs from the plan

1. **The list lives in `internal/danger`, not in `internal/terminals`.** The helper checks bash lines too, and must not import the control server's database code. `terminals.Dangerous`, `DangerContext` and `VolumeRef` are kept as the plan names them, as thin wrappers.
2. **A named pipe instead of the design's "the hook holds and asks".** A `docker exec` has no extra file descriptor for the answer. The pipe needs root on the server (the helper is root). Without it, the control server holds the Enter.
3. **The helper checks bash lines itself** and asks only about stopped ones, so ordinary commands do not wait for a round trip to the control server.
4. **Volume size** is in the words when known, but nothing records a volume's size yet, so today the words name the volume and its path. There is no new metric for it.
5. **Extra entries:** psql's `\!`, `psql -c`, `mysql -e`, `redis-cli FLUSHALL` in a shell, `systemctl reboot`, `init 0|6`, `docker container prune`, and the server's own folders.
6. **The control server also checks bash lines when the hook is quiet.** If the line before got no command back from the hook (`trap - DEBUG`, `exec sh`), the next typed line is checked by the control server as well.

## It can be beaten

As the design says: a script that runs `rm -rf`, a variable (`rm -rf $DIR`), a relative path (`cd /; rm -rf *`), or switching the hook off and recalling a line. It is a guard against the common mistake, not a wall. The recording still shows every line as typed (task 3), and task 7's guide says so.

## Tests

- `internal/danger`: the table of stopped and not-stopped lines (the plan's lists, plus quoting, wrappers and comments), and a server's own folders.
- `internal/terminals`: `TestDangerousWords`, `TestHeldEnterNotForwarded`, `TestRunAnywayForwardsOnceAndRecords`, `TestDeveloperCannotRunAnywayOnProduction` (and the admin may), `TestDeveloperCanRunAnywayOnStaging`, `TestHookAskAnswered`, `TestHookNotAskedTwice`, `TestPsqlSplitStatementHeld` (Review Focus 3).
- `internal/agent`: `TestBashHookHolds`, which uses a real bash in a real terminal. A safe command runs without asking. `rm -rf <volume>; echo after-rm` does not run before the answer. Leave runs neither part of the line, and the next line runs. Run it anyway runs it once and records it.
- `proto`: the new messages round-trip.
- Run locally: `go test -race ./internal/terminals/ ./internal/danger/ ./internal/agent/ ./proto/` and the terminal API tests; golangci-lint clean on the changed packages; the helper builds for Windows and macOS.
