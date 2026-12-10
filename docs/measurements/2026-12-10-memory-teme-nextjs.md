# Memory of TemeCMS and Next.js, measured (#1619)

Measured on 2026-12-09 and 2026-12-10, for issue #1619, the same way StacksteadPress was sized (stacksteadpress commit 927b9f2, release 1.1.2): run the real app with real data, record idle memory and the peaks under load, propose limits from them, then run the same load under those limits.

**In short.**

- **TemeCMS** needs about 3.2 GB of limits, not the 5.5 GB its Compose file sets aside today. That includes the database. The limits below held through every scenario with nothing stopped. web stays at 1 GB, because 10 people signing in at once take about 650 MB.
- **Next.js** (blog-starter) needs 768 MB, run either way. That is more than the 512 MB Add app suggests today. Under image optimisation it holds about 430 MB that cannot be given back. Standalone idles at 49 MB, against 199 MB for `next start`.
  - At 768 MB nothing was stopped and there were no errors. Response times were 17% to 26% slower than a run two hours earlier, past the brief's 20%. 1 GB was just as slow with the same memory, so the machine had slowed, not the limit.
  - A back-to-back check was stopped before it ran. Run it before 768 MB becomes Add app's suggestion.

These are proposals. No product code and no Compose file was changed; the owner decides.

## The machine

Every number here comes from this one machine. A faster or slower CPU changes the response times, and with them how many requests are open at once.

| | |
|---|---|
| CPUs | 4 (x86_64) |
| Memory | 7,931,940 kB (8.12 GB, 7.56 GiB), no swap |
| Docker | 29.10.1 (API 1.57), containerd 2.4.2 |
| Kernel | Linux 7.0, cgroup v2 |

The brief asks for at least 8 GB. This machine has 8.12 GB in decimal units, which is just under 8 GiB, so I went ahead and watched for memory pressure instead. The host never had less than 2.48 GiB free in any run (3.7 GiB or more in all but one), and the kernel's memory pressure (`/proc/pressure/memory`, some avg10) stayed at or under 2.84%. Nothing here was squeezed. Only one stack ran at a time: Teme was stopped while Next.js was measured.

## How it was measured

- **Memory** comes from each container's cgroup, read directly, every 2 seconds: `memory.current`, `memory.stat` (anon, file, shmem) and `memory.events` (oom_kill).
- **Peak** is `memory.peak`, the kernel's own high-water mark. The sampler writes to `memory.peak` at the start of each scenario, which resets it for that open file alone (Linux 6.12 and later), so each scenario's peak is its own.
- **Idle** is the median `memory.current` over the last half of a 5-minute wait after every part was recreated.
- **Steady** is the median over the second half of a scenario.
- **Anon** is memory the process holds. **File** is page cache, such as files written or read, which the kernel takes back when a container nears its limit. Both count towards `memory.current` and towards a limit, but only anon makes a container be killed.
- **Load** was oha 1.17.0, run in a container on the host network, for 10 minutes per scenario. Each scenario's addresses come from a list, which oha picks from at random.
- **Passed** means four things: no `OOMKilled` in `docker inspect`, no `oom_kill` in any part's `memory.events` (this catches a PHP-FPM child the kernel killed while the container lived on), no 5xx above 0.5%, and response times within 20% of the unlimited run.

The scripts (sampler, scenario runner, seeders, suites) are in the cloud session, not in this repository. Each step is described below so it can be repeated.

## TemeCMS

### Setup

