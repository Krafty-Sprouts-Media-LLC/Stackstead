// Phase 2 parts of the database page: connecting from your computer through a
// tunnel (stackstead db connect), the database's details (engine and version,
// one copy, its data volume, where the password lives), linked apps and the
// variable each gets, Redis settings, and the version change rules.
import { CopyIcon, EyeIcon, EyeOffIcon, LinkIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { A, EmptyState, Hint, Panel, SimpleTable, Status, Tag } from '../../components/kit'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { Choice, copy, Row, Segmented } from './common'
import {
	appLinks,
	canAdmin,
	dataVolume,
	dbx,
	engineLabel,
	type Eviction,
	linkedApps,
	linkVar,
	passwordFile,
	type Persistence,
	type Role,
	ROLES,
	setAppLinks,
	setDbx,
	setP2,
	tunnels,
	useP2,
} from './phase2'

const PORT: Record<string, number> = { postgres: 5432, mariadb: 3306, redis: 6379 }
const SCHEME: Record<string, string> = { postgres: 'postgresql', mariadb: 'mysql', redis: 'redis' }
const DEMO_PASSWORD = 'q7Lw2VnK9xTe4RbM'
const PANEL_URL = 'https://panel.example.com'

/** "Preview as" a role, so the demo can show what each role sees. */
export function RolePreview() {
	const p = useP2()
	return (
		<span className="inline-flex items-center gap-2 text-[12px] text-muted-foreground">
			Preview as
			<Choice
				label="Preview as role"
				className="w-32"
				value={p.role}
				onChange={(v) =>
					setP2((s) => {
						s.role = v as Role
					})
				}
				options={ROLES}
			/>
		</span>
	)
}

/** A dark command block with a copy button. */
function Cmd({ children, text, out }: { children?: ReactNode; text: string; out?: ReactNode }) {
	return (
		<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
			<div className="flex items-start gap-2 p-3 font-mono text-[12px] leading-5 text-zinc-200">
				<span className="select-none text-emerald-400">$</span>
				<code className="min-w-0 flex-1 break-all">{children ?? text}</code>
				<Button variant="ghost" size="icon-xs" className="text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100" aria-label="Copy command" onClick={() => copy(text)}>
					<CopyIcon />
				</Button>
			</div>
			{out && <div className="border-t border-zinc-800 p-3 font-mono text-[12px] leading-5 text-zinc-300">{out}</div>}
		</div>
	)
}

/** Connect from your computer: a tunnel through the server's helper. */
export function ConnectFromComputer({ d }: { d: Service }) {
	const { wsId, update } = useApp()
	const p = useP2()
	const x = dbx(p, wsId, d)
	const role = p.role
	const admin = canAdmin(role)
	const allowed = admin || (role === 'Developer' && x.allowDevs)
	const [reveal, setReveal] = useState(false)
	const open = tunnels(p, wsId, d.id)
	const port = PORT[d.type] ?? 5432
	const pw = admin ? (reveal ? DEMO_PASSWORD : '••••••••') : '<ask an admin for the password>'
	const user = d.type === 'redis' ? 'default' : 'app'
	const path = d.type === 'redis' ? '0' : 'app'
	const url = (w: string) => `${SCHEME[d.type] ?? d.type}://${user}:${w}@localhost:${port}/${path}`
	const me = role === 'Owner' ? 'Kingsley' : role === 'Admin' ? 'Admin (preview)' : 'Adaeze Nwosu'
	const tryIt = () => {
		const mine = Object.values(p.tunnels)
			.flat()
			.filter((t) => t.who === me).length
		if (mine >= 4) {
			toast('You already have 4 tunnels open. Close one first, or stop the command on your computer.')
			return
		}
		setP2((s) => {
			const k = `${wsId}:${d.id}`
			s.tunnels[k] = [...(s.tunnels[k] ?? []), { id: `t-${Date.now()}`, who: me, role, opened: 'Just now', used: 'Just now' }]
		})
		update((w) => {
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: me, what: `opened a tunnel to ${d.name} from their computer`, target: d.id })
		})
		toast.success(`Tunnel to ${d.name} is open on localhost:${port}. Recorded in Activity.`)
	}
	return (
		<Panel title="Connect from your computer" actions={<RolePreview />}>
			{role === 'Viewer' ? (
				<p className="text-[13px]">Viewers cannot connect to databases from their computer. A tunnel gives full access to the data.</p>
			) : !allowed ? (
				<p className="text-[13px]">Only owners and admins can connect to this database from their computer. An admin can allow developers in the database's settings.</p>
			) : (
				<div className="space-y-4 text-[13px]">
					<p>Use your own database tool (psql, TablePlus, DBeaver) on your computer, as if the database ran there.</p>
					<ol className="space-y-3">
						<li>
							<p className="mb-1.5 font-medium">1. Install the stackstead command-line tool</p>
							<Cmd text={`curl -fsSL ${PANEL_URL}/cli.sh | sh`} />
						</li>
						<li>
							<p className="mb-1.5 font-medium">2. Sign in with an API token</p>
							<Cmd text={`stackstead login --url ${PANEL_URL} --token ss_p_...`} />
							<Hint className="mt-1">
								Make the token in <A to="#/settings?tab=tokens">Settings, API tokens</A>. It is shown once.
							</Hint>
						</li>
						<li>
							<p className="mb-1.5 font-medium">3. Open the tunnel</p>
							<Cmd
								text={`stackstead db connect ${d.name}`}
								out={
									<>
										<div>
											Connected to {d.name} ({engineLabel(p, wsId, d).replace(' with pgvector', '')}). Use: <span className="break-all text-zinc-100">{url(pw)}</span>
										</div>
										<div className="text-zinc-500">Press Ctrl+C to close.</div>
									</>
								}
							/>
							<div className="mt-1.5 flex flex-wrap items-center gap-2">
								{admin ? (
									<Button size="sm" variant="ghost" onClick={() => setReveal((r) => !r)}>
										{reveal ? <EyeOffIcon data-icon="inline-start" /> : <EyeIcon data-icon="inline-start" />}
										{reveal ? 'Hide password' : 'Reveal password'}
									</Button>
								) : (
									<span className="text-[12px] text-muted-foreground">The password is shown only to people allowed to reveal it.</span>
								)}
								<Button size="sm" variant="outline" onClick={tryIt}>
									Run it (demo)
								</Button>
							</div>
						</li>
					</ol>
					<p className="text-muted-foreground">
						Nothing opens on the server: the tunnel goes through the server's helper. It closes when the command stops, after 30 minutes without use, or after 8 hours. Each person can have 4 open. Opening one is recorded in Activity.
					</p>
				</div>
			)}
			<div className="-mx-4 mt-4 -mb-4 border-t">
				<p className="px-4 pt-2.5 text-[12px] font-medium text-muted-foreground">Open tunnels</p>
				<SimpleTable
					dense
					rows={open}
					empty="No tunnels open to this database."
					cols={[
						{ h: 'Person', cell: (t) => t.who },
						{ h: 'Role', cell: (t) => <Tag>{t.role}</Tag> },
						{ h: 'Opened', cell: (t) => <span className="whitespace-nowrap">{t.opened}</span> },
						{ h: 'Last used', cell: (t) => <span className="whitespace-nowrap">{t.used}</span> },
						{
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: (t) =>
								admin || t.who === me ? (
									<Button
										size="sm"
										variant="outline"
										onClick={() => {
											setP2((s) => {
												const k = `${wsId}:${d.id}`
												s.tunnels[k] = (s.tunnels[k] ?? []).filter((y) => y.id !== t.id)
											})
											update((w) => {
												w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: me, what: `closed ${t.who === me ? 'their' : `${t.who}'s`} tunnel to ${d.name}`, target: d.id })
											})
											toast(`Closed. ${t.who}'s command stops with "Tunnel closed".`)
										}}
									>
										Close
									</Button>
								) : (
									''
								),
						},
					]}
				/>
			</div>
		</Panel>
	)
}

