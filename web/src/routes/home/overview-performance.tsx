// The Overview's Performance panel (redesign/v10 performance.js performance8): every app's traffic
// over the chosen range, as four figures (requests, the time half the answers came within, the
// share that failed, and the share of time the checked addresses were up) and one chart of the
// figure chosen, with the same hours before it dashed. Every figure comes from the workspace
// overview or the uptime checks; with no traffic yet the figures say so and no line is drawn.
import type { CSSProperties, ReactNode } from 'react'
import type { Overview } from '@/api/overview'
import type { UptimeCheck } from '@/api/uptime'
import { meanOf } from '@/components/chart-card'
import { Glyph } from '@/components/glyph'
import { Jump, Panel } from '@/components/panel'
import { Seg } from '@/components/seg'
import { TrendChart, type TrendMark } from '@/components/trend-chart'
import { clock, day } from '@/lib/format'
import { cn } from '@/lib/utils'

/** The ranges a Performance panel answers. */
export type PerfRange = Overview['range']
/** The four figures, in the drawing's order; an app's panel adds its memory. */
export type Metric = 'requests' | 'time' | 'errors' | 'uptime' | 'memory'

/** The workspace overview's ranges. */
export const OVERVIEW_RANGES: [PerfRange, string][] = [
	['1h', '1h'],
	['24h', '24h'],
	['7d', '7d'],
	['30d', '30d'],
]

/** What the dashed line is, for each range: a day earlier (a week for 7d); 30 days have none. */
const BEFORE: Record<PerfRange, string> = {
	'1h': 'Same hour yesterday',
	'24h': 'Previous 24h',
	'7d': 'Previous 7d',
	'30d': 'Previous 30d',
}

/**
 * The traffic a Performance panel draws: the workspace overview's, or one app's web part's
 * (routes/apps/app-performance.tsx), point for point over the range.
 */
export interface PerfData {
	stepSeconds: number
	times: string[]
	traffic: { requests: (number | null)[]; r5xx: (number | null)[]; p50Ms: (number | null)[] }
	before?: { requests: (number | null)[]; r5xx: (number | null)[]; p50Ms: (number | null)[] }
	/** The newest complete minute, when the source has it. */
	lastMinute?: { requests: number }
}

/** A figure a page adds after the four (an app's memory), with its line. */
export interface ExtraFigure {
	id: Metric
	name: string
	value: string
	moved?: number
	note?: ReactNode
	now: (number | null)[]
	before?: (number | null)[]
	fmt: (v: number) => string
	legend: string
	/** The axis's top, when the line has a ceiling (a memory limit). */
	max?: number
}

/** A moment on the chart: a deploy or a stop, with its words. */
export interface PerfEvent {
	key: string
	at: number
	bad: boolean
	tip: string
}

/** Where the moments inside the chart's time fall across it; one from the step still running is at its end. */
export function marksIn(events: PerfEvent[], times: string[], until?: number): TrendMark[] {
	if (times.length < 2) return []
	const from = Date.parse(times[0])
	const to = Date.parse(times[times.length - 1])
	return events
		.filter((e) => e.at >= from && e.at <= (until ?? to))
		.map(({ at, ...e }) => ({ ...e, x: Math.min(100, ((at - from) / (to - from)) * 100) }))
}

/** A series without its newest step: that one is still being counted, so it reads low (#2157). */
const done = <T,>(v: T[]): T[] => (v.length > 2 ? v.slice(0, -1) : v)
const doneTraffic = (t: PerfData['traffic']): PerfData['traffic'] => ({
	requests: done(t.requests),
	r5xx: done(t.r5xx),
	p50Ms: done(t.p50Ms),
})

const compact = (n: number) =>
	Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 2 }).format(n)
/** A count, with its decimals while it is small: a quiet app has under one request a minute. */
const count = (n: number) => (n < 10 ? String(+n.toFixed(2)) : Math.round(n).toLocaleString('en-US'))
const share = (v: number) => `${+v.toFixed(2)}%`
const sum = (v: (number | null)[] | undefined) => (v ?? []).reduce<number>((t, x) => t + (x ?? 0), 0)

/** The failed share of a period, from its answers and its failures; undefined with no answer. */
function failedShare(failed: (number | null)[] | undefined, all: (number | null)[] | undefined) {
	const n = sum(all)
	return n > 0 ? (sum(failed) / n) * 100 : undefined
}

/** How far a figure moved from the period before, in percent; undefined when either is unknown. */
export function change(now: number | undefined, before: number | undefined): number | undefined {
	if (now == null || before == null || before === 0) return undefined
	return ((now - before) / before) * 100
}

