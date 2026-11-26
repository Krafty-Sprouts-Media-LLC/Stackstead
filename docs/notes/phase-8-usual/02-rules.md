# Phase 8, usual levels, task 2: slower, more failing, or quieter than usual

Issue: #ISSUE (part of #654). Design: section 4, rules 1 to 3. Plan: Task 2. Builds on task 1 (#655).

## What it does

All three run in the 30-second rules tick, per web part, on the usual of the hour of the week now falls in (workspace time zone).

- **Much slower than usual** (`slow`, Tell me today). It fires when half the requests over 10 minutes take at least 3 times the usual, at least 500 ms, with at least 20 requests. It clears under 1.5 times. The words are: "Shop answers 4 times slower than usual. Half its requests take over 1.2 s, for 10 minutes; on a Wednesday morning it is usually 300 ms." Without a usual for the hour, it is the old rule: over 3 s, clears under 1.5 s.
- **Many more failing than usual** (`errors`, Tell me today). It fires when the share of 5xx over 5 minutes is at least 3 times the usual and at least 2%, with at least 20 requests. The words are: "Many more of Shop's requests fail than usual: 3% for 5 minutes; usually 0.4% at this hour." **Over 5% it is the outage it always was**, whatever the usual. When an alert raised below an outage becomes one, it is said again at once, at the outage's level, instead of waiting for its next reminder. It clears under 2%, or under 1.5 times the usual when that is lower, so nothing clears sooner than before.
- **Visitors stopped coming** (new kind `visitors-stopped`, Wake me). It fires when requests over 15 minutes are under a third of the usual, and only when this hour usually has 60 or more. It clears at half. The words are: "Visitors stopped coming to Shop: 40 requests in 15 minutes; usually 900 at this hour." It holds off, neither raising nor clearing, in these cases:
  - while the part is being deployed, or in the 15 minutes after a deploy ended;
  - while it has no running copy, or a Stopped or Crashing alert is open;
  - while a Down alert is open on any check of its app;
  - while its server has a Not reporting or Unreachable alert open;
  - while the alerts gate is shut;
  - while the server's own 15-second samples do not cover the window (a gap, or nothing in the last 2 minutes). Missing samples are unknown, never zero; the helper sends no site sample for a minute without requests, so the server's samples are what says the numbers can be trusted.
  - When an hour has no usual (or a quiet one), an open alert of this kind clears.
- The alerts name the app ("Shop"), or "Shop's web" when the app has more than one web part.
- Recovery words for the new kind: "Visitors are coming to … again, back after …".

## Where main differs from the plan

- The rules live in `internal/alerts/rules_usual.go` beside `rules.go`. The new kind's recovery words are in `messages.go`.
- The web's list of rules ("What raises an alert") gets the new kind in task 4, with the drawing's words.

## Tests

`internal/alerts/usual_rules_test.go` covers:
- slower than usual, with its words, clearing, its floors (500 ms, 20 requests), a report page usually at 2 s not slow at 3.5 s, and the fixed 3 s without a usual;
- more failing than usual, with its words, the outage at 5% said at once (the test fails without the escalation), clearing, and its floors;
- visitors stopped, with its words and clearing;
- each hold-off (Review Focus 2);
- a 4-week weekly rhythm computed by task 1, where a normal Monday 09:00 and a Saturday night raise nothing and a real Monday slowdown does (Review Focus 1).

The existing rules tests pass unchanged.
