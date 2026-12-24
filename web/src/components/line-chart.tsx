// v6's line chart (the v6 drawing chart()): one series as a line over a soft fill,
// with three labels under it. A gap in the data (null) is drawn as zero only
// between known points; with no known point at all, nothing is drawn. The
// quiet tone is v6's grey line on the fill colour, for small charts in rows;
// a limit draws v6's dashed line (a part's memory limit).
import { cn } from '@/lib/utils'

/** A single-series line chart; `name` is read by screen readers. */
export function LineChart({
	name,
	values,
	axis,
	height = 84,
	tone = 'brand',
	max: top,
	limit,
	peak,
	className,
}: {
	name: string
	values: (number | null)[]
	/** Three labels under the chart; none for a small chart in a row. */
	axis?: [string, string, string]
	height?: number
	/** brand: the blue line; quiet: v6's grey line on the fill colour; bad: red; ok: green (uptime). */
	tone?: 'brand' | 'quiet' | 'bad' | 'ok'
	/** The top of the chart, when it must not follow the values (a memory limit). */
	max?: number
	/** A dashed line at this value. */
	limit?: number
	/** The highest reading of each point, drawn as a thin line above the average. */
	peak?: (number | null)[]
	className?: string
}) {
	const known = [...values, ...(peak ?? [])].filter((v): v is number => v != null)
	if (values.every((v) => v == null)) return null
	const max = top ?? Math.max(...known, 1) * 1.18
	const n = values.length
	const x = (i: number) => (n > 1 ? (i / (n - 1)) * 100 : 0)
	const y = (v: number) => height - (Math.min(v, max) / max) * (height - 4) - 1
	const pts = values.map((v, i) => `${x(i).toFixed(2)},${y(v ?? 0).toFixed(2)}`)
	const line = `M${pts.join(' L')}`
	const peakLine = peak
		? `M${peak.map((v, i) => `${x(i).toFixed(2)},${y(v ?? 0).toFixed(2)}`).join(' L')}`
		: undefined
	return (
		<div className={className}>
			<svg
				role="img"
				aria-label={name}
				viewBox={`0 0 100 ${height}`}
				preserveAspectRatio="none"
				className="block w-full"
				style={{ height }}
			>
				<path
					d={`${line} L100,${height} L0,${height} Z`}
					className={
						tone === 'brand'
							? 'fill-brand-soft'
							: tone === 'bad'
								? 'fill-err-soft'
								: tone === 'ok'
									? 'fill-ok-soft'
									: 'fill-fill'
					}
				/>
				{limit != null && (
					<path
						d={`M0,${y(limit).toFixed(2)} L100,${y(limit).toFixed(2)}`}
						className="fill-none stroke-ink-3"
						strokeWidth={1.5}
						strokeDasharray="4 4"
						vectorEffect="non-scaling-stroke"
					/>
				)}
				{peakLine && (
					<path
						d={peakLine}
						className="fill-none stroke-ink-3"
						strokeWidth={1}
						vectorEffect="non-scaling-stroke"
						strokeLinejoin="round"
					/>
				)}
				<path
					d={line}
					className={cn(
						'fill-none',
						tone === 'brand'
							? 'stroke-brand'
							: tone === 'bad'
								? 'stroke-err'
								: tone === 'ok'
									? 'stroke-ok'
									: 'stroke-ink-2',
					)}
					strokeWidth={1.6}
					vectorEffect="non-scaling-stroke"
					strokeLinejoin="round"
				/>
			</svg>
			{axis && (
				<div className="mt-1 flex justify-between text-tag text-ink-3">
					<span>{axis[0]}</span>
					<span>{axis[1]}</span>
					<span>{axis[2]}</span>
				</div>
			)}
		</div>
	)
}
