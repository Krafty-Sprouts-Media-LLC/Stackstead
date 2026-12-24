// V7's line chart (the v7 drawing app.js chart(), .chart in app.css): one series as a
// 1.6px line over a soft fill, a part's limit as a red dashed line, three labels
// under it, and, while the pointer is on it, a hairline with the point's value
// and time ("Point at a line for its value"). A gap (null) breaks the
// line and its fill: nothing is drawn where nothing was measured. With no point yet it keeps its frame and axis, an empty plot.
import { type PointerEvent, useState } from 'react'
import { cn } from '@/lib/utils'

/** Where a value sits in a chart `h` high whose top is `max` (the drawing's Y). */
export const yOf = (v: number, max: number, h: number) => h - (Math.min(v, max) / max) * (h - 4) - 1

/** A chart's points as an SVG path in a 100-wide box, broken where a value is missing. */
export function pathOf(values: (number | null)[], max: number, h: number) {
	const n = values.length
	let open = false
	return values
		.map((v, i) => {
			if (v == null) {
				open = false
				return ''
			}
			const to = `${open ? ' L' : 'M'}${(n > 1 ? (i / (n - 1)) * 100 : 0).toFixed(2)},${yOf(v, max, h).toFixed(2)}`
			open = true
			return to
		})
		.join('')
}

/** The fill under it: one closed shape for each unbroken run. */
export function fillOf(values: (number | null)[], max: number, h: number) {
	return pathOf(values, max, h)
		.split('M')
		.filter(Boolean)
		.map((run) => {
			const xs = run.split(' L').map((p) => p.split(',')[0])
			return `M${run} L${xs[xs.length - 1]},${h} L${xs[0]},${h} Z`
		})
		.join('')
}

export function Chart7({
	name,
	values,
	h = 64,
	max: top,
	limit,
	tone = 'brand',
	axis,
	fmt,
	at,
	className,
}: {
	name: string
	values: (number | null)[]
	h?: number
	max?: number
	/** A red dashed line at this value (a part's memory limit). */
	limit?: number
	/** brand: blue on its soft fill; quiet: grey on the fill colour; faint: the lighter grey on it; bad: red on its soft fill. */
	tone?: 'brand' | 'quiet' | 'faint' | 'bad'
	axis?: [string, string, string]
	/** A point's value in words, for the reading. */
	fmt?: (v: number) => string
	/** A point's time in words, for the reading. */
	at?: (i: number, n: number) => string
	className?: string
}) {
	const [hover, setHover] = useState<number | null>(null)
	const n = values.length
	const empty = n === 0 || values.every((v) => v == null)
	const known = values.filter((v): v is number => v != null)
	const max = top ?? (Math.max(0, ...known, limit ?? 0) * 1.18 || 1)
	const line = empty ? '' : pathOf(values, max || 1, h)
	const move = (e: PointerEvent<HTMLDivElement>) => {
		const r = e.currentTarget.getBoundingClientRect()
		const i = Math.round(((e.clientX - r.left) / Math.max(1, r.width)) * (n - 1))
		setHover(Math.min(n - 1, Math.max(0, i)))
	}
	const x = hover == null ? 0 : n > 1 ? (hover / (n - 1)) * 100 : 0
	const v = hover == null ? null : values[hover]
	return (
		<div
			data-match="chart"
			className={cn('relative w-full', className)}
			onPointerMove={empty ? undefined : move}
			onPointerLeave={() => setHover(null)}
		>
			<svg
				role="img"
				aria-label={name}
				viewBox={`0 0 100 ${h}`}
				preserveAspectRatio="none"
				className="block w-full overflow-visible"
				style={{ height: h }}
			>
				{!empty && (
					<path
						d={fillOf(values, max || 1, h)}
						className={tone === 'brand' ? 'fill-brand-soft' : tone === 'bad' ? 'fill-err-soft' : 'fill-fill'}
					/>
				)}
				{limit != null && (
					<line
						x1="0"
						x2="100"
						y1={yOf(limit, max || 1, h)}
						y2={yOf(limit, max || 1, h)}
						className="stroke-err"
						strokeDasharray="3 3"
						strokeWidth={1}
						vectorEffect="non-scaling-stroke"
						opacity={0.7}
					/>
				)}
				{!empty && (
					<path
						d={line}
						fill="none"
						className={
							tone === 'brand'
								? 'stroke-brand'
								: tone === 'bad'
									? 'stroke-err'
									: tone === 'faint'
										? 'stroke-ink-3'
										: 'stroke-ink-2'
						}
						strokeWidth={1.6}
						vectorEffect="non-scaling-stroke"
						strokeLinejoin="round"
					/>
				)}
			</svg>
			{hover != null && v != null && !empty && (
				<>
					<span
						className="pointer-events-none absolute top-0 bottom-4.5 w-px bg-ink-3 opacity-35"
						style={{ left: `${x}%` }}
					/>
					<span
						className="pointer-events-none absolute -top-1.5 -translate-x-1/2 rounded-6 bg-ink px-1.75 py-0.75 text-tag font-medium whitespace-nowrap text-surface"
						style={{ left: `${Math.min(88, Math.max(12, x))}%` }}
					>
						{(fmt ?? ((y: number) => y.toFixed(1)))(v)}
						{at ? `, ${at(hover, n)}` : ''}
					</span>
				</>
			)}
			{axis && (
				<div data-match="axis" className="mt-1.5 flex justify-between text-tag text-ink-3">
					<span>{axis[0]}</span>
					<span>{axis[1]}</span>
					<span>{axis[2]}</span>
				</div>
			)}
		</div>
	)
}
