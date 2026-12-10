# TemeCMS limits, follow-up (#1619)

Measured on 2026-12-10, for issue #1619. This follows [Memory of TemeCMS and Next.js, measured](2026-12-10-memory-teme-nextjs.md), which proposed 3.2 GB of limits for TemeCMS but could not measure three things: a plugin install, a backup, and web's PHP workers sized by Teme itself. It uses that report's machine, data, method and pass rule, on Teme 1.23.1 and temecms-for-stackstead 1.2.6.

**In short.**

- **TemeCMS needs about 2.9 GB of limits,** not 3.2 GB, and not the 5.5 GB its Compose file sets aside today. web goes from 1 GB to 768 MB; every other part keeps the first report's limit.
- **A plugin install** (Teme SEO, from the admin) took the installer to 172 MB of its 512 MB.
- **A backup** (883 MB, by the scheduler, to an S3 bucket) took the scheduler to its full 512 MB, the rest being file cache the kernel takes back. What it held, at most, was 427 MB, 84% of the limit. Nothing was stopped. That is the thinnest margin of any part.
- **web at 768 MB does as well as at 1 GB.** Ten sign-ins at once: 4 PHP workers at 768 MB, 6 at 1 GB, nothing stopped in either, and sign-ins took 7.3 to 7.7 seconds (p50) and 10 to 11 seconds (p95) at both sizes.
- **CPU ran out first, not memory.** In every web scenario web used its whole CPU, while its memory peaked at 51% of its limit at most. Slow sign-ins are a CPU matter, and more memory does not help them.
- **Two problems in Teme, not in the limits:**
  - Teme's image sets `PHP_FPM_PM_MAX_CHILDREN=20` itself, so Teme 1.23.1 never sizes web's workers from memory: web ran 20 workers at 1 GB, and under the sign-in load reached 828 MB of 1 GB, with sign-ins twice as slow (13.9 s p50). The Compose file now sets the variable empty, which lets Teme's sizing run.
  - Installing from Teme's plugin directory fails: Composer refuses the download, because its checksum does not match the one the directory lists. The install was measured from a Git address instead.

## What changed since the first report

