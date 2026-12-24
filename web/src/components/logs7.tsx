// The Logs pieces an app's Logs and Stackstead's own logs share (#880: the control server's and each
// helper's): the time choices, the chart of lines over time, copying and downloading, and the foot with
// its toggles. The line itself is log-line.tsx.
import { LOCAL_TIMES_NOTE, localStamp } from '@/lib/format'
import { cn } from '@/lib/utils'

/** The time choices, as the drawing has them. Live is one of them. */
export const TIMES: [value: Time, label: string][] = [
	['live', 'Live'],
	['1h', 'The last hour'],
	['24h', 'The last 24 hours'],
	['7d', 'The last 7 days'],
	['range', 'Pick a range…'],
]
/** One of the time choices. */
export type Time = 'live' | '1h' | '24h' | '7d' | 'range'

/** How far back each fixed choice reads. */
export const SPAN_MS: Record<Exclude<Time, 'live' | 'range'>, number> = {
	'1h': 3_600_000,
	'24h': 86_400_000,
	'7d': 7 * 86_400_000,
}
/** How far back Live looks each time it refreshes. */
export const LIVE_MS = 15 * 60_000
/** How often Live reads again. */
export const LIVE_EVERY_MS = 4_000
/** The foot's choice of how many lines to show. */
export const LINE_CHOICES = [100, 500, 1000, 5000]

/** A line's time on the clock: 14:03:07. */
export const clock = (iso: string) => new Date(iso).toLocaleTimeString('en-GB', { hour12: false })
/** A time on the chart's axis: 14:03. */
export const hhmm = (iso: string) =>
	new Date(iso).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
/** The day of a line, in words: "Nov 29". Said only when the lines span more than one day. */
export const dayOf = (iso: string) =>
	new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })

/** The screen's time zone, as the drawing says it: "UTC−5", "UTC+5.5". */
export function tzOffset(d = new Date()) {
	const m = -d.getTimezoneOffset()
	const h = m / 60
	return `UTC${m >= 0 ? '+' : '−'}${Number.isInteger(h) ? Math.abs(h) : Math.abs(h).toFixed(1)}`
}

/** A file name's date: 2026-11-29. */
export const today = () => new Date().toISOString().slice(0, 10)

/** Sorts lines oldest first; the stream reads top to bottom. */
export function byTime(a: { at: string }, b: { at: string }) {
	return Date.parse(a.at) - Date.parse(b.at)
}

