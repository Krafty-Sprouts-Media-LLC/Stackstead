# Add an app: its data from Dokploy: design

Builds on Add an app (`2026-11-21-add-an-app-design.md`, #435) and the Dokploy importer (`2026-11-18-phase-6-dokploy-importer-design.md`). Where this says otherwise, this wins for apps added from their repository.

## 1. Why

Telema and the owner's other apps run on Dokploy with real users and real data. Add an app makes them fresh, from their repositories, with empty databases. To move off Dokploy, the data has to come across, checked, with one short stop, exactly as the importer already does for whole Dokploy projects. Today the importer makes its own project from Dokploy's settings (running the image Dokploy last built), so an app added from its repository cannot use it.

## 2. Goals

- On the app Add an app made, one action: **Bring its data from Dokploy**.
- Each part that holds data (a PostgreSQL, a Redis, a volume) is matched to its Dokploy counterpart, proposed by name and kind, changeable.
- The importer's own copy, check and switch do the rest: copy while Dokploy keeps serving, the gating check after the last copy, one switch per app, Dokploy left as it was apart from the stopped services.

## 3. Non-goals

- Anything new in how data is copied, checked or switched: the importer's steps are used as they are.
- Building from Dokploy's settings: the app's parts, variables and sources stay those Add an app made from the repository.
- Variables from Dokploy: the app's variables come from Add an app. Values only Dokploy has (an API key, say) are pasted there; the report names those Dokploy has that the app does not, without their values.

## 4. Approaches (my call; the owner may overrule)

- **A. A move into an existing app** (chosen). The importer's connect step as it is (API key, the SSH line, the fingerprint), then, instead of making a project, its plan matches Dokploy's data items to the app's parts and records each match on the item (`import_items.service_id`, which the importer already uses). Copy, check and switch run unchanged.
- **B. Import from Dokploy first, then switch each part's source to Git.** Works today, but the app is made from Dokploy's settings, not the repository: none of what Add an app proposes (parts, defaults, the sorted variables) is used.
- **C. A copy step inside Add an app's page.** Mixes a long-running, resumable move into a page meant to finish in one go; a failed copy would leave a half-made page.

## 5. How it works

1. **Where it starts.** Add an app's last panel offers **Its data: start empty** (the default) or **bring it from Dokploy**. Choosing Dokploy makes the app as now, but starts only its databases (empty, waiting for the copy); the web and worker parts wait, so nothing writes to the new side and no job runs twice. The page then opens the move. The app's page also offers **Bring its data from Dokploy** while no move into it has switched.
2. **Connect** as the importer does: reuse an open connection to the same Dokploy, or make one (API key, SSH line, fingerprint).
3. **Match.** Stackstead lists the chosen Dokploy project's data items and proposes, for each part of the app that holds data, the item of the same kind with the closest name (`telema-db` for PostgreSQL, `telema-redis` for Redis, a volume mounted at the same path for a volume). Each match can be changed or set to **start empty**. A Dokploy item of a kind the part cannot take (MySQL for a PostgreSQL part) is not offered. The report says what Dokploy has that is not matched, and which of Dokploy's variables the app does not have.
4. **Copy, check, switch**: the importer's steps, per item, into the matched part. The switch stops the matched Dokploy services, copies what changed, checks it, then starts the app's web and worker parts on Stackstead. DNS stays the owner's, as in the importer.
5. **Finish** as the importer does: the key line removed, the keys deleted, the report kept.

## 6. Acceptance (the owner)

1. Add Telema with **bring it from Dokploy**: its PostgreSQL and Redis are matched to Dokploy's, its files volume to MinIO's data.
2. The copy runs while Telema keeps serving on Dokploy; the counts are shown.
3. The switch stops Telema on Dokploy, the check passes, Telema starts on Stackstead with every user and file there.

## 7. Settled by me

- Approach A.
- Only data items are matched; the app's parts are never replaced by Dokploy's.
- With data coming from Dokploy, the web and worker parts wait for the switch.
- A part may start empty even when a Dokploy item matches.
