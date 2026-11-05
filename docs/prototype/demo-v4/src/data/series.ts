// Seeded time series for charts (demo v2's B.series / B.labels): the same seed
// always gives the same line, so screenshots and reloads match. Values can be
// nulled out for a window to show a gap where a server was unreachable.

export type Range = '1h' | '6h' | '24h' | '7d' | '30d'

export const RANGES: Record<Range, { n: number; stepMin: number; label: string }> = {
	'1h': { n: 60, stepMin: 1, label: 'Last hour' },
	'6h': { n: 72, stepMin: 5, label: 'Last 6 hours' },
	'24h': { n: 96, stepMin: 15, label: 'Last 24 hours' },
	'7d': { n: 84, stepMin: 120, label: 'Last 7 days' },
	'30d': { n: 90, stepMin: 480, label: 'Last 30 days' },
}

/** A deterministic random number generator for a seed. */
export function rng(seed: string): () => number {
	let s = 0
	for (const c of seed) s = (s * 31 + c.charCodeAt(0)) >>> 0
	s = s || 1
	return () => {
		s = (s * 1664525 + 1013904223) >>> 0
		return s / 4294967296
	}
}

export interface SeriesOptions {
	min?: number
	max?: number
	dp?: number
	trend?: number
	spike?: { withinMin: number; afterMin?: number; add: number }
	/** Minutes-ago window with no samples (the line breaks there). */
	gap?: { fromMin: number; toMin: number }
}

/** A seeded series that follows a daily rhythm plus noise. */
export function series(seed: string, range: Range, base: number, amp: number, noise: number, o: SeriesOptions = {}): (number | null)[] {
	const r = rng(seed + range)
	const cfg = RANGES[range]
	const total = cfg.n * cfg.stepMin
	const out: (number | null)[] = []
	for (let i = 0; i < cfg.n; i++) {
		const minutesAgo = (cfg.n - 1 - i) * cfg.stepMin
		const hourOfDay = ((new Date().getHours() * 60 - minutesAgo) / 60 + 48) % 24
		const daily = Math.sin(((hourOfDay - 9) / 24) * Math.PI * 2)
		let v = base + amp * daily + (r() - 0.5) * noise
		if (o.spike && minutesAgo < o.spike.withinMin && minutesAgo > (o.spike.afterMin ?? 0)) v += o.spike.add
		if (o.trend) v += o.trend * (i / cfg.n) * (total / 1440)
		v = Math.max(o.min ?? 0, Math.min(o.max ?? 1e12, v))
		const missing = o.gap && minutesAgo <= o.gap.fromMin && minutesAgo >= o.gap.toMin
		out.push(missing ? null : +v.toFixed(o.dp ?? 1))
	}
	return out
}

/** X-axis labels for a range. */
export function labels(range: Range): string[] {
	const cfg = RANGES[range]
	const now = Date.now()
	return Array.from({ length: cfg.n }, (_, i) => {
		const d = new Date(now - (cfg.n - 1 - i) * cfg.stepMin * 60000)
		const time = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
		if (range === '30d') return d.toLocaleDateString([], { day: 'numeric', month: 'short' })
		if (range === '7d') return `${d.toLocaleDateString([], { day: 'numeric', month: 'short' })} ${time}`
		return time
	})
}

/** Rows for a chart: one object per point with a label and each series. */
export function rows(range: Range, series: Record<string, (number | null)[]>): Record<string, string | number | null>[] {
	const l = labels(range)
	return l.map((label, i) => {
		const row: Record<string, string | number | null> = { label }
		for (const [k, v] of Object.entries(series)) row[k] = v[i] ?? null
		return row
	})
}
