// Searching a part's kept output, v6 (first drawn in redesign/v3/service-logs.html): a time
// range, plain text (matched as it is, whatever its case), a level, errors
// per time over the last day, results newest first with older pages, and the
// lines around any line. The search runs on the server that keeps the output.
// Phase 8 rest: Every part searches the project at once, with matches over time
// and counts per part (compare-phase8-v1.html dashed box).
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { type FormEvent, useEffect, useRef, useState } from 'react'
import type { Environment, Project, Service, ServiceSummary } from '@/api/apps'
import { assistantSettingsQuery } from '@/api/assistant'
import {
	type KeptLine,
	type LogBucket,
	type LogCountByPart,
	type LogPage,
	logCountsQuery,
	logsAround,
	type MissingServer,
	type ProjectLogPage,
	searchLogs,
	searchProjectLogs,
} from '@/api/observe'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { useCurrentWorkspace } from '@/workspace'

const SPANS: [label: string, ms: number][] = [
	['the last hour', 3_600_000],
	['the last 6 hours', 6 * 3_600_000],
	['the last day', 24 * 3_600_000],
	['the last 7 days', 7 * 24 * 3_600_000],
	['the last 14 days', 14 * 24 * 3_600_000],
]

const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour12: false })
const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
/** A line from today shows only its time, as v6's log does; an older one its day too. */
const sameDay = (iso: string) => new Date(iso).toDateString() === new Date().toDateString()

type Level = '' | 'error' | 'warn'

function levelFrom(s: unknown): Level {
	return s === 'error' || s === 'warn' ? s : ''
}

/** Address search params the Logs tab reads (Task 5 / Find anything Open). */
function useLogAddress() {
	return useRouterState({
		select: (r) => {
			const s = r.location.search as Record<string, unknown>
			return {
				q: typeof s.q === 'string' ? s.q : '',
				level: levelFrom(s.level),
				from: typeof s.from === 'string' && !Number.isNaN(Date.parse(s.from)) ? s.from : undefined,
				to: typeof s.to === 'string' && !Number.isNaN(Date.parse(s.to)) ? s.to : undefined,
				path: r.location.pathname,
				search: s,
			}
		},
	})
}

/** Errors per time over the last day; a bar with errors can be searched. */
function Histogram({ s, onPick }: { s: Service; onPick: (from: string, to: string) => void }) {
	const w = useCurrentWorkspace()
	const q = useQuery(logCountsQuery(w.id, s.id, '24h'))
	const c = q.data
	if (!c) return null
	const top = Math.max(1, ...c.errors.map((e, i) => e + c.warns[i]))
	return (
		<div className="mb-3">
			<div className="mb-1 flex flex-wrap items-baseline gap-x-2 text-note text-ink-3">
				<span className="font-medium text-ink-2">Errors and warnings, the last day</span>
				<span>Choose a red bar to read that time.</span>
			</div>
			<div className="flex h-12 items-end gap-px">
				{c.times.map((t, i) => {
					const e = c.errors[i]
					const wn = c.warns[i]
					const h = ((e + wn) / top) * 100
					const bar = (
						<span key="bar" className="flex h-full w-full flex-col justify-end">
							<span className="bg-warn" style={{ height: `${(wn / top) * 100}%` }} />
							<span className="bg-err" style={{ height: `${(e / top) * 100}%` }} />
						</span>
					)
					return e > 0 ? (
						<button
							key={t}
							type="button"
							aria-label={`${clock(t)}: ${e} error${e === 1 ? '' : 's'}`}
							title={`${clock(t)}: ${e} errors, ${wn} warnings`}
							className="flex h-full min-w-0.5 flex-1 cursor-pointer"
							onClick={() => onPick(t, new Date(Date.parse(t) + c.stepSeconds * 1000).toISOString())}
						>
							{bar}
						</button>
					) : (
						<span
							key={t}
							aria-hidden
							className="flex h-full min-w-0.5 flex-1"
							style={{ opacity: h ? 1 : 0.3 }}
						>
							{bar}
						</span>
					)
				})}
			</div>
		</div>
	)
}

