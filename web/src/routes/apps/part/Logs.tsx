// A part's output, v6: live, the last 500 lines first, then new ones as they
// happen, over Server-Sent Events; or a search of the output its server keeps
// (Search). Every line is masked on the control server. Viewers cannot read
// output; the page does not offer this tab to them. Phase 8 rest: Every part
// searches the whole app (ProjectLogSearch) with matches over time and counts.
import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { SearchIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { Environment, Project, Service } from '@/api/apps'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { LogSearch, ProjectLogSearch } from '@/routes/apps/part/Search'
import {
	canStream,
	deploymentQuery,
	deploymentsQuery,
	type LogLine,
	useEventStream,
	wsPath,
} from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

const KEEP = 2000

/** Follows a part's output; returns the lines so far and the stream's state. */
export function useServiceLogs(ws: string, serviceId: string, on = true) {
	const [lines, setLines] = useState<LogLine[]>([])
	const state = useEventStream(
		on ? `${wsPath(ws)}/services/${serviceId}/logs/stream` : null,
		['line'],
		(_, data) =>
			setLines((l) => {
				const next = [...l, data as LogLine]
				return next.length > KEEP ? next.slice(-KEEP) : next
			}),
	)
	return { lines, state }
}

const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour12: false })

/** A scrolling log box on the terminal surface: time, copy, line. stderr lines are tinted. */
export function LogView({
	lines,
	height = 'h-105',
	empty,
}: {
	lines: LogLine[]
	height?: string
	empty: string
}) {
	return (
		<div className="overflow-hidden rounded-xl bg-term ring-1 ring-line">
			<div
				className={cn('scroll-thin overflow-y-auto p-3 font-mono text-note leading-5 text-term-ink', height)}
				role="log"
				aria-label="Output"
			>
				{lines.length === 0 && <p className="py-10 text-center font-sans text-ui opacity-60">{empty}</p>}
				{lines.map((l, i) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: lines only ever append, and two can be identical.
					<div key={i} className="flex gap-3 whitespace-pre-wrap">
						<span className="shrink-0 opacity-55">{clock(l.at)}</span>
						<span className="hidden shrink-0 opacity-55 md:inline">{l.container}</span>
						<span className={cn('min-w-0 break-words', l.stream === 'stderr' && 'text-warn-ink')}>
							{l.text}
						</span>
					</div>
				))}
			</div>
		</div>
	)
}

/** Live or not, as a dot and a word. */
export function StreamStatus({ state }: { state: ReturnType<typeof useEventStream> }) {
	if (state === 'open') return <StateWord tone="run">Live</StateWord>
	if (state === 'connecting') return <StateWord tone="off">Connecting</StateWord>
	return <StateWord tone="off">Not connected</StateWord>
}

/** Live output or a search of kept output; Every part uses ProjectLogSearch. */
export function LogsTab({
	s,
	project,
	env,
	every,
}: {
	s?: Service
	project: Project
	env?: Environment
	every?: boolean
}) {
	const search = useRouterState({ select: (r) => r.location.search as Record<string, unknown> })
	const at = typeof search.at === 'string' && !Number.isNaN(Date.parse(search.at)) ? search.at : undefined
	const fromAddr = !!(search.from || search.q || search.level || at)
	const [mode, setMode] = useState<'live' | 'search'>(fromAddr ? 'search' : 'live')
	useEffect(() => {
		if (fromAddr) setMode('search')
	}, [fromAddr])

	if (every) {
		return <ProjectLogSearch project={project} env={env} />
	}
	if (!s) return null

	const choice = (m: 'live' | 'search', label: string) => (
		<button
			type="button"
			aria-pressed={mode === m}
			onClick={() => setMode(m)}
			className={cn(
				'h-7 rounded-md px-2.75 text-ui font-medium',
				mode === m ? 'bg-surface text-ink shadow-xs ring-1 ring-line' : 'text-ink-2 hover:text-ink',
			)}
		>
			{label}
		</button>
	)
	return (
		<>
			<fieldset className="mb-4 inline-flex gap-0.5 rounded-lg border-0 bg-sunken p-0.75">
				<legend className="sr-only">Which output</legend>
				{choice('live', 'Live')}
				{choice('search', 'Search kept output')}
			</fieldset>
			{mode === 'live' ? <LiveLogs s={s} /> : <LogSearch s={s} at={at} />}
		</>
	)
}

/**
 * The lines a failed copy wrote before its deploy stopped it, from the deploy's
 * log (the deploy writes them under "The last lines <name> wrote:", then the
 * log goes on with a time at the start of each line). Exported for its test.
 */
