# G4: the part panel (audit item 18)

## Done in this PR
- **Terminal** link for a developer on an app's part, opening the Terminal tab with the part chosen.
- **Restart** shows greyed as Coming soon. It wires in when the restart endpoint for one part merges.
- **CPU and memory lines** for the last hour, from the service metrics, when the part has numbers. Missing points leave a gap.
- **Recent log lines**: the last four lines the part printed, from its log stream. stderr lines are red.

## Not done (no data or a later step)
- The third cell (copies, disk with backup time, or restarts): copies come with the map fields in #552; disk and restarts have no data yet.
- The exception strip: exceptions are per project, not per part.
- The "Running since" and restart counts that v6 shows: no data yet.

## Checks
- `npx tsc -b`, `npx biome check .` (1 warning, 1 info, no errors), `npx vitest run` (apps tests pass; the part panel test now wraps in a QueryClient), `npm run build`.
- Screenshot: `21-part-panel-screens/after-panel.png` (telema's web part, 1440x900 light).
