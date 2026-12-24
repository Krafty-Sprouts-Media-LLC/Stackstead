// What each part uses (redesign/v10 diagnostics.js .usage81), one row per part: CPU, memory against
// its limit, each with its line over the page's range, and its restarts today. A part's name opens
// its own charts; Logs shows its lines.
import type { ReactNode } from 'react'
import type { MapPart } from '@/api/app-map'
import type { ServiceMetrics } from '@/api/observe'
import { Chart7 } from '@/components/chart7'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump, Panel } from '@/components/panel'
import { StateWord } from '@/components/state'
import { cn } from '@/lib/utils'
import { atOf, last, mbWords } from '@/routes/apps/metric-card'
import { partState } from '@/routes/apps/parts-map'

/** What a part is, in a few words, under its name. */
const WHAT: Record<MapPart['role'], string> = {
	web: 'Answers visitors',
	worker: 'Works in the background',
	job: 'Runs on a schedule',
	database: 'Run by Stackstead',
	cache: 'Run by Stackstead',
	search: 'Search',
	files: 'Files',
	proxy: 'In front of the app',
}

/** A part's icon (the v7 drawing partIcon), by what it does. */
const ICON: Record<MapPart['role'], GlyphName> = {
	web: 'globe',
	worker: 'cog',
	job: 'clock',
	database: 'database',
	cache: 'zap',
	search: 'search',
	files: 'files',
	proxy: 'proxy',
}

/** The word over a figure. */
const Cap = ({ children }: { children: ReactNode }) => (
	<small className="mb-0.5 block text-fine text-ink-3">{children}</small>
)

/** The panel. `metrics` and `day` are each part's readings over the range and over today, once read. */
export function ResourceUse({
	parts,
	metrics,
	day,
	cpus,
	detail,
	chartsOf,
	settingsHref,
	onLogs,
}: {
	parts: MapPart[]
	metrics: Map<string, ServiceMetrics | undefined>
	/** The last 24 hours, for the restarts since midnight. */
	day: Map<string, ServiceMetrics | undefined>
	/** How many CPUs the server has. */
	cpus?: number
	/** The part whose own charts are open. */
	detail?: string
	/** The address of a part's own charts. */
	chartsOf: (name: string) => string
	settingsHref: string
	/** Shows a part's lines; absent for someone who may not read output. */
	onLogs?: (name: string) => void
}) {
	const today = new Date()
	today.setHours(0, 0, 0, 0)
	return (
		<Panel
			title="Resource use by part"
			match="usage"
			action={<Jump href={settingsHref}>Sizes in Settings</Jump>}
		>
			{parts.map((p) => {
				const m = metrics.get(p.id)
				const cpu = last(m?.cpu.avg)
				const mem = last(m?.mem.avg)
				const limit = m?.memLimitBytes || p.limitBytes
				const st = partState(p)
				const bad = st.tone === 'err'
				const near = !!limit && mem != null && mem / limit > 0.85
				const read = day.get(p.id)
				const restarts = read?.deaths.filter((d) => Date.parse(d.at) >= today.getTime()).length
				return (
					<article
						key={p.id}
						data-match={bad ? 'usage-row-bad' : 'usage-row'}
						className="grid grid-cols-usage items-center gap-x-6 gap-y-3 border-t border-line px-5.5 py-3.25 text-ui @max-dash-m/page:px-4 @max-stage:grid-cols-2"
					>
						<div className="grid min-w-0 justify-items-start gap-0.5 @max-stage:col-span-full">
							<Go
								href={chartsOf(p.name)}
								aria-current={detail === p.name ? 'true' : undefined}
								className="flex max-w-full items-center gap-1.75 font-name hover:text-brand aria-current:text-brand"
							>
								<Glyph name={ICON[p.role]} size="sm" />
								<span className="min-w-0 wrap-anywhere">{p.name}</span>
							</Go>
							<span className="text-fine text-ink-3">{WHAT[p.role]}</span>
							<StateWord tone={st.tone} className="text-fine">
								{st.word}
							</StateWord>
						</div>
						<div className="min-w-0">
							<Cap>CPU</Cap>
							<p className="mb-1.5 flex flex-wrap items-baseline gap-x-1.5">
								<b className="font-name tabular-nums">{cpu == null ? '—' : `${Math.round(cpu)}%`}</b>
								{cpus ? (
									<span className="text-fine text-ink-3">
										of {cpus} {cpus === 1 ? 'CPU' : 'CPUs'}
									</span>
								) : null}
							</p>
							<Chart7
								name={`${p.name}: CPU`}
								values={m?.cpu.avg ?? []}
								h={36}
								fmt={(v) => `${v.toFixed(0)}% CPU`}
								at={atOf(m)}
							/>
						</div>
						<div className="min-w-0">
							<Cap>Memory</Cap>
							<p className="mb-1.5 flex flex-wrap items-baseline gap-x-1.5">
								<b className={cn('font-name tabular-nums', bad ? 'text-err-ink' : near && 'text-warn-ink')}>
									{mem == null ? '—' : mbWords(mem)}
								</b>
								{limit ? <span className="text-fine text-ink-3">of {mbWords(limit)}</span> : null}
							</p>
							<Chart7
								name={`${p.name}: memory`}
								values={m?.mem.avg ?? []}
								h={36}
								tone={bad ? 'bad' : 'brand'}
								max={limit ? limit * 1.08 : undefined}
								limit={limit || undefined}
								fmt={mbWords}
								at={atOf(m)}
							/>
						</div>
						<div>
							<Cap>Restarts today</Cap>
							<b className={cn('font-name tabular-nums', bad && !!restarts && 'text-err-ink')}>
								{restarts ?? '—'}
							</b>
						</div>
						{onLogs && (
							<button
								type="button"
								aria-label={`Logs of ${p.name}`}
								className="justify-self-end font-jump text-brand hover:text-brand-2 hover:underline"
								onClick={() => onLogs(p.name)}
							>
								Logs
							</button>
						)}
					</article>
				)
			})}
			<p className="border-t border-line px-5.5 py-3 text-fine text-ink-3 @max-dash-m/page:px-4">
				The dashed red line is the part's memory limit: above it, the part is restarted. Kept 7 days at one
				point a minute, then 30 days at one an hour.
			</p>
		</Panel>
	)
}
