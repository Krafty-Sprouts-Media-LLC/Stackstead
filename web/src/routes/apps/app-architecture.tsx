// An app's Architecture (redesign/v10 overview.js architecture81, orbit.js orbitTools82): its parts
// as Orbit, Map or List in one panel, with the count beside the heading, Pause beside the switch
// while Orbit moves, and at the foot where its code comes from and Manage parts. It opens on Orbit
// when Orbit can draw the app legibly, on List above ten parts, else on Map; a choice is kept per
// app in this browser. Narrower than 570px the classic map is a list already, so the switch offers
// Orbit and List there. Orbit starts paused for reduced motion.
import { useLayoutEffect, useRef, useState } from 'react'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump, Panel } from '@/components/panel'
import { cn } from '@/lib/utils'
import { ArchMap, type ArchPart } from '@/routes/apps/arch-map'
import { Orbit } from '@/routes/apps/orbit'
import { type ArchView, ORBIT_MAX_PARTS, openingView, orbitShape } from '@/routes/apps/orbit-shape'

/** The person's own view for an app, kept in this browser. Reading or writing can fail; the page still works. */
function keptView(app: string): ArchView | null {
	try {
		const v = window.localStorage.getItem(`stackstead.architecture.${app}`)
		return v === 'orbit' || v === 'map' || v === 'list' ? v : null
	} catch {
		return null
	}
}
function keepView(app: string, v: ArchView) {
	try {
		window.localStorage.setItem(`stackstead.architecture.${app}`, v)
	} catch {
		// Not kept: the choice lasts this visit only.
	}
}

const stillByDefault = () =>
	typeof window !== 'undefined' &&
	typeof window.matchMedia === 'function' &&
	window.matchMedia('(prefers-reduced-motion: reduce)').matches

const SOURCE = 'inline-flex min-w-0 items-center gap-1.75'

/** The repository and branch, or the image, with its icon. */
function SourceLabel({ label, git }: { label: string; git: boolean }) {
	return (
		<>
			<Glyph name={git ? 'branch' : 'box'} size="sm" className="text-ink-3" />
			<span className={cn('truncate', !git && 'font-mono')}>{label}</span>
		</>
	)
}

