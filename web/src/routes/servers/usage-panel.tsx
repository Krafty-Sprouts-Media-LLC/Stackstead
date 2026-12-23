// How a machine is doing (redesign/v10-refresh refresh.js hostPlot10): its CPU, memory, disk and network
// now, each a button, and one chart of the chosen one over the range. An app server and the control
// server show the same panel; each reads its own figures.
import { useState } from 'react'
import type { MetricsRange } from '@/api/types'
import { CHART_RANGES } from '@/components/chart-card'
import { Glyph, type GlyphName } from '@/components/glyph'
import { LineChart } from '@/components/line-chart'
import { Panel } from '@/components/panel'
import { Seg } from '@/components/seg'
import { gb } from '@/lib/format'
import { cn } from '@/lib/utils'
import { fullIn, steady } from '@/routes/servers/parts'

type Line = (number | null)[]

/** A machine's figures over a range, as helpers and the control server both send them. */
export interface Series {
	cpuPct?: Line
	memUsedBytes?: Line
	diskUsedBytes?: Line
	netRxBps?: Line
	netTxBps?: Line
	peak?: { cpuPct?: Line; memUsedBytes?: Line }
	fullInDays?: number | null
}

/** What the machine is and uses now; no `now` while it does not report. */
export interface Machine {
	cpus: number
	memTotal: number
	diskTotal: number
	now?: { cpuPct: number; memUsed: number; diskUsed: number }
	/** Room for new apps, when the machine runs any. */
	room?: number
}

/** The words under each range's chart, oldest first. Live is the last hour. */
const TICKS: Record<string, string[]> = {
	'1h': ['60 min ago', '45', '30', '15', 'Now'],
	'24h': ['24 h ago', '18 h', '12 h', '6 h', 'Now'],
	'7d': ['7 days ago', '5 days', '3 days', '1 day', 'Now'],
}

const last = (vals: Line | undefined) => [...(vals ?? [])].reverse().find((x) => x != null)