/** Matches over the chosen range (Phase 8); red where most matches are errors. */
export function MatchesChart({
	buckets,
	rangeTo,
	label,
	onPick,
}: {
	buckets: LogBucket[]
	rangeTo: string
	label: string
	onPick: (from: string, to: string) => void
}) {
	if (!buckets.length) return null
	const top = Math.max(1, ...buckets.map((b) => b.matches))
	const first = buckets[0].at
	const last = buckets.at(-1)?.at ?? first
	return (
		<div className="mb-3">
			<fieldset className="m-0 border-0 p-0">
				<legend className="sr-only">{label}</legend>
				<div className="flex h-13.5 items-end gap-0.75">
					{buckets.map((b, i) => {
						const mostlyErrors = b.matches > 0 && b.errors > b.matches / 2
						const end = i + 1 < buckets.length ? buckets[i + 1].at : rangeTo
						const h = (b.matches / top) * 100
						return (
							<button
								key={b.at}
								type="button"
								data-mostly-errors={mostlyErrors ? 'true' : undefined}
								aria-label={`${clock(b.at)}: ${b.matches} match${b.matches === 1 ? '' : 'es'}, ${b.errors} error${b.errors === 1 ? '' : 's'}`}
								title={`${clock(b.at)}: ${b.matches} matches, ${b.errors} errors`}
								className="flex h-full min-w-0.5 flex-1 cursor-pointer flex-col justify-end"
								onClick={() => onPick(b.at, end)}
							>
								<span
									className={cn('w-full rounded-sm', mostlyErrors ? 'bg-err opacity-75' : 'bg-line')}
									style={{ height: `${Math.max(h, b.matches ? 8 : 2)}%` }}
								/>
							</button>
						)
					})}
				</div>
			</fieldset>
			<div className="mt-1 flex justify-between text-note text-ink-3">
				<span>{clock(first)}</span>
				<span>{label}</span>
				<span>{clock(last)}</span>
			</div>
		</div>
	)
}

function countLabel(c: LogCountByPart, name: string): { text: string; bold?: string } {
	if (c.errors > 0)
		return {
			bold: `${c.errors} error${c.errors === 1 ? '' : 's'}`,
			text: ` in ${name}`,
		}
	if (c.warnings > 0) return { text: `${c.warnings} warning${c.warnings === 1 ? '' : 's'} in ${name}` }
	if (c.matches > 0) return { text: `${c.matches} in ${name}` }
	return { text: `0 in ${name}` }
}

/** Counts per part; clicking one chooses that part and level. */
function PartCounts({
	counts,
	parts,
	onPick,
}: {
	counts: LogCountByPart[]
	parts: ServiceSummary[]
	onPick: (partName: string, level: Level) => void
}) {
	if (!counts.length) return null
	const nameOf = (id: string) => parts.find((p) => p.id === id)?.name ?? id
	return (
		<div className="mb-3 flex flex-wrap gap-2">
			{counts.map((c) => {
				const name = nameOf(c.serviceId)
				const label = countLabel(c, name)
				const level: Level = c.errors > 0 ? 'error' : c.warnings > 0 ? 'warn' : ''
				return (
					<button
						key={c.serviceId}
						type="button"
						className="h-6.5 rounded-md px-2 text-note text-ink-2 hover:bg-sunken hover:text-ink"
						onClick={() => onPick(name, level)}
					>
						{label.bold ? (
							<>
								<b className="font-semibold text-err-ink">{label.bold}</b>
								{label.text}
							</>
						) : (
							label.text
						)}
					</button>
				)
			})}
		</div>
	)
}

function Line({
	l,
	mark,
	partName,
	onAround,
	onExplain,
}: {
	l: KeptLine
	mark?: boolean
	partName?: string
	onAround?: () => void
	onExplain?: () => void
}) {
	return (
		<div
			className={cn(
				'group flex gap-3 px-3 py-0.5 whitespace-pre-wrap',
				mark && 'bg-term-ink/15',
				l.level === 'error' && 'border-l-2 border-err',
				l.level === 'warn' && 'border-l-2 border-warn',
			)}
		>
			<span className="shrink-0 opacity-55">
				{sameDay(l.at) ? '' : `${day(l.at)} `}
				{clock(l.at)}
			</span>
			{partName && <span className="hidden w-24 shrink-0 truncate text-term-part md:inline">{partName}</span>}
			{!partName && <span className="hidden shrink-0 opacity-55 md:inline">{l.container}</span>}
			<span className={cn('min-w-0 flex-1 break-words', l.stream === 'stderr' && 'text-warn-ink')}>
				{l.text}
			</span>
			{onAround && l.cursor && (
				<button
					type="button"
					onClick={onAround}
					aria-label="Lines around this one"
					className="shrink-0 font-sans text-tag opacity-0 group-hover:opacity-100 focus:opacity-100"
				>
					Around
				</button>
			)}
			{onExplain && l.cursor && (
				<button
					type="button"
					onClick={onExplain}
					aria-label="Explain this line with the assistant"
					className="shrink-0 font-sans text-tag opacity-0 group-hover:opacity-100 focus:opacity-100"
				>
					Explain
				</button>
			)}
		</div>
	)
}

