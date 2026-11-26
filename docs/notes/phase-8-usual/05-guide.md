# Phase 8, usual levels, task 5: guide, changelog and acceptance

Part of #654. Plan: Task 5.

- **Guide** (`docs/site/src/content/docs/alerts-and-uptime.md`): the rules table has the three usual rules and the disk forecast in place of Errors, Slow and Disk filling; a new section, "What usual means", says how the usual is learned (hour of the week, workspace time zone, median of 4 weeks, hours of trouble left out, 2 weeks needed), the floors, the fixed fallback, why nothing got quieter, when Visitors stop coming waits, and how the disk forecast works. The levels table and "If it doesn't work" are updated.
- **CHANGELOG** under [Unreleased]: "Before you update" says the disk alert is now a forecast (no alert at 85% on a disk that is not filling); Added has the usual alerts and the disk figure.
- **Acceptance**: #663, "Phase 8 usual levels: acceptance (owner, on a real server)".
