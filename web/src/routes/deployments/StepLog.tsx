// A deploy's log (redesign/v10 operations.js .console81, .stream81): the chosen step's lines, or every
// step's; a find box with how many lines match; failed lines marked; followed while the step runs;
// Copy and Download beside it. One plain sentence above the lines says what the step did. Secret
// values are already masked by the server.
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { Panel } from '@/components/panel'
import { Button } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { LOCAL_TIMES_NOTE, localLogLines, zoneName } from '@/lib/format'
import { cn } from '@/lib/utils'
import { isLive, type Pipeline, type Row, stepLog } from '@/routes/deployments/model'
import type { Happened } from '@/routes/deployments/plain'

/** Marks every match of needle in a line. */
function marked(line: string, needle: string) {
	if (!needle) return line
	const parts = line.split(new RegExp(`(${needle.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')})`, 'gi'))
	return parts.map((p, i) =>
		i % 2 === 1 ? (
			// biome-ignore lint/suspicious/noArrayIndexKey: the pieces of one line keep their order
			<mark key={i} className="rounded-xs bg-warn-soft text-warn-ink">
				{p}
			</mark>
		) : (
			p
		),
	)
}

const bad = (line: string) => /error|failed|exit code [1-9]|fatal/i.test(line)

/** A quiet line in the log's box, in place of the log. */
const QUIET = 'px-5.5 py-2.5 text-console-mute @max-dash-m/page:px-4'

/** A line's clock, when it starts with one: it stands in a column of its own. */
const CLOCK = /^(\d{2}:\d{2}:\d{2}) {2}/

