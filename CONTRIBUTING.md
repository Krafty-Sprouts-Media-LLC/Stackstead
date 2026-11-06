# Contributing

Stackstead is proprietary software of Krafty Sprouts Media LLC (see `LICENSE`). Contributions come from people and AI agents working with the owner's permission.

**Read `AGENTS.md` first.** It is the single guide for everyone working here: the architecture, the rules (every change goes through the action layer; messages people see are plain sentences that say what to do), the commands, testing, and how work is tracked.

In short:
1. Every piece of work has a GitHub issue with one status label (`status: planned`, `in progress`, `done`, `deferred` or `blocked`) and a type label.
2. Work happens on the current phase branch. A finished task has passing tests and lint (`make test`, `make lint`, `make web-check`, `make docs`) and is committed; pushes happen in batches.
3. Findings that do not block the task at hand are logged as issues, not fixed in passing.
4. Security problems are never reported in public; see `SECURITY.md`.

By contributing you agree that your contribution is owned by Krafty Sprouts Media LLC under the terms in `LICENSE`.