/** The admin-only switch: may developers open a tunnel? */
export function TunnelAccessRow({ d }: { d: Service }) {
	const { wsId, update } = useApp()
	const p = useP2()
	const x = dbx(p, wsId, d)
	const admin = canAdmin(p.role)
	return (
		<Row label="Allow developers to connect" help="A tunnel gives full access to the data. Owners and admins can always connect; viewers never.">
			<div className="flex flex-wrap items-center gap-3">
				<Switch
					aria-label="Allow developers to connect"
					checked={x.allowDevs}
					disabled={!admin}
					onCheckedChange={(on) => {
						setDbx(wsId, d, (y) => {
							y.allowDevs = on
						})
						update((w) => {
							w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `${on ? 'allowed' : 'stopped'} developers ${on ? 'to connect' : 'connecting'} to ${d.name} from their computer`, target: d.id })
						})
						toast(on ? `Developers can now open a tunnel to ${d.name}.` : `Only owners and admins can open a tunnel to ${d.name}. Open developer tunnels close.`)
					}}
				/>
				{!admin && <span className="text-[12px] text-muted-foreground">Only owners and admins can change this.</span>}
			</div>
		</Row>
	)
}

/** One-line facts about the database. */
export function DbDetails({ d }: { d: Service }) {
	const { wsId } = useApp()
	const p = useP2()
	const x = dbx(p, wsId, d)
	const v = dataVolume(d)
	const item = (k: string, val: ReactNode, note?: ReactNode) => (
		<div className="py-2 first:pt-0 last:pb-0">
			<dt className="text-[12px] text-muted-foreground">{k}</dt>
			<dd className="text-[13px]">{val}</dd>
			{note && <Hint className="mt-0.5">{note}</Hint>}
		</div>
	)
	return (
		<Panel title="Details">
			<dl className="divide-y">
				{item('Engine', engineLabel(p, wsId, d), `Version ${x.minor}. Minor updates come with the image; a major version stays until you change it.`)}
				{item('Copies', 'One copy, always', 'A database never runs as several copies, so two of them never write to the same files.')}
				{item(
					'Data volume',
					<span className="font-mono text-[12px]">{v.name}</span>,
					<>
						Mounted at <span className="font-mono">{v.mount}</span>, {v.sizeGb} GB. Kept when the database restarts or changes version.
					</>,
				)}
				{item('Password', 'In a file inside the database container', <>Read from <span className="font-mono">{passwordFile(d)}</span>, never from its environment, so it does not show in the container's settings.</>)}
				{d.type === 'redis' &&
					item(
						'Memory and persistence',
						`${x.redis.maxMb} MB, ${x.redis.eviction}, ${x.redis.persistence === 'none' ? 'not saved to disk' : x.redis.persistence === 'rdb' ? 'snapshots (rdb)' : 'every write (aof)'}`,
						'Change these in Settings.',
					)}
			</dl>
		</Panel>
	)
}

/** Apps linked to this database and the variable each gets. */
export function LinkedApps({ d }: { d: Service }) {
	const { wsId, ws, update } = useApp()
	const p = useP2()
	const rows = linkedApps(p, wsId, ws, d.id)
	const [linking, setLinking] = useState(false)
	const candidates = ws.services.filter((s) => s.kind === 'app' && s.project === d.project && s.env === d.env && !rows.some((r) => r.app.id === s.id))
	const [pick, setPick] = useState('')
	const target = candidates.find((c) => c.id === pick) ?? candidates[0]
	const preview = target ? linkVar(ws, [...appLinks(p, wsId, ws, target.id), d.id], d.id) : ''
	return (
		<Panel
			title="Linked apps"
			pad={false}
			hint={
				d.type === 'redis'
					? 'Each linked app gets REDIS_URL. A second linked Redis gets its own name.'
					: 'Each linked app gets DATABASE_URL. A second linked PostgreSQL gets its own name, for example DATABASE_URL_ANALYTICS for analytics-db.'
			}
			actions={
				<Button
					size="sm"
					variant="outline"
					onClick={() => {
						setPick(candidates[0]?.id ?? '')
						setLinking(true)
					}}
				>
					<LinkIcon data-icon="inline-start" />
					Link an app
				</Button>
			}
		>
			{rows.length ? (
				<div className="overflow-x-auto">
					<SimpleTable
						rows={rows}
						cols={[
							{
								h: 'App',
								cell: (r) => (
									<span className="inline-flex items-center gap-1.5 whitespace-nowrap">
										<A to={`#/service/${r.app.id}`}>{r.app.name}</A> <Tag>{r.app.env}</Tag>
									</span>
								),
							},
							{ h: 'Gets', cell: (r) => <span className="font-mono text-[12px]">{r.v}</span> },
							{
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (r) => (
									<Button
										size="sm"
										variant="ghost"
										onClick={() => {
											setAppLinks(wsId, ws, r.app.id, (ids) => ids.filter((id) => id !== d.id))
											update((w) => {
												w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `unlinked ${d.name} from ${r.app.name}`, target: r.app.id })
											})
											toast(`${r.app.name} no longer gets ${r.v}. It takes effect at its next deploy.`)
										}}
									>
										Unlink
									</Button>
								),
							},
						]}
					/>
				</div>
			) : (
				<EmptyState icon="ph-link" title="No apps linked" text={`Link an app in ${d.env} and it gets this database's address as an environment variable at its next deploy.`} />
			)}
			<Dialog open={linking} onOpenChange={setLinking}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Link an app to {d.name}</DialogTitle>
						<DialogDescription>The app gets the address, user and password in one variable at its next deploy.</DialogDescription>
					</DialogHeader>
					{candidates.length ? (
						<div className="space-y-3 text-[13px]">
							<div>
								<p className="mb-1 font-medium">App</p>
								<Choice label="App" value={target?.id} onChange={setPick} options={candidates.map((c) => [c.id, `${c.name} (${c.env})`])} />
							</div>
							<p>
								It gets <span className="font-mono">{preview}</span>.
							</p>
						</div>
					) : (
						<p className="text-[13px] text-muted-foreground">Every app in {d.env} of this project is already linked, or there is none yet.</p>
					)}
					<DialogFooter>
						<Button variant="ghost" onClick={() => setLinking(false)}>
							Cancel
						</Button>
						<Button
							disabled={!target}
							onClick={() => {
								if (!target) return
								setAppLinks(wsId, ws, target.id, (ids) => [...ids, d.id])
								update((w) => {
									w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `linked ${d.name} to ${target.name} (${preview})`, target: target.id })
								})
								setLinking(false)
								toast.success(`${target.name} gets ${preview} at its next deploy.`)
							}}
						>
							Link
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</Panel>
	)
}