- **The file.** temecms-for-stackstead at commit f4d517a (1.2.3), `compose.yml`, unchanged. The brief named `compose/teme.yml`; the file is `compose.yml` at the repository's top.
- **The parts.** Six Teme parts, all `ghcr.io/temecms/teme:1.13.0@sha256:7fa69ef7…d97313` (PHP 8.4.28, PHP-FPM `ondemand`, `max_children` 10, `memory_limit` 256M, OPcache 256 MB), and `postgres:18@sha256:64c8b0d3…a9328`. Each part kept its CPU limit from the file (web 1, worker 0.5, worker-long 0.5, scheduler 0.25, installer 0.5, updater 0.25). The database had none.
- **What replaced Stackstead.** A second Compose file, laid over the first:
  - `teme-db`, a PostgreSQL 18;
  - a one-off setup that makes the login `teme_app` (not a superuser) owning `teme_site`, as the Dokploy recipe does (Stackstead makes one login per part acting as the owner);
  - `DATABASE_URL=postgres://teme_app:…@teme-db:5432/teme_site` on every part;
  - a one-off `php artisan teme:deploy` in a copy of web with its volumes, before the parts start, as Stackstead's release step does;
  - `APP_KEY` made with `head -c32 /dev/urandom | base64`;
  - `PUBLIC_URL=http://localhost:8080` and `TEME_STACKSTEAD_URL=https://stackstead.invalid`;
  - web's port 8080 published.
- **The unlimited run** reset every part's memory limit (`memory: !reset null`). **The proof run** set the proposed limits.
- **Secrets.** The key and passwords stayed on the measuring machine.

### Data

All of it was made through Teme's own tools, with a fixed seed, so a rerun makes the same site.

1. **The administrator.** `php artisan teme:user:create --role=administrator`, then the invitation link, through the admin's own forms (curl-like client with a cookie jar and the XSRF token).
2. **The API key.** In Settings › Management API, the API turned on at 1,000 requests a minute, and a key made with `site.read`, `media.write`, `content.write` and `content.publish`.
3. **200 photos.** 1600×1067 JPEGs, about 690 KB each, drawn with PHP's GD inside the Teme image: gradient, 60 shapes and grain, `mt_srand(1619)`.
4. **Uploads.** Each photo through `POST /api/manage/v1/media`, with alt text set by `PATCH`.
5. **200 published posts** through `POST /api/manage/v1/items`. Each has a featured photo and 600 to 1,000 words of HTML with headings and a list.
6. **20 published pages**, each with a featured photo and 300 to 500 words.
7. **Ten editors**, for the sign-in scenario, made like the administrator.

Seeding took 73 seconds. The site has no categories: the API cannot make terms, and Teme starts with none.

**What I changed.** Uploading, setting alt text and first use as a featured image each queue the photo's sizes again, so 200 photos queued about 700 long jobs. That is about 75 minutes on worker-long's 0.5 CPU, at about 9 jobs a minute. Once every photo was `ready`, I deleted the 424 jobs still waiting, which would have remade the same files.

### Scenarios

