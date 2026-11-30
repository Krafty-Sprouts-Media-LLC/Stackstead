// An app's Logs, second version (redesign/v6/views/logs2.js; #904). One layout for
// every view: the part is a filter (Every part, or one part, databases too), never
// a different page. Time: Live (refreshes every few seconds), the last hour, the
// last 24 hours, the last 7 days, or a range picked from the chart. One stream
// with Time, Part, Level and Message; Around shows the lines before and after a
// line of the same part; Link copies the address of one line. Copy and download
// (.log, .csv) take the lines shown. Output is masked on the control server.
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
import { copy } from '@/components/copy'
import { EVERY_PART, PartPick, type PickPart } from '@/components/part-pick'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { FailedDeployOutput } from '@/routes/apps/part/Logs'
import { MatchesChart } from '@/routes/apps/part/Search'
import { bannerText, withStopped } from '@/routes/apps/part/stopped'
import { useCurrentWorkspace } from '@/workspace'

/** The time choices, as the drawing has them. Live is one of them. */
const TIMES: [value: Time, label: string][] = [
	['live', 'Live'],
	['1h', 'The last hour'],
	['24h', 'The last 24 hours'],
	['7d', 'The last 7 days'],
	['range', 'A picked range'],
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

const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour12: false })
/** The day of a line, in words: "Nov 29". Shown once, where the day changes. */
const dayOf = (iso: string) => new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })

/** The dot colours of the parts, in the order the parts are listed. */
const DOTS = ['bg-brand', 'bg-ok', 'bg-warn', 'bg-err', 'bg-ink-3', 'bg-ink-2']

/** A file name's date: 2026-11-29. */
const today = () => new Date().toISOString().slice(0, 10)

