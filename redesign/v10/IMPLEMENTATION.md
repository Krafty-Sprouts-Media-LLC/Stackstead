<!-- Production handoff for the interactive Stackstead V10 drawing. -->
# Stackstead V10 implementation reference

## Scope

V10 is an offline interaction reference. The sample workspace, incoming traffic, resource history, assistant, deployments and restore operations are simulated. The running React dashboard and the Go services have not changed. Treat the prototype as a description of appearance and behaviour. The existing platform rules, permissions, API contracts and production tests still apply.

Start with section 1. The tables below identify where to implement each decision. Paths beginning with `web/` are relative to the repository root. Other paths are relative to this folder.

## 1. Entry points and sources

| Entry point | What opens | Source |
| --- | --- | --- |
| `index.html` | Editable workspace overview | Local files in this directory and `core/` |
| `stackstead-v10.html` | Telema app identity | Generated from `index.html` |
| `bingegy-orbit.html` | Bingegy with Orbit and its inspector | Same dashboard with a different starting route |
| `add-app.html` | Source selection and app setup | Same dashboard at `#/new/app` |
| `templates.html` | Template catalog and detail dialog | Same dashboard at `#/templates` |
| `design-system.html` | Interactive component states, typography, colours and icons | Same dashboard at `#/design` |
| `bingegy-map.html` | Separate traffic experiment | `flow.html`, `flow.js` and `flow.css` |

Each generated file travels independently. Run `node pack.cjs` in this folder after a source change. The source and packer use only local assets. The 41 base resources in `core/` originated in the earlier prototype. They are now owned here, with local fixes. Some historical function and class names remain. There is no dependency on another drawing directory. Load order matters because the simulator registers actions and views before the V10 views replace or extend them.

Browser-local preferences may be different between HTML files. In production, identify resources with stable workspace and resource IDs. Names, URLs and environment labels can change.

## 2. Shell and routing

Implement in `web/src/shell/shell.tsx`, `nav.ts`, `thing-nav.tsx`, `side-lists.tsx` and `web/src/router.tsx`. Compare against `navigation.js`, `navigation.css` and `workspace.js`.

