// Databases list and the database page (demo v2's data.js): overview, data,
// backups, metrics, logs, users and settings, each tab in the address.
import { CloudUploadIcon, CopyIcon, DownloadIcon, LoaderCircleIcon, PlayIcon, PlusIcon, TableIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { A, EmptyState, Explain, Facts, Hint, Meter, PageHeader, Panel, RangePicker, SimpleTable, Status, SvcStatus, svcTone, Tag } from '../../components/kit'
import { BackupSettingsPanel, BackupWord, NONE, policyName, useBackups } from '../../components/backup-settings'
import { MetricChart } from '../../components/metric-chart'
import { StepRunner } from '../../components/steps'
import { series } from '../../data/series'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { Choice, copy, LogView, type LogLine, restorePoints, RouteTabs, Row, Rows, Segmented, SvcIcon, useOnce } from './common'
import { ConnectFromComputer, DbDetails, DbVersionRow, LinkedApps, NewDbVersion, RedisSettings, TunnelAccessRow, UpgradeCheck } from './db-phase2'
import { engineLabel, setDbx, useP2 } from './phase2'
import { RestoreWizard } from './restore'

/* ---------- Databases list ---------- */

/** The Backups column: live backup settings, not the sample data's. */
function DbBackup({ d }: { d: Service }) {
	const { ws } = useApp()
	const { cfg } = useBackups()
	const c = cfg(d)
	if (c.policy === NONE) return <Status tone="warn">Not backed up</Status>
	if (d.backup.db !== 'ok') return <Status tone="idle">Settings only (cache)</Status>
	return <Status tone="ok">{c.pitr ? 'Point-in-time' : policyName(ws, c.policy)}</Status>
}

export function DatabasesPage() {
	const { ws, go, project, wsId } = useApp()
	const p2 = useP2()
	const dbs = ws.services.filter((s) => s.kind === 'database')
	const [adding, setAdding] = useState(false)
	const { cfg } = useBackups()
	const unhealthy = dbs.filter((d) => d.status !== 'healthy')
	const pitr = dbs.filter((d) => cfg(d).pitr && cfg(d).policy !== NONE)
	return (
		<>
			<PageHeader
				title="Databases"
				desc="Managed databases with backups, monitoring and a query console built in. They are private to their environment unless you turn on public access."
				status={
					dbs.length
						? {
								tone: unhealthy.length ? 'warn' : 'ok',
								word: unhealthy.length ? `${unhealthy.length} need${unhealthy.length === 1 ? 's' : ''} attention` : 'All healthy',
								sentence: (
									<>
										{dbs.length} database{dbs.length === 1 ? '' : 's'}, {unhealthy.length ? `${dbs.length - unhealthy.length} healthy` : 'all healthy and backed up'}.
										{pitr.length > 0 && (
											<>
												{' '}
												{pitr.map((d) => d.name).join(', ')} can be restored to any second in the last 7 days.
											</>
										)}
									</>
								),
							}
						: undefined
				}
				actions={
					<Button size="sm" onClick={() => setAdding(true)}>
						<PlusIcon data-icon="inline-start" />
						New database
					</Button>
				}
			/>
			<Panel pad={false}>
				{dbs.length ? (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={dbs}
							onRow={(d) => go(`#/database/${d.id}`)}
							cols={[
								{
									h: 'Database',
									cell: (d) => (
										<div className="flex items-center gap-2.5">
											<SvcIcon s={d} />
											<div>
												<A to={`#/database/${d.id}`}>{d.name}</A>
												<div className="text-[12px] text-muted-foreground">{engineLabel(p2, wsId, d)}</div>
											</div>
										</div>
									),
								},
								{
									h: 'Project',
									cell: (d) => (
										<span className="inline-flex items-center gap-1.5 whitespace-nowrap">
											{project(d.project)?.name} <Tag>{d.env}</Tag>
										</span>
									),
								},
								{ h: 'Status', cell: (d) => <SvcStatus status={d.status} /> },
								{ h: 'Size', cell: (d) => `${d.sizeGb} GB` },
								{
									h: 'Connections',
									className: 'w-36',
									cell: (d) => (
										<>
											<div className="tabular-nums">
												{d.conns} / {d.maxConns}
											</div>
											<Meter pct={((d.conns ?? 0) / (d.maxConns || 1)) * 100} label={`${d.name} connections`} />
										</>
									),
								},
								{ h: 'Backups', cell: (d) => <DbBackup d={d} /> },
								{ h: 'Server', cell: (d) => <A to={`#/server/${d.server}`}>{d.server}</A> },
							]}
						/>
					</div>
				) : (
					<EmptyState
						icon="ph-database"
						title="No databases yet"
						text="Add PostgreSQL, MariaDB or Redis. It is backed up and monitored from the start, and apps in the same environment get its address automatically."
						action={
							<Button size="sm" onClick={() => setAdding(true)}>
								<PlusIcon data-icon="inline-start" />
								New database
							</Button>
						}
					/>
				)}
			</Panel>
			<NewDatabaseDialog open={adding} onOpenChange={setAdding} />
		</>
	)
}

const ENGINES: Record<string, { label: string; engine: string; port: number; mem: number }> = {
	postgres: { label: 'PostgreSQL 18', engine: 'PostgreSQL 18', port: 5432, mem: 1024 },
	mariadb: { label: 'MariaDB 11.4', engine: 'MariaDB 11.4', port: 3306, mem: 1024 },
	redis: { label: 'Redis 8', engine: 'Redis 8', port: 6379, mem: 256 },
}

function NewDatabaseDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">{open && <NewDatabase close={() => onOpenChange(false)} />}</DialogContent>
		</Dialog>
	)
}