/** Lines to CSV: a header, then one row per line, quoted where needed. */
export function toCsv(rows: { at: string; part: string; level?: string; text: string }[]) {
	// A cell a spreadsheet would run as a formula is kept as text (#1259).
	const cell = (s: string) => `"${(/^[=+\-@\t\r]/.test(s) ? `'${s}` : s).replaceAll('"', '""')}"`
	return [
		'time,part,level,message',
		...rows.map((r) => [cell(r.at), cell(r.part), cell(r.level ?? ''), cell(r.text)].join(',')),
	].join('\n')
}

/** Lines as copied or downloaded: the viewer's own time with its offset, and a first line that says so (#1792). */
export function logsAsText<R extends { at: string; level?: string | null; text: string }>(
	rows: R[],
	who: (r: R) => string,
): string {
	const lines = rows.map((r) => `${localStamp(r.at)} ${who(r)} ${r.level ?? ''} ${r.text}`)
	return `${LOCAL_TIMES_NOTE()}\n${lines.join('\n')}`
}

/** Saves text as a file the browser downloads. */
export function download(name: string, text: string, type: string) {
	const url = URL.createObjectURL(new Blob([text], { type }))
	const a = document.createElement('a')
	a.href = url
	a.download = name
	document.body.appendChild(a)
	a.click()
	a.remove()
	URL.revokeObjectURL(url)
}

/** A slice of the chart: its lines and the errors among them. */
export interface ChartBucket {
	at: string
	matches: number
	errors: number
}

/** The chart of lines over the range, and its axis; a bar picks its slice of time. */
export function LogChart({
	buckets,
	to,
	onPick,
}: {
	buckets: ChartBucket[]
	/** Where the range ends when the chart has one bar. */
	to?: string
	onPick: (from: string, to: string) => void
}) {
	const top = Math.max(1, ...buckets.map((b) => b.matches))
	const chartFrom = buckets[0]?.at
	// The chart's last bar ends one step after it starts.
	const step = buckets.length > 1 ? Date.parse(buckets[1].at) - Date.parse(buckets[0].at) : 0
	const chartTo = buckets.length
		? new Date(Date.parse(buckets[buckets.length - 1].at) + step).toISOString()
		: to
	return (
		<>
			<div data-match="l7-chart" className="flex h-11 items-end gap-0.75 px-3.5 pt-3">
				{buckets.map((b, i) => {
					const end = i + 1 < buckets.length ? buckets[i + 1].at : (chartTo ?? b.at)
					return (
						<button
							key={b.at}
							type="button"
							data-match="l7-bar"
							data-tip={`${b.matches} lines${b.errors ? `, ${b.errors} errors` : ''}`}
							aria-label={`${b.matches} lines`}
							className="relative h-bar flex-1 overflow-hidden rounded-t-3 rounded-b-1 bg-fill-2 transition-bg hover:bg-line-strong"
							style={
								{
									'--h': `${Math.round((b.matches / top) * 100)}%`,
									'--e': `${b.matches ? Math.round((b.errors / b.matches) * 100) : 0}%`,
								} as React.CSSProperties
							}
							onClick={() => onPick(b.at, end)}
						>
							<span className="absolute inset-x-0 bottom-0 h-bar-err bg-err opacity-80" />
						</button>
					)
				})}
			</div>
			<div
				data-match="l7-axis"
				className="flex justify-between border-b border-line px-3.5 pt-1 pb-2.5 text-mini text-ink-3"
			>
				{chartFrom && chartTo && (
					<>
						<span>{hhmm(chartFrom)}</span>
						<span>{hhmm(new Date((Date.parse(chartFrom) + Date.parse(chartTo)) / 2).toISOString())}</span>
						<span>{hhmm(chartTo)}</span>
					</>
				)}
			</div>
		</>
	)
}

/** The foot under the lines: how many, how many at most, order, wrap and times. */
export function LogFoot({
	count,
	limit,
	setLimit,
	newest,
	setNewest,
	wrap,
	setWrap,
	times,
	setTimes,
	choices = LINE_CHOICES,
	className,
}: {
	count: number
	limit: number
	setLimit: (n: number) => void
	newest: boolean
	setNewest: (f: (v: boolean) => boolean) => void
	wrap: boolean
	setWrap: (f: (v: boolean) => boolean) => void
	times: boolean
	setTimes: (f: (v: boolean) => boolean) => void
	/** The choices of how many lines; LINE_CHOICES unless one page holds fewer. */
	choices?: number[]
	className?: string
}) {
	return (
		<div
			data-match="l7-foot"
			className={cn(
				'flex flex-wrap items-center gap-2.5 border-t border-line px-3 py-2 text-note text-ink-3',
				className,
			)}
		>
			<span className="tabular-nums">
				{count} {count === 1 ? 'line' : 'lines'}
			</span>
			<select
				aria-label="How many lines"
				value={limit}
				onChange={(e) => setLimit(Number(e.target.value))}
				className="h-7 w-auto rounded-9 bg-surface px-2.75 text-note text-ink shadow-edge outline-none focus:shadow-focus"
			>
				{choices.map((n) => (
					<option key={n} value={n}>
						At most {n}
					</option>
				))}
			</select>
			<span className="flex-1" />
			<button
				type="button"
				data-match="l7-tg"
				className="h-7 rounded-7 px-2.5 text-note text-ink-2 hover:bg-fill hover:text-ink"
				onClick={() => setNewest((v) => !v)}
			>
				{newest ? 'Newest first' : 'Oldest first'}
			</button>
			<button
				type="button"
				aria-pressed={wrap}
				data-match={wrap ? 'l7-tg-on' : 'l7-tg'}
				className={cn(
					'h-7 rounded-7 px-2.5 text-note text-ink-2 hover:bg-fill hover:text-ink',
					wrap && 'bg-fill font-medium text-ink',
				)}
				onClick={() => setWrap((v) => !v)}
			>
				Wrap long lines
			</button>
			<button
				type="button"
				aria-pressed={times}
				data-match={times ? 'l7-tg-on' : 'l7-tg'}
				className={cn(
					'h-7 rounded-7 px-2.5 text-note text-ink-2 hover:bg-fill hover:text-ink',
					times && 'bg-fill font-medium text-ink',
				)}
				onClick={() => setTimes((v) => !v)}
			>
				Times
			</button>
		</div>
	)
}