/** The error and warning totals of the lines shown, for the level chips. */
function levelCounts(rows: Row[]) {
	let error = 0
	let warn = 0
	for (const r of rows) {
		if (r.level === 'error') error++
		else if (r.level === 'warn') warn++
	}
	return { error, warn }
}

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
	const addr = useRouterState({
		select: (r) => {
			const s = r.location.search as Record<string, unknown>
			return typeof s[AT_PARAM] === 'string' && !Number.isNaN(Date.parse(s[AT_PARAM]))
				? s[AT_PARAM]
				: undefined
		},
	})

	const services: ServiceSummary[] = useMemo(() => env?.services ?? [], [env?.services])
	const pick: PickPart[] = services.map((s) => ({ id: s.id, name: s.name, runsCode: s.kind !== 'database' }))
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
	// Long lines wrap by default, so an error's end is readable without a sideways scroll; Wrap: off keeps one line each.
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
		refetchInterval: live && !frozen ? LIVE_EVERY_MS : false,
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

	// The errors of every part stay on screen when one part is picked (the drawing keeps the row).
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
	const all: Row[] = useMemo(() => {
		const found = page.data?.lines ?? []
		const kept = page.data
			? withStopped(
					found,
					stoppedQ.data ?? [],
					{ from: page.data.from, to: page.data.to, text: query, serviceId: every ? undefined : chosen?.id },
					(l, c) => ({ ...l, part: byName(c.serviceId), partId: c.serviceId }),
				)
			: []
		return kept.sort(byTime)
	}, [page.data, stoppedQ.data, query, every, chosen?.id, byName])
	const source = frozen ?? all
	const counts = levelCounts(source)
	const shown = useMemo(() => {
		const f = source.filter((r) => level === 'all' || r.level === level)
		const last = f.slice(-limit)
		return newest ? [...last].reverse() : last
	}, [source, level, limit, newest])

	const buckets: LogBucket[] = page.data?.buckets ?? []
	const counted: LogCountByPart[] = every ? (page.data?.counts ?? []) : (countsQ.data?.counts ?? [])
	const missing: MissingServer[] = page.data?.missing ?? []

	const choose = (v: string) => {
		const u = new URL(href, 'http://x')
		u.searchParams.set('part', v === EVERY_PART ? 'all' : (byName(v) ?? v))
		navigate({ href: `${u.pathname}${u.search}` })
	}

	const submit = (e: FormEvent) => {
		e.preventDefault()
		setQuery(text.trim())
	}

	const errorCounts = Object.fromEntries(
		counted.filter((c) => c.errors > 0).map((c) => [c.serviceId, c.errors]),
	)
	const errorsOf = (id: string) => counted.find((c) => c.serviceId === id)?.errors ?? 0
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
	const many = counted.length > 5
	const withErrors = counted.filter((c) => c.errors > 0)
	const quiet = counted.length - withErrors.length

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

	const partName = (r: Row) => (every ? r.part : (chosen?.name ?? ''))
	const exportRows = () => (around ? rows : shown)

	return (
		<div>
			<div className="mb-3 flex flex-wrap items-center gap-2">
				<PartPick
					label="Part"
					parts={pick}
					value={every ? EVERY_PART : (chosen?.id ?? '')}
					onChange={(v) => choose(v)}
					counts={errorCounts}
				/>
				<select
					aria-label="When"
					value={time}
					onChange={(e) => {
						setTime(e.target.value as Time)
						setRange(null)
					}}
					className="h-8 rounded-lg border border-line bg-surface px-2 text-ui"
				>
					{TIMES.map(([v, l]) => (
						<option key={v} value={v}>
							{l}
						</option>
					))}
				</select>
				<form onSubmit={submit} className="min-w-0 flex-1">
					<Input
						value={text}
						onChange={(e) => setText(e.target.value)}
						placeholder="Find text, as it is written, then Enter"
						aria-label="Find text"
						className="h-8 w-full min-w-44 text-ui"
					/>
				</form>
			</div>

			{unknown && (
				<p className="mb-2 text-ui text-warn-ink" role="status">
					This app has no part called {part}, so every part is shown.
				</p>
			)}

			<fieldset className="m-0 mb-3 flex flex-wrap gap-1.5 border-0 p-0">
				<legend className="sr-only">Level</legend>
				{(
					[
						['all', 'All', source.length],
						['error', 'Errors', counts.error],
						['warn', 'Warnings', counts.warn],
					] as [Level, string, number][]
				).map(([v, label, n]) => (
					<button
						key={v}
						type="button"
						aria-pressed={level === v}
						onClick={() => setLevel(v)}
						className={cn(
							'inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-note',
							level === v ? 'bg-ink text-bg' : 'bg-sunken text-ink-2 hover:text-ink',
						)}
					>
						{label} <b className="font-semibold">{n}</b>
					</button>
				))}
			</fieldset>

			{!live && buckets.length > 0 && (
				<MatchesChart
					buckets={buckets}
					rangeTo={range?.to ?? new Date().toISOString()}
					label="Lines over the chosen time, red where most are errors. Click a bar to see only its minutes."
					onPick={(from, to) => {
						setTime('range')
						setRange({ from, to })
					}}
				/>
			)}

			{counted.length > 0 && (
				<div className="mb-3 flex flex-wrap gap-x-4 gap-y-1.5 text-note">
					{services
						.map((s) => ({ ...s, n: errorsOf(s.id) }))
						.filter((s) => !many || s.n > 0)
						.map((s) => {
							const n = s.n
							return (
								<button
									key={s.id}
									type="button"
									onClick={() => choose(s.id)}
									className="text-ink-2 hover:text-ink"
								>
									<span
										className={cn(
											'mr-1.5 inline-block size-1.75 rounded-full',
											s.kind === 'database' ? 'bg-ink-3' : 'bg-brand',
										)}
									/>
									{s.name}:{' '}
									{n ? (
										<b className="font-semibold text-err-ink">
											{n} error{n === 1 ? '' : 's'}
										</b>
									) : (
										'no errors'
									)}
								</button>
							)
						})}
					{many && (
						<span className="text-ink-3">
							{withErrors.length ? `The other ${quiet}: no errors` : `All ${quiet} parts: no errors`}
						</span>
					)}
				</div>
			)}

			{missing.map((m) => (
				<p key={m.serverId} className="mb-2 text-ui text-warn-ink" role="status">
					{m.name || 'A server'} is not connected; its lines are not here
				</p>
			))}

			<div className="mb-2 flex flex-wrap items-center justify-between gap-2">
				<div className="flex flex-wrap items-center gap-2">
					<select
						aria-label="How many lines"
						value={limit}
						onChange={(e) => setLimit(Number(e.target.value))}
						className="h-7.5 rounded-lg border border-line bg-surface px-2 text-note"
					>
						{LINE_CHOICES.map((n) => (
							<option key={n} value={n}>
								{n.toLocaleString()} lines
							</option>
						))}
					</select>
					<Button
						type="button"
						variant="ghost"
						size="sm"
						aria-pressed={newest}
						onClick={() => setNewest((v) => !v)}
					>
						{newest ? 'Newest first' : 'Oldest first'}
					</Button>
					<Button
						type="button"
						variant="ghost"
						size="sm"
						aria-pressed={wrap}
						onClick={() => setWrap((v) => !v)}
					>
						{wrap ? 'Wrap: on' : 'Wrap: off'}
					</Button>
					<Button
						type="button"
						variant="ghost"
						size="sm"
						aria-pressed={times}
						onClick={() => setTimes((v) => !v)}
					>
						{times ? 'Times: on' : 'Times: off'}
					</Button>
				</div>
				<div className="flex flex-wrap items-center gap-2">
					{live && (
						<Button
							type="button"
							variant="ghost"
							size="sm"
							onClick={() => setFrozen(frozen ? null : { key: viewKey, rows: all })}
						>
							{frozen
								? `Follow${all.length > frozen.length ? ` · ${all.length - frozen.length} new` : ''}`
								: 'Pause'}
						</Button>
					)}
					<Button
						type="button"
						variant="ghost"
						size="sm"
						onClick={() =>
							copy(
								exportRows()
									.map((r) => `${r.at} ${partName(r)} ${r.level ?? ''} ${r.text}`)
									.join('\n'),
							)
						}
					>
						Copy
					</Button>
					<Button
						type="button"
						variant="ghost"
						size="sm"
						onClick={() =>
							download(
								`${project.slug}-logs-${today()}.log`,
								exportRows()
									.map((r) => `${r.at} ${partName(r)} ${r.level ?? ''} ${r.text}`)
									.join('\n'),
								'text/plain',
							)
						}
					>
						Download .log
					</Button>
					<Button
						type="button"
						variant="ghost"
						size="sm"
						onClick={() =>
							download(
								`${project.slug}-logs-${today()}.csv`,
								toCsv(exportRows().map((r) => ({ ...r, part: partName(r) }))),
								'text/csv',
							)
						}
					>
						Download .csv
					</Button>
				</div>
			</div>

			{!every && chosen && <FailedDeployOutput s={chosen} />}

			<div className={'overflow-hidden rounded-xl bg-term text-term-ink'}>
				{around && (
					<div className="flex items-center justify-between gap-3 bg-term-ink/10 px-3 py-2 font-sans text-note">
						<span>
							Lines around {clock(around.at)} in {around.part}
						</span>
						<button type="button" className="text-term-part hover:underline" onClick={() => setAround(null)}>
							Back to all lines
						</button>
					</div>
				)}
				<div
					className="scroll-thin h-130 overflow-y-auto py-2 font-mono text-note leading-5"
					role="log"
					aria-label="Lines"
				>
					{page.isError && (
						<p className="px-3 py-6 font-sans text-ui">The lines could not be read. Try again in a moment.</p>
					)}
					{around && aroundQ.isError && (
						<p className="px-3 py-6 font-sans text-ui">The lines around it could not be read. Try again.</p>
					)}
					{around && aroundQ.isPending && (
						<p className="px-3 py-6 font-sans text-ui opacity-60">Reading the lines around it…</p>
					)}
					{rows.length === 0 && !(around && (aroundQ.isError || aroundQ.isPending)) && (
						<p className="py-10 text-center font-sans text-ui opacity-60">
							{neverRan
								? `${chosen?.name ?? 'This part'} has not been deployed yet, so it has written nothing.`
								: page.isError
									? 'The lines could not be read. Try again in a moment.'
									: page.isPending
										? 'Reading the lines…'
										: live
											? 'No output yet. New lines appear here as they are written.'
											: 'No lines match.'}
						</p>
					)}
					{rows.map((r, i) => {
						const isHit = around?.cursor !== undefined && r.cursor === around.cursor
						// The day is said once, above the first line of each day.
						const newDay = times && (i === 0 || dayOf(rows[i - 1].at) !== dayOf(r.at))
						const dot =
							DOTS[
								Math.max(
									0,
									services.findIndex((x) => x.id === r.partId),
								) % DOTS.length
							]
						return (
							<Fragment key={keys[i]}>
								{newDay && <div className="px-3 py-0.75 font-sans text-tag opacity-55">{dayOf(r.at)}</div>}
								{r.copy && rows[i - 1]?.copy !== r.copy && (
									<div className="my-1 border-y border-term-ink/10 bg-term-err-soft px-3 py-1.5 font-sans text-note text-term-err">
										{bannerText(r.copy, r.part || r.copy.part)}
									</div>
								)}
								<div
									className={cn(
										'group flex flex-wrap gap-x-2.5 px-3 py-0.75',
										wrap ? 'whitespace-pre-wrap' : 'whitespace-pre',
										isHit && 'bg-term-ink/15',
										r.copy && 'border-l-2 border-err/55',
										r.level === 'error' && 'border-l-2 border-err',
										r.level === 'warn' && 'border-l-2 border-warn',
									)}
								>
									{times && <span className="shrink-0 opacity-55">{clock(r.at)}</span>}
									{every && (
										<span className="inline-flex w-24 shrink-0 items-center gap-1.5 truncate text-term-part md:w-28">
											<span className={cn('size-1.75 shrink-0 rounded-full', dot)} aria-hidden="true" />
											<span className="truncate">{r.part}</span>
										</span>
									)}
									{r.level && (
										<span
											className={cn(
												'hidden shrink-0 text-tag md:inline',
												r.level === 'error' ? 'text-err' : 'text-warn',
											)}
										>
											{r.level}
										</span>
									)}
									<span
										className={cn(
											'order-2 min-w-0 basis-full break-words md:order-none md:flex-1 md:basis-auto',
											r.stream === 'stderr' && 'text-warn',
										)}
									>
										{r.text}
									</span>
									{r.cursor && (
										<span className="flex shrink-0 gap-2 order-1 ml-auto font-sans text-tag group-focus-within:opacity-100 group-hover:opacity-100 md:order-none md:ml-0 md:opacity-0">
											<button
												type="button"
												onClick={() =>
													setAround({
														key: viewKey,
														cursor: r.cursor ?? '',
														part: r.part,
														partId: r.partId,
														at: r.at,
													})
												}
												className="hover:underline"
											>
												Around
											</button>
											<button type="button" onClick={() => linkTo(r)} className="hover:underline">
												Link
											</button>
										</span>
									)}
								</div>
							</Fragment>
						)
					})}
				</div>
			</div>
			<p className="mt-2 text-note text-ink-3">
				Times are in your time zone. Secret values are replaced with •••• before they leave the control
				server. Output is kept 14 days. The last lines of a copy that stopped or was replaced are kept 7 days
				by the control server, under a red edge.
			</p>
		</div>
	)
}