function NewDatabase({ close }: { close: () => void }) {
	const { ws, update, go, wsId } = useApp()
	const [type, setType] = useState('postgres')
	const [major, setMajor] = useState('18')
	const [vector, setVector] = useState(false)
	const [name, setName] = useState('')
	const [proj, setProj] = useState(ws.projects[0]?.id ?? '')
	const [server, setServer] = useState(ws.servers.find((s) => s.role !== 'Builds')?.id ?? ws.servers[0]?.id ?? '')
	const [running, setRunning] = useState(false)
	const [done, setDone] = useState(false)
	const p = ws.projects.find((x) => x.id === proj)
	const taken = ws.services.some((s) => s.id === name)
	const valid = /^[a-z][a-z0-9-]{1,30}$/.test(name) && !taken
	const e0 = ENGINES[type]
	const e = type === 'postgres' ? { ...e0, label: `PostgreSQL ${major}`, engine: `PostgreSQL ${major}` } : e0
	const create = useOnce(() => {
		setDone(true)
		update((w) => {
			w.services.push({
				id: name,
				name,
				title: `${e.label} database`,
				project: proj,
				env: p?.envs[0] ?? 'production',
				kind: 'database',
				type,
				engine: e.engine,
				status: 'healthy',
				url: `${name}:${e.port} (private)`,
				server,
				cpu: 1,
				memMb: Math.round(e.mem * 0.1),
				memLimitMb: e.mem,
				cpuLimit: 1,
				sizeGb: 0.01,
				conns: 0,
				maxConns: type === 'redis' ? 10000 : type === 'mariadb' ? 151 : 100,
				backup: { db: type === 'redis' ? 'na' : 'ok', files: 'na', settings: 'ok' },
				lastDeploy: null,
			})
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `created the ${e.label} database`, target: name })
		})
		const made = { id: name, name, type, engine: e.engine, memLimitMb: e.mem } as Service
		setDbx(wsId, made, (x) => {
			x.major = type === 'postgres' ? major : x.major
			x.minor = type === 'postgres' ? `${major}.1` : x.minor
			x.pgvector = type === 'postgres' && vector
		})
		toast.success(`${name} is running and backed up hourly.`)
	})
	return (
		<>
			<DialogHeader>
				<DialogTitle>New database</DialogTitle>
				<DialogDescription>Private to its environment. Apps in that environment get its address and password as environment variables.</DialogDescription>
			</DialogHeader>
			{running ? (
				<StepRunner
					steps={[`Pulling ${e.engine}${type === 'postgres' && vector ? ' with pgvector' : ''} image on ${server}`, 'Creating a private volume', 'Generating a strong password (stored encrypted, given to the container as a file)', 'Starting and waiting for it to accept connections', type === 'redis' ? 'Backing up its settings nightly' : 'Attaching the Databases hourly backup policy']}
					onDone={create}
				/>
			) : (
				<div className="space-y-3 text-[13px]">
					<div>
						<p className="mb-1 font-medium">Engine</p>
						<Segmented label="Engine" value={type} onChange={setType} options={Object.entries(ENGINES).map(([k, v]) => [k, k === 'postgres' ? 'PostgreSQL' : v.label])} />
					</div>
					<NewDbVersion type={type} major={major} setMajor={setMajor} vector={vector} setVector={setVector} />
					<Hint>One copy, always: a database never runs as several copies. Its data lives on its own volume.</Hint>
					<div>
						<label htmlFor="db-name" className="mb-1 block font-medium">
							Name
						</label>
						<Input id="db-name" value={name} onChange={(ev) => setName(ev.target.value.toLowerCase())} placeholder="orders-db" className="font-mono" autoComplete="off" />
						{taken && <p className="mt-1 text-[12px] text-destructive">A service called {name} already exists.</p>}
						<Hint className="mt-1">Lowercase letters, numbers and hyphens. Apps reach it at this name.</Hint>
					</div>
					<div className="grid gap-3 sm:grid-cols-2">
						<div>
							<p className="mb-1 font-medium">Project</p>
							<Choice label="Project" value={proj} onChange={setProj} options={ws.projects.map((x) => [x.id, x.name])} />
						</div>
						<div>
							<p className="mb-1 font-medium">Server</p>
							<Choice label="Server" value={server} onChange={setServer} options={ws.servers.map((x) => [x.id, `${x.name} (${x.label})`])} />
						</div>
					</div>
				</div>
			)}
			<DialogFooter>
				{!running ? (
					<>
						<Button variant="ghost" onClick={close}>
							Cancel
						</Button>
						<Button disabled={!valid} onClick={() => setRunning(true)}>
							Create database
						</Button>
					</>
				) : (
					<Button
						disabled={!done}
						onClick={() => {
							close()
							go(`#/database/${name}`)
						}}
					>
						Open {name}
					</Button>
				)}
			</DialogFooter>
		</>
	)
}

