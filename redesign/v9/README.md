<!-- How to review the offline Stackstead V9 drawing and repeat its browser checks. -->
# Stackstead V9

V9 is V8.1 brought up to date with how Stackstead counts memory (2.1.0, 2.1.1): a server's **Memory** panel shows what is in use, what is counted (from the server's own busiest moment of the week, plus 15 %), what is kept free for the system and builds, and the **room for new apps**; **Will it fit?** counts a new part at half its limit, as a new part is counted until it has run a day; each app shows in use, counted and its limit. Not yet up to date: the server's provider and region, uptime and firewall rules shown in the drawing are figures Stackstead does not record.

Open `stackstead-v9.html` directly in a browser. The file includes the fonts, icons, styles, scripts and sample workspace. No installation or server is needed.

Everything is simulated, including deployments, the assistant, invitations, backups and suggested fixes. Reload to reset the sample workspace. When browser storage is available, this version remembers the overview layout, pinned apps, theme and saved log filters.

## Walkthrough

- **Overview** → **Customize**. Move or hide a section, then reset the layout. In Apps, switch between rows, cards and a server map.
- **Telema** → **Overview**. Select the worker, follow a dependency, compare the list view or open part details. On phones, use **All sections** to navigate.
- **Servers** → **apps-01**. Inspect allocation, enter a number of additional copies and vary their memory limit. The estimate covers memory only and reserves nothing.
- **Deployments** → **Failed** → **Beleteye**. Select the build step, inspect its output and replay or retry it. Step times on historical examples are estimates.
- **Overview** → **Worker out of memory** → **Inspect worker logs**. The timeline and log window share the incident time. Select a chart point or a timeline event, save a search, inspect a line or download the filtered log.
- **Addresses** lists certificate and DNS problems first. Expand an address to check it or review its records. **Backups** includes a test restore and on-demand backup progress. **Settings** searches across workspace groups.

## Source and verification

`index.html` loads the adjacent V7 simulation and detailed tools, including the terminal, files, variable editors and creation forms. V9 owns its workspace views and preferences. It does not load any source from V8 or V8.1. The generated standalone HTML can be moved elsewhere by itself.

From the repository root with Chrome and the existing web dependencies installed, run the following commands.

```powershell
node redesign/v9/pack.cjs
node redesign/v9/verify.cjs stackstead-v9.html
node redesign/v9/smoke.cjs stackstead-v9.html
```

The focused tests use offline Chrome. They check interactions, panel and label widths, long names, map overlaps and the docked assistant. The broader smoke check covers desktop and phone navigation, theme switching and shared tools. These checks address prototype risks described in [issue 1784](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1784) and [issue 1823](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/issues/1823). They do not test or change the production dashboard.
