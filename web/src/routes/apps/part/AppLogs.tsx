// An app's log, v10 (redesign/v10 diagnostics.js logs81): one panel of every part's lines on the dark
// console, newest first, with a search, the time, part and level to choose from (each with its count),
// saved searches, Pause while live, and a download. The lines over time stand above them, a bar opening
// its minutes. A line opens its context at the side (LogContext.tsx). Lines of a copy that stopped are
// kept and marked. The page around it (AppDiagnostics.tsx) can point it at a moment: five minutes either
// side. Output is masked on the control server.
import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { type FormEvent, Fragment, useCallback, useEffect, useMemo, useState } from 'react'
import { type Environment, type Project, type ServiceSummary, serviceQuery } from '@/api/apps'
import {
	type KeptLine,
	type LogBucket,
	type LogCountByPart,
	type MissingServer,
	type StoppedCopy,
	searchLogs,
	searchProjectLogs,
	stoppedCopiesQuery,
	stoppedPlaceholder,
} from '@/api/observe'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { copy } from '@/components/copy'
import { Glyph } from '@/components/glyph'
import {
	byTime,
	clock,
	dayOf,
	download,
	hhmm,
	LIVE_EVERY_MS,
	LIVE_MS,
	LogChart,
	LogFoot,
	logsAsText,
	SPAN_MS,
	TIMES,
	type Time,
	toCsv,
	today,
	tzOffset,
} from '@/components/logs7'
import { Amount, Panel } from '@/components/panel'
import { EVERY_PART } from '@/components/part-pick'
import { Button, buttonVariants } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { LogContext } from '@/routes/apps/part/LogContext'
import { FailedDeployOutput } from '@/routes/apps/part/Logs'
import { useSavedSearches } from '@/routes/apps/part/saved-searches'
import { bannerText, stopMarks, withStopped } from '@/routes/apps/part/stopped'
import { canStream, type LogLine, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

type Level = 'all' | 'error' | 'warn' | 'info'
const LEVELS: [Level, string][] = [
	['all', 'All levels'],
	['error', 'Errors'],
	['warn', 'Warnings'],
	['info', 'Info'],
]
/** A line's level as the panel names it: the ones that say nothing are information. */
const levelOf = (r: { level?: string }): Exclude<Level, 'all'> =>
	r.level === 'error' || r.level === 'warn' ? r.level : 'info'

/** What the page around the panel asks it to show; `n` grows with each ask. */
export interface LogAsk {
	n: number
	/** A moment: five minutes either side of it, every part and level. */
	at?: string
	/** Or a time choice, when the page's range changes. */
	time?: Exclude<Time, 'range'>
}

/** How far either side of a chosen moment the log reads. */
const EITHER_SIDE_MS = 5 * 60_000

const SELECT =
	'h-9 min-w-0 max-w-full rounded-lg bg-surface px-2.75 text-ui text-ink shadow-edge transition-edge outline-none focus:shadow-focus @max-stage-s:flex-1 @max-stage-s:basis-24'

/** One line as the stream shows it: which part wrote it, and its level. */
type Row = KeptLine & { part: string; partId: string; copy?: StoppedCopy }

const STREAM_KEEP = 5000

/**
 * Live (#962): follows each part's output as a stream (its own Server-Sent
 * Events, one per part for Every part), so a line shows as it is written.
 * The lines start over when the view changes (key). Off where the browser
 * cannot stream: Live then reads again every few seconds.
 */
export function useLiveLines(ws: string, parts: { id: string; name: string }[], on: boolean, key: string) {
	const [got, setGot] = useState<{ key: string; rows: Row[] }>({ key, rows: [] })
	const ids = parts.map((p) => `${p.id}=${p.name}`).join('|')
	useEffect(() => {
		setGot({ key, rows: [] })
		if (!on || !ids || !canStream()) return
		const sources = ids.split('|').map((pair) => {
			const [id, name] = pair.split('=')
			const es = new EventSource(`${wsPath(ws)}/services/${id}/logs/stream`, { withCredentials: true })
			es.addEventListener('line', (e: MessageEvent) => {
				let l: LogLine
				try {
					l = JSON.parse(e.data)
				} catch {
					return
				}
				const level = l.level === 'error' || l.level === 'warn' ? l.level : undefined
				const row: Row = {
					at: l.at,
					stream: l.stream,
					text: l.text,
					container: l.container,
					level,
					part: name,
					partId: id,
				}
				setGot((g) => {
					if (g.key !== key) return g
					const next = [...g.rows, row]
					return { key, rows: next.length > STREAM_KEEP ? next.slice(-STREAM_KEEP) : next }
				})
			})
			return es
		})
		return () => {
			for (const es of sources) es.close()
		}
	}, [ws, ids, on, key])
	return got.key === key ? got.rows : []
}

/** The address of one line: the app's Logs tab opens at that moment (Link). */
const AT_PARAM = 'at'

/** The app's log. part is the part shown ('all' or a part's name). */
export function AppLogs({
	project,
	env,
	part,
	onPart,
	href,
	ask,
	onFull,
}: {
	project: Project
	env: Environment | undefined
	part?: string
	/** Chooses a part by its name, or 'all'. */
	onPart: (name: string) => void
	/** The Logs tab's address, for a link to a line. */
	href: string
	ask?: LogAsk
	/** The moment chosen on the page was let go. */
	onFull?: () => void
}) {
	const w = useCurrentWorkspace()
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
	const [newest, setNewest] = useState(true)
	// Long lines wrap by default (#1050, the owner); the drawing's choice turns it off.
	const [wrap, setWrap] = useState(true)
	const [times, setTimes] = useState(true)
	const [context, setContext] = useState<Row | null>(null)
	const saved = useSavedSearches(project.id)
	// The time chosen before a moment or a bar narrowed it, to go back to.
	const [wide, setWide] = useState<Exclude<Time, 'range'>>('1h')
	const narrow = (r: { from: string; to: string }) => {
		if (time !== 'range') setWide(time)
		setTime('range')
		setRange(r)
	}
	const widen = (t: Exclude<Time, 'range'> = wide) => {
		setTime(t)
		setRange(null)
		onFull?.()
	}
	// The page around it pointed at a moment, or changed its range.
	const [answered, setAnswered] = useState(0)
	if (ask && ask.n !== answered) {
		setAnswered(ask.n)
		if (ask.at) {
			const at = Date.parse(ask.at)
			narrow({
				from: new Date(at - EITHER_SIDE_MS).toISOString(),
				to: new Date(at + EITHER_SIDE_MS).toISOString(),
			})
			setText('')
			setQuery('')
			setLevel('all')
		} else if (ask.time) {
			setTime(ask.time)
			setRange(null)
		}
	}
	// Pause belongs to the view it was made in: a change of part, time, search or level drops it.
	const viewKey = [every ? 'all' : (chosen?.id ?? ''), time, range?.from, range?.to, query, level].join('|')
	const [frozenAt, setFrozen] = useState<{ key: string; rows: Row[] } | null>(null)
	const frozen = frozenAt?.key === viewKey ? frozenAt.rows : null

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
		// Live reads the last minutes once and then follows the stream (useLiveLines), which keeps
		// going while paused, to count the lines that came since ("3 new"). Without streams it reads again.
		refetchInterval: live && !canStream() ? LIVE_EVERY_MS : false,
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

	// The last lines of copies that stopped, kept by the control server for 7 days (#960).
	// Asked for the time searched (#1786); Live has no end and reads it again as it runs. Live's
	// start is pinned to when Live began, so a page read again does not move it and drop older stops.
	const to0 = page.data?.to
	const [liveStart, setLiveStart] = useState<string | null>(null)
	useEffect(() => {
		setLiveStart(live ? new Date(Date.now() - LIVE_MS).toISOString() : null)
	}, [live])
	const from0 = live ? (liveStart ?? page.data?.from) : page.data?.from
	// Live reads this every few times its own interval: the answer is not cheap (secrets are opened
	// for each part), and a stop shows within 20 s.
	const stoppedQ = useQuery({
		...stoppedCopiesQuery(w.id, project.id, env?.name ?? '', { from: from0, to: live ? undefined : to0 }),
		enabled: !!env && !!from0,
		refetchInterval: live ? LIVE_EVERY_MS * 5 : false,
		// The last answer stays on screen while the next is read, for the same app and environment.
		placeholderData: stoppedPlaceholder(project.id, env?.name ?? ''),
	})
	const kept = useCallback(
		(found: Row[], serviceId?: string): Row[] =>
			from0 && to0
				? [
						...withStopped(
							found,
							stoppedQ.data?.copies ?? [],
							{ from: from0, to: live ? undefined : to0, text: query, serviceId },
							(l, c) => ({
								...l,
								part: byName(c.serviceId),
								partId: c.serviceId,
							}),
						),
						// A line from Stackstead where each copy stopped, whatever the text searched:
						// a stop is what explains the lines around it (#1785).
						...stopMarks(stoppedQ.data?.copies ?? [], stoppedQ.data?.deaths ?? [], {
							from: from0,
							to: live ? undefined : to0,
							serviceId,
						}).map((m) => ({ ...m, part: byName(m.serviceId), partId: m.serviceId })),
					]
				: [],
		[from0, to0, live, stoppedQ.data, query, byName],
	)
	const streamed = useLiveLines(
		w.id,
		every ? services : chosen ? [chosen] : [],
		live && !!env && !(!every && neverRan),
		`${scopeKey}|${env?.name ?? ''}|${live}`,
	)
	const all: Row[] = useMemo(() => {
		const base = kept(page.data?.lines ?? [], every ? undefined : chosen?.id)
		if (!live || streamed.length === 0) return base.sort(byTime)
		// The stream starts with the part's last lines, which the first read may hold already,
		// and sends them again each time it reconnects: a set, so each shows once. (Two lines a
		// part wrote at the same instant with the same words show once here, as there is
		// nothing else to tell them apart by; #1909 counts them on the rail.)
		const seen = new Set(base.map((r) => `${r.partId}|${r.at}|${r.text}`))
		const q = query.toLowerCase()
		const more = streamed.filter((r) => {
			const k = `${r.partId}|${r.at}|${r.text}`
			if (seen.has(k) || (q && !r.text.toLowerCase().includes(q))) return false
			seen.add(k)
			return true
		})
		return [...base, ...more].sort(byTime)
	}, [page.data, kept, every, chosen?.id, live, streamed, query])
	const source = frozen ?? all
	const shown = useMemo(() => {
		const f = source.filter((r) => level === 'all' || levelOf(r) === level)
		const last = f.slice(-limit)
		return newest ? [...last].reverse() : last
	}, [source, level, limit, newest])

	const buckets: LogBucket[] = page.data?.buckets ?? []
	const counted: LogCountByPart[] = every ? (page.data?.counts ?? []) : (countsQ.data?.counts ?? [])
	const missing: MissingServer[] = page.data?.missing ?? []
	// Lines only the control server kept (a stopped copy's) count on the rail too.
	const keptOnly = useMemo(() => {
		// Counted, as the list does: a second identical kept line the search did not find
		// counts too (#1909).
		const found = countBy(page.data?.lines ?? [], (l) => `${l.at}|${l.text}`)
		const q = query.toLowerCase()
		// A stop line shows whatever the text searched, but is no match unless it holds the text (#1786).
		return kept([], undefined).filter((r) => {
			const k = `${r.at}|${r.text}`
			const n = found.get(k) ?? 0
			if (n > 0) {
				found.set(k, n - 1)
				return false
			}
			return r.stream !== 'stackstead' || !q || r.text.toLowerCase().includes(q)
		})
	}, [kept, page.data?.lines, query])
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
		all: source.length,
		error: source.filter((r) => r.level === 'error').length,
		warn: source.filter((r) => r.level === 'warn').length,
		info: source.filter((r) => levelOf(r) === 'info').length,
	}

	const choose = (v: string) => onPart(v === EVERY_PART ? EVERY_PART : byName(v))

	const submit = (e: FormEvent) => {
		e.preventDefault()
		setQuery(text.trim())
	}

	const linkOf = (r: Row) => {
		const u = new URL(href, window.location.origin)
		u.searchParams.set('part', every ? EVERY_PART : (chosen?.name ?? EVERY_PART))
		u.searchParams.set(AT_PARAM, r.at)
		return u.toString()
	}
	const rows = shown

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
	const exportRows = () => (newest ? [...rows].reverse() : rows)
	const asText = () => logsAsText(exportRows(), partName)
	const fresh = frozen ? Math.max(0, all.length - frozen.length) : 0
	const firstWithErrors = services.find((s) => partCount(s.id).err > 0)

	const read = !!page.data || neverRan
	const search = { query, level, part: chosen?.name ?? EVERY_PART }
	const plain = !query && level === 'all' && every
	const counts = (n: number, err = 0) =>
		read ? ` (${n}${err ? `, ${err} ${err === 1 ? 'error' : 'errors'}` : ''})` : ''
	const near = (r: Row) => {
		const mine = all.filter((x) => x.partId === r.partId)
		const i = mine.findIndex((x) => x.at === r.at && x.text === r.text)
		return mine.slice(Math.max(0, i - 5), i + 6)
	}
	const explain = (label: string, question: string, serviceId?: string, at?: string) =>
		assistant?.shortcut(
			{
				label,
				context: {
					kind: 'explain',
					serviceId,
					from: at ? new Date(Date.parse(at) - EITHER_SIDE_MS).toISOString() : page.data?.from,
					to: at ? new Date(Date.parse(at) + EITHER_SIDE_MS).toISOString() : page.data?.to,
				},
			},
			question,
		)

	return (
		<Panel
			title={<>Logs {read && (rows.length > 0 || missing.length === 0) && <Amount>{rows.length}</Amount>}</>}
			label="Logs"
			v7="logs"
			className="overflow-hidden"
			action={
				<div className="flex flex-wrap items-center gap-2">
					{assistant && (
						<button
							type="button"
							data-v7="btn-ask"
							className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')}
							onClick={() =>
								explain(
									`${chosen?.name ?? project.name} logs`,
									'What do these lines say is wrong?',
									(chosen ?? firstWithErrors)?.id,
								)
							}
						>
							<Glyph name="sparkle" size="sm" />
							Ask about these
						</button>
					)}
					{live && (
						<button
							type="button"
							data-v7="btn-pause"
							className={buttonVariants({ variant: 'outline', size: 'sm' })}
							onClick={() => setFrozen(frozen ? null : { key: viewKey, rows: all })}
						>
							<Glyph name={frozen ? 'play' : 'pause'} size="sm" />
							{frozen ? 'Resume' : 'Pause'}
							{frozen && fresh > 0 && (
								<span className="inline-flex h-5 items-center rounded-pill bg-brand-soft px-1.75 text-tag font-medium text-brand">
									{fresh} new
								</span>
							)}
						</button>
					)}
					<DropdownMenu>
						<DropdownMenuTrigger
							render={
								<Button
									size="icon"
									variant="ghost"
									aria-label="Copy or download"
									data-tip="Copy or download"
								/>
							}
						>
							<Glyph name="download" />
						</DropdownMenuTrigger>
						<DropdownMenuContent align="end" className="w-56">
							<DropdownMenuItem onClick={() => copy(asText())}>Copy the lines shown</DropdownMenuItem>
							<DropdownMenuItem
								onClick={() =>
									download(`${project.slug ?? project.id}-logs-${today()}.log`, asText(), 'text/plain')
								}
							>
								Download as text (.log)
							</DropdownMenuItem>
							<DropdownMenuItem
								onClick={() =>
									download(
										`${project.slug ?? project.id}-logs-${today()}.csv`,
										toCsv(exportRows().map((r) => ({ ...r, part: partName(r) }))),
										'text/csv',
									)
								}
							>
								Download as a table (.csv)
							</DropdownMenuItem>
						</DropdownMenuContent>
					</DropdownMenu>
				</div>
			}
		>
			<form
				onSubmit={submit}
				data-v7="log-filters"
				className="flex flex-wrap items-center gap-2.25 px-5.5 pb-3.75 @max-dash-m/page:px-4"
			>
				<label className="relative block min-w-0 flex-1 basis-55 @max-stage-s:basis-full">
					<Glyph
						name="search"
						size="sm"
						className="pointer-events-none absolute top-1/2 left-2.75 -translate-y-1/2 text-ink-3"
					/>
					<input
						type="search"
						aria-label="Search logs"
						placeholder="Search logs, then Enter"
						value={text}
						onChange={(e) => {
							setText(e.target.value)
							if (!e.target.value) setQuery('')
						}}
						className="h-9 w-full rounded-lg bg-surface pr-2.75 pl-8.5 text-ink shadow-edge transition-edge outline-none placeholder:text-ink-3 focus:shadow-focus"
					/>
				</label>
				<select
					aria-label="When"
					value={time}
					onChange={(e) => widen(e.target.value as Exclude<Time, 'range'>)}
					className={SELECT}
				>
					{TIMES.filter(([v]) => v !== 'range').map(([v, l]) => (
						<option key={v} value={v}>
							{l}
						</option>
					))}
					{time === 'range' && <option value="range">A chosen time</option>}
				</select>
				<select
					aria-label="Part"
					value={chosen?.id ?? EVERY_PART}
					onChange={(e) => choose(e.target.value)}
					className={SELECT}
				>
					<option value={EVERY_PART}>All parts{counts(totals.n, totals.err)}</option>
					{services.map((s) => {
						const c = partCount(s.id)
						return (
							<option key={s.id} value={s.id}>
								{s.name}
								{counts(c.n, c.err)}
							</option>
						)
					})}
				</select>
				<select
					aria-label="Level"
					value={level}
					onChange={(e) => setLevel(e.target.value as Level)}
					className={SELECT}
				>
					{LEVELS.map(([v, l]) => (
						<option key={v} value={v}>
							{l}
							{counts(levels[v])}
						</option>
					))}
				</select>
				<button
					type="button"
					disabled={plain}
					data-tip={plain ? 'Search or choose a part or level first' : 'Keep this search in this browser'}
					className={buttonVariants({ variant: 'outline', size: 'sm' })}
					onClick={() => saved.add(search)}
				>
					<Glyph name="star" size="sm" />
					Save search
				</button>
				<button
					type="button"
					className="text-ui font-jump text-brand hover:text-brand-2 hover:underline"
					onClick={() => {
						setText('')
						setQuery('')
						setLevel('all')
						if (!every) choose(EVERY_PART)
						if (time === 'range') widen()
					}}
				>
					Clear
				</button>
			</form>
			{saved.list.length > 0 && (
				<ul
					aria-label="Saved searches"
					className="flex flex-wrap gap-2.25 px-5.5 pb-3 text-fine @max-dash-m/page:px-4"
				>
					{saved.list.map((x) => {
						const words =
							[
								x.query,
								x.part === EVERY_PART ? '' : x.part,
								x.level === 'all' ? '' : LEVELS.find(([v]) => v === x.level)?.[1],
							]
								.filter(Boolean)
								.join(' · ') || 'All lines'
						return (
							<li
								key={`${x.query}|${x.part}|${x.level}`}
								className="flex max-w-full items-center gap-2 rounded-7 bg-fill px-2.25 py-1.25"
							>
								<button
									type="button"
									className="flex min-w-0 items-center gap-1.5 text-left wrap-anywhere text-ink-2 hover:text-ink"
									onClick={() => {
										setText(x.query)
										setQuery(x.query)
										setLevel(LEVELS.some(([v]) => v === x.level) ? (x.level as Level) : 'all')
										onPart(x.part)
									}}
								>
									<Glyph name="star" size="sm" />
									{words}
								</button>
								<button
									type="button"
									aria-label={`Remove the saved search ${words}`}
									className="text-ink-3 hover:text-ink"
									onClick={() => saved.remove(x)}
								>
									<Glyph name="x" size="sm" />
								</button>
							</li>
						)
					})}
				</ul>
			)}
			{time === 'range' && range && (
				<div
					data-v7="log-window"
					className="flex flex-wrap items-center justify-between gap-2 bg-brand-soft px-5.5 py-2 text-fine @max-dash-m/page:px-4"
				>
					<span>
						{when(range.from)} to {hhmm(range.to)}
					</span>
					<button
						type="button"
						className="font-jump text-brand hover:text-brand-2 hover:underline"
						onClick={() => widen()}
					>
						Full range
					</button>
				</div>
			)}
			{!live && buckets.length > 0 && (
				// The chart keeps its own edges on Stackstead's own logs; here it lines up with the panel's.
				<div className="px-2 @max-dash-m/page:px-0.5">
					<LogChart buckets={buckets} to={page.data?.to} onPick={(from, to) => narrow({ from, to })} />
				</div>
			)}
			{neverRan && chosen && (
				<div className="border-t border-line px-5.5 pt-3 @max-dash-m/page:px-4">
					<FailedDeployOutput s={chosen} />
				</div>
			)}
			<div
				role="log"
				aria-label="Lines"
				data-v7="stream"
				// The lines scroll by themselves, so a keyboard must be able to reach them.
				// biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region needs a tab stop.
				tabIndex={0}
				className="scroll-thin max-h-console overflow-auto bg-console py-2.5 font-mono text-fine leading-relaxed text-console-ink"
			>
				{unknown && (
					<p className={QUIET} role="status">
						This app has no part called {part}, so every part is shown.
					</p>
				)}
				{missing.map((m) => (
					<p key={m.serverId} className={cn(QUIET, 'text-console-warn')} role="status">
						{m.name || 'A server'} is not connected; its lines are not here
					</p>
				))}
				{page.isError && !neverRan && (
					<p className={QUIET}>The lines could not be read. Try again in a moment.</p>
				)}
				{rows.length === 0 && (neverRan || (!page.isError && missing.length === 0)) && (
					<p data-v7="log-none" className={QUIET}>
						{neverRan
							? `${chosen?.name ?? 'This part'} has not been deployed yet, so it has written nothing.`
							: page.isPending
								? 'Reading the lines…'
								: live
									? 'No output yet. New lines appear here as they are written.'
									: !query && level === 'all' && time !== 'range'
										? 'Nothing was written in this time.'
										: 'No matching lines. Clear the filters or choose another time.'}
					</p>
				)}
				{rows.map((r, i) => (
					<Fragment key={keys[i]}>
						{manyDays && times && (i === 0 || dayOf(rows[i - 1].at) !== dayOf(r.at)) && (
							<div className="px-5.5 pt-2 pb-0.5 font-sans text-tag text-console-mute @max-dash-m/page:px-4">
								{dayOf(r.at)}
							</div>
						)}
						{r.copy && rows[i - 1]?.copy !== r.copy && (
							<div
								data-v7="log-sep"
								className="mt-2 mb-1 flex items-center gap-2 bg-console-hover px-5.5 py-1.5 font-sans text-fine font-medium @max-dash-m/page:px-4"
							>
								<Glyph name="clock" className="size-3.25 shrink-0" />
								{bannerText(r.copy, r.part || r.copy.part)}
							</div>
						)}
						<Line r={r} who={partName(r)} times={times} wrap={wrap} onOpen={() => setContext(r)} />
					</Fragment>
				))}
			</div>
			<LogFoot
				count={rows.length}
				limit={limit}
				setLimit={setLimit}
				newest={newest}
				setNewest={setNewest}
				wrap={wrap}
				setWrap={setWrap}
				times={times}
				setTimes={setTimes}
				className="px-5.5 @max-dash-m/page:px-4"
			/>
			<p className="border-t border-line px-5.5 py-3 text-fine text-ink-3 @max-dash-m/page:px-4">
				Secrets show as •••• here. Lines of a copy that stopped stay 7 days. Times are in {tzOffset()}.
			</p>
			<LogContext
				ws={w.id}
				part={context?.part ?? ''}
				partId={context?.partId ?? ''}
				line={context}
				near={context ? near(context) : []}
				link={context ? linkOf(context) : ''}
				onAsk={
					assistant && context
						? () => {
								const r = context
								setContext(null)
								explain(`${r.part} log line`, `Why did ${r.part} write this: ${r.text}`, r.partId, r.at)
							}
						: undefined
				}
				onClose={() => setContext(null)}
			/>
		</Panel>
	)
}

