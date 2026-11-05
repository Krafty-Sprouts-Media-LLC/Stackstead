# Demo v4: conventions for porting screens

Demo v4 rebuilds demo v2 (`docs/prototype/demo-v2`, plain HTML/JS) in React with shadcn/ui, **keeping v2's look, density, navigation and every screen and piece of content**, while applying the rules below. It is a design demo with sample data held in memory; nothing talks to a server.

The owner chose v2 over a sparser shadcn-default demo (v3) on four counts: the look, the amount on screen, the navigation and page structure, and that it shows the whole product. **Do not simplify or drop content**: port every table, column, card, tab, button and explanation v2 has. Better states and behaviour are welcome; less is not.

## Stack (already set up; do not add dependencies)

- React 19, Vite, TypeScript 7 (`npx tsc -b` must pass), Tailwind CSS 4.
- shadcn/ui on **Base UI** (not Radix): components in `src/components/ui/`. Base UI uses a `render` prop, not `asChild`:
  - `<DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" />}>…</DropdownMenuTrigger>`
  - **A `Button` rendered as a link must also get `nativeButton={false}`:** `<Button nativeButton={false} render={<a href="#/x" />}>Open</Button>`. Without it Base UI logs an accessibility error.
  - Dialogs: `Dialog`, `DialogContent`, `DialogHeader`, `DialogTitle`, `DialogDescription`, `DialogFooter`; `AlertDialog` for destructive confirmation; `Sheet` for side panels (`side="right"`).
  - Tabs: `Tabs`, `TabsList variant="line"`, `TabsTrigger`, `TabsContent` (controlled `value`/`onValueChange`).
  - `ToggleGroup` is controlled with an **array**: `value={[x]} onValueChange={(v: string[]) => v[0] && set(v[0])}`.
  - Also available: badge, card, table, input, textarea, label, field, select, switch, checkbox, radio-group, tooltip, popover, hover-card, accordion, collapsible, item, empty, kbd, progress, skeleton, spinner, separator, scroll-area, avatar, breadcrumb, command, input-otp, chart, sonner.
- Icons: `import { Icon } from '@/lib/icons'` and **keep v2's icon names**: `<Icon name="ph-rocket-launch" className="size-4" />`. Lucide icons can also be imported directly from `lucide-react`.
- Toasts: `import { toast } from 'sonner'`; `toast('…')`, `toast.success('…')`.

## Shared pieces (use them; do not edit them)

