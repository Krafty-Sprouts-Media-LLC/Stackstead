// The Overview's layout (redesign/v10 overview.js VIEWS.home): its panels in the drawing's order,
// and the rows they make, a wide panel beside a narrow one. The drawing's Customize, which keeps a
// person's own order in the browser, is left out: #2091 lists it as not decided ("Pinned apps,
// saved log searches, Customize: in the browser in the drawing ... Decide").

/** The Overview's panels, in the drawing's order. */
export const PANELS = ['summary', 'performance', 'attention', 'apps', 'activity', 'servers'] as const
/** One of the Overview's panels. */
export type PanelKey = (typeof PANELS)[number]

/** One row of the Overview: a panel alone, or a wide panel and a narrow one side by side. */
export type OverviewRow = { one: PanelKey } | { wide: PanelKey; narrow: PanelKey; narrowFirst: boolean }

const WIDE: PanelKey[] = ['performance', 'apps']
const NARROW: PanelKey[] = ['attention', 'activity']

/**
 * The rows the panels make (redesign/v10 VIEWS.home): a wide panel next to a narrow one share a
 * row, the narrow one on the side it came from; every other panel has a row of its own.
 */
export function rowsOf(shown: readonly PanelKey[] = PANELS): OverviewRow[] {
	const rows: OverviewRow[] = []
	for (let i = 0; i < shown.length; i++) {
		const p = shown[i]
		const next = shown[i + 1]
		if (next && WIDE.includes(p) && NARROW.includes(next)) {
			rows.push({ wide: p, narrow: next, narrowFirst: false })
			i++
		} else if (next && NARROW.includes(p) && WIDE.includes(next)) {
			rows.push({ wide: next, narrow: p, narrowFirst: true })
			i++
		} else rows.push({ one: p })
	}
	return rows
}
