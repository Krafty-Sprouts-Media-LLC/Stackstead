# G5 follow-up, part 2: Deployments with no picker (audit item 19)

The app's Deployments tab keeps its app-level list and Deploy button. Each part's own runs and deploys (scheduled runs, its deploy history, Roll back) now sit in a block for that part, headed by its name, in place of the part picker. Database parts stay off this tab, as before.

Unchanged: DeploymentsTab, RunsTab and the deploy dialog.

Rollback placement: inside each part's block, as proposed in the coordinator's brief (default).
