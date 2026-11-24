# 03 One app

Step 3 of the page order in `docs/notes/v6-rulings.md`. Drawing:
`redesign/v6/views/apps.js` (`VIEWS.app`, the tabs) and `views/environments.js`
(`envSwitch`, `envBanner`, `tabEnvs`). Pages: `web/src/v6/apps/AppPage.tsx`,
`AppSection.tsx`, `AppTop.tsx`. Screenshots (before, after, drawing; 1440x900 light
and a phone) are in the pull request description, not in the repository.

## What changed

| Drawing | Before | Now |
|---|---|---|
| The environment switch is in the title, a small button with a globe (production) or branch icon; its menu lists each copy with "Follows main, on apps-01" and "All copies" | A segmented row under the tabs, only with more than one copy | `app/env-switch.tsx`, in the title, same rule (more than one copy) |
| A copy that is not production gets a banner "You are looking at staging" with Back to production | Nothing | Banner under the header on every tab |
| Every tab stays on the copy shown | Tab links dropped `?env=` | Tab links carry `?env=` when there is more than one copy |
| Stackstead way tab shows a count of To do left and a flag for exceptions; Deployments shows a dot while a deploy runs | Plain names | Added |
| What needs you sits at the top of the Overview | Not shown | The open alerts of the shown copy's parts, as Home shows them |
| Overview side: Address "HTTPS, renewed by itself" and "Add your own domain"; The Stackstead way ("2 To do left", exceptions) | Address with "Its addresses"; the To do list on the Overview | Wording and the Stackstead way block as drawn; the To do panel left the Overview (the drawing has it on its tab only) |
| Deployments tab: one list for the whole app, newest first; "Every push to main deploys by itself"; Deploy main; Live / Replaced / Failed at Build; Explain | A part chooser and the part's table | `AppDeployments.tsx`; the part's own table, rollback and trigger log stay below under "Each part's own" |
| Environments tab: each copy with state, Guarded, On this page, branch, server, parts, live commit, deployed when; Add a copy; Open | A bare list and the branch box | `AppEnvironments.tsx`; the branch box stays below |
| Stackstead way tab: "2 of 4 done" with a ring, To do, Add a To do, Exceptions, "What every app does itself", Ask about the standard | Blank when the app had no notes | `ProjectStandard.tsx`, with empty states |

## Where

`web/src/v6/app/app-header.tsx`, `app/env-switch.tsx` (new), `apps/AppTop.tsx`,
`AppPage.tsx`, `AppSection.tsx`, `AppDeployments.tsx` (new), `AppEnvironments.tsx`
(new), `ProjectStandard.tsx`, `api/apps.ts` (`projectNotesQuery`), `parity.ts`,
`apps.test.tsx`, `CHANGELOG.md`. No address, setting or API changed. `appState`
(its wording) is changed by #464 and untouched here.

## How it was checked

- Tests added in `apps.test.tsx`: the switch is in the title and changes the copy, the banner and the tabs keep `?env=`, the Stackstead way count and empty state, Environments lists every copy, Deployments marks Live and Replaced.
- In `web/`: `npx tsc -b`, `npx biome check src`, `npx vitest run`, `npm run build`. The full Go suite is left to ci; no Go changed.
- Screenshots of the real dashboard on the dev seed, with a `staging` copy of Telema made through "Add a copy" (the seed has one copy per app).

## Left as Coming soon / still different

- **Add a To do.** Drawn greyed with "Coming soon": there is no action for it.
- **Metrics, Logs, Terminal, Variables, Domains, Settings** still choose a part inside the tab (`?part=`); the drawing's tabs cover every part ("Every part / web / worker", one list of variables with the parts that read each, per-domain upload size). That needs app-level reads the server does not have yet. See question 1.
- **Roll back to this** on a whole deployment: rollback is per part today, so it stays in "Each part's own".
- **Terminal** is "coming soon" as before; the drawing's is a demo shell.
- **What the app is** ("Project workspace: tasks and keywords") in the header: apps have no description field. Left out, not invented. See question 2.
- **Overview figures**: Visitors chart, per-part memory and CPU, Code, Backups and Variables side blocks. The seed has no traffic or helper numbers, and the Code/Backups/Variables blocks need reads per app.
- **Previews and Compare** on Environments and "Promote to production" on a copy: not built; promote stays per part.
- **What Stackstead does for X** list and "What X gets" on the Stackstead way tab: static copy and the variables list; left out for now.
- The dev seed has one copy per app, so the switch only shows after "Add a copy".

## Rulings and questions

No new rulings. Questions are in the pull request description.

## For the release notes

An app's page now has its environment switch beside its name and every tab keeps it. Deployments, Environments and Stackstead way are rebuilt to the drawing, and what needs you shows at the top of the Overview.