/* ---------- Database page ---------- */

const TABS: [string, string, string][] = [
	['overview', 'Overview', 'ph-gauge'],
	['data', 'Data', 'ph-table'],
	['backups', 'Backups', 'ph-shield-check'],
	['metrics', 'Metrics', 'ph-chart-line'],
	['logs', 'Logs', 'ph-scroll'],
	['users', 'Users & access', 'ph-users'],
	['settings', 'Settings', 'ph-gear'],
]

/** "Back up now" with its running state; adds a run to the Backups hub. */
function BackupNow({ d }: { d: Service }) {
	const { update } = useApp()
	const [busy, setBusy] = useState(false)
	return (
		<Button
			size="sm"
			variant="outline"
			disabled={busy}
			onClick={() => {
				setBusy(true)
				setTimeout(() => {
					setBusy(false)
					update((w) => {
						w.backups.runs.unshift({
							id: `r-${9100 + w.backups.runs.length}`,
							target: d.name,
							kind: d.type === 'redis' ? 'Settings' : 'Database',
							policy: 'Manual',
							started: 'Just now',
							duration: '14 s',
							size: d.type === 'redis' ? '1 MB' : `${Math.max(1, Math.round((d.sizeGb ?? 0) * 45))} MB`,
							status: 'ok',
							dest: w.backups.destinations[0]?.id ?? '',
						})
					})
					toast.success('Backup finished and verified.')
				}, 1800)
			}}
		>
			{busy ? <LoaderCircleIcon data-icon="inline-start" className="animate-spin" /> : <CloudUploadIcon data-icon="inline-start" />}
			{busy ? 'Backing up' : 'Back up now'}
		</Button>
	)
}

