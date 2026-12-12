# Add an app from an image or a Compose file (#192, piece 1)

Status: approved by the owner 2026-12-12 (the drawing). This short design writes down what was agreed in the conversation and the drawing.

## Why

Add an app takes only a GitHub repository, or a move from Dokploy. A workspace without GitHub can't start an app at all. The owner's friend's workspace on the same control server hit exactly this. Ready-made apps such as Uptime Kuma or Plausible need a repository holding just a `compose.yml` today.

It is also the base for templates (piece 2, #192): a template will be a pinned Compose file opened on this same path.

## Goals

- **Two new choices** under **Where its code is**, beside **GitHub** and **From Dokploy**: **An image** and **A Compose file**. Neither needs GitHub.
- **After Read it,** the page is Add an app's own proposal, with every check it makes today.
- **Who can use it:** owners and admins, as for GitHub.

## Non-goals

- Templates (piece 2).
- Building from source without a repository.
- Anything new in **Add a part**: it already offers an image and a Compose file.

## Anti-goals

- **No second reader.** A pasted file must never pass checks that a repository's file would fail.
- **The browser is never trusted.** The control server reads the file or image again when you choose Deploy, as it re-reads a repository today. It never takes the page's parts as they are.
- **The Docker socket and folders on the server are never mounted.** The import refuses them today, and that stays.

## Approaches

1. **One path: an image is a one-service Compose file, and both go through the reader Add an app uses for a repository's Compose file.** *(Chosen.)* One set of checks, one proposal, and templates reuse it.
2. **A separate image form, like Add a part's dialog.** Rejected: a second path to keep in step, and templates need the Compose path anyway.
3. **Send people to Add a part inside an empty app.** Rejected: there is no empty app to start from, and it skips the proposal (server fit, address, databases run by Stackstead).

## The design

**What the drawing shows:** `redesign/v7`, `#/new/app`, then **An image** or **A Compose file**. Code in `views/add-source7.js`, listed in `redesign/v7/README.md`.

**Reading** (`internal/apps`, beside `readProposal`):
- **A Compose file:** the pasted text goes through `fromCompose` with a `readFile` that serves only the pasted files: the main file plus the files it mounts. The import already supports pasting mounted files (`compose.Plan(file, files)`, each becoming a variable mounted as a file).
- **An image:** it becomes `services: <name>: image: <ref>`. Its port comes from the registry as for **Add a part** (`registry.Client.Ports`, the workspace's saved registry logins). Its `VOLUME` folders, read from the same image config, become volumes that are backed up. Add a `Volumes` read next to `Ports`.
- **The name** comes from the image's repository name, else the file's `name:`, else its first public service. `FreeName` applies, and the person may type another.
- **A service with `build:`** is left out with a note: "<service> builds from source, which needs its repository: use GitHub for it." If nothing is left to run, the read fails with that message.
- **Files the file mounts from beside it** are listed under **Files it reads**, one paste box each. Deploy waits until every one is pasted; the button names the first missing one.
- **Limits:** the same request-size limits as the Compose import's plan.

**API:**
- `POST /api/v1/workspaces/{ws}/apps/proposal/source`, body `{kind: "image" | "compose", image, file, files, name}`. It answers `{proposal, servers, takenNames}`, like `GET .../apps/proposal`.
- `app.create` gets an optional `source` `{kind, image, file, files}` in place of `repo`. With it, the control server reads the source again and keeps nothing from the browser but the person's choices: memory, server, address, values, left-out parts and shared variables.

**What is made:**
- **Images are pinned by digest** at deploy, as for an image part today.
- **New versions:**
  - **An image** turns on registry watching for its tag's line (`:1` watches `1.*`), **on** by default, as shown in **Decided for you**.
  - **A Compose file:** its images are watched and a new version is announced, not deployed. Changes to the file come in with **Import a Compose file again**.
- **There is no "Where it builds" section** and no "deploy on every push".
- **Activity:** "Added the app Plausible from a pasted Compose file on apps-01: …", or "… from the image louislam/uptime-kuma:1 …".
- **Fix the guide** `run-an-app.md`, which says the two choices are greyed "Coming soon". The page doesn't show them at all. Update `add-an-app.md` and `compose.md` for the new choices.

## Outside assumptions

- **A registry answers an image's config without a pull.** True for Docker Hub and GHCR, as `Ports` already relies on.
  - If the registry is down or refuses, say so, with a port box to fill by hand. Never guess a port silently.
- **Docker Hub limits anonymous reads.** Reading only the config counts as one manifest read, and a saved login lifts the limit.
- **A project's published Compose file may use `env_file`, a `build:`, or files beside it.** All three are handled: variables are listed, a build part is left out with a note, and files are pasted.

## Tests the builder must include

- An image becomes one part, with its port and its `VOLUME` folders from the registry. An unreachable registry gives the port box and the message.
- A pasted Plausible file gives a managed PostgreSQL and a plain ClickHouse. Its three mounted files are required, and Deploy is refused until they are pasted.
- A pasted file with a `build:` service leaves it out with the note. A file with only build services fails the read.
- `app.create` with `source` ignores parts sent by the browser that the source doesn't have, and still refuses a Docker socket or a server folder.
- A workspace with no GitHub installation can add an app from an image and from a Compose file.
- A developer or viewer is refused, as for GitHub.

## Left to the builder

- Where the new reader lives in `internal/apps`.
- The exact JSON names, following the existing proposal's.
- The words, following AGENTS.md and the drawing.
