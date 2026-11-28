# An app's Settings as one page (#811)

The drawing (redesign/v6 settings.js `SETTINGS.app`) has one Settings page per
app. Live had one settings pane per part, stacked (note 30). Now:

- **One pane** for the app: Find a setting, Only what I changed, the sections
  beside the lines (`AppSettingsPane` in `routes/apps/AppSettings.tsx`).
- **Code & build, Health & restarts, Addresses, Deploy behaviour, Scheduled
  jobs** are the main part's: the part visitors reach, else the first that is
  not a database (`mainPart`). Another app part's lines follow in the same
  section, named for it ("ofelia: Image"); its Coming-soon lines are left out,
  as they would only repeat the main part's.
- **Code & build** has the drawing's rows: Comes from, Repository, Branch (set
  per environment, so Change opens Environments), Deploy on every push, Wait for
  GitHub's checks, Release command (the deploy group's), Builds run on, Build
  cache, Deploy from CI. "When a new version is out" shows only for an image.
- **Parts & resources** lists every part: memory, copies and CPU for app parts;
  engine and version (and Redis settings) for databases; Add a database once.
- **Databases' linked parts, users and tunnel** have no place in the drawing.
  They are kept as three sections after Parts & resources (Linked parts,
  Database users, Database tunnel), shown only when the app has a database.
  Ruling to confirm with the owner.
- **Danger zone**: the app's name, each part's name, Stop every part, each
  part's Delete, Delete the app.
- Variables and Domains are not settings sections any more: they are the app's
  own tabs.
- The settings engine (shared with server, control server and workspace
  settings) is matched to v6: a 200 px section list, 32 px items with the brand
  icon on the one open, 700 px lines of 52 px, 14.5 px section headings, and the
  switch at 36 × 21, green when on.