/** Version row in Settings: minor updates are fine, a major change is refused. */
export function DbVersionRow({ d, onCheck }: { d: Service; onCheck: () => void }) {
	const { wsId } = useApp()
	const p = useP2()
	const x = dbx(p, wsId, d)
	const [want, setWant] = useState(x.major)
	const majors = d.type === 'postgres' ? ['16', '17', '18'] : d.type === 'redis' ? ['8'] : [x.major]
	const label = (m: string) => (d.type === 'postgres' ? `PostgreSQL ${m}` : d.type === 'redis' ? `Redis ${m}` : (d.engine ?? m))
	const refused = want !== x.major
	return (
		<Row label="Version" help={d.type === 'postgres' ? 'PostgreSQL 16, 17 or 18. Minor updates come with the image.' : undefined}>
			<div className="space-y-2">
				<div className="flex flex-wrap items-center gap-2">
					<span>
						{engineLabel(p, wsId, d)} <span className="text-muted-foreground">({x.minor})</span>
					</span>
					<Button size="sm" variant="outline" onClick={onCheck}>
						Check upgrades
					</Button>
				</div>
				{majors.length > 1 && (
					<div className="flex flex-wrap items-center gap-2">
						<span className="text-[12px] text-muted-foreground">Change to</span>
						<Choice label="Major version" className="w-40" value={want} onChange={setWant} options={majors.map((m) => [m, label(m)])} />
					</div>
				)}
				{refused && <Status tone="warn">Major version upgrades need a dump and restore; they come with backups in Phase 4.</Status>}
				{d.type === 'postgres' && (
					<label className="flex items-center gap-2">
						<Checkbox
							checked={x.pgvector}
							onCheckedChange={(on) => {
								setDbx(wsId, d, (y) => {
									y.pgvector = !!on
								})
								toast(on ? `${d.name} uses the PostgreSQL ${x.major} image with pgvector. Run CREATE EXTENSION vector; to use it.` : `${d.name} uses the plain PostgreSQL ${x.major} image.`)
							}}
						/>
						With pgvector (vector search)
					</label>
				)}
			</div>
		</Row>
	)
}

