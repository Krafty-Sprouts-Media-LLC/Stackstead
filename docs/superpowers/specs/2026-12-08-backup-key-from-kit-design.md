# Give a server the backup key from the recovery kit (#1629)

Status: proposed, for the owner's approval. 2026-12-08.

## Why

Every backup is locked with the workspace's backup key. Each server holds the key wrapped to its own
lock (`backup_key_wraps`); the control server never holds it in plain form. A server that joins gets the
key only from another server that holds it, with both online (`ShareKey`, `internal/backups/keys.go`).

On the owner's workspace the only holder, test001, is gone. serverla waits for the key, and
wheelsinquirer on serverla has never been backed up: its runs sit queued as "Backing up… 0%", then are
skipped after 2 hours. Changing the key can't help: adding a new key to a storage needs the current key
on an online server. The recovery kit holds the key, but nothing in Stackstead takes it back. So once
every holder is lost, no server in that workspace can back up again.

## Goals

- An owner can give a waiting server the key from the recovery kit, in the dashboard.
- The control server never sees the key: as in the key change's kit step, the browser wraps it to the
  server's own public key and sends only the wrap.
- A wrong or old kit is refused before anything is saved: the server proves the key by opening the
  workspace's storage with it.
- The waiting is said at once, with the way out, instead of "Backing up… 0%".

## Not in this

- Restoring backups with the kit outside Stackstead (the kit's README already covers it).
- Changing who may hold the key, or the key change itself.
- A mid-change workspace (more than one key generation in use): refused, "Finish or cancel the key
  change first."

## How

1. **Where.** The recovery key panel (Settings, Backups, The recovery key, Open). Under "Waiting for
   it: serverla", when no server that holds the key is online, a button **Give it from your recovery
   kit**. Owners only (`RoleOwner`); never the assistant (`RiskNeverAI`), as the key change's actions.
2. **Sign-in check.** As starting a key change does: the owner's password, and their two-step code
   when it is on. The key can open every backup; a stolen session alone must not be enough.
3. **In the browser.** The owner picks the kit file. `keyFromKit` reads the key, and `wrap` (both in
   `web/src/lib/keywrap`) wraps it to the waiting server's public key from `helper_backup_keys`, which
   the key panel's API now returns. Only the wrap leaves the browser.
4. **Proof on the server.** A new action `backup.key.give` sends the waiting server a storage check
   with the wrap as its key and **open only**: `JobStorageCheck` with a new `OpenOnly` flag, under
   which the helper never starts a new repository. It opens each storage the workspace's current key
   generation is in. Every one opening proves the key. Any "wrong password" means a wrong or old kit:
   refused, nothing saved, and the panel says "This kit does not open your backups. Use the newest kit
   you saved." A storage that can't be reached is refused too ("Could not reach Cloudflare R2 to check
   the kit: …"), never taken as proof.
5. **Save.** Only after the proof: the wrap is stored in `backup_key_wraps` for that server and the
   current generation, in one transaction with the Activity line ("Gave serverla the backup key from
   the recovery kit"). The scheduler starts the waiting runs within a minute. From then on serverla can
   share the key with servers that join later.
6. **If there is no storage yet,** there is nothing to prove against: the button is not offered, and
   the panel says the key is made again when the first storage passes its test.

## Saying it at once

- A queued run whose server has no wrap shows **Waiting for the backup key** on Backups and on the
  app's Backups. The reason: "No server that holds it is online (test001 holds it). Give it from your
  recovery kit, or bring test001 online." This replaces "Backing up… 0%".
- An alert when a server has waited for the key for 10 minutes. It closes once the server gets it.
- The key panel warns when only one server holds the key: "Only test001 holds it. If test001 is lost,
  only the recovery kit can give it again."

## What can go wrong, and what happens

| Case | Result |
|---|---|
| Wrong or old kit | The storage won't open: refused, nothing saved, said plainly. |
| Storage unreachable | Refused with the storage's own error; try again. |
| Server offline when giving | Refused before anything is sent: "serverla must be online to check the kit." |
| A key change is under way | Refused: "Finish or cancel the key change first." |
| Two owners give at once | The save is one statement with `on conflict do nothing`; the second sees it is held already. |
| The control server is compromised | Not defended, the same as the key change's confirm step: it serves the dashboard's code and the server's public key, so it could swap the key or read the kit. What holds is that the key never lands in the control server's stored data, logs or Activity: only a wrap to serverla is stored. |

## Tests

- **Helper:** `OpenOnly` never initialises a repository. A wrong key fails as "wrong password", and
  the right one opens.
- **Control:**
  - right kit: the wrap is saved, and the waiting runs start;
  - wrong kit: nothing is saved;
  - offline server, a key change under way, and a non-owner: all refused;
  - the assistant can't call it.
- **Web:** the button appears only when no holder is online. The kit is read and wrapped in the
  browser, and the request holds only the wrap (no key in the body).
- **Real:** on a real restic storage, give a fresh helper the key from the kit, and its first backup
  runs.

## Review

Security-critical: a full Opus review of the code, and a check of this design before building.