/** The Explain shortcut on a log line, once the assistant can answer. */
function useExplainLine(s: Service): ((l: KeptLine) => void) | undefined {
	const a = useOptionalAssistant()
	const w = useCurrentWorkspace()
	const settings = useQuery({ ...assistantSettingsQuery(w.id), enabled: !!a })
	const st = settings.data
	if (!a || !st?.keySet || !st.on || !st.installationOn) return undefined
	return (l) =>
		l.cursor &&
		a.shortcut(
			{ label: s.name, context: { kind: 'explain', serviceId: s.id, logCursor: l.cursor } },
			'Explain this log line: what does it mean, and does it matter?',
		)
}

function SearchForm({
	text,
	setText,
	span,
	setSpan,
	level,
	setLevel,
	range,
	busy,
	onSubmit,
}: {
	text: string
	setText: (v: string) => void
	span: number
	setSpan: (v: number) => void
	level: Level
	setLevel: (v: Level) => void
	range: { from: string; to: string } | null
	busy: boolean
	onSubmit: (e: FormEvent) => void
}) {
	return (
		<form onSubmit={onSubmit} className="mb-3 flex flex-wrap items-center gap-2">
			<Input
				value={text}
				onChange={(e) => setText(e.target.value)}
				className="h-8 w-full text-ui sm:w-72"
				placeholder="Text to find, as it is written"
				aria-label="Search for"
			/>
			<select
				aria-label="In"
				value={span}
				onChange={(e) => setSpan(Number(e.target.value))}
				className="h-8 max-w-full rounded-md border border-line bg-surface px-2 text-ui"
			>
				{span < 0 && range && (
					<option value={-1}>{`${day(range.from)} ${clock(range.from)} to ${clock(range.to)}`}</option>
				)}
				{SPANS.map(([label], i) => (
					<option key={label} value={i}>
						{label}
					</option>
				))}
			</select>
			<select
				aria-label="Level"
				value={level}
				onChange={(e) => setLevel(e.target.value as Level)}
				className="h-8 max-w-full rounded-md border border-line bg-surface px-2 text-ui"
			>
				<option value="">Every line</option>
				<option value="error">Errors</option>
				<option value="warn">Warnings</option>
			</select>
			<Button type="submit" size="sm" disabled={busy}>
				Search
			</Button>
		</form>
	)
}

