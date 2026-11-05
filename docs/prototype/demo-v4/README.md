# Demo v4: the approved dashboard design

The clickable design the dashboard is built to match ([decision 0007](../../decisions/0007-dashboard-design-v4.md)). It shows the whole product: Phase 1 screens and the screens for later phases. It is v2's look and content, rebuilt with shadcn/ui on Base UI.

Everything is sample data held in memory. Nothing talks to a server.

## Run it

```bash
cd docs/prototype/demo-v4
npm ci
npm run dev
```

Open http://localhost:5182. `npm run typecheck` checks the types.

## Finding your way around

- **Ctrl/Cmd+K** opens the palette. It lists every page, the settings, and a **Signed-out screens (demo)** group: setup, sign in, two-step code, accepting an invite, and setting a password from a password link.
- Signed-out screens have a **Demo states** strip at the top for their error and edge states (wrong password, too many attempts, used or expired links, and so on). The strip is demo-only; the real screens do not have it.
- The workspace switcher (top left) moves between two sample workspaces: Harbour & Pine Studio and Okafor Bakeries.
- The avatar menu (top right) has **Sign out**, which opens the sign-in screen.

## Working on it

- Read [`CONVENTIONS.md`](CONVENTIONS.md) before changing a screen. It lists the shared pieces and the rules (no banners, colour only means state, every list has an empty state).
- **Adding a shadcn component.** Components come from the official registry, not the shadcn CLI. Download the item's JSON from `https://ui.shadcn.com/r/styles/base-nova/<name>.json` into a folder, then run:

  ```bash
  node ../../../web/scripts/install-shadcn.cjs <folder-with-json> src
  ```

  It writes the files into `src/components/ui`, fixes the import paths, and swaps icon placeholders for Lucide icons.