/** The upgrade check dialog. */
export function UpgradeCheck({ d, open, onOpenChange }: { d: Service; open: boolean; onOpenChange: (o: boolean) => void }) {
	const { wsId } = useApp()
	const p = useP2()
	const x = dbx(p, wsId, d)
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Upgrades for {d.name}</DialogTitle>
					<DialogDescription>
						{engineLabel(p, wsId, d)}, version {x.minor}.
					</DialogDescription>
				</DialogHeader>
				<div className="space-y-2 text-[13px]">
					<p className="flex items-center justify-between gap-2">
						Minor updates <Status tone="ok">Up to date</Status>
					</p>
					<p className="flex items-center justify-between gap-2">
						Newer major version{' '}
						{d.type === 'postgres' && x.major !== '18' ? <Status tone="idle">PostgreSQL 18 available</Status> : <Status tone="ok">None</Status>}
					</p>
					<Hint>Major version upgrades need a dump and restore; they come with backups in Phase 4.</Hint>
				</div>
				<DialogFooter>
					<Button onClick={() => onOpenChange(false)}>Done</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

const EVICTION: [Eviction, string][] = [
	['noeviction', 'noeviction: refuse writes when full'],
	['allkeys-lru', 'allkeys-lru: drop least recently used keys'],
	['allkeys-lfu', 'allkeys-lfu: drop least often used keys'],
	['volatile-lru', 'volatile-lru: drop expiring keys first'],
	['volatile-ttl', 'volatile-ttl: drop keys closest to expiry'],
	['allkeys-random', 'allkeys-random: drop any key'],
]

/** Redis settings rows: memory limit, eviction policy, persistence. */
export function RedisSettings({ d }: { d: Service }) {
	const { wsId, stage } = useApp()
	const p = useP2()
	const x = dbx(p, wsId, d).redis
	const [mb, setMb] = useState(String(x.maxMb))
	const set = (fn: (r: typeof x) => void) =>
		setDbx(wsId, d, (y) => {
			fn(y.redis)
		})
	const pers: [Persistence, string][] = [
		['none', 'None'],
		['rdb', 'Snapshots (rdb)'],
		['aof', 'Every write (aof)'],
	]
	return (
		<>
			<Row label="Redis memory limit" htmlFor="redis-max" help="How much Redis may keep before the eviction policy applies (maxmemory). Keep it below the container's memory limit.">
				<span className="inline-flex items-center gap-2">
					<Input
						id="redis-max"
						inputMode="numeric"
						value={mb}
						onChange={(e) => setMb(e.target.value.replace(/\D/g, ''))}
						onBlur={() => {
							if (!mb || +mb === x.maxMb) return
							stage({ svc: d.id, field: 'Redis memory limit', from: `${x.maxMb} MB`, to: `${mb} MB` })
							set((r) => {
								r.maxMb = +mb
							})
						}}
						className="w-24"
					/>
					MB
				</span>
				{+mb >= d.memLimitMb && <p className="mt-1 text-[12px] text-destructive">Keep it below the container limit ({d.memLimitMb} MB), or Redis can be stopped for using too much memory.</p>}
			</Row>
			<Row label="When memory is full" help="noeviction is safest for data you need; allkeys-lru suits a cache.">
				<Choice
					label="Eviction policy"
					className="max-w-sm"
					value={x.eviction}
					onChange={(v) => {
						stage({ svc: d.id, field: 'Eviction policy', from: x.eviction, to: v })
						set((r) => {
							r.eviction = v as Eviction
						})
					}}
					options={EVICTION}
				/>
			</Row>
			<Row label="Persistence" help="None: a restart empties it. Snapshots: saved every few minutes. Every write: nothing is lost, a little slower.">
				<Segmented
					label="Persistence"
					value={x.persistence}
					onChange={(v) => {
						stage({ svc: d.id, field: 'Persistence', from: pers.find(([k]) => k === x.persistence)?.[1] ?? x.persistence, to: pers.find(([k]) => k === v)?.[1] ?? v })
						set((r) => {
							r.persistence = v as Persistence
						})
					}}
					options={pers}
				/>
			</Row>
		</>
	)
}

/** Version and pgvector choice for the New database dialog. */
export function NewDbVersion({ type, major, setMajor, vector, setVector }: { type: string; major: string; setMajor: (v: string) => void; vector: boolean; setVector: (v: boolean) => void }) {
	if (type !== 'postgres') return null
	return (
		<div className="flex flex-wrap items-end gap-4">
			<div>
				<p className="mb-1 font-medium">Version</p>
				<Segmented
					label="PostgreSQL version"
					value={major}
					onChange={setMajor}
					options={[
						['16', '16'],
						['17', '17'],
						['18', '18'],
					]}
				/>
			</div>
			<label className="flex items-center gap-2 pb-1">
				<Checkbox checked={vector} onCheckedChange={(on) => setVector(!!on)} />
				With pgvector
			</label>
		</div>
	)
}
