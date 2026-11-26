# Phase 9, terminals, task 7: guide, changelog and the acceptance list

Issue #525 (part of #518). Plan: `docs/superpowers/plans/2026-11-26-phase-9-terminals.md`, Task 7.

## What it does

- **New guide page:** `docs/site/src/content/docs/terminals.md`, in the sidebar under **Run apps**, after Domains. It covers:
  - Opening an app's terminal and a server's terminal.
  - Which user each one runs as.
  - What is recorded and what is never recorded.
  - Commands that are stopped first, and who may run one anyway.
  - That the danger check is a guard, not a wall: it can be beaten, and the record still shows every line.
  - The limits (15 minutes without input, 4 hours, 3 terminals open at once, nothing kept after a reload).
  - Switching terminals off for a server.
  - The copy and paste keys, and what to do when a terminal will not open.
- **CHANGELOG, [Unreleased]:**
  - Added: terminals.
  - Before you update: helpers update themselves, and a server whose helper has not updated says so on its Terminal tab.
- **Acceptance issue for the owner:** #535, "Phase 9 terminals: acceptance (owner, on a real server)", with the plan's eight checks.

## How it keeps the design's rules

The guide states the rules as built:
- **Who may open:** developers and up for an app's terminal; owners only for a server's.
- **Which user it runs as:** the image's own `USER` (root when it names none) for every role; `stackstead` on a server.
- **What is never recorded:** output, keys typed with echo off, and secret values.
- **Who may run a stopped command anyway:** owners and admins on production; the opener elsewhere; the owner on a server.

## Where main and the plan differ

- None. The sentences in the guide are the ones the code shows.
- The changelog links the guide by its path in the repository, as earlier entries do.

## Tests

The docs site builds and its link check passes (`npm run build` in `docs/site`).