- Workspace pages use a full navigation column by default. App, server and deployment pages use a workspace icon rail and a resource sidebar. The workspace menu expands over the content from its button or on keyboard focus, never on hover: the rail lies beside the resource sidebar and covered it (#2122). Hovering a rail icon shows its name. It should leave the content width unchanged.
- Desktop starting widths are 232 px for the full menu, 62 px for the rail and 222 px for the contextual sidebar. The top bar starts at 64 px. Use the shorter height variants from `navigation.css` on short screens.
- At 1000 px and below, the sidebar overlays the page. Keep hidden navigation out of the tab order. Return focus to the menu trigger on Escape. Close the overlay on navigation.
- Keep the selected app, environment, page, group and part consistent across the title, breadcrumb, sidebar and content. The browser Back action should reverse page and group navigation. If a destination lacks the current part, fall back to a valid resource section.
- Use the app switcher to keep a shared section such as Logs when changing apps. A part selection updates the overview and inspector together. Preserve the open state of Copies and previews through data refreshes.
- Route examples below describe the drawing's hash links. Use the production router and workspace scoping. Keep Design System as a review tool unless a product route is explicitly approved.

## 3. Component contract

Use the existing React components and tokens in `web/src/components/` and `web/src/styles.css`. The CSS values below are reference sizes for mapping or extending tokens. Avoid copying the prototype CSS or introducing page-specific raw values.

| Element | Reference | Review states |
| --- | --- | --- |
| Page heading | Geist 28/35, semibold | Long names, wrapping, status beside heading |
| Section heading | Geist 16/22, semibold | With and without icon or count |
| Paragraph and label | 14/21 and 13/18 | Muted explanation, label above field |
| Caption and technical text | 12/18 and Geist Mono 13/20 | Truncation, selection, masked value |
| Single-line field | 38 px outer height, 9 px corner | Empty, filled, focus, invalid, disabled |
| Multiline input | 78 px minimum for the standard description | Resize, paste, multiline validation |
| Actions and menus | Primary, secondary, quiet, destructive, icon-only | Hover, pressed, busy, unavailable, focus, Escape |
| Selection | Switch, checkbox, radio, segments, stepper, searchable multi-select | Keyboard selection, empty search, remove a chip, limits |
| Data display | Table, status badge, sparkline, inspector | Loading, no records, no matches, error, retry, long names |
| Feedback | Tooltip, popover, toast, confirmation, drawer | Mouse, touch, keyboard, dismissal and focus return |

Use `system.js` and `system.css` for examples, `controls.js` and `controls.css` for input behaviour and `access.js` for overlay focus. Preserve native selection on browsers without custom picker support. A tooltip supplements the label. Errors name the affected resource, explain impact and offer a recovery action. Never use colour as the only status signal.

For production, implement keyboard support in the shared components. Use semantic labels, visible focus, Escape, arrow navigation for menus and focus containment in modal dialogs. Keep Cancel as the safe initial action. Respect reduced motion for navigation, maps and loading effects. Test text against its real surface in both themes. The automated token check covers 13 pairs per theme and is only one part of accessibility review.

## 4. Orbit and resource inspector

Compare `overview.js`, `orbit.js`, `orbit-topology.js` and `orbit.css`. Integrate with the app page, part components, `mark.tsx`, `line-chart.tsx` and the existing query lifecycle.

1. Resolve a public entry part if present, otherwise Web or the first part. Show the empty app state when the list is empty. Do not invent visitor traffic for a private app.
2. Draw visitor links only to public parts. Add a directed link for each valid dependency in the selected environment. Ignore duplicate destinations, self-links and missing targets. Fall back to List if a topology cannot be represented legibly.
3. Use the circular layout for a single entry with up to four direct endpoints. Use the layered layout for shared storage, workers, jobs, multiple entry points and indirect connections. A shared database appears once. Do not infer that two parts communicate just because they share a server.
4. Measure the actual card with ResizeObserver. Connect projected endpoints with SVG curves. Animate only the selected part's adjacent connections. Keep inactive connections visible. An external service shows its provider instead of invented host metrics. Indicate a restart in text and mark the affected routes.
5. In the main app, Orbit is the initial view. Keep Map and List as alternatives. At narrow panel widths the classic Map is already a list, so use Orbit and List. A change in theme, window size or sidebar visibility must preserve the selected service and avoid overlap.
6. Use the same samples for the card, inspector and metrics page. The sample app reports CPU percent and memory in MB every second. The inspector toggles CPU and memory over 60 samples. Preserve gaps and show stale or missing data explicitly in production. Do not fabricate resource history.
7. Pause halts decorative motion while readings continue. Start paused for reduced motion. Stop observers and animation work when leaving the app, changing modes or unmounting the view.

Moving markers illustrate declared dependencies. They do not establish that a request was measured. Only label an actual request trace when the platform supplies trace data. The separate traffic study's scenarios and traces are examples.

### Acceptance fixtures

| Example | Behaviour to verify |
| --- | --- |
| Bingegy | Central Web with PostgreSQL, Redis, Meilisearch and Files |
| Telema | Worker restarting, healthy Web, three shared dependencies including external Files |
| Teme | Scheduled job reaches Web, two distinct PostgreSQL parts and Valkey |
| Biobele | Light and media workers share storage with Web |
| Searchtura | Public proxy routes to the app |
| Almanica and Uptime Kuma | One service without a fabricated dependency |
| Biribo, Countlytics, Pinney and Beleteye | Small direct or shared graphs, service selection and health |

## 5. Screen and integration matrix

| Area | Prototype evidence | React integration and behaviour |
| --- | --- | --- |
| Home and lists | `views.js`, `performance.js`, `overview.js` | `routes/home` and `routes/apps`. Retain widget order, pins, filters, list, cards and map views. |
| App overview | `#/app/telema` | `AppPage.tsx` and `AppTop.tsx`. Preserve environment, current deployment, warning, Orbit, inspector and metrics. |
| Templates | `templates.js`, `creation.css` | Use workspace-scoped catalog data, service requirements, versioned deployment definitions and saved preferences. Display only supported services. |
| App creation | `#/new/app`, `core/views/add-app.js`, `sources.js`, `creation.js`, `identity.js` | `AddAppPage.tsx` and related parts. Retain all supported production source types. Keep source validation on the control server. The sample Compose reader and template plans are UI fixtures. |
| Settings | `preferences.js` | `AppSettings.tsx` and server/workspace routes. One group per page, cross-group search, changed-only mode, visible apply timing, safe discard and separate danger section. |
| Variables and domains | `interiors.js`, `management.js` | `AppVariables.tsx` and `AppDomains.tsx`. Mask secrets, distinguish staged changes, and show address and certificate states. |
| Environments and deployments | `operations.js`, `interiors.js` | `AppEnvironments.tsx`, `AppDeployments.tsx` and deployment routes. Match history to deployment IDs. Show the failed step, active version and safe next action. |
| Logs, metrics, files and terminal | `diagnostics.js` and `interiors.js` | `routes/apps/part`, `routes/services` and `components/terminal`. Keep the target visible, preserve filters and apply existing file/command restrictions. |
| Servers | `#/server/apps-01` and control-server routes | `routes/servers`. Separate application capacity, hosted parts, maintenance and control-server management. |
| Backups | `#/backups` and `#/settings/backups` | `routes/backups`. Show retention, last successful run, restore target and test copy. Replacing live data is a separate confirmed change. |
| Alerts and Activity | `events.js` | `routes/alerts` and `routes/activity`. Retain actor, resource, severity, timestamp, date filter and incident links. |
| Identity, search and assistant | `identity.js`, `workspace.js` and `core/ai.js` | `components/mark.tsx`, `shell/search` and `assistant`. Reuse resource ID and permissions across every surface. |
| Authentication, invites and imports | `core/views/signin.js` and `core/views/moves.js` | `routes/auth` and `routes/imports`. Cover first setup, signed-out errors, recovery, invite acceptance and import review. Omit the drawing's scenario controls. |

## 6. State and data boundaries

- Preserve actual project, environment, service, domain and server relationships from the API. Never join workspaces or infer access from client-side filters. Use permission checks on the server. Reuse the existing action registry for writes, risk confirmation and Activity.
- Theme, pins and the icon preview may use local browser storage here. A real shared identity requires authorised workspace storage, validation and cache invalidation. The icon editor accepts PNG, WebP, ICO and SVG inputs up to 2 MB and generates a 160 px PNG. Never render untrusted source markup directly. The prototype uses bundled website icons, with initials as fallback. Automatic network lookup needs a separately reviewed fetch policy.
- Replace simulated timers with measured API samples and subscription cleanup. Keep secret values masked after submission, including in search, logs, errors, confirmations, history and assistant context.
- Do not install the generated HTML as a production dashboard. Follow the repository's current parity and drift tests and the approved production design baseline. Introduce any new tokens and routes through the project's normal review process.

## 7. Verification before handoff

Run the commands in `README.md`. Check desktop and phone, both colour themes, keyboard-only use, reduced motion and long names. Verify manual navigation from Overview to an app, its failing part, filtered logs and back. Test a failed action, a cancelled destructive action, unsaved drafts and role restrictions against a non-production backend before release.

The route audit checks page rendering, visible control names, declared event handlers, route links, layout bounds and graph membership. The scripted workflow checks exercise selected actions. They do not certify every possible interaction, assistive technology, backend state or browser.


## 8. Service and migration workflows

`workflows.js` owns the shared native dialog, keyboard focus return, service configuration, CI examples, upgrade trials and simulated tunnel sessions. `workflows.css` styles these views and the migration planner. `advanced.js` provides build, release, address and starting-data choices to `creation.js`. `migrations.js` carries decisions and app drafts across the migration stages. `volumes.js` keeps file edits and uploads in browser memory. `workflows.cjs` exercises these interactions using offline Chrome.

For production, use server-provided capabilities, engine versions, capacity checks and authorisation. Keep every actual infrastructure change on the action registry path. Never use the sample counts, timers or local state to decide that an upgrade or move is safe. See `V10-REVIEW.md` for the supported examples and remaining differences.