/** The uptime checks' last 30 days: the mean of each day across every address, oldest first. */
export function upByDay(checks: UptimeCheck[]): { day: string; up: number }[] {
	const days = new Map<string, number[]>()
	for (const c of checks)
		for (const d of c.days.slice(-30))
			if (d.upShare != null) days.set(d.day, [...(days.get(d.day) ?? []), d.upShare * 100])
	return [...days.entries()]
		.sort(([a], [b]) => a.localeCompare(b))
		.map(([day, v]) => ({ day, up: v.reduce((t, x) => t + x, 0) / v.length }))
}

/** One figure: its name, its value, and how it moved (green when better, red when worse). */
function Figure({
	name,
	value,
	moved,
	goodWhenUp,
	note,
	on,
	onPick,
	beforeWords,
	top = false,
}: {
	name: string
	value: string
	moved?: number
	goodWhenUp?: boolean
	note?: ReactNode
	on: boolean
	onPick: () => void
	beforeWords: string
	/** Its words start at the top, for a row where one figure takes two lines. */
	top?: boolean
}) {
	const better = moved != null && (goodWhenUp ? moved > 0 : moved < 0)
	return (
		<button
			type="button"
			aria-pressed={on}
			onClick={onPick}
			data-match={on ? 'metric-on' : 'metric'}
			className={cn(
				'group relative pt-1.5 pb-3.5 text-left tabular-nums after:absolute after:-bottom-px after:left-0 after:h-0.5 after:w-0 after:rounded-8 after:bg-brand aria-pressed:after:right-3/20 aria-pressed:after:w-auto @max-perf-s:pb-2.5',
				top && 'flex items-start',
			)}
		>
			{/* A button centres what it holds: at the top, every figure starts on one line. */}
			<span className="block min-w-0">
				<span className="mb-0.75 block text-note text-ink-2 group-hover:font-medium group-hover:text-brand group-aria-pressed:font-medium group-aria-pressed:text-brand @max-perf-s:text-tag">
					{name}
				</span>
				<strong className="text-metric font-panel tracking-metric whitespace-nowrap">{value}</strong>
				{moved != null && Math.abs(moved) >= 0.05 && (
					<small
						title={`Compared with: ${beforeWords.toLowerCase()}`}
						className={cn(
							'ml-1.5 inline-flex items-center gap-0.5 text-tag font-medium @max-perf-s:mt-0.5 @max-perf-s:ml-0 @max-perf-s:flex',
							better ? 'text-ok-ink' : 'text-err-ink',
						)}
					>
						<Glyph name={moved > 0 ? 'rise' : 'fall'} className="size-3" aria-hidden />
						<span className="sr-only">{moved > 0 ? 'Up' : 'Down'}</span>
						{Math.abs(moved) >= 10 ? Math.round(Math.abs(moved)) : Math.abs(moved).toFixed(1)}%
					</small>
				)}
				{note}
			</span>
		</button>
	)
}

