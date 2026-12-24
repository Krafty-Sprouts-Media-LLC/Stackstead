// V10's trend chart (redesign/v10 performance.js performance8, panels.css .graph8): one series as a
// line over a soft brand fill, the earlier period as a grey dashed line when it is asked for, five
// figures up the left side, seven times along the bottom, and a cursor with the point's value and
// time. The pointer moves the cursor; so do the arrow keys, Home and End once the plot has focus.
// A gap (null) breaks the line: nothing is drawn where nothing was measured.
import { type KeyboardEvent, type PointerEvent, useId, useState } from 'react'
import { cn } from '@/lib/utils'

const W = 1000
const H = 180

/**
 * The unbroken runs of a series, as the points in each. A point not measured ends a run, except
 * where `quiet` says there was nothing to measure (no request, so no answer time): the line carries on.
 */
function runs(values: (number | null)[], quiet?: boolean[]): number[][] {
	const out: number[][] = []
	let open = false
	values.forEach((v, i) => {
		if (v == null) {
			if (!quiet?.[i]) open = false
			return
		}
		if (open) out[out.length - 1].push(i)
		else out.push([i])
		open = true
	})
	return out
}

const across = (i: number, n: number) => (n > 1 ? (i * W) / (n - 1) : 0).toFixed(2)

/** A series as an SVG path, broken where nothing was measured. A point alone is a dot (its caps are round). */
export function trendPath(values: (number | null)[], min: number, max: number, quiet?: boolean[]): string {
	const span = max - min || 1
	return runs(values, quiet)
		.map((run) => {
			const at = run.map((i) => {
				const y = H * (1 - (Math.min(Math.max(values[i] ?? 0, min), max) - min) / span)
				return `${across(i, values.length)} ${y.toFixed(2)}`
			})
			return `M${(at.length > 1 ? at : [at[0], at[0]]).join('L')}`
		})
		.join('')
}

/** The fill under a series: one closed shape per unbroken run, so a gap stays empty. */
export function trendArea(values: (number | null)[], min: number, max: number, quiet?: boolean[]): string {
	const n = values.length
	return runs(values, quiet)
		.filter((run) => run.length > 1)
		.map((run) => {
			const only = values.map((v, i) => (i >= run[0] && i <= run[run.length - 1] ? v : null))
			return `${trendPath(only, min, max, quiet)}L${across(run[run.length - 1], n)} ${H}L${across(run[0], n)} ${H}Z`
		})
		.join('')
}

/** A round top for the axis: the next step above the highest value (1, 2 or 5 times a power of ten). */
export function niceTop(highest: number): number {
	if (!(highest > 0)) return 1
	const p = 10 ** Math.floor(Math.log10(highest))
	for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= highest) return m * p
	return 10 * p
}

/** A moment marked across the plot (redesign/v10 .markTime81): green, or red when something failed. */
export interface TrendMark {
	key: string
	x: number
	bad: boolean
	tip: string
}

