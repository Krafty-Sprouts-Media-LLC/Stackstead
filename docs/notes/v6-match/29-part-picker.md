# G5 step 4: the part picker (audit item 19)

Owner brief item 19: drop the Part picker from the app's Settings, Deployments and Variables tabs. Coordinator default (a), built here:

- **Variables**: the app's Variables tab is the whole-app list plus shared variables. Each part's own variables (VariablesSection) now live in the part's Settings, under the section "Variables". No picker on the tab.
- **Domains**: the app's Domains tab is the whole-app address list. Each part's own domain form and list (DomainsSection) now live in the part's Settings, under "Domains". No picker on the tab.
- **Metrics**: kept on the Metrics tab with the picker, not moved. Viewers can open Metrics but not Settings (the router keeps Settings, Variables and Domains to developers and above), so moving it would hide per-part charts from viewers.
- **Logs and Terminal**: stay on the part panel with the picker, as the coordinator relayed.
- **Settings and Deployments**: the picker stays for now. Settings must still choose which part's settings to show, and Deployments' per-part rollback and runs need the deploy dialog moved too. Both are left for a follow-up once the part panel can choose a part.

Tests: the Variables and Domains tests in service.test.tsx now open the part's Settings at sec=variables and sec=domains. Metrics, Logs and Terminal tests are unchanged.

Open for the owner (also in the PR):
1. Are the Variables and Domains sections in Settings the right home, or should they sit under a "Parts & resources" heading as one group?
2. Should Metrics's per-part charts move to Settings too, once viewers can see Settings read-only?