/** The log panel. row is the chosen step; whole shows every step's lines instead. */
export function StepLog({
	ws,
	d,
	row,
	title,
	whole,
	onWhole,
	automatic = false,
	said,
}: {
	ws: string
	d: Pipeline
	row?: Row
	title: string
	whole: boolean
	/** Turns every step's lines on and off; none when the deploy kept no steps. */
	onWhole?: (on: boolean) => void
	/** The step was moved to by Stackstead (following the running one), not clicked. */
	automatic?: boolean
	/** What the chosen step did, in a sentence (deployments/plain.ts), and when. */
	said?: Happened
}) {
	const [search, setSearch] = useState('')
	const [follow, setFollow] = useState(true)
	const going = whole
		? d.status === 'running' || d.status === 'queued'
		: row?.state === 'running' || row?.state === 'waiting'
	const log = useQuery({
		queryKey: ['pipeline', ws, d.id, 'log', row?.key],
		queryFn: () => stepLog(ws, d.id, row?.key ?? ''),
		enabled: !whole && Boolean(row && !row.synthetic && row.state !== 'idle'),
		refetchInterval: going ? 2000 : false,
		// The last log stays shown while the next step's loads when Stackstead moved on by itself (#1084);
		// after a click, the new step's title never sits over the old step's lines (#1145).
		placeholderData: automatic && row && !row.synthetic ? keepPreviousData : undefined,
	})
	const box = useRef<HTMLElement>(null)
	const text = whole ? d.log : (log.data ?? '')
	useEffect(() => {
		// Following: the newest lines stay in view while the step runs.
		if (going && follow && box.current && text) box.current.scrollTop = box.current.scrollHeight
	}, [going, follow, text])

	// The log's clock is UTC; the shown time is the viewer's (the stored text is not changed).
	const toLocal = (t: string) =>
		localLogLines(
			t.split('\n').filter((l, i, all) => l !== '' || i < all.length - 1),
			d.createdAt,
		)
	const lines = toLocal(text)
	const q = search.trim().toLowerCase()
	const shown = q ? lines.filter((l) => l.toLowerCase().includes(q)) : lines
	// The step's error, unless its log already ends with it.
	const failedNote =
		!whole && row?.state === 'failed' && row.message && !text.includes(row.message) ? row.message : ''

	// A log taken out of the page: the viewer's time, said in its first line, the same for Copy and Download.
	const taken = (t: string) => `${LOCAL_TIMES_NOTE()}\n${toLocal(t).join('\n')}\n`
	const save = (name: string, t: string) => {
		const url = URL.createObjectURL(new Blob([taken(t)], { type: 'text/plain' }))
		const a = document.createElement('a')
		a.href = url
		a.download = name
		a.click()
		URL.revokeObjectURL(url)
	}
	const download = () => save(`deployment-${d.id.slice(0, 8)}.log`, d.log)
	const downloadStep = async (key: string) => {
		try {
			save(
				`deployment-${d.id.slice(0, 8)}-${key.replace(/[^\w.-]+/g, '-')}.log`,
				await stepLog(ws, d.id, key),
			)
		} catch {
			toast.error('The log could not be read.')
		}
	}

	const none = isLive(d.status) ? 'No lines yet.' : 'It wrote no lines.'
	const quiet = whole
		? !d.log
			? none
			: ''
		: !row || row.state === 'idle'
			? 'This step has not started yet.'
			: row.state === 'skipped' && !text
				? row.message || 'Skipped.'
				: log.isPending && !row.synthetic
					? 'Reading the log…'
					: !text && !failedNote
						? none
						: ''

	// The clock's column stands only when lines have one: a build's own output has none.
	const clocked = shown.some((l) => CLOCK.test(l))
	const stepped = !whole && row && !row.synthetic && row.state !== 'idle'

	return (
		<Panel
			title="Deployment log"
			match="console"
			className="overflow-hidden"
			action={
				<div className="flex flex-wrap items-center gap-2 @max-stage-s:w-full">
					{onWhole && (
						<Button variant="outline" size="sm" aria-pressed={whole} onClick={() => onWhole(!whole)}>
							All steps
						</Button>
					)}
					{going && (
						<Button variant="outline" size="sm" onClick={() => setFollow((f) => !f)}>
							<Glyph name={follow ? 'pause' : 'play'} size="sm" />
							{follow ? 'Stop following' : 'Follow'}
						</Button>
					)}
					<FindBox
						label="Find in log"
						value={search}
						onChange={setSearch}
						className="w-40 @max-stage-s:order-last @max-stage-s:w-full"
					/>
					{q && <span className="text-fine whitespace-nowrap text-ink-3">{shown.length} found</span>}
					<Button
						size="icon"
						variant="ghost"
						aria-label="Copy these lines"
						data-tip="Copy these lines"
						disabled={!text}
						onClick={async () => {
							await navigator.clipboard?.writeText(`${LOCAL_TIMES_NOTE()}\n${shown.join('\n')}`)
							toast.success('Log copied. Secret values are already hidden in it.')
						}}
					>
						<Glyph name="copy" />
					</Button>
					<DropdownMenu>
						<DropdownMenuTrigger
							render={<Button size="icon" variant="ghost" aria-label="Download" data-tip="Download" />}
						>
							<Glyph name="download" />
						</DropdownMenuTrigger>
						<DropdownMenuContent align="end" className="w-56">
							<DropdownMenuItem onClick={download}>
								<Glyph name="logs" />
								The whole log
							</DropdownMenuItem>
							{stepped && (
								<DropdownMenuItem onClick={() => downloadStep(row.key)}>
									<Glyph name="list" />
									Only this step
								</DropdownMenuItem>
							)}
						</DropdownMenuContent>
					</DropdownMenu>
				</div>
			}
		>
			<div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 border-t border-line px-5.5 py-3 text-more @max-dash-m/page:px-4">
				<h3 className="font-name wrap-anywhere">{whole ? 'Every step' : title}</h3>
				<p className="min-w-0 text-ink-2 wrap-anywhere">
					{whole
						? `Times are in your time (${zoneName()}).`
						: said && (said.state === 'ok' ? `${said.name}. ${said.said}` : said.said)}
				</p>
				{!whole && said?.at && <span className="ml-auto text-fine text-ink-3 tabular-nums">{said.at}</span>}
			</div>
			<section
				ref={box}
				data-match="stream"
				// The lines scroll by themselves, so a keyboard must be able to reach them.
				// biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region needs a tab stop.
				tabIndex={0}
				aria-label="Log lines"
				className="scroll-thin max-h-console overflow-auto bg-console py-2.5 font-mono text-fine leading-relaxed text-console-ink"
			>
				{quiet ? (
					<p className={QUIET}>{quiet}</p>
				) : (
					<>
						{shown.map((l, i) => {
							const at = clocked ? CLOCK.exec(l)?.[1] : undefined
							return (
								<div
									// biome-ignore lint/suspicious/noArrayIndexKey: log lines have no id and never move
									key={i}
									className={cn(
										'px-5.5 py-1 @max-dash-m/page:px-4',
										clocked && 'grid grid-cols-console gap-x-3.5 @max-stage-s:grid-cols-1',
										bad(l) ? 'bg-console-err-soft text-console-err' : 'hover:bg-console-hover',
									)}
								>
									{clocked && <span className="text-console-mute">{at}</span>}
									<code className="font-mono wrap-anywhere whitespace-pre-wrap">
										{marked(at ? l.slice(10) : l, q)}
									</code>
								</div>
							)
						})}
						{q && shown.length === 0 && <p className={QUIET}>No matching lines.</p>}
						{failedNote && (
							<div className="bg-console-err-soft px-5.5 py-1 text-console-err @max-dash-m/page:px-4">
								{failedNote}
							</div>
						)}
						{going && follow && <p className={QUIET}>Following: new lines appear here.</p>}
					</>
				)}
			</section>
		</Panel>
	)
}
