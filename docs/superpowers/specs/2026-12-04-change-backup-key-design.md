# Changing the backups' recovery key (#251): design

Status: **approved by the owner (2026-12-05, "approved") after six review rounds.** Built in its own PR(s) into release/1.8.0.
Round 2 (2026-12-04): the review's eight points and the owner's answers are folded in. The
owner's answers: "All as recommended".
Round 3 (2026-12-04): WAL generations with their own prefix; Start refused until the control
server backup is on (owner: "Refuse to start"); kit keys keep the earlier generation; the code
that learns generations; no offline-server wait (owner: "Drop it").

## What the key is today (checked in the code)

- **The key itself.** Each workspace has one backup key: 32 random bytes, made by a helper (`internal/backups/keys.go`).
- **Who holds it.** It is wrapped to every helper's own P-256 key pair (`backup_key_wraps`, `internal/keywrap`). The control server stores only the wrapped copies and never sees the key in plain form.
- **The kit.** The recovery kit (`kit.go`) shows the key to an owner's browser, through a one-time key pair.
- **It is restic's password** for each of the workspace's repositories, one for each storage (`RepoFor`). Restic does not encrypt data with the password. It encrypts with a **master key**, and each password only unlocks a copy of that master key, kept in the repository's `keys/` folder. A repository can hold several passwords at once (`restic key add`, `key list`, `key remove`).
- **Point-in-time archives** (WAL-G) do **not** use restic. Each database's libsodium key is **derived** from the backup key: HKDF, "stackstead wal-g v1 <service>" (`internal/agent/walg.go`). Libsodium has no key slots, so a WAL file can be read only with the key it was written with.
- **The control server's own backup** (`platform.go`) has its own key. It is **not** part of this change. (Question 4.)

## What "no backup ever becomes unreadable" means here

