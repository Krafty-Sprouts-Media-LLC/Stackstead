# 0003: Charts are hand-rolled SVG

**Superseded by [0007](0007-dashboard-design-v4.md):** charts use shadcn chart on Recharts (gaps via connectNulls false, keyboard access via accessibilityLayer).

**Context.** The dashboard needs line and area charts with hover values and visible gaps for missing data, matching the prototype's look in light and dark mode.

**Decision.** Port the small SVG chart from `docs/prototype/demo-v2/js/ui.js` into a React component. Null values break the line, so missing data never looks like zero.

**Consequences.** No chart dependency, and styling stays consistent. If we later need zooming, brushing or very large series, revisit with a library and record the change here.
