// The one place a part is chosen (redesign/app-settings bar47, #2463): across the top of Settings,
// Logs, Metrics, Terminal, Variables and Database, so it means the same everywhere and what it
// changes is right under it. An app with one part has nothing to choose, and no bar.
// Tokens only: src/test/drift.test.ts holds this file to it.
import type { ReactNode } from 'react'
import type { MapPart } from '@/api/app-map'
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

function Choice({
	href,
	on,
	mark,
	name,
	children,
}: {
	href: string
	on: boolean
	mark: ReactNode
	name: string
	children: ReactNode
}) {
	return (
		<Go
			href={href}
			aria-current={on ? 'true' : undefined}
			data-match={on ? 'part-choice-on' : 'part-choice'}
			className={cn(
				'flex min-w-0 items-center gap-2.5 rounded-10 px-2.75 py-2.25 text-ink-2 transition-colors',
				on ? 'bg-surface shadow-panel outline-2 -outline-offset-2 outline-brand' : 'hover:bg-fill',
			)}
		>
			{mark}
			<span className="min-w-0">
				<b className="block truncate text-ui font-name text-ink">{name}</b>
				<small className="flex items-center gap-1.5 text-fine text-ink-3">{children}</small>
			</span>
		</Go>
	)
}

/** The bar. `href` gives the address for a part, or for all of them. */
export function PartBar({
	app,
	parts,
	current,
	href,
	all = true,
}: {
	app: string
	parts: MapPart[]
	/** The part shown; none is all of the app. */
	current?: string
	href: (part?: MapPart) => string
	/** Offer the whole app first; a page that shows one part at a time does not. */
	all?: boolean
}) {
	const own = parts.filter((p) => !p.outside)
	if (own.length < 2) return null
	return (
		<nav
			aria-label="Which part"
			data-match="part-bar"
			className="mb-5 grid grid-cols-parts gap-1 rounded-14 bg-fill-2 p-1.25 max-sm:grid-cols-2"
		>
			{all && (
				<Choice href={href()} on={!current} name={`All of ${app}`} mark={<AppTile name={app} small />}>
					{own.length} parts
				</Choice>
			)}
			{own.map((p) => {
				const says = partSays(p)
				return (
					<Choice
						key={p.id}
						href={href(p)}
						on={p.id === current || p.name === current}
						name={p.name}
						mark={
							<span className="grid size-7.25 shrink-0 place-items-center rounded-lg bg-brand-soft">
								<PartIcon role={p.role} className="text-brand" />
							</span>
						}
					>
						<Dot tone={says.tone} className="size-1.75" />
						<span className="truncate">{says.text}</span>
					</Choice>
				)
			})}
		</nav>
	)
}
