// The timeline: one row per step on one time axis, parts unfolding under
// their step, waiting striped apart from running, and a "now" line while the
// deploy runs. Choosing a row shows its log. Parts always show under
// their step: a fold control inside a row button would not be a control.
import { Panel } from '@/components/kit'
import { cn } from '@/lib/utils'
import { type Row, secs } from './model'
import { StepIcon } from './StepIcon'

const ms = (t?: string | null) => (t ? new Date(t).getTime() : Number.NaN)

const WORD: Record<Row['state'], string> = {
	succeeded: 'done',
	failed: 'failed',
	running: 'running',
	waiting: 'waiting',
	skipped: 'skipped',
	cancelled: 'cancelled',
	idle: 'not started',
}
const RUN: Record<Row['state'], string> = {
	succeeded: 'bg-emerald-500',
	failed: 'bg-rose-500',
	running: 'bg-sky-500',
	waiting: 'bg-sky-500',
	skipped: 'bg-muted-foreground/40',
	cancelled: 'bg-muted-foreground/40',
	idle: '',
}

/** The timeline of a deployment's steps. */
export function Timeline({
	list,
	start,
	end,
	live,
	selected,
	onSelect,
}: {
	list: Row[]
	start: string
	end: number
	live: boolean
	selected?: string
	onSelect: (key: string) => void
}) {
	const t0 = ms(start)
	const span = Math.max(end - t0, 1000)
	const pct = (t: number) => `${Math.min(100, Math.max(0, ((t - t0) / span) * 100))}%`
	const width = (a: number, b: number) => `${Math.max(0.6, ((b - a) / span) * 100)}%`

	return (
		<Panel
			title="Timeline"
			pad={false}
			actions={<span className="text-[12px] text-muted-foreground">{secs(span / 1000)}</span>}
		>
			<div className="overflow-x-auto">
				<div className="min-w-[640px]">
					{list.map((r) => {
						const begin = ms(r.startedAt)
						const ran = ms(r.runAt)
						const stop = Number.isNaN(ms(r.finishedAt)) ? end : ms(r.finishedAt)
						const waitEnd = Number.isNaN(ran) ? stop : ran
						const showWait = !Number.isNaN(begin) && waitEnd - begin > 0 && r.state !== 'idle'
						const showRun = !Number.isNaN(ran) && r.state !== 'idle'
						const took = Number.isNaN(ran) ? undefined : (stop - ran) / 1000
						const waited = showWait ? (waitEnd - begin) / 1000 : 0
						const going = r.state === 'running' || r.state === 'waiting'
						return (
							<button
								type="button"
								key={r.key}
								aria-pressed={selected === r.key}
								onClick={() => onSelect(r.key)}
								className={cn(
									'grid w-full grid-cols-[minmax(0,260px)_76px_1fr] items-center border-b text-left last:border-b-0 hover:bg-muted/50',
									selected === r.key &&
										'bg-sky-50 shadow-[inset_3px_0_0_var(--color-sky-500)] dark:bg-sky-950/40',
								)}
							>
								<span
									className={cn('flex min-w-0 items-center gap-2 py-2.5 pr-2', r.parent ? 'pl-10' : 'pl-4')}
								>
									<StepIcon state={r.state} />
									<span className={cn('whitespace-nowrap text-[13px]', !r.parent && 'font-medium')}>
										{r.label}
									</span>
									<span className="sr-only">, {WORD[r.state]}</span>
									{r.sub && <span className="truncate text-[12px] text-muted-foreground">{r.sub}</span>}
								</span>
								<span className="pr-2.5 text-right text-[12px] whitespace-nowrap text-muted-foreground">
									{r.state === 'skipped'
										? 'skipped'
										: took != null
											? `${secs(took)}${going ? '…' : ''}`
											: going
												? `${secs(waited)}…`
												: ''}
								</span>
								<span className="relative mr-3.5 h-9">
									{showWait && (
										<span
											data-bar="wait"
											title={`waiting ${secs(waited)}`}
											className="absolute top-3 h-3 rounded-[3px] border border-amber-400 bg-[repeating-linear-gradient(-45deg,var(--color-amber-400)_0_3px,transparent_3px_6px)] opacity-80"
											style={{ left: pct(begin), width: width(begin, waitEnd) }}
										/>
									)}
									{showRun && (
										<span
											data-bar="run"
											title={secs(took ?? 0)}
											className={cn('absolute top-3 h-3 rounded-[3px]', RUN[r.state])}
											style={{ left: pct(ran), width: width(ran, stop) }}
										/>
									)}
									{live && (
										<span
											aria-hidden
											className="absolute top-0 bottom-0 w-0.5 bg-sky-500"
											style={{ left: pct(end) }}
										/>
									)}
								</span>
							</button>
						)
					})}
				</div>
			</div>
			<div className="flex flex-wrap gap-4 border-t px-3.5 py-2 text-[12px] text-muted-foreground">
				<span className="inline-flex items-center gap-1.5">
					<i className="inline-block h-2 w-4 rounded-sm border border-amber-400 bg-[repeating-linear-gradient(-45deg,var(--color-amber-400)_0_3px,transparent_3px_6px)]" />
					waiting (for a build slot, for checks)
				</span>
				<span className="inline-flex items-center gap-1.5">
					<i className="inline-block h-2 w-4 rounded-sm bg-sky-500" />
					running
				</span>
				<span className="inline-flex items-center gap-1.5">
					<i className="inline-block h-2 w-4 rounded-sm bg-emerald-500" />
					done
				</span>
				<span className="inline-flex items-center gap-1.5">
					<i className="inline-block h-2 w-4 rounded-sm bg-rose-500" />
					failed
				</span>
			</div>
		</Panel>
	)
}
