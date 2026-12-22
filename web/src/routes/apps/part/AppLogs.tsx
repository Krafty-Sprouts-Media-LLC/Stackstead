// An app's Logs, V7 (redesign/v7/views/logs7.js, .l7-* in redesign/v7/app.css; #1039).
// The content is logs-2's (#904): one stream, the part a filter, lines of a gone
// copy kept and marked, lines around one, copy, download, ask. V7's layout: one
// rail of filters with counts (when, parts, level) beside a panel of lines that
// fills the screen's height and scrolls inside itself; error and warning are a
// mark on the line. Output is masked on the control server.
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { type FormEvent, Fragment, useCallback, useEffect, useMemo, useState } from 'react'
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
	Facet,
	LIVE_EVERY_MS,
	LIVE_MS,
	LogChart,
	LogFind,
	LogFoot,
	LogRow,
	logsAsText,
	SPAN_MS,
	TIMES,
	type Time,
	toCsv,
	today,
	tzOffset,
} from '@/components/logs7'
import { EVERY_PART } from '@/components/part-pick'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { FailedDeployOutput } from '@/routes/apps/part/Logs'
import { bannerText, stopMarks, withStopped } from '@/routes/apps/part/stopped'
import { canStream, type LogLine, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

type Level = 'all' | 'error' | 'warn'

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

	// Around: the lines before and after one line, from the same part.
	const aroundQ = useQuery({
		queryKey: ['app-logs-around', w.id, around?.partId, around?.cursor],
		enabled: !!around,
		queryFn: () => logsAround(w.id, around?.partId ?? '', around?.cursor ?? ''),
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
		const f = source.filter((r) => level === 'all' || r.level === level)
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
	const asText = () => logsAsText(exportRows(), partName)
	const fresh = frozen ? Math.max(0, all.length - frozen.length) : 0
	const hueFor = (id: string) => {
		const s = services.find((x) => x.id === id)
		return s ? hueOf(s, apps) : 'bg-ink-3'
	}
	const firstWithErrors = services.find((s) => partCount(s.id).err > 0)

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
					className="h-8.5 w-full rounded-9 bg-surface px-2.75 text-ink shadow-edge transition-input outline-none focus:shadow-focus"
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
				className="flex h-logs min-h-130 min-w-0 flex-col overflow-hidden rounded-16 bg-surface shadow-line"
			>
				<div
					data-v7="l7-top"
					className="flex flex-wrap items-center gap-1.5 border-b border-line px-3 py-2.5"
				>
					<LogFind text={text} setText={setText} onSubmit={submit} />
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
								<span className="inline-flex h-5 items-center gap-1 rounded-pill bg-brand-soft px-1.75 text-tag font-medium text-brand">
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
					<LogChart
						buckets={buckets}
						to={page.data?.to}
						onPick={(from, to) => {
							setTime('range')
							setRange({ from, to })
						}}
					/>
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
								<LogRow
									at={r.at}
									level={r.level}
									text={r.text}
									cursor={r.cursor}
									who={partName(r)}
									dot={hueFor(r.partId)}
									times={times}
									wrap={wrap}
									old={!!r.copy}
									hit={isHit}
									aroundTip="The lines just before and after, from the same part"
									onAround={() =>
										setAround({
											key: viewKey,
											cursor: r.cursor ?? '',
											part: r.part,
											partId: r.partId,
											at: r.at,
										})
									}
									onLink={() => linkTo(r)}
								/>
							</Fragment>
						)
					})}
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
				/>
			</section>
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