/** A line chart with its axis, its times and a cursor. */
export function TrendChart({
	name,
	values,
	before,
	min = 0,
	max,
	fmt,
	timeOf,
	times,
	marks = [],
	onPick,
	quiet,
	beforeQuiet,
}: {
	name: string
	values: (number | null)[]
	/** The earlier period, point for point; drawn dashed when given. */
	before?: (number | null)[]
	min?: number
	/** The top of the axis; by default a round step above the highest value. */
	max?: number
	/** A value in words: "2,040", "86 ms", "0.18%". */
	fmt: (v: number) => string
	/** A point's time in words, for the cursor. */
	timeOf: (i: number) => string
	/** The seven labels under the chart, the last "Now". */
	times: string[]
	/** Moments across the plot (a deploy, a stop), at a share of its width from 0 to 100. */
	marks?: TrendMark[]
	/** Pressing a point, or Enter on it, chooses its moment. */
	onPick?: (i: number) => void
	/** Where nothing could be measured because nothing happened: the line carries across. */
	quiet?: boolean[]
	beforeQuiet?: boolean[]
}) {
	const id = useId()
	const [at, setAt] = useState<number | null>(null)
	const n = values.length
	const known = [...values, ...(before ?? [])].filter((v): v is number => v != null)
	const top = max ?? niceTop(Math.max(0, ...known))
	const line = trendPath(values, min, top, quiet)
	const ticks = [4, 3, 2, 1, 0].map((i) => min + ((top - min) * i) / 4)
	const pick = (e: PointerEvent<HTMLDivElement>) => {
		const r = e.currentTarget.getBoundingClientRect()
		setAt(Math.min(n - 1, Math.max(0, Math.round(((e.clientX - r.left) / Math.max(1, r.width)) * (n - 1)))))
	}
	const key = (e: KeyboardEvent<HTMLDivElement>) => {
		if (e.key === 'Enter' && at != null) return onPick?.(at)
		const now = at ?? n - 1
		const next =
			e.key === 'ArrowLeft' || e.key === 'ArrowDown'
				? now - 1
				: e.key === 'ArrowRight' || e.key === 'ArrowUp'
					? now + 1
					: e.key === 'Home'
						? 0
						: e.key === 'End'
							? n - 1
							: null
		if (next == null) return
		e.preventDefault()
		setAt(Math.min(n - 1, Math.max(0, next)))
	}
	const v = at == null ? null : values[at]
	const was = at == null || !before ? null : before[at]
	const x = at == null || n < 2 ? 0 : (at / (n - 1)) * 100
	return (
		<div
			data-match="graph"
			className="mx-5.5 mt-7 mb-8.5 flex min-h-graph flex-1 gap-2.75 text-mini text-ink-3 tabular-nums @max-dash-m/page:mx-4"
		>
			<div data-match="axis" aria-hidden className="-my-2 flex flex-col justify-between text-right">
				{ticks.map((t) => (
					<span key={t}>{fmt(t)}</span>
				))}
			</div>
			<div
				role="slider"
				tabIndex={0}
				aria-label={name}
				aria-valuemin={0}
				aria-valuemax={Math.max(0, n - 1)}
				aria-valuenow={at ?? n - 1}
				aria-valuetext={
					v == null && at != null
						? `${timeOf(at)}: not measured`
						: at == null
							? undefined
							: `${timeOf(at)}: ${fmt(v as number)}`
				}
				onPointerMove={pick}
				onPointerLeave={() => setAt(null)}
				onKeyDown={key}
				onClick={onPick && (() => at != null && onPick(at))}
				onBlur={() => setAt(null)}
				className="relative flex-1 cursor-crosshair touch-pan-y rounded-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand"
			>
				<svg
					viewBox={`0 0 ${W} ${H}`}
					preserveAspectRatio="none"
					aria-hidden
					className="absolute size-full overflow-visible"
				>
					<defs>
						<linearGradient id={`${id}-under`} x2="0" y2="1">
							<stop stopColor="var(--brand)" stopOpacity="0.27" />
							<stop offset="1" stopColor="var(--brand)" stopOpacity="0.015" />
						</linearGradient>
					</defs>
					{[0, 45, 90, 135, 180].map((y) => (
						<path
							key={y}
							d={`M0 ${y}H${W}`}
							className="stroke-line-strong"
							strokeDasharray="3 4"
							vectorEffect="non-scaling-stroke"
						/>
					))}
					{line && (
						<path data-match="under" d={trendArea(values, min, top, quiet)} fill={`url(#${id}-under)`} />
					)}
					{before && (
						<path
							data-match="compare"
							d={trendPath(before, min, top, beforeQuiet)}
							fill="none"
							className="stroke-compare"
							strokeWidth="1.6"
							strokeDasharray="4 4"
							vectorEffect="non-scaling-stroke"
						/>
					)}
					<path
						d={line}
						fill="none"
						className="stroke-brand"
						strokeWidth="2.35"
						strokeLinejoin="round"
						strokeLinecap="round"
						vectorEffect="non-scaling-stroke"
					/>
				</svg>
				<div aria-hidden className="absolute inset-x-0 top-full mt-2.25 flex justify-between">
					{times.map((t, i) => (
						// biome-ignore lint/suspicious/noArrayIndexKey: the labels keep their places.
						<span key={i} className={cn(i % 2 === 1 && '@max-perf-s:hidden')}>
							{t}
						</span>
					))}
				</div>
				{marks.map((m) => (
					<i
						key={m.key}
						data-match="mark"
						data-tip={m.tip}
						className={cn('mark-time absolute inset-y-0', m.bad ? 'text-err' : 'text-ok')}
						style={{ left: `${m.x.toFixed(2)}%` }}
					/>
				))}
				{at != null && (
					<div
						aria-hidden
						className="pointer-events-none absolute inset-y-0 z-2 w-px bg-brand"
						style={{ left: `${x}%` }}
					>
						{v != null && (
							<i
								className="absolute size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-pill border-2 border-surface bg-brand"
								style={{ top: `${(1 - (Math.min(Math.max(v, min), top) - min) / (top - min || 1)) * 100}%` }}
							/>
						)}
						<output
							className={cn(
								'absolute top-1.25 rounded-9 bg-rail px-3 py-2.5 leading-relaxed whitespace-nowrap text-rail-text shadow-pop',
								x > 60 ? 'right-3' : 'left-3',
							)}
						>
							<b className="block text-sline text-rail-bright">{v == null ? 'Not measured' : fmt(v)}</b>
							{timeOf(at)}
							{was != null && <span className="block">Before: {fmt(was)}</span>}
						</output>
					</div>
				)}
			</div>
		</div>
	)
}
