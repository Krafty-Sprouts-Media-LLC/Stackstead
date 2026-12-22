<!-- How to open the V10 interactive prototype and repeat its offline checks. -->
# Stackstead V10

**This is the drawing the dashboard is being rebuilt to; it replaces v7 (#2046).** Whoever builds it starts with [HANDOFF.md](HANDOFF.md): the rules, the colours and sizes, every page and the order of work.

What Stackstead does not have yet (#2091: a server's provider and place, chosen icons, the Design System page in the menu) is hidden. Add `?later=1` before the `#` to see it.

Double-click `stackstead-v10.html` to open Telema on General under App settings. The file includes the sample workspace, fonts, styles and scripts. It works offline and can be moved on its own. All operations are simulated.

## Add an app

Double-click `add-an-app.html` for that page alone: choose GitHub, An image or A Compose file, import Happy, or press Try Plausible. Source: `create.js` and `create.css`.

## Design System

Open Design System in the workspace sidebar, or double-click `design-system.html` to start the portable dashboard on that page. Use the section links to try the component states in both themes. The form, menu, notification and confirmation examples are simulated. The table uses the sample app list. The gallery and shared defaults live in `system.js` and `system.css`.

## Architecture and motion

Double-click `bingegy-map.html` for the separate traffic study. Choose a destination such as Redis, then Trace request to follow a round trip. Try Traffic spike or Slow database, change speed, pause motion or switch themes. The map uses synthetic traffic. It starts paused when the browser requests reduced motion.

Orbit is the default Architecture view for all 11 sample apps. To see it in the dashboard, open `bingegy-orbit.html`. It opens the full V10 dashboard on Bingegy with Orbit selected. Use Orbit, Map and List to compare views inside Architecture. On small screens the classic map becomes a list, so the selector offers Orbit and List. Choose any part to inspect the same CPU and memory samples as the rest of the dashboard. Pause stops the visual motion while metrics continue to update. Open Telema to see connections for both Web and Worker. Keyboard users can press Tab to reach a part and Enter to inspect it. Orbit respects reduced motion.

Edit `flow.html`, `flow.css` and `flow.js` to change the separate study. Rebuilding generates all four portable files.

## App icons and logos

Open General under App settings and choose Change icon. Preview a logo at several sizes, then save or cancel. The app creation screen offers the same choices after you select a repository.

- Automatic uses bundled artwork for known demo websites and an initial elsewhere. Favicon looks up the current primary domain in this offline sample. No external request is made. Upload a favicon to try artwork from another site.
- Upload accepts PNG, WebP, SVG and ICO files up to 2 MB. The preview stores a 160 pixel PNG in this browser when storage is available. Choose Auto and save to remove a custom icon.
- Library has 20 choices. Initials lets you combine one or two letters with eight background colours.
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
node redesign/v10/independent.cjs
node redesign/v10/orbit.cjs
node redesign/v10/studio.cjs
node redesign/v10/identity.cjs stackstead-v10.html
node redesign/v10/navigation.cjs stackstead-v10.html
node redesign/v10/interiors.cjs stackstead-v10.html
node redesign/v10/smoke.cjs stackstead-v10.html
node redesign/v10/verify.cjs stackstead-v10.html
node redesign/v10/access.cjs stackstead-v10.html
node redesign/v10/review.cjs stackstead-v10.html
node redesign/v10/truth.cjs stackstead-v10.html
```