1. **Restic points.** They are never re-encrypted. The new password is added beside the old one, and both open the same master key. Every existing point is readable with the new password the moment it is added. The old password is removed only after the new one has been **proven** on every repository.
2. **WAL archives.** They cannot be re-keyed, so the old key is **kept** as the "earlier key".
   - It stays wrapped only to helpers, never in plain form, until the last WAL file written with
     it is past the point-in-time window and pruned.
   - **Each key generation has its own WAL-G prefix**
     (`…/wal/<service>/<timeline>/g<n>`). A WAL file is read with the key of the generation
     whose prefix holds it, so one restore can use both keys, one for each prefix.
   - **Generation 1 is today's prefix**, `stackstead/wal/<db>/<timeline>` (`walg.go:107`), with no
     `g<n>` part. Nothing is moved or renamed; only generation 2 and later get `g<n>`.
   - **The generation number is learned from storage**, not the database: before making n+1, the
     helper lists the `g<n>` prefixes in **every** storage, and waits until every storage has
     answered (a storage that is down holds step 1). It also reads the bucket map README, then takes
     one more than the highest it finds anywhere. A control server rebuilt from nothing therefore
     never reuses a number that already holds WAL under another key.
   - **Old prefixes are pruned by time, not count:** a prefix is deleted once its newest WAL file
     is older than the point-in-time window, however many generations came after it.
   - **The switch, WAL first.** For each database:
     1. WAL is switched to the new key and the new prefix first, at a segment boundary
        (`pg_switch_wal()`). The last old-key segment is finished in the old prefix, and the
        next segment goes to the new prefix under the new key.
     2. Then a **new base backup** is taken under the new key, in the new prefix.

     The new base needs only WAL from its own start onward, and all of that is under the new key.
   - **How every second stays covered.**
     - **Before the switch:** the old base, plus old-prefix WAL, read with the earlier key.
     - **Between the switch and the end of the new base:** the old base, plus old-prefix WAL up to
       the switch with the earlier key, then new-prefix WAL from the switch on with the new key.
     - **After the new base:** the new base, plus new-prefix WAL, with the new key only.
   - **Restore picks the key per WAL file, by generation.** `walgrestore.go`'s fetch step, which
     runs WAL-G alone with no PostgreSQL, fetches every generation it needs in **one** one-off
     (as built in #1382): it gets **one settings file per generation**, each with that
     generation's derived key and prefix, and takes each file from the generation that holds it,
     all into the one fetch volume. The replay step is unchanged: it only copies files from that volume.
     Each WAL-G call still uses one settings file, so one key: one call, one generation.
   - A restore to a second before the switch picks the earlier key by itself.
   - The new kit says this and gives the date the earlier key stops being needed. It does
     **not** show the earlier key: a retired key is never shown again. While it is still needed,
     it exists only wrapped to helpers, so restoring by hand to a second before the change needs
     the old kit until that date. The new kit says so.

## What changing the key protects against, said plainly

This changes the password, **not the master key**. Two cases:

- **It protects** when a kit was lost or shown to someone who never had the storage's keys. After the change, that kit opens nothing: the old password is gone from every repository.
- **It does not fully protect** when someone had **both** the old kit **and** read access to the storage while the old password was valid. They could have copied the master key, and the master key does not change.

For that second case only a **new repository** helps: a new path with a new master key. That is
its own design, later (owner, Q1). What this design adds for that case (owner, Q1) is a choice
in the dialog:

- **"Someone may also have read the storage."** The person is asked to **rotate each storage's
  access keys at the same time**.
  - Before step 3, the dialog asks for each storage's new access key ID and secret.
  - The storage is saved with them, sealed as storages are today.
  - A list is run with the new access keys before anything else, to check they work.
  - The page says plainly: rotating the access keys stops anyone using the old ones from now
    on. Anything they already copied stays readable to them, and only a new repository fixes
    that.

## Who may do it

- **Owners only.** It is a new action, `backup.key.change`, with `RiskNeverAI`, so the assistant can never propose it.
- **The control server backup must be on.** It is optional (`instance_backup.enabled`,
  `platform.go:93-98`), and only an instance admin can turn it on. Start is **refused** while it
  is off (owner, 2026-12-04, "Refuse to start"), with: "Changing the key needs the control
  server's own backup, so a restore of the control server has the new key. An instance admin
  turns it on in Control server settings, Backup." The check is made again at step 5b; if it was
  turned off meanwhile, step 6 waits and the page says why.
- **Re-authentication.** Before starting, the owner gives their password, plus a current code if two-step sign-in is on. These are the same checks as #36.
- **Records.** Activity records each step. Every owner of the workspace is told when it starts and when it ends or stops.

## The steps

The steps are recorded in a new table, `backup_key_changes`. It holds the workspace, the state, one status for each storage, the earlier key's id, and the new key's id in each repository. It also holds **one row for each database**: when its WAL switched, and when its new base finished. A restart never switches a database twice, and the earlier key's "until" date is counted from the latest recorded switch, never from the wrong server. Each step can be run again safely, so a control server restart resumes from the recorded state.

| # | State | What happens | What the person sees |
|---|---|---|---|
| 1 | `making` | A helper that holds the key makes a new one. It is wrapped as **generation n+1**, beside generation n, to **every server at once**, offline ones too: the helper wraps to each server's public key in `helper_backup_keys`, as `ShareKey` already does (`keys.go:207-276`), so nobody has to be online. It is also wrapped to the owner's browser through a one-time key pair, as the kit does. | The **new kit**, as a file to download (below). |
| 2 | `saved` | The owner **uploads the downloaded kit file again**. The browser opens it, sends the new key wrapped to the helper's public key, and a helper checks it is the generation n+1 key; the control server still never sees it. Typing characters shown on screen would prove nothing (owner, Q3). Until then nothing changes in any storage, and Cancel just forgets the new key. | "Saved" |
| 3 | `adding` | Each storage in turn: `restic key add`, authenticated with the current key. Restic gives the new key its id only when it is added, so the id cannot be recorded first. After a restart, the helper **first tries to open the repository with the new password**. If that works, the key is already there and is not added again; the id is then read from `restic key list` while opened with the new password, where restic marks the key in use, and recorded. New backups keep using the current key throughout. | "Adding the new key: 1 of 2 storages" |
| 4 | `proving` | Each storage: open it with **only the new key**, list its points, and run the existing restore test on the newest point of each part. A failure stops here (see below). | "Proving: restore test of pg … passed" |
| 5 | `switching` | Backups pause **only here** (owner, Q2): running backups finish, and new runs wait. The current generation becomes n+1 for restic. For each database, **WAL switches first**, to the new key and prefix at a segment boundary, **then** the new-key base backup is taken (above). A server offline at this step keeps archiving under the old key; when it returns, the helper does the same for it, switch first and then its base, before its backups resume, and the earlier key's "until" date is counted from **its** switch, so it waits for the last server. Backups then resume. | "Switching" |
| 5b | `platform` | A **control server backup runs and must succeed**: its database dump holds `backup_key_wraps` with generation n+1. Until one does, step 6 waits (below). | "Backing up the control server with the new key" |
| 6 | `removing` | Each storage: opened **with the new password** (restic will not remove the key in use, so the old one is never the one in use here), then `restic key remove` of the old key's id, read from `key list`. This is retried until it is done on every storage. | "Removing the old key: 2 of 2" |
| 7 | `done` | The old key's wrap becomes "earlier key, kept for point-in-time until <date>". The bucket map README is written again. | "Changed. Your old kit no longer opens these backups." |

Step 6 runs only when both of these hold:
- **every** storage has passed step 4;
- a control server backup containing the n+1 wraps has succeeded (step 5b).

Every server already holds the n+1 wrap from step 1, so no server, online or not, holds step 6
back.

## Key generations (`backup_key_wraps`)

Today the primary key is `(workspace_id, server_id)`, so a server can hold one wrap. A migration
(1.8.0 numbering, 00120 or later) changes this:
- It adds `generation int not null default 1`, and the key becomes
  `(workspace_id, server_id, generation)`.
- It adds `workspaces.backup_key_generation`, the generation backups use, and
  `workspaces.backup_key_earlier`, the generation kept only for point-in-time, and until when.

Which wraps a server gets:
- **During a change**, `ShareKey` gives a server that joins **both** generations: the current one
  for backups until step 5, and n+1 for everything after.

The code that has to learn generations:
- `WrappedFor` (`keys.go:192-199`): its signature **takes the generation** as a required
  argument, so any caller that is missed fails to build instead of picking a key. (After the
  primary-key change, its `QueryRow` would otherwise return any one row.) Restic jobs ask for
  `backup_key_generation`; a WAL fetch asks for the generation of its prefix. Every caller
  changes:
  - `pitrrestore.go:219` (the generation of each prefix it fetches);
  - `kit.go:92` (the current generation);
  - `deleted.go:772` (the **current** generation: restic always opens with the current
    password, which opens every point, old or new)
  - `generations.go:456` and `:531`;
  - `keys.go:248`, `ShareKey`'s wrap of the holder (each generation it is sharing);
  - `backup_handlers.go:255`;
  - and the callers listed below.

  **Every read of `backup_key_wraps` goes through one function that takes the generation.**
  Code that reads the table directly today changes to call it:
  - `storages.go:366`, which feeds the storage check that runs `restic init` on a missing
    repository (`agent/backup.go:311-314`): it asks for the **current** generation, so a storage
    added after a change is never set up with the retired key;
  - `restore.go:523` (the **current** generation; restic restores, `JobBackupRestore` included,
    always use `backup_key_generation`, because step 6 removes the old password and the current
    one opens every point. Only WAL fetches, `pitrrestore.go:219` and the `pitr.go` lookups, use
    the generation of the prefix they read);
  - `scheduler.go:467` and `:728` (the current generation).

  The existence checks ("does this server have a wrap") ask: `scheduler.go:309`, `:392`, `:409`
  and `keys.go:113` for the **current** generation; `keys.go:211-212` (`ShareKey`) for **each
  generation in use**, as below.
- `ShareKey` (`keys.go:204-276`): today it skips any server that has **any** wrap
  (`not exists … backup_key_wraps`). It must check **each generation in use** (the current one,
  n+1 during a change, and the earlier one while kept) and wrap whichever is missing.
- The wrap lookup in `pitr.go:100`: it takes the generation of the archive it reads or writes.
- The queries in `generations.go:400` and `:419` that ask whether a server has a wrap: they ask
  for the current generation.
- The key-making job in `keys.go` (`insert into backup_key_wraps`, about line 137): it writes the
  generation.
- `bucketmap.go`: the README names the generation and the WAL prefix of each.
- After step 7, a joining server gets the current generation, plus the earlier one while
  point-in-time still needs it.
- A job is sent the wrap of the generation it needs: restic jobs get the current generation; a
  WAL restore gets the generation its archive was written with.

## If it stops halfway

- **Control server restart.** It resumes from the recorded state. Steps 3 and 6 check `key list` before acting.
- **A storage is down.** Its step is retried, and the page names the storage: "Waiting for Backblaze B2: it did not answer at 14:02. Trying again every 10 minutes." Its backups go on with the current key, which still works everywhere.
  - The owners are told when a storage has been down for **24 hours** during a change. That is
    a notice only; nothing goes on by itself, and nothing is skipped.
  - While a removal is still pending on a storage, the **old kit** (during step 6), or the
    cancelled new kit (while cancelling), still opens that storage. The page says which kit, so
    nobody throws it away early.
- **The restore test fails in step 4.** The change stops and is reported. The new key is removed from every storage it was added to, and the current key stays as it was. Nothing was ever removed, so every point stays readable.
- **Cancel.** It is possible in steps 1 to 4 and undoes as above. After step 5 it is not offered. Steps 5 to 7 only finish what has been proven.
- **Cancel while a storage is down.** The new key may already be in a storage that cannot be
  reached right now. The n+1 wraps are **kept** until `restic key remove` of the new key is
  confirmed on **every** storage it was added to. The removal opens each repository with the
  **old** password, which is still the one in use, and removes the unused new one. The page
  shows "Cancelling: waiting for <storage>", and owners are told after 24 hours. The wraps are
  never dropped while a repository might still hold a key only they open.
- **During a change**, adding or removing a storage is refused with "Finish or cancel the key change first", and so is starting a second change.

## A control server restored from before the change

This is the serious case. The control server's own backup holds `backup_key_wraps`. If the
control server were restored from a backup made **before** step 6, it would hold only the old
key's wraps, and after step 6 only the new key opens the repositories, so every backup would be
unreadable. Two guards:

1. **Step 5b.** Step 6 never starts until a control server backup made **after** the n+1 wraps
   exist has succeeded. Any restore of the control server made after the old key was removed
   therefore has the new wraps.
2. **Entering a key from the kit on a rebuilt control server.** This is for an older restore, or
   a control server rebuilt from nothing. Settings, Backups gets an owner action,
   **"Use a key from a recovery kit"**:
   - The owner uploads the kit file. The browser opens it and sends the key **wrapped to a
     helper's public key**, never in plain form, as step 2 does.
   - The helper checks the key opens **each** storage's repository (`restic snapshots`).
   - Only then is it wrapped to every server as a **new current generation**.
   - The wraps it replaces are **kept as the earlier generation**, because older WAL archives may
     still need them, with the same until-date rule as after a change. They are dropped only
     once no WAL archive needs them.
   - The action is recorded in Activity, and the owners are told.
   - When the key opens no storage, it is refused with "This kit's key does not open
     <storage>", and nothing changes.

## What the person must save, and when

- **When.** The new kit is a **file to download** in step 1. It is proven saved by uploading it again in step 2. It is not shown again until step 7 is done; after that the normal "Show the recovery kit" shows it, with Activity.
- **What.** The new key and where each storage is, as today. It does **not** contain the earlier key. It says instead: "To go back by hand to a second before <date>, use your previous kit, until <date>."
- **The warning.** The page says, before Start: "Your current kit keeps working until the change finishes. After that it opens nothing. Keep the new one somewhere other than Stackstead and its servers."

## How the key reaches restic and WAL-G

- **restic:** by `RESTIC_PASSWORD_FILE`, a file only root can read, removed after the job, as
  `localrestic.go` does today. For `key add`, the new password goes in `--new-password-file`,
  also a file. Never a command-line argument.
- **WAL-G:** today only base backups and restore pass the key in a config file
  (`walgrestore.go:335-343`); archiving (wal-push) and `WALG.Run` pass `WALG_LIBSODIUM_KEY` in
  the process environment (`walg.go:90`, `:603`, `:621`). This change **moves them to a config
  file** too, written for that one run, only root can read it, removed after. No WAL-G run gets
  the key from the environment or a command-line argument.
- Neither key is ever written to a log, an Activity line, an error message or a job's
  output. Errors name the storage and the step, never the key.

## Outside systems

**What it assumes, and whether each is true**
- That restic supports several passwords per repository. True: `key add`, `key list`, `key remove`.
- That each storage allows writing and deleting in `keys/`. True, because backups already write there.
- That WAL-G archives cannot be re-keyed. True, which is why the earlier key is kept.

**What happens on failure:** see "If it stops halfway".

**Is it Stackstead's job?** Yes. Stackstead holds the key and the only kit that opens these backups.

## Where it sits (V7 rules, #1039)

It goes on the workspace's Settings, Backups, on the existing recovery kit line, as an action "Change the key". The steps are shown in a dialog. No new screen is drawn.

## Tests (when built)

- A restic repository with points made under the old key is readable with the new key after step 3. It is still readable with the new key only after step 6. With the old key after step 6, it is refused.
- Restarting at each state resumes without adding a second key or removing a key twice.
- A restore-test failure in step 4 removes the new key, and the old key opens everything.
- A storage down in steps 3 and 6 waits and retries, and backups keep running under the current key.
- A WAL file from before the change restores with the earlier key, and one from after with the new key.
- Refusals: a non-owner, the assistant, a wrong password, a wrong code, a second change, adding a storage during a change.
- Step 6 waits until a control server backup with the n+1 wraps has succeeded.
- Start is refused while the control server backup is off.
- A server offline for the whole change gets the n+1 wrap in step 1; when it returns it switches
  WAL first, then takes its base, and the earlier key's date waits for it.
- Generation 1 reads from today's prefix with nothing moved; a control server rebuilt from
  nothing finds the highest `g<n>` in storage and does not reuse it.
- An old prefix is pruned only when its newest file is past the window.
- After "Use a key from a recovery kit", WAL from before it still restores with the kept
  earlier generation.
- "Use a key from a recovery kit" on a control server restored from before the change opens
  every storage. A wrong kit is refused.
- A server joining mid-change gets both generations.
- After a change and step 6, a point made before the change restores, from the app and from a
  deleted app, with the current generation.
- At the switch, WAL moves to the new prefix and key first, then the new base is taken. A restore
  to a second before the switch, to one between the switch and the end of the new base, and to
  one after it all work, the middle one fetching from both prefixes with both keys.
- After a restart in step 3, the new password is tried before a second `key add`.
- Cancelling while a storage is down keeps the n+1 wraps until removal is confirmed there.
- A process listing during each job shows no key; logs and errors contain none.

## Questions for the review and the owner

Answered by the owner on 2026-12-04, "All as recommended":
1. A new repository is its own design, later. This design adds rotating each storage's access
   keys when someone may also have read the storage.
2. Backups pause only during the switch.
3. Not the last 6 characters: the downloaded kit file is uploaded again.
4. The control server's own key is later, in its own issue.
5. (Round 3, owner: "Drop it") No offline-server wait and no "go on without" choice: step 1
   wraps the new key to every server at once.
6. (Round 3, owner: "Refuse to start") Start is refused until the control server backup is on.

## What the build found (part 2, steps 1 to 5b)

Built in `internal/backups/keychange.go`, `internal/agent/keychange.go`,
`internal/bucketrules/keygen.go` and migration 00131. Where the build is
more exact than the text above:

- **States.** `saved` is not a state of its own: uploading the kit again
  moves the change from `making` straight to `adding`. A failed step 4 goes
  through `cancelling` (the new key is taken out of each storage) and ends
  `failed`, with the reason kept.
- **Step 1 and a storage that does not answer.** The new generation's
  number is read from every storage's point-in-time folders (the `g<n>`
  folders) before the key is made. A storage that does not answer stops the
  start with "Waiting for <storage>: it did not answer … start again when it
  answers": the start is one request from the dialog, so it does not wait
  in the background. The bucket's README is not read for the number: it is
  written from the same records, and the folders themselves are what a
  rebuilt control server cannot fake.
