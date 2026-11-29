# 0012: One deploy of a part at a time, whatever started it

**Context.** #908 and #926 stopped a second dashboard deploy of a part while one runs, with per-part locks held while the check and the write happen, and #956 gave Try again the same locks. Every other way to start a deploy (a rollback, a rollback of an app's deploy, a deploy from CI, a push, the registry watcher, promote) wrote its deployment with no lock and no check (#977). A rollback beside a deploy of the same parts interleaved with it part by part, so Web could end on the rollback and Worker on the new deploy; a CI deploy beside a retry could pass the retry's check, so the older version ran last and stayed live.

**Decision.**
1. **Every deploy is written through one place** (`Engine.createAll`, which `Create` uses). It locks every part of the whole deploy, and each new database it would take along, in one sorted order, until its transaction ends; then it checks; then it writes. An app's deploy is locked as one, never deployment by deployment, so two deploys sharing a part cannot deadlock.
2. **A deploy a person asks for is refused** while another deploy of any of its parts is queued, running or waiting: from the dashboard (deploy, deploy of the app, rollback, rollback of an app's deploy, promote, database settings), the assistant, MCP, and CI with a token. They hear at once, with the part's name. CI gets the usual refusal: `422`, code `invalid`, so the CI step fails and can be run again.
3. **Automatic deploys wait their turn**: a push from Git, the registry watcher, a restore switching to restored data, a restart with variables read again, and the deploys Stackstead starts itself (moving apps over). They are not dropped, because nobody is there to try again: they queue behind the one running, and pushes keep replacing their own older queued pushes as before. They still take the same locks, so a person's check never misses one being written.
4. **Try again** takes the same locks and is refused while any deploy of its parts is under way, older or newer.

**Why not queue everything?** A queued rollback or retry would run after whatever is running and could undo it without anyone choosing that. Why not refuse automatic deploys? A refused push or registry image would be lost until the next one.

**Consequences.**
- A CI step that used to wait in the queue behind a dashboard deploy now fails at once; it is run again once that deploy ends (documented in Deploy from CI).
- Changing a database's settings from the dashboard while that database is being deployed is refused, as a deploy is.