export function DatabasePage() {
	const { route, svc, ws, go, wsId } = useApp()
	const p2 = useP2()
	const d = svc(route.parts[1] ?? '')
	const { cfg } = useBackups()
	if (!d || d.kind !== 'database')
		return (
			<>
				<PageHeader title="Database" />
				<EmptyState
					icon="ph-database"
					title="Database not found"
					text="It may belong to another workspace, or it was removed."
					action={
						<Button size="sm" variant="outline" nativeButton={false} render={<a href="#/databases" />}>
							All databases
						</Button>
					}
				/>
			</>
		)
	const tab = TABS.some(([k]) => k === route.q.tab) ? route.q.tab : 'overview'
	const bk = cfg(d)
	const usedBy = ws.services.filter((s) => (s.depends ?? []).includes(d.id))
	const sentence =
		d.type === 'redis'
			? 'This is a cache: its contents can be rebuilt, so only its settings are backed up.'
			: `${d.conns} active connections out of ${d.maxConns}. ${bk.policy === NONE ? 'It is not backed up.' : bk.pitr ? 'You can restore to any second in the last 7 days.' : 'Backed up every hour, last at 10:00.'} No slow queries in the last hour${d.id === 'orders-db' ? ' except 2 from booking-api (see below)' : ''}.`
	const body: Record<string, ReactNode> = {
		overview: <Overview d={d} />,
		data: <DataTab d={d} />,
		backups: <BackupsTab d={d} />,
		metrics: <MetricsTab d={d} />,
		logs: <LogsTab d={d} />,
		users: <UsersTab d={d} />,
		settings: <SettingsTab d={d} />,
	}
	return (
		<>
			<div className="flex items-start gap-3">
				<div className="hidden pt-5 sm:block">
					<SvcIcon s={d} size="lg" />
				</div>
				<div className="min-w-0 flex-1">
					<PageHeader
						crumb={
							<>
								<A to="#/databases">Databases</A> / {d.title}. {engineLabel(p2, wsId, d)}
							</>
						}
						title={
							<span className="inline-flex flex-wrap items-center gap-2">
								{d.name} <Tag>{d.env}</Tag>
							</span>
						}
						status={{ tone: svcTone(d.status), word: { healthy: 'Healthy', degraded: 'Degraded', failed: 'Failed', sleeping: 'Sleeping', stopped: 'Stopped', deploying: 'Deploying' }[d.status], sentence }}
						actions={
							<>
								<Button size="sm" variant="outline" onClick={() => go(`#/database/${d.id}?tab=data`)}>
									<TableIcon data-icon="inline-start" />
									Open data
								</Button>
								<BackupNow d={d} />
							</>
						}
					/>
				</div>
			</div>
			<Facts
				items={[
					['Engine', engineLabel(p2, wsId, d), 'One copy, always'],
					['Size', `${d.sizeGb} GB`],
					['Connections', `${d.conns} of ${d.maxConns}`],
					[
						'Used by',
						usedBy.length
							? usedBy.map((s, i) => (
									<span key={s.id}>
										{i > 0 && ', '}
										<A to={`#/service/${s.id}`}>{s.name}</A>
									</span>
								))
							: 'n/a',
					],
					['Backups', bk.policy === NONE ? <Status tone="warn">Not backed up</Status> : bk.pitr ? 'Any second, last 7 days' : d.backup.db === 'ok' ? 'Hourly' : 'Settings only'],
					['Server', <A to={`#/server/${d.server}`}>{d.server}</A>],
				]}
			/>
			<div className="mt-5">
				<RouteTabs base={`#/database/${d.id}`} active={tab} items={TABS} />
			</div>
			{body[tab]}
		</>
	)
}

function connStrings(d: Service): [string, string, boolean][] {
	const scheme = ({ postgres: 'postgresql', mariadb: 'mysql', redis: 'redis' } as Record<string, string>)[d.type] ?? d.type
	const port = ({ postgres: 5432, mariadb: 3306, redis: 6379 } as Record<string, number>)[d.type] ?? 0
	return [
		['From your services', `${scheme}://app:••••••••@${d.name}:${port}/${d.type === 'redis' ? '0' : 'app'}`, true],
		['From the internet', 'Off (recommended)', false],
	]
}

