// The steps of one deploy in a row (redesign/v10 operations.js pipeline81, .step81): each with how it
// ended and how long it took, joined by a line that is green as far as the deploy got. Three to a row
// in a narrow panel, one to a line on a phone. Pressing a step shows its lines in the log below;
// the parts a step was made of (each image built, each copy started) follow under the row, with what
// a part waited for said in words (#811).
import { Glyph, type GlyphName } from '@/components/glyph'
import { cn } from '@/lib/utils'
import { type Row, secs } from '@/routes/deployments/model'

const ms = (t?: string | null) => (t ? new Date(t).getTime() : Number.NaN)

/** What a part waited for, by its step. */
const WAITED_FOR: Record<string, string> = {
	build: 'for a build slot',
	checks: 'for GitHub to start it',
	start: 'for the server',
}

/** How long a row ran (from runAt, else startedAt, to its end or now), and how long it waited first. */
function timesOf(r: Row, now: number): { took?: number; waited: number } {
	const begin = ms(r.startedAt)
	const ran = ms(r.runAt)
	const stop = Number.isNaN(ms(r.finishedAt)) ? now : ms(r.finishedAt)
	const from = Number.isNaN(ran) ? begin : ran
	return {
		took:
			Number.isNaN(from) || ['idle', 'waiting', 'skipped'].includes(r.state)
				? undefined
				: Math.max(0, (stop - from) / 1000),
		waited: !Number.isNaN(ran) && !Number.isNaN(begin) && ran > begin ? (ran - begin) / 1000 : 0,
	}
}

const ICON: Record<Row['state'], GlyphName> = {
	succeeded: 'check',
	failed: 'badc',
	running: 'spin',
	waiting: 'clock',
	idle: 'clock',
	skipped: 'minus',
	cancelled: 'ban',
}

/** How a step stands, under its name. */
function words(r: Row, took: number | undefined, live: boolean): string {
	const time = took == null ? '' : secs(took)
	switch (r.state) {
		case 'succeeded':
			return time || 'Done'
		case 'failed':
			return time ? `Failed · ${time}` : 'Failed'
		case 'running':
			return time ? `Running · ${time}` : 'Running'
		case 'skipped':
			return 'Skipped'
		case 'cancelled':
			return 'Cancelled'
		default:
			return live ? 'Waiting' : 'Not reached'
	}
}

/** The steps of a deploy. selected is the key of the row whose log shows. */
export function Steps({
	list,
	now,
	live,
	selected,
	onSelect,
}: {
	list: Row[]
	now: number
	/** The deploy is still going, so a step not started is waiting. */
	live: boolean
	selected?: string
	onSelect: (key: string) => void
}) {
	const tops = list.filter((r) => !r.parent)
	// Up to eight stand in one row; more take two even ones.
	const n = tops.length > 8 ? Math.ceil(tops.length / 2) : Math.max(tops.length, 1)
	const open = tops.find(
		(r) => r.key === selected || list.some((p) => p.key === selected && p.parent === r.key),
	)
	const parts = open ? list.filter((p) => p.parent === open.key) : []
	return (
		<section
			aria-label="Steps"
			className="border-t border-line px-5.5 py-4.5 @max-dash-m/page:px-4 @max-stage-s:py-2.5"
		>
			<div
				data-match="pipeline"
				style={{ '--n': n } as React.CSSProperties}
				className="grid grid-cols-row-n gap-2 @max-stage:grid-cols-3 @max-stage-s:grid-cols-1 @max-stage-s:gap-0"
			>
				{tops.map((r, i) => {
					const mine = list.filter((p) => p.parent === r.key)
					const { took } = timesOf(r, now)
					// A step made only of its parts has no log of its own: it shows its first part that matters.
					const target = r.synthetic
						? (mine.find((p) => p.state === 'failed') ?? mine.find((p) => p.state === 'running') ?? mine[0])
						: r
					const reached = r.state !== 'idle' && !(r.state === 'waiting' && mine.length === 0)
					const last = i === tops.length - 1
					return (
						<button
							key={r.key}
							type="button"
							disabled={!reached || !target}
							aria-pressed={open?.key === r.key}
							onClick={() => target && onSelect(target.key)}
							data-match="step"
							style={
								r.state === 'succeeded' ? ({ '--thread': 'var(--ok)' } as React.CSSProperties) : undefined
							}
							className={cn(
								'relative isolate flex min-w-0 flex-col items-center gap-1.25 rounded-10 px-1.25 py-2.5 text-center disabled:cursor-default disabled:text-ink-3',
								'enabled:hover:bg-fill aria-pressed:bg-fill aria-pressed:shadow-edge',
								'@max-stage-s:grid @max-stage-s:grid-cols-stage @max-stage-s:gap-2.5 @max-stage-s:p-1.75 @max-stage-s:text-left',
								!last && 'stage-thread',
								!last && (i + 1) % n === 0 && '@stage:stage-thread-off',
								(i + 1) % 3 === 0 && '@max-stage:stage-thread-off',
								!last && '@max-stage-s:stage-thread-down',
							)}
						>
							<span
								className={cn(
									'grid size-8 shrink-0 place-items-center rounded-pill bg-fill text-ink-3',
									r.state === 'succeeded' && 'bg-ok-soft text-ok-ink',
									r.state === 'running' && 'bg-brand-soft text-brand',
									r.state === 'failed' && 'bg-err-soft text-err-ink',
								)}
							>
								<Glyph
									name={ICON[r.state]}
									className={r.state === 'running' ? 'motion-safe:animate-spin' : undefined}
								/>
							</span>
							<b className="max-w-full text-more font-badge-s wrap-anywhere">{r.label}</b>{' '}
							<small
								className={cn('text-fine text-ink-3 tabular-nums', r.state === 'failed' && 'text-err-ink')}
							>
								{words(r, took, live)}
							</small>
						</button>
					)
				})}
			</div>
			{parts.length > 0 && (
				<ul
					aria-label={`The parts of ${open?.label}`}
					className="m-0 mt-3 flex list-none flex-wrap gap-2 p-0"
				>
					{parts.map((p) => {
						const t = timesOf(p, now)
						return (
							<li key={p.key} className="min-w-0">
								<button
									type="button"
									aria-pressed={selected === p.key}
									onClick={() => onSelect(p.key)}
									className="flex max-w-full flex-wrap items-center gap-x-2 gap-y-0.5 rounded-lg border border-line-strong bg-surface px-3 py-1.75 text-left text-more hover:bg-fill aria-pressed:border-brand aria-pressed:bg-brand-soft aria-pressed:text-brand"
								>
									<Glyph
										name={ICON[p.state]}
										size="sm"
										className={cn(
											'shrink-0',
											p.state === 'succeeded' && 'text-ok-ink',
											p.state === 'failed' && 'text-err-ink',
											p.state === 'running' && 'motion-safe:animate-spin',
										)}
									/>
									<span className="min-w-0 wrap-anywhere">
										{p.label}
										{p.sub && <span className="text-ink-3"> {p.sub}</span>}
									</span>{' '}
									<small className="text-fine text-ink-3 tabular-nums">
										{words(p, t.took, live)}
										{t.waited >= 1 && `, waited ${secs(t.waited)} ${WAITED_FOR[open?.key ?? ''] ?? 'first'}`}
										{p.state === 'skipped' && p.message && `: ${p.message}`}
									</small>
								</button>
							</li>
						)
					})}
				</ul>
			)}
			{/* What makes a step safe, for the one chosen. */}
			{open?.sub && <p className="mt-3 text-fine text-ink-3">{`${open.label}: ${open.sub}.`}</p>}
		</section>
	)
}
