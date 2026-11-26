# G6 part 2b: the Warnings level on live logs (audit item 22)

Built: the live output on a part's Logs tab has a **Level** choice, All / Warnings / Errors, the drawing's one-box filter. Every live line now carries its level from the control server (#623), so the choice filters on it:
- Warnings shows warn and error lines.
- Errors shows error lines.

The existing "Errors (stderr)" choice stays beside it: it filters by output stream, not level, and is a different question.

Not built: the Warnings and Errors choices on kept output (the search tab) already use the server's level filter; nothing changed there.

Not tested: the live stream needs an event-source mock that the test suite does not have yet.
