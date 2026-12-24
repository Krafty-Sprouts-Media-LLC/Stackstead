// Stackstead's own log on a server's page (#880): the control server's on its Logs tab, each helper's on
// its server's Logs tab, so neither needs SSH. One panel, as v10 draws it (redesign/v10 operations.js
// ownLog10): its level, a search and a download in the heading, the lines on the dark console; with the
// time, Live and Pause, the lines over time and the foot an app's Logs has. A line opens its context at
// the side. The level is chosen on the control server, so Errors finds every error in the range, not
// only the newest page's; a page holds at most 500 lines. Lines are masked on the control server.
import { useQuery } from '@tanstack/react-query'
import { type FormEvent, Fragment, useMemo, useState } from 'react'
import { type KeptLine, type OwnLogOf, ownLogAround, ownLogDownloaded, searchOwnLog } from '@/api/observe'
import { copy } from '@/components/copy'
import { Glyph } from '@/components/glyph'
import { LogLine, QUIET } from '@/components/log-line'
import {
	byTime,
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
import { Seg } from '@/components/seg'
import { Button, buttonVariants } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { when } from '@/lib/format'
import { LogContext } from '@/routes/apps/part/LogContext'

type Level = 'all' | 'error' | 'warn'

/** How many lines: one page of the control server's search holds at most 500. */
const OWN_CHOICES = [100, 500]

/** Stackstead's own log: of says whose; who names its writer ("helper", "control server"). */
export function OwnLogs({ of, who, file }: { of: OwnLogOf; who: string; file: string }) {
	const [time, setTime] = useState<Time>('1h')
	const [range, setRange] = useState<{ from: string; to: string } | null>(null)
	// The time chosen before a bar narrowed it, to go back to.
	const [wide, setWide] = useState<Exclude<Time, 'range'>>('1h')
	const [text, setText] = useState('')
	const [query, setQuery] = useState('')
	const [level, setLevel] = useState<Level>('all')
	const [limit, setLimit] = useState(500)
	const [newest, setNewest] = useState(true)
	const [wrap, setWrap] = useState(true)
	const [times, setTimes] = useState(true)
	const viewKey = [time, range?.from, range?.to, query, level].join('|')
	const [frozenAt, setFrozen] = useState<{ key: string; rows: KeptLine[] } | null>(null)
	const [context, setContext] = useState<KeptLine | null>(null)
	const frozen = frozenAt?.key === viewKey ? frozenAt.rows : null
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

	const all = useMemo(() => [...(page.data?.lines ?? [])].sort(byTime), [page.data])
	const source = frozen ?? all
	const shown = useMemo(() => {
		const f = source.filter((r) => level === 'all' || r.level === level)
		const last = f.slice(-limit)
		return newest ? [...last].reverse() : last
	}, [source, level, limit, newest])
	// The chart counts every error in the range; without it (Live), the lines read. Only the view of
	// every level knows them all.
	const buckets = page.data?.buckets ?? []
	const errors = buckets.length
		? buckets.reduce((n, b) => n + b.errors, 0)
		: source.filter((r) => r.level === 'error').length
	const warnings = source.filter((r) => r.level === 'warn').length
	const said = [
		errors > 0 && `${errors} ${errors === 1 ? 'error' : 'errors'}`,
		warnings > 0 && `${warnings} ${warnings === 1 ? 'warning' : 'warnings'}`,
	].filter(Boolean)
	const rows: KeptLine[] = shown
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
	const exportRows = () => (newest ? [...rows].reverse() : rows)
	const asText = () => logsAsText(exportRows(), () => who)
	const save = (format: 'log' | 'csv') => {
		if (format === 'log') download(`${file}-log-${today()}.log`, asText(), 'text/plain')
		else
			download(
				`${file}-log-${today()}.csv`,
				toCsv(exportRows().map((r) => ({ ...r, part: who }))),
				'text/csv',
			)
		if (rows.length) void ownLogDownloaded(of, format, rows.length).catch(() => {})
	}
	const near = (r: KeptLine) => {
		const i = all.indexOf(r)
		return all.slice(Math.max(0, i - 5), i + 6)
	}
	const title = `${who.replace(/^./, (c) => c.toUpperCase())} log`

	const submit = (e: FormEvent) => {
		e.preventDefault()
		setQuery(text.trim())
	}

	return (
		<Panel
			title={
				<>
					{title} {page.data && <Amount>{rows.length}</Amount>}
				</>
			}
			label={title}
			match="own-log"
			className="overflow-hidden"
			action={
				<div className="flex min-w-0 flex-wrap items-center gap-2 @max-stage-s:w-full">
					<Seg
						small
						label="Level"
						value={level}
						onChange={setLevel}
						options={[
							['all', 'All'],
							['warn', 'Warnings'],
							['error', 'Errors'],
						]}
					/>
					<form
						onSubmit={submit}
						className="min-w-0 @max-stage-s:order-last @max-stage-s:flex-1 @max-stage-s:basis-30"
					>
						<input
							type="search"
							aria-label="Find in log"
							placeholder="Find in log, then Enter"
							value={text}
							onChange={(e) => {
								setText(e.target.value)
								if (!e.target.value) setQuery('')
							}}
							className="h-8 w-45 rounded-lg bg-surface px-2.75 text-ui text-ink shadow-edge transition-edge outline-none placeholder:text-ink-3 focus:shadow-focus @max-stage-s:w-full"
						/>
					</form>
					<select
						aria-label="When"
						value={time}
						onChange={(e) => {
							setTime(e.target.value as Time)
							setRange(null)
						}}
						className="h-8 min-w-0 @max-stage-s:flex-1 @max-stage-s:order-last @max-stage-s:basis-30 rounded-lg bg-surface px-2.25 text-ui text-ink shadow-edge transition-edge outline-none focus:shadow-focus"
					>
						{TIMES.filter(([v]) => v !== 'range').map(([v, l]) => (
							<option key={v} value={v}>
								{l}
							</option>
						))}
						{time === 'range' && <option value="range">A chosen time</option>}
					</select>
					{live && (
						<button
							type="button"
							data-match="btn-pause"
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
							<DropdownMenuItem onClick={() => copy(asText())}>
								<Glyph name="copy" />
								Copy the lines shown
							</DropdownMenuItem>
							<DropdownMenuItem onClick={() => save('log')}>
								<Glyph name="logs" />
								Download as text (.log)
							</DropdownMenuItem>
							<DropdownMenuItem onClick={() => save('csv')}>
								<Glyph name="list" />
								Download as a table (.csv)
							</DropdownMenuItem>
						</DropdownMenuContent>
					</DropdownMenu>
				</div>
			}
		>
			{time === 'range' && range && (
				<div className="flex flex-wrap items-center justify-between gap-2 bg-brand-soft px-5.5 py-2 text-fine @max-dash-m/page:px-4">
					<span>
						{when(range.from)} to {hhmm(range.to)}
					</span>
					<button
						type="button"
						className="font-jump text-brand hover:text-brand-2 hover:underline"
						onClick={() => {
							setTime(wide)
							setRange(null)
						}}
					>
						Full range
					</button>
				</div>
			)}
			{!live && buckets.length > 0 && (
				<div className="px-2 @max-dash-m/page:px-0.5">
					<LogChart
						buckets={buckets}
						to={page.data?.to}
						onPick={(from, to) => {
							if (time !== 'range') setWide(time)
							setTime('range')
							setRange({ from, to })
						}}
					/>
				</div>
			)}
			<div
				role="log"
				aria-label="Lines"
				data-match="own-stream"
				// The lines scroll by themselves, so a keyboard must be able to reach them.
				// biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region needs a tab stop.
				tabIndex={0}
				className="scroll-thin max-h-console overflow-auto bg-console py-2.5 font-mono text-fine leading-term text-console-ink"
			>
				{page.isError && (
					<p role="status" className={QUIET}>
						{page.error.message}
					</p>
				)}
				{rows.length === 0 && !page.isError && (
					<p className={QUIET}>
						{page.isPending
							? 'Reading the lines…'
							: live
								? 'Nothing written yet. New lines appear here as they are written.'
								: 'No matching lines.'}
					</p>
				)}
				{rows.map((r, i) => (
					<Fragment key={keys[i]}>
						{manyDays && times && (i === 0 || dayOf(rows[i - 1].at) !== dayOf(r.at)) && (
							<div className="px-5.5 pt-2 pb-0.5 font-sans text-tag text-console-mute @max-dash-m/page:px-4">
								{dayOf(r.at)}
							</div>
						)}
						<LogLine r={r} times={times} wrap={wrap} onOpen={() => setContext(r)} />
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
				choices={OWN_CHOICES}
				className="px-5.5 @max-dash-m/page:px-4"
			/>
			<p className="border-t border-line px-5.5 py-3 text-fine text-ink-3 @max-dash-m/page:px-4">
				{level === 'all' && said.length > 0 && `${said.join(', ')} here. `}
				What Stackstead’s {who} itself wrote, kept 14 days. Secrets show as [hidden]. Times are in{' '}
				{tzOffset()}.
			</p>
			<LogContext
				part={`the ${who} log`}
				aroundKey={['own-logs-around', ...ofKey]}
				around={(cursor) => ownLogAround(of, cursor)}
				line={context}
				near={context ? near(context) : []}
				onClose={() => setContext(null)}
			/>
		</Panel>
	)
}
