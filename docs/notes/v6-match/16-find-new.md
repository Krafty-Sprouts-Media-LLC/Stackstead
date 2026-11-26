# 16 Find anything and the New menu (gap G2)

Step G2 of `docs/notes/v6-match/14-gap-audit.md`, items 8 and 9. Screenshots of
the live screens are in the pull request description.

## What changed

- **The New menu is v6's three**: App, Server, and Database for an app
  (PostgreSQL or Redis), in a flat list (item 9). Service, Compose file,
  Project, Person and Import from Dokploy leave the menu. Their dialogs and
  pages stay where they already are (an app's own pages, Settings, Imports).
- **Find anything, with nothing typed**: Go to (the pages, in the sidebar's
  order) and Do (Add an app, Add a server, the colours, Ask the assistant).
  "Waiting for you" and "Recent" are gone (item 8).
- **Find anything, typing**: Apps, Parts (a database is a part too) and Servers
  that match, then Go to and Do that match, Logs (kept, as approved), and
  "Ask the assistant: <what was typed>" when fewer than three things match.
  Addresses, deployments, people and variables are no longer listed in the
  palette; their own pages find them.
- **Placeholder**: "An app, a part, a server, a setting, or something to do".
- **Nothing found** says "Nothing called that." (v6's words). A failed search
  still says it could not search, and does not say "Nothing called that.".
- The recent-places module (`shell/search/recent.ts`) is removed; nothing used it.

## Where

- `web/src/shell/new-menu.tsx`: `newItems` returns the three items; `choose`
  opens the database dialog or the apps list (a database is a part of an app).
- `web/src/shell/search/SearchDialog.tsx`: the groups, the pages and Do lists,
  the Ask row, the placeholder and the no-results text.
- `web/src/shell/search/recent.ts`: deleted.
- Tests: `new-menu.test.tsx`, `search.test.tsx`, `routes/imports/imports.test.tsx`
  (its "only owners see Import from Dokploy" test is removed, since that item
  left the menu).

No address, setting or API changed.

## How it was checked

- `npx tsc -b`, `npx vitest run` (62 files, all tests), `npx biome check src`
  (one warning in an untouched file), `npm run build`.
- In the dev server with the seed data: the New menu shows the three items;
  Ctrl K with "bele" shows Logs, then Apps, then the Ask row when few match.

## Left or questioned

- **Addresses, deployments, people and variables** no longer show in Find
  anything. The drawing has no such group, and the rule is "clearer means
  less". This is a question for the owner (see the pull request). Their pages
  still find them.
- **Searching is still server-backed** (the workspace search), where the
  drawing filters a list in the page. Kept: it finds parts and servers beyond
  the sidebar's lists.

## Rulings and questions

- Question for review: drop Addresses, Deployments, People and Variables from
  Find anything? Default built: dropped, to match the drawing.
- Question for review: Service, Compose file, Project, Person and Import from
  Dokploy are no longer in the New menu. Default built: removed from the menu,
  reachable from their own pages.

## For the release notes

The New menu has three items: App, Server, and Database for an app. Find
anything opens with the pages and the things to do, and lists apps, parts and
servers as you type.
