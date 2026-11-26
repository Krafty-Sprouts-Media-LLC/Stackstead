# G7 item 25: The control server's Overview, the update state

Built: while an update runs, the Stackstead box shows "Updating to <version>"
with the current step (downloading, backing up, updating), "Apps keep running
while it updates. About a minute." and a Watch it link to Settings, Updates.
If an update stopped with an error, it shows "The update to <version> did not
finish" with the error and a See why link.

Still as they were, on purpose:

- "Update now" still opens Settings, Updates. The v6 drawing runs the update
  from here, but the update must confirm the missing backup first, and that
  confirmation lives in Settings.
- The health line (Helper, Docker, Proxy, Firewall, Updates) is not drawn: the
  control server does not report those yet.
- Percent is not shown: the progress has no percent.

Questions for review:

1. Should "Update now" run the update from the Overview, with the same backup
   confirmation, or keep opening Settings?
