# An app's Settings, second version (#1025)

Drawing: `redesign/v6/views/settings2.js` (`#/app/telema/settings-2`), chosen by the owner on 2026-11-29 ("It's good"). Study: `redesign/README.md`, "Settings: where every setting lives".

**What changed**
- The Settings tab opens with the same part picker as Variables, Deployments and Logs, **The app** first. The address carries both: `?part=<name>&sec=<group>`.
- **The app**: General (name, what it is, runs on), Code & build (one build for every part; the branch links to Environments), Deploy behaviour (release command, deploy group), Backups (the workspace plan it follows with a link to change it on Backups, the parts it includes, PostgreSQL's every-change saving), Notifications, Its parts (each links to its own settings), Danger zone (one Delete for the app and all its parts).
- **A part that runs code**: How it runs (name, start command, port, user, schedule, stop time, and its own image when it is not the app's build), Health & restarts (with No downtime), Memory, CPU & copies, Visitors (a link to Domains), Danger zone (Delete this part).
- **A database**: Engine & version, Who reaches it (linked parts, users, tunnel), Backups (a link), Danger zone. **Plain data part**: Image, Backups, Danger zone.
- Find a setting and Only what I changed look at the app and every part; each hit is named "Web · Memory, CPU & copies". A part's change toasts and the changes bar's Review say "Web · Start command".
- The app's name moved from the Danger zone to General. Part names and part deletes left the app's Danger zone.
- A database-only app has no Code & build or Deploy behaviour.

**Where**: `routes/apps/AppSettings.tsx` (rebuilt), `routes/settings/engine.tsx` (picker slot, search across scopes, `Line.scope`), `components/part-pick.tsx` (`everyLabel`), `routes/apps/changes.ts` and `part/StagedBar.tsx` (`changeName`), `part-panel.tsx` (Add a check opens Health), `part/Runs.tsx` (schedule opens How it runs). What each line saves and the atomic app delete (#1015, #1023) are unchanged. Old `?sec=` addresses (`parts`, `code`, `jobs`, `links`, `connect`, `notifications`) still open the right group, and `?part=` takes a name or an id.

**How it was checked**: new `routes/apps/app-settings.test.tsx` (11 tests), updated project, service, database, shell, pieces and changes-bar tests, `tsc -b`, Biome, the full web suite, `npm run build`. Screenshots (The app, Web, PostgreSQL) are in the PR.

**Left out because the server cannot do it** (no "Coming soon" drawn): Stop and Protect from deletion, Memory and CPU for a database, build on another server, build cache, deploy on every push, deploy hold and kept versions, upload size and other Visitors lines, previews. The part panel already has Settings, Logs and Terminal opening on the part.

**For the release notes**: An app's Settings now has a part picker: the app's shared settings first, then each part's own, with one home per setting and nothing greyed out.