/** A quiet line in the console, in place of the log. */
const QUIET = 'px-5.5 py-2.5 font-sans text-console-mute @max-dash-m/page:px-4'

/** One line (redesign/v10 .log81): its time, part, level and words. Pressing it opens its context, by
 * the arrow for a keyboard; choosing some of its words with the pointer does not. */
function Line({
	r,
	who,
	times,
	wrap,
	onOpen,
}: {
	r: Row
	who: string
	times: boolean
	wrap: boolean
	onOpen: () => void
}) {
	const level = levelOf(r)
	return (
		// biome-ignore lint/a11y/noStaticElementInteractions: the arrow button is the way in for a keyboard.
		// biome-ignore lint/a11y/useKeyWithClickEvents: as above.
		<div
			data-v7={r.copy ? 'log-line-old' : `log-line-${level}`}
			onClick={() => !window.getSelection()?.toString() && onOpen()}
			className={cn(
				'grid cursor-pointer items-baseline gap-3 px-5.5 py-1.75 hover:bg-console-hover @max-dash-m/page:px-4 @max-stage:gap-x-2.5 @max-stage:gap-y-1',
				times
					? 'grid-cols-line @max-stage:grid-cols-line-m @max-stage-s:grid-cols-line-s'
					: 'grid-cols-line-bare @max-stage:grid-cols-line-s',
				level === 'error' && 'bg-console-err-soft text-console-err',
				level === 'warn' && 'text-console-warn',
				r.copy && 'shadow-log-old',
			)}
		>
			{times && (
				<time
					dateTime={r.at}
					data-tip={`${dayOf(r.at)}, ${clock(r.at)}`}
					className="text-console-mute tabular-nums @max-stage-s:col-span-full"
				>
					{clock(r.at)}
				</time>
			)}
			<b className="truncate font-normal text-console-part">{who}</b>
			<em
				className={cn(
					'font-sans text-tag font-medium uppercase not-italic',
					level === 'info' && 'text-console-mute',
				)}
			>
				{level}
			</em>
			<span
				data-v7="log-words"
				className={cn(
					'min-w-0 @max-stage:col-span-full @max-stage:row-start-2',
					times && '@max-stage-s:row-start-3',
					wrap ? 'wrap-anywhere whitespace-pre-wrap' : 'truncate whitespace-pre',
				)}
			>
				{r.text}
			</span>
			<button
				type="button"
				aria-label={`Lines around ${clock(r.at)} in ${who}`}
				className="self-start text-console-mute hover:text-console-ink"
				onClick={(e) => {
					e.stopPropagation()
					onOpen()
				}}
			>
				<Glyph name="right" size="sm" />
			</button>
		</div>
	)
}

/** How many times each key occurs in rows. */
function countBy<T>(rows: T[], key: (r: T) => string): Map<string, number> {
	const out = new Map<string, number>()
	for (const r of rows) {
		const k = key(r)
		out.set(k, (out.get(k) ?? 0) + 1)
	}
	return out
}