- **Step 2.** The browser wraps the key it read from the uploaded kit to
  the server that made the key, and that server compares it with its own
  wrap (`keySame`, constant time).
- **Step 4.** The "restore test" is restic reading back every file of the
  newest restore point of each part (database, volumes, settings) with the
  new key alone (`restic dump … /`): restic checks each piece it reads
  against its hash, so a point that reads back whole is one the new key
  restores. A failure on the key or the data stops the change; a storage
  that does not answer is only tried again.
- **Step 5, the switch.** Each database's generation of changes ends
  (reason `key`) and the next starts on the same timeline, under
  `…/<generation>/g<n+1>`. The helper sends whole WAL files, so the
  segment boundary is each file: every file is whole in exactly one place.
  The new place's base backup starts only once its server has reported
  sending there, so every change the new base needs is under the new key
  (WAL first, then the base). A server that is offline at the switch keeps
  spooling; when it returns, its files go to the new place, and its base
  backup is taken then.
- **Restores across the switch.** A generation that a key change ended
  reaches as far as the generations after it on its timeline. A second
  between the switch and the new base is built from the old base, reading
  the old place with the earlier key and then the new place with the new
  key; a second after the new base, from the new place alone.
- **Keeping the old place.** A generation a key change ended is removed
  only once the 7-day window has passed the first base backup of a later
  generation of its timeline, not 7 days after the switch, so a late base
  (a server offline for days) never leaves a gap.
