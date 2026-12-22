// V7's Logs pieces (redesign/v7/views/logs7.js, .l7-* in redesign/v7/app.css),
// shared by an app's Logs tab and Stackstead's own logs (#880: the control
// server's and each helper's): the time choices, a filter on the rail, the
// chart of lines over time, one line in the dark box, and the foot with its
// toggles. Moved here from the app's Logs unchanged, so both read the same.
import { Glyph } from '@/components/glyph'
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

/** One filter on the rail (redesign/v7 .l7-f): a dot, a name, its errors, its count. */
export function Facet({
	on,
	label,
	n,
	err,
	dot,
	onClick,
	v7,
}: {
	on: boolean
	label: string
	n: number
	err?: number
	dot?: string
	onClick: () => void
	v7: string
}) {
	return (
		<button
			type="button"
			aria-pressed={on}
			aria-label={`${label}, ${n} ${n === 1 ? 'line' : 'lines'}${err ? `, ${err} ${err === 1 ? 'error' : 'errors'}` : ''}`}
			onClick={onClick}
			data-v7={on ? `${v7}-on` : v7}
			className={cn(
				'flex h-8 items-center gap-2.25 rounded-8 px-2.5 text-left text-ui text-ink-2 transition-tg hover:bg-fill hover:text-ink',
				'max-logs:h-7.5 max-logs:border max-logs:border-line',
				on && 'bg-fill font-semibold text-ink',
			)}
		>
			{dot && <i className={cn('size-2 flex-none rounded-half', dot)} aria-hidden="true" />}
			<span className="min-w-0 flex-1 truncate">{label}</span>
			{!!err && (
				<span className="rounded-6 bg-err-soft px-1.5 text-tag leading-4.5 font-semibold text-err-ink">
					{err}
				</span>
			)}
			<span className="min-w-5.5 text-right text-note font-medium text-ink-3 tabular-nums">{n}</span>
		</button>
	)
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
			<div data-v7="l7-chart" className="flex h-11 items-end gap-0.75 px-3.5 pt-3">
				{buckets.map((b, i) => {
					const end = i + 1 < buckets.length ? buckets[i + 1].at : (chartTo ?? b.at)
					return (
						<button
							key={b.at}
							type="button"
							data-v7="l7-bar"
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
				data-v7="l7-axis"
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

/** One line in the box (redesign/v7 .l7-line): its time, who wrote it, its level and text, its buttons. */
export function LogRow({
	at,
	level,
	text,
	cursor,
	who,
	dot,
	times,
	wrap,
	old,
	hit,
	aroundTip,
	onAround,
	onLink,
}: {
	at: string
	level?: string
	text: string
	cursor?: string
	/** Who wrote the line: a part's name, or the control server or helper. */
	who: string
	/** Its colour on the line. */
	dot: string
	times: boolean
	wrap: boolean
	/** A line of a copy that stopped. */
	old?: boolean
	/** The line Around was asked for. */
	hit?: boolean
	aroundTip: string
	onAround: () => void
	/** Copies a link to the line; without it there is no Link. */
	onLink?: () => void
}) {
	return (
		<div
			data-v7={old ? 'l7-line-old' : level === 'error' ? 'l7-line-err' : 'l7-line'}
			className={cn(
				'group grid items-baseline gap-3 px-4 py-0.5',
				// An error line keeps its tint under the pointer, as drawn.
				level !== 'error' && 'hover:bg-log-hover',
				times ? 'grid-cols-log-line' : 'grid-cols-log-line-bare',
				level === 'error' && 'bg-log-err',
				old && 'shadow-log-old',
				hit && 'bg-log-hit',
			)}
		>
			{times && (
				<span data-v7="l7-t" className="text-log-time tabular-nums">
					{clock(at)}
				</span>
			)}
			<span data-v7="l7-p" className="flex min-w-0 items-center gap-1.75 truncate font-sans text-log-part">
				<i className={cn('size-1.75 flex-none rounded-half', dot)} aria-hidden="true" />
				{who}
			</span>
			<span
				data-v7="l7-m"
				className={cn(
					'min-w-0 max-logs-s:col-span-full',
					wrap
						? 'overflow-hidden wrap-anywhere whitespace-pre-wrap'
						: 'truncate whitespace-pre max-logs-s:wrap-anywhere max-logs-s:whitespace-pre-wrap',
					level === 'error' && 'text-log-err-text',
				)}
			>
				{(level === 'error' || level === 'warn') && (
					<b
						data-v7="l7-lv"
						className={cn(
							'mr-2 inline-block rounded-night px-1.25 align-log-tag font-sans text-log-tag font-semibold tracking-log-tag uppercase',
							level === 'error'
								? 'bg-log-err-tag text-log-err-tag-ink'
								: 'bg-log-warn-tag text-log-warn-tag-ink',
						)}
					>
						{level === 'error' ? 'Error' : 'Warn'}
					</b>
				)}
				{text}
			</span>
			<span
				data-v7="l7-a"
				className="flex gap-1 opacity-0 transition-acts group-focus-within:opacity-100 group-hover:opacity-100 max-logs-s:col-start-3 max-logs-s:row-start-1 max-logs-s:opacity-100"
			>
				{cursor && (
					<>
						<button
							type="button"
							data-tip={aroundTip}
							className="rounded-6 bg-log-act px-2 py-1 font-sans text-mini leading-none font-medium text-log-act-ink hover:bg-log-act-hover"
							onClick={onAround}
						>
							Around
						</button>
						{onLink && (
							<button
								type="button"
								data-tip="Copy a link to this line"
								className="rounded-6 bg-log-act px-2 py-1 font-sans text-mini leading-none font-medium text-log-act-ink hover:bg-log-act-hover"
								onClick={onLink}
							>
								Link
							</button>
						)}
					</>
				)}
			</span>
		</div>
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
			data-v7="l7-foot"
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
				data-v7="l7-tg"
				className="h-7 rounded-7 px-2.5 text-note text-ink-2 hover:bg-fill hover:text-ink"
				onClick={() => setNewest((v) => !v)}
			>
				{newest ? 'Newest first' : 'Oldest first'}
			</button>
			<button
				type="button"
				aria-pressed={wrap}
				data-v7={wrap ? 'l7-tg-on' : 'l7-tg'}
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
				data-v7={times ? 'l7-tg-on' : 'l7-tg'}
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

/** The search box at the top of the panel (redesign/v7 .l7-q). */
export function LogFind({
	text,
	setText,
	onSubmit,
}: {
	text: string
	setText: (s: string) => void
	onSubmit: (e: React.FormEvent) => void
}) {
	return (
		<form onSubmit={onSubmit} data-v7="l7-q" className="relative min-w-0 flex-1 basis-65">
			<Glyph
				name="search"
				size="sm"
				className="pointer-events-none absolute top-1/2 left-2.75 -translate-y-1/2 text-ink-3"
			/>
			<input
				value={text}
				onChange={(e) => setText(e.target.value)}
				placeholder="Find text, as it is written, then Enter"
				aria-label="Find text"
				data-v7="l7-q-input"
				className="h-8.5 w-full rounded-9 bg-fill pr-2.75 pl-8.5 text-ink shadow-edge transition-input outline-none placeholder:text-ink-3 focus:shadow-focus"
			/>
		</form>
	)
}
