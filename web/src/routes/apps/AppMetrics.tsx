// An app's Metrics, v6 (redesign/v6 apps.js tabMetrics): the whole app, not one
// part. Memory and CPU of all its parts added up over the range, then one row
// per part with what it uses now. A part's own charts open from its panel.
import { useQueries } from '@tanstack/react-query'
import { useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { serviceMetricsQuery } from '@/api/observe'
import type { MetricsRange } from '@/api/types'
import { type ChartSeries, MetricChart } from '@/components/metric-chart'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { partUse } from '@/routes/apps/parts-map'
import { useCurrentWorkspace } from '@/workspace'

const RANGE_OPTIONS: [MetricsRange, string][] = [
	['24h', '24 hours'],
	['7d', '7 days'],
]

const mb = (v: number) => +(v / 1e6).toFixed(1)

function label(iso: string, range: MetricsRange): string {
	const d = new Date(iso)
	return range === '7d' || range === '30d'
		? d.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
		: d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
}

/** Adds the values of each part's series, point by point, where they are all there. */
function total(series: (number | null)[][]): (number | null)[] {
	const n = Math.max(0, ...series.map((s) => s.length))
	return Array.from({ length: n }, (_, i) => {
		const vals = series.map((s) => s[i]).filter((v): v is number => v != null)
		return vals.length ? vals.reduce((a, b) => a + b, 0) : null
	})
}

/** The whole app's memory and CPU, over the range, and each part's line now. */
export function AppMetrics({ app, parts }: { app: string; parts: MapPart[] }) {
	const w = useCurrentWorkspace()
	const [range, setRange] = useState<MetricsRange>('24h')
	const served = parts.filter((p) => p.kind !== 'outside')
	const qs = useQueries({ queries: served.map((p) => serviceMetricsQuery(w.id, p.id, range)) })
	if (served.length === 0) return <p className="text-ink-2">Nothing here yet to measure.</p>
	if (qs.some((q) => q.isPending)) return <p className="text-ink-2">Reading the numbers…</p>
	const ok = qs.map((q) => q.data).filter((d) => d != null)
	const labels = (ok[0]?.times ?? []).map((t) => label(t, range))
	const memSeries: ChartSeries[] = [
		{
			key: 'mem-total',
			name: `${app}, all parts`,
			values: total(ok.map((d) => d.mem.avg.map((v) => (v == null ? null : mb(v))))),
		},
	]
	const cpuSeries: ChartSeries[] = [
		{ key: 'cpu-total', name: `${app}, all parts`, values: total(ok.map((d) => d.cpu.avg)) },
	]
	return (
		<div className="grid gap-10">
			<div className="flex items-center justify-between gap-3">
				<Seg label="Range" value={range} onChange={setRange} options={RANGE_OPTIONS} />
				<span className="text-note text-ink-3">Times in your time zone.</span>
			</div>
			<div className="grid gap-8 lg:grid-cols-2">
				<Section title="Memory, all parts" hint="Every part's memory added up, in megabytes.">
					<MetricChart series={memSeries} labels={labels} unit=" MB" height={160} />
				</Section>
				<Section title="CPU, all parts" hint="Every part's CPU added up, in percent of one core.">
					<MetricChart series={cpuSeries} labels={labels} unit="%" height={160} />
				</Section>
			</div>
			<Section title="Its parts now" count={served.length}>
				<ul className="divide-y divide-line">
					{served.map((p) => (
						<li key={p.id} className="flex flex-wrap items-baseline justify-between gap-2 py-2.5">
							<span className="font-medium">{p.name}</span>
							<span className="text-ui text-ink-2">{partUse(p)}</span>
						</li>
					))}
				</ul>
			</Section>
		</div>
	)
}