function Overview({ d }: { d: Service }) {
	const { range, ws } = useApp()
	// The app that uses this database: one in the same project and environment.
	const caller = ws.services.find((s) => s.kind === 'app' && s.project === d.project && s.env === d.env)?.name ?? 'app'
	const g = (k: string, b: number, a: number, n: number, dp = 0) => series(k + d.id, range, b, a, n, { dp })
	const conns = d.conns ?? 0
	const max = d.maxConns ?? 100
	const tables: [string, string, string][] =
		d.type === 'postgres'
			? [
					['bookings', '41,882', '1.9 GB'],
					['slots', '220,410', '1.1 GB'],
					['customers', '9,204', '310 MB'],
					['audit_log', '1.2 M', '980 MB'],
				]
			: d.type === 'mariadb'
				? [
						['wp_posts', '3,912', '410 MB'],
						['wp_postmeta', '88,120', '690 MB'],
						['wp_wc_orders', '6,201', '220 MB'],
					]
				: [['(keys)', '18,400', '52 MB']]
	const slow: [string, string, string, string][] =
		d.id === 'orders-db'
			? [
					['SELECT * FROM slots WHERE day = $1 ORDER BY starts_at', '4,812', '1.42 s', 'booking-api'],
					['SELECT count(*) FROM bookings WHERE status = $1', '388', '0.61 s', 'booking-api'],
					['UPDATE sessions SET last_seen = $1 WHERE id = $2', '9,120', '4 ms', 'portal-web'],
				]
			: [['SELECT option_value FROM wp_options WHERE autoload = $1', '2,201', '38 ms', caller]]
	return (
		<div className="grid gap-5 xl:grid-cols-3">
			<div className="min-w-0 space-y-5 xl:col-span-2">
				<Panel title="Connect" pad={false}>
					<div className="overflow-x-auto">
						<SimpleTable
							rows={connStrings(d)}
							cols={[
								{ h: 'Connection', cell: (c) => <span className="whitespace-nowrap">{c[0]}</span> },
								{ h: 'Address', cell: (c) => <span className="font-mono text-[12px]">{c[1]}</span> },
								{
									h: <span className="sr-only">Action</span>,
									className: 'text-right',
									cell: (c) =>
										c[2] ? (
											<Button variant="ghost" size="icon-sm" aria-label="Copy connection address" onClick={() => copy(c[1].replace('••••••••', 'APP_PASSWORD'))}>
												<CopyIcon />
											</Button>
										) : (
											<Button size="sm" variant="outline" onClick={() => toast('Public access is off. Turn it on in Settings, or connect from your computer with stackstead db connect (below).')}>
												Enable
											</Button>
										),
								},
							]}
						/>
					</div>
					<Hint className="px-4 pb-3">Linked apps get this address with the password filled in as {d.type === 'redis' ? 'REDIS_URL' : 'DATABASE_URL'}, set automatically. See Linked apps.</Hint>
				</Panel>
				<ConnectFromComputer d={d} />
				<div className="grid gap-4 md:grid-cols-2">
					<div className="md:col-span-2 flex justify-end">
						<RangePicker />
					</div>
					<ChartBox title="Connections" value={`${conns} of ${max}`}>
						<MetricChart range={range} height={120} max={max > 1000 ? undefined : max} series={[{ key: 'conn', name: 'Connections', values: g('conn', conns, conns * 0.3, conns * 0.2) }]} />
					</ChartBox>
					<ChartBox title="Queries per second" value={d.type === 'redis' ? '840' : '212'}>
						<MetricChart range={range} height={120} series={[{ key: 'qps', name: 'QPS', values: g('qps', d.type === 'redis' ? 840 : 212, 90, 60) }]} />
					</ChartBox>
				</div>
				{d.type !== 'redis' && (
					<Panel title="Slowest queries, last hour" pad={false} actions={<Explain q={`How can I speed up the slow queries on ${d.name}?`} label="Suggest fixes" />}>
						<div className="overflow-x-auto">
							<SimpleTable
								rows={slow}
								cols={[
									{ h: 'Query', cell: (q) => <span className="font-mono text-[12px]">{q[0]}</span> },
									{ h: 'Calls', cell: (q) => q[1] },
									{ h: 'Avg', cell: (q) => <span className="whitespace-nowrap">{q[2]}</span> },
									{ h: 'From', cell: (q) => <A to={`#/service/${q[3]}`}>{q[3]}</A> },
								]}
							/>
						</div>
					</Panel>
				)}
			</div>
			<div className="space-y-5">
				<DbDetails d={d} />
				<LinkedApps d={d} />
				<Panel title="Storage">
					<div className="text-[13px]">
						<div className="mb-1 flex justify-between">
							<span>{d.sizeGb} GB used</span>
							<span className="text-muted-foreground">of 20 GB volume</span>
						</div>
						<Meter pct={((d.sizeGb ?? 0) / 20) * 100} label="Storage used" />
						<Hint className="mt-2">Grows about 60 MB a week. No action needed this year.</Hint>
					</div>
				</Panel>
				<Panel title="Largest tables" pad={false}>
					<SimpleTable
						dense
						rows={tables}
						cols={[
							{ h: 'Table', cell: (t) => <span className="font-mono text-[12px]">{t[0]}</span> },
							{ h: 'Rows', cell: (t) => t[1] },
							{ h: 'Size', cell: (t) => t[2] },
						]}
					/>
				</Panel>
			</div>
		</div>
	)
}

function ChartBox({ title, value, sub, children }: { title: string; value: ReactNode; sub?: ReactNode; children: ReactNode }) {
	return (
		<section className="rounded-xl bg-card p-4 ring-1 ring-foreground/10">
			<div className="mb-3">
				<div className="text-[12px] text-muted-foreground">{title}</div>
				<div className="mt-0.5 text-lg font-semibold tabular-nums">{value}</div>
				{sub && <div className="text-[12px] text-muted-foreground">{sub}</div>}
			</div>
			{children}
		</section>
	)
}