/** The Architecture panel. `source` is where the code comes from, with its settings' address for those who may open them. */
export function Architecture({
	appId,
	appName,
	parts,
	selected,
	onSelect,
	spark,
	rpm,
	source,
	manage,
	empty,
	age,
}: {
	appId: string
	appName: string
	parts: ArchPart[]
	selected: string | null
	onSelect: (id: string) => void
	spark: (id: string) => (number | null)[] | undefined
	rpm?: number
	source?: { label: string; href?: string; git: boolean }
	/** Manage parts: the app's parts in its settings, for those who may change them. */
	manage?: string
	/** What shows in place of the parts when there are none. */
	empty?: React.ReactNode
	/** How many run, and how old the figures are, at the foot. */
	age?: React.ReactNode
}) {
	const shape = orbitShape(parts)
	const [chosen, setChosen] = useState<ArchView | null>(() => keptView(appId))
	const view = openingView(parts, shape, chosen)
	const [paused, setPaused] = useState(stillByDefault)
	const box = useRef<HTMLDivElement>(null)
	const [narrow, setNarrow] = useState(false)

	// The panel's own width decides, not the window's (redesign/v10 orbitHeader82).
	useLayoutEffect(() => {
		const el = box.current
		if (!el || typeof ResizeObserver === 'undefined') return
		// Not measured yet (0) is not narrow.
		const look = () => {
			const w = el.getBoundingClientRect().width
			setNarrow(w > 0 && w <= 570)
		}
		look()
		const ro = new ResizeObserver(look)
		ro.observe(el)
		return () => ro.disconnect()
	}, [])

	// Reduced motion asked for while the page is open: Orbit stops.
	useLayoutEffect(() => {
		if (typeof window.matchMedia !== 'function') return
		const m = window.matchMedia('(prefers-reduced-motion: reduce)')
		const on = () => m.matches && setPaused(true)
		m.addEventListener?.('change', on)
		return () => m.removeEventListener?.('change', on)
	}, [])

	const shown: ArchView = view === 'map' && narrow ? 'list' : view
	const choose = (v: ArchView) => {
		setChosen(v)
		keepView(appId, v)
	}
	const options: [ArchView, string, 'orbit' | 'map' | 'list'][] = []
	if (shape) options.push(['orbit', 'Orbit', 'orbit'])
	if (!narrow) options.push(['map', 'Map', 'map'])
	options.push(['list', 'List', 'list'])

	return (
		<div ref={box} className="min-w-0">
			<Panel
				v7="architecture"
				className="flex h-full min-h-auto flex-col"
				label="Architecture"
				title="Architecture"
				count={parts.length}
				action={
					parts.length > 0 && (
						<div className="flex max-w-full items-center gap-2.25 @max-orbit-s:gap-0.5">
							{shown === 'orbit' && (
								<button
									type="button"
									onClick={() => setPaused((x) => !x)}
									aria-label={paused ? 'Play animation' : 'Pause animation'}
									title={paused ? 'Play animation' : 'Pause animation'}
									className="grid size-7.75 shrink-0 place-items-center rounded-8 text-ink-2 hover:bg-brand-soft hover:text-brand"
								>
									<Glyph name={paused ? 'play' : 'pause'} size="sm" />
								</button>
							)}
							{/* The switch (redesign/v10 .switch8): a well with the chosen view lifted out of it. */}
							{/* biome-ignore lint/a11y/useSemanticElements: a row of toggle buttons, not a form; a fieldset would bring a form's meaning. */}
							<div
								role="group"
								aria-label="Architecture view"
								className="inline-flex max-w-full flex-wrap items-stretch gap-0.75 rounded-seg border border-line bg-fill p-0.75"
							>
								{options.map(([id, name, icon]) => (
									<button
										key={id}
										type="button"
										aria-pressed={shown === id}
										onClick={() => choose(id)}
										className="inline-flex min-h-7 items-center justify-center gap-1.5 rounded-7 px-2.5 py-1.25 text-note font-medium text-ink-2 hover:bg-surface hover:text-brand aria-pressed:bg-surface aria-pressed:text-brand aria-pressed:shadow-xs aria-pressed:ring-1 aria-pressed:ring-line @max-arch-s:px-2 @max-arch-s:text-fine @max-orbit-xs:px-1.5"
									>
										<Glyph name={icon} size="sm" className="@max-orbit-xs:hidden" />
										{name}
									</button>
								))}
							</div>
						</div>
					)
				}
			>
				{parts.length === 0 ? (
					<div className="flex-1 border-y border-line px-5.5 py-9 text-center text-ink-2">{empty}</div>
				) : shown === 'orbit' && shape ? (
					<Orbit
						shape={shape}
						parts={parts}
						appName={appName}
						selected={selected}
						onSelect={onSelect}
						paused={paused}
						spark={spark}
						rpm={rpm}
					/>
				) : (
					<ArchMap parts={parts} selected={selected} onSelect={onSelect} list={shown === 'list'} rpm={rpm} />
				)}
				<footer className="flex flex-wrap items-center gap-2.25 px-5.5 py-3.5 text-note text-ink-2 @max-dash-m/page:px-4">
					{source &&
						(source.href ? (
							<Go href={source.href} className={cn(SOURCE, 'hover:text-brand')}>
								<SourceLabel {...source} />
							</Go>
						) : (
							<span className={SOURCE}>
								<SourceLabel {...source} />
							</span>
						))}
					{!shape && parts.length > ORBIT_MAX_PARTS && (
						<span className="text-ink-3">Orbit draws up to {ORBIT_MAX_PARTS} parts.</span>
					)}
					{age && <span className="flex flex-wrap items-center gap-x-2.25 text-ink-3">{age}</span>}
					{manage && (
						<Jump href={manage} className="ml-auto">
							Manage parts
						</Jump>
					)}
				</footer>
			</Panel>
		</div>
	)
}
