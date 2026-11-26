# G8 item 27: People (workspace Settings)

Gap audit item 27: the list was hand-built, with a menu per row and a leave panel. v6 is `.lines` rows (avatar, name, email, two-step tag, role) with an inline email and Invite.

## What changed

- Each person's row keeps the avatar, email, "You" tag, two-step tag and role. The kebab menu is replaced by a plain "Remove" button for admins on other people's rows. The menu held only that one item.
- Under the list, an inline email field and Invite. Pressing Invite opens the existing invite dialog with the typed address already in it, so the dialog's role choice and per-address links still work.
- Revoking a waiting invite is unchanged.

## Not changed

- The leave panel stays below the list. The drawing has no leave action on this page, but removing it would leave people with no way to leave a workspace. Its placement is the open question for review.
- The name line still shows the email. The member record has no display name, so the drawing's name cannot be filled from the server.

## Checks

- `tsc -b` passes.
- `vitest run src/routes/settings` passes (89 tests). The removal test now uses the Remove button. A new test checks that an address typed on the page opens in the invite dialog.
- `biome check` is clean on the changed files.