function DataTab({ d }: { d: Service }) {
	const pg = d.type === 'postgres'
	const tables = pg ? ['bookings', 'slots', 'customers', 'audit_log', 'reminders', 'migrations'] : ['wp_posts', 'wp_postmeta', 'wp_options', 'wp_users', 'wp_wc_orders']
	const [table, setTable] = useState(tables[0])
	const [sql, setSql] = useState(pg ? 'SELECT id, customer_id, starts_at, status\nFROM bookings\nORDER BY starts_at DESC\nLIMIT 5;' : "SELECT ID, post_title, post_status FROM wp_posts\nWHERE post_type = 'product' LIMIT 5;")
	const [mode, setMode] = useState('ro')
	const [confirmRw, setConfirmRw] = useState(false)
	const [keys, setKeys] = useState('availability:*')
	if (d.type === 'redis')
		return (
			<Panel title="Keys">
				<p className="text-[13px] text-muted-foreground">Browse keys by pattern. Read-only by default.</p>
				<div className="mt-3 flex flex-wrap gap-2">
					<Input aria-label="Key pattern" value={keys} onChange={(e) => setKeys(e.target.value)} className="w-72 font-mono" />
					<Button size="sm" variant="outline" onClick={() => toast(`Found 1,204 keys matching ${keys}. Showing the first 50 (demo).`)}>
						Browse
					</Button>
				</div>
			</Panel>
		)
	const run = () => {
		toast(mode === 'ro' ? 'Ran in 4 ms (read-only transaction).' : `Snapshot of ${d.name} taken, then ran in 6 ms. 0 rows changed.`)
	}
	const cols = pg ? ['id', 'customer_id', 'starts_at', 'status'] : ['ID', 'post_title', 'post_status']
	const rows: (string | number)[][] = pg
		? [
				[41882, 9113, '2026-11-07 10:30', 'confirmed'],
				[41881, 2207, '2026-11-07 10:00', 'confirmed'],
				[41880, 8840, '2026-11-07 09:30', 'pending'],
				[41879, 1022, '2026-11-06 17:00', 'cancelled'],
				[41878, 9113, '2026-11-06 16:30', 'confirmed'],
			]
		: [
				[3911, 'Agege bread (large)', 'publish'],
				[3907, 'Coconut buns (6)', 'publish'],
				[3899, 'Meat pie', 'publish'],
				[3890, 'Chin chin (500 g)', 'draft'],
				[3884, 'Puff puff (12)', 'publish'],
			]
	return (
		<div className="grid gap-5 lg:grid-cols-[220px_1fr]">
			<Panel title="Tables">
				<ul className="space-y-0.5">
					{tables.map((t) => (
						<li key={t}>
							<button
								type="button"
								onClick={() => {
									setTable(t)
									setSql(`SELECT *\nFROM ${t}\nLIMIT 5;`)
								}}
								className={cn('w-full rounded px-2 py-1 text-left font-mono text-[12px]', t === table ? 'bg-muted' : 'hover:bg-muted/50')}
								aria-current={t === table}
							>
								{t}
							</button>
						</li>
					))}
				</ul>
			</Panel>
			<div className="min-w-0 space-y-4">
				<Panel title="Query">
					<Textarea aria-label="SQL query" rows={4} value={sql} onChange={(e) => setSql(e.target.value)} className="font-mono text-[13px]" />
					<div className="mt-2 flex flex-wrap items-center gap-2">
						<Button size="sm" onClick={() => (mode === 'rw' ? setConfirmRw(true) : run())}>
							<PlayIcon data-icon="inline-start" />
							Run
						</Button>
						<Segmented
							label="Query mode"
							value={mode}
							onChange={setMode}
							options={[
								['ro', 'Read-only'],
								['rw', 'Allow changes'],
							]}
						/>
						<Explain q="Write a query that shows bookings per day for the last 14 days" label="Write a query for me" />
						<Hint className="ml-auto">Read-only mode cannot change data. Changes ask for confirmation and take a snapshot first.</Hint>
					</div>
				</Panel>
				<Panel
					title={`Result: ${rows.length} rows, 4 ms`}
					pad={false}
					actions={
						<Button size="sm" variant="ghost" onClick={() => toast('Exported result.csv (demo).')}>
							<DownloadIcon data-icon="inline-start" />
							CSV
						</Button>
					}
				>
					<div className="overflow-x-auto">
						<SimpleTable dense rows={rows} cols={cols.map((c, i) => ({ h: <span className="font-mono">{c}</span>, cell: (r: (string | number)[]) => <span className="whitespace-nowrap">{r[i]}</span> }))} />
					</div>
				</Panel>
			</div>
			<AlertDialog open={confirmRw} onOpenChange={setConfirmRw}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>Run with changes allowed?</AlertDialogTitle>
						<AlertDialogDescription>
							This query can change data in {d.name}. A snapshot is taken first, so you can restore it if something goes wrong. The query is recorded in Activity.
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel>Cancel</AlertDialogCancel>
						<AlertDialogAction
							variant="destructive"
							onClick={() => {
								setConfirmRw(false)
								run()
							}}
						>
							Take snapshot and run
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</div>
	)
}

