// The Timeline beside an app's Performance (redesign/v10 diagnostics.js events81): its latest deploys
// and the times a part stopped, six at most. Pressing one shows the log around it.
import { Glyph, type GlyphName } from '@/components/glyph'
import { Jump, Panel, SymbolTile } from '@/components/panel'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import type { PerfRange } from '@/routes/home/overview-performance'

/** A deploy or a stop. */
export interface TimelineMoment {
	key: string
	/** In milliseconds. */
	at: number
	bad: boolean
	icon: GlyphName
	title: string
	/** What it is, after its time: "Deployment", "Exit code 137". */
	kind: string
	/** Its words on the chart. */
	tip: string
}

const SHOWN = 6

/** The panel. Until the deploys and stops are read it says it is looking, never that there are none. */
export function Timeline({
	moments,
	read,
	failed,
	range,
	chosen,
	onPick,
	deploymentsHref,
}: {
	/** Newest first, inside the range. */
	moments: TimelineMoment[]
	read: boolean
	failed: boolean
	range: PerfRange
	/** The key of the moment the log is showing. */
	chosen?: string
	/** Shows the log around a moment; absent for someone who may not read output. */
	onPick?: (m: TimelineMoment) => void
	deploymentsHref: string
}) {
	const inside = (m: TimelineMoment) => (
		<>
			<SymbolTile name={m.icon} tone={m.bad ? 'err' : 'ok'} round />
			<span className="min-w-0 flex-1">
				<b className="line-clamp-2 text-ui font-name wrap-anywhere">{m.title}</b>
				<small className="mt-1 block text-fine leading-small8 text-ink-3">
					{when(new Date(m.at).toISOString())} · {m.kind}
				</small>
			</span>
		</>
	)
	const row = 'flex w-full min-w-0 items-center gap-2.75 rounded-9 p-2.75 text-left'
	return (
		<Panel
			title="Timeline"
			match="timeline"
			className="flex flex-col"
			action={<span className="text-note text-ink-3">Last {range}</span>}
		>
			<ul className="px-3">
				{moments.slice(0, SHOWN).map((m) => (
					<li key={m.key}>
						{onPick ? (
							<button
								type="button"
								data-match="moment"
								aria-pressed={chosen === m.key}
								data-tip="Show the log around it"
								className={cn(row, 'hover:bg-fill aria-pressed:bg-brand-soft')}
								onClick={() => onPick(m)}
							>
								{inside(m)}
								<Glyph name="right" size="sm" className="shrink-0" />
							</button>
						) : (
							<div className={row}>{inside(m)}</div>
						)}
					</li>
				))}
			</ul>
			{moments.length === 0 && (
				<p className="px-5.5 py-6.25 text-center text-ink-3">
					{failed
						? 'The deploys could not be read.'
						: read
							? 'No deployments or stops in this time.'
							: 'Looking…'}
				</p>
			)}
			<footer className="mt-2.5 border-t border-line px-5.5 py-3.5 @max-dash-m/page:px-4">
				<Jump href={deploymentsHref}>Deployment history</Jump>
			</footer>
		</Panel>
	)
}
