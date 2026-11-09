# Phase 3 (Build from Git): brainstorm so far

Paused on 2026-11-07 at the owner's request; resume from "Still to settle". Not a design yet: when the questions below are settled, this becomes `docs/superpowers/specs/<date>-phase-3-build-from-git-design.md` for approval, then a plan.

## Why
The owner's pain with Dokploy today is **time from push to live: about 15 minutes**. Measured on the owner's repositories (GitHub Actions, "Build and Deploy (GHCR -> Dokploy)" workflows, recent successful runs, medians): yenimibo 16.6 min, Beleteye 11.2, Bingegy 10.8, almanica 10.1, Telema 9.3, Biribo 7.2, biobele 5.3, Plantnimals 3.7.

Almost all of it is **Docker image builds on GitHub's runners**; the Dokploy rollout is 45 to 90 s.
- yenimibo builds **six images one after another**: backend 339 s, frontend 185 s, generation worker 189 s, and three smaller workers of about 55 s each.
- Beleteye: type checks and tests about 3 min (a separate job), then one image build of 407 s, then 90 s of rollout and migrations.

The owner's apps are evidence, not the target: Stackstead stays general (standing rule).

## Decided
- **Speed targets** (owner agreed), push to live, on a server like the owner's (16 vCPU, 32 GB, 320 GB) with a warm build cache:
  - a code-only change is live in **about 2 minutes**;
  - a dependency change in **about 5 minutes**;
  - the first build, or one after the cache is cleared, takes as long as it needs, and the screen says so.
  These are measured in Phase 3's acceptance run. On a small server (2 vCPU) builds are slower, and that is expected.
