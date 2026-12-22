// An app's Orbit (redesign/v10 orbit.js, orbit-topology.js, orbit.css; IMPLEMENTATION.md section 4):
// its parts around the one visitors reach, or in two rows when several run code, with a line for
// each declared link. Lines are measured from the parts as drawn, again whenever the board's size
// changes. Only the chosen part's lines move: their dots are decoration, a sign of the link, never
// a request. Pause stops them, and Orbit starts paused for reduced motion. Each part shows what it
// uses now and its CPU over the last hour, with a gap wherever nothing was measured.
import { type CSSProperties, useLayoutEffect, useRef, useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { Dot } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { trendArea, trendPath } from '@/components/trend-chart'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import type { OrbitShape } from '@/routes/apps/orbit-shape'
import { fmt, PartIcon, partState } from '@/routes/apps/parts-map'

/** A part with the state its card shows (parts-map's ShownPart: an alert's or a failed deploy's word). */
export type OrbitPart = MapPart & { why?: string }

/** A part's colour by what it does (redesign/v10 orbit.js orbitHues82). A failing part is red. */
export function hueOf(p: MapPart): string {
	if (partState(p).tone === 'err') return 'var(--err)'
	switch (p.role) {
		case 'database':
		case 'proxy':
			return 'var(--o-blue)'
		case 'cache':
			return 'var(--o-red)'
		case 'search':
			return 'var(--o-violet)'
		case 'files':
			return 'var(--o-amber)'
		case 'worker':
		case 'job':
			return 'var(--o-teal)'
		default:
			return 'var(--brand)'
	}
}

const hue = (p: MapPart) => ({ '--hue': hueOf(p) }) as CSSProperties

/** What a part's card says under its name: what it uses now, else its state. */
export function orbitMeta(p: OrbitPart): string {
	if (p.outside) return 'External'
	const st = partState(p)
	if (st.tone !== 'ok' || p.cpuPct == null) return p.why && st.tone !== 'ok' ? p.why : st.word
	return `${Math.round(p.cpuPct)}% CPU · ${fmt(p.memBytes)}`
}

/** A part's name, with its id when two parts share it (redesign/v10 orbit.js label). */
const labelOf = (p: MapPart, parts: MapPart[]) =>
	parts.some((x) => x !== p && x.name === p.name) ? `${p.name} · ${p.id.slice(0, 6)}` : p.name

/** A small CPU line, broken where nothing was measured; nothing at all with fewer than two points. */
export function Spark({ values, label }: { values?: (number | null)[]; label: string }) {
	const known = (values ?? []).filter((v): v is number => v != null)
	if (known.length < 2 || !values) return <span className="block h-7 @orbit-l:h-8" aria-hidden />
	const low = Math.min(...known)
	const high = Math.max(...known)
	const span = Math.max(high - low, 0.01)
	return (
		<svg
			viewBox="0 0 1000 180"
			preserveAspectRatio="none"
			role="img"
			aria-label={label}
			className="block h-7 w-full overflow-visible text-hue @orbit-l:h-8"
		>
			<path d={trendArea(values, low - span * 0.15, high)} className="fill-current opacity-15" />
			<path
				d={trendPath(values, low - span * 0.15, high)}
				className="fill-none stroke-current"
				strokeWidth={1.6}
				vectorEffect="non-scaling-stroke"
				strokeLinejoin="round"
			/>
		</svg>
	)
}

/** One line on the board, between two measured boxes. */
interface Route {
	key: string
	d: string
	end: [number, number]
	hue: string
	active: boolean
}

/** Orbit. `spark` gives a part's CPU over the last hour; `rpm` the requests a minute now, when known. */
export function Orbit({
	shape,
	parts,
	appName,
	selected,
	onSelect,
	paused,
	spark,
	rpm,
}: {
	shape: OrbitShape
	parts: OrbitPart[]
	appName: string
	selected: string | null
	onSelect: (id: string) => void
	paused: boolean
	spark: (id: string) => (number | null)[] | undefined
	rpm?: number
}) {
	const board = useRef<HTMLDivElement>(null)
	const svg = useRef<SVGSVGElement>(null)
	const [routes, setRoutes] = useState<Route[]>([])
	const [box, setBox] = useState({ w: 0, h: 0 })
	const byId = new Map(parts.map((p) => [p.id, p]))
	const incoming = parts.some((p) => p.public)
	const edgeKey = shape.edges.map((e) => e.join('>')).join(' ')
	const failedKey = parts.map((p) => `${p.id}:${partState(p).tone}`).join(' ')

	// biome-ignore lint/correctness/useExhaustiveDependencies: redrawn when the links, a part's state or the choice change; read through the DOM.
	useLayoutEffect(() => {
		const el = board.current
		if (!el) return
		const draw = () => {
			const origin = el.getBoundingClientRect()
			if (!origin.width) return
			const at = (key: string) => {
				const node = el.querySelector<HTMLElement>(`[data-orbit-key="${CSS.escape(key)}"]`)
				const r = (node?.querySelector<HTMLElement>('[data-orbit-anchor]') ?? node)?.getBoundingClientRect()
				if (!r) return null
				return {
					x: r.left - origin.left + r.width / 2,
					y: r.top - origin.top + r.height / 2,
					w: r.width,
					h: r.height,
				}
			}
			const narrow = origin.width < 480
			const out: Route[] = []
			for (const [from, to] of shape.edges) {
				const a = at(from)
				const b = at(to)
				const target = byId.get(to)
				if (!a || !b || !target) continue
				const source = byId.get(from)
				const bad = partState(target).tone === 'err' || (source && partState(source).tone === 'err')
				let { x, y } = a
				let xx = b.x
				let yy = b.y
				let d: string
				if (from === 'visitors') {
					y += a.h / 2
					yy -= b.h / 2
					d = `M${x} ${y} C${x} ${y + 18} ${xx} ${yy - 18} ${xx} ${yy}`
				} else if (Math.abs(y - yy) < 40 && !narrow) {
					// Side by side: from the near edge of each, bowing above them when far apart.
					const dx = Math.sign(xx - x) || 1
					x += (dx * a.w) / 2
					xx -= (dx * b.w) / 2
					const bend = shape.radial || Math.abs(xx - x) <= 100 ? 0 : -Math.max(a.h, b.h)
					d = `M${x} ${y} C${x + dx * 16} ${y + bend} ${xx - dx * 16} ${yy + bend} ${xx} ${yy}`
				} else if (shape.radial && !narrow) {
					// Around the middle part: out sideways, into the part's near side.
					xx -= (Math.sign(xx - x) * b.w) / 2
					const mx = (x + xx) / 2
					d = `M${x} ${y} C${mx} ${y} ${mx} ${yy} ${xx} ${yy}`
				} else {
					// One row to the next: down from the bottom edge, into the top edge.
					const dy = Math.sign(yy - y) || 1
					y += (dy * a.h) / 2
					yy -= (dy * b.h) / 2
					// From the middle part, below its name and figures, never through them.
					if (from === shape.hub.id && dy > 0) y += 64
					const mid = (y + yy) / 2
					d = `M${x} ${y} C${x} ${mid} ${xx} ${mid} ${xx} ${yy}`
				}
				out.push({
					key: `${from}>${to}`,
					d,
					end: [xx, yy],
					hue: bad ? 'var(--err)' : from === 'visitors' ? 'var(--brand)' : hueOf(target),
					active: !!selected && (from === selected || to === selected),
				})
			}
			setBox({ w: origin.width, h: origin.height })
			setRoutes(out)
		}
		draw()
		if (typeof ResizeObserver === 'undefined') return
		const ro = new ResizeObserver(draw)
		ro.observe(el)
		return () => ro.disconnect()
	}, [edgeKey, failedKey, selected, shape.radial])

	// The dots follow Pause: SMIL is stopped and started on the drawing itself.
	// biome-ignore lint/correctness/useExhaustiveDependencies: routes redrawn start their dots again; pause them too.
	useLayoutEffect(() => {
		const s = svg.current as
			| (SVGSVGElement & { pauseAnimations?: () => void; unpauseAnimations?: () => void })
			| null
		if (paused) s?.pauseAnimations?.()
		else s?.unpauseAnimations?.()
	}, [paused, routes])

	const press = (p: OrbitPart) => {
		const st = partState(p)
		const word = p.outside ? 'External' : st.word
		return {
			type: 'button' as const,
			'data-orbit-key': p.id,
			'aria-pressed': selected === p.id,
			'aria-label': `${labelOf(p, parts)}, ${word}`,
			title: `${labelOf(p, parts)} · ${word}`,
			onClick: () => onSelect(p.id),
		}
	}

	const hub = shape.hub
	const hubState = partState(hub)
	const core = (inRow: boolean) => (
		<button
			key={hub.id}
			{...press(hub)}
			data-v7="orbit-core"
			style={hue(hub)}
			className={cn(
				'group relative flex flex-col items-center rounded-16 outline-offset-6',
				inRow ? 'pt-1 pb-2' : 'px-5 py-1',
			)}
		>
			<span
				data-orbit-anchor
				className={cn(
					'relative grid shrink-0 place-items-center rounded-full orbit-orb',
					inRow ? 'size-19 @max-orbit-s:size-16' : 'size-26 @max-orbit-m:size-21.5',
				)}
			>
				<span
					aria-hidden
					className={cn(
						'absolute -inset-px rounded-full orbit-arc',
						(paused || selected !== hub.id) && 'orbit-still',
						selected !== hub.id && 'opacity-40',
					)}
				/>
				<span className="relative">
					<AppTile name={appName} orb />
					<Dot
						tone={hubState.tone}
						className="absolute -right-0.5 -bottom-0.25 size-2.75 ring-3 ring-surface"
					/>
				</span>
			</span>
			<strong
				className={cn(
					'mt-6.25 max-w-40 truncate text-base leading-5 font-semibold tracking-tight group-hover:text-brand group-aria-pressed:text-brand',
					inRow && 'mt-5 text-sline',
				)}
			>
				{labelOf(hub, parts)}
			</strong>
			<span
				className={cn(
					'mt-0.5 max-w-44 truncate text-fine text-ink-2 tabular-nums @max-orbit-s:max-w-36',
					hubState.tone === 'err' && 'font-medium text-err-ink',
				)}
			>
				{orbitMeta(hub)}
			</span>
		</button>
	)

	const endpoint = (p: OrbitPart, place?: string) => {
		const st = partState(p)
		const bad = st.tone === 'err'
		return (
			<button
				key={p.id}
				{...press(p)}
				data-v7="orbit-part"
				style={hue(p)}
				className={cn(
					'relative isolate flex min-w-0 flex-col gap-1.25 overflow-hidden rounded-14 border border-line-strong bg-surface text-left shadow-xs transition-orbit hover:border-hue hover:shadow-hue aria-pressed:border-hue aria-pressed:shadow-hue',
					// Around the middle part (redesign/v10 .endpoint82), and in two rows (.tier82 .endpoint82).
					shape.radial
						? 'h-25.5 w-full max-w-60.5 px-3.5 pt-3 @orbit-l:h-27.5 @orbit-l:px-4.25 @orbit-l:pt-3.5 @max-orbit-m:h-23 @max-orbit-m:px-2.25 @max-orbit-m:pt-2.5 @max-orbit-s:h-21.5 @max-orbit-s:gap-0.75'
						: 'h-23.75 w-55 max-w-full px-2.75 pt-2.5 pb-0.5 @max-orbit-m:px-2 @max-orbit-m:pt-2.25 @max-orbit-s:h-26.5 @max-orbit-s:items-center @max-orbit-s:gap-0.75 @max-orbit-s:px-0.75 @max-orbit-s:pt-2 @max-orbit-s:text-center',
					bad && 'border-err',
					place,
				)}
			>
				<span className="flex w-full min-w-0 items-center gap-2 leading-5 @max-orbit-m:gap-1.25">
					<span className="grid size-6 shrink-0 place-items-center rounded-7 hue-ground text-hue @max-orbit-m:size-4.75">
						<PartIcon role={p.role} className="size-4 text-hue @max-orbit-m:size-3.5" />
					</span>
					<b className="min-w-0 truncate text-ui font-semibold tracking-tight @orbit-l:text-sline @max-orbit-m:text-fine">
						{labelOf(p, parts)}
					</b>
					<Dot tone={p.outside ? 'off' : st.tone} className="ml-auto shrink-0" />
				</span>
				<span
					className={cn(
						'max-w-full truncate text-fine text-ink-2 tabular-nums @max-orbit-m:text-mini',
						bad && 'font-medium text-err-ink',
					)}
				>
					{orbitMeta(p)}
				</span>
				{p.outside ? (
					<span className="mt-0.75 max-w-full truncate text-mini text-ink-3">
						{p.where ?? 'Off the server'}
					</span>
				) : (
					<span className="mt-auto w-full">
						<Spark values={spark(p.id)} label={`${p.name}: CPU over the last hour`} />
					</span>
				)}
			</button>
		)
	}

	// Around the middle part: the first on the left, the next on the right, and so on.
	const sides = shape.others
	const left = sides.length === 1 ? [] : sides.filter((_, i) => i % 2 === 0)
	const right = sides.length === 1 ? sides : sides.filter((_, i) => i % 2 === 1)
	const rows = Math.max(left.length, right.length, 1)
	const alone = sides.length === 1

	return (
		<div
			ref={board}
			data-v7="orbit"
			data-paused={paused}
			className={cn(
				'relative isolate flex flex-1 flex-col justify-between border-y border-line orbit-ground',
				shape.radial
					? 'min-h-91.5 pt-16 @orbit-l:min-h-95.5'
					: 'min-h-98.25 gap-14 px-4.5 pt-21.5 pb-5.75 @max-orbit-s:min-h-92.5 @max-orbit-s:gap-13.5 @max-orbit-s:px-2 @max-orbit-s:pt-19 @max-orbit-s:pb-4.5',
			)}
		>
			<svg
				ref={svg}
				aria-hidden
				className="pointer-events-none absolute inset-0 -z-10 size-full overflow-visible"
				viewBox={`0 0 ${box.w || 1} ${box.h || 1}`}
			>
				{routes.map((r, i) => (
					<g
						key={r.key}
						data-route={r.key}
						style={{ '--hue': r.hue } as CSSProperties}
						className={cn('text-hue transition-opacity', r.active ? 'opacity-100' : 'opacity-28')}
					>
						<path d={r.d} className="fill-none stroke-current opacity-9" strokeWidth={5} />
						<path d={r.d} className="fill-none stroke-current opacity-65" strokeWidth={1.6} />
						<circle
							cx={r.end[0]}
							cy={r.end[1]}
							r={4}
							className="fill-current stroke-surface"
							strokeWidth={2}
						/>
						{r.active && (
							<>
								<circle r={6} className="fill-current opacity-18">
									<animateMotion
										path={r.d}
										begin={`-${(0.5 + i * 0.71).toFixed(2)}s`}
										dur={`${r.key.startsWith('visitors>') ? 1.75 : 2.5 + i * 0.11}s`}
										repeatCount="indefinite"
										calcMode="paced"
									/>
								</circle>
								<circle r={3} className="fill-current stroke-surface" strokeWidth={1}>
									<animateMotion
										path={r.d}
										begin={`-${(0.5 + i * 0.71).toFixed(2)}s`}
										dur={`${r.key.startsWith('visitors>') ? 1.75 : 2.5 + i * 0.11}s`}
										repeatCount="indefinite"
										calcMode="paced"
									/>
								</circle>
							</>
						)}
					</g>
				))}
			</svg>

			<div
				data-orbit-key={incoming ? 'visitors' : undefined}
				data-v7="orbit-visitors"
				className={cn(
					'absolute left-1/2 flex min-h-0 -translate-x-1/2 items-center justify-center gap-1.75 rounded-30 border border-line-strong bg-surface px-3.25 py-1.75 text-fine leading-4.5 whitespace-nowrap shadow-panel @max-orbit-s:px-1.5 @max-orbit-s:py-1.5 @max-orbit-s:text-mini @max-orbit-s:gap-1',
					shape.radial ? 'top-5.5 @max-orbit-s:top-3' : 'top-3.75',
				)}
			>
				{incoming ? (
					<>
						<Glyph name="globe" size="sm" className="text-brand" />
						<b className="font-semibold">Visitors</b>
						{rpm != null && (
							<span className="border-l border-line pl-2.25 text-ink-2 tabular-nums">
								{Math.round(rpm).toLocaleString('en-US')} req/min
							</span>
						)}
					</>
				) : (
					<span className="text-ink-2">Private app</span>
				)}
			</div>

			{shape.radial ? (
				<div
					className={cn(
						'grid grid-cols-orbit items-center gap-x-6 gap-y-9 px-6 pt-2 pb-9 @max-orbit-m:gap-x-3 @max-orbit-s:grid-cols-2 @max-orbit-s:gap-y-5 @max-orbit-s:px-3 @max-orbit-s:pb-5',
						rows > 1 ? 'grid-rows-2 @max-orbit-s:grid-rows-none' : 'grid-rows-1 @max-orbit-s:grid-rows-none',
					)}
				>
					<div
						className={cn(
							'col-start-2 row-start-1 grid place-items-center pb-11 @max-orbit-s:col-span-2 @max-orbit-s:col-start-1 @max-orbit-s:pb-2',
							// On a phone, two parts above the middle and the rest below it, so no line runs behind a part.
							rows > 1 && 'row-span-2 @max-orbit-s:row-span-1 @max-orbit-s:row-start-2',
						)}
					>
						{core(false)}
					</div>
					{left.map((p, i) =>
						endpoint(
							p,
							cn(
								'col-start-1 justify-self-start @max-orbit-s:col-start-1',
								i === 0
									? cn('row-start-1', rows === 1 && '@max-orbit-s:row-start-2')
									: 'row-start-2 @max-orbit-s:row-start-3',
								alone && '@max-orbit-s:col-span-2 @max-orbit-s:col-start-1 @max-orbit-s:justify-self-center',
							),
						),
					)}
					{right.map((p, i) =>
						endpoint(
							p,
							cn(
								'col-start-3 justify-self-end @max-orbit-s:col-start-2',
								i === 0
									? cn('row-start-1', rows === 1 && '@max-orbit-s:row-start-2')
									: 'row-start-2 @max-orbit-s:row-start-3',
								alone && '@max-orbit-s:col-span-2 @max-orbit-s:col-start-1 @max-orbit-s:justify-self-center',
							),
						),
					)}
				</div>
			) : (
				<>
					<div
						style={{ '--n': shape.compute.length } as CSSProperties}
						className="grid grid-cols-row-n items-center justify-items-center gap-3.5 @max-orbit-m:gap-2 @max-orbit-s:gap-1.25"
					>
						{shape.compute.map((p) => (p === hub ? core(true) : endpoint(p)))}
					</div>
					{shape.services.length > 0 && (
						<div
							style={{ '--n': shape.services.length } as CSSProperties}
							className="mt-auto grid grid-cols-row-n items-center justify-items-center gap-3.5 @max-orbit-m:gap-2 @max-orbit-s:gap-1.25"
						>
							{shape.services.map((p) => endpoint(p))}
						</div>
					)}
				</>
			)}
		</div>
	)
}
