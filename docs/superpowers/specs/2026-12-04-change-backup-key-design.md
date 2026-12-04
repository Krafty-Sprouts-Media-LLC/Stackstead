# Changing the backups' recovery key (#251): design

Status: **design for review and the owner's approval. Nothing is built until both.**

## What the key is today (checked in the code)

- **The key itself.** Each workspace has one backup key: 32 random bytes, made by a helper (`internal/backups/keys.go`).
- **Who holds it.** It is wrapped to every helper's own P-256 key pair (`backup_key_wraps`, `internal/keywrap`). The control server stores only the wrapped copies and never sees the key in plain form.
- **The kit.** The recovery kit (`kit.go`) shows the key to an owner's browser, through a one-time key pair.
- **It is restic's password** for each of the workspace's repositories, one for each storage (`RepoFor`). Restic does not encrypt data with the password. It encrypts with a **master key**, and each password only unlocks a copy of that master key, kept in the repository's `keys/` folder. A repository can hold several passwords at once (`restic key add`, `key list`, `key remove`).
- **Point-in-time archives** (WAL-G) do **not** use restic. Each database's libsodium key is **derived** from the backup key: HKDF, "stackstead wal-g v1 <service>" (`internal/agent/walg.go`). Libsodium has no key slots, so a WAL file can be read only with the key it was written with.
- **The control server's own backup** (`platform.go`) has its own key. It is **not** part of this change. (Question 4.)

## What "no backup ever becomes unreadable" means here

1. **Restic points.** They are never re-encrypted. The new password is added beside the old one, and both open the same master key. Every existing point is readable with the new password the moment it is added. The old password is removed only after the new one has been **proven** on every repository.
2. **WAL archives.** They cannot be re-keyed. The old key is **kept**, still wrapped only to helpers and never in plain form, as the "earlier key". It stays until the last WAL file written with it is past the point-in-time window and pruned. Each database starts a new base backup and timeline under the new key, so nothing written after the change needs the earlier key. A restore to a second before the change uses the earlier key, automatically. The new kit says so, and includes the earlier key while it is still needed.

## What changing the key protects against, said plainly

This changes the password, **not the master key**. Two cases:

- **It protects** when a kit was lost or shown to someone who never had the storage's keys. After the change, that kit opens nothing: the old password is gone from every repository.
- **It does not fully protect** when someone had **both** the old kit **and** read access to the storage while the old password was valid. They could have copied the master key, and the master key does not change.

For that second case only a **new repository** helps. New points would go to a new path with a new master key, and the old repository would be kept read-only until its points age out. This design builds only the password change. A "Start new backups under a new key" would be its own design. (Question 1.)

## Who may do it

- **Owners only.** It is a new action, `backup.key.change`, with `RiskNeverAI`, so the assistant can never propose it.
- **Re-authentication.** Before starting, the owner gives their password, plus a current code if two-step sign-in is on. These are the same checks as #36.
- **Records.** Activity records each step. Every owner of the workspace is told when it starts and when it ends or stops.

## The steps

The steps are recorded in a new table, `backup_key_changes`. It holds the workspace, the state, one status for each storage, the earlier key's id, and the new key's id in each repository. Each step can be run again safely, so a control server restart resumes from the recorded state.

| # | State | What happens | What the person sees |
|---|---|---|---|
| 1 | `making` | A helper that holds the key makes a new one. It is wrapped to every helper, as a second copy beside the current wrap, and to the owner's browser through a one-time key pair, as the kit does. | The **new kit** to save (below). |
| 2 | `saved` | The owner confirms they saved it by typing the new key's last 6 characters. Until then nothing changes in any storage, and Cancel just forgets the new key. | "Saved" |
| 3 | `adding` | Each storage in turn: `restic key add`, authenticated with the current key. The new key's id in that repository is recorded first, so a rerun checks `key list` instead of adding twice. New backups keep using the current key throughout. | "Adding the new key: 1 of 2 storages" |
| 4 | `proving` | Each storage: open it with **only the new key**, list its points, and run the existing restore test on the newest point of each part. A failure stops here (see below). | "Proving: restore test of pg … passed" |
| 5 | `switching` | Backups start using the new key. Running backups finish first, and new runs wait while the wraps switch. Then each database starts a new WAL-G base backup under its new derived key. | "Switching" |
| 6 | `removing` | Each storage: `restic key remove` of the old password's id. This is retried until it is done on every storage. | "Removing the old key: 2 of 2" |
| 7 | `done` | The old key's wrap becomes "earlier key, kept for point-in-time until <date>". The bucket map README is written again. | "Changed. Your old kit no longer opens these backups." |

Step 6 runs only when **every** storage has passed step 4 and **every** active server holds the new wrap. A server that is offline gets the new wrap through `ShareKey` when it returns. Until it has the new wrap, step 6 waits, because removing the old password before then would stop that server's backups.

## If it stops halfway

- **Control server restart.** It resumes from the recorded state. Steps 3 and 6 check `key list` before acting.
- **A storage is down.** Its step is retried, and the page names the storage: "Waiting for Backblaze B2: it did not answer at 14:02. Trying again every 10 minutes." Its backups go on with the current key, which still works everywhere.
- **The restore test fails in step 4.** The change stops and is reported. The new key is removed from every storage it was added to, and the current key stays as it was. Nothing was ever removed, so every point stays readable.
- **Cancel.** It is possible in steps 1 to 4 and undoes as above. After step 5 it is not offered. Steps 5 to 7 only finish what has been proven.
- **During a change**, adding or removing a storage is refused with "Finish or cancel the key change first", and so is starting a second change.

## What the person must save, and when

- **When.** The new kit is shown in step 1, once. It is not shown again until step 7 is done. After that the normal "Show the recovery kit" shows it, with Activity.
- **What.** The new key and where each storage is, as today. While WAL archives still need it, the kit also includes the **earlier key**, labelled "Needed only to go back to a second before <date>, until <date>".
- **The warning.** The page says, before Start: "Your current kit keeps working until the change finishes. After that it opens nothing. Keep the new one somewhere other than Stackstead and its servers."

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

## Questions for the review and the owner

1. Also build "Start new backups under a new key" (a new master key and repository), for the case where the storage itself may have been read? Default: no, its own design if wanted.
2. Should backups wait during step 5 only (as designed), or for the whole change? Default: step 5 only.
3. Is confirming the kit by typing its last 6 characters enough proof it was saved? Default: yes.
4. The control server's own backup key: change it the same way, in its own action? Default: later, its own issue.
