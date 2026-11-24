// The timeline: one row per step on one time axis, parts unfolding under
// their step, waiting striped apart from running, and a "now" line while the
// deploy runs. Choosing a row shows its log. Parts always show under
// their step: a fold control inside a row button would not be a control.
import type { CSSProperties } from 'react'
import { Section } from '@/components/section'
import { cn } from '@/lib/utils'
import { type Row, secs } from '@/routes/deployments/model'
import { StepIcon } from '@/screens/deployments/StepIcon'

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
	succeeded: 'bg-ok',
	failed: 'bg-err',
	running: 'bg-brand',
	waiting: 'bg-brand',
	skipped: 'bg-line-strong',
	cancelled: 'bg-line-strong',
	idle: '',
}
/** Waiting is striped in the warning colour. */
const STRIPES: CSSProperties = {
	backgroundImage: 'repeating-linear-gradient(-45deg, var(--warn) 0 3px, transparent 3px 6px)',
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
		<Section title="Timeline" action={<span className="text-note text-ink-3">{secs(span / 1000)}</span>}>
			<div className="overflow-hidden rounded-2xl ring-1 ring-line">
				<div className="overflow-x-auto">
					<div className="min-w-160">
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
										'flex w-full items-center border-b border-l-3 border-b-line border-l-transparent text-left last:border-b-0 hover:bg-fill-2',
										selected === r.key && 'border-l-brand bg-brand-soft hover:bg-brand-soft',
									)}
								>
									<span
										className={cn(
											'flex w-65 min-w-0 shrink-0 items-center gap-2 py-2.5 pr-2',
											r.parent ? 'pl-10' : 'pl-4',
										)}
									>
										<StepIcon state={r.state} />
										<span className={cn('text-ui whitespace-nowrap', !r.parent && 'font-medium')}>
											{r.label}
										</span>
										<span className="sr-only">, {WORD[r.state]}</span>
										{r.sub && <span className="truncate text-note text-ink-3">{r.sub}</span>}
									</span>
									<span className="w-19 shrink-0 pr-2.5 text-right text-note whitespace-nowrap text-ink-3 tabular-nums">
										{r.state === 'skipped'
											? 'skipped'
											: took != null
												? `${secs(took)}${going ? '…' : ''}`
												: going
													? `${secs(waited)}…`
													: ''}
									</span>
									<span className="relative mr-3.5 h-9 flex-1">
										{showWait && (
											<span
												data-bar="wait"
												title={`waiting ${secs(waited)}`}
												className="absolute top-3 h-3 rounded-xs border border-warn opacity-80"
												style={{ ...STRIPES, left: pct(begin), width: width(begin, waitEnd) }}
											/>
										)}
										{showRun && (
											<span
												data-bar="run"
												title={secs(took ?? 0)}
												className={cn('absolute top-3 h-3 rounded-xs', RUN[r.state])}
												style={{ left: pct(ran), width: width(ran, stop) }}
											/>
										)}
										{live && (
											<span
												aria-hidden
												className="absolute top-0 bottom-0 w-0.5 bg-brand"
												style={{ left: pct(end) }}
											/>
										)}
									</span>
								</button>
							)
						})}
					</div>
				</div>
				<div className="flex flex-wrap gap-x-4 gap-y-1.5 border-t border-line px-4 py-2 text-note text-ink-3">
					<span className="inline-flex items-center gap-1.5">
						<i className="inline-block h-2 w-4 rounded-xs border border-warn" style={STRIPES} />
						waiting (for a build slot, for checks)
					</span>
					<span className="inline-flex items-center gap-1.5">
						<i className="inline-block h-2 w-4 rounded-xs bg-brand" />
						running
					</span>
					<span className="inline-flex items-center gap-1.5">
						<i className="inline-block h-2 w-4 rounded-xs bg-ok" />
						done
					</span>
					<span className="inline-flex items-center gap-1.5">
						<i className="inline-block h-2 w-4 rounded-xs bg-err" />
						failed
					</span>
				</div>
			</div>
		</Section>
	)
}
