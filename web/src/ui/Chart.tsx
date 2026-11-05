// A time-series line chart in plain SVG (decision 0003). A null value means
// "no sample in that bucket": the line breaks there instead of being drawn
// across, so an outage shows as a gap, never as a made-up straight line.
import { useState } from 'react'
import { MUTED } from './tone'

/** One line. `values` lines up with `labels`; null is a gap. */
export type ChartSeries = { name: string; values: (number | null)[]; color?: string }

/** Props for Chart. */
export type ChartProps = {
	series: ChartSeries[]
	/** One label per value, shown on the x axis and in the hover readout. */
	labels?: string[]
	unit?: string
	/** Top of the y axis; defaults to a round number above the highest value. */
	max?: number
	/** A horizontal line, for example where an alert fires. */
	threshold?: { value: number; label: string }
	height?: number
	/** Formats a value for the axis and readout; defaults to the number plus unit. */
	format?: (v: number) => string
	/** What the chart shows, for screen readers. */
	label?: string
}

const PALETTE = ['#3753d4', '#0e9f6e', '#d97706', '#be185d', '#6b7280']

/** A round axis maximum (1, 2, 5 or 10 times a power of ten) at or above v. */
export function niceMax(v: number): number {
	if (!(v > 0)) return 1
	const p = 10 ** Math.floor(Math.log10(v))
	const n = v / p
	return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * p
}

/** Splits values into runs of consecutive samples, keeping their positions. */
export function runs(values: (number | null)[]): { i: number; v: number }[][] {
	const out: { i: number; v: number }[][] = []
	let cur: { i: number; v: number }[] = []
	values.forEach((v, i) => {
		if (v == null) {
			if (cur.length) out.push(cur)
			cur = []
		} else cur.push({ i, v })
	})
	if (cur.length) out.push(cur)
	return out
}

