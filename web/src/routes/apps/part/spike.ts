// The spike rule for "Suggest an alert" (Phase 8 rest, spec 6.2). A copy of
// internal/alerts SuggestLimit, tested with the same numbers: a spike is a
// point at least twice the median of the chosen range and at least the
// measure's floor, so a quiet app does not trigger it. The suggested limit is
// half-way between the median and the spike, rounded.

/** What a limit can watch. */
export type LimitMeasure = 'requests' | 'response_ms' | 'errors_pct' | 'cpu_pct' | 'mem_pct'

/** The smallest reading that counts as a spike. Errors have no floor, so no spike box. */
const FLOORS: Partial<Record<LimitMeasure, number>> = {
	requests: 20,
	response_ms: 500,
	cpu_pct: 50,
	mem_pct: 80,
}

/** What a suggested value is rounded to. */
const ROUNDINGS: Record<LimitMeasure, number> = {
	requests: 10,
	response_ms: 50,
	errors_pct: 5,
	cpu_pct: 5,
	mem_pct: 5,
}

/** The median of a list of readings. */
export function median(values: number[]): number {
	const sorted = [...values].sort((a, b) => a - b)
	const mid = Math.floor(sorted.length / 2)
	return sorted.length % 2 === 0 ? (sorted[mid - 1] + sorted[mid]) / 2 : sorted[mid]
}

/** A spike found in a chart's points. */
export type Spike = {
	/** Where in the points it is. */
	index: number
	value: number
	median: number
	/** The limit to suggest. */
	suggested: number
	/** The newest reading is back near the median. */
	wentBack: boolean
}

/** Finds the highest point when it is a spike; null when there is none. */
export function findSpike(values: (number | null)[], measure: LimitMeasure): Spike | null {
	const floor = FLOORS[measure]
	const points = values.flatMap((v, i) => (v == null ? [] : [{ v, i }]))
	if (floor === undefined || points.length === 0) return null
	const mid = median(points.map((p) => p.v))
	const top = points.reduce((a, b) => (b.v > a.v ? b : a))
	if (top.v < 2 * mid || top.v < floor) return null
	const step = ROUNDINGS[measure]
	const newest = points[points.length - 1].v
	return {
		index: top.i,
		value: top.v,
		median: mid,
		suggested: Math.round((mid + top.v) / 2 / step) * step,
		wentBack: newest < (mid + top.v) / 2,
	}
}

/** The limit to suggest for a chart's points, or null when it has no spike. */
export function suggestLimit(values: (number | null)[], measure: LimitMeasure): number | null {
	return findSpike(values, measure)?.suggested ?? null
}
