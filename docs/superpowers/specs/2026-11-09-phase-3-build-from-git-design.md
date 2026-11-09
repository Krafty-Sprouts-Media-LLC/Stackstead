# Phase 3 design: Build from Git

Status: approved by the owner (2026-11-09). It builds on the platform design (`2026-11-05-stackstead-platform-design.md`, "the spec") and the Phase 2 design (`2026-11-06-phase-2-run-services-design.md`). Where this document differs from them, it says so and this document wins. The questions behind it, the owner's answers and the evidence are in `docs/notes/phase-3-brainstorm.md`. Every decision below was checked against the reference platforms' code in `.references/`; section 15 says what was taken from which and what Stackstead does better.

## 1. Intent

Phase 3 lets Stackstead build an app's images from its Git repository, on the app's own server, and deploy them on every push.

**The problem.** The owner's pain with Dokploy today is the time from push to live: about 15 minutes. Measured on the owner's repositories (medians of recent GitHub Actions runs): 3.7 to 16.6 minutes. Almost all of it is Docker image builds on GitHub's runners, often several images one after another (one repository builds six); the Dokploy rollout is 45 to 90 seconds. The owner's apps are evidence, not the target: Stackstead stays general.

**The bar (owner agreed), push to live, on a server like the owner's (16 vCPU, 32 GB, 320 GB) with a warm build cache:**
- a code-only change is live in **about 2 minutes**;
- a dependency change in **about 5 minutes**;
- the first build, or one after the cache is cleared, takes as long as it needs, and the screen says so.

On a small server (2 vCPU) builds are slower, and that is expected.

**Success** is the acceptance run in section 13.

## 2. Goals, non-goals, anti-goals

