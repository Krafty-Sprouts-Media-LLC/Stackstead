# 0007: Dashboard design: demo v4 (v2's look on shadcn/ui)

**Context.** Four design rounds:
- **demo v1:** judged shallow.
- **demo v2:** approved at the time, but later judged "a mess" because tinted verdict banners crowded every page.
- **demo v3:** shadcn's default look, data first; it lost v2's look, density, navigation and completeness.
- **demo v4:** the owner approved it on 2026-11-05. It keeps all four, rebuilt with shadcn/ui, and applies v3's rules.

**Decision.** The dashboard is built to look and behave like `docs/prototype/demo-v4`.

- **Scope:** every dashboard page, plus the signed-out screens: first-time setup, sign in, the two-step code, accepting an invite, and setting a password from a password link, each with its error states.
- **Components:**
  - shadcn/ui on **Base UI**, style "nova", installed from the official registry (`ui.shadcn.com/r/styles/base-nova/*.json`) with `docs/prototype/demo-v4/tools/install-shadcn.cjs`. The shadcn CLI is not used.
  - **Look:** shadcn's zinc palette, v2's cobalt accent (`cobalt-*`, the focus ring and chart colour 1), Geist and Geist Mono, 8 px corners.
- **Layout:**
  - **Navigation:** v2's six groups (Overview, Ship, Data, Infrastructure, Observe, Assistant) plus Settings.
  - **Density:** v2's, with 13 px table text.
  - **Shell pieces:** the Ctrl/Cmd+K palette, the assistant dock and the staged-changes bar.
- **Rules:**
  - **No banners.** Page status is a pill plus one sentence. Problems sit in "Needs attention" or inside the card or row they concern. A destructive alert appears only for a failed action, with Retry.
  - **Colour only means state**, and state is always a dot plus a word.
  - **Every list has an empty state.** Charts break the line where samples are missing. An offline server shows "No live data while offline", never 0%.
  - **Plain language** in the "what happened, does it matter, what to do" pattern. Guidance text can be switched off ("Guidance hints").
- **Charts:** shadcn chart on **Recharts**, with `connectNulls={false}` and `accessibilityLayer`, so keyboard users can step through values. This **supersedes 0003**.
- **Icons:** **Lucide** (shadcn's default). The demo keeps a map from v2's Phosphor names. This supersedes the Phosphor choice in **0004**.

**Why.**
- The owner judged v2 better on look, amount on screen, navigation and completeness.
- shadcn/Base UI gives accessible dialogs, menus, focus handling and keyboard use that v2's hand-written HTML lacked.
- Recharts' accessibility layer fixes keyboard access to chart values (#21).

**Consequences.**
- `web/` moves to the demo v4 stack before Tasks 16 and 17. That means the theme, the components in `src/components/ui`, and the kit components (`PageHeader`, `Panel`, `Facts`, `SimpleTable`, `Status`, and so on).
- Phase 1 screens are copied from the demo and wired to the real API. Screens for later phases stay in the demo as the target.
- Bundle size grows by Recharts, about 100 KB gzipped, which is acceptable for an admin dashboard.