/** The panel. `name` is the machine's, for the chart's own name. */
export function UsagePanel({
	name,
	machine: m,
	series: d,
	range,
	onRange,
	error,
	note,
	none,
}: {
	name: string
	machine: Machine
	series?: Series
	range: MetricsRange
	onRange: (r: MetricsRange) => void
	/** Why the lines could not be read. */
	error?: string
	/** What to know about the lines: when they stop. */
	note?: string
	/** What a figure says while there is none. */
	none: string
}) {
	const [chosen, choose] = useState<'cpu' | 'memory' | 'disk' | 'network'>('cpu')
	const now = m.now
	const rx = last(d?.netRxBps)
	const tx = last(d?.netTxBps)
	const sized = !!now && m.diskTotal > 0
	const diskPct = sized ? Math.round((now.diskUsed / m.diskTotal) * 100) : 0
	const full = fullIn(d?.fullInDays)
		.replace(/^, /, '')
		.replace(/^./, (c) => c.toUpperCase())
	const figures: {
		id: typeof chosen
		label: string
		icon: GlyphName
		value: string
		note: string
		/** One line on the chart: how it moves. */
		says?: string
		chart: { name: string; values?: Line; peak?: Line; max?: number; limit?: number }
		bad?: boolean
	}[] = [
		{
			id: 'cpu',
			label: 'CPU',
			icon: 'cpu',
			value: now ? `${Math.round(now.cpuPct)}%` : '—',
			note: now ? `of ${m.cpus} ${m.cpus === 1 ? 'CPU' : 'CPUs'}` : none,
			says: steady(d?.cpuPct),
			chart: {
				name: d?.peak?.cpuPct ? `${name} CPU: average and peak` : `${name} CPU`,
				values: d?.cpuPct,
				peak: d?.peak?.cpuPct,
				max: 100,
			},
		},
		{
			id: 'memory',
			label: 'Memory',
			icon: 'layers',
			value: now ? gb(now.memUsed) : '—',
			note: now ? `of ${gb(m.memTotal)}` : none,
			says: now
				? m.room != null
					? `${gb(m.room)} room for new apps`
					: `${gb(Math.max(0, m.memTotal - now.memUsed))} free`
				: undefined,
			chart: {
				name: d?.peak?.memUsedBytes ? `${name} memory: average and peak` : `${name} memory`,
				values: d?.memUsedBytes,
				peak: d?.peak?.memUsedBytes,
				max: m.memTotal * 1.05,
				limit: m.memTotal,
			},
		},
		{
			id: 'disk',
			label: 'Disk',
			icon: 'database',
			value: sized ? `${diskPct}%` : '—',
			note: sized ? `${gb(Math.max(0, m.diskTotal - now.diskUsed))} free` : none,
			says: full || undefined,
			chart: {
				name: `${name} disk`,
				values: d?.diskUsedBytes,
				max: m.diskTotal,
				limit: m.diskTotal * 0.9,
			},
			bad: diskPct >= 80,
		},
		{
			id: 'network',
			label: 'Network',
			icon: 'pulse',
			// The rates are in bits a second, as the helper sends them (#827); this says megabytes.
			value: now && (rx != null || tx != null) ? `${(((rx ?? 0) + (tx ?? 0)) / 8e6).toFixed(1)} MB/s` : '—',
			note: now ? 'In and out' : none,
			chart: {
				name: `${name} network`,
				values: d?.netRxBps?.map((x, i) => {
					const t = d.netTxBps?.[i]
					return x == null && t == null ? null : ((x ?? 0) + (t ?? 0)) / 8e6
				}),
			},
		},
	]
	const f = figures.find((x) => x.id === chosen) ?? figures[0]
	const drawn = f.chart.values?.some((v) => v != null)
	return (
		<Panel
			title="Resource usage"
			v7="use"
			className="flex flex-col"
			action={<Seg label="Range" small value={range} options={CHART_RANGES} onChange={onRange} />}
		>
			<div
				data-v7="meters"
				className="grid grid-cols-4 gap-1.25 px-4 pt-3.5 pb-1.5 @max-host-l/page:gap-0.5 @max-host-l/page:px-2.25 @max-host-s/page:grid-cols-2 @max-host-s/page:px-3 @max-host-s/page:pt-2.5 @max-host-s/page:pb-0"
			>
				{figures.map((x) => (
					<button
						key={x.id}
						type="button"
						aria-label={`${x.label}: ${x.value}, ${x.note}`}
						aria-pressed={x.id === chosen}
						data-v7={x.id === chosen ? 'meter-on' : 'meter'}
						onClick={() => choose(x.id)}
						className="min-w-0 rounded-10 border border-transparent px-3.25 py-2.75 text-left @max-host-l/page:px-1.75 @max-host-l/page:py-2.5 text-note text-ink-2 hover:bg-bg aria-pressed:border-brand/20 aria-pressed:bg-brand-soft aria-pressed:text-brand"
					>
						<span className="flex items-center gap-1.5">
							<Glyph name={x.icon} size="sm" />
							{x.label}
						</span>
						<strong
							className={cn(
								'mt-1 block text-lead font-switch tracking-switch tabular-nums',
								x.bad ? 'text-err-ink' : 'text-ink',
							)}
						>
							{x.value}
						</strong>
						<small className="mt-0.5 block text-fine leading-small8 text-ink-2">{x.note}</small>
					</button>
				))}
			</div>
			<div className="mt-auto px-5.5 pt-2.5 pb-4">
				{error && <p className="mb-2 text-ink-2">The charts could not be read. {error}</p>}
				{note && <p className="mb-2 text-note text-ink-3">{note}</p>}
				<p className="mb-2 min-h-lh text-note text-ink-3">{f.says}</p>
				<div className="min-h-36.25">
					{drawn && f.chart.values ? (
						<LineChart
							name={f.chart.name}
							values={f.chart.values}
							peak={f.chart.peak}
							max={f.chart.max}
							limit={f.chart.limit}
							height={145}
							tone={f.bad ? 'bad' : 'brand'}
						/>
					) : (
						!error && <p className="pt-14 text-center text-note text-ink-3">No numbers yet</p>
					)}
				</div>
				<div aria-hidden className="mt-1.75 flex justify-between text-tag text-ink-3">
					{TICKS[range]?.map((t) => (
						<span key={t}>{t}</span>
					))}
				</div>
			</div>
		</Panel>
	)
}