- **Where builds run** (owner): on the **app's own server**, or on GitHub as today. A separate build server (the "builds" role in the platform design) stays possible but is not needed. Builds get an adjustable share of the server so apps stay responsive (see Build limits). The build cache stays on the server's disk. Several images from one push build side by side, up to the server's build slots.
- **Build limits** (owner agreed): set from the server's size, shown in the server's settings, and admins can change them. Builds run at low priority, so apps get the CPU first. Defaults: builds up to half the CPU; memory 40% of the server's, at most 12 GB (a build that runs out of memory fails, so this is the limit that matters); build cache 10% of the disk, at most 40 GB, oldest layers cleared first. On a 16 vCPU / 32 GB / 320 GB server: 8 CPU, 12 GB, 32 GB of cache. These are ceilings, not reservations: with no build running, apps have the whole server.
  - *How, from the references' code:* Docker's built-in builder ignores the CPU and memory limits of a build (Temps found and logged this; ZaneOps' CPU share is not a limit). So builds run in one dedicated builder container that holds the limits for all builds together, as Openship does (memory, the same as its swap, and a CPU quota), with a low CPU and disk weight for priority.
  - The cache is kept by the builder's own clean-up rules: its size cap, at least 20% of the disk always free, and layers unused for 14 days removed (Openship, Zeabur, Temps, ZaneOps). Before each build, a free-space check with a plain message. Never a whole-cache wipe (Coolify) and never a clean-up while a build runs. Docker 27 and older ignore the size cap, so a nightly clean-up does the same by age (Temps).
  - A change to the limits applies to the next builds; running ones keep theirs (Temps).
  - **Build slots** (owner agreed): how many builds run at the same time. All builds share the memory ceiling, so unlimited side by side is risky (Coolify and Temps default to 2, CapRover to 1). One slot per 4 GB of build memory, from 1 to 4: 3 on the owner's server, 1 on a small one; shown and editable with the other limits. A push with more images than slots builds them in turns.
- **Snapshot before a release step** (owner agreed): only when a deploy has a release step and its app is linked to a PostgreSQL database (Redis is a cache and is skipped). Taken after the build and checks succeed, right before the release step, so the fewest writes come after it. The last 3 per database are kept. Each deployment shows the snapshot taken before its release with a Restore button (owners and admins, typing the database name): it stops the linked apps, restores, and offers to roll the app back to the previous version too (no reference goes this far; Openship restores without stopping the apps). Databases over 10 GB (checked with the database's own size first) are not snapshotted; the deploy log says so and asks to continue or cancel. Scheduled backups are Phase 4.
  - *How, from the references' code:* `pg_dump` in its own custom format (already compressed; Dokploy gzips it again, and a pipe hid pg_dump's failures in Openship's old code), streamed out of the database container to a folder on the server, written as a partial file and renamed when complete, with a record of size, checksum, PostgreSQL version and commit (Temps). A dump far smaller than earlier ones counts as failed (Openship). Older snapshots are removed only after the new one succeeds.
  - If the snapshot fails: retry, go on without it, or cancel; the release step never starts while a dump is still running (Openship).
  - Restore: in one transaction, with leftover connections closed first, so a failed restore changes nothing (Coolify; Dokploy's restore can leave half the data).
- **GitHub App** (owner agreed; checked against the references' code: Coolify, Dokploy, ZaneOps, Stormkit, Temps, Openship, HivePaaS, Shokku, Zeabur):
  - One app per Stackstead installation, created in one click with GitHub's app manifest (as all of them do). Its keys stay on the control server, encrypted. A way to replace or re-create the app later, and a GitHub Enterprise address from the start.
  - Setup safety (Coolify, Stormkit, Openship): a random, single-use state bound to the person, valid for minutes, stored only as a hash and sent on the `/settings/apps/new?state=` address; a second conversion is refused once keys exist; the installation is checked with GitHub before it is saved. (Dokploy, ZaneOps and Shokku get this wrong.)
  - Permissions, the fewest that work (Zeabur's approach): contents, metadata and commit statuses read; checks and deployments write. Events: push, check_suite, check_run, installation, installation_repositories. No PR comments, so no pull request permission.
  - Webhooks: found by the app id header, signature checked on the raw body before anything else, with a size cap; each delivery id is recorded so a redelivery never deploys twice (only Openship does this); unknown repositories and events answer 200; uninstalling or suspending the app is handled.
  - Watch paths compare against the last deployed commit through GitHub's compare API (Openship, Coolify), so changes from a failed deploy are not missed. `[skip ci]` and `[skip deploy]` are honoured.
  - Private repositories are cloned with the token in a header, never in the address, so it cannot reach logs.
  - Reports back: a Check Run per service (with GitHub's re-run button meaning "deploy this commit again", as Openship does), always on the deployed commit (Stormkit posts to the branch head, a bug), and a GitHub Deployment per environment with the live address. None of the references use Deployments; it is ours.
  - Waiting for the commit's checks (none of the references do this; Reguant checks only the old status API, which misses GitHub Actions): read both check runs and statuses, ignore our own, treat "no checks" as passing after a short grace period, time out, and drop the wait when a newer push arrives. The image builds meanwhile; only going live waits.
- **Moving between "GitHub builds it" and "Stackstead builds it"** (owner agreed; checked against the references: Coolify and ZaneOps fix the source when the app is made; Dokploy and Temps switch in place; HivePaaS keeps every source side by side):
  - Switch in place. A service keeps both sources side by side (registry: image, tag, login, watching; Git: repository, branch, Dockerfile, build folder, watch paths) with one active (HivePaaS). Switching back loses nothing.
  - Domains, variables, volumes, ports, health check, copies and history belong to the service and stay.
  - Switching changes nothing that runs; the dashboard offers "Deploy now" (HivePaaS deploys on save without asking). Switching to Git first checks the repository can be reached and the Dockerfile exists.
  - Each source deploys only its own way: registry through the dashboard, CI deploy tokens and registry watching; Git through pushes (watch paths, GitHub checks). A CI deploy call on a Git-built service is refused with a message saying why, never a second deploy (Temps deploys twice). Switching turns the other source's automatic deploys off. A commit or image already deploying is not queued again (Coolify).
  - Each deployment records the exact image it ran (and the commit when built from Git), so rollback to any of the last 5 works across the switch (Temps); history entries say "Built from Git" or "From registry", and a rollback across them says so. Deployment records never hold passwords (Dokploy's do).
- **GitHub-built images keep working** unchanged (Phase 2: the deploy call or registry watching). Stackstead's part of that path is under a minute.
- **GitHub checks** (owner agreed my recommendation): the build starts on push, in parallel with GitHub's checks, but the app **goes live only once the commit's checks pass**. A per-app setting "Wait for GitHub checks before going live", on by default when the repository has checks. A failed check means nothing goes live, and the deployment names and links the check.
- **Dockerfile builds first** (every deployed app of the owner's has one, often several per repository, e.g. `docker/Dockerfile.api`, `.web`, `.worker`, and in subfolders). Each service chooses its Dockerfile and build folder; one repository can feed several services, built side by side and deployed together through a deploy group with its release step. **Watch paths**: a service rebuilds only when files it cares about change.
- **Building without a Dockerfile** (Railpack, pinned exact version): in Phase 3, but second. *My call*; it is the part that can slip to the next phase without hurting the move off Dokploy.
- **Branches** (owner): `main` goes to production. In general each environment chooses the branch it follows; promote still works between environments.
- **The flow** (owner: "yes"):
  1. Install Stackstead's GitHub App on an account or organisation and choose its repositories (no personal tokens).
  2. A push tells Stackstead which services are affected (repository, Dockerfile, folder, watch paths).
  3. Each builds on its server, side by side, from cache, within the build share. The pipeline shows live: queued, clone, build, waiting for checks, release, start and health, switch.
  4. The image waits for the commit's GitHub checks, if any.
  5. A quick snapshot of each linked database, then the release step. See Snapshot before a release step.
  6. A no-downtime switch (Phase 2), and the result goes back to GitHub as the commit's deployment status.
  7. Any failure leaves the running version, and the deployment says where and why.
- **Phase 3 starts by fixing the five deferred blocking bugs** in the deploy path (owner agreed): #132, #133, #134, #135, #136. A deploy on every push makes them routine.

## Still to settle
- Where Stackstead-built images are kept beyond the server that built them: rollback needs only that server, but promoting the exact image to an environment on another server needs a registry both can reach.
- What the pipeline screen shows (demo v4 has a deployments view; a new screen gets a demo first).
- The acceptance run's servers: the test VPS is being deleted for now (resource limits), so Phase 3's acceptance needs a server when it gets there.
