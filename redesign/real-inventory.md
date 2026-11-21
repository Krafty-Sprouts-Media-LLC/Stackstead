# What the owner really runs (for the redesign)

Read from `C:\Users\kings\Downloads\Projects` on 2026-11-21 (each project's own files: Compose, Dockerfile, package.json, README). Every redesign drawing uses these names and shapes instead of the old demo company ("Harbour & Pine"). Which of these are live in production, and where, is still to be confirmed by the owner.

## Servers
- **Control server**: Hetzner CAX11 (Arm, 2 vCPU, 4 GB, 40 GB), Helsinki. Runs only Stackstead.
- **Test server**: 1 vCPU, 1 GB RAM, 25 GB SSD (joined 2026-11-21).
- **Dokploy host**: where most apps run today (their Compose files join `dokploy-network`).

## Full apps: Next.js with a database, a cache and background workers
| Project | What it is | What it needs |
|---|---|---|
| **Telema** | Project workspace (tasks, keywords) | Next.js web + worker (BullMQ), PostgreSQL 18, Redis, MinIO file storage |
| **Bingegy** | TV and movie tracker | Next.js + Hono, PostgreSQL 18 with pgvector, Redis, Meilisearch, RustFS file storage |
| **Beleteye** | (web + worker) | Next.js web + worker (BullMQ), PostgreSQL 18, Redis |
| **plantnimals** | Content site | Next.js, PostgreSQL 18, Redis, Meilisearch |
| **yenimibo** | (monorepo) | Next.js, PostgreSQL 16, Redis |
| **biobele** | One article in, graphics, posts, videos and podcasts out | Next.js, PostgreSQL 18, six media workers (light, graphics, video, audio): heavy CPU and memory |
| **Pinney** | App with a worker | React, PostgreSQL 17, Anthropic API |
| **Biribo** | Krafty Sprouts' internal finance and BI | Next.js, PostgreSQL 17 |
| **almanica** | US seasonal "near me" reference site | Next.js |

## Analytics
| **Countlytics** | Analytics for publishers, no cookies | ClickHouse + PostgreSQL 18 |
|---|---|---|

## Small tools: an Express app behind its own nginx
| Project | What it is | What it needs |
|---|---|---|
| **Happy** | Image playground (Seedream via Fal.ai), iPhone first | Express + nginx; no Dockerfile at the repo's top (it is in `app/`) |
| **Searchtura** | Search tool | Express + nginx |
| **SISE** | Image search (formerly IMGverse Search) | Express + nginx, Redis, sharp |
| **ImagePressor** | Image compression | Express, sharp |

## PHP
| Project | What it is | What it needs |
|---|---|---|
| **Teme** (temecms) | Laravel CMS with a React admin; many working copies (`teme-*`) | PHP + Vite, two PostgreSQL 18, Valkey |
| **DokployPress** | WordPress stack | WordPress, MariaDB 11.8, Redis, nginx, phpMyAdmin, SFTP, WP-cron and Action Scheduler runners, a pre-upgrade database snapshot |
| WordPress themes and plugins | `One WP theme`, `teme-plugins` | Built into WordPress sites, not run on their own |

## Smaller or in progress
- **Predictor**, **Puntrakr**: static HTML demos.
- **viddy** (article to short video), **Poddy** (scripts with the Anthropic API).
- **minabo**: Subtrackr (Go, one container) and Spendwise.

## What this means for the design
- **A "site" is several parts.** Almost every real app is web + worker + PostgreSQL + Redis, sometimes with search (Meilisearch), file storage (MinIO, RustFS) or ClickHouse. The design must show and create these as one thing, not as separate services to wire up.
- **Most come as Compose files**, already shaped for Dokploy (`dokploy-network`). Moving in from Dokploy and importing Compose are first-class paths, not extras.
- **Their own nginx is usually unnecessary.** Stackstead's proxy already does that job; the design should notice the nginx part and suggest dropping it.
- **Sensible defaults from the project itself.** Detect Next.js, Express, Laravel, WordPress, a Dockerfile in a subfolder (Happy's `app/`), a worker, which databases the Compose file asks for, and fill the form in.
- **Resources matter.** A 1 GB server fits Happy, Searchtura or ImagePressor; biobele's video and audio workers do not. Suggest sizes, and say plainly when something will not fit.
- **PostgreSQL 16 to 18, Redis and Valkey, MariaDB, ClickHouse, Meilisearch** are the databases to design for.