- **Step 5b.** It waits for a succeeded control server database backup
  queued after the switch, and asks for one at most once an hour.
- **One earlier key at a time.** A next change is refused while the last
  change's earlier key is still kept for going back, so a kept key is never
  pushed out of the generations shared with new servers.
- **Step 6 and 7** (removing the old key, the earlier key's date) and
  "Use a key from a recovery kit" come in part 3, with the screens.

## What the build found (part 3, step 6, the end, the screen)

- Step 6 starts only when step 5b passes (a control server backup queued after the switch succeeded); the state then moves to `removing`, and `told_down_at` is cleared so a storage down during step 6 is told about after 24 hours on its own.
- Each storage is opened with the new key alone and the old key is removed by the id step 3 read (`old_key_id`); a key already gone counts as removed. A server or storage that does not answer is tried every 10 minutes and shown on the storage's line; nothing is skipped.
- The end: state `done`, message "Changed. Your old kit no longer opens these backups.", the owners are told and Activity says so. The earlier key is kept for restores until the restore window passes the last database's first base backup with the new key; until every database has one, its end stays unset (kept), and a scheduler step sets it once they do.
- The screen is a "Change the key" action beside "Show recovery key" in the recovery key panel (Settings, Backups), with the steps in one dialog, as this design placed it. The new kit is shown only in the dialog that started the change: if it closes before the kit is uploaded again, the change is cancelled and started again.
- Not built here: "Use a key from a recovery kit".
