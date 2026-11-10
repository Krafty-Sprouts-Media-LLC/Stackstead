// The log of the chosen step, beside the timeline: searchable, followed
// while the step runs, saved with secrets already removed, and the whole
// deployment log one click away. Started, waited and took sit under it.
import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Panel } from '@/components/kit'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { logDownload, type Pipeline, type Row, secs, stepLog } from './model'
import { LiveDot, StepIcon } from './StepIcon'

const ms = (t?: string | null) => (t ? new Date(t).getTime() : Number.NaN)

/** Marks every match of needle in a line. */
function marked(line: string, needle: string) {
	if (!needle) return line
	const parts = line.split(new RegExp(`(${needle.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')})`, 'gi'))
	return parts.map((p, i) =>
		i % 2 === 1 ? (
			// biome-ignore lint/suspicious/noArrayIndexKey: the pieces of one line keep their order
			<mark key={i} className="bg-amber-700 text-white">
				{p}
			</mark>
		) : (
			p
		),
	)
}

const tone = (line: string) =>
	/error|failed|exit code [1-9]/i.test(line)
		? 'text-rose-400'
		: /warn/i.test(line)
			? 'text-amber-400'
			: /\bdone\b|passed|succeeded|deployed/i.test(line)
				? 'text-emerald-400'
				: ''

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
		<section aria-label="Step log" className="lg:sticky lg:top-20">
			<Panel
				title={
					<span className="flex items-center gap-2">
						{row && <StepIcon state={row.state} />}
						{title}
					</span>
				}
				pad={false}
				actions={
					going && (
						<span className="inline-flex items-center gap-1.5 text-[12px] text-sky-600">
							<LiveDot />
							Following
						</span>
					)
				}
			>
				<div className="flex flex-wrap items-center gap-2 border-b bg-muted/40 px-2.5 py-2">
					<Input
						aria-label="Search this log"
						placeholder="Search this log"
						className="h-7 min-w-32 flex-1 text-[13px]"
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
					<p className="px-3.5 py-8 text-center text-[13px] text-muted-foreground">
						This step has not started yet.
					</p>
				) : row.synthetic ? (
					<p className="px-3.5 py-8 text-center text-[13px] text-muted-foreground">
						Choose one of its parts below it to see that part's log.
					</p>
				) : row.state === 'skipped' && !lines.join('') ? (
					<p className="px-3.5 py-8 text-center text-[13px] text-muted-foreground">
						{row.message || 'Skipped.'}
					</p>
				) : (
					<pre
						ref={pre}
						className="m-0 h-[420px] overflow-auto bg-zinc-950 px-3 py-2.5 font-mono text-[12px] leading-relaxed text-zinc-300"
					>
						{lines
							.filter((l) => !search || l.toLowerCase().includes(search.toLowerCase()))
							.map((l, i) => (
								// biome-ignore lint/suspicious/noArrayIndexKey: log lines have no id and never move
								<span key={i} className={`block ${tone(l)}`}>
									{marked(l, search)}
								</span>
							))}
						{row.message && row.state === 'failed' && (
							<span className="block text-rose-400">{row.message}</span>
						)}
					</pre>
				)}
				{row && row.state !== 'idle' && !Number.isNaN(begin) && (
					<div className="flex flex-wrap gap-x-4 gap-y-1 border-t px-3.5 py-2.5 text-[12.5px]">
						<span>
							Started <b className="font-medium">{secs((begin - ms(d.createdAt)) / 1000)}</b> after the deploy
							began
						</span>
						{!Number.isNaN(ran) && ran > begin && (
							<span>
								Waited <b className="font-medium">{secs((ran - begin) / 1000)}</b>
							</span>
						)}
						{!Number.isNaN(ran) && (
							<span>
								{going ? 'Running for' : 'Took'} <b className="font-medium">{secs((stop - ran) / 1000)}</b>
							</span>
						)}
					</div>
				)}
			</Panel>
		</section>
	)
}
