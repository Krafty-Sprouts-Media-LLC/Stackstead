// The chosen part beside an app's Architecture (redesign/v10 overview.js inspector81, orbit.js
// orbitHistory82; IMPLEMENTATION.md section 4): its name and state, what it uses now (memory as
// used of its limit), how many times it stopped in the last 24 hours, its copies, its CPU or
// memory over the last hour, the parts it is linked to, and its own actions. Details opens the
// whole part under the pair (part-panel.tsx): every link, Restart, how to connect, a database's
// own numbers, users, updates and going back in time, and Look inside where its engine has it.
import { useQuery } from '@tanstack/react-query'
import { type CSSProperties, useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { serviceMetricsQuery } from '@/api/observe'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump, Panel, StateBadge } from '@/components/panel'
import { Seg } from '@/components/seg'
import { trendArea, trendPath } from '@/components/trend-chart'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { hueOf, type OrbitPart } from '@/routes/apps/orbit'
import { InsidePanel } from '@/routes/apps/part/database/Inside'
import { mysqlLike } from '@/routes/apps/part/database/queries'
import { fmt, PartIcon, partState, peakLine } from '@/routes/apps/parts-map'

const BTN = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong bg-surface')

/** Where a database's own tools are: PostgreSQL's Look inside for developers, MariaDB's and MySQL's for owners. */
export function canLookInside(p: MapPart, developer: boolean, owner: boolean): 'pg' | 'my' | null {
	if (p.kind !== 'database' || p.role !== 'database') return null
	if (mysqlLike(p.engine)) return owner ? 'my' : null
	if (p.engine === 'clickhouse') return null
	return developer ? 'pg' : null
}

/** The last hour of one measure, broken where nothing was measured. */
function Hour({
	values,
	label,
	failed,
}: {
	values: (number | null)[] | undefined
	label: string
	failed: boolean
}) {
	const known = (values ?? []).filter((v): v is number => v != null)
	if (!values || known.length < 2)
		return (
			<p className="mt-2.25 grid h-11.5 place-items-center text-fine text-ink-3">
				{failed ? 'Could not be read' : 'No figures in the last hour'}
			</p>
		)
	const low = Math.min(...known)
	const high = Math.max(...known)
	const span = Math.max(high - low, 0.01)
	return (
		<svg
			viewBox="0 0 1000 180"
			preserveAspectRatio="none"
			role="img"
			aria-label={label}
			className="mt-2.25 block h-11.5 w-full overflow-visible text-hue"
		>
			<path d={trendArea(values, low - span * 0.2, high)} className="fill-current opacity-15" />
			<path
				d={trendPath(values, low - span * 0.2, high)}
				className="fill-none stroke-current"
				strokeWidth={1.6}
				vectorEffect="non-scaling-stroke"
				strokeLinejoin="round"
			/>
		</svg>
	)
}

/** One line of the part's figures. */
function Row({ name, children }: { name: string; children: React.ReactNode }) {
	return (
		<div className="flex flex-wrap items-baseline justify-between gap-x-2.25 border-b border-line py-2.75 text-more">
			<dt className="text-ink-3">{name}</dt>
			<dd className="font-semibold tabular-nums">{children}</dd>
		</div>
	)
}

