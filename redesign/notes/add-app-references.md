# Adding an app: how the references do it (2026-11-21)

Sixteen references with a dashboard were read for this journey (Openship separately, in `openship-study.md`). Paths are inside `.references/`.

## What each does

| Project | The journey | What it works out for you | After Deploy |
|---|---|---|---|
| Coolify | Type, then server and destination (each skipped when there is only one), repository, "Check repository", a build form | Every Dockerfile in the repo, sub-folders included, with its port; Compose files; `.env.example` as variables | Lands on the app's settings. **Not deployed**: Deploy is on another page |
| Dokploy | A dialog asking a name; source, build and Deploy come later in tabs | Nothing | A toast |
| Zeabur | A drawer with one short form and "More settings" closed, then a review of what will be created | The image's port ("Port 8080, read from the image"); Compose services; PostgreSQL and Redis in a Compose file offered as managed databases; whether it fits | The service's page |
| Temps | Source, repository, then a configurator | Presets per folder in a monorepo; `DATABASE_URL` filled from the linked database; the app's own URL offered for `*_URL` | Deploys at once; "why it isn't reachable" if it is not |
| ZaneOps | One form, then "Created: Deploy now or go to the service" | Nothing | A link to the build log |
| devpush | Pick a repository, configure | Nothing | Deploy blocked with its reason |
| Stormkit | Repository list, Import, then an empty page saying to press Deploy | At build time | The deployment's page |
| Peon | One long dialog with every field | The branch | A toast |
| ServerOS | From a machine: library, configure, done | "Detect", with its reasons | "It will answer at ...", secrets to copy, Deploy another |
| ServerAvatar | One page in three numbered steps, with a readiness panel that stays in view | Defaults per app type | The app's page, with progress |
| seelf, HivePaaS, shokku, Reguant | A name first, the rest elsewhere | Little or nothing | Logs or the app's page |

No such journey to read: CapRover (its dashboard is another repository), Windmill, RootPanel, and the command-line ones (Kamal, Dokku, Piku, Capistrano, Deis, Flynn, Convox, Peas).

## Worth taking
1. **Read first, then pre-select** (Coolify `app/Traits/HasRepositoryDetection.php`): every Dockerfile found, the port from it, `.env.example` imported.
2. **Fill database variables from the database** (Temps `web/src/components/project/ProjectConfigurator.tsx`).
3. **A Compose file reviewed part by part,** with a database offered as a managed one (Zeabur `web/src/components/add/compose-drawer.tsx`).
4. **Say whether it fits before doing it** (Zeabur `web/src/components/plan/describe.ts`).
5. **A readiness panel in view: what is missing, and a jump to it** (ServerAvatar `frontend/components/applications/create-readiness-panel.jsx`).
6. **A done screen with the address** (ServerOS `panel-main/resources/js/components/workspace/DeployServiceDialog.vue`).
7. **Skip a choice that has one answer** (Coolify `app/Livewire/Project/New/Select.php`).
8. **Say what happens next in words:** "each push deploys within a minute" (Zeabur).

## Mistakes to avoid
- **Creating without deploying** (Dokploy, Coolify, Stormkit, HivePaaS): the person has to find Deploy somewhere else. This is what happened to the owner on the test server.
- **A name first, everything else later in tabs** (Dokploy, HivePaaS, shokku).
- **Every field in one dialog, nothing detected** (Peon, Reguant).
- **A required choice with nothing chosen** (Peon's server; the build pack in Dokploy and Peon).
- **Jargon:** Coolify's "Destination", Dokploy's "appName" beside "Name", Peon's "deploy_key".
- **Ending on a toast,** with no address and no log (Dokploy, Peon).