- **Teme 1.23.1** works out web's PHP workers from web's memory limit: (limit − 128 MB) ÷ (80 MB + 64 MB for one password's hash), at least 2. That is 6 at 1 GB and 4 at 768 MB. The first report fixed 10, which is how ten sign-ins took web to 787 MB. worker's queue workers are sized too: one for each 512 MB of the limit, at least 1, so one at 256 MB.
- **temecms-for-stackstead** is now `temecms/temecms-for-stackstead`. Its 1.2.6 no longer sets `PHP_FPM_PM_MAX_CHILDREN` on web.

## The machine

The same machine as the first report: 4 CPUs (x86_64), 8.12 GB of memory with no swap, Docker 29.10.1, Linux 7.0 with cgroup v2.

**Other work ran on it this time.** Other sessions were building and testing on the same machine, so the host's CPUs were 37% to 87% busy during the runs, against an idle host before. The host never had less than 1.05 GiB of memory free, and memory pressure (`/proc/pressure/memory`, some avg10) stayed at or under 1.14%. Response times here are therefore compared with care: 768 MB and 1 GB were run back to back, so both saw the same machine.

## How it was measured

As in the first report, with these differences:

- **The data.** The first report's site was copied, volume by volume, into new volumes, and Teme 1.23.1's release step ran its 19 new migrations on it. It holds the first report's 200 posts, 20 pages, 200 photos and ten editors, and the posts and photos its background scenarios added: 3,308 media files, 885 MB in all, and a 26 MB database.
- **The limits** are the first report's proposed ones: web 1 GB, worker 256 MB (`--memory=192`), worker-long 512 MB (`--memory=384`), scheduler 512 MB, installer 512 MB, updater 128 MB, teme-db 256 MB. PHP `memory_limit` stays 256M.
- **`PHP_FPM_PM_MAX_CHILDREN` is set empty on web,** not left unset. Left unset, the image's own 20 wins (below). Empty, Teme's sizing runs: web's log says `1024 MB: 6 PHP workers` at 1 GB and `768 MB: 4 PHP workers` at 768 MB, and a 25-second probe of 40 admin requests at once, counting web's PHP processes every 2 seconds, saw 6 at most at 1 GB (20 with the variable left out).
- **CPU** is now recorded too: each part's `cpu.stat`, every 2 seconds, gives the cores it used and the time its CPU limit held it back (`throttled_usec`).
- **Held memory.** The first report counted anon as the memory a part holds. This one counts anon plus shared memory (`shmem`): PHP's OPcache is shared memory, the kernel cannot take it back without swap, and in the scheduler it reached 217 MB. cgroup's `file` figure includes shared memory, so the file cache the kernel can take back is `file` less `shmem`.
- **web's port** was 8090: another program on the machine had 8080.
- **The backup place** was a local S3 bucket, served by `rclone serve s3` over https with a test certificate every part trusted. Teme accepts only an https storage address. MinIO, which the brief suggested, no longer publishes images on Docker Hub or quay.io. restic writes to it as to any S3 bucket.
- **The pass rule** is the first report's: no `OOMKilled`, no `oom_kill` in any part's `memory.events`, no 5xx above 0.5%, and response times within 20% of the run without limits. For C, 768 MB is compared with 1 GB at the same load.

## A. A plugin install

**How.** In the admin, as a person would, with a browser (Playwright's Chromium): Site › Plugins › Add plugin, then the source, then **Ask to install**, then the password. The installer carried the request out while every part was sampled. installer at 512 MB.

**From the directory: failed, not for memory.** Teme SEO (`teme/seo` 1.0.2, Teme's pick in its own directory) was tried twice. Both times Composer stopped at the download: "The checksum verification of the file failed". The archive at the directory's address does match the directory's checksum when fetched by hand, from the host and from inside the installer, so the difference is in what Composer fetches. The installer peaked at 132 MB before it stopped.

**From a Git address: passed.** Add plugin › Git, address `https://github.com/temecms/teme-seo`, package `teme/seo`. Composer fetched, checked and switched to the new copy, and the request ended done in 29 seconds.

| part | peak | file cache at the peak | most held: anon + shared | CPU, mean (max) | limit |
|---|---:|---:|---:|---|---:|
| installer | 172 MB | 27 MB | 135 MB (47 + 87) | 0.04 (0.46) of 0.5 | 512 MB |

No part was OOM-killed and `oom_kill` stayed 0. worker and worker-long restarted once at the switch, with exit 0: Teme tells the queue workers to restart, so they load the new plugin.

The installer keeps its 512 MB. A plugin with many dependencies needs more of Composer than this one, which has none, so 512 MB is not lowered.

## B. A backup

**How.** Backups were set up at a terminal with `teme:backup:setup` (an S3 place at the local bucket, and the recovery key's two groups typed back). Then, in the admin, Tools › Backups › **Back up now**. The scheduler started the backup within 7 seconds; it ran pg_dump and restic in the scheduler's own container. The scheduler then ran the check, the weekly prune and the read-back by itself. scheduler at 512 MB.

**What it backed up.** 883 MB: the database's 8 MB dump and 874 MB of media, 3,308 files, in 168 seconds. The check, prune and read-back took 50 seconds more.

| part | peak | file cache at the peak | most held: anon + shared | CPU, mean (max) | limit |
|---|---:|---:|---:|---|---:|
| scheduler | 512 MB | 121 MB | 427 MB (212 + 215) | 0.25 (0.26) of 0.25 | 512 MB |

**Passed.** No part was OOM-killed, `oom_kill` stayed 0, and every run ended `finished`.

**But it is the thinnest margin.**

- The scheduler's memory reached its limit, and the kernel took file cache back to stay under it. That is what the limit is for, and it cost nothing visible: the backup finished.
- What the kernel cannot take back reached 427 MB, 84% of the limit: restic's own memory (anon, 217 MB at most) and PHP's OPcache. OPcache is on for command-line PHP, so each `php artisan` the scheduler starts maps its own, and several run at once during a backup.
- restic's memory grows with the number of files backed up. A site with many thousands of photos should give the scheduler 768 MB.

The scheduler keeps its 512 MB. It also used its whole 0.25 CPU for the backup's three minutes: CPU, not memory, set how long it took.

## C. web's PHP workers and sign-ins

**How.** The first report's scenario 5: the 51 admin addresses, 10 at once, for 10 minutes, while the ten editors signed in together every 20 seconds. Each sign-in hashes the password with Argon2id at 64 MiB. web at 1 GB, then at 768 MB straight after, each time recreated and left idle 2 minutes first. Each sign-in's time is the request that checks the password.

| web | PHP workers | peak | most held: anon + shared | CPU, mean | sign-ins | sign-in p50 | sign-in p95 | slowest |
|---|---:|---:|---:|---|---:|---:|---:|---:|
| 1 GB | 6 | 519 MB | 475 MB | 1.00 of 1 | 190 | 7.7 s | 11.2 s | 12.1 s |
| 768 MB | 4 | 358 MB | 339 MB | 1.00 of 1 | 200 | 7.3 s | 10.1 s | 10.5 s |
| 1 GB, as shipped | 20 | 828 MB | 806 MB | 1.00 of 1 | 170 | 13.9 s | 17.3 s | 19.8 s |

The admin pages, during the sign-ins:

| web | requests a second | mean | p50 | p95 |
|---|---:|---:|---:|---:|
| 1 GB | 4.7 | 2,138 ms | 1,655 ms | 8,023 ms |
| 768 MB | 5.2 | 1,924 ms | 1,483 ms | 7,979 ms |
| 1 GB, as shipped (20 workers) | 5.1 | | 1,700 ms | 3,996 ms |

**Both passed.** Nothing was OOM-killed, `oom_kill` stayed 0, no sign-in was refused, and there were no 5xx. 768 MB was as fast as 1 GB or faster on every figure. The host was less busy during the 768 MB run (44% against 65%), which may account for part of that. Neither size was near its limit: at 768 MB, web's peak was 47% of it.

The third row is temecms-for-stackstead 1.2.6 as shipped, run last: the image's 20 workers (below). It passed too, but held 806 MB, 79% of 1 GB, with only ten people signing in; more people at once would add 144 MB each. Sign-ins took twice as long, because twenty requests shared one CPU instead of queueing for six workers. Admin pages were faster at p95, since they no longer waited behind the sign-ins.

**Sign-ins are slow at both sizes.** A person signing in while nine others do waits 7 to 8 seconds, and 1 in 20 waits 10 seconds or more. The first report's run, with 10 workers, put the admin pages' p95 at 5 to 8 seconds; it did not time the sign-ins on their own. This is a matter for Teme, not for the limits:

- web used its whole CPU throughout, at both sizes: in 10 minutes, its CPU limit held it back for 1,075 seconds at 1 GB and 1,345 seconds at 768 MB.
- Each hash takes 64 MiB of memory and CPU time, and ten of them, plus the admin pages, queue behind one CPU.
- More memory would add workers, not CPU: they would wait for the same CPU.

**Scenarios 2 to 4 at 768 MB.** The first report's cached pages (50 at once), uncached pages (20 at once, page cache off) and admin pages (10 at once), 10 minutes each, against the first report's run without limits:

| scenario | requests a second | mean | p50 | p95 | web peak |
|---|---|---|---|---|---:|
| cached | 696 → 757 | 72 → 66 ms (−8%) | 66 → 86 ms (+30%) | 156 → 101 ms (−35%) | 77 MB |
| uncached | 17 → 14 | 1,208 → 1,417 ms (+17%) | 1,205 → 1,410 ms (+17%) | 1,498 → 1,585 ms (+6%) | 87 MB |
| admin pages | 8 → 7 | 1,271 → 1,410 ms (+11%) | 1,295 → 1,402 ms (+8%) | 1,811 → 1,699 ms (−6%) | 97 MB |

**Passed.** Nothing was OOM-killed, `oom_kill` stayed 0, and there were no 5xx. The cached pages' median is 30% above the run without limits, as it was 22% above in the first report's proof run. Its mean and p95 are lower, it served more a second, and web used 77 MB of its 768 MB, so memory did not slow it. As in the first report, I count it as passed and say so here. The run without limits was on Teme 1.13.0 and on an idle machine; this one was on 1.23.1 with other work on the machine.

The answers counted as errors in the load tool (10 to 50 a run) are the requests still open when each 10-minute run ended, not failures.

### What Teme 1.23.1 really does without the empty value

Teme's image is built on a base image that sets `PHP_FPM_PM_MAX_CHILDREN=20`. Teme's sizing (`docker/teme/lib/size-from-memory`) does nothing when the variable is set, so it never runs: with the variable left out, as in temecms-for-stackstead 1.2.6, web's log has no `PHP workers` line, and a probe of 40 admin requests at once counted 20 PHP workers at 1 GB. Under scenario 5 that took web to 828 MB (above). Teme's own tests of the sizing clear the variable first, so they do not see this.

Set empty in the Compose file, it reaches the start step empty, Teme's sizing runs, and web runs 6 workers at 1 GB and 4 at 768 MB.

An empty value has one catch. Without any memory limit, Teme's sizing leaves the variable empty, and PHP-FPM refuses to start ("pm.max_children must be a positive value"). Every Teme part in the file has a limit, so this happens only if someone removes web's. The lasting fix is in Teme: treat the base image's 20 as unset, and keep 20 when there is no limit.

## CPU or memory: which ran out first

CPU, every time:

| scenario | part | CPU used | held back by its CPU limit | memory used, at most |
|---|---|---|---|---|
| sign-ins, 1 GB | web | 1.00 of 1 | 1,075 s in 10 minutes | 51% of its limit |
| sign-ins, 768 MB | web | 1.00 of 1 | 1,345 s | 47% |
| sign-ins, 1 GB, 20 workers | web | 1.00 of 1 | 1,543 s | 81% |
| cached | web | 0.99 of 1 | 1,629 s | 10% |
| uncached | web | 0.99 of 1 | 1,257 s | 11% |
| admin pages | web | 0.99 of 1 | 1,392 s | 13% |
| backup | scheduler | 0.25 of 0.25 | 359 s in 4 minutes | 100%, of which 84% held |
| plugin install | installer | 0.04 of 0.5 | 2 s | 34% |

The scheduler is the one part whose memory also reached its limit, and there the kernel took back file cache rather than stop anything.

## The limits

Changed only where A, B or C showed they should be. Where a part would have been raised, the rule was its measured peak plus 25%, rounded up to 128 MB; no part needed raising.

| part | today's file | first report | measured here | final | with it |
|---|---:|---:|---|---:|---|
| web | 1 GB | 1 GB | 358 MB at 768 MB, 519 MB at 1 GB (sign-ins) | **768 MB** | `PHP_FPM_PM_MAX_CHILDREN` empty: 4 PHP workers; PHP `memory_limit` 256M |
| worker | 768 MB | 256 MB | 76 MB | **256 MB** | `--memory=192` |
| worker-long | 1.5 GB | 512 MB | 74 MB (no photos here; 318 MB in the first report) | **512 MB** | `--memory=384` |
| scheduler | 512 MB | 512 MB | 512 MB, 427 MB held (backup) | **512 MB** | |
| installer | 1 GB | 512 MB | 172 MB (plugin install) | **512 MB** | |
| updater | 256 MB | 128 MB | 67 MB | **128 MB** | |
| teme-db | 512 MB | 256 MB | 148 MB | **256 MB** | default `shared_buffers`, 128 MB |
| **total** | **5.5 GB** (5,632 MB) | **3.2 GB** (3,200 MB) | | **2.9 GB** (2,944 MB) | |

**Why web goes to 768 MB.** It did as well as 1 GB under the heaviest load, with 4 workers instead of 6, and held at most 339 MB, 44% of the limit. With 4 workers all hashing at once, Teme's own figures give 128 + 4 × 144 = 704 MB, still under 768 MB. A busier site gets 1 GB back (below).

### For a busy site

- **web 1 GB** (6 PHP workers): several editors signing in or working at once, or crawlers or Fediverse servers asking for many pages the cache does not hold.
- **worker-long 1 GB:** photos larger than a 24-megapixel camera's, which took worker-long to 318 MB in the first report. worker-long makes one photo's sizes at a time, so many photos at once take longer, not more memory. This is a margin, not measured.
- **teme-db 512 MB to 1 GB:** many thousands of posts. The database here is 26 MB.
- **scheduler 768 MB:** media of many thousands of photos, since restic's memory grows with the number of files it backs up.

The temecms-for-stackstead pull request puts the final limits in the file, and these in its README.

## What did not pass, or was not measured

- **Installing from Teme's plugin directory fails** for `teme/seo` 1.0.2, on a checksum, before memory is in question. The Git address worked. This is a problem in Teme or its directory, for the owner.
- **Teme's image overrides its own sizing** with its base image's 20 workers. Fixed in the Compose file with an empty value; the lasting fix belongs in Teme.
- **Sign-ins take 7 to 12 seconds** when ten people sign in at once on web's 1 CPU, at 768 MB and at 1 GB alike, and 14 to 20 seconds with the image's 20 workers.
- **Not measured:** an import from WordPress (on worker), a theme install, and a backup of a site with many thousands of files.
