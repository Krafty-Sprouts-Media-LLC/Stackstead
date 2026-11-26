# G5 follow-up, part 1: Settings with no picker (audit item 19)

The drawing's Settings is one app-level page. Each part's lines sit in it, labelled by part name, with no picker (redesign/v6/views/apps.js, tabSettings).

Built: the app's Settings tab now shows each part in turn, headed by its name, each with its own settings pane. The section chosen in the address (sec=) applies to every part, so picking "Health & restarts" shows that section for each part. The picker is gone from this tab. Database parts keep their own pane.

Unchanged: AppSettings and DatabaseSettingsPane, so staged changes and their Reset behaviour stay as they were.

Not yet: Deployments keeps its picker for per-part rollback and runs (part 2 of this follow-up).
