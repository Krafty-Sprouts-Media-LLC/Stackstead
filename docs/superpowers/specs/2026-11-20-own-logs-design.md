# Stackstead's own logs in the dashboard: design

Status: approved by the owner on 2026-11-20, with helper logs kept on control-01 (section 9) and the calls in section 14. Drawing: `redesign/v3/own-log.html` (cases: `?case=control`, `offline`, `cap`); pictures in `redesign/shots/v3-own-log*.png`. Issue: #373, milestone "Stackstead's own logs".

## 1. Why

Apps' own output is kept 14 days and searchable per app, and every deploy step's log is kept. Stackstead's own programs are not: the control server (systemd unit `stackstead-brain`) and the helper on each server (`stackstead-agent`) write only to that machine's systemd journal. The only way to read them is SSH and `journalctl`, which is what the installer's error messages tell people to do today. The owner asked on 2026-11-20 to see both from the dashboard.

The question it answers is "what happened to Stackstead itself?": why a helper restarted at 03:11, why an alert email did not go out, what an update did.

## 2. What the references do

Studied on 2026-11-20 across all 25 references in `.references/` (summary in `redesign/README.md`, entry `v3/own-log.html`).

- **windmill** is the only close match: each server and worker writes rolling log files, indexed per host with error counts, kept **14 days** by default, with a time range, search, level and a live view that pauses while you scroll. Superadmin or devops only.
- **Coolify** shows the logs of its proxy and its Sentinel agent containers per server (`docker logs` over SSH), with search, levels, follow and download, and cleans secrets on export. Sentinel's logs are team admin only. Nothing is kept beyond Docker's own logs.
- **Dokploy** shows its own container's and Traefik's logs in a dialog under Settings, with "since" presets, search, download and "Analyze with AI". Not for members. No cleaning, nothing kept.
- **open-source-sa** has an admin "Error logs" page over its own daily JSON file, kept 7 days, cleaned of tokens and passwords.
- **ServerOS** ships host service logs, and leaves out its own daemon on purpose; its errors say to run `journalctl -u serverosd`.
- **Nobody reads the systemd journal from the web**, and nobody shows the systemd side (stopped, exited, started again) next to the program's own lines.

## 3. Goals

- An instance admin reads **the control server's log** on control-01's page, and **each helper's log** on that server's page.
- **14 days** of each, the same on every machine, whatever the machine's journal is set to.
- The same tools as a service's logs: time range, levels, search, lines each minute, "lines around this one", live view, export.
- **The systemd lines** (stopped, exited with status N, started again, updated) shown where they happened, so "why did it restart?" is answered on the page.
- **A helper's log is readable while the helper is away.** That is when it matters most.

## 4. Non-goals

