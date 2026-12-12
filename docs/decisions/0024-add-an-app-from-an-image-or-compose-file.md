# 0024: Add an app from an image or a Compose file

Date: 2026-12-12. Issue: #192. Built for 2.0.0.

Status: decided by the owner on 2026-12-12.

## Where it differs from the design

The design is docs/superpowers/specs/2026-12-12-add-app-image-compose-design.md.

### A pasted Compose file's images are not watched yet

The design says an app made from a pasted Compose file has its images watched, and a new version is announced, not deployed. Stackstead's watching (`deploy_groups`) today always deploys, and follows one image per group. An announce-only mode and watching per image would need a migration, a branch in the watcher and a notification: about 150-300 lines and tests.

The owner (2026-12-12): ship 2.0.0 without it, and file it for later. It is #1918. Until then, an app from a Compose file is not watched at all; nothing is deployed behind the person's back.

An app made from one image is watched as designed: a numeric tag such as `:1` follows `1.*` and deploys new versions, and `:latest` or no tag is not watched. The person can turn it off: `app.create` takes `"watch": false`.

### A renamed service's old name is not kept

A Compose service name Stackstead cannot use is renamed (`plausible_events_db` becomes `plausible-events-db`). The old name is not kept as a network alias, because alias names allow only `a-z`, `0-9` and `-`. The note says that an address inside the file that still uses the old name must use the new one. Keeping the old name is #1919.

### Smaller choices

- The proposal endpoint takes the source both flat (`{"kind":"image","image":…}`, as the design draws it) and nested (`{"source":{…},"name":…}`, as the plan writes it). The nested form wins when both are sent.
- A body that cannot be read answers 422 with plain words, as the rest of the API does, not the plan's 400.
- `app.create` from an image refuses when the registry cannot be read at that moment, even if it could be read when the person pressed **Read it**: "Stackstead could not read Docker Hub just now, so nothing was made. Try again in a few minutes." Trusting the browser's list of data folders instead would let a part be made without its volumes.
