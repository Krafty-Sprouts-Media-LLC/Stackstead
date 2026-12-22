// An app's Map and List in its Architecture panel (redesign/v10 overview.js architecture81,
// design.css .map81, .lane81, .node81, .visitor81): the parts in lanes left to right (Traffic,
// Routing, Compute, Data & storage) with a line from each part to each part it reaches, drawn from
// the boxes as placed; a line to or from a failing part is red and dashed. List is the same lanes
// one under the other, each part saying what it connects to. Every part says what it uses now, or
// why it needs a look, and a backup that fails under it. Map leaves its place to List when it has
// no room for its lanes.
import { type CSSProperties, type ReactNode, useLayoutEffect, useRef, useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { Dot } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { cn } from '@/lib/utils'
import { hueOf, type OrbitPart, orbitMeta } from '@/routes/apps/orbit'
import { PartIcon, partState } from '@/routes/apps/parts-map'

/** A part as the Overview shows it: an alert's or a failed deploy's word, and a failing backup. */
export type ArchPart = OrbitPart & { backup?: string }

/** One lane of the Map, and of the List. */
interface Lane {
	key: 'traffic' | 'routing' | 'compute' | 'data'
	name: string
	parts: ArchPart[]
}

/** The lanes (redesign/v10 architecture81): Traffic when the internet reaches a part, then the parts by what they do. */
export function lanesOf(parts: ArchPart[]): Lane[] {
	const by = (f: (p: ArchPart) => boolean) => parts.filter(f)
	const lanes: Lane[] = [
		{ key: 'routing', name: 'Routing', parts: by((p) => p.role === 'proxy') },
		{ key: 'compute', name: 'Compute', parts: by((p) => ['web', 'worker', 'job'].includes(p.role)) },
		{
			key: 'data',
			name: 'Data & storage',
			parts: by((p) => !['web', 'worker', 'job', 'proxy'].includes(p.role)),
		},
	]
	return lanes.filter((l) => l.parts.length > 0)
}

/** The parts a part is linked to, either way, by name. */
const linkedNames = (p: MapPart, parts: MapPart[]) =>
	parts.filter((x) => x.id !== p.id && (p.reaches ?? []).includes(x.id)).map((x) => x.name)

/** One part's box. */
function Node({
	p,
	parts,
	selected,
	onSelect,
	list,
	nodeRef,
}: {
	p: ArchPart
	parts: ArchPart[]
	selected: boolean
	onSelect: (id: string) => void
	list?: boolean
	nodeRef?: (el: HTMLButtonElement | null) => void
}) {
	const st = partState(p)
	const bad = st.tone === 'err'
	const links = linkedNames(p, parts)
	return (
		<button
			ref={nodeRef}
			type="button"
			data-v7="node"
			data-key={p.id}
			aria-pressed={selected}
			aria-label={`${p.name}, ${p.outside ? 'External' : st.word}`}
			title={p.exception ? `Exception: ${p.exception}` : undefined}
			onClick={() => onSelect(p.id)}
			className={cn(
				'relative w-full min-w-0 rounded-11 border border-line-strong bg-surface p-3 text-left shadow-panel transition-colors hover:border-brand hover:ring-3 hover:ring-brand-soft aria-pressed:border-brand aria-pressed:ring-3 aria-pressed:ring-brand-soft @max-arch-s:px-2 @max-arch-s:py-2.5',
				bad && 'border-err ring-3 ring-err-soft',
			)}
		>
			<strong className="flex min-w-0 items-center gap-1.75 text-more font-semibold">
				<span style={{ '--hue': hueOf(p) } as CSSProperties} className="shrink-0">
					<PartIcon role={p.role} className="size-4 text-hue" />
				</span>
				<span className="min-w-0 truncate">{p.name}</span>
				{p.exception && <Glyph name="flag" size="sm" className="shrink-0 text-warn-ink" label="Exception" />}
				<Dot tone={p.outside ? 'off' : st.tone} className="ml-auto shrink-0" />
			</strong>
			{!p.outside && p.replicas > 1 && (
				<span className="mt-1 flex gap-1" role="img" aria-label={`${p.replicas} copies`}>
					{Array.from({ length: p.replicas }, (_, i) => (
						// biome-ignore lint/suspicious/noArrayIndexKey: copies are a fixed count that never reorders
						<i key={i} className="size-1.5 rounded-full bg-brand" />
					))}
				</span>
			)}
			<small
				className={cn(
					'mt-1 block truncate text-fine leading-small8 text-ink-3 tabular-nums',
					bad && 'font-medium text-err-ink',
					st.tone === 'warn' && !p.outside && 'text-warn-ink',
				)}
			>
				{p.outside ? (p.where ?? 'Off the server') : orbitMeta(p)}
			</small>
			{p.backup && (
				<small className="mt-0.5 block truncate text-fine font-medium text-warn-ink">{p.backup}</small>
			)}
			{list && links.length > 0 && (
				<small className="mt-1 block text-fine leading-small8 text-ink-3">
					Connects to {links.join(', ')}
				</small>
			)}
		</button>
	)
}

/** A lane: its name above, its parts one under the other. */
function LaneBox({ name, children, list }: { name: string; children: ReactNode; list?: boolean }) {
	return (
		<div
			data-v7="lane"
			className={cn('relative flex min-w-0 flex-col justify-center gap-3.5', list && 'gap-2.25')}
		>
			<span
				data-v7="zone"
				className={cn(
					'text-fine font-medium text-ink-3',
					list ? 'mt-1.75' : 'absolute bottom-full mb-3.25 whitespace-nowrap',
				)}
			>
				{name}
			</span>
			{children}
		</div>
	)
}

/** One line of the Map. */
interface Wire {
	key: string
	d: string
	bad: boolean
	near: boolean
	label: string
}

/** The Map, or the List when `list` is set. */
export function ArchMap({
	parts,
	selected,
	onSelect,
	list,
	rpm,
}: {
	parts: ArchPart[]
	selected: string | null
	onSelect: (id: string) => void
	list?: boolean
	rpm?: number
}) {
	const lanes = lanesOf(parts)
	const visitors = parts.some((p) => p.public)
	const box = useRef<HTMLDivElement>(null)
	const nodes = useRef(new Map<string, HTMLElement>())
	const [wires, setWires] = useState<Wire[]>([])
	const [size, setSize] = useState({ w: 0, h: 0 })
	const key = parts.map((p) => `${p.id}:${p.reaches?.join(',')}:${partState(p).tone}`).join(' ')

	// biome-ignore lint/correctness/useExhaustiveDependencies: redrawn when the parts, their links or the choice change; read through the DOM.
	useLayoutEffect(() => {
		const el = box.current
		if (list || !el) return
		const draw = () => {
			const o = el.getBoundingClientRect()
			const at = (id: string) => nodes.current.get(id)?.getBoundingClientRect()
			const out: Wire[] = []
			const byId = new Map(parts.map((p) => [p.id, p]))
			const edges: [string, string][] = [
				...parts.filter((p) => p.public).map((p): [string, string] => ['visitors', p.id]),
				...parts.flatMap((p) =>
					[...new Set(p.reaches ?? [])]
						.filter((t) => t !== p.id && byId.has(t))
						.map((t): [string, string] => [p.id, t]),
				),
			]
			for (const [from, to] of edges) {
				const a = at(from)
				const b = at(to)
				// Lines run left to right: a link between two parts in one lane is said in List.
				if (!a || !b || a.right > b.left) continue
				const x = a.right - o.left
				const xx = b.left - o.left
				const y = a.top + a.height / 2 - o.top
				const yy = b.top + b.height / 2 - o.top
				const mid = (x + xx) / 2
				const src = byId.get(from)
				const dst = byId.get(to)
				const bad = (src && partState(src).tone === 'err') || (dst && partState(dst).tone === 'err')
				out.push({
					key: `${from}>${to}`,
					d: `M${x} ${y} C${mid} ${y},${mid} ${yy},${xx} ${yy}`,
					bad: !!bad,
					near: !!selected && (from === selected || to === selected),
					label: `${from === 'visitors' ? 'Visitors' : src?.name} reach ${dst?.name}`,
				})
			}
			setSize({ w: o.width, h: o.height })
			setWires(out)
		}
		draw()
		if (typeof ResizeObserver === 'undefined') return
		const ro = new ResizeObserver(draw)
		ro.observe(el)
		return () => ro.disconnect()
	}, [key, list, selected])

	const ref = (id: string) => (el: HTMLElement | null) => {
		if (el) nodes.current.set(id, el)
		else nodes.current.delete(id)
	}

	if (list)
		return (
			<div data-v7="map" className="flex-1 border-y border-line px-4.5 py-2.5 map-dots">
				{lanes.map((l) => (
					<LaneBox key={l.key} name={l.name} list>
						{l.parts.map((p) => (
							<Node key={p.id} p={p} parts={parts} selected={selected === p.id} onSelect={onSelect} list />
						))}
					</LaneBox>
				))}
			</div>
		)

	return (
		// biome-ignore lint/a11y/useSemanticElements: a drawing of parts and lines, not a form; a fieldset would bring a form's meaning.
		<div
			ref={box}
			data-v7="map"
			role="group"
			aria-label="The app's parts and what reaches what"
			className={cn(
				'relative grid min-h-68.75 flex-1 auto-cols-fr grid-flow-col gap-x-12 border-y border-line px-5 pt-12 pb-5.5 map-dots',
				visitors && 'grid-cols-visitors',
			)}
		>
			<svg
				aria-hidden
				className="pointer-events-none absolute inset-0 size-full overflow-visible"
				viewBox={`0 0 ${size.w || 1} ${size.h || 1}`}
			>
				{wires.map((w) => (
					<path
						key={w.key}
						data-wire={w.key}
						d={w.d}
						className={cn(
							'fill-none',
							w.bad ? 'stroke-err' : w.near ? 'stroke-brand' : 'stroke-ink-3',
							!w.near && !w.bad && 'opacity-60',
						)}
						strokeWidth={1.6}
						strokeDasharray={w.bad ? '5 4' : undefined}
					>
						<title>{w.label}</title>
					</path>
				))}
			</svg>
			{visitors && (
				<LaneBox name="Traffic">
					<div
						ref={ref('visitors')}
						data-v7="visitors"
						className="relative flex flex-col items-center gap-1 rounded-11 border border-line-strong bg-surface p-3 text-center shadow-panel"
					>
						<Glyph name="globe" size="sm" className="text-brand" />
						<b className="text-more font-semibold">Visitors</b>
						{rpm != null && (
							<small className="text-fine text-ink-3 tabular-nums">
								{Math.round(rpm).toLocaleString('en-US')} req/min
							</small>
						)}
					</div>
				</LaneBox>
			)}
			{lanes.map((l) => (
				<LaneBox key={l.key} name={l.name}>
					{l.parts.map((p) => (
						<Node
							key={p.id}
							p={p}
							parts={parts}
							selected={selected === p.id}
							onSelect={onSelect}
							nodeRef={ref(p.id)}
						/>
					))}
				</LaneBox>
			))}
		</div>
	)
}
