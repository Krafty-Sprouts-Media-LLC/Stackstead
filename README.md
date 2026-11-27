# Stackstead

Self-hosted deployment platform and control centre: run apps and databases on your own servers, with backups, monitoring and an assistant that explains everything in plain words.

Status: released (v1.3), all ten phases built. Start with `AGENTS.md`. The user guides are in `docs/site` (build them with `make docs`). What changed in each release is in `CHANGELOG.md`.

## Install or update a control server

Control servers are installed and updated from your computer, over SSH, from a release (see `docs/site`, "Install the control server"):

```sh
make deploy HOST=<server address> VERSION=v0.2.0 SSH_KEY=<key file>
```

Releases are made by pushing a `v*` tag; `VERSION=local` deploys the checked-out code instead. The server needs Ubuntu 26.04 or 24.04, or Debian 13 or 12.

## Develop locally

You need Go 1.27, Node 24 and Docker. On Windows, use `go run ./tools/task <target>` wherever this says `make <target>`.

1. Start the dev database: `make dev-db` (PostgreSQL 18 on port 5440).
2. Run the control server and the dashboard: `make dev`. The control server is at http://localhost:8080; the dashboard with live reload is at http://localhost:5173. The first start prints a setup link in the log.
3. Simulate servers on this machine: create a join code for a server, then run, in its own terminal:

   ```sh
   make dev-agent N=1 CODE=<join code> FP=<the --ca-sha256 value from the join command>
   ```

   Use `N=2` with a second join code for a second server. Later runs only need `make dev-agent N=1`.

Run the checks with `make test`, `make lint` and `make web-check`. `AGENTS.md` lists every target.

## Licence

Proprietary: copyright Krafty Sprouts Media LLC, all rights reserved (see `LICENSE`). Report security problems privately (see `SECURITY.md`).
