// An app's Logs, V7 (redesign/v7/views/logs7.js, .l7-* in redesign/v7/app.css; #1039).
// The content is logs-2's (#904): one stream, the part a filter, lines of a gone
// copy kept and marked, lines around one, copy, download, ask. V7's layout: one
// rail of filters with counts (when, parts, level) beside a panel of lines that
// fills the screen's height and scrolls inside itself; error and warning are a
// mark on the line. Output is masked on the control server.
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { type FormEvent, Fragment, useCallback, useMemo, useState } from 'react'
import { type Environment, type Project, type ServiceSummary, serviceQuery } from '@/api/apps'
import {
	type KeptLine,
	type LogBucket,
	type LogCountByPart,
	logsAround,
	type MissingServer,
	type StoppedCopy,
	searchLogs,
	searchProjectLogs,
	stoppedCopiesQuery,
} from '@/api/observe'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { copy } from '@/components/copy'
import { Glyph } from '@/components/glyph'
import { EVERY_PART } from '@/components/part-pick'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { FailedDeployOutput } from '@/routes/apps/part/Logs'
import { bannerText, withStopped } from '@/routes/apps/part/stopped'
import { useCurrentWorkspace } from '@/workspace'

/** The time choices, as the drawing has them. Live is one of them. */
const TIMES: [value: Time, label: string][] = [
	['live', 'Live'],
	['1h', 'The last hour'],
	['24h', 'The last 24 hours'],
	['7d', 'The last 7 days'],
	['range', 'Pick a range…'],
]
type Time = 'live' | '1h' | '24h' | '7d' | 'range'

const SPAN_MS: Record<Exclude<Time, 'live' | 'range'>, number> = {
	'1h': 3_600_000,
	'24h': 86_400_000,
	'7d': 7 * 86_400_000,
}
/** How far back Live looks each time it refreshes. */
const LIVE_MS = 15 * 60_000
const LIVE_EVERY_MS = 4_000
const LINE_CHOICES = [100, 500, 1000, 5000]

type Level = 'all' | 'error' | 'warn'

/** One line as the stream shows it: which part wrote it, and its level. */
type Row = KeptLine & { part: string; partId: string; copy?: StoppedCopy }

/** The address of one line: the app's Logs tab opens at that moment (Link). */
const AT_PARAM = 'at'

const clock = (iso: string) => new Date(iso).toLocaleTimeString('en-GB', { hour12: false })
const hhmm = (iso: string) =>
	new Date(iso).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
/** The day of a line, in words: "Nov 29". Said only when the lines span more than one day. */
const dayOf = (iso: string) => new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })

/** The screen's time zone, as the drawing says it: "UTC−5", "UTC+5.5". */
export function tzOffset(d = new Date()) {
	const m = -d.getTimezoneOffset()
	const h = m / 60
	return `UTC${m >= 0 ? '+' : '−'}${Number.isInteger(h) ? Math.abs(h) : Math.abs(h).toFixed(1)}`
}

/** Each part's colour (redesign/v7 L2_HUE): apps in their order, databases by engine. */
const APP_HUES = ['bg-hue-app-1', 'bg-hue-app-2', 'bg-hue-app-3', 'bg-hue-app-4']
export function hueOf(s: ServiceSummary, apps: ServiceSummary[]) {
	if (s.kind !== 'database') return APP_HUES[Math.max(0, apps.indexOf(s)) % APP_HUES.length]
	const img = (s.image ?? '').toLowerCase()
	if (img.includes('redis') || img.includes('valkey')) return 'bg-hue-redis'
	if (img.includes('meili') || img.includes('search') || img.includes('typesense')) return 'bg-hue-search'
	if (img.includes('minio') || img.includes('garage')) return 'bg-hue-files'
	return 'bg-hue-postgres'
}

/** A file name's date: 2026-11-29. */
const today = () => new Date().toISOString().slice(0, 10)

