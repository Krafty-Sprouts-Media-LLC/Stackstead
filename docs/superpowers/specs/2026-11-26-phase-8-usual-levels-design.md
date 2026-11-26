# Phase 8, the last piece: usual levels and disk forecasts

Status: approved by the owner, 2026-11-26.
Drawing: `redesign/compare-phase8-baselines-v1.html` (owner's verdict 2026-11-26: "proposed"). Base drawing: `redesign/v6` (`views/more.js`, "What raises an alert"; `views/servers.js`, the disk figure).
References: the alerts study in `redesign/README.md` (2026-11-10, every reference: only temps learns a baseline) and ServerOS's disk forecast (checked 2026-11-26).
Parent spec, section 5.9: "Alert rules prefer baselines ('p95 > 3× its 7-day baseline for 10 min') over fixed numbers. Disk alerts use forecasts ('full within 30 days')." Phase 8 lists "baseline alert rules".

## 1. Why

Fixed numbers are wrong for most apps: 3 seconds is fine for a report and a disaster for a login page; 5% failing is normal for one API and a crisis for another. Stackstead learns what is usual for each app and alerts when it moves far from that, with nothing to set up. A disk alert at a fixed percentage comes too early on a big disk and too late on a fast-filling one; a forecast says when it will matter.

## 2. Goals, non-goals, anti-goals

Goals:
- Three built-in rules that compare with each app's usual level for this hour of the week: much slower, many more failing, visitors stop coming.
- The disk rule becomes a forecast (full within 14 days at its pace), with an immediate alert within 3 days or past 95%.
- Each alert says the usual beside the now.
- The disk figure shows "full in about N days", as v6 draws.

Non-goals (now): a person setting baselines, sensitivity, or seasonality (no settings at all); baselines on CPU or memory (memory has its own rule, out of memory; CPU alone does not hurt visitors); forecasting anything but disks. Your own limits (approved earlier) stay for numbers a person chooses.

Anti-goals:
- An alert storm on a quiet app (one request a minute that took 3 s is not "3 times slower").
- An alert on Monday morning because traffic always rises then.
- A baseline that learns a bad week as normal and goes quiet.
- More on screen than the drawing.

## 3. Approaches

- **Hour of the week, robust middle** (chosen): for each web part and measure, the 168 hours of the week **in the workspace's time zone**, each the median of the same hour over the last **4 weeks** of hourly averages (already kept 30 days), so one bad hour cannot move it; "how far" measured against that hour's usual, with floors. Simple, explainable ("on a Tuesday afternoon it is usually 300 ms"), handles daily and weekly rhythm.
- temps' robust standard-deviation band with configurable seasonality: more general, but needs settings per rule and is harder to explain in one sentence.
- A fixed multiple of the 7-day average (the parent spec's example): ignores rhythm, so Monday mornings and nights would fire.

The drawing settled the screens; the owner chose it.

## 4. The rules

All evaluated in the existing 30-second rules tick, **per web part, as today's slow and errors rules are** (keyed by the service, so the cause finder and routing work unchanged, and a slow login part is never hidden behind a busy fast one). The alert names the app and the part ("Telema's web …"). Alerts already open on a part carry on under the same kind. Every copy is evaluated, and routing turns quiet copies down to Tell me today, as it does for every alert today (they are not skipped). (My calls, after the builder check.)

**What counts as usual** (my calls, after the builder check):
- The hour of the week is in the workspace's time zone, so a clock change does not shift every pattern; a 23- or 25-hour day simply has one hour fewer or more of that label.
- An hour is left out of the usual when, in that hour, the part had any open alert, was deploying, was stopped, or its server was not reporting. So an outage is never learned as normal.
- An hour of the week needs at least 2 good values (of the 4 weeks) to have a usual; without one, that hour uses the fixed numbers (rules 1 and 2) or does not fire (rule 3).
- Missing samples are unknown, not zero.

1. **Much slower than usual**: the median response time (half answer within) over the last 10 minutes is at least **3 times** this hour's usual, **and** at least **500 ms**, **and** at least 20 requests in those 10 minutes. Clears when under 1.5 times for 10 minutes. Level: Tell me today (routing).
2. **Many more requests fail than usual**: the share of 5xx over the last 5 minutes is at least **3 times** this hour's usual **and** at least **2%**, with at least 20 requests. Clears under 1.5 times for 5 minutes. Level: Tell me today. **Nothing gets quieter than today:** at **5% or more** failing it stays today's errors rule, an outage (Wake me), whatever the usual. The usual only adds earlier, smaller alerts between 2% and 5%. (My call, after the builder check.)
3. **Visitors stop coming**: requests over the last 15 minutes are under **a third** of this hour's usual, **and** this hour usually has at least 60 requests in 15 minutes (so quiet apps and quiet hours never fire). Clears at half of usual. Level: Wake me (often an outage the checks do not see: DNS, a proxy, a bad deploy that answers 200 with nothing). **It holds off** while the part is deploying, stopped or crashing, while its server is not reporting, while the alerts gate is shut (after a control server restart), and while the app already has a Down alert open, so one cause never wakes twice; and it needs samples for the whole 15 minutes (missing samples are unknown, not zero).
4. **A disk will be full soon** (replaces "a disk passes 85%"): at its pace over the last 7 days (the slope of daily averages, ignoring a day that shrank), full within **14 days**: Tell me today; within **3 days**, or past **95%** whatever the pace: Wake me (data at risk). Not growing: no forecast. Clears when the forecast is beyond 21 days and use is under 90%.

**Until an hour of the week has a usual**, rules 1 and 2 use the fixed numbers they use today, at today's levels (3 s; 5%, an outage) and rule 3 is off for that hour. "Usual" never includes hours when that app had an open alert of the same kind (so a bad week is not learned as normal). (My calls.)

## 5. What a person sees

As drawn on the right of `compare-phase8-baselines-v1.html`.
- Alerts, "What raises an alert": the four rows with their how-fast words, and the line: "“Usual” is learned from the app’s last 4 weeks, hour by hour of the week, in your time zone. Until it has two weeks of an hour, these use fixed numbers (3 seconds, 5% failing)."
- The alert's words: "Telema answers 4 times slower than usual. Half its requests take over 1.2 s, for 12 minutes; on a Tuesday afternoon it is usually 300 ms." (the cause line adds "Started 3 minutes after deploy a41c9e2." when the cause finder knows). Failing: "Many more of Telema's requests fail than usual: 18% for 6 minutes; usually 0.4% at this hour." Visitors: "Visitors stopped coming to Telema: 40 requests in 15 minutes; usually 900 at this hour." Disk: "apps-01 will be full in about 9 days at its pace (81% now)."
- A server's disk figure: "130 of 160 GB, full in about 21 days" with the tip "At its pace over the last 7 days." or "Not filling" when it is not growing.

## 6. Constraints

- No settings; no new pages; the existing rules tick and hourly rollups; routing, quiet hours, cause lines and levels as for every alert.
- Tests with fixed histories: a weekly rhythm that must not fire; a real slowdown that must; a quiet app that must not; a bad week not learned; the disk slope with a shrinking day.

## 7. Decided by the owner

- 2026-11-26: the proposed version (`compare-phase8-baselines-v1.html`).
- Earlier (2026-11-24): your own limits as option A; "Stackstead learns what's normal" (option B) later. This piece is that later, for built-in rules only.

## 8. Settled after the builder check (2026-11-26)

An Opus reviewer read this as a builder would and asked six questions; all were settled as the local session's calls, written above: when "visitors stop coming" holds off and that missing samples are unknown (rule 3); the workspace's time zone for the hour of the week; 4 weeks, at least 2 good values, and outage hours left out of the usual; nothing gets quieter than today (5% failing stays an outage); per web part as today; quiet copies turned down by routing, not skipped.

## 9. Left to the builder

- The query that builds the 168-hour usual (computed hourly and cached, or on the fly).
- How "ignoring a day that shrank" is done in the disk slope, as long as a cleanup does not make a disk look "not filling" for a week.
