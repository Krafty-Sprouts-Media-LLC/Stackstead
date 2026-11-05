# 0004: Dashboard toolchain

**Partly superseded by [0007](0007-dashboard-design-v4.md):** components are shadcn/ui on Base UI and icons are Lucide (not Phosphor). The table below shows the stack after the move to demo v4's stack (#28); the rest of this record stands.

**Context.** The dashboard is a single-page React app. It is built into `web/dist` and embedded in the control server binary (`web/embed.go`), so a release is one file with no separate web server. Versions were checked on npm on 2026-11-05 (Phase 1, Task 15).

**Decision.**

| Part | Version | Role |
|---|---|---|
| TypeScript | 7.0.2 | Type checking (`tsc -b`) |
| React | 19.3 | UI |
| Vite | 8.3 | Dev server and build |
| Tailwind CSS | 4.3 (`@tailwindcss/vite`) | Styling, with demo v4's theme in `src/styles.css` |
| shadcn/ui (base-nova) on Base UI | Base UI 1.9 | Components, copied into `src/components/ui` |
| Recharts | 3.10 | Charts, through shadcn's chart component |
| TanStack Router | 1.170 | Routing, code-based routes |
| TanStack Query | 5.106 | Server data and caching |
| TanStack Table | 9.3 | Tables (headless) |
| Lucide | 1.69 | Icons |
| Sonner, cmdk, input-otp | 2.0, 1.1, 1.5 | Toasts, the command palette, the two-step code field |
| Geist, Geist Mono | Fontsource 5.3 | Fonts, bundled |
| Vitest | 5.1 + Testing Library, jsdom | Tests |
| Biome | 2.6 | Formatting and linting |

**Why TypeScript 7.**
- It is the current stable release (7.0.2, July 2026), and `create-vite` 9 already scaffolds with it.
- It is the Go-native compiler. It checks the whole dashboard in about 2 seconds, which keeps `make build` and CI fast as the dashboard grows.
- Nothing in our toolchain needs the old JavaScript compiler API:
  - Vite and Vitest transform TypeScript themselves, without `tsc`.
  - Biome is a separate Rust tool.
  - Routes are code-based, so no route-generator plugin depends on the compiler.
- **Revisit** if a library we need requires the TypeScript 6 compiler API, for example typescript-eslint rules or a plugin that runs type-aware transforms. TypeScript 6.0 is the fallback; the code does not change.

**Other choices.**
- **Biome, not ESLint and Prettier.** One fast tool formats and lints, with one config file. `create-vite` now ships oxlint, which lints but does not format.
- **Fonts are bundled, not loaded from Google Fonts.** The dashboard makes no request to a third party, works offline, and leaks nothing about who opens it.
- **Code-based routes**, not file-based ones. There is no generator step and no generated file to commit. The route list is small and lives in `src/router.tsx`.
- **Tables use TanStack Table v9.** v9 is the current major version. Its API differs from v8 (`useTable`, `tableFeatures`, `table.FlexRender`). The adapter ships its own guides in `node_modules/@tanstack/react-table/skills/`.
- **`cn` is shadcn's own package**, not a look-alike. Its npm maintainer is shadcn, its provenance attestation names `github.com/shadcn-ui/cn` (`release.yml`), and the registry's components import it in place of `clsx` plus `tailwind-merge`. Checked 2026-11-05.
- **The product name lives only in `src/brand.ts`.** `index.html` takes the tab title from it.

**Rejected.**
- **Next.js and other server-rendered frameworks.** The control server is Go. The dashboard is a static app it embeds, and a Node server would add a second runtime to every install.
- **A component kit as a dependency.** shadcn/ui components are copied into `src/components/ui`, not installed as a package, so they can be read and changed. Stackstead's own display pieces (status, facts, panel, meter, table) are in `src/components/kit.tsx`.
- **The shadcn CLI and package.** Components come from the registry JSON through `web/scripts/install-shadcn.cjs`. The one stylesheet the components need from the `shadcn` package is copied to `src/shadcn.css`, instead of installing the CLI and its 32 dependencies.
- **next-themes.** It injects an inline script meant for server-rendered sites, which React 19 rejects and a strict Content-Security-Policy would block. `src/lib/theme.tsx` does the same job in 50 lines.

**Consequences.**
- `make build` needs Node 24 and npm. The Go tests alone do not: `web/dist/.keep` keeps the embed valid before the first dashboard build.
- CI runs Biome, the type check, the tests and a build (`web` job). Biome skips the copied shadcn files (`src/components/ui`, `src/hooks`, `src/shadcn.css`), so a re-install from the registry gives a clean diff.