- `src/state.tsx` → `useApp()`: `route` (`page`, `parts`, `q`), `go('#/…')`, `ws` (current workspace data), `update(w => { … })` to change sample data, `svc(id)`, `server(id)`, `project(id)`, `range`/`setRange`, `stage({svc, field, from, to})` for staged setting changes, `ask(question)` to open the assistant, `hints`, `meta` (workspace name), `wsId`.
- `src/components/kit.tsx`: `PageHeader`, `Panel`, `Facts`, `SimpleTable` (+ `Col`), `Status`, `SvcStatus`, `DepStatus`, `SevStatus`, `StatusPill`, `Dot`, `svcTone`, `Tag`, `Hint`, `A` (link), `Explain`, `EmptyState`, `Meter`, `MeterCell`, `Spark`, `RangePicker`.
- `src/components/metric-chart.tsx`: `MetricChart` ({ series: [{key, name, values, color?}], range, unit, max, threshold, height, fmt, area }).
- `src/components/issues.tsx`: `IssueItem` (a Needs-attention item with its actions).
- `src/components/steps.tsx`: `StepRunner` (an action's steps as they run).
- `src/data/series.ts`: `series(seed, range, base, amp, noise, {min, max, dp, spike, trend, gap})`, `labels`, `RANGES`. Use `gap: { fromMin, toMin }` for a window with no samples.
- `src/data/sample.ts` (`TYPES` for app/database types and their icons) and `src/data/types.ts`.
- `src/pages/home.tsx` and `src/pages/activity.tsx` are finished examples of the style. **Read home.tsx first.**

## Rules

1. **No banners.** v2 opened pages with a tinted "verdict" box. Instead, `PageHeader` takes `status={{ tone, word, sentence }}`: a small pill plus one plain sentence. Problems live where they apply: in an attention list, inside the affected card or row, or a destructive `Alert` only for a failed action with a retry.
2. **Colour means state only**, and state is always a dot plus a word (`Status`, `SvcStatus`, ...), never colour alone.
3. **Plain language.** Keep v2's copy and its "what happened / does it matter / what to do" pattern. Guidance text goes in `Hint` or `PageHeader desc` (hidden when Guidance hints is off). **No em dashes in UI text.**
4. **Real states.** Every list needs an empty state (the Okafor Bakeries workspace has empty deployments, issues, approvals, runs, rules, channels, tokens: **switch to it and check every screen**). Charts handle missing samples: `MetricChart` breaks the line at `null`; use `series(..., { gap })` where v2 implied an outage. Show what a role cannot see when relevant.
5. **Dense like v2**: 13 px table text, `Panel` cards, `SimpleTable` (or shadcn `Table`) with v2's columns. Wide tables scroll inside their card; the page never scrolls sideways at 390 px.
6. **Tabs and sub-pages use the address**: `#/service/booking-api?tab=settings`. Read `route.q.tab`, change it with `go(...)`, so Back works.
7. **Interactions behave**: buttons do something (open a dialog/sheet, run `StepRunner`, `update()` the data, toast). Destructive actions use `AlertDialog`; high-risk ones ask to type the name.
8. Files: **only create or edit files inside your own area folder** (`src/pages/<area>/`). Your `index.tsx` must keep exporting the page names it exports now. Split into more files inside your folder as you like. If you need a shared helper, write it in your folder.
9. Check your work: `npx tsc -b` passes with no errors in your files. Do not start dev servers or browsers; the coordinator reviews visually.

## Learned since v2 (apply where your area touches them)

- **Members vs People.** Settings has **Members** (one workspace: its people, roles, pending invites; for its owners and admins) and **People** (instance admin only: every account on the installation, how many workspaces each is in but never which, Reset two-step sign-in, Password link (single use, 1 hour), Make or remove instance admin). Pending invites offer **Revoke**, never "Copy link" (links are stored hashed). When the installation has one workspace, show People as a tab inside Members. Role descriptions, exact copy:
  - Owner: "Everything, including removing servers and deleting the workspace."
  - Admin: "Everything except removing owners, removing servers and deleting the workspace."
  - Developer: "Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations."
  - Viewer: "See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values."
  - Rules shown in the UI: only owners grant or remove the owner role; a workspace always keeps at least one owner ("A workspace needs at least one owner. Make someone else owner first.").
- **Control server card** (Settings): the dashboard address (for example `https://49-12-188-31.sslip.io`), its HTTPS state (public certificate, or "private certificate until port 80 is reachable"), and "Use your own domain": enter a domain; if its DNS points elsewhere say "panel.example.com points to 203.0.113.9, not this server (49.12.188.31). Add an A record for panel.example.com pointing to 49.12.188.31, then try again."; on success the old address keeps working and redirects.
- **Servers.** Add server: name, then one command to run as root (`curl -fsSL https://…/install.sh | sudo sh -s -- --control … --join XXXX-XXXX --ca-sha256 …`), single use, expires in 1 hour, supported systems "Ubuntu 26.04 or 24.04, Debian 13 or 12". Server page: usage cards (big %, real amount, bar, a "?" explaining the number, a plain footnote), then CPU full width and a 2x2 grid of charts (memory, disk with "Alert at 90%" line, network, load) with a time range; gaps where the helper could not report. An offline server shows "No live data while offline", never 0%. Remove: type the server name; "Its helper stops and can no longer connect. The machine itself is not deleted at your provider."
- **Status words** for servers: Online, Offline ("Not reporting since …"), Waiting for helper.