/** The Performance panel. */
export function PerformancePanel({
	range,
	onRange,
	metric,
	onMetric,
	compare,
	onCompare,
	overview,
	failed,
	checks,
	onAsk,
	ranges = OVERVIEW_RANGES,
	extra = [],
	about = 'my apps',
	all,
	noTraffic,
	events = [],
	onPick,
	slowest,
}: {
	range: PerfRange
	onRange: (r: PerfRange) => void
	metric: Metric
	onMetric: (m: Metric) => void
	compare: boolean
	onCompare: (on: boolean) => void
	overview: PerfData | undefined
	/** The overview could not be read. */
	failed: boolean
	checks: UptimeCheck[] | undefined
	/** Asks the assistant about the range; absent where the assistant is off. */
	onAsk?: (question: string) => void
	/** The ranges offered. */
	ranges?: [PerfRange, string][]
	/** Figures after the four, with their lines. */
	extra?: ExtraFigure[]
	/** What the assistant is asked about: "my apps", or one app's name. */
	about?: string
	/** All metrics: the page with every chart, when there is one. */
	all?: string
	/** In place of the traffic figures when nothing reaches the app from the internet. */
	noTraffic?: string
	/** Moments marked on the chart: deploys and stops. */
	events?: PerfEvent[]
	/** Pressing a point of the chart chooses its moment. */
	onPick?: (at: string) => void
	/** How long the slowest 5% of answers took, in ms, said beside Response time's line. */
	slowest?: number
}) {
	const ov = overview
	const hasTraffic = !!ov && ov.traffic.requests.some((v) => v != null)
	const none = failed ? 'Could not be read' : noTraffic ? noTraffic : ov ? 'No traffic yet' : 'Looking…'
	const perMinute = ov ? ov.stepSeconds / 60 : 1
	const per = (v: (number | null)[] | undefined) => v?.map((x) => (x == null ? null : x / perMinute))
	const failedLine = (t: Overview['traffic'] | undefined) =>
		(t?.requests ?? []).map((n, i) => {
			const f = t?.r5xx[i]
			return n == null || f == null || n === 0 ? null : (f / n) * 100
		})
	// Up: the checked days' mean across every address, as Home has said it since #862.
	const days = upByDay(checks ?? [])
	const up = days.length ? days.reduce((t, d) => t + d.up, 0) / days.length : undefined
	const worst = (checks ?? [])
		.flatMap((c) => c.days.slice(-30).map((d) => ({ c, d })))
		.filter((x) => x.d.upShare != null && x.d.upShare < 1)
		.sort((a, b) => b.d.day.localeCompare(a.d.day))[0]
	const upNote =
		up == null
			? 'No address is checked yet'
			: worst
				? `Down on ${worst.c.address}, ${day(new Date(worst.d.day).toISOString())}`
				: 'Not once down'

	// The lines, and what moved, read whole steps only; the figures count up to now.
	const line = ov && doneTraffic(ov.traffic)
	const lineBefore = ov?.before && doneTraffic(ov.before)
	const lineTimes = done(ov?.times ?? [])
	const until = ov?.times.length
		? Date.parse(ov.times[ov.times.length - 1]) + ov.stepSeconds * 1000
		: undefined

	const reqNow = hasTraffic ? sum(ov?.traffic.requests) : undefined
	const reqWhole = hasTraffic ? sum(line?.requests) : undefined
	const reqBefore = lineBefore ? sum(lineBefore.requests) : undefined
	const timeNow = hasTraffic ? meanOf(ov?.traffic.p50Ms) : undefined
	const timeBefore = meanOf(ov?.before?.p50Ms)
	const errNow = hasTraffic ? failedShare(ov?.traffic.r5xx, ov?.traffic.requests) : undefined
	const errBefore = failedShare(ov?.before?.r5xx, ov?.before?.requests)

	const figures: {
		id: Metric
		name: string
		value: string
		moved?: number
		goodWhenUp?: boolean
		note?: ReactNode
	}[] = [
		{
			id: 'requests',
			name: 'Requests',
			value: reqNow == null ? '—' : compact(reqNow),
			moved: change(reqWhole, reqBefore),
			goodWhenUp: true,
		},
		{
			id: 'time',
			name: 'Response time',
			value: timeNow == null ? '—' : `${Math.round(timeNow)} ms`,
			moved: change(timeNow, timeBefore),
		},
		{
			id: 'errors',
			name: 'Error rate',
			value: errNow == null ? '—' : share(errNow),
			moved: change(errNow, errBefore),
		},
		{
			id: 'uptime',
			name: 'Uptime',
			value: up == null ? '—' : up >= 99.995 ? '100%' : share(up),
			// Always 30 days, whatever range is chosen above: said beside it.
			note: up != null && (
				<small className="ml-1.5 text-tag text-ink-3 @max-perf-s:ml-0 @max-perf-s:block">30 days</small>
			),
		},
	]

	figures.push(
		...extra.map((x) => ({ id: x.id, name: x.name, value: x.value, moved: x.moved, note: x.note })),
	)
	// An app nothing reaches from the internet has no traffic to count: its other figures stay.
	const shownFigures = noTraffic
		? figures.filter((f) => !['requests', 'time', 'errors'].includes(f.id))
		: figures

	// The chosen figure's line, and the same hours before it.
	const series: Record<
		Metric,
		{ now: (number | null)[]; before?: (number | null)[]; fmt: (v: number) => string; max?: number }
	> = {
		requests: { now: per(line?.requests) ?? [], before: per(lineBefore?.requests), fmt: count },
		time: { now: line?.p50Ms ?? [], before: lineBefore?.p50Ms, fmt: (v) => `${Math.round(v)} ms` },
		errors: {
			now: failedLine(line),
			before: lineBefore ? failedLine(lineBefore) : undefined,
			fmt: share,
		},
		uptime: { now: days.map((d) => d.up), fmt: share },
		memory: { now: [], fmt: count },
	}
	for (const x of extra)
		series[x.id] = { now: done(x.now), before: x.before && done(x.before), fmt: x.fmt, max: x.max }
	const own = extra.find((x) => x.id === metric)
	const s = series[metric]
	const isUp = metric === 'uptime'
	const asks = metric === 'time' || metric === 'errors'
	const drawn = own ? own.now.some((v) => v != null) : isUp ? days.length > 1 : hasTraffic
	const times = isUp
		? days.map((d) => day(new Date(d.day).toISOString()))
		: lineTimes.map((t) => (range === '7d' || range === '30d' ? `${day(t)} ${clock(t)}` : clock(t)))
	const labels = Array.from({ length: 7 }, (_, i) =>
		i === 6 ? (isUp ? 'Today' : 'Now') : (times[Math.round(((times.length - 1) * i) / 6)] ?? ''),
	)
	const name = figures.find((f) => f.id === metric)?.name ?? ''
	const legend = own
		? own.legend
		: isUp
			? 'Uptime per day, last 30 days'
			: metric === 'requests'
				? 'Requests per minute'
				: name
	const hasBefore = !isUp && range !== '30d' && (own ? !!own.before : true)

	return (
		<Panel
			title="Performance"
			match="perf"
			// Beside a longer panel it stops growing: a chart stretched to a page's height reads wrong (#2157).
			className="flex flex-col @pair/page:max-h-140"
			action={<Seg label="Time range" value={range} options={ranges} onChange={onRange} small />}
		>
			<div
				data-match="metrics"
				style={{ '--n': shownFigures.length } as CSSProperties}
				className="mx-5.5 grid grid-cols-row-n border-b border-line @max-dash-m/page:mx-4 @max-row-xs:grid-cols-2 @max-row-xs:gap-y-1"
			>
				{shownFigures.map((f) => (
					<Figure
						top={extra.length > 0}
						key={f.id}
						name={f.name}
						value={f.value}
						moved={f.moved}
						goodWhenUp={f.goodWhenUp}
						note={f.note}
						on={metric === f.id}
						onPick={() => onMetric(f.id)}
						beforeWords={BEFORE[range]}
					/>
				))}
			</div>
			{drawn ? (
				<TrendChart
					name={`${legend}, ${isUp ? 'last 30 days' : range}`}
					values={s.now}
					before={compare && hasBefore ? s.before : undefined}
					min={isUp ? Math.min(98, Math.floor(Math.min(...days.map((d) => d.up)))) : 0}
					max={isUp ? 100 : s.max}
					fmt={s.fmt}
					// No request, so no answer time and nothing that failed: not a gap in the measuring.
					quiet={asks ? line?.requests.map((n) => n === 0) : undefined}
					beforeQuiet={asks ? lineBefore?.requests.map((n) => n === 0) : undefined}
					timeOf={(i) => times[i] ?? ''}
					times={labels}
					marks={isUp ? undefined : marksIn(events, lineTimes, until)}
					onPick={isUp || !onPick ? undefined : (i) => lineTimes[i] && onPick(lineTimes[i])}
				/>
			) : (
				<p
					data-match="perf-none"
					className="mx-5.5 my-7 grid min-h-35 flex-1 place-items-center rounded-12 bg-sunken text-note text-ink-3"
				>
					{own ? `No ${own.name.toLowerCase()} figures yet` : isUp ? 'No address is checked yet' : none}
				</p>
			)}
			<footer
				data-match="perf-foot"
				className="flex items-center gap-4.25 px-5.5 pt-2 pb-4.25 @max-perf-xs:flex-wrap text-fine text-ink-2 @max-dash-m/page:px-4 @max-perf-s:gap-2.5 @max-perf-s:text-mini"
			>
				<span className="inline-flex items-center">
					<i aria-hidden className="mr-1.75 inline-block w-4.25 border-t-2 border-brand" />
					{legend}
					{isUp && <span className="text-ink-3">&nbsp;· {upNote}</span>}
					{metric === 'time' && hasTraffic && slowest != null && (
						<span className="text-ink-3">&nbsp;· the slowest 5% took over {Math.round(slowest)} ms</span>
					)}
					{!isUp && !own && hasTraffic && ov?.lastMinute && (
						<span className="text-ink-3">
							&nbsp;· {ov.lastMinute.requests.toLocaleString('en-US')} in the last minute
						</span>
					)}
				</span>
				{hasBefore && (
					<button
						type="button"
						aria-pressed={compare}
						onClick={() => onCompare(!compare)}
						className="inline-flex items-center not-aria-pressed:text-ink-3 not-aria-pressed:line-through"
					>
						<i aria-hidden className="mr-1.75 inline-block w-4.25 border-t-2 border-dashed border-compare" />
						{BEFORE[range]}
					</button>
				)}
				{all && (
					<Jump href={all} className="ml-auto">
						All metrics
					</Jump>
				)}
				{onAsk && (
					<button
						type="button"
						onClick={() =>
							onAsk(
								`How ${about === 'my apps' ? 'are my apps' : `is ${about}`} performing over the last ${range}?`,
							)
						}
						className={cn(
							'inline-flex items-center gap-1.25 text-note font-jump text-brand hover:text-brand-2 hover:underline',
							!all && 'ml-auto',
						)}
					>
						<Glyph name="sparkle" size="sm" />
						<span className="@max-row-xs:sr-only">Ask AI</span>
					</button>
				)}
			</footer>
		</Panel>
	)
}
