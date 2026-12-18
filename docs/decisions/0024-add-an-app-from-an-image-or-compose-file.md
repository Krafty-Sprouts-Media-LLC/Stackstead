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

A Compose service name Stackstead cannot use is renamed (`plausible_events_db` becomes `plausible-events-db`). The old name is not kept as a network alias, because alias names allow only `a-z`, `0-9` and `-`. The note, and a To-do item on the app, say: anything that reaches it by its old name, including a default built into the image, must use the new name; set the variable that holds the address. (Plausible's image defaults `CLICKHOUSE_DATABASE_URL` to `plausible_events_db`, so it needs that variable set.) A system-made alias was weighed and left out: every settings save runs the alias check (`aliasName`), so a stored alias with an underscore would make the person's next edit of that part fail, and loosening the check changes what people may type. Keeping the old name is #1919.

### An unreadable image's registry gives no port box

The design says that when the registry is down or refuses, the page shows a port box to fill by hand. It does not. `app.create` from an image refuses whenever the registry cannot be read then, because the image's data folders are only what its registry says, and an app made without them would lose its data. A port box would therefore lead to a refusal. The page says what failed instead: wait and try again for a limit, a timeout or a server error; fix the login in Settings, Integrations, or the image's name and tag, for a login or an image that cannot be found; choose another image for one not built for the server. The port box stays only for an image that is read but names no port.

### A folder Stackstead cannot keep stops the app

The folders listed as "It keeps its data in" are exactly the folders the part gets. A folder that only needs tidying (`/data/` is `/data`) is tidied. One that cannot be kept (a space or `:` in its name, `/`, a relative path, more than 200 characters) is named in a warning, and `app.create` refuses, so no app is made without a folder it was shown. The proposal carries `canMake` and, when it is false, `cantMakeWhy` (the refusal's own words), set by the one function `app.create` refuses on, so the page disables Deploy without reading warning text (#1925).

### Smaller choices

- The proposal endpoint takes the source both flat (`{"kind":"image","image":…}`, as the design draws it) and nested (`{"source":{…},"name":…}`, as the plan writes it). The nested form wins when both are sent.
- A body that cannot be read answers 422 with plain words, as the rest of the API does, not the plan's 400.
- `app.create` from an image reads the registry again and refuses when it cannot, even if it could be read when the person pressed **Read it**. Trusting the browser's list of data folders instead would let a part be made without its volumes. For a timeout or a registry server error it says "Stackstead could not read Docker Hub just now, so nothing was made. Try again in a few minutes." For a rate limit it gives the limit's own advice (a saved login lifts it) and "Nothing was made." For a login that is needed or refused, an image that cannot be found (a registry address that does not exist included), an image not built for the server, a private address, or a refusal waiting will not change (another 4xx, a certificate Stackstead does not trust), it gives that reason and "Nothing was made." (#1927)
