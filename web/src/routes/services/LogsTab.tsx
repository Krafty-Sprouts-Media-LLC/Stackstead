// A service's output (demo v4 service-tabs.tsx LogsTab): live, the last 500
// lines first, then new ones as they happen, over Server-Sent Events; or a
// search of the output its server keeps (LogSearch). Every line is masked on
// the control server. Viewers cannot read output; the page does not offer
// this section to them.
import { useRouterState } from '@tanstack/react-router'
import { SearchIcon } from 'lucide-react'
import { useState } from 'react'
import type { Service } from '@/api/apps'
import { Hint, Status } from '@/components/kit'
import { Input } from '@/components/ui/input'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { cn } from '@/lib/utils'
import { useCurrentWorkspace } from '@/workspace'
import { LogSearch } from './LogSearch'
import { canStream, type LogLine, useEventStream, wsPath } from './queries'

const KEEP = 2000

/** Follows a service's output; returns the lines so far and the stream's state. */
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

/** A dark, scrolling log box: time, copy, line. stderr lines are tinted. */
export function LogView({
	lines,
	height = 'h-[420px]',
	empty,
}: {
	lines: LogLine[]
	height?: string
	empty: string
}) {
	return (
		<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
			<div
				className={cn('scroll-thin overflow-y-auto p-3 font-mono text-[12px] leading-5', height)}
				role="log"
				aria-label="Output"
			>
				{lines.length === 0 && (
					<p className="py-10 text-center font-sans text-[13px] text-zinc-500">{empty}</p>
				)}
				{lines.map((l, i) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: lines only ever append, and two can be identical.
					<div key={i} className="flex gap-3 whitespace-pre-wrap">
						<span className="shrink-0 text-zinc-500">{clock(l.at)}</span>
						<span className="hidden shrink-0 text-zinc-500 md:inline">{l.container}</span>
						<span
							className={cn(
								'min-w-0 break-words',
								l.stream === 'stderr' ? 'text-amber-300' : 'text-zinc-200',
							)}
						>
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
	if (state === 'open') return <Status tone="run">Live</Status>
	if (state === 'connecting') return <Status tone="idle">Connecting</Status>
	return <Status tone="idle">Not connected</Status>
}

/** Live output or a search of kept output; ?at= (an alert's link) opens the search at that moment. */
export function LogsTab({ s }: { s: Service }) {
	const search = useRouterState({ select: (r) => r.location.search as Record<string, unknown> })
	const at = typeof search.at === 'string' && !Number.isNaN(Date.parse(search.at)) ? search.at : undefined
	const [mode, setMode] = useState<'live' | 'search'>(at ? 'search' : 'live')
	const choice = (m: 'live' | 'search', label: string) => (
		<button
			type="button"
			role="radio"
			aria-checked={mode === m}
			onClick={() => setMode(m)}
			className={cn(
				'rounded-md px-3 py-1 text-[13px] font-medium',
				mode === m ? 'bg-surface text-ink shadow-sm' : 'text-ink-3 hover:text-ink',
			)}
		>
			{label}
		</button>
	)
	return (
		<>
			<div
				role="radiogroup"
				aria-label="Which output"
				className="mb-3 inline-flex gap-1 rounded-lg bg-sunken p-1"
			>
				{choice('live', 'Live')}
				{choice('search', 'Search kept output')}
			</div>
			{mode === 'live' ? <LiveLogs s={s} /> : <LogSearch s={s} at={at} />}
		</>
	)
}

/** Live output, as it happens. */
function LiveLogs({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	// A service that has never been deployed has no output to follow.
	const { lines, state } = useServiceLogs(w.id, s.id, s.status !== 'new')
	const [q, setQ] = useState('')
	const [stream, setStream] = useState('all')
	const shown = lines.filter(
		(l) =>
			(stream === 'all' || l.stream === stream) && (!q || l.text.toLowerCase().includes(q.toLowerCase())),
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
			<div className="mb-3 flex flex-wrap items-center gap-2">
				<div className="relative w-full sm:w-72">
					<SearchIcon className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
					<Input
						value={q}
						onChange={(e) => setQ(e.target.value)}
						className="h-8 pl-8 text-[13px]"
						placeholder="Search output"
						aria-label="Search output"
					/>
				</div>
				<ToggleGroup
					variant="outline"
					size="sm"
					spacing={0}
					value={[stream]}
					onValueChange={(v: string[]) => v[0] && setStream(v[0])}
					aria-label="Which output"
				>
					<ToggleGroupItem value="all" className="h-7 px-2 text-[12px]">
						All output
					</ToggleGroupItem>
					<ToggleGroupItem value="stderr" className="h-7 px-2 text-[12px]">
						Errors (stderr)
					</ToggleGroupItem>
				</ToggleGroup>
				<span className="ml-auto">{s.status !== 'new' && <StreamStatus state={state} />}</span>
			</div>
			<LogView lines={shown} height="h-[560px]" empty={empty} />
			<Hint className="mt-2">
				The last 500 lines come first, then new ones as they happen. Secret values are replaced with ••••
				before they leave the control server.
			</Hint>
		</>
	)
}