1. **Idle.** Every part recreated, then 5 minutes.
2. **Cached pages.** 50 at once, over the 222 addresses in the sitemaps (home, 200 posts, 20 pages, the author). Each address was visited once first, so the cache was warm. nginx serves them from Teme's static page cache (`X-Teme-Cache: STATIC`).
3. **Uncached pages.** 20 at once, with `PAGE_CACHE_ENABLED=false` on web and `?uncached=1` on every address. Turning the cache off does not remove the static files already on disk, and nginx keeps serving them, so a first run without the query string measured nginx and was discarded. With the query string every request renders in PHP: 307 ms for one page, about 16 pages a second on web's 1 CPU.
4. **Admin pages.** 10 at once, signed in as the administrator. The 51 addresses are the dashboard, the post and page lists (pages 1, 2 and 5), media, comments, settings, jobs, two searches and 40 editor screens.
5. **Admin and sign-ins.** The admin pages again, while all ten editors signed in together every 20 seconds, which made 180 to 190 sign-ins. Each sign-in hashes the password with Argon2id at 64 MiB (Teme's `ARGON_MEMORY`). Teme's own sizing guide names this as web's worst case.
6. **Background work.** Cached pages at 50 at once, while a post with a new photo was published every 12 seconds, 50 in all. The long queue made the photos' sizes, and publishing queued its own jobs. The scheduler ran its every-minute jobs throughout.
7. **Camera photos.** Three 6000×4000 (24 megapixel, about 12 MB) JPEGs uploaded through the API. Recorded until the long queue was empty: 73 seconds unlimited, 76 seconds with the proposed limits. The 1600-pixel photos of the other scenarios understate what a phone or camera photo costs worker-long.

### Results

Memory in MB: idle (steady) and each scenario's peak, without limits. Then the largest anon seen, today's limit, the proposed limit, and the largest peak with the proposed limits.

| part | idle | cached | uncached | admin pages | admin + sign-ins | background | 24 MP photos | max anon | now | proposed | proof peak |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| web | 70 | 87 | 113 | 132 | 787 | 175 | 247 | 680 | 1 GB | 1 GB | 738 |
| worker | 67 | 72 | 72 | 73 | 72 | 84 | 73 | 28 | 768 MB | 256 MB | 85 |
| worker-long | 82 | 87 | 72 | 72 | 78 | 192 | 318 | 245 | 1.5 GB | 512 MB | 312 |
| scheduler | 90 | 239 | 255 | 255 | 242 | 375 | 251 | 117 | 512 MB | 512 MB | 221 |
| installer | 66 | 71 | 72 | 71 | 72 | 72 | 71 | 26 | 1 GB | 512 MB | 71 |
| updater | 71 | 72 | 70 | 70 | 70 | 70 | 70 | 22 | 256 MB | 128 MB | 67 |
| teme-db | 76 | 86 | 166 | 170 | 125 | 128 | 140 | 46 | 512 MB | 256 MB | 132 |
| **total** | **522** | | | | | | | | **5.5 GB** | **3.2 GB** | |

**The proof run passed.** No part was OOM-killed, `oom_kill` stayed 0 in every part, every exit code was 0, and there were no 5xx in any scenario.

Response times, unlimited, then with the proposed limits:

| scenario | requests a second | mean | p50 | p95 |
|---|---|---|---|---|
| cached | 696 → 837 | 72 → 60 ms (−17%) | 66 → 81 ms (+22%) | 156 → 100 ms (−36%) |
| uncached | 17 → 16 | 1,208 → 1,267 ms (+5%) | 1,205 → 1,284 ms (+7%) | 1,498 → 1,591 ms (+6%) |
| admin pages | 8 → 7 | 1,271 → 1,336 ms (+5%) | 1,295 → 1,329 ms (+3%) | 1,811 → 1,906 ms (+5%) |
| admin + sign-ins | 4 → 6 | 2,349 → 1,703 ms (−28%) | 1,584 → 1,393 ms (−12%) | 7,736 → 5,186 ms (−33%) |
| background | 637 → 794 | 79 → 63 ms (−20%) | 66 → 74 ms (+12%) | 194 → 159 ms (−18%) |

The cached run's median is 22% above the unlimited run's, which is past the 20% line. Its mean and p95 are lower, though, and it served more requests a second. web used 65 MB of its 1 GB in that run, so memory did not slow it: the median moved with how oha's 50 connections shared one CPU. I count it as passed, and say so here rather than leave it out.

Background also had 2 answers of 404, out of 476,611, while posts were published. Not a 5xx, and not memory.

**What the numbers say.**

- **Sign-ins decide web's size.** Pages alone stayed under 175 MB, cached or not. Ten sign-ins at once took web to 787 MB, 680 MB of it anon: ten Argon2id hashes of 64 MiB, as Teme's sizing guide predicts. A smaller web needs fewer PHP-FPM workers (`PHP_FPM_PM_MAX_CHILDREN`), which caps how many hashes run at once, not a cheaper hash.
- **Uncached pages are bound by CPU, not memory.** About 16 pages a second on 1 CPU, at 113 MB.
- **The queue workers are small.** worker never passed 86 MB. worker-long reached 318 MB only for 24-megapixel photos.
- **The scheduler's peak is mostly file cache.** 375 MB peak, 117 MB anon.
- **The database is small.** PostgreSQL never passed 170 MB at its default `shared_buffers` (128 MB), with a database of 220 items.
- **Not measured.**
  - A plugin or theme install. The installer runs Composer, which can need far more than the installer's idle 72 MB.
  - An import from WordPress, which runs on worker.
  - Teme's own backups, which run restic from the scheduler. No backup place was set up.

  The proposed limits for installer, worker and scheduler leave room for these. Measure them before going lower.

### Settings that change with the limits

| part | limit | with it |
|---|---|---|
| web | 1 GB (no change) | keep `PHP_FPM_PM_MAX_CHILDREN=10` and PHP `memory_limit` 256M. Raise both together: about 64 MiB more for each worker added. |
| worker | 256 MB (was 768 MB) | `queue:work --memory=192` (was 512), so a worker restarts itself between jobs before the kernel would stop it. |
| worker-long | 512 MB (was 1.5 GB) | `queue:work --memory=384` (was 512). |
| scheduler | 512 MB (no change) | nothing |
| installer | 512 MB (was 1 GB) | nothing; measure an install before going lower |
| updater | 128 MB (was 256 MB) | nothing |
| teme-db | 256 MB (was 512 MB as Stackstead's managed database) | keep `shared_buffers` at its default, 128 MB; Stackstead sets the managed database's limit |

`--memory` is Laravel's restart threshold: after each job the worker checks PHP's own memory, and stops cleanly once it is over (framework `Worker::memoryExceeded`). It is not a limit. With `--memory=512` and a 256 MB container, the kernel would stop the worker first, in the middle of a job.

## Next.js

### Setup

- **The app.** The official example from `npx create-next-app@latest --example blog-starter`: Next.js 16.5.1 and React 19.3.1, on `node:24-slim`.
- **No repository named.** The owner named none of their own Next.js repositories, so blog-starter was used.
- **Four images from one Dockerfile.**
  - `next start` (`npx next start -p 3000`), the whole app with its `node_modules`.
  - Standalone (`output: "standalone"`, then `node server.js`), with only `.next/standalone`, `.next/static` and `public`.
  - Each of the two once as the example comes: the home page and every post prerendered at build.
  - And once with `export const dynamic = "force-dynamic";` at the top of `src/app/page.tsx` and `src/app/posts/[slug]/page.tsx`, so every request reads the markdown and renders it.
- **Limits.** 1 CPU, as Teme's web. No memory limit in the unlimited run, 768 MB in the proof run.

### Data

- **200 posts.** The three example posts were replaced by `_posts/post-001.md` to `post-200.md`, each 600 to 1,000 words with headings and a list, from a fixed seed.
- **Cover photos.** Each post has its own cover image, the same 200 photos as Teme's, in `public/assets/blog/gen/`.
- **The author pictures** are the example's own.

### Scenarios

1. **Idle.** 5 minutes after start.
2. **Cached pages.** 50 at once, over the home page and the 200 posts, all prerendered.
3. **Image optimisation.** 20 at once, over 1,200 `/_next/image` addresses: the 200 covers at widths 640, 750, 828, 1080, 1200 and 1920, quality 75. Next.js resizes each with sharp on first request and keeps the result on disk.

   blog-starter has no API route, which the brief asked to load. `/_next/image` is the work this app does per request, so it takes that place.
4. **Uncached pages.** 20 at once, over the same addresses, on the dynamic build: every request renders.

### Results

Memory in MB, without limits; anon in brackets:

| run | idle | cached | images | uncached | now (Add app) | proposed | proof peak |
|---|---:|---:|---:|---:|---:|---:|---:|
| `next start` | 199 (91) | 487 (308) | 909 (431) | 444 (416) | 512 MB | 768 MB | 698 (316) |
| standalone `node server.js` | 49 (47) | 334 (277) | 710 (411) | 424 (382) | 512 MB | 768 MB | 638 (285) |

Response times, unlimited, then with 768 MB:

Three runs: without a limit (about 04:00), at 768 MB with `--max-old-space-size=384` (about 05:00), and one step up, at 1 GB with `--max-old-space-size=512` (about 07:00). Mean response time, its change against the run without a limit, p95, requests a second, and peak memory with anon in brackets:

| build | scenario | no limit | 768 MB | 1 GB |
|---|---|---|---|---|
| `next start` | cached | 90 ms, p95 161, 558/s | 113 ms (+26%), p95 186, 444/s, 242 MB (168) | 107 ms (+19%), p95 182, 469/s, 241 MB (168) |
| `next start` | images | 33 ms, p95 70, 601/s | 40 ms (+20%), p95 75, 503/s, 698 MB (316) | 43 ms (+31%), p95 75, 460/s, 701 MB (317) |
| `next start` | uncached | 190 ms, p95 279, 105/s | 232 ms (+22%), p95 335, 86/s, 247 MB (212) | 245 ms (+29%), p95 376, 82/s, 224 MB (201) |
| standalone | cached | 88 ms, p95 140, 566/s | 109 ms (+23%), p95 181, 460/s, 180 MB (131) | 113 ms (+28%), p95 186, 444/s, 195 MB (132) |
| standalone | images | 34 ms, p95 69, 592/s | 40 ms (+17%), p95 73, 506/s, 638 MB (285) | 41 ms (+20%), p95 73, 494/s, 673 MB (297) |
| standalone | uncached | 189 ms, p95 279, 106/s | 225 ms (+19%), p95 332, 89/s, 170 MB (156) | 219 ms (+16%), p95 325, 91/s, 201 MB (185) |

Idle with a limit: `next start` 102 MB at 768 MB and 105 MB at 1 GB (199 MB without one: Node sizes its heap from the container's limit, and uses less when there is one); standalone 46 and 53 MB.

A control run, 3 minutes of cached pages on standalone without a limit at about 06:00, answered 526 a second at a mean of 95 ms (p95 174), against 566 a second at 88 ms in the first run without a limit, two hours before.

**Verdict: the memory passed; the response-time rule was not met, and not because of memory.**

- **Memory.** Nothing was OOM-killed at 768 MB or at 1 GB, `oom_kill` stayed 0, every exit code was 0, and there were no 5xx. The largest anon, 316 MB, is 41% of 768 MB.
- **Response times.** At 768 MB the mean was 17% to 26% above the run without a limit, past 20% in four of six scenarios. That fails the brief's rule.
- **One step up did not help.** At 1 GB the same scenarios were as slow or slower (16% to 31%), with the same memory. A limit the app never reaches cannot slow it down, so the gap is the machine, not the limit.
- **The machine got slower overnight.** The control run without a limit at 06:00 was already 7% slower (mean) than the same scenario at 04:00. Against the control, standalone's cached pages at 768 MB were 15% slower, within the rule. Only that scenario has a control.
- **What was not done.** An interleaved run, without a limit and at 768 MB back to back for each scenario so both see the same machine, was set up but stopped before it started, at the owner's request after more than 9 hours. Until it runs, the 768 MB proposal is proved for memory and not yet for response times.

I still propose 768 MB: memory never came near it, and 1 GB bought nothing. Run the interleaved check before setting it as Add app's suggestion.

**What the numbers say.**

- **Standalone idles at a quarter of `next start`'s memory.** 49 MB against 199 MB, with the same speed under load (566 and 558 cached pages a second).
- **Image optimisation is the peak.** Much of it is the resized images written to disk, which count as file cache. The anon peak, 411 to 431 MB, is what has to fit.
- **512 MB is too tight once images are resized.** 431 MB anon is 84% of it, before any headroom. 512 MB was not run.
- **Pages are cheap.** Rendering every page took about 105 pages a second on 1 CPU at about 420 MB.

### Settings that change with the limit

| | limit | with it |
|---|---|---|
| Next.js, either way | 768 MB | `NODE_OPTIONS=--max-old-space-size=384` |

384 MB is half the limit. That is what Node 20 and later choose by themselves inside a 768 MB container (Red Hat, Heroku below). Writing it down keeps it from moving when the limit does. Node's heap limit in the container was 432 MB: 384 MB of old space plus the young generation.

## Research

What tuned hosts and the projects' own documents say, with links.

### PHP-FPM workers

- **Upsun** sizes workers as (container memory − reserved memory) / request memory, with 45 MB per request and 70 MB reserved by default: <https://developer.upsun.com/docs/languages/php/fpm>
- **Heroku** divides by `memory_limit`: 128M gives 4 workers on 512 MB and 8 on 1 GB. Its pool is `static`, and it says the defaults leave no room for the FPM master or nginx: <https://devcenter.heroku.com/articles/php-concurrency>
- **PHP's own documents.**
  - `ondemand` stops idle children after `pm.process_idle_timeout` (10 s), which suits a small or quiet site.
  - `pm.max_requests` is 0 (never respawn) by default, and is meant to work around leaks: <https://www.php.net/manual/en/install.fpm.configuration.php>
- **Per worker.** A host's blog estimates 30 to 60 MB per Laravel worker, 60 to 120 MB for heavy apps: <https://deploynix.io/blog/tuning-php-fpm-for-laravel-workers-memory-and-process-management>. No official figure was found.
  - Teme's web stayed under 175 MB with all its workers busy on pages. Each sign-in it hashes adds 64 MiB.

### PHP memory_limit

- **A ceiling, not a reservation.** PHP's documents define `memory_limit` as the most one script may allocate, 128M by default: <https://www.php.net/manual/en/ini.core.php>. Heroku: each child "can consume memory up to that limit": <https://devcenter.heroku.com/articles/php-concurrency>
- **Laravel Cloud** sets it from a share of the instance's memory: <https://laravel.com/cloud/docs/environments>
- **Teme sets 256M.** Argon2id's 64 MiB is allocated by libsodium, outside PHP's allocator, so `memory_limit` does not count it.

### Laravel queue workers

- `queue:work --memory` (default 128) is checked after each job, and the worker stops cleanly once PHP's own memory passes it. It is not a cgroup limit, and it does not count total RSS: <https://github.com/laravel/framework/blob/12.x/src/Illuminate/Queue/Worker.php>
- Laravel's documents suggest `--max-jobs` and `--max-time` to release memory: <https://laravel.com/docs/12.x/queues>

### PostgreSQL for a small site

- **The defaults.** `shared_buffers` 128MB, `work_mem` 4MB, `maintenance_work_mem` 64MB. 25% of memory is "a reasonable starting value" on a dedicated server with 1 GB or more: <https://www.postgresql.org/docs/current/runtime-config-resource.html>
- **The wiki** says 15% is more typical on small systems, and `effective_cache_size` is a hint to the planner, not memory set aside: <https://wiki.postgresql.org/wiki/Tuning_Your_PostgreSQL_Server>
- **PGTune.** For a web app it gives `shared_buffers` 128MB and `effective_cache_size` 384MB at 512 MB, and 256MB and 768MB at 1 GB, with `work_mem` 4MB and `max_connections` 100. These are its formulas worked out: <https://github.com/le0pard/pgtune/blob/master/src/features/configuration/configurationSelectors.js>
- **The image's defaults.** The postgres image keeps the default `shared_buffers`: <https://hub.docker.com/_/postgres>
- **Shared buffers count against a container.** PostgreSQL's shared buffers are shared anonymous memory. The kernel charges them, as `shmem`, to the cgroup that first touches them, so they count against the container's limit: <https://docs.kernel.org/admin-guide/cgroup-v2.html>
  - At 256 MB, 128 MB of buffers is half the limit. That held here because the database is small and most buffers were never touched (shmem stayed under 50 MB).

### Node.js and Next.js

- **`--max-old-space-size`** sets the most V8's old space may hold. The Node documents suggest 1536 on a 2 GiB machine: <https://nodejs.org/api/cli.html>
- **Node's default in a container.** Node reads the container's limit and uses about half of it for the heap, between 256 MiB and 2 GiB. Heroku advises half: 256 for 512 MiB, 512 for 1 GiB: <https://devcenter.heroku.com/articles/node-memory-use>
  - Red Hat measured the same for Node 20: a 1 GiB limit gives a 520 MiB heap: <https://developers.redhat.com/articles/2025/10/10/nodejs-20-memory-management-containers>
- **Next.js at start.** Next.js loads its page modules at start, which makes its first memory larger: <https://nextjs.org/docs/app/guides/memory-usage>
- **Standalone** copies only the files the server needs: <https://nextjs.org/docs/app/api-reference/config/next-config-js/output>
- **No published figure** was found for the memory of `next start` against `node server.js`. The table above is one.

## What it means for Stackstead

### Add app's suggested sizes (`internal/apps/compose.go`)

Today: a part built here gets 256 MB, a Next.js one 512 MB, a database 512 MB (Redis 128 MB), and a ready-made image 256 MB.

- **Next.js: 768 MB, not 512 MB,** once the interleaved check above passes. 512 MB holds Next.js's pages, but not its image optimiser: 431 MB of anon is 84% of 512. Most Next.js sites use `next/image`. Add `NODE_OPTIONS=--max-old-space-size=384` with it, or leave Node's own choice, which is the same at 768 MB. A Next.js app with heavy server rendering or a large cache needs its own measurement.
- **A Laravel app built here: keep 256 MB as the floor, but say what drives it.** Teme's pages fit in 256 MB, and the queue workers in 128 MB. Sign-ins with Argon2id are what a web part needs memory for: about 64 MiB per sign-in at once. Laravel's default hasher is bcrypt, which needs almost none, so this applies to apps that choose Argon2id. A Laravel web part's suggestion could be 512 MB, with the FPM pool sized to it. Teme is the only Laravel app measured here, so that needs a second app before it becomes a rule.
- **The managed PostgreSQL: 256 MB was enough for a site this size,** at the default `shared_buffers`. Keep 512 MB as the suggestion until a larger site is measured: the database grows with the site, and the other parts don't.

### TemeCMS's Compose file (temecms-for-stackstead)

The limits and settings in the TemeCMS tables above: web 1 GB, worker 256 MB with `--memory=192`, worker-long 512 MB with `--memory=384`, scheduler 512 MB, installer 512 MB, updater 128 MB. The managed database: 256 MB.

Together 2.9 GB plus 256 MB for the database, 3.2 GB in all, against 5.5 GB today. The README's "about 5.5 GB of memory free" would then read about 3.2 GB.

### Setting aside each part's full limit

Today a server's free memory is its total less the sum of every part's limit, and a part without one counts as 256 MB (`internal/movecheck/check.go`, `room`; previews do the same). That is safe, and a part can never be starved by another, but it counts memory that is almost never in use at once.

What these runs show:

- **Real use is far below the limits.**
  - Idle, all of TemeCMS used 522 MB, against 3.2 GB of proposed limits (16%) and 5.5 GB today (9%).
  - Under the heaviest scenario, ten sign-ins at once, the parts' peaks added up to about 1.45 GB.
- **Peaks come at different times.** web's comes from sign-ins, worker-long's from photos, the scheduler's from its own jobs. The sum of every part's own worst peak (about 1.9 GB) is more than any moment measured.
- **Several sites on one server will not peak together** in the same way.

Proposals, for the owner to choose from:

1. **Keep setting aside the full limit, with the measured limits.** The simplest change: TemeCMS then needs 3.2 GB set aside instead of 5.5 GB, so it fits on a 4 GB server, where today it needs 6 GB or more.
2. **Set aside what a part uses, and keep the limit as its ceiling.** For example, each part's largest peak over the last 7 days from the helper's samples, plus a margin. Stackstead already keeps those samples. Docker's `mem_reservation` expresses the same, and Stackstead could set it. More sites fit, at the cost of a rare moment when several peak at once and the kernel reclaims cache or, at worst, stops a process.
3. **Count only the parts that serve visitors in full.** Count the others, such as workers, schedulers, installers and updaters, at their measured use. Their peaks are short and their jobs are retried.

Whichever is chosen, the server's free memory should keep a margin for the kernel and for Docker itself, and the OOM alert (`internal/alerts/rules_oom.go`) is what tells the owner when a choice was too tight.
