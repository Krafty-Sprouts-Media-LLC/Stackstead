# G7 item 24: Home, fixes in place

Built: a full disk on Home now shows the v6 fix next to "See the disk", the
clearing of the build cache and unused images, greyed and marked Coming soon.
The server has no prune endpoint, so the fix cannot run yet.

Not built, because the server cannot do them yet (no endpoint found in the
router):

- Retry with more memory ("Give builds 2 GB and retry"), memory picks with
  "Apply and restart".
- Cancel on a running deploy.
- Suggestions with Approve and Not now.
- "Next at" in Backups, and the control-01 row in "Where everything runs".

These stay as the links they are today. Each becomes an in-place action when
the server gains its endpoint.

Questions for review:

1. Should the greyed fix show on every disk row, or only when the disk is above
   the 85 percent line where the row appears?
