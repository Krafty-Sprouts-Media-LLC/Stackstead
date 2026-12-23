<!-- How to open the V10 interactive prototype and repeat its offline checks. -->
# Stackstead V10

Double-click `stackstead-v10.html` to open Telema on General under App settings. The file includes the sample workspace, fonts, styles and scripts. It works offline and can be moved on its own. All operations are simulated.

## Standalone update preview

Open `update.html` for the control server update design. It starts partway through a simulated installation. Pause the preview or use the Preview menu to inspect the available release, completed installation, automatic recovery, missing backup and rejected signature. Choose Edit under Update settings for the schedule, time zone, channel and example release bucket. Reloading resets this simulation. No real infrastructure is contacted.

The main preview keeps the existing update screen for comparison. Build `update.html` separately after rebuilding the dashboard.

## Pinned apps

Use the plus beside Pinned apps in the expanded workspace sidebar, Manage pins on Apps, or the pin button on an app overview. The compact rail shows a pin icon. The list reads saved V10 choices first, then older V8.2 or V8.1 choices if the browser exposes them. Browsers may isolate storage across local HTML files. An intentionally empty list is preserved.

## Database

Open `database.html` or choose Database inside Telema. In the Architecture map, select PostgreSQL and choose Look inside. Choose a table to browse its rows, select a row to inspect the fields and copy its JSON, or open Structure to review types. Try the SQL example for grouped counts. Teme has separate content and analytics databases in the picker. These are read-only examples with generated rows. Use sample queries only.

## Add an app and Templates

Open `add-app.html` or choose Apps and then Add an app. Choose a repository, try the Docker image or Compose example, or open the existing Dokploy migration. The account selector and search field filter the sample repositories. An existing app opens its overview. Change the app icon, memory and server, try a private address or a custom domain, and review the summary. Use sample values only.

Open `templates.html` or use Templates in the workspace sidebar. Search by product or service, filter by category, sort by name or memory, and select a star to save a favourite in the current browser. A template opens a breakdown of its services. Use template takes you to the same configuration and deployment preview as the other sources.

The templates are 18 illustrative service plans. Image names, ports, allocations and backup choices demonstrate the interface. No manifests are pulled or run. The Compose reader handles a small indented YAML example with one to four image-based services. It does not interpret the full Compose specification. No files, credentials or configuration are sent anywhere. Deployments last for the current page session.

For the settings, database, migration and file workflows, see [V10-REVIEW.md](V10-REVIEW.md). It includes a walkthrough, the repository comparison and the limits of the simulation.

## Design System

Open Design System in the workspace sidebar, or double-click `design-system.html` to start the portable dashboard on that page. Use the section links to try the component states in both themes. The form, menu, notification and confirmation examples are simulated. The table uses the sample app list. The gallery and shared defaults live in `system.js` and `system.css`.

## Architecture and motion

Double-click `bingegy-map.html` for the separate traffic study. Choose a destination such as Redis, then Trace request to follow a round trip. Try Traffic spike or Slow database, change speed, pause motion or switch themes. The map uses synthetic traffic. It starts paused when the browser requests reduced motion.

Orbit is the default Architecture view for all 11 sample apps. To see it in the dashboard, open `bingegy-orbit.html`. It opens the full V10 dashboard on Bingegy with Orbit selected. Use Orbit, Map and List to compare views inside Architecture. On small screens the classic map becomes a list, so the selector offers Orbit and List. Choose any part to inspect the same CPU and memory samples as the rest of the dashboard. Pause stops the visual motion while metrics continue to update. Open Telema to see connections for both Web and Worker. Keyboard users can press Tab to reach a part and Enter to inspect it. Orbit respects reduced motion.

Edit `flow.html`, `flow.css` and `flow.js` to change the separate study. Rebuilding generates all six portable files.

## App icons and logos

Open General under App settings and choose Change icon. Preview a logo at several sizes, then save or cancel. The app creation screen offers the same choices after you select a repository.

- Automatic uses bundled artwork for known demo websites and an initial elsewhere. Favicon looks up the current primary domain in this offline sample. No external request is made. Upload a favicon to try artwork from another site.
- Upload accepts PNG, WebP, SVG and ICO files up to 2 MB. The preview stores a 160 pixel PNG in this browser when storage is available. Choose Auto and save to remove a custom icon.
- Library includes technology and template icons. Initials lets you combine one or two letters with eight background colours.
- Workspace settings, server settings and database settings offer a similar editor. Open the first group for that resource. The icons are for the dashboard only. No deployed website is changed.

## What to try

- Try the date filter in Activity and change the backup time in Workspace settings under Backups. Use the arrow keys within segmented controls, then press Enter to choose.
- Edit the app name and description, then save or discard the draft. Open a group in the second sidebar, search across groups, or select Changed only to review edits. Select Worker to see its own settings.
- Choose Back to Telema to see the app overview. From there, try the secret filter in Variables, switch addresses in Domains or choose a different part in Terminal.
- Open Backups from the workspace and filter by database or file storage. Choose Test a Telema restore to review the confirmation.
- Hover over the dark strip to see the workspace labels. Use the sidebar button above the page to keep them open. The workspace overview shows the full menu by default.
- Select Web or Worker in the second sidebar. The map and inspector follow the selection. Choose Inspect logs on the worker warning to see the incident window.
- Open Logs and click Telema above the section list. Find Teme and select it to open its logs. The server switcher works the same way.
- Open Settings on an app or server. On desktop the second sidebar now holds the settings groups. The back link returns to the resource.
- Open a deployment to compare other releases of the same app. On a phone use the top-left button for both menus or All sections for the current app.
- Click the Stackstead logo to return to the workspace. Customize, pinned apps and saved log searches use browser storage when available.

## Rebuilding

`index.html` opens the workspace overview. All source assets are local, including the simulation and tools in `core/`. Orbit uses `orbit-topology.js`, `orbit.js` and `orbit.css`. See [IMPLEMENTATION.md](IMPLEMENTATION.md) for layout rules, accessibility behaviour and guidance on implementing this design in React. Its navigation is in `navigation.js` and `navigation.css`. Settings live in `preferences.js`. The tool views and shared layouts are in `interiors.js` and `interiors.css`. The icon picker is in `identity.js`. Shared controls and icon styles are in `controls.js` and `controls.css`. Rebuild the portable preview after changing the sources.

Run these commands from the repository root. The build and isolated rebuild check only need Node.js. The browser checks also use Chrome and Playwright Core from the web dependencies.

```powershell
node redesign/v10/pack.cjs
node redesign/v10/update-preview.cjs
node redesign/v10/update.cjs
node redesign/v10/pins.cjs stackstead-v10.html
node redesign/v10/independent.cjs
node redesign/v10/creation.cjs stackstead-v10.html
node redesign/v10/workflows.cjs stackstead-v10.html
node redesign/v10/database.cjs database.html
node redesign/v10/orbit.cjs
node redesign/v10/studio.cjs
node redesign/v10/identity.cjs stackstead-v10.html
node redesign/v10/navigation.cjs stackstead-v10.html
node redesign/v10/interiors.cjs stackstead-v10.html
node redesign/v10/smoke.cjs stackstead-v10.html
node redesign/v10/verify.cjs stackstead-v10.html
node redesign/v10/access.cjs stackstead-v10.html
node redesign/v10/review.cjs stackstead-v10.html
```

