# redesign

The new Stackstead UI/UX: one design that every area of the platform builds on. Nothing here is product code. Until an attempt is approved, the design in use is still `docs/prototype/demo-v4`.

**Rule for this folder:** every attempt gets a new numbered folder (`v1`, `v2`, ...). Once the owner has seen an attempt, it is never edited or deleted.

## Attempts

| Attempt | Files | What it tries | Owner's verdict |
|---|---|---|---|
| 1 | `v1/service.html` | The service page (booking-api). Everything demo v4's service page shows, in a fixed frame with far fewer sentences. | Waiting (2026-11-10). |

Pictures of each attempt are in `shots/`, taken at 1440 wide. `compare-v1.html` shows demo v4's service page beside attempt 1.

## The frame attempt 1 proposes

These are the rules every later screen would follow.

1. **The top bar is the platform.** The same eight areas on every screen: Home, Projects, Databases, Servers, Backups, Domains, Monitoring, Activity. Search, running deployments, alerts, settings and the assistant sit on the right.
2. **The left list is the thing you opened.** A service, database, server or settings area lists all of its sections down the left, always visible. There are no tab rows, so nothing ever scrolls sideways.
3. **Every page has the same order.** What it is and how it is doing, then what needs attention, then the numbers, then the lists.
4. **One short statement per item.** A problem is one bold line, one or two plain sentences and one technical line. Hints sit behind a small info mark instead of being printed under every heading.
5. **Colour means state only.** Always a dot and a word. Blue marks the current place and things in motion.
6. **Saved once, never typed again.** Registry logins, the GitHub link and backup storage are picked or matched, not re-entered.

### Where demo v4's sidebar links went

| demo v4 | Attempt 1 |
|---|---|
| Home, Projects, Databases, Backups, Servers, Domains & HTTPS | The same words in the top bar |
| Activity, Deployments | Activity (deployments are a view of it), plus the "deploying" pill |
| Metrics, Logs, Uptime, Alerts | Monitoring, which lists the four down its left |
| Templates | Inside New |
| Approvals & AI | The Assistant button, with the number waiting |
| Settings, Guidance hints, Dark mode | The settings button and the account menu |

### What the service page keeps from demo v4

Name, environment, state, Open, Terminal and Deploy. The six facts (address, source, server, last deploy, resources, backups). The problem with what happened, whether it matters, what to do, the technical line and its three buttons. Four health charts with a time range and Explain. Recent deployments. Latest log lines with Explain logs and Open logs. Replicas, workers, storage and connections. All seven v4 tabs and all eleven settings sections, now one click away in the left list.

## Looking at it

Open `v1/service.html` in a browser. No server is needed. Add `?theme=dark` to the address for the dark version.

## Borrowed pieces

- Fonts: Geist and Geist Mono (SIL Open Font License, `assets/fonts/LICENSE-Geist.txt`).
- Icons: Lucide (ISC licence), copied from the `lucide-react` package the dashboard already uses.
- Sample data: demo v4's invented workspace. Nothing is real, and nothing is sent anywhere.
