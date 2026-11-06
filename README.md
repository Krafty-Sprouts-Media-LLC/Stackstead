# Stackstead

Self-hosted deployment platform and control centre: run apps and databases on your own servers, with backups, monitoring and an assistant that explains everything in plain words.

Status: Phase 1 (foundation) in progress. Start with `AGENTS.md`. The user guides are in `docs/site` (build them with `make docs`).

## Install a control server

On a fresh Ubuntu 26.04 or 24.04, or Debian 13 or 12 server, as root:

```sh
curl -fsSL <release>/install-control.sh | sudo sh
```

It installs PostgreSQL 18 and the control server, gives the dashboard an HTTPS address from the server's IP (no domain needed), and prints a one-time link to create your account. Until releases are published, build the files with `make release` and run the script with `--from dist/release`.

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
