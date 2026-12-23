// A part's small graph (redesign/v10 orbit.js orbitPlot82): its CPU or memory over the last ten
// minutes, one point per reading (every 15 seconds), so it moves as they come. The fill fades out
// under the line. Broken wherever nothing was measured; with fewer than two readings it says so.
import { useId } from 'react'
import { trendArea, trendPath } from '@/components/trend-chart'
import { cn } from '@/lib/utils'

export function MiniLine({
	values,
	label,
	className,
}: {
	values?: (number | null)[]
	label: string
	/** Its height, and what surrounds it. */
	className?: string
}) {
	const id = useId()
	const known = (values ?? []).filter((v): v is number => v != null)
	if (!values || known.length < 2)
		return <span className={cn('flex items-center text-mini text-ink-3', className)}>No figures yet</span>
	const low = Math.min(...known)
	const high = Math.max(...known)
	// The drawing keeps room above and below the line: 5 and 7 of its 40.
	const span = Math.max(high - low, 0.01)
	const bottom = low - span * 0.25
	const top = low + span * 1.18
	return (
		<svg
			viewBox="0 0 1000 180"
			preserveAspectRatio="none"
			role="img"
			aria-label={label}
			className={cn('block w-full overflow-visible text-hue', className)}
		>
			<defs>
				<linearGradient id={id} x1="0" x2="0" y1="0" y2="1">
					<stop stopColor="currentColor" stopOpacity={0.22} />
					<stop offset="100%" stopColor="currentColor" stopOpacity={0} />
				</linearGradient>
			</defs>
			<path d={trendArea(values, bottom, top)} fill={`url(#${id})`} />
			<path
				d={trendPath(values, bottom, top)}
				className="fill-none stroke-current"
				strokeWidth={1.6}
				vectorEffect="non-scaling-stroke"
				strokeLinejoin="round"
				strokeLinecap="round"
			/>
		</svg>
	)
}
