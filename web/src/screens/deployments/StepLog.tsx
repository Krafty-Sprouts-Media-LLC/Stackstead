// The log of the chosen step, beside the timeline: searchable, followed
// while the step runs, saved with secrets already removed, and the whole
// deployment log one click away. Started, waited and took sit under it.
import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { logDownload, type Pipeline, type Row, secs, stepLog } from '@/routes/deployments/model'
import { LiveDot, StepIcon } from '@/screens/deployments/StepIcon'

const ms = (t?: string | null) => (t ? new Date(t).getTime() : Number.NaN)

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

const tone = (line: string) =>
	/error|failed|exit code [1-9]/i.test(line)
		? 'text-err'
		: /warn/i.test(line)
			? 'text-warn'
			: /\bdone\b|passed|succeeded|deployed/i.test(line)
				? 'text-ok'
				: ''

/** A quiet line in the log's box, in place of the log. */
const QUIET = 'px-4 py-8 text-center text-ui text-ink-3'

/** The log panel. */
export function StepLog({
	ws,
	d,
	row,
	title,
	now,
}: {
	ws: string
	d: Pipeline
	row?: Row
	title: string
	now: number
}) {
	const [search, setSearch] = useState('')
	const going = row?.state === 'running' || row?.state === 'waiting'
	const log = useQuery({
		queryKey: ['pipeline', ws, d.id, 'log', row?.key],
		queryFn: () => stepLog(ws, d.id, row?.key ?? ''),
		enabled: Boolean(row && !row.synthetic && row.state !== 'idle'),
		refetchInterval: going ? 2000 : false,
	})
	const pre = useRef<HTMLPreElement>(null)
	useEffect(() => {
		// Following: the newest lines stay in view while the step runs.
		if (going && pre.current && log.data !== undefined) pre.current.scrollTop = pre.current.scrollHeight
	}, [going, log.data])

	const whole = () => {
		const url = URL.createObjectURL(new Blob([d.log], { type: 'text/plain' }))
		const a = document.createElement('a')
		a.href = url
		a.download = `deployment-${d.id.slice(0, 8)}.log`
		a.click()
		URL.revokeObjectURL(url)
	}
	const lines = (log.data ?? '').split('\n').filter((l, i, all) => l !== '' || i < all.length - 1)
	const begin = ms(row?.startedAt)
	const ran = ms(row?.runAt)
	const stop = Number.isNaN(ms(row?.finishedAt)) ? now : ms(row?.finishedAt)

	return (
		<section aria-label="Step log" className="min-w-0">
			<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
				<h2 className="flex min-w-0 items-center gap-2 text-sm font-semibold tracking-tight">
					{row && <StepIcon state={row.state} />}
					{title}
				</h2>
				{going && (
					<span className="inline-flex items-center gap-1.5 text-note font-medium text-brand">
						<LiveDot />
						Following
					</span>
				)}
			</div>
			<div className="overflow-hidden rounded-2xl ring-1 ring-line">
				<div className="flex flex-wrap items-center gap-2 border-b border-line bg-sunken px-2.5 py-2">
					<Input
						aria-label="Search this log"
						placeholder="Search this log"
						className="h-7 min-w-32 flex-1 text-ui"
						value={search}
						onChange={(e) => setSearch(e.target.value)}
					/>
					{row && !row.synthetic && (
						<a
							className={buttonVariants({ size: 'sm', variant: 'ghost' })}
							href={logDownload(ws, d.id, row.key)}
						>
							Download
						</a>
					)}
					<Button size="sm" variant="ghost" onClick={whole}>
						Whole log
					</Button>
				</div>
				{!row || row.state === 'idle' ? (
					<p className={QUIET}>This step has not started yet.</p>
				) : row.synthetic ? (
					<p className={QUIET}>Choose one of its parts below it to see that part's log.</p>
				) : row.state === 'skipped' && !lines.join('') ? (
					<p className={QUIET}>{row.message || 'Skipped.'}</p>
				) : (
					<pre
						ref={pre}
						className="m-0 h-105 overflow-auto bg-term px-4 py-3 font-mono text-note leading-relaxed text-term-ink"
					>
						{lines
							.filter((l) => !search || l.toLowerCase().includes(search.toLowerCase()))
							.map((l, i) => (
								// biome-ignore lint/suspicious/noArrayIndexKey: log lines have no id and never move
								<span key={i} className={`block ${tone(l)}`}>
									{marked(l, search)}
								</span>
							))}
						{row.message && row.state === 'failed' && <span className="block text-err">{row.message}</span>}
					</pre>
				)}
				{row && row.state !== 'idle' && !Number.isNaN(begin) && (
					<div className="flex flex-wrap gap-x-4 gap-y-1 border-t border-line px-4 py-2.5 text-note text-ink-2">
						<span>
							Started <b className="font-medium text-ink">{secs((begin - ms(d.createdAt)) / 1000)}</b> after
							the deploy began
						</span>
						{!Number.isNaN(ran) && ran > begin && (
							<span>
								Waited <b className="font-medium text-ink">{secs((ran - begin) / 1000)}</b>
							</span>
						)}
						{!Number.isNaN(ran) && (
							<span>
								{going ? 'Running for' : 'Took'}{' '}
								<b className="font-medium text-ink">{secs((stop - ran) / 1000)}</b>
							</span>
						)}
					</div>
				)}
			</div>
		</section>
	)
}