function BackupsTab({ d }: { d: Service }) {
	const { cfg } = useBackups()
	const live = cfg(d)
	const [restore, setRestore] = useState<string | null>(null)
	const [at, setAt] = useState('2026-11-05T09:05')
	const fmtAt = () => {
		const t = new Date(at)
		return Number.isNaN(t.getTime()) ? at : `${t.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })}, ${t.toLocaleTimeString('en-GB', { hour12: false })}`
	}
	const points = restorePoints()
		.map((p) => ({ ...p, size: `${((d.sizeGb ?? 0) * 0.11).toFixed(2)} GB`, kind: 'Hourly' }))
		.slice(0, 6)
	const none = live.policy === NONE
	return (
		<>
			{live.pitr && !none && (
				<Panel title="Restore to a point in time" className="mb-5">
					<div className="flex flex-wrap items-end gap-3">
						<div>
							<label htmlFor="pitr-at" className="mb-1 block text-[12px] font-medium">
								Date and time
							</label>
							<Input id="pitr-at" type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} className="w-60" />
						</div>
						<Button size="sm" onClick={() => setRestore(fmtAt())}>
							Restore to this moment
						</Button>
					</div>
					<Hint className="mt-2">Continuous archiving means you can go back to any second in the last 7 days, for example just before a bad migration.</Hint>
				</Panel>
			)}
			<Panel
				title="Backup runs"
				pad={false}
				hint={d.type === 'redis' ? 'This is a cache, so only its settings are backed up.' : undefined}
				actions={
					<Button size="sm" variant="ghost" nativeButton={false} render={<a href="#/backups?tab=policies" />}>
						Policy
					</Button>
				}
			>
				<div className="overflow-x-auto">
					<SimpleTable
						rows={points}
						cols={[
							{ h: 'Taken', cell: (p) => <span className="whitespace-nowrap">{p.when}</span> },
							{ h: 'Type', cell: (p) => <Tag>{p.kind}</Tag> },
							{ h: 'Snapshot', cell: (p) => <span className="font-mono text-[12px]">{p.id}</span> },
							{ h: 'Size', cell: (p) => p.size },
							{
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (p) => (
									<span className="inline-flex gap-1">
										<Button size="sm" variant="outline" onClick={() => setRestore(p.when)}>
											Restore
										</Button>
										<Button size="icon-sm" variant="ghost" aria-label={`Download snapshot ${p.id}`} onClick={() => toast(`Downloading ${p.id}.sql.zst (demo).`)}>
											<DownloadIcon />
										</Button>
									</span>
								),
							},
						]}
					/>
				</div>
			</Panel>
			<div className="mt-5">
				<BackupSettingsPanel s={d} />
			</div>
			<RestoreWizard open={restore != null} onOpenChange={(o) => !o && setRestore(null)} svcId={d.id} when={restore ?? undefined} />
		</>
	)
}

function MetricsTab({ d }: { d: Service }) {
	const { range } = useApp()
	const g = (k: string, b: number, a: number, n: number, o: { max?: number; dp?: number } = {}) => series(k + d.id, range, b, a, n, o)
	return (
		<>
			<div className="mb-3 flex justify-end">
				<RangePicker />
			</div>
			<div className="grid gap-4 lg:grid-cols-2">
				<ChartBox title="CPU" value={`${d.cpu}%`}>
					<MetricChart range={range} height={140} unit="%" max={100} series={[{ key: 'cpu', name: 'CPU', values: g('dcpu', d.cpu, 8, 6, { max: 100 }) }]} />
				</ChartBox>
				<ChartBox title="Memory" value={`${d.memMb} MB`} sub={`Limit ${d.memLimitMb} MB`}>
					<MetricChart range={range} height={140} unit=" MB" max={d.memLimitMb} series={[{ key: 'mem', name: 'Memory', values: g('dmem', d.memMb, 40, 30, { dp: 0 }) }]} />
				</ChartBox>
				<ChartBox title="Cache hit ratio" value="99.2%" sub="Above 99% is healthy">
					<MetricChart range={range} height={140} unit="%" series={[{ key: 'hit', name: 'Hit %', values: g('dhit', 99.2, 0.3, 0.4, { max: 100 }) }]} fmt={(v) => `${v.toFixed(1)}%`} />
				</ChartBox>
				<ChartBox title="Transactions per second" value="64">
					<MetricChart
						range={range}
						height={140}
						series={[
							{ key: 'tps', name: 'Commits', values: g('dtps', 64, 30, 15) },
							{ key: 'rb', name: 'Rollbacks', values: g('drb', 0.4, 0.2, 0.3), color: 'var(--chart-4)' },
						]}
					/>
				</ChartBox>
			</div>
		</>
	)
}