/** The inspector. `details` says whether the whole part is open under the pair. */
export function PartInspector({
	ws,
	app,
	appName,
	part,
	parts,
	onSelect,
	details,
	onDetails,
	developer,
	owner,
	env,
}: {
	ws: string
	/** The app's address name, for its tabs. */
	app: string
	appName: string
	part: OrbitPart
	parts: OrbitPart[]
	onSelect: (id: string) => void
	details: boolean
	onDetails: () => void
	developer: boolean
	owner: boolean
	/** The environment shown, by name, when it is not the first: every link keeps it. */
	env?: string
}) {
	const [measure, setMeasure] = useState<'cpu' | 'mem'>('cpu')
	const [inside, setInside] = useState(false)
	const st = partState(part)
	const own = !part.outside
	const hour = useQuery({ ...serviceMetricsQuery(ws, part.id, '1h'), enabled: own })
	const day = useQuery({ ...serviceMetricsQuery(ws, part.id, '24h'), enabled: own })
	const db = part.kind === 'database'
	const look = canLookInside(part, developer, owner)
	const q = encodeURIComponent(part.name) + (env ? `&env=${encodeURIComponent(env)}` : '')
	const tab = (t: string) => `/${ws}/apps/${app}/${t}?part=${q}`
	const linked = parts.filter(
		(x) => x.id !== part.id && ((x.reaches ?? []).includes(part.id) || (part.reaches ?? []).includes(x.id)),
	)
	const memory = part.limitBytes ? (
		<>
			{fmt(part.memBytes)} <span className="font-normal text-ink-3">of {fmt(part.limitBytes)}</span>
		</>
	) : (
		<>
			{fmt(part.memBytes)} <span className="font-normal text-ink-3">no limit</span>
		</>
	)
	const sampled = part.cpuPct != null
	return (
		<Panel
			v7="part"
			label={`${part.name}, the part chosen`}
			className="flex flex-col"
			title={
				<span className="flex min-w-0 items-center gap-2.25">
					<span
						style={{ '--hue': hueOf(part) } as CSSProperties}
						className="grid size-6 shrink-0 place-items-center rounded-7 hue-ground"
					>
						<PartIcon role={part.role} className="size-4 text-hue" />
					</span>
					<span className="truncate">{part.name}</span>
				</span>
			}
			action={
				<StateBadge tone={part.outside ? 'off' : st.tone} wrap>
					{part.outside ? 'External' : st.word}
				</StateBadge>
			}
		>
			<dl className="px-5.5 @max-dash-m/page:px-4">
				{part.outside ? (
					<Row name="Provider">{part.where ?? 'Off the server'}</Row>
				) : (
					<>
						<Row name="CPU">{sampled ? `${Math.round(part.cpuPct ?? 0)}%` : <NotRead />}</Row>
						<Row name="Memory">{sampled || part.memBytes ? memory : <NotRead />}</Row>
						{peakLine(part) && (
							<p className="-mt-1.5 border-b border-line pb-2 text-fine text-ink-3">{peakLine(part)}</p>
						)}
						<Row name="Stopped, last 24 h">
							{day.data ? day.data.deaths.length : day.isError ? 'Could not be read' : <Looking />}
						</Row>
						<Row name="Copies">
							{/* How many run is only known from a sample: without one, how many are set. */}
							{part.copies != null && part.sampledAt
								? `${part.copies} of ${part.replicas}`
								: `${part.replicas} set`}
						</Row>
					</>
				)}
			</dl>

			{own && (
				<div
					style={{ '--hue': hueOf(part) } as CSSProperties}
					className="mx-5.5 mt-3 mb-0.5 @max-dash-m/page:mx-4"
				>
					<div className="flex flex-wrap items-center justify-between gap-1">
						<small className="text-fine text-ink-3">Last hour</small>
						<Seg
							label="Measure"
							small
							value={measure}
							onChange={setMeasure}
							options={[
								['cpu', 'CPU'],
								['mem', 'Memory'],
							]}
						/>
					</div>
					{hour.isPending ? (
						<p className="mt-2.25 grid h-11.5 place-items-center text-fine text-ink-3">Looking…</p>
					) : (
						<Hour
							failed={hour.isError && !hour.data}
							values={measure === 'cpu' ? hour.data?.cpu.avg : hour.data?.mem.avg}
							label={`${part.name}: ${measure === 'cpu' ? 'CPU' : 'memory'} over the last hour`}
						/>
					)}
				</div>
			)}

			{linked.length > 0 && (
				// biome-ignore lint/a11y/useSemanticElements: a row of links to other parts, not a form.
				<div
					role="group"
					aria-label="Linked parts"
					className="flex flex-wrap gap-x-3 gap-y-1.5 px-5.5 pt-3.5 @max-dash-m/page:px-4"
				>
					{linked.map((x) => (
						<button
							key={x.id}
							type="button"
							onClick={() => onSelect(x.id)}
							style={{ '--hue': hueOf(x) } as CSSProperties}
							className="inline-flex items-center gap-1.25 text-note font-medium text-brand hover:underline"
						>
							<PartIcon role={x.role} className="size-3.5 text-hue" />
							{x.name}
						</button>
					))}
				</div>
			)}

			<footer
				data-v7="part-foot"
				className="mt-auto flex flex-wrap items-center gap-2.25 px-5.5 py-3.5 text-note text-ink-2 @max-dash-m/page:px-4"
			>
				{look && (
					<Button size="sm" onClick={() => setInside(true)}>
						<Glyph name="database" size="sm" data-icon="inline-start" />
						Look inside
					</Button>
				)}
				{part.outside ? (
					developer && (
						<Jump href={`/${ws}/apps/${app}/variables${env ? `?env=${encodeURIComponent(env)}` : ''}`}>
							Variables
						</Jump>
					)
				) : (
					<>
						{developer && (
							<Go href={tab('logs')} className={BTN}>
								<Glyph name="logs" size="sm" data-icon="inline-start" />
								Logs
							</Go>
						)}
						{developer && !db && (
							<Go href={tab('terminal')} className={BTN}>
								<Glyph name="terminal" size="sm" data-icon="inline-start" />
								Terminal
							</Go>
						)}
						{!developer && (
							<Go href={tab('metrics')} className={BTN}>
								Metrics
							</Go>
						)}
					</>
				)}
				{!part.outside && (
					<button type="button" aria-expanded={details} onClick={onDetails} className={BTN}>
						{details ? 'Hide details' : 'Details'}
					</button>
				)}
			</footer>
			{look && (
				<InsidePanel
					ws={ws}
					id={part.id}
					title={`${appName}’s ${look === 'my' ? (part.engine === 'mysql' ? 'MySQL' : 'MariaDB') : 'PostgreSQL'}`}
					mysql={look === 'my'}
					owner={owner}
					open={inside}
					onOpenChange={setInside}
				/>
			)}
		</Panel>
	)
}

/** A figure not read yet: said, never 0. */
function Looking() {
	return <span className="font-normal text-ink-3">Looking…</span>
}

/** A figure with no sample in the last five minutes. */
function NotRead() {
	return <span className="font-normal text-ink-3">No recent figures</span>
}