/** The chart. */
export function Chart({
	series,
	labels = [],
	unit = '',
	max,
	threshold,
	height = 150,
	format,
	label,
}: ChartProps) {
	const [hover, setHover] = useState<number | null>(null)
	const n = Math.max(0, ...series.map((s) => s.values.length))
	const present = series.flatMap((s) => s.values.filter((v): v is number => v != null))
	const fmt = format ?? ((v: number) => `${+v.toFixed(Math.abs(v) < 10 ? 1 : 0)}${unit}`)

	if (present.length === 0) {
		return (
			<div style={{ height }} className={`grid place-items-center text-[13px] ${MUTED}`}>
				No samples in this time range yet.
			</div>
		)
	}

	const top = max ?? niceMax(Math.max(...present, threshold?.value ?? 0) * 1.1)
	const x = (i: number) => (n > 1 ? (i / (n - 1)) * 1000 : 500)
	const y = (v: number) => 100 - (Math.min(v, top) / top) * 100
	const ticks = [top, top / 2, 0]
	const xTicks = n > 1 ? [0, Math.floor(n / 4), Math.floor(n / 2), Math.floor((3 * n) / 4), n - 1] : [0]
	const pct = (i: number) => (n > 1 ? (i / (n - 1)) * 100 : 50)

	function onMove(e: React.MouseEvent<HTMLDivElement>) {
		const r = e.currentTarget.getBoundingClientRect()
		if (r.width <= 0 || n === 0) return
		const i = Math.round(((e.clientX - r.left) / r.width) * (n - 1))
		setHover(Math.max(0, Math.min(n - 1, i)))
	}

	return (
		<div className="select-none">
			<div className="relative flex" style={{ height }}>
				<div className="flex w-16 shrink-0 flex-col justify-between whitespace-nowrap pr-2 text-right text-[11px] text-zinc-400">
					{ticks.map((t) => (
						<span key={t}>{fmt(t)}</span>
					))}
				</div>
				{/* biome-ignore lint/a11y/noStaticElementInteractions: the hover readout is a mouse convenience; keyboard access to values is tracked in issue #21. */}
				<div
					data-testid="chart-plot"
					className="relative flex-1"
					onMouseMove={onMove}
					onMouseLeave={() => setHover(null)}
				>
					<div aria-hidden="true" className="absolute inset-0 flex flex-col justify-between">
						{ticks.map((t) => (
							<div key={t} className="border-t border-dashed border-zinc-200 dark:border-zinc-800" />
						))}
					</div>
					{threshold && (
						<div
							className="absolute inset-x-0 border-t border-rose-400/70"
							style={{ top: `${y(threshold.value)}%` }}
						>
							<span className="absolute -top-4 right-0 text-[10px] text-rose-500">{threshold.label}</span>
						</div>
					)}
					<svg
						role="img"
						aria-label={label ?? series.map((s) => s.name).join(', ')}
						viewBox="0 0 1000 100"
						preserveAspectRatio="none"
						className="absolute inset-0 h-full w-full overflow-visible"
					>
						{series.map((s, si) => {
							const color = s.color ?? PALETTE[si % PALETTE.length]
							return runs(s.values).map((run) => {
								const line = run
									.map((p, k) => `${k ? 'L' : 'M'}${x(p.i).toFixed(1)},${y(p.v).toFixed(2)}`)
									.join(' ')
								const first = run[0]
								const last = run[run.length - 1]
								return (
									<g key={`${s.name}-${first.i}`}>
										{series.length === 1 && run.length > 1 && (
											<path
												d={`M${x(first.i).toFixed(1)},100 ${line.replace(/^M/, 'L')} L${x(last.i).toFixed(1)},100 Z`}
												fill={color}
												opacity={0.08}
											/>
										)}
										<path
											data-line=""
											d={run.length === 1 ? `${line} l0,0` : line}
											fill="none"
											stroke={color}
											strokeWidth={run.length === 1 ? 4 : 1.6}
											strokeLinecap="round"
											strokeLinejoin="round"
											vectorEffect="non-scaling-stroke"
										/>
									</g>
								)
							})
						})}
					</svg>
					{hover != null && (
						<>
							<div
								aria-hidden="true"
								className="pointer-events-none absolute inset-y-0 w-px bg-zinc-500/45"
								style={{ left: `${pct(hover)}%` }}
							/>
							<div
								role="tooltip"
								className="pointer-events-none absolute top-1 z-10 min-w-32 rounded-md border border-zinc-200 bg-white px-2.5 py-1.5 text-xs shadow-lg dark:border-zinc-700 dark:bg-zinc-900"
								style={
									pct(hover) > 60
										? { right: `${100 - pct(hover)}%`, marginRight: 8 }
										: { left: `${pct(hover)}%`, marginLeft: 8 }
								}
							>
								{labels[hover] && <div className="mb-1 text-zinc-500">{labels[hover]}</div>}
								{series.map((s, si) => {
									const v = s.values[hover]
									return (
										<div key={s.name} className="flex items-center gap-2">
											<span
												aria-hidden="true"
												className="h-2 w-2 rounded-full"
												style={{ background: s.color ?? PALETTE[si % PALETTE.length] }}
											/>
											<span className="flex-1">{s.name}</span>
											<b className="font-mono font-medium">{v == null ? 'No sample' : fmt(v)}</b>
										</div>
									)
								})}
							</div>
						</>
					)}
				</div>
			</div>
			<div className="ml-16 mt-1 flex justify-between gap-1 overflow-hidden whitespace-nowrap text-[11px] text-zinc-400">
				{xTicks.map((i, j) => (
					<span key={i} className={j % 2 ? 'hidden sm:inline' : ''}>
						{labels[i] ?? ''}
					</span>
				))}
			</div>
			{series.length > 1 && (
				<div className="ml-16 mt-2 flex flex-wrap gap-3 text-[12px]">
					{series.map((s, si) => (
						<span key={s.name} className="inline-flex items-center gap-1.5">
							<span
								aria-hidden="true"
								className="h-2 w-3 rounded-sm"
								style={{ background: s.color ?? PALETTE[si % PALETTE.length] }}
							/>
							{s.name}
						</span>
					))}
				</div>
			)}
		</div>
	)
}