export function failedCopyOutput(log: string, name: string): string[] {
	const out: string[] = []
	let on = false
	for (const line of log.split('\n')) {
		if (on) {
			if (/^\d{2}:\d{2}:\d{2} {2}/.test(line)) break
			out.push(line)
		} else if (line.includes(`The last lines ${name} wrote:`)) on = true
	}
	return out.filter((l, i) => l.trim() !== '' || i < out.length - 1)
}

/**
 * What a part that never ran has to show: the output of the copy that failed
 * its deploy, kept with that deploy, since the copy is gone (#896).
 */
export function FailedDeployOutput({ s }: { s: { id: string; name: string } }) {
	const w = useCurrentWorkspace()
	const list = useQuery(deploymentsQuery(w.id, s.id))
	const failed = list.data?.find((d) => d.status === 'failed')
	const detail = useQuery({ ...deploymentQuery(w.id, failed?.id ?? ''), enabled: !!failed })
	const lines = detail.data ? failedCopyOutput(detail.data.log, s.name) : []
	if (!failed || lines.length === 0) return null
	return (
		<div className="mb-3">
			<p className="mb-1.5 text-ui">
				<b>From the failed deploy.</b> {s.name} never ran. This is what it wrote before the deploy stopped it
				(<Go href={`/${w.id}/deployments/${failed.id}`}>open the deploy</Go>).
			</p>
			<pre className="max-h-80 overflow-auto rounded-lg bg-term px-3 py-2.5 font-mono text-note break-words whitespace-pre-wrap text-term-err">
				{lines.join('\n')}
			</pre>
		</div>
	)
}

/** Live output, as it happens. */
function LiveLogs({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	// A part that has never been deployed has no output to follow.
	const { lines, state } = useServiceLogs(w.id, s.id, s.status !== 'new')
	const [q, setQ] = useState('')
	const [stream, setStream] = useState<'all' | 'stderr'>('all')
	const [level, setLevel] = useState<'all' | 'warn' | 'error'>('all')
	// Pause holds the lines on screen; new ones wait until Follow is pressed.
	const [paused, setPaused] = useState(false)
	const [held, setHeld] = useState(lines)
	const source = paused ? held : lines
	const shown = source.filter(
		(l) =>
			(stream === 'all' || l.stream === stream) &&
			(level === 'all' ||
				(level === 'warn' ? l.level === 'warn' || l.level === 'error' : l.level === 'error')) &&
			(!q || l.text.toLowerCase().includes(q.toLowerCase())),
	)
	const empty = !canStream()
		? 'This browser cannot follow live output.'
		: s.status === 'new'
			? `${s.name} has not been deployed yet, so it has written nothing.`
			: lines.length
				? 'No lines match. Clear the search or choose All output.'
				: state === 'open'
					? `No output yet. New lines from ${s.name} appear here as it writes them.`
					: 'Connecting to the server...'
	return (
		<>
			{s.status === 'new' && <FailedDeployOutput s={s} />}
			<div className="mb-3 flex flex-wrap items-center gap-2">
				<div className="relative w-full sm:w-72">
					<SearchIcon
						className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-ink-3"
						aria-hidden="true"
					/>
					<Input
						value={q}
						onChange={(e) => setQ(e.target.value)}
						className="h-8 pl-8 text-ui"
						placeholder="Search output"
						aria-label="Search output"
					/>
				</div>
				<Seg
					label="Level"
					small
					value={level}
					onChange={setLevel}
					options={[
						['all', 'All'],
						['warn', 'Warnings'],
						['error', 'Errors'],
					]}
				/>
				<Seg
					label="Which output"
					small
					value={stream}
					onChange={setStream}
					options={[
						['all', 'All output'],
						['stderr', 'Errors (stderr)'],
					]}
				/>
				<span className="ml-auto flex items-center gap-2">
					{s.status !== 'new' && <StreamStatus state={state} />}
					<Button
						variant="outline"
						size="sm"
						disabled={s.status === 'new'}
						onClick={() => {
							if (!paused) setHeld(lines)
							setPaused(!paused)
						}}
					>
						{paused ? 'Follow' : 'Pause'}
					</Button>
				</span>
			</div>
			<LogView lines={shown} height="h-140" empty={empty} />
			<p className="mt-2 text-note text-ink-3">
				{paused
					? 'Paused. New lines wait until you press Follow.'
					: 'The last 500 lines come first, then new ones as they happen.'}{' '}
				Secret values are replaced with •••• before they leave the control server.
			</p>
		</>
	)
}
