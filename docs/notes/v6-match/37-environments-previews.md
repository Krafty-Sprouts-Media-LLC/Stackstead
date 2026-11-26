# G6 item 20, part 3: Promote plan and Previews

Built: the Previews section under the copies list, drawn in place with a
"Coming soon" tag and one sentence on what is missing. The list keeps the
existing greyed Promote button with its "Coming soon" tag.

Not built, and why:

- **Promote plan** (v6 `promotePlan`: the build the copy runs now, variables that
  only that copy has, the guarded "promote into production" confirmation).
  Promoting is still done from a part's Deployments, and there is no
  environment-level promote action on the server yet. Drawing the plan without
  an action would show a button that cannot work, so Promote stays disabled.
- **Preview rows and the fork waiting row** (v6 `previewsSection`, `forkAllow`).
  The server keeps no previews and no fork pull requests. The Previews section
  says so instead of drawing invented rows.
- **Preview settings lines** (`pv.on`, `pv.sleep`, `pv.lock`, `pv.forks`,
  `pv.secrets`) belong with the app Settings work in G8/G9, not here.

Questions for review:

1. Is "Coming soon" on the Previews heading the right stand-in until the preview
   backend exists, or should the section be hidden entirely?