function LogsTab({ d }: { d: Service }) {
	const lines: LogLine[] = Array.from({ length: 18 }, (_, i) => ({
		ts: `10:${String(10 + i).padStart(2, '0')}:0${i % 10}`,
		level: i === 7 ? 'warn' : 'info',
		replica: `${d.name}-1`,
		msg:
			i === 7
				? 'duration: 1421.882 ms  statement: SELECT * FROM slots WHERE day = $1 ORDER BY starts_at'
				: i % 5 === 0
					? 'checkpoint complete: wrote 412 buffers (2.5%); write=0.9 s'
					: 'connection authorized: user=app database=app application_name=booking-api',
	}))
	return (
		<>
			<div className="mb-3 flex flex-wrap items-center justify-between gap-2">
				<Hint>The database's own log: connections, checkpoints and slow statements (over 1 s).</Hint>
				<Explain q={`Summarise the last hour of ${d.name} logs`} label="Explain logs" />
			</div>
			<LogView lines={lines} />
		</>
	)
}

function UsersTab({ d }: { d: Service }) {
	const [rotate, setRotate] = useState<string | null>(null)
	return (
		<Panel title="Database users" pad={false} hint="Rotating a password updates every linked service automatically.">
			<div className="overflow-x-auto">
				<SimpleTable
					rows={[
						['app', 'Read and write app tables', 'booking-api'],
						['readonly', 'Read only', 'Query console, analytics'],
						['backup', 'Read all, for backups', 'Backup jobs'],
					]}
					cols={[
						{ h: 'User', cell: (u) => <span className="font-mono text-[12px]">{u[0]}</span> },
						{ h: 'Can', cell: (u) => u[1] },
						{ h: 'Used by', cell: (u) => u[2] },
						{
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: (u) => (
								<Button size="sm" variant="outline" onClick={() => setRotate(u[0])}>
									Rotate password
								</Button>
							),
						},
					]}
				/>
			</div>
			<AlertDialog open={rotate != null} onOpenChange={(o) => !o && setRotate(null)}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>Rotate the password for {rotate}?</AlertDialogTitle>
						<AlertDialogDescription>
							A new password is generated for {rotate} on {d.name}. Linked services get it and restart one at a time, so there is no downtime.
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel>Cancel</AlertDialogCancel>
						<AlertDialogAction
							onClick={() => {
								setRotate(null)
								toast.success('Password rotated. Linked services were updated and restarted one at a time.')
							}}
						>
							Rotate password
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</Panel>
	)
}

function SettingsTab({ d }: { d: Service }) {
	const { stage, pending } = useApp()
	const cfg0 = d.type === 'postgres' ? 'shared_buffers = 512MB\nwork_mem = 16MB' : d.type === 'redis' ? 'maxmemory-policy allkeys-lru' : 'innodb_buffer_pool_size = 512M'
	const staged = (field: string) => pending.find((p) => p.svc === d.id && p.field === field)?.to
	const [mem, setMem] = useState(staged('Memory limit')?.replace(' MB', '') ?? String(d.memLimitMb))
	const [cfg, setCfg] = useState(staged('Custom configuration') ?? cfg0)
	const pub = staged('Public access') === 'On'
	const [checking, setChecking] = useState(false)
	return (
		<Panel title="Settings" hint="Changes wait in the bar at the bottom until you apply them.">
			<Rows>
				<DbVersionRow d={d} onCheck={() => setChecking(true)} />
				<Row label="Public access" help="Off: only services in this environment can connect.">
					<Switch aria-label="Public access" checked={pub} onCheckedChange={(on) => stage({ svc: d.id, field: 'Public access', from: 'Off', to: on ? 'On' : 'Off' })} />
				</Row>
				<TunnelAccessRow d={d} />
				<Row label="Memory limit" htmlFor="db-mem">
					<span className="inline-flex items-center gap-2">
						<Input
							id="db-mem"
							inputMode="numeric"
							value={mem}
							onChange={(e) => setMem(e.target.value.replace(/\D/g, ''))}
							onBlur={() => mem && stage({ svc: d.id, field: 'Memory limit', from: `${d.memLimitMb} MB`, to: `${mem} MB` })}
							className="w-24"
						/>
						MB
					</span>
				</Row>
				<Row label="Custom configuration" htmlFor="db-cfg">
					<Textarea id="db-cfg" rows={3} value={cfg} onChange={(e) => setCfg(e.target.value)} onBlur={() => stage({ svc: d.id, field: 'Custom configuration', from: cfg0, to: cfg })} className="font-mono text-[13px]" />
				</Row>
				<Row label="Backups">
					<A to={`#/database/${d.id}?tab=backups`}>
						<BackupWord s={d} />
					</A>
				</Row>
				{d.type === 'redis' && <RedisSettings d={d} />}
			</Rows>
			<UpgradeCheck d={d} open={checking} onOpenChange={setChecking} />
		</Panel>
	)
}