/** The search half of the Logs section. at opens it at a moment (an alert's link). */
export function LogSearch({ s, at }: { s: Service; at?: string }) {
	const w = useCurrentWorkspace()
	const addr = useLogAddress()
	const [span, setSpan] = useState(at || addr.from ? -1 : 0)
	const [text, setText] = useState(addr.q)
	const [level, setLevel] = useState<Level>(addr.level)
	const [range, setRange] = useState<{ from: string; to: string } | null>(() => {
		if (addr.from && addr.to) return { from: addr.from, to: addr.to }
		if (at)
			return {
				from: new Date(Date.parse(at) - 15 * 60_000).toISOString(),
				to: new Date(Date.parse(at) + 15 * 60_000).toISOString(),
			}
		if (addr.from)
			return {
				from: addr.from,
				to: new Date().toISOString(),
			}
		return null
	})
	const explain = useExplainLine(s)
	const [pages, setPages] = useState<LogPage[]>([])
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const [around, setAround] = useState<{ cursor: string; at: string; page?: LogPage } | null>(null)
	const auto = useRef(false)

	const run = async (r: { from: string; to: string }, cursor?: string, lvl = level) => {
		setBusy(true)
		setError('')
		try {
			const p = await searchLogs(w.id, s.id, { ...r, q: text, level: lvl, cursor })
			setPages((old) => (cursor ? [...old, p] : [p]))
		} catch (e) {
			setError(e instanceof Error ? e.message : String(e))
		} finally {
			setBusy(false)
		}
	}
	useEffect(() => {
		if (auto.current || !range) return
		if (!addr.q && !addr.from && !at) return
		auto.current = true
		void run(range)
	})
	const submit = (e: FormEvent) => {
		e.preventDefault()
		const now = Date.now()
		const r =
			span >= 0
				? { from: new Date(now - SPANS[span][1]).toISOString(), to: new Date(now).toISOString() }
				: (range ?? { from: new Date(now - 3_600_000).toISOString(), to: new Date(now).toISOString() })
		setRange(r)
		setAround(null)
		void run(r)
	}
	const openAround = async (l: KeptLine) => {
		if (!l.cursor) return
		setAround({ cursor: l.cursor, at: l.at })
		try {
			const page = await logsAround(w.id, s.id, l.cursor)
			setAround({ cursor: l.cursor, at: l.at, page })
		} catch (e) {
			setError(e instanceof Error ? e.message : String(e))
		}
	}
	const lines = pages.flatMap((p) => p.lines)
	const last = pages.at(-1)
	return (
		<>
			<Histogram
				s={s}
				onPick={(from, to) => {
					setSpan(-1)
					setRange({ from, to })
					setLevel('error')
					void run({ from, to }, undefined, 'error')
				}}
			/>
			<SearchForm
				text={text}
				setText={setText}
				span={span}
				setSpan={setSpan}
				level={level}
				setLevel={setLevel}
				range={range}
				busy={busy}
				onSubmit={submit}
			/>
			{error && <FormError>{error}</FormError>}
			{last?.partial && (
				<p className="mb-2 text-ui text-warn-ink">
					The search stopped after 10 seconds. It read everything after{' '}
					{last.readUntil ? `${day(last.readUntil)} ${clock(last.readUntil)}` : 'the start'}; choose a shorter
					time to look further back.
				</p>
			)}
			<div className={cn('grid gap-3', around && 'lg:grid-cols-2')}>
				<div className="overflow-hidden rounded-xl bg-term text-term-ink">
					<div
						className="scroll-thin h-130 overflow-y-auto py-2 font-mono text-note leading-5"
						role="log"
						aria-label="Found"
					>
						{lines.length === 0 && (
							<p className="py-10 text-center font-sans text-ui opacity-60">
								{busy
									? 'Searching…'
									: pages.length
										? 'No lines match.'
										: 'Choose a time and search. The newest lines come first.'}
							</p>
						)}
						{lines.map((l) => (
							<Line
								key={l.cursor ?? l.at + l.text}
								l={l}
								mark={around?.cursor === l.cursor}
								onAround={() => void openAround(l)}
								onExplain={explain ? () => explain(l) : undefined}
							/>
						))}
						{last?.next && (
							<div className="px-3 py-2 font-sans">
								<Button
									size="sm"
									variant="outline"
									disabled={busy}
									onClick={() => range && void run(range, last.next)}
								>
									Older lines
								</Button>
							</div>
						)}
					</div>
				</div>
				{around && (
					<section
						aria-label={`Around ${clock(around.at)}`}
						className="overflow-hidden rounded-xl bg-term text-term-ink"
					>
						<div className="flex items-center justify-between border-b border-term-ink/15 px-3 py-1.5 font-sans text-note opacity-80">
							<span>Around {clock(around.at)}</span>
							<button type="button" onClick={() => setAround(null)} className="hover:underline">
								Close
							</button>
						</div>
						<div className="scroll-thin h-120 overflow-y-auto py-2 font-mono text-note leading-5">
							{(around.page?.lines ?? []).map((l) => (
								<Line key={l.cursor ?? l.at + l.text} l={l} mark={l.cursor === around.cursor} />
							))}
						</div>
					</section>
				)}
			</div>
			<p className="mt-2 text-note text-ink-3">
				Output is kept 14 days on the server that ran it, up to 500 MB a day. The text you search for is
				matched as it is, never as a pattern. Secret values are replaced with •••• before they leave the
				control server.
			</p>
		</>
	)
}

