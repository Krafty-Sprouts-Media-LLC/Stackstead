// v6's line chart (redesign/v6 chart()): one series as a line over a soft fill,
// with three labels under it. A gap in the data (null) is drawn as zero only
// between known points; with no known point at all, nothing is drawn.
import { cn } from '@/lib/utils'

/** A single-series line chart; `name` is read by screen readers. */
export function LineChart({
	name,
	values,
	axis,
	height = 84,
	className,
}: {
	name: string
	values: (number | null)[]
	axis: [string, string, string]
	height?: number
	className?: string
}) {
	const known = values.filter((v): v is number => v != null)
	if (known.length === 0) return null
	const max = Math.max(...known, 1) * 1.18
	const n = values.length
	const x = (i: number) => (n > 1 ? (i / (n - 1)) * 100 : 0)
	const y = (v: number) => height - (v / max) * (height - 4) - 1
	const pts = values.map((v, i) => `${x(i).toFixed(2)},${y(v ?? 0).toFixed(2)}`)
	const line = `M${pts.join(' L')}`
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
				<path d={`${line} L100,${height} L0,${height} Z`} className="fill-brand-soft" />
				<path
					d={line}
					className={cn('fill-none stroke-brand')}
					strokeWidth={1.6}
					vectorEffect="non-scaling-stroke"
					strokeLinejoin="round"
				/>
			</svg>
			<div className="mt-1 flex justify-between text-tag text-ink-3">
				<span>{axis[0]}</span>
				<span>{axis[1]}</span>
				<span>{axis[2]}</span>
			</div>
		</div>
	)
}
