# G6 part 1: the Stackstead way tab (audit item 23)

Added to the app's Stackstead way tab, as in the drawing (redesign/v6/views/apps.js, tabWay):

- **What Stackstead does for <app>**: the list of jobs the platform does for the app (address and HTTPS, compression and headers, upload size, health, copies and rollback, scheduled jobs, databases and backups, logs and usage). Upload size says "Set on each domain" instead of the drawing's "100 MB" because the page does not read the app's domains. Databases say "No database" when the app has none.
- **What <app> gets**: the variables Stackstead sets for the app (PORT, PUBLIC_URL, STACKSTEAD_APP, STACKSTEAD_PART, STACKSTEAD_ENVIRONMENT, plus DATABASE_URL when a database part is present). The drawing also lists REDIS_URL for cache parts; not added, because the summary the page reads has no cache kind.
- **Move to the Stackstead way** on each exception: a button, greyed and marked Coming soon, because the server has no action for it yet (the owner's rule for controls the server cannot do).

Not changed: To do, the add row (already Coming soon), and "What every app does itself".
