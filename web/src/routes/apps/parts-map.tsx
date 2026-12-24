// v6's parts map (the v6 drawing, views/map2.js; #906). An app's parts in lanes, the
// internet, in front of the app, what runs its code, what keeps its data, laid
// out by the page in their flow, so boxes never overlap. A wire for each real
// link (visitors to a part with an address, a part to a database it uses), drawn
// after the boxes are placed and again whenever the map's size changes. The map's
// own width decides: below 620 px, or with more than ten parts, the same parts
// are a list in two groups. A Map / List switch is remembered per app.
// Clicking a part opens it in place and dims what it does not touch.
import {
	ClockIcon,
	CogIcon,
	DatabaseIcon,
	FlagIcon,
	FolderIcon,
	GlobeIcon,
	NetworkIcon,
	SearchIcon,
	ZapIcon,
} from 'lucide-react'
import { type ReactNode, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { DATA_ROLES, type MapPart } from '@/api/app-map'
import { Dot, type DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { appHue, hueStyle } from '@/components/lane'
import { Seg } from '@/components/seg'
import { ago, asOf, whenIn } from '@/lib/format'
import { cn } from '@/lib/utils'

const MB = 1024 ** 2
/** Memory as the map says it: "146 MB", "1.5 GB". */
export const fmt = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`

/** Below this width (px) the map is a list: the boxes would not fit in their lanes. */
export const MAP_MIN_WIDTH = 620
/** More parts than this are a list first (the drawing's M2_MAX_MAP). */
export const MAP_MAX_PARTS = 10

/** The words with their first letter small, to follow "but": an alert's own names keep their case. */
const lowerFirst = (s: string) => s.charAt(0).toLowerCase() + s.slice(1)

/**
 * A part as the map shows it: why is the reason it is in trouble, worked out
 * by the page from its open alerts and deploys (an alert's title, or "Its last
 * start failed"), so the card says the real reason (#1199).
 */
export type ShownPart = MapPart & { why?: string; backup?: string }

/**
 * What a failing part is doing: the reason the page found, else said by its
 * own status. Only a crashed part "keeps stopping" (#1093: a part with 0
 * restarts that failed its check or its start was called that too, which sent
 * people looking in the wrong place).
 */
export function failNote(status: string, why?: string): string {
	if (why) return why
	switch (status) {
		case 'crashed':
			return 'Keeps stopping'
		case 'unhealthy':
			return 'Fails its health check'
		default:
			return 'Its last start failed'
	}
}

/**
 * Why a card is red or amber, in a few words: a failing part's reason even
 * when it carries an exception note, and an amber part's alert (#1712).
 */
export function troubleNote(p: ShownPart, tone: DotTone): string | undefined {
	if (tone === 'err') return failNote(p.status, p.why)
	if (tone === 'warn') return p.why
	return undefined
}

/** What an alert or a failed deploy turns a part's status into (shownParts). */
const MARKED = ['failed', 'warning']

/**
 * A scheduled job whose container is up only for a run: between runs it waits (#1712). One whose last
 * run failed is no part that keeps failing, whatever its alert says (#2003).
 */
const waits = (p: MapPart) =>
	p.role === 'job' &&
	(p.status === 'running' || (MARKED.includes(p.status) && !!p.lastRun && !ranOk(p.lastRun)))

/** A run went well: by how it ended, else by its exit code (#1716). */
export const ranOk = (r: NonNullable<MapPart['lastRun']>) =>
	r.outcome ? r.outcome === 'succeeded' : r.exitCode === 0

/**
 * A job's runs in words: "Last run OK 40 min ago; next Thu 03:00 UTC", with a
 * skipped run first ("Run skipped 2 min ago; last run OK 3 h ago; …"): the one
 * before was still going, or the app was moving (#1716).
 */
export function runLine(p: MapPart): string {
	const r = p.lastRun
	const last = !r
		? 'Not run yet'
		: r.outcome === 'timed out'
			? `Last run timed out ${ago(r.at)}`
			: ranOk(r)
				? `Last run OK ${ago(r.at)}`
				: // -1: it could not start, so it has no exit code of its own.
					`Last run failed${r.exitCode == null || r.exitCode < 0 ? '' : ` (exit ${r.exitCode})`} ${ago(r.at)}`
	const runs = p.lastSkip ? `Run skipped ${ago(p.lastSkip)}${r ? `; ${lowerFirst(last)}` : ''}` : last
	if (!p.nextRun) return runs
	// Schedules run in UTC, so the next run says so.
	const next = new Date(p.nextRun).toLocaleString([], {
		weekday: 'short',
		hour: '2-digit',
		minute: '2-digit',
		timeZone: 'UTC',
	})
	return `${runs}; next ${next} UTC`
}

/** A part's state in a word, and its tone. */
export function partState(p: MapPart): { word: string; tone: DotTone } {
	// A failed last run is amber, even with its alert snoozed (#1716).
	if (waits(p))
		return p.lastRun && !ranOk(p.lastRun)
			? { word: p.lastRun.outcome === 'timed out' ? 'Last run timed out' : 'Last run failed', tone: 'warn' }
			: { word: 'Waits', tone: 'ok' }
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
		case 'paused':
			return { word: 'Paused', tone: 'off' }
		case 'unknown':
			return { word: 'Not known', tone: 'warn' }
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
	if (p.outside) return p.where ?? 'Off the server'
	if (p.status === 'new') return 'Not deployed yet'
	// An upgrade, a conversion (which may keep it so for good), an import or a Dokploy switch (#1712).
	if (p.status === 'paused') return 'Held stopped by Stackstead'
	if (waits(p)) return runLine(p)
	if (p.cpuPct == null) return 'No numbers in the last 5 minutes'
	// Memory adds up every copy, so say how many (#1712).
	const copies = (p.copies ?? 0) > 1 ? ` across ${p.copies} copies` : ''
	return `${fmt(p.memBytes)}${p.limitBytes ? ` of ${fmt(p.limitBytes)}` : ''}${copies}, ${Math.round(p.cpuPct)}% CPU`
}

/**
 * "peaked 690 MB at 05:31": the highest one copy reached in a minute of the last five, at the
 * viewer's clock (#1795). It is a copy's, so it is compared with a copy's share of what they use
 * now. Nothing when it is no higher (the figure beside it already says it), or none was sent.
 */
export function peakLine(p: MapPart): string {
	if (p.outside || !p.peakBytes || !p.peakAt) return ''
	const share = p.memBytes / Math.max(p.copies ?? 1, 1)
	if (p.peakBytes <= share || fmt(p.peakBytes) === fmt(share)) return ''
	const at = whenIn(p.peakAt)
	return `${(p.copies ?? 1) > 1 ? 'one copy ' : ''}peaked ${fmt(p.peakBytes)}${at ? ` at ${at}` : ''}`
}

/**
 * How old the map's figures are: "as of 12 s ago" (#1795). `readAt` is when, on this browser's
 * clock, the newest sample was as old as it was when the map was read (see AppPage's
 * sampleReadAt), so the age is the sample's own and not the fetch's. It counts on its own
 * clock between reads, and not while the page is hidden.
 */
export function FigureAge({ readAt, className }: { readAt: number; className?: string }) {
	const [now, setNow] = useState(() => Date.now())
	useEffect(() => {
		const t = setInterval(() => {
			if (document.visibilityState !== 'hidden') setNow(Date.now())
		}, 1000)
		return () => clearInterval(t)
	}, [])
	const text = asOf(readAt, Math.max(now, readAt))
	return text ? <span className={className}>{text}</span> : null
}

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

/** A wire between two parts, with what it says for the tooltip. */
type Wire = { id: string; from: string; to: string; bad: boolean; label: string }
type Line = { id: string; d: string; bad: boolean; label: string }

/**
 * Where each lane's middle sits, as a share of the map's width: the drawing's X for its
 * number of lanes of parts (the v7 drawing partsMap), Visitors first when anything is public.
 * Four lanes (an app with its own proxy) sit closer than drawn, so the map fits at 1536
 * (owner, 2026-12-04, #1361); since v10's frame (#2046 step 2) gives an app's own column 36 px
 * more than V7's sidebar had, they sit as close as the boxes allow (needs 691 px, was 710).
 */
export function laneCenters(partLanes: number, visitors: boolean): number[] {
	const X = ({ 1: [10, 55], 2: [9, 40, 77], 3: [8.7, 31.3, 58, 84.7] } as Record<number, number[]>)[
		partLanes
	] ?? [9, 40, 77]
	return visitors ? X : X.slice(1)
}

/**
 * The narrowest map whose boxes neither overlap nor leave the map, with each lane centred where
 * the drawing centres it (Visitors 120 px wide, a part 176 px, 8 px between boxes), and never under MAP_MIN_WIDTH.
 * Narrower, the parts show as a list.
 */
export function mapMinWidth(partLanes: number, visitors: boolean): number {
	const xs = laneCenters(partLanes, visitors)
	const half = xs.map((_, i) => (visitors && i === 0 ? 60 : 88))
	let need = MAP_MIN_WIDTH
	xs.forEach((x, i) => {
		need = Math.max(need, (half[i] * 100) / x, (half[i] * 100) / (100 - x))
		if (i > 0) need = Math.max(need, ((half[i - 1] + half[i] + 8) * 100) / (x - xs[i - 1]))
	})
	return Math.ceil(need)
}

/** The parts a map shows in each lane, and the wires between them. */
function layout(parts: ShownPart[]) {
	const proxies = parts.filter((p) => p.role === 'proxy')
	const code = parts.filter((p) => !DATA_ROLES.includes(p.role) && p.role !== 'proxy')
	const data = parts.filter((p) => DATA_ROLES.includes(p.role))
	const pub = parts.some((p) => p.public)
	const name = (id: string) => parts.find((x) => x.id === id)?.name ?? id
	const wires: Wire[] = []
	// Visitors arrive at the proxy when there is one, else at the parts with an address; the proxy
	// then passes them to each of those parts (v6: visitors > proxy > web).
	const front = proxies.length ? proxies : parts.filter((p) => p.public)
	if (pub)
		for (const f of front)
			wires.push({
				id: `visitors>${f.id}`,
				from: 'visitors',
				to: f.id,
				bad: false,
				label: `Visitors reach ${f.name}`,
			})
	if (proxies.length)
		for (const px of proxies)
			for (const p of parts.filter((q) => q.public && q.role !== 'proxy'))
				wires.push({
					id: `${px.id}>${p.id}`,
					from: px.id,
					to: p.id,
					bad: false,
					label: `${px.name} passes visitors to ${p.name}`,
				})
	for (const p of parts)
		for (const t of p.reaches)
			if (parts.some((x) => x.id === t))
				wires.push({
					id: `${p.id}>${t}`,
					from: p.id,
					to: t,
					bad: partState(p).tone === 'err',
					label: `${p.name} reaches ${name(t)}${partState(p).tone === 'err' ? `, but ${lowerFirst(failNote(p.status, p.why))}` : ''}`,
				})
	const lanes: { key: string; title: string; parts: ShownPart[] }[] = [
		...(pub ? [{ key: 'visitors', title: 'Internet', parts: [] as ShownPart[] }] : []),
		...(proxies.length ? [{ key: 'proxy', title: 'Its own proxy', parts: proxies }] : []),
		...(code.length ? [{ key: 'code', title: 'Runs its code', parts: code }] : []),
		...(data.length ? [{ key: 'data', title: 'Keeps its data', parts: data }] : []),
	]
	return { lanes, wires, pub, code, data }
}

/** The app's stored Map / List choice, by app. Reading or writing can fail; the page still works. */
function readView(key: string): 'map' | 'list' | null {
	try {
		const v = window.localStorage.getItem(key)
		return v === 'map' || v === 'list' ? v : null
	} catch {
		return null
	}
}
function writeView(key: string, v: 'map' | 'list') {
	try {
		window.localStorage.setItem(key, v)
	} catch {
		// Not kept: the choice lasts this visit only.
	}
}

/** The map of an app's parts. */
export function PartsMap({
	parts,
	selected,
	onSelect,
	appName,
	appId,
}: {
	parts: ShownPart[]
	selected: string | null
	onSelect: (id: string) => void
	/** The app's name, for its tinted tiles in the list. */
	appName?: string
	/** The app's id: its Map / List choice is kept under it. */
	appId?: string
}) {
	const key = `stackstead.partsMap.${appId ?? 'app'}`
	const tooMany = parts.length > MAP_MAX_PARTS
	const [view, setView] = useState<'map' | 'list'>(() => readView(key) ?? (tooMany ? 'list' : 'map'))
	const choose = (v: 'map' | 'list') => {
		setView(v)
		writeView(key, v)
	}

	const wrapRef = useRef<HTMLDivElement>(null)
	const mapRef = useRef<HTMLDivElement>(null)
	const nodeRefs = useRef(new Map<string, HTMLElement>())
	const [width, setWidth] = useState(0)
	const [size, setSize] = useState({ w: 0, h: 0 })
	const [lines, setLines] = useState<Line[]>([])
	// The line pointed at or focused: its words show under the map, for keyboards and touch.
	const [tip, setTip] = useState('')

	const { lanes, wires, pub } = useMemo(() => layout(parts), [parts])

	// The map's own width decides, not the window's. Not measured yet (0) keeps the map.
	useLayoutEffect(() => {
		const el = wrapRef.current
		if (!el || typeof ResizeObserver === 'undefined') return
		const ro = new ResizeObserver(() => setWidth(el.getBoundingClientRect().width))
		ro.observe(el)
		setWidth(el.getBoundingClientRect().width)
		return () => ro.disconnect()
	}, [])
	const narrow = width > 0 && width < mapMinWidth(lanes.length - (pub ? 1 : 0), pub)
	const asList = view === 'list' || narrow

	// Lines are drawn once the boxes are placed, and again whenever the map's size changes.
	useLayoutEffect(() => {
		const map = mapRef.current
		if (asList || !map) return
		const measure = () => {
			const box = map.getBoundingClientRect()
			const at = (id: string) => {
				const el = nodeRefs.current.get(id)
				if (!el) return null
				const r = el.getBoundingClientRect()
				return { l: r.left - box.left, r: r.right - box.left, y: r.top - box.top + r.height / 2 }
			}
			const out: Line[] = []
			for (const w of wires) {
				const A = at(w.from)
				const B = at(w.to)
				if (!A || !B) continue
				const xm = (A.r + B.l) / 2
				out.push({
					id: w.id,
					d: `M${A.r},${A.y} C${xm},${A.y} ${xm},${B.y} ${B.l},${B.y}`,
					bad: w.bad,
					label: w.label,
				})
			}
			setSize({ w: box.width, h: box.height })
			setLines(out)
		}
		measure()
		if (typeof ResizeObserver === 'undefined') return
		const ro = new ResizeObserver(measure)
		ro.observe(map)
		return () => ro.disconnect()
	}, [asList, wires])

	const near = new Set<string>()
	if (selected) {
		near.add(selected)
		for (const w of wires) if (w.from === selected || w.to === selected) near.add(w.from).add(w.to)
	}
	const dim = (id: string) => !!selected && !near.has(id)

	const node = (p: ShownPart) => {
		const st = partState(p)
		return (
			<button
				key={p.id}
				ref={(el) => {
					if (el) nodeRefs.current.set(p.id, el)
					else nodeRefs.current.delete(p.id)
				}}
				type="button"
				data-part={p.id}
				data-match="node"
				aria-pressed={selected === p.id}
				aria-label={`${p.name}, ${st.word}`}
				title={`${st.word}. ${p.outside ? `${p.where ?? 'Off the server'}.` : p.public ? 'Reached from the internet.' : 'Private, found by name.'}${p.exception ? ` Exception: ${p.exception}` : ''}`}
				onClick={() => onSelect(p.id)}
				className={cn(
					'relative z-10 block min-h-0 w-full rounded-12 bg-surface px-2.75 py-2.25 text-left shadow-xs ring-1 ring-line-strong transition-node hover:ring-ink-3 aria-pressed:ring-2 aria-pressed:ring-brand',
					st.tone === 'err' && 'ring-err',
					p.outside && 'bg-transparent shadow-none ring-0 border border-dashed border-line-strong',
					dim(p.id) && 'opacity-45',
				)}
			>
				<span className="flex items-center gap-1.75 text-more font-semibold">
					<PartIcon role={p.role} />
					<span className="truncate">{p.name}</span>
					{p.exception && (
						// v6: an exception is a flag in a soft warn box beside the name.
						<span
							className="grid size-5 shrink-0 place-items-center rounded-sm bg-warn-soft"
							role="img"
							aria-label={`Exception: ${p.exception}`}
						>
							<FlagIcon className="size-3 text-warn-ink" aria-hidden="true" />
						</span>
					)}
					{!p.outside && <Dot tone={st.tone} className="ml-auto" />}
				</span>
				{!p.outside && p.replicas > 1 && (
					<span className="mt-1 flex gap-1" role="img" aria-label={`${p.replicas} copies`}>
						{Array.from({ length: p.replicas }, (_, i) => (
							// biome-ignore lint/suspicious/noArrayIndexKey: copies are a fixed count that never reorders
							<i key={i} className="size-1.5 rounded-full bg-brand" />
						))}
					</span>
				)}
				<span className="mt-0.5 block truncate text-tag text-ink-3">
					{/* v6 .nd b: the memory used stands out. */}
					{p.status !== 'new' && !waits(p) && p.cpuPct != null ? (
						<>
							<b className="font-medium text-ink-2">{fmt(p.memBytes)}</b>
							{partUse(p).slice(fmt(p.memBytes).length)}
						</>
					) : (
						partUse(p)
					)}
					{peakLine(p) && p.status !== 'new' && !waits(p) && p.cpuPct != null && (
						<span className="block truncate">{peakLine(p)}</span>
					)}
				</span>
				{troubleNote(p, st.tone) && (
					<span
						className={cn(
							'mt-0.5 block truncate text-tag font-medium',
							st.tone === 'err' ? 'text-err-ink' : 'text-warn-ink',
						)}
					>
						{troubleNote(p, st.tone)}
					</span>
				)}
				{p.backup && (
					<span className="mt-0.5 block truncate text-tag font-medium text-warn-ink">{p.backup}</span>
				)}
			</button>
		)
	}

	// Each lane is centred where the drawing centres it (the v7 drawing partsMap X), so the space
	// between Visitors and the code is the drawing's, not a whole column's (#1090).
	const xs = laneCenters(lanes.length - (pub ? 1 : 0), pub)
	const lane = (key: string, title: string, items: ReactNode, i: number) => (
		<div
			key={key}
			data-match="lane"
			className={cn(
				'relative z-10 col-start-1 row-start-1 grid -translate-x-1/2 content-center gap-3',
				key === 'visitors' ? 'w-30' : 'w-44',
			)}
			style={{ left: `${xs[i]}%` }}
		>
			<span
				data-match="zone"
				className="absolute -top-7 left-1/2 -translate-x-1/2 text-tag font-medium whitespace-nowrap text-ink-3"
			>
				{title}
			</span>
			{items}
		</div>
	)

	const switcher = (
		<div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
			<span className="text-note text-ink-3">
				{tooMany
					? `${parts.length} parts: a list reads better than a map at this size.`
					: 'Point at a line to see what it is.'}
			</span>
			<Seg
				label="Show as"
				small
				value={view}
				onChange={choose}
				options={[
					['map', 'Map'],
					['list', 'List'],
				]}
			/>
		</div>
	)

	const clickHint = pub
		? `Only ${parts
				.filter((p) => p.public)
				.map((p) => p.name)
				.join(' and ')} can be reached from the internet; the rest are private and found by name.`
		: 'Nothing here is reached from the internet.'

	return (
		<div ref={wrapRef}>
			{switcher}
			{asList ? (
				<ListView
					parts={parts}
					selected={selected}
					onSelect={onSelect}
					appName={appName}
					narrow={narrow && view !== 'list'}
				/>
			) : (
				<>
					{/* biome-ignore lint/a11y/useSemanticElements: a drawing of positioned parts, not a form; a fieldset would bring a form's meaning. */}
					<div
						ref={mapRef}
						role="group"
						aria-label="The app's parts and what reaches what"
						data-match="pmap"
						className="relative grid overflow-visible rounded-16 bg-part pt-10 pb-5.5 map-dots"
					>
						{/* biome-ignore lint/a11y/useSemanticElements: a drawing of lines, not a form; a fieldset would bring a form's meaning. */}
						<svg
							className="pointer-events-none absolute inset-0 size-full overflow-visible"
							viewBox={`0 0 ${size.w} ${size.h}`}
							role="group"
							aria-label="Lines: what reaches what"
						>
							{lines.map((l) => (
								// biome-ignore lint/a11y/noInteractiveElementToNoninteractiveRole: same line: focusable, named by its words.
								<path
									key={l.id}
									data-wire={l.id}
									d={l.d}
									tabIndex={0}
									role="img"
									aria-label={l.label}
									onFocus={() => setTip(l.label)}
									onBlur={() => setTip('')}
									onMouseEnter={() => setTip(l.label)}
									onMouseLeave={() => setTip('')}
									className={cn(
										'fill-none outline-none transition-opacity focus-visible:stroke-brand',
										l.bad ? 'stroke-err' : 'stroke-line-strong',
										selected &&
											!(near.has(l.id.split('>')[0]) && near.has(l.id.split('>')[1])) &&
											'opacity-18',
									)}
									strokeWidth={1.6}
									strokeDasharray={l.bad ? '5 5' : undefined}
									style={{ pointerEvents: 'stroke' }}
								>
									<title>{l.label}</title>
								</path>
							))}
						</svg>
						{lanes.map((ln, i) =>
							ln.key === 'visitors'
								? lane(
										ln.key,
										ln.title,
										<div
											className={cn(
												'relative z-10 rounded-12 px-2.75 py-2.25',
												dim('visitors') && 'opacity-45',
											)}
											data-part="visitors"
											ref={(el) => {
												if (el) nodeRefs.current.set('visitors', el)
												else nodeRefs.current.delete('visitors')
											}}
										>
											<span
												data-match="visitors"
												className="flex items-center gap-1.75 text-more font-semibold text-ink-3"
											>
												<Glyph name="visitors" className="size-4 text-ink-3" />
												Visitors
											</span>
										</div>,
										i,
									)
								: lane(ln.key, ln.title, ln.parts.map(node), i),
						)}
					</div>
					<p className="mt-2.5 text-note text-ink-3" aria-live="polite">
						{tip && <b className="mr-4 font-medium text-ink-2">{tip}.</b>}
						{clickHint}
						<span className="ml-4">Click a part to open it.</span>
					</p>
				</>
			)}
		</div>
	)
}

/** The parts as a list in two groups, with what each reaches and is reached by (the drawing's list). */
function ListView({
	parts,
	selected,
	onSelect,
	appName,
	narrow,
}: {
	parts: ShownPart[]
	selected: string | null
	onSelect: (id: string) => void
	appName?: string
	/** The map is too narrow here, so this is the list for now. */
	narrow: boolean
}) {
	const code = parts.filter((p) => !DATA_ROLES.includes(p.role))
	const data = parts.filter((p) => DATA_ROLES.includes(p.role))
	const groups = [
		['Runs its code', code],
		['Keeps its data', data],
	] as const
	return (
		<>
			{narrow && (
				<p className="mb-2 text-note text-ink-3">
					The map needs more room here, so this is the list. It comes back when there is room.
				</p>
			)}
			<ul aria-label="The app's parts" className="grid gap-4">
				{groups
					.filter(([, g]) => g.length > 0)
					.map(([title, g]) => (
						<li key={title} className="grid">
							<p className="mb-1 text-note font-medium text-ink-3">{title}</p>
							<ul className="divide-y divide-line">
								{g.map((p) => {
									const st = partState(p)
									return (
										<li key={p.id}>
											<button
												type="button"
												aria-pressed={selected === p.id}
												aria-label={`${p.name}, ${st.word}`}
												onClick={() => onSelect(p.id)}
												className="flex min-h-13 w-full items-center gap-3.5 py-2.5 text-left aria-pressed:bg-sunken"
											>
												{/* v6 .plist: the part on the app's tinted tile, what it reaches, and its state in words. */}
												<span
													className="hue-tile grid size-6.5 shrink-0 place-items-center rounded-lg"
													style={appName ? hueStyle(appHue(appName)) : undefined}
												>
													<PartIcon role={p.role} className="size-3.5 text-current" />
												</span>
												<span className="min-w-0 flex-1">
													<b className="font-semibold">{p.name}</b>{' '}
													<span className="text-note text-ink-3">{partUse(p)}</span>
													{peakLine(p) && p.cpuPct != null && (
														<span className="ml-2 text-note text-ink-3">{`· ${peakLine(p)}`}</span>
													)}
													<span className="block text-note text-ink-3">{reachLine(p, parts)}</span>
													{troubleNote(p, st.tone) && (
														<span
															className={cn(
																'block text-note font-medium',
																st.tone === 'err' ? 'text-err-ink' : 'text-warn-ink',
															)}
														>
															{troubleNote(p, st.tone)}
														</span>
													)}
													{p.backup && (
														<span className="block text-note font-medium text-warn-ink">{p.backup}</span>
													)}
												</span>
												<span
													className={cn(
														'inline-flex shrink-0 items-center gap-1.5 text-more font-medium whitespace-nowrap',
														INK[st.tone],
													)}
												>
													<Dot tone={st.tone} />
													{st.word}
												</span>
											</button>
										</li>
									)
								})}
							</ul>
						</li>
					))}
			</ul>
		</>
	)
}

/** A state's word colour (v6 .state.ok, .warn, .bad, .live, .mute). */
const INK: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

/** What a part reaches and is used by, in words, joined as the drawing does: "Reached from the internet · Reaches X · Used by Y". */
export function reachLine(p: MapPart, parts: MapPart[]): string {
	const name = (id: string) => parts.find((x) => x.id === id)?.name ?? ''
	const out = p.reaches.map(name).filter(Boolean)
	const by = parts.filter((q) => q.reaches.includes(p.id)).map((q) => q.name)
	const line = [
		p.public ? 'Reached from the internet' : '',
		out.length ? `Reaches ${out.join(', ')}` : '',
		by.length ? `Used by ${by.join(', ')}` : '',
	].filter(Boolean)
	return line.length ? line.join(' · ') : 'Private, found by name'
}
