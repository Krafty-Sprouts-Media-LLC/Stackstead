// The steps of one deploy, as the v6 drawing has them (redesign/v6/views/
// deploy.js, approved 2026-11-28, #811): each step with its time, its parts
// under it (each image built, each check, each part started) with their own
// times, and what a part waited for said in words instead of bars. Clicking a
// step or a part shows its lines in the log beside it.
import { cn } from '@/lib/utils'
import { type Row, secs } from '@/routes/deployments/model'
import { StepIcon } from '@/routes/deployments/StepIcon'

const ms = (t?: string | null) => (t ? new Date(t).getTime() : Number.NaN)

/** What a part waited for, by its step. */
const WAITED_FOR: Record<string, string> = {
	build: 'for a build slot',
	checks: 'for GitHub to start it',
	start: 'for the server',
}

/** How long a row ran (from runAt, else startedAt, to its end or now), and how long it waited first. */
export function timesOf(r: Row, now: number): { took?: number; waited: number } {
	const begin = ms(r.startedAt)
	const ran = ms(r.runAt)
	const stop = Number.isNaN(ms(r.finishedAt)) ? now : ms(r.finishedAt)
	const from = Number.isNaN(ran) ? begin : ran
	return {
		took:
			Number.isNaN(from) || r.state === 'idle' || r.state === 'skipped' ? undefined : (stop - from) / 1000,
		waited: !Number.isNaN(ran) && !Number.isNaN(begin) && ran > begin ? (ran - begin) / 1000 : 0,
	}
}

const TIME = 'shrink-0 font-mono text-xs text-ink-3 tabular-nums'

/** The steps list. selected is the key of the row whose log shows. */
export function Steps({
	list,
	now,
	selected,
	onSelect,
}: {
	list: Row[]
	now: number
	selected?: string
	onSelect: (key: string) => void
}) {
	const tops = list.filter((r) => !r.parent)
	const done = tops.filter((r) => r.state === 'succeeded' || r.state === 'skipped').length
	return (
		<section aria-label="Steps">
			<h2 className="flex items-center gap-2 text-sm font-semibold tracking-tight">
				Steps
				<span className="font-medium text-ink-3">
					{done} of {tops.length}
				</span>
			</h2>
			<div className="mt-2.5 border-t border-line">
				{tops.map((r) => {
					const parts = list.filter((p) => p.parent === r.key)
					const reached = r.state !== 'idle'
					const { took } = timesOf(r, now)
					// A step made only of its parts has no log of its own: it shows its first part that matters.
					const target = r.synthetic
						? (parts.find((p) => p.state === 'failed') ??
							parts.find((p) => p.state === 'running') ??
							parts[0])
						: r
					const on = selected === r.key || parts.some((p) => p.key === selected)
					return (
						<div key={r.key} className="border-b border-line">
							{reached ? (
								<div className="-mx-2">
									<button
										type="button"
										aria-pressed={on}
										onClick={() => target && onSelect(target.key)}
										className={cn(
											'flex min-h-10 w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left text-ui text-ink-2 transition-colors hover:bg-sunken',
											on && 'bg-sunken',
											r.state === 'running' && 'font-medium text-ink',
											r.state === 'failed' && 'font-medium text-err-ink',
										)}
									>
										<StepIcon state={r.state} />
										<span className="min-w-0 flex-1 truncate" title={r.label}>
											{r.label}
										</span>
										<time className={TIME}>{took != null ? secs(took) : ''}</time>
									</button>
								</div>
							) : (
								<div className="flex min-h-10 items-center gap-2.5 py-1.5 text-ui text-ink-3">
									<StepIcon state={r.state} />
									<span className="min-w-0 flex-1 truncate" title={r.label}>
										{r.label}
									</span>
								</div>
							)}
							{reached && (parts.length > 0 || r.sub) && (
								<div className="grid gap-0.5 pb-2 pl-7">
									{parts.map((p) => {
										const t = timesOf(p, now)
										const settled = p.state !== 'running' && p.state !== 'waiting'
										return (
											<div key={p.key} className="-mx-2">
												<button
													type="button"
													aria-pressed={selected === p.key}
													onClick={() => onSelect(p.key)}
													className={cn(
														'w-full rounded-md px-2 py-0.5 text-left text-note text-ink-3 hover:bg-sunken',
													)}
												>
													<span className="flex items-center gap-2.5">
														<span
															title={p.sub ? `${p.label} ${p.sub}` : p.label}
															className={cn(
																'min-w-0 flex-1 truncate text-ui text-ink-2',
																selected === p.key && parts.length > 1 && 'font-medium text-ink',
																p.state === 'failed' && 'text-err-ink',
															)}
														>
															{p.label}
															{p.sub && <span className="text-ink-3"> {p.sub}</span>}
														</span>
														<time className={TIME}>{t.took != null && settled ? secs(t.took) : ''}</time>
													</span>
													{t.waited >= 1 && (
														<span className="block">
															waited {secs(t.waited)} {WAITED_FOR[r.key] ?? 'first'}
														</span>
													)}
													{p.state === 'skipped' && p.message && <span className="block">{p.message}</span>}
												</button>
											</div>
										)
									})}
									{parts.length === 0 && r.sub && <span className="text-note text-ink-3">{r.sub}</span>}
								</div>
							)}
						</div>
					)
				})}
			</div>
			<p className="mt-2.5 text-note text-ink-3">Click a step to read its lines.</p>
		</section>
	)
}
