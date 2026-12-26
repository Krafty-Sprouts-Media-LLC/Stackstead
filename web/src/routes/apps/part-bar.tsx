// The one place a part is chosen (redesign/app-settings bar47, #2463): across the top of Settings,
// Logs, Metrics, Terminal, Variables and Database, so it means the same everywhere and what it
// changes is right under it. An app with one part has nothing to choose, and no bar.
// Tokens only: src/test/drift.test.ts holds this file to it.
import type { ReactNode } from 'react'
import type { MapPart } from '@/api/app-map'
import type { Environment } from '@/api/apps'
import { Dot, type DotTone } from '@/components/dot'
import { Go } from '@/components/link'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { PartIcon, partState } from '@/routes/apps/parts-map'

/** What a part is, for someone who did not build the app. */
const ROLE: Record<MapPart['role'], string> = {
	web: 'Website',
	worker: 'Background work',
	job: 'Runs at set times',
	database: 'Database',
	cache: 'Fast storage',
	search: 'Search',
	files: 'Files',
	proxy: 'Front door',
}

/** Memory it is nearly out of: the same share the Metrics page warns at. */
const lowOnMemory = (p: MapPart) => !!p.limitBytes && p.memBytes / p.limitBytes > 0.85

/** The line under a part's name: its trouble when it has some, else what it is. */
export function partSays(p: MapPart): { text: string; tone: DotTone } {
	const st = partState(p)
	if (st.tone === 'ok' && lowOnMemory(p)) return { text: 'Low on memory', tone: 'warn' }
	return { text: st.tone === 'ok' ? ROLE[p.role] : st.word, tone: st.tone }
}

/** One choice of the bar: a link when it has an address, a button when it is chosen in place, else not to be chosen. */
export function Choice({
	href,
	onClick,
	on,
	mark,
	name,
	children,
}: {
	href?: string
	onClick?: () => void
	on: boolean
	mark: ReactNode
	name: string
	children: ReactNode
}) {
	const look = cn(
		'flex min-w-0 items-center gap-2.5 rounded-10 px-2.75 py-2.25 text-left text-ink-2 transition-colors',
		on
			? 'bg-surface shadow-panel outline-2 -outline-offset-2 outline-brand'
			: (href || onClick) && 'hover:bg-fill',
	)
	const inside = (
		<>
			{mark}
			<span className="min-w-0">
				<b className="block truncate text-ui font-name text-ink">{name}</b>{' '}
				<small className="flex items-center gap-1.5 text-fine text-ink-3">{children}</small>
			</span>
		</>
	)
	const match = on ? 'part-choice-on' : 'part-choice'
	if (href)
		return (
			<Go href={href} aria-current={on ? 'true' : undefined} data-match={match} className={look}>
				{inside}
			</Go>
		)
	return (
		<button
			type="button"
			aria-pressed={on}
			disabled={!onClick}
			onClick={onClick}
			data-match={match}
			className={look}
		>
			{inside}
		</button>
	)
}

/** The row the choices stand in. */
export function ChoiceBar({ label, bare, children }: { label: string; bare?: boolean; children: ReactNode }) {
	return (
		<nav
			aria-label={label}
			data-match="part-bar"
			className={cn(
				'grid grid-cols-parts gap-1 rounded-14 bg-fill-2 p-1.25 max-sm:grid-cols-2',
				!bare && 'mb-5',
			)}
		>
			{children}
		</nav>
	)
}

/** The square an icon stands in, before a choice's name. */
export const ChoiceMark = ({ children }: { children: ReactNode }) => (
	<span className="grid size-7.25 shrink-0 place-items-center rounded-lg bg-brand-soft">{children}</span>
)

/** The app's parts as its environment lists them, for the bar while its map is not read, or cannot be. */
export function standIn(env?: Environment): MapPart[] {
	return (env?.services ?? []).map((s) => ({
		id: s.id,
		name: s.name,
		kind: s.kind === 'database' ? 'database' : 'app',
		role: s.kind === 'database' ? 'database' : 'web',
		replicas: 1,
		status: s.status,
		port: 0,
		public: false,
		domains: [],
		memBytes: 0,
		limitBytes: 0,
		cpuPct: null,
		reaches: [],
	}))
}

/** What the bar says of a stand-in: only its state, as what it does is not known. */
export const stateOnly = (p: MapPart) => {
	const st = partState(p)
	return { text: st.word, tone: st.tone }
}

/** The bar. `href` gives the address for a part, or for all of them. */
export function PartBar({
	app,
	parts,
	current,
	href,
	all = true,
	allSays,
	may,
	says,
	bare,
}: {
	app: string
	parts: MapPart[]
	/** The part shown; none is all of the app. */
	current?: string
	href: (part?: MapPart) => string
	/** Offer the whole app first; a page that shows one part at a time does not. */
	all?: boolean
	/** The line under the whole app; how many parts it has when absent. */
	allSays?: string
	/** Whether a part can be chosen here; every one when absent. */
	may?: (part: MapPart) => boolean
	/** What this page has to say about a part, in place of its usual line. */
	says?: (part: MapPart) => { text: string; tone: DotTone } | undefined
	/** No space of its own under it: the page lays its blocks out with a gap. */
	bare?: boolean
}) {
	const own = parts.filter((p) => !p.outside)
	if (own.length < 2) return null
	return (
		<ChoiceBar label="Which part" bare={bare}>
			{all && (
				<Choice href={href()} on={!current} name={`All of ${app}`} mark={<AppTile name={app} small />}>
					{allSays ?? `${own.length} parts`}
				</Choice>
			)}
			{own.map((p) => {
				const line = says?.(p) ?? partSays(p)
				return (
					<Choice
						key={p.id}
						href={may && !may(p) ? undefined : href(p)}
						on={p.id === current || p.name === current}
						name={p.name}
						mark={
							<ChoiceMark>
								<PartIcon role={p.role} className="text-brand" />
							</ChoiceMark>
						}
					>
						<Dot tone={line.tone} className="size-1.75" />
						<span className="truncate">{line.text}</span>
					</Choice>
				)
			})}
		</ChoiceBar>
	)
}
