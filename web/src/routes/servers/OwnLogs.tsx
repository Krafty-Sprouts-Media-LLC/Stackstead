// Stackstead's own log on a server's page (#880): the control server's on
// its Logs tab, each helper's on its server's Logs tab, so neither needs SSH.
// Placed by the V7 rules (#1039): the Logs V7 layout an app's Logs tab uses
// (redesign/v7/views/logs7.js), with When and Level on the rail and no parts,
// since one program writes these lines. Find, Live, Around, copy and
// download work as they do there. The level is chosen on the control server,
// so Errors finds every error in the range, not only the newest page's;
// a page holds at most 500 lines. Lines are masked on the control server.
import { useQuery } from '@tanstack/react-query'
import { type FormEvent, Fragment, useMemo, useState } from 'react'
import { type KeptLine, type OwnLogOf, ownLogAround, ownLogDownloaded, searchOwnLog } from '@/api/observe'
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
	SPAN_MS,
	TIMES,
	type Time,
	toCsv,
	today,
	tzOffset,
} from '@/components/logs7'
import { buttonVariants } from '@/components/ui/button'

type Level = 'all' | 'error' | 'warn'

/** How many lines: one page of the control server's search holds at most 500. */
const OWN_CHOICES = [100, 500]

/** Stackstead's own log: of says whose; who names the writer on each line. */
export function OwnLogs({ of, who, file }: { of: OwnLogOf; who: string; file: string }) {
	const [time, setTime] = useState<Time>('1h')
	const [range, setRange] = useState<{ from: string; to: string } | null>(null)
	const [text, setText] = useState('')
	const [query, setQuery] = useState('')
	const [level, setLevel] = useState<Level>('all')
	const [limit, setLimit] = useState(500)
	const [newest, setNewest] = useState(false)
	const [wrap, setWrap] = useState(true)
	const [times, setTimes] = useState(true)
	const viewKey = [time, range?.from, range?.to, query, level].join('|')
	const [frozenAt, setFrozen] = useState<{ key: string; rows: KeptLine[] } | null>(null)
	const [aroundAt, setAround] = useState<{ key: string; cursor: string; at: string } | null>(null)
	const frozen = frozenAt?.key === viewKey ? frozenAt.rows : null
	const around = aroundAt?.key === viewKey ? aroundAt : null
	const live = time === 'live'
	const ofKey = of.kind === 'control' ? ['control'] : [of.ws, of.server]

	const span = (): { from: string; to: string } => {
		const now = Date.now()
		if (time === 'range' && range) return range
		const ms = time === 'live' ? LIVE_MS : time === '1h' || time === 'range' ? SPAN_MS['1h'] : SPAN_MS[time]
		return { from: new Date(now - ms).toISOString(), to: new Date(now).toISOString() }
	}

	const page = useQuery({
		queryKey: ['own-logs', ...ofKey, time, range?.from, range?.to, query, level, limit],
		refetchInterval: live ? LIVE_EVERY_MS : false,
		retry: false,
		queryFn: async () => {
			const r = span()
			const p = await searchOwnLog(of, {
				...r,
				q: query,
				level: level === 'all' ? '' : level,
				limit,
			})
			return { ...r, lines: p.lines, buckets: p.buckets ?? [] }
		},
	})
	const aroundQ = useQuery({
		queryKey: ['own-logs-around', ...ofKey, around?.cursor],
		enabled: !!around,
		queryFn: () => ownLogAround(of, around?.cursor ?? ''),
	})

	const all = useMemo(() => [...(page.data?.lines ?? [])].sort(byTime), [page.data])
	const source = frozen ?? all
	const shown = useMemo(() => {
		const f = source.filter((r) => level === 'all' || r.level === level)
		const last = f.slice(-limit)
		return newest ? [...last].reverse() : last
	}, [source, level, limit, newest])
	// The chart counts every error in the range; without it (Live), the lines read.
	const buckets = page.data?.buckets ?? []
	const levels = {
		all: buckets.length ? buckets.reduce((n, b) => n + b.matches, 0) : source.length,
		error: buckets.length
			? buckets.reduce((n, b) => n + b.errors, 0)
			: source.filter((r) => r.level === 'error').length,
		warn: source.filter((r) => r.level === 'warn').length,
	}
	const rows: KeptLine[] = around && aroundQ.data ? [...aroundQ.data.lines].sort(byTime) : around ? [] : shown
	const keys = (() => {
		const seen = new Map<string, number>()
		return rows.map((r) => {
			const k = `${r.at}-${r.cursor ?? r.text}`
			const n = seen.get(k) ?? 0
			seen.set(k, n + 1)
			return n ? `${k}#${n}` : k
		})
	})()
	const manyDays = rows.length > 1 && dayOf(rows[0].at) !== dayOf(rows[rows.length - 1].at)
	const fresh = frozen ? Math.max(0, all.length - frozen.length) : 0
	const asText = () => rows.map((r) => `${r.at} ${who} ${r.level ?? ''} ${r.text}`).join('\n')

	const submit = (e: FormEvent) => {
		e.preventDefault()
		setQuery(text.trim())
	}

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
				<div data-v7="l7-fs2" className="grid gap-px max-logs:flex max-logs:flex-wrap max-logs:gap-1">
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
						n={levels.all}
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
					What Stackstead’s {who} itself wrote, kept 14 days. Times in your time zone ({tzOffset()}). Secrets
					are replaced with [hidden] before lines leave the control server.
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
								<span className="inline-flex h-5 items-center gap-1 rounded-6 bg-brand-soft px-1.75 text-tag font-medium text-brand">
									{fresh} new
								</span>
							)}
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
						onClick={() => {
							download(`${file}-log-${today()}.log`, asText(), 'text/plain')
							if (rows.length) void ownLogDownloaded(of, 'log', rows.length).catch(() => {})
						}}
					>
						<Glyph name="download" size="sm" />
						.log
					</button>
					<button
						type="button"
						data-v7="btn-csv"
						className={buttonVariants({ variant: 'ghost', size: 'sm' })}
						onClick={() => {
							download(
								`${file}-log-${today()}.csv`,
								toCsv(rows.map((r) => ({ ...r, part: who }))),
								'text/csv',
							)
							if (rows.length) void ownLogDownloaded(of, 'csv', rows.length).catch(() => {})
						}}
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
					{around && (
						<div
							data-v7="l7-ctx"
							className="sticky -top-1.5 z-1 flex justify-between gap-2.5 bg-log-ctx px-4 py-2 font-sans text-note leading-log-ctx"
						>
							<span>Lines around {clock(around.at)}</span>
							<button type="button" className="text-log-link hover:underline" onClick={() => setAround(null)}>
								Back to all lines
							</button>
						</div>
					)}
					{page.isError && (
						<p role="status" className="p-4 font-sans text-log-none">
							{page.error.message}
						</p>
					)}
					{around && aroundQ.isError && (
						<p className="p-4 font-sans text-log-none">The lines around it could not be read. Try again.</p>
					)}
					{around && aroundQ.isPending && (
						<p className="p-4 font-sans text-log-none">Reading the lines around it…</p>
					)}
					{rows.length === 0 && !page.isError && !(around && (aroundQ.isError || aroundQ.isPending)) && (
						<p data-v7="l7-none" className="p-4 font-sans text-log-none">
							{page.isPending
								? 'Reading the lines…'
								: live
									? 'Nothing written yet. New lines appear here as they are written.'
									: 'No lines match.'}
						</p>
					)}
					{rows.map((r, i) => {
						const newDay = manyDays && times && (i === 0 || dayOf(rows[i - 1].at) !== dayOf(r.at))
						return (
							<Fragment key={keys[i]}>
								{newDay && (
									<div className="px-4 pt-2 pb-0.5 font-sans text-tag text-log-time">{dayOf(r.at)}</div>
								)}
								<LogRow
									at={r.at}
									level={r.level}
									text={r.text}
									cursor={r.cursor}
									who={who}
									dot="bg-ink-3"
									times={times}
									wrap={wrap}
									hit={around?.cursor !== undefined && r.cursor === around.cursor}
									aroundTip="The lines just before and after"
									onAround={() => setAround({ key: viewKey, cursor: r.cursor ?? '', at: r.at })}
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
					choices={OWN_CHOICES}
				/>
			</section>
		</div>
	)
}
