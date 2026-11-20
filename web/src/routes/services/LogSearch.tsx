// Searching a service's kept output (redesign/v3/service-logs.html): a time
// range, plain text (matched as it is, whatever its case), a level, errors
// per time over the last day, results newest first with older pages, and the
// lines around any line. The search runs on the server that keeps the output.
import { useQuery } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import type { Service } from '@/api/apps'
import { assistantSettingsQuery } from '@/api/assistant'
import { type KeptLine, type LogPage, logCountsQuery, logsAround, searchLogs } from '@/api/observe'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { FormError } from '@/auth/layout'
import { Hint } from '@/components/kit'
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

/** Errors per time over the last day; a bar with errors can be searched. */
function Histogram({ s, onPick }: { s: Service; onPick: (from: string, to: string) => void }) {
	const w = useCurrentWorkspace()
	const q = useQuery(logCountsQuery(w.id, s.id, '24h'))
	const c = q.data
	if (!c) return null
	const top = Math.max(1, ...c.errors.map((e, i) => e + c.warns[i]))
	return (
		<div className="mb-3">
			<div className="mb-1 flex items-baseline gap-2 text-[12.5px] text-ink-3">
				<span className="font-medium text-ink-2">Errors and warnings, the last day</span>
				<span>Choose a red bar to read that time.</span>
			</div>
			<div className="flex h-12 items-end gap-px rounded-md border bg-surface p-1">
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
							className="flex h-full min-w-[2px] flex-1 cursor-pointer"
							onClick={() => onPick(t, new Date(Date.parse(t) + c.stepSeconds * 1000).toISOString())}
						>
							{bar}
						</button>
					) : (
						<span
							key={t}
							aria-hidden
							className="flex h-full min-w-[2px] flex-1"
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

function Line({
	l,
	mark,
	onAround,
	onExplain,
}: {
	l: KeptLine
	mark?: boolean
	onAround?: () => void
	onExplain?: () => void
}) {
	return (
		<div
			className={cn(
				'group flex gap-3 px-3 py-0.5 whitespace-pre-wrap',
				mark && 'bg-zinc-800',
				l.level === 'error' && 'border-l-2 border-red-500',
				l.level === 'warn' && 'border-l-2 border-amber-400',
			)}
		>
			<span className="shrink-0 text-zinc-500">
				{day(l.at)} {clock(l.at)}
			</span>
			<span className="hidden shrink-0 text-zinc-500 md:inline">{l.container}</span>
			<span
				className={cn(
					'min-w-0 flex-1 break-words',
					l.stream === 'stderr' ? 'text-amber-300' : 'text-zinc-200',
				)}
			>
				{l.text}
			</span>
			{onAround && l.cursor && (
				<button
					type="button"
					onClick={onAround}
					aria-label="Lines around this one"
					className="shrink-0 font-sans text-[11px] text-zinc-400 opacity-0 group-hover:opacity-100 focus:opacity-100"
				>
					Around
				</button>
			)}
			{onExplain && l.cursor && (
				<button
					type="button"
					onClick={onExplain}
					aria-label="Explain this line with the assistant"
					className="shrink-0 font-sans text-[11px] text-zinc-400 opacity-0 group-hover:opacity-100 focus:opacity-100"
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

/** The search half of the Logs section. at opens it at a moment (an alert's link). */
export function LogSearch({ s, at }: { s: Service; at?: string }) {
	const w = useCurrentWorkspace()
	const [span, setSpan] = useState(at ? -1 : 0)
	const [text, setText] = useState('')
	const [level, setLevel] = useState<'' | 'error' | 'warn'>('')
	const [range, setRange] = useState<{ from: string; to: string } | null>(
		at
			? {
					from: new Date(Date.parse(at) - 15 * 60_000).toISOString(),
					to: new Date(Date.parse(at) + 15 * 60_000).toISOString(),
				}
			: null,
	)
	const explain = useExplainLine(s)
	const [pages, setPages] = useState<LogPage[]>([])
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const [around, setAround] = useState<{ cursor: string; at: string; page?: LogPage } | null>(null)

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
	const submit = (e: FormEvent) => {
		e.preventDefault()
		const r =
			span >= 0
				? { from: new Date(Date.now() - SPANS[span][1]).toISOString(), to: new Date().toISOString() }
				: (range ?? { from: new Date(Date.now() - 3_600_000).toISOString(), to: new Date().toISOString() })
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
			<form onSubmit={submit} className="mb-3 flex flex-wrap items-center gap-2">
				<Input
					value={text}
					onChange={(e) => setText(e.target.value)}
					className="h-8 w-full text-[13px] sm:w-72"
					placeholder="Text to find, as it is written"
					aria-label="Search for"
				/>
				<select
					aria-label="In"
					value={span}
					onChange={(e) => setSpan(Number(e.target.value))}
					className="h-8 rounded-md border bg-surface px-2 text-[13px]"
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
					onChange={(e) => setLevel(e.target.value as '' | 'error' | 'warn')}
					className="h-8 rounded-md border bg-surface px-2 text-[13px]"
				>
					<option value="">Every line</option>
					<option value="error">Errors</option>
					<option value="warn">Warnings</option>
				</select>
				<Button type="submit" size="sm" disabled={busy}>
					Search
				</Button>
			</form>
			{error && <FormError>{error}</FormError>}
			{last?.partial && (
				<p className="mb-2 text-[13px] text-warn-ink">
					The search stopped after 10 seconds. It read everything after{' '}
					{last.readUntil ? `${day(last.readUntil)} ${clock(last.readUntil)}` : 'the start'}; choose a shorter
					time to look further back.
				</p>
			)}
			<div className={cn('grid gap-3', around && 'lg:grid-cols-2')}>
				<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
					<div
						className="scroll-thin h-[520px] overflow-y-auto py-2 font-mono text-[12px] leading-5"
						role="log"
						aria-label="Found"
					>
						{lines.length === 0 && (
							<p className="py-10 text-center font-sans text-[13px] text-zinc-500">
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
						className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950"
					>
						<div className="flex items-center justify-between border-b border-zinc-800 px-3 py-1.5 font-sans text-[12.5px] text-zinc-400">
							<span>Around {clock(around.at)}</span>
							<button type="button" onClick={() => setAround(null)} className="hover:text-zinc-200">
								Close
							</button>
						</div>
						<div className="scroll-thin h-[480px] overflow-y-auto py-2 font-mono text-[12px] leading-5">
							{(around.page?.lines ?? []).map((l) => (
								<Line key={l.cursor ?? l.at + l.text} l={l} mark={l.cursor === around.cursor} />
							))}
						</div>
					</section>
				)}
			</div>
			<Hint className="mt-2">
				Output is kept 14 days on the server that ran it, up to 500 MB a day. The text you search for is
				matched as it is, never as a pattern. Secret values are replaced with •••• before they leave the
				control server.
			</Hint>
		</>
	)
}
