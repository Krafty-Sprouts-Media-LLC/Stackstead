# G6 part 3: Environments tags and Promote (audit item 20)

Built, on each copy in the app's Environments tab:
- **Same as production**: a copy whose live deployment runs the same commit as production's gets the tag (the drawing's "Same as production").
- **Promote**: a copy that is running and differs from production gets a Promote button, greyed and marked Coming soon, because the server has no promote action yet.

Not built, left for later parts of item 20:
- The in-place "Add a copy" panel (the drawing's panel). The page still opens the existing dialog.
- The Promote plan (what would change and where it goes), needing the promote action first.
- The Previews section with its fork waiting row. The component does not read previews yet.

Unchanged: the Guarded tag on production, Not deployed yet, Open, and the copy list.
