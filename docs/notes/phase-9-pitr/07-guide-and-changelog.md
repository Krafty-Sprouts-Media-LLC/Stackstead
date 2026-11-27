# PITR task 7: guide, changelog and the acceptance list

Parent #685. Builds on task 6 (#704).

## What it does

- **Guide.** `docs/site/src/content/docs/backups.md` has a new section, "Going back to any second". It covers:
  - what is sent and where;
  - that the key stays on your servers;
  - Turn on, and its one restart;
  - how far back you can go, and how that is measured;
  - naming a moment;
  - restoring to a second or a moment, including the idle tail, files and Redis from the nightly backup, a copy never archiving, and a new start after apply or Undo;
  - when sending stops;
  - what the disk guard does, and why.

  "When something goes wrong" gains the two refusals people will meet. "What is next" no longer lists point-in-time restore.
- **CHANGELOG** under [Unreleased]:
  - In "Before you update": existing databases need Turn on (one restart), going back starts after that night's base backup, and the changes use storage.
  - In "Added": going back to any second, Name this moment, and the alert.
- **Acceptance list for the owner, on a real server:** #705.

## Tests

None; this changes words only. The docs site's own check runs in CI.

## Questions for review

None.
