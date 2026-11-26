# G6 part 2: the Logs tab, Pause and Follow (audit item 22)

Built: the live output on a part's Logs tab has a **Pause** button beside the stream state. Pause holds the lines on screen, and new lines wait until **Follow** is pressed. The note under the box says so.

Not built yet, for the next part of item 22:
- Warnings level (All / Warnings / Errors in one box). The stream does not say a line's level, only its output stream (stdout or stderr), so Warnings needs the control server to add a level to each line first. Errors (stderr) stays as it was.
- "Kept 14 days" and "Point at a warning for Explain" in the footer. Left out: the retention and the Explain action are not confirmed on the server.
- Pause has no unit test yet: the live stream test needs an event-source mock.

Unchanged: the Live / Search kept output switch, the search box, and the stream state.
