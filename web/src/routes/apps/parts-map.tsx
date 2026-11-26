// v6's parts map (redesign/v6 partsMap): an app's parts in three zones, the
// internet, what runs its code, what keeps its data, with a wire for each real
// link: visitors to a part with an address, a part to a database it uses.
// Clicking a part opens it in place and dims what it does not touch. Below
// 768 px the same parts are a list instead.
import {
	ClockIcon,
	CogIcon,
	DatabaseIcon,
	FolderIcon,
	GlobeIcon,
	NetworkIcon,
	SearchIcon,
	TriangleAlertIcon,
	UsersIcon,
	ZapIcon,
} from 'lucide-react'
import { DATA_ROLES, type MapPart } from '@/api/app-map'
import { Dot, type DotTone } from '@/components/dot'
import { cn } from '@/lib/utils'

const MB = 1024 ** 2
const fmt = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`

/** A part's state in a word, and its tone. */
export function partState(p: MapPart): { word: string; tone: DotTone } {
	switch (p.status) {
		case 'running':
			return { word: 'Running', tone: 'ok' }
		case 'new':
			return { word: 'Not deployed yet', tone: 'off' }
		case 'deploying':
		case 'restarting':
		case 'starting':
			return { word: 'Deploying', tone: 'run' }
		case 'stopped':
			return { word: 'Stopped', tone: 'off' }
		case 'failed':
		case 'crashed':
		case 'unhealthy':
			return { word: 'Failing', tone: 'err' }
		case 'warning':
			return { word: 'Needs a look', tone: 'warn' }
		case 'outside':
			return { word: 'Outside the server', tone: 'off' }
		default:
			return { word: p.status.charAt(0).toUpperCase() + p.status.slice(1), tone: 'warn' }
	}
}

/** What a part uses now, in a few words. */
export function partUse(p: MapPart): string {
	if (p.status === 'new') return 'Not deployed yet'
	if (p.cpuPct == null) return 'No numbers in the last 5 minutes'
	return `${fmt(p.memBytes)}${p.limitBytes ? ` of ${fmt(p.limitBytes)}` : ''}, ${Math.round(p.cpuPct)}% CPU`
}

const NODE_H = 66

/** The icon for what a part does (v6 partIcon): one per role. */
export function PartIcon({ role, className }: { role: MapPart['role']; className?: string }) {
	const cls = cn('size-4 text-ink-3', className)
	const Icon =
		role === 'database'
			? DatabaseIcon
			: role === 'cache'
				? ZapIcon
				: role === 'search'
					? SearchIcon
					: role === 'files'
						? FolderIcon
						: role === 'proxy'
							? NetworkIcon
							: role === 'job'
								? ClockIcon
								: role === 'worker'
									? CogIcon
									: GlobeIcon
	return <Icon className={cls} aria-hidden="true" />
}

/** The map of an app's parts. */
export function PartsMap({
	parts,
	selected,
	onSelect,
}: {
	parts: MapPart[]
	selected: string | null
	onSelect: (id: string) => void
}) {
	const proxies = parts.filter((p) => p.role === 'proxy')
	const code = parts.filter((p) => !DATA_ROLES.includes(p.role) && p.role !== 'proxy')
	const data = parts.filter((p) => DATA_ROLES.includes(p.role))
	const pub = parts.some((p) => p.public)
	const cols = [
		pub ? 'visitors' : null,
		proxies.length ? 'proxy' : null,
		code.length ? 'code' : null,
		data.length ? 'data' : null,
	].filter(Boolean) as string[]
	const X =
		cols.length === 4
			? [7, 36, 64, 91]
			: cols.length === 3
				? [9, 42, 78]
				: cols.length === 2
					? [14, 66]
					: [40]
	const xOf = (c: string) => X[cols.indexOf(c)]
	const most = Math.max(1, proxies.length, code.length, data.length)
	const H = Math.max(230, most * NODE_H + 60)
	const yOf = (i: number, n: number) => 46 + ((i + 0.5) * (H - 60)) / n
	const pos = new Map<string, { x: number; y: number }>()
	for (const [i, p] of proxies.entries()) pos.set(p.id, { x: xOf('proxy'), y: yOf(i, proxies.length) })
	for (const [i, p] of code.entries()) pos.set(p.id, { x: xOf('code'), y: yOf(i, code.length) })
	for (const [i, p] of data.entries()) pos.set(p.id, { x: xOf('data'), y: yOf(i, data.length) })
	if (pub) pos.set('visitors', { x: xOf('visitors'), y: H / 2 + 8 })
	const wires: { id: string; from: string; to: string; bad: boolean }[] = []
	// Visitors arrive at the proxy when there is one, else at the parts with an address; the proxy
	// then passes them to each of those parts (v6: visitors > proxy > web).
	const front = proxies.length ? proxies : parts.filter((p) => p.public)
	if (pub)
		for (const f of front) wires.push({ id: `visitors>${f.id}`, from: 'visitors', to: f.id, bad: false })
	if (proxies.length)
		for (const px of proxies)
			for (const p of parts.filter((q) => q.public && q.role !== 'proxy'))
				wires.push({ id: `${px.id}>${p.id}`, from: px.id, to: p.id, bad: false })
	for (const p of parts)
		for (const t of p.reaches)
			if (pos.has(t)) wires.push({ id: `${p.id}>${t}`, from: p.id, to: t, bad: partState(p).tone === 'err' })
	const near = new Set<string>()
	if (selected) {
		near.add(selected)
		for (const w of wires) if (w.from === selected || w.to === selected) near.add(w.from).add(w.to)
	}
	const dim = (id: string) => !!selected && !near.has(id)
	const zone = (c: string) =>
		c === 'visitors'
			? 'Internet'
			: c === 'proxy'
				? 'In front of the app'
				: c === 'code'
					? 'Runs its code'
					: 'Keeps its data'
	return (
		<>
			{/* biome-ignore lint/a11y/useSemanticElements: a drawing of positioned parts, not a form; a fieldset would bring a form's meaning. */}
			<div
				role="group"
				className="relative hidden rounded-2xl bg-part ring-1 ring-line md:block"
				style={{ height: H }}
				aria-label="The app's parts and what reaches what"
			>
				<svg
					className="absolute inset-0 size-full"
					viewBox={`0 0 1000 ${H}`}
					preserveAspectRatio="none"
					aria-hidden="true"
				>
					{wires.map((w) => {
						const f = pos.get(w.from),
							t = pos.get(w.to)
						if (!f || !t) return null
						const x1 = f.x * 10,
							x2 = t.x * 10,
							xm = (x1 + x2) / 2
						return (
							<path
								key={w.id}
								data-wire={w.id}
								d={`M${x1},${f.y} C${xm},${f.y} ${xm},${t.y} ${x2},${t.y}`}
								className={cn(
									'fill-none transition-opacity',
									w.bad ? 'stroke-err' : 'stroke-line-strong',
									selected && !(near.has(w.from) && near.has(w.to)) && 'opacity-20',
									selected && near.has(w.from) && near.has(w.to) && 'stroke-brand',
								)}
								strokeWidth={1.6}
								strokeDasharray={w.bad ? '4 4' : undefined}
								vectorEffect="non-scaling-stroke"
							/>
						)
					})}
					{/* Traffic moves along each healthy wire (v6 .flow); reduced motion keeps the still line. */}
					{wires.map((w) => {
						const f = pos.get(w.from),
							t = pos.get(w.to)
						if (!f || !t || w.bad || dim(w.from) || dim(w.to)) return null
						const x1 = f.x * 10,
							x2 = t.x * 10,
							xm = (x1 + x2) / 2
						return (
							<path
								key={`${w.id}:flow`}
								d={`M${x1},${f.y} C${xm},${f.y} ${xm},${t.y} ${x2},${t.y}`}
								className="wire-flow fill-none stroke-brand/70"
								strokeWidth={2}
								strokeDasharray="2 12"
								vectorEffect="non-scaling-stroke"
							/>
						)
					})}
				</svg>
				{cols.map((c) => (
					<span
						key={c}
						className="absolute top-3.5 -translate-x-1/2 text-tag font-medium text-ink-3"
						style={{ left: `${xOf(c)}%` }}
					>
						{zone(c)}
					</span>
				))}
				{pub && (
					<div
						className={cn(
							'absolute -translate-x-1/2 -translate-y-1/2 text-ui text-ink-2',
							dim('visitors') && 'opacity-30',
						)}
						style={{ left: `${xOf('visitors')}%`, top: H / 2 + 8 }}
					>
						<span className="flex items-center gap-1.5 font-medium">
							<UsersIcon className="size-4 text-ink-3" aria-hidden="true" />
							Visitors
						</span>
					</div>
				)}
				{parts.map((p) => {
					const at = pos.get(p.id)
					if (!at) return null
					const st = partState(p)
					return (
						<button
							key={p.id}
							type="button"
							aria-pressed={selected === p.id}
							aria-label={`${p.name}, ${st.word}`}
							title={`${st.word}. ${p.outside ? `${p.where ?? 'Off the server'}.` : p.public ? 'Reached from the internet.' : 'Private, found by name.'}${p.exception ? ` Exception: ${p.exception}` : ''}`}
							onClick={() => onSelect(p.id)}
							className={cn(
								'absolute w-44 -translate-x-1/2 -translate-y-1/2 rounded-xl bg-bg px-3 py-2 text-left shadow-xs ring-1 ring-line transition hover:ring-line-strong aria-pressed:ring-2 aria-pressed:ring-brand',
								st.tone === 'err' && 'ring-err',
								p.outside && 'bg-transparent shadow-none ring-0 border border-dashed border-line-strong',
								dim(p.id) && 'opacity-35',
							)}
							style={{ left: `${at.x}%`, top: at.y }}
						>
							<span className="flex items-center gap-1.5 text-ui font-semibold">
								<PartIcon role={p.role} />
								<span className="truncate">{p.name}</span>
								{p.exception ? (
									<TriangleAlertIcon
										className="ml-auto size-3.5 text-warn"
										aria-label={`Exception: ${p.exception}`}
										role="img"
									/>
								) : (
									!p.outside && <Dot tone={st.tone} className="ml-auto" />
								)}
							</span>
							{p.role === 'web' && p.replicas > 1 && (
								<span className="mt-1 flex gap-1" role="img" aria-label={`${p.replicas} copies`}>
									{Array.from({ length: p.replicas }, (_, i) => (
										// biome-ignore lint/suspicious/noArrayIndexKey: copies are a fixed count that never reorders
										<i key={i} className="size-1.5 rounded-full bg-brand" />
									))}
								</span>
							)}
							<span className="mt-0.5 block truncate text-tag text-ink-3">{partUse(p)}</span>
						</button>
					)
				})}
			</div>
			<p className="mt-2.5 text-note text-ink-3">
				{pub
					? `Only ${parts
							.filter((p) => p.public)
							.map((p) => p.name)
							.join(' and ')} can be reached from the internet; the rest are private and found by name.`
					: 'Nothing here is reached from the internet.'}{' '}
				Click a part to open it.
			</p>
			<ul className="divide-y divide-line md:hidden" aria-label="The app's parts">
				{parts.map((p) => {
					const st = partState(p)
					return (
						<li key={p.id}>
							<button
								type="button"
								aria-pressed={selected === p.id}
								aria-label={`${p.name}, ${st.word}`}
								onClick={() => onSelect(p.id)}
								className="flex w-full items-center gap-2.5 py-2.5 text-left aria-pressed:text-brand"
							>
								<PartIcon role={p.role} />
								<b className="font-medium">{p.name}</b>
								<span className="flex-1 truncate text-note text-ink-3">{partUse(p)}</span>
								<Dot tone={st.tone} />
							</button>
						</li>
					)
				})}
			</ul>
		</>
	)
}