/** Every part of an app: one search, matches over time, counts per part. */
export function ProjectLogSearch({ project, env }: { project: Project; env?: Environment }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const addr = useLogAddress()
	const parts = env?.services ?? []
	const [span, setSpan] = useState(addr.from ? -1 : 0)
	const [text, setText] = useState(addr.q)
	const [level, setLevel] = useState<Level>(addr.level)
	const [range, setRange] = useState<{ from: string; to: string } | null>(() => {
		if (addr.from && addr.to) return { from: addr.from, to: addr.to }
		if (addr.from) return { from: addr.from, to: new Date().toISOString() }
		return null
	})
	const [page, setPage] = useState<ProjectLogPage | null>(null)
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const auto = useRef(false)

	const run = async (r: { from: string; to: string }, cursor?: string, lvl = level, q = text) => {
		setBusy(true)
		setError('')
		try {
			const p = await searchProjectLogs(w.id, project.id, {
				...r,
				q,
				level: lvl,
				cursor,
				env: env?.name,
			})
			setPage((old) =>
				cursor && old
					? {
							...p,
							lines: [...old.lines, ...p.lines],
							buckets: p.buckets.length ? p.buckets : old.buckets,
							counts: p.counts.length ? p.counts : old.counts,
							missing: p.missing.length ? p.missing : old.missing,
						}
					: p,
			)
		} catch (e) {
			setError(e instanceof Error ? e.message : String(e))
		} finally {
			setBusy(false)
		}
	}

	// v6 opens straight onto the lines: the last hour of every part, searched at once (#811).
	useEffect(() => {
		if (auto.current) return
		auto.current = true
		const now = Date.now()
		const r =
			range ??
			(addr.from
				? { from: addr.from, to: addr.to ?? new Date(now).toISOString() }
				: { from: new Date(now - SPANS[0][1]).toISOString(), to: new Date(now).toISOString() })
		setRange(r)
		void run(r)
	})

	const submit = (e: FormEvent) => {
		e.preventDefault()
		const now = Date.now()
		const r =
			span >= 0
				? { from: new Date(now - SPANS[span][1]).toISOString(), to: new Date(now).toISOString() }
				: (range ?? { from: new Date(now - 3_600_000).toISOString(), to: new Date(now).toISOString() })
		setRange(r)
		void run(r)
	}

	const pickPart = (partName: string, lvl: Level) => {
		const u = new URL(addr.path, 'http://x')
		for (const [k, v] of Object.entries(addr.search)) {
			if (typeof v === 'string' && v && k !== 'part' && k !== 'level') u.searchParams.set(k, v)
		}
		u.searchParams.set('part', partName)
		if (lvl) u.searchParams.set('level', lvl)
		else u.searchParams.delete('level')
		if (text) u.searchParams.set('q', text)
		if (range) {
			u.searchParams.set('from', range.from)
			u.searchParams.set('to', range.to)
		}
		navigate({ href: `${u.pathname}${u.search}` })
	}

	const nameOf = (id?: string) => (id ? (parts.find((p) => p.id === id)?.name ?? id) : undefined)
	const chartLabel =
		span >= 0
			? `Matches over ${SPANS[span][0]}, red where most are errors`
			: 'Matches over the chosen time, red where most are errors'

	return (
		<>
			<SearchForm
				text={text}
				setText={setText}
				span={span}
				setSpan={setSpan}
				level={level}
				setLevel={setLevel}
				range={range}
				busy={busy}
				onSubmit={submit}
			/>
			{error && <FormError>{error}</FormError>}
			{(page?.missing ?? []).map((m: MissingServer) => (
				<p key={m.serverId} className="mb-2 text-ui text-warn-ink" role="status">
					{m.name || 'A server'} is not connected; its lines are not here
				</p>
			))}
			{page && (
				<>
					<MatchesChart
						buckets={page.buckets}
						rangeTo={range?.to ?? new Date().toISOString()}
						label={chartLabel}
						onPick={(from, to) => {
							setSpan(-1)
							setRange({ from, to })
							void run({ from, to })
						}}
					/>
					<PartCounts counts={page.counts} parts={parts} onPick={pickPart} />
				</>
			)}
			<div className="overflow-hidden rounded-xl bg-term text-term-ink">
				<div
					className="scroll-thin h-130 overflow-y-auto py-2 font-mono text-note leading-5"
					role="log"
					aria-label="Found"
				>
					{!page?.lines.length && (
						<p className="py-10 text-center font-sans text-ui opacity-60">
							{busy
								? 'Searching…'
								: page
									? 'No lines match.'
									: 'Choose a time and search every part. The newest lines come first.'}
						</p>
					)}
					{(page?.lines ?? []).map((l) => (
						<Line
							key={l.cursor ?? l.at + l.text + (l.serviceId ?? '')}
							l={l}
							partName={nameOf(l.serviceId)}
						/>
					))}
					{page?.next && (
						<div className="px-3 py-2 font-sans">
							<Button
								size="sm"
								variant="outline"
								disabled={busy}
								onClick={() => range && void run(range, page.next)}
							>
								Older lines
							</Button>
						</div>
					)}
				</div>
			</div>
			<p className="mt-2 text-note text-ink-3">
				Every part on every server this copy runs on. Output is kept 14 days. Secret values are replaced with
				•••• before they leave the control server.
			</p>
		</>
	)
}
