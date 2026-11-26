# Phase 9, terminals: the hold pipe could reach host files

Issue #539 (security), in code merged with task 4 (#534, report 04). Found by the local session's review on 2026-11-26. Not in any release.

## What happened

A bash terminal holds a stopped command on a named pipe, `/tmp/.stackstead-term-<nonce>`. For an app terminal the helper, which runs as root on the server, made it at `/proc/<pid>/root/tmp/<name>`, then `os.Chown`ed it and later `os.OpenFile`d it, each time by that path.

A path walked through `/proc/<pid>/root` enters the copy's files, but an absolute link met on the way is resolved against the walker's root, which is the host's. So a process in the copy (it runs as the shell's user, who owns the pipe once handed over, or as root in the copy) could:

- swap the pipe for a link to a host file between make and hand-over: the helper would `chown` that host file to the shell's user;
- swap it between hand-over and answer: the helper would open that host file for writing and write `y\n` into its first bytes;
- make `/tmp` itself a link to a host folder: the pipe would be made there, and removed from there at the end.

The server terminal had the same steps in the server's `/tmp`. There `fs.protected_symlinks` usually stops root following a link the `stackstead` user planted, but that is a setting, not a guarantee.

The new test `TestHoldPipeSwappedBeforeAnswer` showed it on the old code: the host file read `"y\nst contents"` after the answer.

## What was done

A new package, `internal/agent/holdpipe`, owns the pipe. Nothing in it resolves the pipe by name after it is made.

- **Make(root, dir, name).** `root` is opened as given (`/proc/<pid>/root` for a copy, the server's temporary folder for a server terminal). `dir` is opened inside it with `openat2(RESOLVE_IN_ROOT | RESOLVE_NO_SYMLINKS | RESOLVE_NO_MAGICLINKS)`, so a `/tmp` that is a link, absolute or relative, is refused. The pipe is made with `mkfifoat` on that handle (which never follows a link in its last part), opened once with `O_PATH | O_NOFOLLOW`, and `fstat`ed: it must be a FIFO owned by the helper's user, or Make fails.
- **Give(uid, gid)** checks that the name still leads to the same device and inode, then `fchownat(fd, "", AT_EMPTY_PATH)` on the kept handle.
- **Answer(run)** reopens the kept handle through `/proc/self/fd/<n>` with `O_WRONLY | O_NONBLOCK` (the same pipe, not any name), checks its inode, and writes. If the name no longer leads to the pipe, it writes `n` instead and fails, so the hook (which opened the real pipe before asking) drops the command, and the helper does not record it as run.
- **Close** removes the pipe only if its name still leads to it, then closes the handles.

`Driver.Fifo` and `TermDriver.Fifo` now return a `*holdpipe.Pipe`. In `Terminals.Open`, a pipe that cannot be handed over or was replaced is dropped, the terminal opens with `hold:false`, and the control server holds dangerous lines itself, as it already did when there is no pipe. Without `openat2` (Linux before 5.6) Make fails the same way: no hook hold, the control server holds.

Fail closed throughout: when anything about the pipe is not as expected, the held command does not run.

## Where main differs from the issue

1. The issue offered two ways: `mkfifo` inside the copy with `docker exec`, or a handle on `/proc/<pid>/root` with `openat2`. This uses the handle: it needs no `mkfifo` in the image (many images have no shell tools), and the server terminal uses the same code.
2. The pipe is kept as an `O_PATH` handle, not an open write end. Holding a write end would keep the pipe alive with no reader, so an answer given after the hook gave up waiting would sit in the pipe and answer the next held command. Reopening the handle for each answer keeps the old behaviour: with no reader, nothing is written.

## Tests

- `internal/agent/holdpipe`: make, hand over, answer and close (`TestMakeGiveAnswerClose`, chowning to `nobody` when run as root); no reader (`TestAnswerWithoutReader`); the pipe swapped for a link to a host file before hand-over (`TestSwapBeforeGive`) and before the answer (`TestSwapBeforeAnswer`): the host file keeps its contents and owner, the hook reads `n`, and Close leaves the link alone; `/tmp` as an absolute or relative link (`TestFolderLinkRefused`); the name already a link (`TestNameTakenRefused`); bad names; a root reached through `/proc/self/root` (`TestRootThroughProc`).
- `internal/agent`: `TestHoldPipeSwappedBeforeAnswer` (a real bash on the server, the pipe swapped while a `rm -rf` of a volume is held, then **Run it anyway**: the host file is untouched, the volume is still there, nothing recorded as run, and the shell goes on); `TestHoldPipeSwappedBeforeGive` (an app terminal whose pipe is swapped as soon as it is made: it opens with `hold:false` and the host file is untouched); `TestHoldPipeInCopy` (the hook is told `/tmp/<name>`, the path inside the copy). `TestBashHookHolds` still passes.
