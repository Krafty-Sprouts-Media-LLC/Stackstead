// V7's chart card (the v7 drawing app.css .v7c-card, apps.js tabOverview "version c"):
// what it measures, a big number for now, one line comparing the period with
// the same hours yesterday (in words: a percentage of a noisy line says little),
// and a real chart of the period under it. The range (Live, 24 hours, 7 days)
// sits once above a row of cards: CHART_RANGES.
import type { ReactNode } from 'react'
import type { MetricsRange } from '@/api/types'
import { Glyph } from '@/components/glyph'
import { cn } from '@/lib/utils'

/** V7's three ranges; Live is the last hour. */
export const CHART_RANGES: [MetricsRange, string][] = [
	['1h', 'Live'],
	['24h', '24 hours'],
	['7d', '7 days'],
]

/** The line under the big number: what changed, which way, and whether that is bad. */
export interface Comparison {
	text: string
	dir?: 'up' | 'down'
	bad?: boolean
}

/** The mean of a series, skipping gaps; undefined when nothing is known. */
export function meanOf(values: (number | null)[] | undefined): number | undefined {
	const known = (values ?? []).filter((v): v is number => v != null)
	return known.length ? known.reduce((a, b) => a + b, 0) / known.length : undefined
}

const pct = (v: number) => `${v < 10 ? v.toFixed(1) : Math.round(v)}%`

/**
 * The period against the same hours before it, in words. kind count: "Up 8% on
 * yesterday"; ms: "4 ms quicker than yesterday" (slower is bad); pct, a share that
 * failed: "Up from 0.1% yesterday" (more is bad). Within a few percent it is the same.
 */
export function compareWithBefore({
	now,
	before,
	kind,
	when = 'yesterday',
	upIsBad = false,
}: {
	now: number | undefined
	before: number | undefined
	kind: 'count' | 'ms' | 'pct'
	/** "yesterday", or "last week" on a week's chart. */
	when?: string
	/** For a count: more is worse (memory). */
	upIsBad?: boolean
}): Comparison {
	if (now == null || before == null) return { text: `Nothing from ${when} to compare` }
	const same = { text: `Same as ${when}` }
	if (kind === 'pct') {
		if (Math.abs(now - before) < 0.05) return same
		const dir = now > before ? 'up' : 'down'
		return { text: `${dir === 'up' ? 'Up' : 'Down'} from ${pct(before)} ${when}`, dir, bad: dir === 'up' }
	}
	if (before === 0) return now === 0 ? same : { text: `Nothing ${when} to compare` }
	const change = ((now - before) / before) * 100
	if (Math.abs(change) < 3) return same
	const dir = change > 0 ? 'up' : 'down'
	if (kind === 'ms') {
		const ms = Math.round(Math.abs(now - before))
		return {
			text: `${ms} ms ${dir === 'up' ? 'slower' : 'quicker'} than ${when}`,
			dir,
			bad: dir === 'up',
		}
	}
	return {
		text: `${dir === 'up' ? 'Up' : 'Down'} ${Math.round(Math.abs(change))}% on ${when}`,
		dir,
		bad: upIsBad && dir === 'up',
	}
}

/** One measure as a card. */
export function ChartCard({
	label,
	value,
	unit,
	compare,
	note,
	bad,
	chart,
	className,
}: {
	label: string
	/** The number now; "—" when nothing is known. */
	value: ReactNode
	unit?: string
	compare?: Comparison
	/** A line on why, under the comparison (a bad card's cause). */
	note?: ReactNode
	bad?: boolean
	/** The period's chart. */
	chart?: ReactNode
	className?: string
}) {
	const trend = compare?.dir === 'up' ? 'trendUp' : compare?.dir === 'down' ? 'trendDown' : null
	return (
		<figure
			aria-label={label}
			data-bad={bad ? 'true' : undefined}
			data-match="v7c-card"
			className={cn(
				'm-0 flex min-w-0 flex-col rounded-card bg-surface px-4.5 pt-4 pb-3.5 shadow-line transition-card hover:shadow-edge',
				bad && 'shadow-bad-edge hover:shadow-bad-edge',
				className,
			)}
		>
			<p data-match="v7c-k" className="text-note font-medium text-ink-3">
				{label}
			</p>
			<p
				data-match="v7c-v"
				className={cn(
					'mt-1 text-figure font-semibold tracking-figure tabular-nums',
					bad ? 'text-err-ink' : 'text-ink',
				)}
			>
				{value}
				{unit && <small className="ml-1.25 text-more font-medium tracking-normal text-ink-3">{unit}</small>}
			</p>
			{compare && (
				<p
					data-match="v7c-d"
					className={cn(
						'mt-1 mb-3.5 inline-flex items-center gap-1 text-note',
						compare.bad ? 'text-err-ink' : 'text-ink-3',
					)}
				>
					{trend && <Glyph name={trend} className="size-3.5" aria-hidden="true" />}
					{compare.text}
				</p>
			)}
			{note && <p className={cn('-mt-2 mb-3 text-note', bad ? 'text-err-ink' : 'text-ink-3')}>{note}</p>}
			{/* The chart's room is kept even before there are numbers, so a row of cards lines up. */}
			<div className="mt-auto min-h-16">
				{chart || <p className="pt-5 text-center text-note text-ink-3">No numbers yet</p>}
			</div>
		</figure>
	)
}

/**
 * The row the cards sit in (the v7 drawing .v7c-charts): four across, two when its own
 * width is under 881px, one under 561px. It measures the row's own container, not the screen.
 */
export function ChartRow({ children }: { children: ReactNode }) {
	return (
		<div className="@container">
			<div className="grid grid-cols-1 gap-3.5 @cards-2:grid-cols-2 @cards-4:grid-cols-4">{children}</div>
		</div>
	)
}