- Sending these logs elsewhere (Loki, S3, syslog). Later, with the platform's settings.
- Logs of Docker, Caddy, PostgreSQL or the operating system. Only Stackstead's own units.
- A search across all servers at once. That belongs to the logs explorer (#291).
- Changing what the programs say. Only how a line marks its level changes.

## 5. Anti-goals

- **A secret in plain sight.** A token, a password or a key that ever reaches a line is masked before anyone sees it, on screen and in an export.
- **AI reading Stackstead's internals.** No MCP tool, no assistant tool and no investigation tool reads these logs.
- **A workspace learning about another.** The control server's log mentions every workspace's servers and alerts; that is why only instance admins see it.
- **A log that fills a disk.** A daily limit per machine; past it, lines are dropped and the page says so.
- **Running what someone typed.** Search text is matched in Go and never reaches a command line (the Phase 5 rule).

## 6. Approaches considered

1. **Read the journal where it is** (owner offered it; not chosen). Nothing new is stored. How far back you can see depends on each machine's journal: Debian 12 keeps it in memory only by default, so a crash's lines are gone after a reboot, and a busy machine may rotate it within days. A helper that is away cannot be read at all.
2. **Each program writes its own file, without the journal.** Fixed 14 days, no new permission. But it misses what the program never sees: a Go panic's trace, systemd stopping and starting it, the update unit's lines.
3. **Copy the journal into Stackstead's own 14-day store** (owner chose this, 2026-11-20: "Copy, 14 days"). A small copier follows the journal for Stackstead's units and keeps every line 14 days. It catches panics and systemd's own lines, and the retention is the same everywhere. It costs a little disk and one new permission on the control server.

## 7. Where the lines come from

- **Units read.** On control-01: `stackstead-brain` and `stackstead-update` (the update service that applies a new version). On each server: `stackstead-agent`.
- **The copier.** Each program starts `journalctl` with fixed arguments only: its own units, `--output=json`, `--follow`, and `--after-cursor` set to the last cursor it saved. It saves the cursor after each batch, so a restart neither loses nor repeats lines. If the journal has rotated past the saved cursor, it starts from the oldest line still there and writes one line saying lines may be missing between the two times.
- **systemd's own lines** about the unit (stopping, "Main process exited, code=exited, status=2", starting) come with `_PID=1`, or with `SYSLOG_IDENTIFIER=systemd` and the unit's name. They are stored marked as **system lines** and drawn across the log, in plain words ("The helper stopped. It exited with status 2."). The raw text stays one click away.
- **The control server's new permission.** It runs as the `stackstead` user, which cannot read the journal. The installer and the upgrade add `SupplementaryGroups=systemd-journal` to its unit. That group can read the whole journal on control-01; the copier asks only for Stackstead's units. Said in the installer's summary.
- **No systemd** (development on Windows or macOS, or a container). The program writes its own lines straight into the store and says once that system lines are not available here.

## 8. Levels

Both programs write plain sentences through `Logf` today, with no level. They change to a small logger with three levels, error, warning and info, that starts each line with the journal's priority mark (`<3>`, `<4>`, `<6>`). systemd reads the mark by default and stores the line's priority, so the level is known and not guessed. A line that has no mark is guessed the way app lines are (`panic:` and `fatal` are errors). Existing messages keep their words; each call picks a level.

## 9. Where the copy is kept, and for how long

- **The control server's log** is kept on control-01, in the day-file format the helpers already use for app output (one compressed file per day), under the control server's own data folder (`STACKSTEAD_DATA_DIR`, see section 14).
- **A helper's log is kept on control-01 too**, in the same folder, one per server (see section 14). The helper sends its lines to the control server in batches as they are copied (a new helper message, like the output lines it sends for a watched service). While it is not connected it keeps them, up to 5 MB, and sends them when it is back; past 5 MB the oldest go and one line says how many.
  *This is a change from what was agreed in conversation ("the same 14-day files on each machine"):* kept on the helper, its log could not be read while the helper is away, which is when it is needed most. The owner confirms or turns this back when approving.
- **14 days**, both. Each night the oldest day file is deleted, as for app output.
- **A daily limit of 50 MB per machine** (uncompressed). Past it, lines are dropped until midnight, one line says when the limit was reached, and the page shows a notice. A Stackstead program writing that much means something repeats in a loop.
- **Health & storage** ("What is kept, and for how long") gets two rows: "Control server log, 14 days" and "Helper logs, 14 days, kept on control-01", with their size.
- Older lines may still be in a machine's own journal. The page says so under the oldest day, with the `journalctl` line.

## 10. Cleaning secret values

Every line is cleaned twice.

- **When stored:** patterns for what should never be in a log: anything shaped like a Stackstead token, a join code, an `Authorization:` or `Bearer` value, `password=`, `password:` and `"password":` values, a password inside a URL (`://user:secret@`), and a private key block. Replaced with the same mask app logs use (`••••`).
- **When read and exported:** the same masking as app logs, with known secret values. For a helper's log, the secret values of every service on that server. For the control server's log, the installation's own secrets that Stackstead knows in plain form (mail password, provider keys, notification tokens, registry passwords).
- The page says "Secret values are masked", and the hint says it is best effort, as the AI clients page already does.

## 11. Who may see them

- **Instance admins only.** The API routes sit behind the existing instance admin check (`requireInstanceAdmin`); anyone else is refused, as for the other installation settings.
- **Not for AI.** No MCP tool, assistant tool or investigation tool is registered for them. A test fails if one is.
- The sections are missing from the menu for anyone else, not shown locked.
- Reading is not a change, so it writes no Activity. Exporting writes one line to Activity ("Downloaded edge-01's helper log, 20 Nov 03:00 to 04:00"), because the file leaves the installation.

## 12. The screen

As drawn in `redesign/v3/own-log.html`.

- **control-01's page:** the existing "Its log" button opens its **Log** section. **Each server's page:** a **Helper log** section after Terminal.
- **The bar:** search (a word with `-` leaves lines out), the time range (live, last hour, 24 hours, 7 days, 14 days, or a range), View, Export.
- **Levels** as chips with counts (all, errors, warnings, info), and the lines each minute with warning and error minutes tinted.
- **Lines:** time, level, text. A repeated line shows "N times in M" and "Only these". An open line offers "Lines around this one" and "Copy a link". System lines are drawn across.
- **Live:** follows new lines and pauses while you read, with "N new lines, jump to latest", like a service's logs.
- **The foot:** live or a fixed time; "Secret values are masked"; the time zone; "Kept 14 days on control-01".
- **States:** a helper that is away (its last lines, that the rest arrives when it is back, and the `journalctl` line to look now); the day's limit reached; no system lines here (no systemd); the journal rotated past where the copier was (lines may be missing between two times).
- **Limits** as for app log search: a search reads at most the 14 day files and returns at most 500 lines a page; it stops after 10 seconds and says how far it got.

## 13. Acceptance (the owner, on a real control server and one app server)

1. As an instance admin, open control-01's Log: today's lines are there, with levels.
2. Update the control server: the update unit's lines and "Updated to x" appear across the log.
3. On the app server, `kill -SEGV` the helper: its Helper log shows the panic, "The helper stopped", "Started again 5 s later".
4. Stop the helper for a few minutes, then open its Helper log: the last lines before it went are there. Start it: the lines it wrote while away arrive.
5. Search for a word; pick Errors only; open "Lines around this one".
6. Sign in as a workspace admin who is not an instance admin: neither section is in the menu, and the API refuses. An MCP key and the assistant cannot read them.
7. Export an hour: the file has the masked lines, and Activity has the line.
8. Reboot the app server (Debian 12, journal in memory): the lines from before the reboot are still in its Helper log.

## 14. Settled after the builder check (my calls; the owner may overrule)

- **Built into today's dashboard.** The v3 frame is not built yet, so the logs go where the current dashboard already keeps installation settings for instance admins: a **Stackstead's logs** page in Settings, with a picker (the control server first, then every server's helper, in every workspace, grouped by workspace). The places in the drawing (control-01's page, a server's Helper log section) follow when the v3 frame is built.
- **An instance admin reaches any helper's log from that page**, whether or not they are a member of the server's workspace, because these are installation logs. On a server's page in today's dashboard, a "Helper log" link is shown only to instance admins and opens the same page with that server picked.
- **The helper's backlog survives a reboot.** While it is not connected, the helper keeps unsent lines in a file of at most 5 MB under its state folder, oldest dropped first with one line saying how many. Acceptance step 8 depends on it.
- **The 50 MB daily limit is checked on the helper before sending**, and checked again on control-01 per helper on arrival (a helper is not trusted to keep it). No total cap: Stackstead's programs write kilobytes a day when healthy, and control-01's disk check already alerts. Health & storage shows the size of these logs.
- **Where the copy lives on control-01:** under the control server's own data folder, owned by its user, and not under `/var/lib/stackstead/logs`, where a helper on the same machine keeps app output and cleans up every folder. When control-01 also runs apps, it has both: the control server's Log and its own Helper log.
- **Masking the control server's log** uses the patterns, plus the installation's own secrets. It does not decrypt every workspace's secrets on each read: the control server never writes a variable's value to its log (a hard rule), and the patterns catch the shapes that could slip through.
- **Refused, not *not found*:** the routes use the existing instance admin check as it answers today.

## 15. Left to the builder

- The helper message's name and batching, the cursor file's place, and how the store and search code are shared between the helper's app output and these logs (they should be one package).
- Table or file layout for the per-minute counts behind the lines each minute.
- The exact patterns in section 10, with a test for each.
- How the live view is carried to the browser (the existing service logs stream is the model).
