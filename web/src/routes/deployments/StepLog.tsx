// The log beside the steps, as the v6 drawing has it (redesign/v6/views/
// deploy.js, #811): the chosen step's lines, or every step's (the whole
// deployment log); a find box with how many lines match; failed lines marked;
// followed while the step runs; Copy and Download underneath. Secret values
// are already masked by the server.
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { CopyIcon, DownloadIcon, PauseIcon, PlayIcon, SearchIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { buttonVariants } from '@/components/ui/button'
import { LOCAL_TIMES_NOTE, localLogLines } from '@/lib/format'
import { cn } from '@/lib/utils'
import { type Pipeline, type Row, stepLog } from '@/routes/deployments/model'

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
const QUIET = 'px-1.5 text-term-mute'

/** The log panel. row is the chosen step; whole shows every step's lines instead. */
export function StepLog({
	ws,
	d,
	row,
	title,
	whole,
	onWhole,
	automatic = false,
}: {
	ws: string
	d: Pipeline
	row?: Row
	title: string
	whole: boolean
	onWhole: (on: boolean) => void
	/** The step was moved to by Stackstead (following the running one), not clicked. */
	automatic?: boolean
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
	const box = useRef<HTMLDivElement>(null)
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

	const quiet = whole
		? !d.log
			? 'No lines yet.'
			: ''
		: !row || row.state === 'idle'
			? 'This step has not started yet.'
			: row.state === 'skipped' && !text
				? row.message || 'Skipped.'
				: log.isPending && !row.synthetic
					? 'Reading the log…'
					: !text && !failedNote
						? 'No lines yet.'
						: ''

	return (
		<section aria-label="Step log" className="min-w-0">
			<div className="mb-2.5 flex flex-wrap items-center gap-3">
				<h2 className="flex min-w-0 flex-1 basis-55 flex-wrap items-center gap-x-2 text-sm font-semibold tracking-tight">
					<span className="min-w-0 break-words">{whole ? 'Every step' : title}</span>
					{!whole && (
						<>
							<span className="font-medium text-ink-3">·</span>
							<button
								type="button"
								className="text-note font-normal whitespace-nowrap text-ink-2 underline decoration-line-strong underline-offset-3 hover:text-ink"
								onClick={() => onWhole(true)}
							>
								Show every step
							</button>
						</>
					)}
				</h2>
				<label className="flex h-8 w-60 max-w-full items-center gap-2 rounded-lg bg-surface px-2.5 ring-1 ring-line-strong ring-inset">
					<SearchIcon className="size-3.5 text-ink-3" aria-hidden="true" />
					<input
						aria-label="Find in this log"
						placeholder="Find in this log"
						className="min-w-0 flex-1 bg-transparent text-ui text-ink outline-none placeholder:text-ink-3"
						value={search}
						onChange={(e) => setSearch(e.target.value)}
					/>
					{q && <span className="text-note whitespace-nowrap text-ink-3">{shown.length} found</span>}
				</label>
			</div>
			<div
				ref={box}
				className="h-115 overflow-auto rounded-xl bg-term px-4 py-3 font-mono text-note leading-relaxed text-term-ink max-lg:h-95"
			>
				{quiet ? (
					<p className={QUIET}>{quiet}</p>
				) : (
					<>
						{shown.map((l, i) => (
							<div
								// biome-ignore lint/suspicious/noArrayIndexKey: log lines have no id and never move
								key={i}
								className={cn(
									'-mx-1.5 rounded-sm px-1.5 break-words whitespace-pre-wrap hover:bg-term-ink/5',
									bad(l) && 'bg-term-err-soft text-term-err',
								)}
							>
								{marked(l, q)}
							</div>
						))}
						{q && shown.length === 0 && <p className={QUIET}>Nothing matches.</p>}
						{failedNote && (
							<div className="-mx-1.5 rounded-sm bg-term-err-soft px-1.5 text-term-err">{failedNote}</div>
						)}
						{going && follow && <div className="text-term-ok">● following</div>}
					</>
				)}
			</div>
			<div className="mt-2 flex flex-wrap items-center gap-1">
				{going && (
					<button
						type="button"
						className={buttonVariants({ size: 'sm', variant: 'ghost' })}
						onClick={() => setFollow((f) => !f)}
					>
						{follow ? <PauseIcon aria-hidden="true" /> : <PlayIcon aria-hidden="true" />}
						{follow ? 'Stop following' : 'Follow'}
					</button>
				)}
				<button
					type="button"
					className={buttonVariants({ size: 'sm', variant: 'ghost' })}
					disabled={!text}
					onClick={async () => {
						await navigator.clipboard?.writeText(`${LOCAL_TIMES_NOTE()}\n${shown.join('\n')}`)
						toast.success('Log copied. Secret values are already hidden in it.')
					}}
				>
					<CopyIcon aria-hidden="true" />
					Copy
				</button>
				{!whole && row && !row.synthetic && row.state !== 'idle' && (
					<button
						type="button"
						className={buttonVariants({ size: 'sm', variant: 'ghost' })}
						onClick={() => downloadStep(row.key)}
					>
						<DownloadIcon aria-hidden="true" />
						Download this step
					</button>
				)}
				<button type="button" className={buttonVariants({ size: 'sm', variant: 'ghost' })} onClick={download}>
					<DownloadIcon aria-hidden="true" />
					Download the whole log
				</button>
				{whole && (
					<button
						type="button"
						className="ml-auto text-note text-ink-2 underline decoration-line-strong underline-offset-3 hover:text-ink"
						onClick={() => onWhole(false)}
					>
						Back to {title}
					</button>
				)}
			</div>
		</section>
	)
}
