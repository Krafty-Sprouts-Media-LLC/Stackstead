// The pieces a Metrics chart is made of, V7 (the v7 drawing .m7-card): one chart card with its
// words, the dashed second line and the deploys marked on it, and the readings the cards share
// (units, time axis, deploy marks). The app's charts and each part's own charts both use them,
// so the two halves of the Metrics page look the same.
import type { ServiceMetrics } from '@/api/observe'
import type { MetricsRange } from '@/api/types'
import { Chart7, pathOf } from '@/components/chart7'
import { Glyph } from '@/components/glyph'
import { buttonVariants } from '@/components/ui/button'
import { day } from '@/lib/format'
import { cn } from '@/lib/utils'
import { versionLabel } from '@/lib/version'
import type { Entry } from '@/routes/apps/deploy-entries'

export const MB = 1024 ** 2
export const mbWords = (b: number) =>
	b >= 1000 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`
export const last = (v: (number | null)[] | undefined) =>
	[...(v ?? [])].reverse().find((x): x is number => x != null)
export const num = (v: number) => Math.round(v).toLocaleString('en-US')
export const clock = (iso: string | number) =>
	new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })

export const SPAN_MS: Record<string, number> = {
	'1h': 3_600_000,
	'24h': 86_400_000,
	'7d': 7 * 86_400_000,
	'30d': 30 * 86_400_000,
}

export function axisOf(range: MetricsRange): [string, string, string] {
	if (range === '1h') return ['1 hour ago', '30 min', 'now']
	if (range === '24h') return ['24 h ago', '12 h', 'now']
	if (range === '30d') return ['30 days ago', '15 days', 'now']
	return ['7 days ago', '3 days', 'now']
}

/** A point's time in words, for a chart's reading. */
export const atOf = (m: ServiceMetrics | undefined) => (i: number) => {
	const t = m?.times[i]
	if (!t) return ''
	if (m.range === '30d') return `${day(t)}, ${clock(t)}`
	return m.range === '7d'
		? new Date(t).toLocaleString('en-US', { weekday: 'short', hour: 'numeric', minute: '2-digit' })
		: clock(t)
}

/** A deploy's marks across the charts: where it falls in the range, its words, whether it failed. */
export function marksOf(deploys: Entry[], from: number, to: number) {
	return deploys
		.map((d) => ({ d, at: Date.parse(d.startedAt ?? d.createdAt) }))
		.filter(({ at }) => at >= from && at <= to)
		.map(({ d, at }) => {
			const bad = d.state === 'failed'
			const v = versionLabel(d.tag, d.commit)
			return {
				key: d.id,
				x: ((at - from) / Math.max(1, to - from)) * 100,
				bad,
				tip: `${bad ? 'Failed deploy' : 'Deploy'} ${v}, ${clock(at)}`,
			}
		})
}

export type Mark = ReturnType<typeof marksOf>[number]

/** One chart card (the v7 drawing .m7-card): its words, the chart, the dashed second line, the deploys. */
export function Card({
	k,
	v,
	unit,
	n,
	bad,
	values,
	prev,
	floor,
	limit,
	tone,
	fmt,
	at,
	axis,
	marks,
	legend,
	match,
}: {
	k: string
	v: string
	unit?: string
	n?: string
	bad?: boolean
	values: (number | null)[]
	prev?: (number | null)[]
	floor?: number
	/** A part's memory limit, drawn as the red dashed line (and kept inside the chart). */
	limit?: number
	tone: 'brand' | 'quiet' | 'faint' | 'bad'
	fmt: (v: number) => string
	at: (i: number) => string
	axis: [string, string, string]
	marks: Mark[]
	legend?: [string, string]
	match: string
}) {
	const H = 132
	const all = [...values, ...(prev ?? [])].filter((x): x is number => x != null)
	const max = Math.max(0, ...all, floor ?? 0, limit ?? 0) * 1.18 || 1
	return (
		<article
			data-match={match}
			className={cn(
				'flex min-w-0 flex-col rounded-card border border-line bg-surface px-5 pt-4.5 pb-4 shadow-panel',
				bad && 'border-err',
			)}
		>
			<header data-match="m7-card-h" className="min-h-23">
				<p data-match="m7-k" className="text-note font-medium text-ink-3">
					{k}
				</p>
				<p
					data-match="m7-v"
					className={cn('mt-1 text-figure font-semibold tracking-figure tabular-nums', bad && 'text-err-ink')}
				>
					{v}
					{unit && <small className="ml-1.5 text-more font-medium tracking-normal text-ink-3">{unit}</small>}
				</p>
				{n && (
					<p data-match="m7-n" className={cn('mt-1.25 text-note', bad ? 'text-err-ink' : 'text-ink-3')}>
						{n}
					</p>
				)}
			</header>
			<div data-match="m7-plot" className="relative mt-auto pt-3">
				<Chart7
					name={k}
					values={values}
					h={H}
					max={max}
					limit={limit}
					tone={tone}
					axis={axis}
					fmt={fmt}
					at={at}
				/>
				{prev && (
					<svg
						aria-hidden="true"
						viewBox={`0 0 100 ${H}`}
						preserveAspectRatio="none"
						className="pointer-events-none absolute top-3 left-0 w-full"
						style={{ height: H }}
					>
						<path
							d={pathOf(prev, max, H)}
							fill="none"
							className="stroke-ink-3"
							strokeWidth={1.4}
							strokeDasharray="4 4"
							vectorEffect="non-scaling-stroke"
						/>
					</svg>
				)}
				<div
					data-match="m7-marks"
					className="pointer-events-none absolute inset-x-0 top-3"
					style={{ height: H }}
				>
					{marks.map((m) => (
						<i
							key={m.key}
							data-tip={m.tip}
							className={cn(
								'mark-deploy pointer-events-auto absolute inset-y-0 w-0',
								m.bad && 'mark-deploy-bad',
							)}
							style={{ left: `${m.x.toFixed(2)}%` }}
						/>
					))}
				</div>
			</div>
			{legend && (
				<p data-match="m7-legend" className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1 text-fine text-ink-3">
					<span className="inline-flex items-center gap-1.5">
						<i className="inline-block w-3.5 border-t-2 border-brand" />
						{legend[0]}
					</span>
					<span className="inline-flex items-center gap-1.5">
						<i className="inline-block w-3.5 border-t-2 border-dashed border-ink-3" />
						{legend[1]}
					</span>
					{marks.length > 0 && (
						<span className="inline-flex items-center gap-1.5">
							<i className="inline-block size-2 rounded-half bg-brand" />A deploy
						</span>
					)}
				</p>
			)}
		</article>
	)
}

/** What a chart did that is worth an alert, in one line, with the way to suggest one. */
export function SpikeStrip({
	what,
	rest,
	onSuggest,
}: {
	/** "Requests more than doubled at 14:03" */
	what: string
	/** ", to 1,200 a minute, then went back." */
	rest: string
	/** Absent for someone who may not add an alert. */
	onSuggest?: () => void
}) {
	return (
		<div
			data-match="m7-spike"
			className="flex flex-wrap items-center gap-3 rounded-12 bg-brand-soft px-4 py-3 text-ui"
		>
			<Glyph name="sparkle" size="sm" className="text-brand" />
			<span className="flex-1 basis-80">
				<b className="font-semibold">{what}</b>
				{rest}
			</span>
			{onSuggest && (
				<button
					type="button"
					data-match="m7-spike-btn"
					className={buttonVariants({ variant: 'outline', size: 'sm' })}
					onClick={onSuggest}
				>
					Suggest an alert
				</button>
			)}
		</div>
	)
}
