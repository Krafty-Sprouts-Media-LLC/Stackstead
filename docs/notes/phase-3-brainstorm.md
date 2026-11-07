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
- **Where builds run** (owner): on the **app's own server**, or on GitHub as today. A separate build server (the "builds" role in the platform design) stays possible but is not needed. Builds get an adjustable share of the server so apps stay responsive. My guess for a 16 vCPU / 32 GB server: up to half the CPU and 12 GB. The build cache stays on the server's disk, with a size cap and the oldest layers cleared first. Several images from one push build side by side within the share.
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
  5. A quick snapshot of each linked database, then the release step. *My guess*: the snapshot stays on the server until the next successful deploy; real backups are Phase 4.
  6. A no-downtime switch (Phase 2), and the result goes back to GitHub as the commit's deployment status.
  7. Any failure leaves the running version, and the deployment says where and why.
- **Phase 3 starts by fixing the five deferred blocking bugs** in the deploy path (owner agreed): #132, #133, #134, #135, #136. A deploy on every push makes them routine.

## Still to settle
- The default build share and cache size cap, and whether the owner wants them visible as settings.
- The pre-release database snapshot: where it is kept, for how long, and how it is restored.
- GitHub App details: one app per Stackstead installation (the owner creates it from a manifest) or a shared app; what it reports back (commit status, deployment, a comment).
- How an existing app moves from "GitHub builds it" to "Stackstead builds it" (and back).
- What the pipeline screen shows (demo v4 has a deployments view; a new screen gets a demo first).
- The acceptance run's servers: the test VPS is being deleted for now (resource limits), so Phase 3's acceptance needs a server when it gets there.
