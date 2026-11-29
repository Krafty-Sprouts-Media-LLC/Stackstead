# 0011: A deploy of an app is its parts' deployments, one after another

**Context.** An app with several parts (Telema: web and worker) was deployed from the dashboard with one request per deploy group or lone part. They ran at the same time, the Deployments tab listed each as its own row and repeated everything per part, and a new database linked to two parts made the second request fail, because the first had already taken it along (#901, #908). The approved v6 drawing (`redesign/v6/views/deploys2.js`) shows each deploy once, a chip per part with how it did ("Worker waits for web"), and a **Partly failed** state saying which part kept which version.

**Decision.**
1. **One request deploys the app** (`deploy.start_app`, `POST /environments/{id}/deploy`): one deployment for each deploy group and one for each part on its own, as before, sharing a `batch_id`.
2. **They run one after another**, in the order of the parts. The next starts once the one before has ended, however it ended. A part that fails does not stop the parts after it.
3. **Each deployment is still all or nothing.** A deploy group, or a deployment that took a database along, goes live as one or not at all; nothing in the engine changed. So a part only ever keeps its version or goes live with the new one.
4. **A new database is taken along once**, by the first deployment whose part is linked to it; it is up before the next part starts.
5. **The app's list is read, not stored**: each part's result comes from the deployment's status, its start step and its snapshot; the version before is the part's last deployment that went live. Deploys from before this decision show the same way, each as its own entry.
6. **Partly failed** is a deploy where some parts went live and every part that did not still runs the version it had before. If a part failed with nothing running before, the deploy is **Failed**: the app is not all there.
7. **A rollback of a deploy** brings back each of its deployments that went live, as one new deploy; each rollback deployment names the deployment it brought back (`rollback_of`). A part that failed in that deploy is left as it is now.

**Why not one deployment for every part?** It would never partly fail, which is safer for parts that must run the same version. Those already belong in one deploy group, which is still one deployment. For separate parts, the owner's approved drawing wants each part's own result, and the dashboard's promise ("if anything fails, the version running now keeps serving") still holds per part.

**Consequences.**
- A deploy of an app with several separate parts takes longer: their start steps no longer overlap.
- Registry, CI and Git deploys are unchanged: they deploy one group, or one deployment of several groups for a push, so they are never partly failed.