**Goals:**
- Connect GitHub through a GitHub App made for this installation in one click; no personal tokens.
- Build from a Dockerfile, several images side by side, from a warm cache, on the app's own server, within limits that keep the apps fast.
- Deploy on push to the branch an environment follows, only for the services whose files changed, and only once the commit's GitHub checks pass.
- A snapshot of linked PostgreSQL databases before a release step, with a restore.
- A pipeline screen that shows where the time goes and explains failures.
- Report back to GitHub: a check per service and a deployment per environment.
- Move a service between "built elsewhere, from a registry" and "built here, from Git" and back, without losing anything.
- Promote the exact image to an environment on another server, and roll back to any of the last 5 images, without a registry.
- Building without a Dockerfile (Railpack), second (section 6.6).
- **First, before any of this:** fix the five blocking deploy bugs of 0.2.0-rc.1 (#132 to #136). Done on 2026-11-09 (section 4).

**Non-goals (later):**
- Other Git hosts (GitLab, Gitea, Bitbucket).
- Preview environments per pull request, and pull request comments (v1.x).
- A separate build server (the spec's "builds" role stays possible; not needed now).
- Scheduled backups (Phase 4); the release snapshot is a quick undo, not a backup.
- Running GitHub Actions runners.

**Anti-goals (failure even if it technically works):**
- **Shaped around the owner's apps.**
- **A deploy that goes live past failing checks**, or a check Stackstead reports on the wrong commit.
- **Two deploys for one push** (a CI deploy call and a Git build both reacting).
- **Secrets leaking:** the app's keys, installation tokens or registry passwords in logs, clone addresses, images, deployment records or error messages.
- **Builds slowing the apps down** beyond the limits the server shows.
- **A silent rebuild** where the person asked for the exact image.
- **Container jargon in the default view** (Phase 2's rule stands).

## 3. Constraints

- Phase 2's constraints stand: systems, Docker Engine 29.x, Caddy 2.11.x, one server per environment, roles, project access, actions with Activity, workspaces separate.
- **The control server must be reachable from GitHub** over HTTPS for webhooks (it already has a public address; Phase 1).
- **GitHub Enterprise** addresses are supported from the start (a base address on the connection), though tested only against github.com.
- **BuildKit.** Docker's built-in builder ignores per-build CPU and memory limits, so builds run in a dedicated BuildKit builder container (section 6.2).
- **Small servers** (2 vCPU, 4 GB) must still build; slowly is fine, out of memory is not.

## 4. Starting point: the five blocking bugs (done)

Fixed, tested on CI (the new tests failed on the old code and pass on the new) and committed on 2026-11-09:
- #134 apps answer while the helper restarts (the name answerer is its own service, `stackstead-names`);
- #133 running apps change only with a deploy (each deploy records exactly what it sent; values that changed since show as waiting for the service's next deploy);
- #132 a push during a deploy keeps the deploy's new copies;
- #135 a switch that never reached the server fails the deploy and stops nothing old;
- #136 deploy tokens follow their creator's project limits.

## 5. GitHub

### 5.1 The app (owner agreed)
- **One GitHub App per Stackstead installation**, created from a manifest: Settings, Integrations, "Connect GitHub" opens GitHub with the app filled in; the person picks the account or organisation and confirms; GitHub hands the app's keys to the control server. A "replace the app" path re-creates it (for a lost key or a moved organisation).
- **Setup safety:** a random, single-use state, bound to the person and the action, valid for 10 minutes, stored only as a hash, sent on GitHub's `/settings/apps/new?state=` address (GitHub refuses a state inside the redirect address). A second conversion is refused once keys exist. The installation id is checked with GitHub before it is saved: GitHub must know it, the person who installed must be able to reach it, and that person must manage (admin) every repository it covers; an installation with no repositories is refused (#160). Reaching it is not enough because GitHub lists an installation for anyone who can read one of its repositories, while its token reads all of them. The id on GitHub's return address can be made up, so the app asks for the person's authorisation during install, and the control server uses the one-time code GitHub returns to ask GitHub which installations that person can reach (#157). That token is used once and never stored.
- **Keys** (private key, webhook secret, client secret) are encrypted with the instance key, like every other secret.
- **Permissions, the fewest that work:** contents read, metadata read, commit statuses read, checks write, deployments write. **Events:** push, check_suite, check_run, installation, installation_repositories.
- **Installations:** an installation belongs to one workspace; its repositories are listed and kept in step through installation events. Uninstalling or suspending is handled: affected services show "GitHub access was removed" and stop deploying on push.

### 5.2 Webhooks
- One address on the control server. The app is found by GitHub's app id header; the signature is checked on the raw body, in constant time, before anything is parsed, with a 25 MB cap.
- **Each delivery id is recorded.** A redelivery never deploys twice; a delivery that failed on our side can be taken again.
- Unknown repositories, branches and events answer 200 and are recorded in the trigger log (Phase 2), never 500.
- `[skip ci]` and `[skip deploy]` in the head commit message are honoured, and the trigger log says so.

### 5.3 Reading the code
- Installation tokens are made from the app's key on the control server, cached until a minute before GitHub's expiry, and handed to the helper for one clone.
- **The token goes in an HTTP header** (`http.extraHeader`), never in the clone address, so it cannot reach logs or `.git/config`.
- Clones are shallow, of the one commit.

### 5.4 What goes back to GitHub
- **A Check Run per service** on the deployed commit ("Stackstead: booking-api"): queued, in progress (with the pipeline's current step), success, or failure with the reason and a link to the deployment. GitHub's "Re-run" on it means "deploy this commit again". Always the deployed commit, never the branch's latest.
- **A GitHub Deployment per environment** with the live address; older ones go inactive.
- **No pull request comments.**

## 6. Building

### 6.1 What a service builds (owner agreed)
- Each service chooses: repository, the branch its environment follows (production follows `main` by default; each environment chooses), the Dockerfile, the build folder, build arguments, and **watch paths**.
- One repository can feed several services, built side by side and deployed together through a deploy group with its release step (Phase 2).
- **Watch paths:** a service rebuilds only when files it cares about changed, compared with the **last deployed commit** through GitHub's compare API (so a failed deploy's changes are not missed), not only this push. No watch paths means every push.

### 6.2 Where builds run, and their limits (owner agreed)
- Builds run **on the app's own server**, in one dedicated BuildKit builder container per server that the helper manages.
- The builder holds the limits for all builds together, set from the server's size, shown in the server's settings, and editable by admins:

  | | Default | On 16 vCPU / 32 GB / 320 GB |
  |---|---|---|
  | CPU | half the server's, at low priority (apps get the CPU first) | 8 |
  | Memory | 40% of the server's, at most 12 GB (swap equal, so none) | 12 GB |
  | Build slots (builds at the same time) | one per 4 GB of build memory, 1 to 4 | 3 |
  | Build cache | 10% of the disk, at most 40 GB | 32 GB |

- These are ceilings, not reservations: with no build running, the apps have the whole server.
- A change to the limits applies to the next builds; running ones keep theirs.
- A push with more images than slots builds them in turns, shown as waiting on the timeline.

### 6.3 The build cache
- Kept by the builder's own clean-up rules: its size cap, at least 20% of the disk always free, layers unused for 14 days removed, oldest first. Docker 27 and older ignore the size cap, so the helper also cleans by age nightly.
- A free-space check before each build, with a plain message.
- Never a whole-cache wipe, never a clean-up while a build runs. The server page shows the cache's size and a "Clear the build cache" button (admins).

### 6.4 Images
- Built images stay on the server that built them, tagged `stackstead/<service>:<environment>-<sha7>-d<deployment>`. The deployment records the image's **digest**, never only the tag.
- Secrets never go into images: build arguments marked secret use BuildKit secret mounts, never `ARG`.

### 6.5 Logs
- Build output streams to the pipeline screen and is **kept with the deployment** (secrets masked, Phase 2's masker), so it is there after a reload or a restart. Each image's log is separate.

### 6.6 Building without a Dockerfile (my call: second)
- Railpack, pinned to an exact version, for services without a Dockerfile.
- It is the part that can slip to the next phase without hurting the move off Dokploy, so it is built after everything else in Phase 3.

## 7. From push to live (owner agreed)

1. A push arrives. Stackstead finds the affected services: repository, the branch their environment follows, watch paths. A commit or image already deploying is not queued again; a newer push to the same branch replaces a queued one.
2. **Clone** on the service's server.
3. **Build** each image side by side within the build slots, from cache.
4. **GitHub checks.** Building starts at once, in parallel with the commit's own checks, but going live waits until they pass. A per-service setting "Wait for GitHub checks before going live", on by default when the repository has checks:
   - both check runs and commit statuses are read (GitHub Actions reports through check runs; older tools through statuses); Stackstead's own check is ignored;
   - a repository with no checks goes on after a short grace period (30 s);
   - a failed check stops the deploy, nothing changes, and the deployment names and links the check;
   - a wait longer than 30 minutes stops the deploy and says so;
   - a newer push to the branch drops this wait (seelf's "outdated" notice on the screen);
   - owners and admins can "Go live without waiting" (recorded in Activity).
5. **Snapshot** of each linked PostgreSQL database, if the deploy has a release step (section 9).
6. **Release step** (Phase 2).
7. **Start and check, switch, stop old** (Phase 2, no downtime).
8. The result goes back to GitHub (section 5.4).
9. **Any failure leaves the running version**, and the deployment says where and why. "Retry from the failed step" reuses the built images.

## 8. A service's source (owner agreed)

- A service keeps **both sources side by side**: registry (image, tag, login, watching) and Git (installation, repository, branch, Dockerfile, build folder, watch paths, build arguments), with one active. Switching back loses nothing.
- Domains, variables, volumes, ports, health check, copies and history belong to the service and stay.
- **Switching changes nothing that runs;** the dashboard offers "Deploy now". Switching to Git first checks the repository can be reached and the Dockerfile exists.
- **Each source deploys only its own way:** registry through the dashboard, CI deploy tokens and registry watching; Git through pushes. A CI deploy call on a Git-built service is refused (409) with a message saying why and what to remove from the workflow. Switching turns the other source's automatic deploys off.
- Each deployment records its source, the image digest and, when built from Git, the commit. History entries say "Built from Git" or "From registry"; a rollback across them says so. Deployment records never hold passwords.

## 9. Snapshot before a release step (owner agreed)

- **When:** only when a deploy has a release step and its app is linked to a PostgreSQL database (Redis is a cache and is skipped). Taken after the build and checks succeed, right before the release step.
- **How:** `pg_dump` in its own custom format (already compressed), streamed out of the database's container to `/var/lib/stackstead/snapshots/<database>/` on the same server, written as a partial file and renamed when complete, with a record of size, checksum, PostgreSQL version and commit. A dump far smaller than earlier ones counts as failed.
- **Kept:** the last 3 per database; older ones are removed only after the new one succeeds.
- **Big databases:** over 10 GB (checked with the database's own size first) are not snapshotted; the deploy log says so and asks to continue or cancel.
- **If the snapshot fails:** retry, go on without it, or cancel. The release step never starts while a dump is still running.
- **Restore:** each deployment shows the snapshot taken before its release with a Restore button (owners and admins, typing the database name). It stops the linked apps, closes leftover connections, restores **in one transaction** (a failed restore changes nothing), starts the apps, and offers to roll the app back to the previous version too.

## 10. Images across servers (owner agreed)

- **Promoting** to an environment on another server copies the image through Stackstead's own connections (helper to control server to helper, mTLS); nothing is exposed and no registry runs. Only the layers the other server lacks are sent, compressed; the receiving server checks the digest before using the image.
- **Rollback:** each service's last 5 images are protected from clean-up (this replaces Phase 2's "last 5 from the past 24 hours" for built images). If one is gone anyway, rollback offers to copy it from a server that has it, or to rebuild that commit, labelled as a rebuild. Never a silent rebuild.
- **Optional registry** (GitHub's, Docker Hub, Amazon's): every build is also pushed there. The password is encrypted, passed per operation, never written to a server's disk; tags never change once pushed, never `:latest`; the repository is checked to exist first.

## 11. The pipeline screen (owner chose the timeline)

The design is `demo/pipeline-v2.html` (static; opens in a browser). The card version (`demo/pipeline.html`) was set aside.
- **Header:** the commit (linked), message, author, branch, pull request, what started it, the deploy group, the state and elapsed time, and the actions for that state: Cancel; Go live without waiting; Retry from the failed step; Redeploy; Roll back.
- **Timeline:** one row per step in order; steps with parts unfold beneath them (each image under Build with its slot, each GitHub check, each service under Start). Each row has a bar on one shared time axis that shows **waiting** (striped) apart from **running**, and a "now" line while it runs.
- **Log beside it:** clicking any row opens its log in a panel beside the timeline: search, follow while live, download with secrets removed, the whole log, and when it started, waited and took. The failed or running row is chosen by itself.
- **Banners:** a failure (what happened in plain words, what still runs, how to fix, the snapshot to restore, the full error one click away); waiting for checks; a newer push that replaces this one.
- The browser tab title shows the state. A running-deploys indicator in the top bar links here.
- On a phone the timeline and the log stack.

## 12. Servers and helpers

- The helper manages the builder container (create, limits, clean-up rules, nightly age clean-up on old Docker), clones with the token it is given, runs builds, streams logs, copies images to and from the control server, and takes and restores snapshots. All of it through jobs over the existing connection.
- The server page gains a "Builds" section: the limits (editable by admins), the cache's size and "Clear the build cache", and builds running now.
- Helpers update themselves (Phase 2), so existing servers gain this without reinstalling.

## 13. Acceptance (what "done" means)

When Phase 3 reaches it (the server is decided then; `docs/notes/phase-3-brainstorm.md`, "Later, not blocking"):
1. Connect GitHub from a fresh install; a push to a sample repository (several Dockerfiles, a release step, a PostgreSQL database) deploys only the services whose files changed.
2. On a server like the owner's, with a warm cache: a code-only change live in about 2 minutes, a dependency change in about 5; timings recorded.
3. A failing GitHub check stops the deploy; a passing one lets it go live; GitHub shows the checks and the deployment.
4. A failing migration: the snapshot is taken, the deploy fails at the release step with a plain reason, the old version keeps serving, and Restore brings the data back.
5. A service moves from registry to Git and back with nothing lost; a CI deploy call on the Git-built service is refused.
6. Promote to an environment on a second server copies the exact image (same digest); rollback after the image was pruned offers the copy.
7. Two pushes in quick succession: one deploy goes live, the other is dropped or replaces it, never both.
8. The secrets check of Phase 2, extended: no token, key or password in any log, clone address, image layer or record.
9. A small 2 vCPU server builds the sample without running out of memory.

## 14. Left to the builder

- The data model for sources, builds, build logs and snapshots, and their migrations.
- The exact BuildKit configuration (driver options, garbage-collection rules) within section 6.
- How logs are stored (size limits, compression) as long as they survive restarts and mask secrets.
- The order of work, as long as Railpack comes last.

## 15. Calls made in this design, and where they come from

| Decision | Taken from | Stackstead does better |
|---|---|---|
| One app per install, manifest flow | all nine references | safe state (Dokploy, ZaneOps, Shokku get it wrong); keys encrypted (Dokploy, ZaneOps, Shokku do not) |
| Fewest permissions | Zeabur | Temps and Openship ask for admin and write rights |
| Delivery ids recorded | Openship | the others can deploy twice |
| Watch paths against the last deployed commit | Openship, Coolify | |
| Check Runs with Re-run as redeploy | Openship | on the deployed commit (Stormkit reports on the branch head) |
| GitHub Deployments | none | ours |
| Waiting for GitHub checks | none (Reguant reads only statuses) | checks and statuses, grace, timeout, newer push |
| Token in a header | | several put it in the clone address |
| Builder container holds the limits | Openship | Temps and ZaneOps limits do nothing |
| Cache rules, free-space check | Openship, Zeabur, Temps, ZaneOps | never a whole-cache wipe (Coolify) |
| Build slots | Coolify, Temps | sized from build memory |
| Snapshot before the release step | Openship (opt-in, at deploy start) | automatic, taken right before the release, restore stops the apps and offers the app rollback |
| Restore in one transaction | Coolify | Dokploy can leave half the data |
| Both sources side by side | HivePaaS | no deploy on save; no double deploys (Temps) |
| Images copied between servers | Temps, Openship | only missing layers, compressed, digest checked |
| Rollback offers copy or rebuild | Coolify rebuilds silently | never silent |
| Timeline with waiting apart from running | Windmill | |
| Steps open on running or failed, failure explained | Temps, Zeabur | |
| Railpack second | my call | |

The owner agreed every decision above except Railpack's order, which is my call.
