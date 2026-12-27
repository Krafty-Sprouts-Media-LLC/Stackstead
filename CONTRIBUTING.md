# Contributing

Thank you for helping. Bug reports, ideas, better wording and code are all welcome.

## Report a problem or suggest something

[Open an issue](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/new). Say what you did, what you saw, what you expected, and your version (**Settings**, **Control server**). Remove passwords, keys and private addresses from logs and pictures first.

**Security problems never go in an issue.** See [SECURITY.md](SECURITY.md).

## Send a change

1. For anything bigger than a small fix, open an issue first, so nobody's work is wasted.
2. Fork the repository and make your change on a branch.
3. Add a test that fails without your change.
4. Run the checks below and open a pull request that names the issue (`Fixes #123`). If an AI tool helped, say so.

A maintainer reads every pull request before it is merged. New screens need a drawing agreed first, so ask in the issue.

## Run it on your computer

You need Go 1.27, Node 24 and Docker. On Windows, use `go run ./tools/task <target>` wherever this says `make <target>`.

1. `make dev-db` starts the development database (PostgreSQL 18 on port 5440).
2. `make dev` runs the control server at http://localhost:8080 and the dashboard, with live reload, at http://localhost:5173. It fills an empty database with sample apps, and the sign-in page lets you in without a password.

To simulate a server, create a join code for one in the dashboard, then in another terminal:

```sh
make dev-agent N=1 CODE=<join code> FP=<the --ca-sha256 value from the join command>
```

## The checks

| Command | What it checks |
|---|---|
| `make test` | The Go tests (Docker must be running) |
| `make lint` | Go style |
| `make web-check` | The dashboard: format, types and tests |
| `make docs` | The guides build, with no broken links |

[AGENTS.md](AGENTS.md) is the full guide: how the code is laid out, the rules it keeps, and how messages are worded. Read it before a larger change, and point your AI tool at it.

You keep the copyright of what you write. By contributing you agree that it is shared under the project's licence, the [Apache License 2.0](LICENSE).
