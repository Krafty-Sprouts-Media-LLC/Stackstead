// v6's part in place (the v6 drawing partDetail): the part opened under the map,
// with its state, what it uses now, its address inside the app to copy, and
// links to the app's tabs with the part chosen (?part=<name>). A database is a
// part like any other (ruling 2026-11-24): its links are the same tabs, its
// backups open on the Backups page, and How to connect shows its connection
// details and the tunnel steps in place.
import { useMutation, useQuery } from '@tanstack/react-query'
import { CopyIcon, XIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import type { MapPart } from '@/api/app-map'
import { serviceMetricsQuery } from '@/api/observe'
import { restartService } from '@/api/restart'
import { Dot } from '@/components/dot'
import { Go } from '@/components/link'
import { Meter } from '@/components/meter'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { DatabaseConnect } from '@/routes/apps/part/database/Connect'
import { GoingBack } from '@/routes/apps/part/database/GoingBack'
import { InsidePanel } from '@/routes/apps/part/database/Inside'
import { DatabaseNumbers } from '@/routes/apps/part/database/Numbers'
import { mysqlLike } from '@/routes/apps/part/database/queries'
import { UpdateLine } from '@/routes/apps/part/database/Update'
import { UserLines } from '@/routes/apps/part/database/Users'
import { LastRuns } from '@/routes/apps/part/LastRuns'
import { useServiceLogs } from '@/routes/apps/part/Logs'
import { fmt, partState, partUse, peakLine } from '@/routes/apps/parts-map'

const LINK = cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-ink-2')

/** A line of the last hour, drawn small (v6 chart). Missing points leave a gap. */
function Spark({ values, max, label }: { values: (number | null)[]; max?: number; label: string }) {
	const pts = values.filter((v): v is number => v != null)
	if (pts.length < 2) return <p className="mt-1 text-note text-ink-3">No numbers in the last hour</p>
	const top = max ?? Math.max(...pts, 1)
	const step = 100 / Math.max(1, values.length - 1)
	const line = values
		.map((v, i) => (v == null ? null : `${(i * step).toFixed(2)},${((1 - v / top) * 26 + 2).toFixed(2)}`))
		.filter(Boolean)
		.join(' ')
	return (
		<svg
			viewBox="0 0 100 30"
			preserveAspectRatio="none"
			className="mt-1 h-7 w-full"
			role="img"
			aria-label={label}
		>
			<polyline
				points={line}
				fill="none"
				className="stroke-ink-3"
				strokeWidth={1.5}
				vectorEffect="non-scaling-stroke"
			/>
		</svg>
	)
}

/** The open part. */
export function PartPanel({
	app,
	ws,
	part,
	onClose,
	developer = true,
	admin = false,
	owner = false,
	appName,
	env,
}: {
	ws: string
	/** The app the part is in: an app part's links are the app's tabs, with the part chosen. */
	app: string
	part: MapPart
	onClose: () => void
	/** Logs and settings need a developer; viewers get the pages they may open. */
	developer?: boolean
	/** Admins and owners may turn on where a database's time goes. */
	admin?: boolean
	/** Owners may allow changes to a database for 15 minutes. */
	owner?: boolean
	/** The app's name, for "Inside Telema’s PostgreSQL". */
	appName?: string
	/** The environment shown, by name, when it is not the first: every link keeps it. */
	env?: string
}) {
	const st = partState(part)
	// Up only for a run (#2003): its runs, and nothing of a part that is kept running.
	const job = part.role === 'job' && !part.outside
	const [connecting, setConnecting] = useState(false)
	const [inside, setInside] = useState(false)
	// PostgreSQL only: Redis's Terminal opens redis-cli. Admins and owners,
	// and developers where an admin allowed it (the server says which).
	const db = part.kind === 'database'
	// PostgreSQL's own tools (Look inside, where time goes, going back to a
	// second, updates offered); MariaDB and MySQL have Users, Backups,
	// Numbers, Terminal, Memory & CPU and Settings (decision 0020).
	// ClickHouse has neither (#715): its Backups, Terminal and Settings only.
	const pg = db && part.role === 'database' && !mysqlLike(part.engine) && part.engine !== 'clickhouse'
	// MariaDB and MySQL: Look inside holds only Change data, for owners (decision 0020, owner 2026-12-07).
	const my = db && part.role === 'database' && mysqlLike(part.engine)
	const canLook = (pg && developer) || (my && owner)
	const name = encodeURIComponent(part.name) + (env ? `&env=${encodeURIComponent(env)}` : '')
	const tab = (t: string) => `/${ws}/apps/${app}/${t}?part=${name}`
	const all: [string, string, boolean][] = db
		? [
				['Metrics', tab('metrics'), true],
				['Logs', tab('logs'), developer],
				['Backups', `/${ws}/backups?app=${encodeURIComponent(app)}&part=${name}`, true],
				['Settings', tab('settings'), developer],
			]
		: [
				['Deployments', tab('deployments'), true],
				['Logs', tab('logs'), developer],
				['Metrics', tab('metrics'), true],
				['Settings', tab('settings'), developer],
			]
	const links = all.filter((l) => l[2])
	const restart = useMutation({
		mutationFn: () => restartService(ws, part.id),
		onSuccess: () => toast.success(`${part.name} is restarting`),
		onError: (e: Error) => toast.error(e.message),
	})
	const metrics = useQuery({ ...serviceMetricsQuery(ws, part.id, '1h'), enabled: !!ws && !db && !job })
	const recent = useServiceLogs(ws, part.id, developer && !db).lines.slice(-4)
	const address = part.port ? `${part.name}:${part.port}` : ''
	// Only running is known: nothing tells when it fails, but its own output (#905).
	const noCheck =
		!db && !job && !part.outside && part.status !== 'new' && (part.healthKind ?? 'stays-up') === 'stays-up'
	const memPct = part.limitBytes ? (part.memBytes / part.limitBytes) * 100 : null
	return (
		<section
			aria-label={part.name}
			className="min-w-0 rounded-card border border-line bg-surface px-5.5 py-4.5 shadow-panel max-page:rounded-13 max-page:px-4"
		>
			<div className="flex flex-wrap items-center gap-2.5">
				<b className="text-base font-semibold">{part.name}</b>
				<span className="inline-flex items-center gap-1.5 text-ui font-medium">
					<Dot tone={st.tone} />
					{st.word}
				</span>
				<span className="flex-1" />
				{links.map(([name, href]) => (
					<Go key={name} href={href} className={LINK}>
						{name}
					</Go>
				))}
				{canLook && (
					<button type="button" className={LINK} onClick={() => setInside(true)}>
						Look inside
					</button>
				)}
				{developer && !db && (
					<>
						<Go href={tab('terminal')} className={LINK}>
							Terminal
						</Go>
						{!job && (
							<button
								type="button"
								disabled={restart.isPending}
								className={LINK}
								onClick={() => restart.mutate()}
							>
								Restart
							</button>
						)}
					</>
				)}
				<button
					type="button"
					onClick={onClose}
					aria-label="Close"
					className={cn(buttonVariants({ variant: 'ghost', size: 'icon-sm' }))}
				>
					<XIcon aria-hidden="true" />
				</button>
			</div>
			{noCheck && (
				<p className="mt-2 text-note text-ink-2">
					No health check: only running is known, so a part that runs but fails shows no sign here.{' '}
					{developer && (
						<Go href={`${tab('settings')}&sec=health`} className={LINK}>
							Add a check
						</Go>
					)}
				</p>
			)}
			{job && <LastRuns ws={ws} part={part} href={tab('deployments')} />}
			{!job && (
				<div className="mt-3.5 grid gap-5 sm:grid-cols-3">
					<div>
						<p className="text-note text-ink-3">CPU</p>
						<p className="text-lg font-semibold tabular-nums">
							{part.cpuPct == null ? '—' : `${Math.round(part.cpuPct)}%`}
						</p>
						{!db && metrics.data && (
							<Spark values={metrics.data.cpu.avg} label={`${part.name} CPU, last hour`} />
						)}
					</div>
					<div>
						<p className="text-note text-ink-3">Memory</p>
						<p className="text-lg font-semibold tabular-nums">{partUse(part).split(',')[0]}</p>
						{peakLine(part) && (
							<p className="text-note text-ink-3">{`${fmt(part.memBytes)} now · ${peakLine(part)}`}</p>
						)}
						{memPct != null && <Meter pct={memPct} label={`${part.name} memory`} className="mt-1" />}
						{!db && metrics.data && (
							<Spark
								values={metrics.data.mem.avg}
								max={metrics.data.memLimitBytes || undefined}
								label={`${part.name} memory, last hour`}
							/>
						)}
					</div>
					<div>
						<p className="text-note text-ink-3">Reached from the internet</p>
						<p className="text-ui">{part.public ? part.domains.join(', ') : 'No, only by the app’s parts'}</p>
					</div>
				</div>
			)}
			{db && (
				<DatabaseNumbers ws={ws} id={part.id} redis={part.role === 'cache'} statements={pg} admin={admin} />
			)}
			{db && <UpdateLine ws={ws} id={part.id} name={part.name} redis={part.role === 'cache'} admin={admin} />}
			{db && part.role === 'database' && <UserLines ws={ws} id={part.id} />}
			{pg && <GoingBack ws={ws} id={part.id} developer={developer} admin={admin} />}
			{(address || db) && (
				<div className="mt-3.5 flex flex-wrap items-center gap-2 text-note">
					{address && <span className="text-ink-3">From the app’s parts</span>}
					{address && (
						<button
							type="button"
							className="inline-flex items-center gap-1.5 rounded-md bg-sunken px-2 py-0.5 font-mono text-ink hover:bg-fill-2"
							onClick={() => {
								void navigator.clipboard?.writeText(address)
								toast.success('Address copied', { description: address })
							}}
						>
							{address}
							<CopyIcon className="size-3.5 text-ink-3" aria-hidden="true" />
						</button>
					)}
					{db && !mysqlLike(part.engine) && part.engine !== 'clickhouse' && (
						<button
							type="button"
							aria-expanded={connecting}
							className="text-brand hover:underline"
							onClick={() => setConnecting((x) => !x)}
						>
							{connecting ? 'Hide how to connect' : 'How to connect'}
						</button>
					)}
				</div>
			)}
			{developer && !db && recent.length > 0 && (
				<div className="mt-3.5 grid gap-0.5 rounded-lg bg-sunken px-3 py-2 font-mono text-tag text-ink-2">
					{recent.map((l, i) => (
						// biome-ignore lint/suspicious/noArrayIndexKey: the last lines only grow, in order
						<span key={i} className={cn('truncate', l.stream === 'stderr' && 'text-err-ink')}>
							{l.text}
						</span>
					))}
				</div>
			)}
			{canLook && (
				<InsidePanel
					ws={ws}
					id={part.id}
					title={`${appName ?? app}’s ${my ? (part.engine === 'mysql' ? 'MySQL' : 'MariaDB') : 'PostgreSQL'}`}
					mysql={my}
					owner={owner}
					open={inside}
					onOpenChange={setInside}
				/>
			)}
			{db && connecting && (
				<div className="mt-5 border-t border-line pt-5">
					<DatabaseConnect id={part.id} />
				</div>
			)}
		</section>
	)
}