/** Sorts the lines oldest first; the stream reads top to bottom. */
function byTime(a: KeptLine, b: KeptLine) {
	return Date.parse(a.at) - Date.parse(b.at)
}

/** Lines to CSV: a header, then one row per line, quoted where needed. */
function toCsv(rows: Row[]) {
	const cell = (s: string) => `"${s.replaceAll('"', '""')}"`
	return [
		'time,part,level,message',
		...rows.map((r) => [cell(r.at), cell(r.part), cell(r.level ?? ''), cell(r.text)].join(',')),
	].join('\n')
}

/** Saves text as a file the browser downloads. */
function download(name: string, text: string, type: string) {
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
function Facet({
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

/** The app's Logs tab. part is the address's part ('all' or a part's name). */
export function AppLogs({
	project,
	env,
	part,
	href,
}: {
	project: Project
	env: Environment | undefined
	part?: string
	/** The tab's address, without ?part=. */
	href: string
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const assistant = useOptionalAssistant()
	const addr = useRouterState({
		select: (r) => {
			const s = r.location.search as Record<string, unknown>
			return typeof s[AT_PARAM] === 'string' && !Number.isNaN(Date.parse(s[AT_PARAM]))
				? s[AT_PARAM]
				: undefined
		},
	})

	// Apps first, then databases, as the drawing lists the parts.
	const services: ServiceSummary[] = useMemo(() => {
		const all = env?.services ?? []
		return [...all.filter((s) => s.kind !== 'database'), ...all.filter((s) => s.kind === 'database')]
	}, [env?.services])
	const apps = services.filter((s) => s.kind !== 'database')
	const byName = useCallback((id: string) => services.find((s) => s.id === id)?.name ?? id, [services])
	const named =
		part && part !== EVERY_PART ? services.find((s) => s.name === part || s.id === part) : undefined
	const every = !named
	const unknown = !!part && part !== EVERY_PART && services.length > 0 && !named
	const chosen = named

	// The part's own record says whether it has ever run; the summary list does not.
	const detail = useQuery({ ...serviceQuery(w.id, chosen?.id ?? ''), enabled: !!chosen })
	const neverRan = detail.data?.status === 'new'

	const [time, setTime] = useState<Time>(addr ? 'range' : '1h')
	const [range, setRange] = useState<{ from: string; to: string } | null>(() =>
		addr
			? {
					from: new Date(Date.parse(addr) - 10 * 60_000).toISOString(),
					to: new Date(Date.parse(addr) + 10 * 60_000).toISOString(),
				}
			: null,
	)
	const [text, setText] = useState('')
	const [query, setQuery] = useState('')
	const [level, setLevel] = useState<Level>('all')
	const [limit, setLimit] = useState(500)
	const [newest, setNewest] = useState(false)
	// Long lines wrap by default (#1050, the owner); the drawing's choice turns it off.
	const [wrap, setWrap] = useState(true)
	const [times, setTimes] = useState(true)
	// Pause and Around belong to the view they were made in: a change of part, time, search or level drops them.
	const viewKey = [every ? 'all' : (chosen?.id ?? ''), time, range?.from, range?.to, query, level].join('|')
	const [frozenAt, setFrozen] = useState<{ key: string; rows: Row[] } | null>(null)
	const [aroundAt, setAround] = useState<{
		key: string
		cursor: string
		part: string
		partId: string
		at: string
	} | null>(null)
	const frozen = frozenAt?.key === viewKey ? frozenAt.rows : null
	const around = aroundAt?.key === viewKey ? aroundAt : null

	const live = time === 'live'
	const span = (): { from: string; to: string } => {
		const now = Date.now()
		if (time === 'range' && range) return range
		const ms = time === 'live' ? LIVE_MS : time === '1h' || time === 'range' ? SPAN_MS['1h'] : SPAN_MS[time]
		return { from: new Date(now - ms).toISOString(), to: new Date(now).toISOString() }
	}

	const scopeKey = every ? 'all' : (chosen?.id ?? '')
	const page = useQuery({
		queryKey: ['app-logs', w.id, project.id, env?.name, scopeKey, time, range?.from, range?.to, query, live],
		// A part that never ran has no output to read.
		enabled: !!env && !(!every && neverRan),
		// Live keeps reading while paused, to count the lines that came since ("3 new").
		refetchInterval: live ? LIVE_EVERY_MS : false,
		queryFn: async () => {
			const r = span()
			if (every) {
				const p = await searchProjectLogs(w.id, project.id, { ...r, q: query, env: env?.name })
				return {
					from: r.from,
					to: r.to,
					lines: p.lines.map((l) => ({ ...l, part: byName(l.serviceId ?? ''), partId: l.serviceId ?? '' })),
					buckets: p.buckets,
					counts: p.counts,
					missing: p.missing,
				}
			}
			const id = chosen?.id ?? ''
			const p = await searchLogs(w.id, id, { ...r, q: query })
			return {
				from: r.from,
				to: r.to,
				lines: p.lines.map((l) => ({ ...l, part: chosen?.name ?? '', partId: id })),
				buckets: p.buckets ?? [],
				counts: [] as LogCountByPart[],
				missing: [] as MissingServer[],
			}
		},
	})

	// Every part's counts stay on the rail when one part is picked.
	const countsQ = useQuery({
		queryKey: ['app-logs-counts', w.id, project.id, env?.name, time, range?.from, range?.to, query],
		enabled: !!env && !every,
		queryFn: () => searchProjectLogs(w.id, project.id, { ...span(), q: query, env: env?.name }),
	})

	// Around: the lines before and after one line, from the same part.
	const aroundQ = useQuery({
		queryKey: ['app-logs-around', w.id, around?.partId, around?.cursor],
		enabled: !!around,
		queryFn: () => logsAround(w.id, around?.partId ?? '', around?.cursor ?? ''),
	})

	// The last lines of copies that stopped, kept by the control server for 7 days (#960).
	const stoppedQ = useQuery({
		...stoppedCopiesQuery(w.id, project.id, env?.name ?? 'production'),
		enabled: !!env,
	})
	const from0 = page.data?.from
	const to0 = page.data?.to
	const kept = useCallback(
		(found: Row[], serviceId?: string) =>
			from0 && to0
				? withStopped(
						found,
						stoppedQ.data ?? [],
						{ from: from0, to: to0, text: query, serviceId },
						(l, c) => ({
							...l,
							part: byName(c.serviceId),
							partId: c.serviceId,
						}),
					)
				: [],
		[from0, to0, stoppedQ.data, query, byName],
	)
	const all: Row[] = useMemo(
		() => kept(page.data?.lines ?? [], every ? undefined : chosen?.id).sort(byTime),
		[page.data, kept, every, chosen?.id],
	)
	const source = frozen ?? all
	const shown = useMemo(() => {
		const f = source.filter((r) => level === 'all' || r.level === level)
		const last = f.slice(-limit)
		return newest ? [...last].reverse() : last
	}, [source, level, limit, newest])

	const buckets: LogBucket[] = page.data?.buckets ?? []
	const counted: LogCountByPart[] = every ? (page.data?.counts ?? []) : (countsQ.data?.counts ?? [])
	const missing: MissingServer[] = page.data?.missing ?? []
	// Lines only the control server kept (a stopped copy's) count on the rail too.
	const keptOnly = useMemo(() => {
		const found = new Set((page.data?.lines ?? []).map((l) => `${l.at}|${l.text}`))
		return kept([], undefined).filter((r) => !found.has(`${r.at}|${r.text}`))
	}, [kept, page.data?.lines])
	const partCount = (id: string) => {
		const c = counted.find((x) => x.serviceId === id)
		const extra = keptOnly.filter((r) => r.partId === id)
		return {
			n: (c?.matches ?? 0) + extra.length,
			err: (c?.errors ?? 0) + extra.filter((r) => r.level === 'error').length,
		}
	}
	const totals = services.reduce(
		(t, s) => {
			const c = partCount(s.id)
			return { n: t.n + c.n, err: t.err + c.err }
		},
		{ n: 0, err: 0 },
	)
	const levels = {
		error: source.filter((r) => r.level === 'error').length,
		warn: source.filter((r) => r.level === 'warn').length,
	}

	const choose = (v: string) => {
		const u = new URL(href, 'http://x')
		u.searchParams.set('part', v === EVERY_PART ? 'all' : (byName(v) ?? v))
		navigate({ href: `${u.pathname}${u.search}` })
	}

	const submit = (e: FormEvent) => {
		e.preventDefault()
		setQuery(text.trim())
	}

	const linkTo = (r: Row) => {
		const u = new URL(window.location.href)
		u.searchParams.set(AT_PARAM, r.at)
		copy(u.toString())
	}
	const rows: Row[] =
		around && aroundQ.data
			? [...aroundQ.data.lines]
					.sort(byTime)
					.map((l) => ({ ...l, part: byName(around.partId), partId: around.partId }))
			: around
				? []
				: shown

	// A line's key: its moment, part and cursor or text; identical lines without a cursor get a count.
	const keys = (() => {
		const seen = new Map<string, number>()
		return rows.map((r) => {
			const k = `${r.at}-${r.partId}-${r.cursor ?? r.text}`
			const n = seen.get(k) ?? 0
			seen.set(k, n + 1)
			return n ? `${k}#${n}` : k
		})
	})()
	const manyDays = rows.length > 1 && dayOf(rows[0].at) !== dayOf(rows[rows.length - 1].at)

	const partName = (r: Row) => (every ? r.part : (chosen?.name ?? ''))
	const exportRows = () => (around ? rows : shown)
	const asText = () =>
		exportRows()
			.map((r) => `${r.at} ${partName(r)} ${r.level ?? ''} ${r.text}`)
			.join('\n')
	const fresh = frozen ? Math.max(0, all.length - frozen.length) : 0
	const hueFor = (id: string) => {
		const s = services.find((x) => x.id === id)
		return s ? hueOf(s, apps) : 'bg-ink-3'
	}
	const firstWithErrors = services.find((s) => partCount(s.id).err > 0)

	const top = Math.max(1, ...buckets.map((b) => b.matches))
	const chartFrom = buckets[0]?.at ?? page.data?.from
	// The chart's last bar ends one step after it starts.
	const step = buckets.length > 1 ? Date.parse(buckets[1].at) - Date.parse(buckets[0].at) : 0
	const chartTo = buckets.length
		? new Date(Date.parse(buckets[buckets.length - 1].at) + step).toISOString()
		: page.data?.to

	return (
		<div
			data-v7="l7"
			className="mt-5.5 grid min-h-0 grid-cols-logs align-start gap-x-8 gap-y-0 max-logs:grid-cols-1 max-logs:gap-3.5"
		>
			<aside
				aria-label="Filters"
				data-v7="l7-rail"
				className="sticky top-4 grid gap-4.5 max-logs:static max-logs:grid-cols-logs-rail max-logs:align-start max-logs-s:grid-cols-1"
			>
				<select
					aria-label="When"
					data-v7="l7-when"
					value={time}
					onChange={(e) => {
						setTime(e.target.value as Time)
						setRange(null)
					}}
					className="h-8.5 w-full rounded-9 bg-bg px-2.75 text-ink shadow-edge transition-input outline-none focus:shadow-focus"
				>
					{TIMES.map(([v, l]) => (
						<option key={v} value={v}>
							{l}
						</option>
					))}
				</select>
				<div data-v7="l7-fs" className="grid gap-px max-logs:flex max-logs:flex-wrap max-logs:gap-1">
					<p
						data-v7="l7-cap"
						className="mx-2.5 mb-1.5 text-tag font-medium tracking-log-cap text-ink-3 max-logs:hidden"
					>
						Parts
					</p>
					<Facet
						v7="l7-f"
						on={every}
						label="Every part"
						n={totals.n}
						err={totals.err}
						onClick={() => choose(EVERY_PART)}
					/>
					{services.map((s) => {
						const c = partCount(s.id)
						return (
							<Facet
								key={s.id}
								v7="l7-f"
								on={chosen?.id === s.id}
								label={s.name}
								n={c.n}
								err={c.err}
								dot={hueOf(s, apps)}
								onClick={() => choose(s.id)}
							/>
						)
					})}
				</div>
				<div
					data-v7="l7-fs2"
					className="grid gap-px max-logs:col-start-2 max-logs:flex max-logs:flex-wrap max-logs:gap-1 max-logs-s:col-auto"
				>
					<p
						data-v7="l7-cap-level"
						className="mx-2.5 mb-1.5 text-tag font-medium tracking-log-cap text-ink-3 max-logs:hidden"
					>
						Level
					</p>
					<Facet
						v7="l7-level"
						on={level === 'all'}
						label="Every line"
						n={source.length}
						onClick={() => setLevel('all')}
					/>
					<Facet
						v7="l7-level"
						on={level === 'error'}
						label="Errors"
						n={levels.error}
						dot="bg-err"
						onClick={() => setLevel('error')}
					/>
					<Facet
						v7="l7-level"
						on={level === 'warn'}
						label="Warnings"
						n={levels.warn}
						dot="bg-warn"
						onClick={() => setLevel('warn')}
					/>
				</div>
				<p data-v7="l7-note" className="mx-2.5 text-log-note leading-log-note text-ink-3 max-logs:hidden">
					Times in your time zone ({tzOffset()}). Secrets are replaced with •••• before lines leave the
					server. Lines of a copy that stopped stay 7 days.
				</p>
			</aside>

			<section
				aria-label="Lines"
				data-v7="l7-panel"
				className="flex h-logs min-h-130 min-w-0 flex-col overflow-hidden rounded-16 shadow-line"
			>
				<div
					data-v7="l7-top"
					className="flex flex-wrap items-center gap-1.5 border-b border-line px-3 py-2.5"
				>
					<form onSubmit={submit} data-v7="l7-q" className="relative min-w-0 flex-1 basis-65">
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
					{live && (
						<button
							type="button"
							data-v7="btn-pause"
							className={buttonVariants({ variant: 'ghost', size: 'sm' })}
							onClick={() => setFrozen(frozen ? null : { key: viewKey, rows: all })}
						>
							<Glyph name={frozen ? 'play' : 'pause'} size="sm" />
							{frozen ? 'Follow' : 'Pause'}
							{frozen && fresh > 0 && (
								<span className="inline-flex h-5 items-center gap-1 rounded-6 bg-brand-soft px-1.75 text-tag font-medium text-brand">
									{fresh} new
								</span>
							)}
						</button>
					)}
					{assistant && (
						<button
							type="button"
							data-v7="btn-ask"
							className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')}
							onClick={() =>
								assistant.shortcut(
									{
										label: `${chosen?.name ?? project.name} logs`,
										context: {
											kind: 'explain',
											serviceId: (chosen ?? firstWithErrors)?.id,
											from: page.data?.from,
											to: page.data?.to,
										},
									},
									'What do these lines say is wrong?',
								)
							}
						>
							<Glyph name="sparkle" size="sm" />
							Ask about these
						</button>
					)}
					<span data-v7="l7-div" className="mx-1 h-5 w-px bg-line" aria-hidden="true" />
					<button
						type="button"
						data-v7="btn-copy"
						data-tip="Copy the lines shown"
						aria-label="Copy"
						className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
						onClick={() => copy(asText())}
					>
						<Glyph name="copy" size="sm" />
					</button>
					<button
						type="button"
						data-v7="btn-log"
						className={buttonVariants({ variant: 'ghost', size: 'sm' })}
						onClick={() =>
							download(`${project.slug ?? project.id}-logs-${today()}.log`, asText(), 'text/plain')
						}
					>
						<Glyph name="download" size="sm" />
						.log
					</button>
					<button
						type="button"
						data-v7="btn-csv"
						className={buttonVariants({ variant: 'ghost', size: 'sm' })}
						onClick={() =>
							download(
								`${project.slug ?? project.id}-logs-${today()}.csv`,
								toCsv(exportRows().map((r) => ({ ...r, part: partName(r) }))),
								'text/csv',
							)
						}
					>
						<Glyph name="download" size="sm" />
						.csv
					</button>
				</div>

				{!live && buckets.length > 0 && (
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
										onClick={() => {
											setTime('range')
											setRange({ from: b.at, to: end })
										}}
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
									<span>
										{hhmm(new Date((Date.parse(chartFrom) + Date.parse(chartTo)) / 2).toISOString())}
									</span>
									<span>{hhmm(chartTo)}</span>
								</>
							)}
						</div>
					</>
				)}

				<div
					role="log"
					aria-label="Lines"
					data-v7="l7-box"
					className="scroll-thin min-h-0 flex-1 overflow-auto bg-term py-1.5 font-mono text-log text-term-ink"
				>
					{unknown && (
						<p className="px-4 py-2 font-sans text-note text-log-sep-ink" role="status">
							This app has no part called {part}, so every part is shown.
						</p>
					)}
					{missing.map((m) => (
						<p key={m.serverId} className="px-4 py-2 font-sans text-note text-log-warn-tag-ink" role="status">
							{m.name || 'A server'} is not connected; its lines are not here
						</p>
					))}
					{!every && chosen && <FailedDeployOutput s={chosen} />}
					{around && (
						<div
							data-v7="l7-ctx"
							className="sticky -top-1.5 z-1 flex justify-between gap-2.5 bg-log-ctx px-4 py-2 font-sans text-note leading-log-ctx"
						>
							<span>
								Lines around {clock(around.at)} in {around.part}
							</span>
							<button type="button" className="text-log-link hover:underline" onClick={() => setAround(null)}>
								Back to all lines
							</button>
						</div>
					)}
					{page.isError && !neverRan && (
						<p className="p-4 font-sans text-log-none">The lines could not be read. Try again in a moment.</p>
					)}
					{around && aroundQ.isError && (
						<p className="p-4 font-sans text-log-none">The lines around it could not be read. Try again.</p>
					)}
					{around && aroundQ.isPending && (
						<p className="p-4 font-sans text-log-none">Reading the lines around it…</p>
					)}
					{rows.length === 0 &&
						(!page.isError || neverRan) &&
						!(around && (aroundQ.isError || aroundQ.isPending)) && (
							<p data-v7="l7-none" className="p-4 font-sans text-log-none">
								{neverRan
									? `${chosen?.name ?? 'This part'} has not been deployed yet, so it has written nothing.`
									: page.isPending
										? 'Reading the lines…'
										: live
											? 'No output yet. New lines appear here as they are written.'
											: 'No lines match.'}
							</p>
						)}
					{rows.map((r, i) => {
						const isHit = around?.cursor !== undefined && r.cursor === around.cursor
						const newDay = manyDays && times && (i === 0 || dayOf(rows[i - 1].at) !== dayOf(r.at))
						return (
							<Fragment key={keys[i]}>
								{newDay && (
									<div className="px-4 pt-2 pb-0.5 font-sans text-tag text-log-time">{dayOf(r.at)}</div>
								)}
								{r.copy && rows[i - 1]?.copy !== r.copy && (
									<div
										data-v7="l7-sep"
										className="mt-2 mb-1 flex items-center gap-2 bg-log-sep px-4 py-1.5 font-sans text-log-note leading-log-ctx font-medium text-log-sep-ink"
									>
										<Glyph name="clock" className="size-3.25" />
										{bannerText(r.copy, r.part || r.copy.part)}
									</div>
								)}
								<div
									data-v7={r.copy ? 'l7-line-old' : r.level === 'error' ? 'l7-line-err' : 'l7-line'}
									className={cn(
										'group grid items-baseline gap-3 px-4 py-0.5',
										// An error line keeps its tint under the pointer, as drawn.
										r.level !== 'error' && 'hover:bg-log-hover',
										times ? 'grid-cols-log-line' : 'grid-cols-log-line-bare',
										r.level === 'error' && 'bg-log-err',
										r.copy && 'shadow-log-old',
										isHit && 'bg-log-hit',
									)}
								>
									{times && (
										<span data-v7="l7-t" className="text-log-time tabular-nums">
											{clock(r.at)}
										</span>
									)}
									<span
										data-v7="l7-p"
										className="flex min-w-0 items-center gap-1.75 truncate font-sans text-log-part"
									>
										<i
											className={cn('size-1.75 flex-none rounded-half', hueFor(r.partId))}
											aria-hidden="true"
										/>
										{partName(r)}
									</span>
									<span
										data-v7="l7-m"
										className={cn(
											'min-w-0 max-logs-s:col-span-full',
											wrap
												? 'overflow-hidden wrap-anywhere whitespace-pre-wrap'
												: 'truncate whitespace-pre max-logs-s:wrap-anywhere max-logs-s:whitespace-pre-wrap',
											r.level === 'error' && 'text-log-err-text',
										)}
									>
										{r.level && (
											<b
												data-v7="l7-lv"
												className={cn(
													'mr-2 inline-block rounded-night px-1.25 align-log-tag font-sans text-log-tag font-semibold tracking-log-tag uppercase',
													r.level === 'error'
														? 'bg-log-err-tag text-log-err-tag-ink'
														: 'bg-log-warn-tag text-log-warn-tag-ink',
												)}
											>
												{r.level === 'error' ? 'Error' : 'Warn'}
											</b>
										)}
										{r.text}
									</span>
									<span
										data-v7="l7-a"
										className="flex gap-1 opacity-0 transition-acts group-focus-within:opacity-100 group-hover:opacity-100 max-logs-s:col-start-3 max-logs-s:row-start-1 max-logs-s:opacity-100"
									>
										{r.cursor && (
											<>
												<button
													type="button"
													data-tip="The lines just before and after, from the same part"
													className="rounded-6 bg-log-act px-2 py-1 font-sans text-mini leading-none font-medium text-log-act-ink hover:bg-log-act-hover"
													onClick={() =>
														setAround({
															key: viewKey,
															cursor: r.cursor ?? '',
															part: r.part,
															partId: r.partId,
															at: r.at,
														})
													}
												>
													Around
												</button>
												<button
													type="button"
													data-tip="Copy a link to this line"
													className="rounded-6 bg-log-act px-2 py-1 font-sans text-mini leading-none font-medium text-log-act-ink hover:bg-log-act-hover"
													onClick={() => linkTo(r)}
												>
													Link
												</button>
											</>
										)}
									</span>
								</div>
							</Fragment>
						)
					})}
				</div>

				<div
					data-v7="l7-foot"
					className="flex flex-wrap items-center gap-2.5 border-t border-line px-3 py-2 text-note text-ink-3"
				>
					<span className="tabular-nums">
						{rows.length} {rows.length === 1 ? 'line' : 'lines'}
					</span>
					<select
						aria-label="How many lines"
						value={limit}
						onChange={(e) => setLimit(Number(e.target.value))}
						className="h-7 w-auto rounded-9 bg-bg px-2.75 text-note text-ink shadow-edge outline-none focus:shadow-focus"
					>
						{LINE_CHOICES.map((n) => (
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
			</section>
		</div>
	)
}
