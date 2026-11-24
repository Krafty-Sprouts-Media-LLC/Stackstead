# Reachability, piece C: the port of an image

Issue #454. Seen 2026-11-23 on ss1: an app added from `nginx:latest` was given port 3000. nginx listens on 80, so the web proxy sent every visitor to a port where nothing answered, and the app still said Running.

## What it does

- **Add an app proposes the image's own port.** While the person types an image (after 600 ms), the dashboard asks `GET /api/v1/workspaces/{ws}/images/port?image=&tag=`. The control server reads the image's config from its registry (`registry.Client.Ports`, linux/amd64, with the workspace's registry login when it has one) and returns the TCP ports in `ExposedPorts`. It proposes 80 when the image exposes it, otherwise the lowest. When the image says nothing, or the registry cannot be read, it proposes 3000 and says so in a line under the port field. A port the person typed is never replaced.
- **Each running copy reports where it listens.** The helper already knew how to read the ports a process listens on (`Driver.Listening`); `Actual()` now fills `ListensOn` for every running copy, so the control server sees it every few seconds.
- **The alert** `wrong-port`: for an app part with a port, not a scheduled job, outside a deploy, when its copies listen but none on its port for one minute: "Visitors are sent to the wrong port: web", with "nginx listens on 80; Stackstead sends visitors to 3000." Severity outage (**Wake me**), as for any address that shows an error page. Its cause is known, with the button **Send visitors to 80** (80 when the part listens on it, else its lowest port). Nothing is raised while no copy listens yet or the helper does not say, so a slow start is not a wrong port. It ends as soon as a copy listens on the port visitors are sent to.
- **The fix, as a button** on the app's problem row (developer and up): it sets the part's port to the one it listens on (its health check too, when that checked the old port), through the usual settings write, and deploys the part. Both are recorded in Activity as any settings change and deploy are.

## Where it sits (redesign/v6)

- The Add an app dialog's port field (the drawing's field with a hint line under it).
- The app's page: the alert shows in the problem rows the page already has for open alerts, with its fix button before **Open it**. No new place was needed.

## Tests

- `internal/registry/registry_test.go`: `TestPorts_FromTheImageConfig` (TCP ports from a pushed image's config, sorted; UDP left out).
- `internal/api/app_handlers_test.go`: `TestImagePort_FromTheImage` (80 preferred, the lowest otherwise, 3000 with a note when the image says nothing or the registry fails, 422 with no image).
- `internal/alerts/rules_port_test.go`: listening elsewhere for a minute raises with the fix; listening on the port clears; nothing listening yet raises nothing.
- `internal/agent/reconcile_test.go`: Actual reports where a running copy listens.
- Web `routes/apps/apps.test.tsx`: Add an app proposes the image's port; the wrong-port row offers Send visitors to 80, which changes the port and deploys.
