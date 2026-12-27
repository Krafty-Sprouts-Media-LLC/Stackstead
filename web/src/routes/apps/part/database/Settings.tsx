// A database part's lines in its app's Settings (ruling 2026-11-24: a
// database is a part of its app, with no page of its own), merged into the
// app's one Settings page by AppSettingsPane:
// - Parts & resources: engine and version, a new major version tried on a
//   copy first (owners only, database.upgrade, high risk; its latest try
//   shows under it), pgvector, the Redis settings, and Add a
//   database (owners and admins, database.create).
// - Linked parts: the app's parts that get its address, and the variable each
//   gets; linking and unlinking need a developer (database.link).
// - Users: each linked part's own user and its sign-in; Change password for
//   admins and owners (database.user.password).
// - Connect from your computer: whether developers may open a tunnel
//   (database.set_tunnel_access: admins and owners, high risk, confirmed).
// Every action keeps the role and risk tier the server gives it; the
// dashboard only hides or greys what a role cannot do.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LinkIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { appMapQuery } from '@/api/app-map'
import type { Project, Service, ServiceSummary } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, Pick, useLast } from '@/components/confirm'
import { Empty } from '@/components/empty'
import { Table } from '@/components/table'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { when } from '@/lib/format'
import {
	ConnectFromComputer,
	type DatabaseCtx,
	databaseOf,
	useDatabase,
} from '@/routes/apps/part/database/Connect'
import { PartDatabases } from '@/routes/apps/part/database/MoreDatabases'
import { Choices } from '@/routes/apps/part/database/NewDatabaseDialog'
import { OwnLogs } from '@/routes/apps/part/database/OwnLogs'
import {
	baseVariable,
	databaseLinksQuery,
	engineLabel,
	engineOf,
	linkVariable,
	MARIADB_VERSIONS,
	mysqlLike,
	ownDatabaseEach,
	POSTGRES_VERSIONS,
	redisLike,
} from '@/routes/apps/part/database/queries'
import { VersionLine } from '@/routes/apps/part/database/Update'
import { DatabaseUsers } from '@/routes/apps/part/database/Users'
import { ToneWord } from '@/routes/apps/part/tone'
import { useRefreshService } from '@/routes/services/queries'
import type { Line } from '@/routes/settings/engine'
import { atLeast, type MyWorkspace } from '@/workspace'

const PERSISTENCE: Record<string, string> = {
	none: 'None (a restart empties it)',
	rdb: 'Snapshots (rdb)',
	aof: 'Every write (aof)',
}

/** What a database part adds to its app's Settings. */
export type DatabaseLines = {
	/** Its lines in Parts & resources: engine, version and its own settings. */
	parts: Line[]
	/** A PostgreSQL part's databases, each its own address (#733); null otherwise. */
	databases: ReactNode
	/** Who reaches it (#837): each of the app's parts, linked or not, then each linked part's own user, drawn as lines by draw. */
	reach: (draw: (l: Line) => ReactNode) => ReactNode
	/** Whether developers may open a tunnel to it. */
	connect: Line[]
}

/** The database context for a piece of its settings, read where the piece is drawn. */
function WithDatabase({ s, children }: { s: Service; children: (c: DatabaseCtx) => ReactNode }) {
	const c = useDatabase(s)
	return c ? children(c) : null
}

/** A database part's lines for its app's Settings (ruling 2026-11-24: a database is a part of its app). */
export function databaseLines(x: {
	w: MyWorkspace
	p: Project
	s: Service
	refresh: ReturnType<typeof useRefreshService>
}): DatabaseLines | null {
	const { w, s } = x
	const d = databaseOf(s)
	if (!d) return null
	const admin = atLeast(w.role, 'admin')
	const redis = redisLike(d.engine)
	// MariaDB and MySQL (decision 0020): their engine, exact version, users
	// and links; version moves come with step 5, and connecting from a
	// computer is not drawn for them.
	const mysql = mysqlLike(d.engine)
	// ClickHouse (#715): like MySQL, a database and user per app; no version moves yet.
	const clickhouse = d.engine === 'clickhouse'
	const own = mysql || clickhouse
	const r = d.redis ?? {}
	const mb = r.maxmemoryBytes ? Math.round(r.maxmemoryBytes / 1024 / 1024) : 0

	const parts: Line[] = [
		{
			k: 'engine',
			label: `${s.name}: engine`,
			type: 'info',
			text: engineLabel(d),
			tip: clickhouse
				? 'ClickHouse 26.8 or 26.3, its long-term lines. It stays on its line.'
				: mysql
					? d.engine === 'mysql'
						? 'MySQL 8.4, its long-term line. It stays on that line.'
						: 'MariaDB 12.3 or 11.8 for a new database; 11.4 and 10.11 for one brought from elsewhere. It moves only up to a newer line, tried on a copy first. One value can be at most 16 MB; the database refuses a larger one, so that every backup loads again.'
					: d.engine === 'valkey'
						? 'Valkey 9 or 8. A newer minor version of the same major is looked for once a day and suggested on its part panel; it never updates by itself.'
						: redis
							? 'Redis 8 is the version offered. A newer 8 is looked for once a day and suggested on its part panel; it never updates by itself.'
							: 'PostgreSQL 16, 17 or 18. A newer minor version is looked for once a day and suggested on its part panel; it never updates by itself. A major version stays until you change it.',
		},
		{
			k: 'exact-version',
			label: `${s.name}: exact version`,
			type: 'custom',
			tip: 'Read from the running database. Stackstead looks for a newer version of the same major once a day.',
			render: () => <VersionLine ws={w.id} id={s.id} redis={redis} />,
		},
		...(clickhouse && s.liveSettings
			? ([
					{
						k: 'own-logs',
						label: `${s.name}: logs about itself`,
						type: 'custom',
						readonly: admin ? undefined : 'Only owners and admins change this.',
						tip: 'ClickHouse can log its every inner step. Tidying those logs takes memory your apps’ questions need, so Stackstead turns the heavy ones off and keeps the ones that help find a fault.',
						render: () => <OwnLogs ws={w.id} s={s} admin={admin} />,
					},
				] satisfies Line[])
			: []),
		...(d.engine === 'mariadb'
			? ([
					{
						k: 'version',
						label: `${s.name}: line`,
						type: 'custom',
						readonly: w.role === 'owner' ? undefined : 'Only owners change the line.',
						tip: 'A newer line is tried on a copy first: the same rows, the same answers, and how long it took. Only then the real move: its files are copied, the new line upgrades the copy, and the old data is kept for 7 days.',
						render: () => <WithDatabase s={s}>{(c) => <VersionControl c={c} />}</WithDatabase>,
					},
				] satisfies Line[])
			: own
				? []
				: !redis
					? ([
							{
								k: 'version',
								label: `${s.name}: major version`,
								type: 'custom',
								readonly: w.role === 'owner' ? undefined : 'Only owners change the version.',
								tip: 'A new major version is tried on a copy first: the same rows, the same answers, and how long it took. Only then the real one, with the old data kept for 7 days.',
								render: () => <WithDatabase s={s}>{(c) => <VersionControl c={c} />}</WithDatabase>,
							},
							{
								k: 'pgvector',
								label: `${s.name}: pgvector`,
								type: 'custom',
								readonly:
									d.extensions?.includes('pgvector') || admin
										? undefined
										: 'Only owners and admins turn pgvector on.',
								tip: 'Vector search inside PostgreSQL. Stackstead makes the extension in the app’s database. Once on, it stays on: its vector columns need it.',
								render: () => (
									<WithDatabase s={s}>{(c) => <PGVectorControl c={c} admin={admin} />}</WithDatabase>
								),
							},
						] satisfies Line[])
					: ([
							{
								k: 'redisMemory',
								label: `${s.name}: Redis memory limit`,
								type: 'custom',
								readonly: admin ? undefined : 'Only owners and admins change this.',
								tip: 'How much Redis may keep before the policy below applies (maxmemory). A change restarts it once. A limit close to or below what it holds asks first; with noeviction, one below it is refused, as Redis would then refuse every write.',
								render: () => (
									<WithDatabase s={s}>
										{(c) => (
											<RedisPick
												c={c}
												admin={admin}
												label={`${s.name}: Redis memory limit`}
												value={String(mb)}
												options={[...new Set([0, 64, 128, 256, 512, 1024, 2048, mb])]
													.sort((a, b) => a - b)
													.map((m) => [String(m), m ? `${m} MB` : 'No limit'])}
												body={(v) => ({ maxmemoryBytes: Number(v) * 1024 * 1024 })}
											/>
										)}
									</WithDatabase>
								),
							},
							{
								k: 'redisPolicy',
								label: `${s.name}: when memory is full`,
								type: 'custom',
								readonly: admin ? undefined : 'Only owners and admins change this.',
								tip: 'noeviction refuses writes when full and keeps every key: safest for data you need. The others delete keys to make room: allkeys-lru suits a cache. A change restarts it once.',
								render: () => (
									<WithDatabase s={s}>
										{(c) => (
											<RedisPick
												c={c}
												admin={admin}
												label={`${s.name}: when memory is full`}
												value={r.policy ?? 'noeviction'}
												options={REDIS_POLICIES.map((p) => [p, p])}
												body={(v) => ({ policy: v })}
											/>
										)}
									</WithDatabase>
								),
							},
							{
								k: 'redisPersistence',
								label: `${s.name}: persistence`,
								type: 'custom',
								readonly: admin ? undefined : 'Only owners and admins change this.',
								tip: 'Moving to every write (aof) first has the running Redis write its file from what it holds, so nothing is lost; moving to snapshots saves one first. None keeps nothing across restarts.',
								render: () => (
									<WithDatabase s={s}>{(c) => <PersistenceControl c={c} admin={admin} />}</WithDatabase>
								),
							},
						] satisfies Line[])),
	]

	return {
		parts,
		databases: redis || own ? null : <WithDatabase s={s}>{(c) => <PartDatabases c={c} />}</WithDatabase>,
		reach: (draw) => (
			<WithDatabase s={s}>
				{(c) => (
					<>
						<LinkedApps c={c} draw={draw} />
						<DatabaseUsers c={c} draw={draw} />
					</>
				)}
			</WithDatabase>
		),
		connect: own
			? []
			: [
					{
						k: 'tunnel',
						label: `${s.name}: developers may connect from their computer`,
						type: 'custom',
						tip: 'A tunnel gives full access to the data. Owners and admins can always connect; viewers never.',
						readonly: admin ? undefined : 'Only owners and admins change this.',
						render: () => <WithDatabase s={s}>{(c) => <TunnelAccess c={c} />}</WithDatabase>,
					},
					{
						k: 'reach-from-computer',
						label: 'Reach it from your computer',
						type: 'custom',
						hint: 'A private tunnel, opened with the stackstead command',
						tip: 'Opens a private tunnel from your computer for a database tool. Each opening is kept in Activity.',
						render: () => <WithDatabase s={s}>{(c) => <ReachFromComputer c={c} />}</WithDatabase>,
					},
				],
	}
}

/** A database's latest try of a major version on a copy (task 10). */
export type UpgradeRun = {
	id: string
	kind: 'rehearsal' | 'upgrade'
	from: string
	to: string
	state: 'running' | 'passed' | 'failed' | 'skipped'
	rowsMatch: boolean
	queriesMatch: boolean
	tables: number
	took: number
	differences: string[]
	reason: string
	startedAt: string
	endedAt: string | null
	keptUntil: string | null
	wentBackAt: string | null
	canGoBack: boolean
}

/** How long a move took, in words. */
export function tookWords(ms: number): string {
	const min = ms / 60_000
	if (min < 1) return 'under a minute'
	if (min < 1.5) return 'about a minute'
	if (min < 60) return `about ${Math.round(min)} minutes`
	return `about ${(min / 60).toFixed(1)} hours`
}

/** One sentence on a try or an upgrade. word names the engine: PostgreSQL, or MariaDB (#96). */
export function runWords(r: UpgradeRun, word = 'PostgreSQL'): string {
	if (r.kind === 'upgrade') {
		switch (r.state) {
			case 'running':
				return `Upgrading its database to ${word} ${r.to}: back in about ${Math.max(1, Math.round(r.took / 60_000))} minutes.`
			case 'passed':
				if (r.wentBackAt) return `Went back to ${word} ${r.from} ${when(r.wentBackAt)}.`
				return `${
					r.keptUntil && r.canGoBack
						? `Upgraded from ${word} ${r.from}. The old data is kept until ${when(r.keptUntil)}.`
						: `Upgraded from ${word} ${r.from}.`
				}${r.reason ? ` ${r.reason}` : ''}`
			case 'failed':
				return `The upgrade to ${word} ${r.to} did not finish and was undone: ${(r.differences.length ? r.differences.join('; ') : r.reason).replace(/\.$/, '')}.`
			default:
				return `Did not upgrade to ${word} ${r.to}: ${r.reason}`
		}
	}
	switch (r.state) {
		case 'running':
			return `Trying ${word} ${r.to} on a copy…`
		case 'passed':
			return `${word} ${r.to} tried on a copy: the same rows in all ${r.tables} tables and the same answers. The move took ${tookWords(r.took)}.${r.reason ? ` ${r.reason}` : ''}`
		case 'failed':
			return r.differences.length
				? `${word} ${r.to} tried on a copy did not match: ${r.differences.join('; ')}. Nothing live changed.${r.reason ? ` ${r.reason}` : ''}`
				: `Trying ${word} ${r.to} on a copy failed: ${r.reason.replace(/\.$/, '')}. Nothing live changed.`
		default:
			return `Could not try ${word} ${r.to} on a copy: ${r.reason}`
	}
}

/** Whether MariaDB line a is newer than b ("12.3" after "11.8"). */
export function newerLine(a: string, b: string): boolean {
	const [am, an] = a.split('.').map(Number)
	const [bm, bn] = b.split('.').map(Number)
	return am > bm || (am === bm && an > bn)
}

/** pgvector: On, or Off with Turn on for owners and admins (database.pgvector.on, #1453). */
function PGVectorControl({ c, admin }: { c: DatabaseCtx; admin: boolean }) {
	const refresh = useRefreshService()
	const [asking, setAsking] = useState(false)
	if (c.d.extensions?.includes('pgvector')) return <span>On</span>
	if (!admin) return <span>Off</span>
	return (
		<span className="flex items-center justify-end gap-2">
			<span>Off</span>
			<Button size="sm" variant="outline" onClick={() => setAsking(true)}>
				Turn on
			</Button>
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				destructive={false}
				title={`Turn on pgvector in ${c.s.name}?`}
				desc={`${c.s.name} restarts once on pgvector’s image of PostgreSQL ${c.d.version}, after a snapshot; its data stays as it is. The minor version of PostgreSQL ${c.d.version} can change too, as pgvector’s image sets its own. If it does not start, it runs as it did. It can’t be turned off after.`}
				action="Turn on"
				onConfirm={async () => {
					await api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/pgvector`, { method: 'POST' })
					toast.success(`Turning on pgvector in ${c.s.name}. How it went is in Activity.`)
					await refresh(c.w.id, c.s.id)
				}}
			/>
		</span>
	)
}

/** The major version: owners pick one and try it on a copy; others read it. */
function VersionControl({ c }: { c: DatabaseCtx }) {
	const owner = c.w.role === 'owner'
	// MariaDB moves up to a newer line, never down (#96); PostgreSQL between majors.
	const mariadb = c.d.engine === 'mariadb'
	const word = mariadb ? 'MariaDB' : 'PostgreSQL'
	const versions: readonly string[] = mariadb
		? MARIADB_VERSIONS.filter((v) => v === c.d.version || newerLine(v, c.d.version))
		: POSTGRES_VERSIONS
	const qc = useQueryClient()
	const [want, setWant] = useState(c.d.version)
	const key = ['database-upgrade', c.w.id, c.s.id]
	const latest = useQuery({
		queryKey: key,
		queryFn: () => api<{ run: UpgradeRun | null }>(`/api/v1/workspaces/${c.w.id}/services/${c.s.id}/upgrade`),
		refetchInterval: (q) => (q.state.data?.run?.state === 'running' ? 5_000 : false),
	})
	const run = latest.data?.run
	const upgrade = useMutation({
		mutationFn: () =>
			api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/upgrade`, {
				method: 'POST',
				body: { version: want },
			}),
		onSuccess: () => {
			toast.success(`Trying ${word} ${want} on a copy of ${c.s.name}. Nothing live changes.`)
			void qc.invalidateQueries({ queryKey: key })
		},
	})
	const [asking, setAsking] = useState<'run' | 'back' | null>(null)
	const post = async (path: string, body?: object) => {
		await api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/upgrade/${path}`, { method: 'POST', body })
		await qc.invalidateQueries({ queryKey: key })
	}
	const line = run && (
		<ToneWord tone={run.state === 'passed' ? 'ok' : run.state === 'running' ? 'run' : 'warn'}>
			{runWords(run, word)}
		</ToneWord>
	)
	if (!owner)
		return (
			<span className="grid justify-items-end gap-2">
				<span>{c.d.version}</span>
				{line}
			</span>
		)
	// Upgrade now opens after a passed try from the version it runs.
	const ready = run?.kind === 'rehearsal' && run.state === 'passed' && run.from === c.d.version ? run : null
	const busy = upgrade.isPending || run?.state === 'running'
	return (
		<span className="grid justify-items-end gap-2">
			<span className="flex flex-wrap items-center justify-end gap-2">
				<Choices
					label={mariadb ? 'Line' : 'Major version'}
					value={want}
					onChange={(v) => {
						setWant(v)
						upgrade.reset()
					}}
					options={versions.map((v) => [v, v])}
				/>
				<Button
					size="sm"
					variant="outline"
					disabled={want === c.d.version || busy}
					onClick={() => upgrade.mutate()}
				>
					{upgrade.isPending && <Spinner data-icon="inline-start" />}
					Try on a copy
				</Button>
				{ready && (
					<Button size="sm" disabled={busy} onClick={() => setAsking('run')}>
						Upgrade now
					</Button>
				)}
				{run?.canGoBack && (
					<Button size="sm" variant="outline" disabled={busy} onClick={() => setAsking('back')}>
						Go back to {run.from}
					</Button>
				)}
			</span>
			{upgrade.error && <ToneWord tone="warn">{upgrade.error.message}</ToneWord>}
			{line}
			{ready && (
				<Confirm
					open={asking === 'run'}
					onOpenChange={(o) => !o && setAsking(null)}
					destructive={false}
					title={`Upgrade ${c.s.name} to ${word} ${ready.to}?`}
					desc={`The parts that use it stop while it moves, for about ${Math.max(1, Math.round((2 * ready.took) / 60_000))} minutes, and start again after. The old data is kept for 7 days, and Go back is open until then.`}
					action="Upgrade now"
					onConfirm={async () => {
						await post('run', { version: ready.to })
						toast.success(`Upgrading ${c.s.name} to ${word} ${ready.to}. Each step is in Activity.`)
					}}
				/>
			)}
			{run?.canGoBack && (
				<Confirm
					open={asking === 'back'}
					onOpenChange={(o) => !o && setAsking(null)}
					title={`Go back to ${word} ${run.from}?`}
					desc={`${c.s.name} goes back to the data it had at the upgrade${run.endedAt ? `, ${when(run.endedAt)}` : ''}. Anything written since is lost. The parts that use it stop while it switches.`}
					action="Go back"
					onConfirm={async () => {
						await post('back')
						toast(`Going back to ${word} ${run.from}. Each step is in Activity.`)
					}}
				/>
			)}
		</span>
	)
}

/** Whether developers may open a tunnel: a switch for admins, confirmed when turned on; words for others. */
function TunnelAccess({ c }: { c: DatabaseCtx }) {
	const qc = useQueryClient()
	const admin = atLeast(c.w.role, 'admin')
	const on = !!c.d.allowDeveloperTunnel
	const [asking, setAsking] = useState(false)
	const set = useMutation({
		mutationFn: (allow: boolean) =>
			api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/tunnel-access`, {
				method: 'PUT',
				body: { allow },
			}),
		onSuccess: async (_, allow) => {
			await qc.invalidateQueries({ queryKey: ['services', c.w.id, c.s.id] })
			toast(
				allow
					? `Developers can now open a tunnel to ${c.s.name}.`
					: `Only owners and admins can open a tunnel to ${c.s.name}.`,
			)
		},
		onError: (err) => toast.error(err.message),
	})
	if (!admin) return <span>{on ? 'Developers can connect' : 'Only owners and admins'}</span>
	return (
		<>
			<Switch
				aria-label="Allow developers to connect"
				checked={on}
				disabled={set.isPending}
				onCheckedChange={(v) => (v ? setAsking(true) : set.mutate(false))}
			/>
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				destructive={false}
				title={`Allow developers to connect to ${c.s.name}?`}
				desc="Developers in this workspace can then open a tunnel from their computer, with full access to the data. Each tunnel is recorded in Activity."
				action="Allow developers"
				onConfirm={() => set.mutateAsync(true)}
			/>
		</>
	)
}

/** Which parts are linked, and the variable each gets, as the server says (#115). */
function useLinks(c: DatabaseCtx) {
	const links = useQuery(databaseLinksQuery(c.w.id, c.s.id))
	// A part not linked yet gets the plain name unless it already reaches
	// another database of the same kind; the app's map says what each reaches.
	const map = useQuery(appMapQuery(c.w.id, c.s.projectId, c.env?.id))
	const base = baseVariable(c.d.engine)
	const own = linkVariable(c.d.engine, c.s.name, true)
	const services = c.env?.services ?? []
	const kindOf = new Map(
		services.filter((x) => x.kind === 'database').map((x) => [x.id, baseVariable(engineOf(x).engine)]),
	)
	const reaches = new Map((map.data?.parts ?? []).map((p) => [p.id, p.reaches]))
	const linkedIds = new Set((links.data ?? []).map((l) => l.serviceId))
	const linked = (links.data ?? []).map((l) => ({
		app: services.find((x) => x.id === l.serviceId) ?? {
			id: l.serviceId,
			name: l.name,
			kind: 'app',
			status: '',
			image: '',
			tag: '',
			groupId: null,
		},
		gets: l.variable,
		// Linked but not deployed since: it changes nothing live yet.
		staged: !l.deployed,
		next: l.variable,
		databases: l.databases ?? [],
	}))
	const candidates = services
		.filter((x) => x.kind === 'app' && !linkedIds.has(x.id))
		.map((app) => {
			const taken = (reaches.get(app.id) ?? []).some((id) => id !== c.s.id && kindOf.get(id) === base)
			return { app, next: taken ? own : base }
		})
	return {
		loading: links.isPending,
		error: links.error,
		refetch: () => links.refetch(),
		linked,
		candidates,
	}
}

function LinkedApps({ c, draw }: { c: DatabaseCtx; draw?: (l: Line) => ReactNode }) {
	const qc = useQueryClient()
	const links = useLinks(c)
	const [linking, setLinking] = useState(false)
	const [unlinking, setUnlinking] = useState<ServiceSummary | null>(null)
	// Parts whose link or Undo is on its way: their line waits, so one choice posts once.
	const [busy, setBusy] = useState<ReadonlySet<string>>(new Set())
	const once = (id: string, run: () => Promise<unknown>) => {
		if (busy.has(id)) return
		setBusy((b) => new Set(b).add(id))
		run().finally(() =>
			setBusy((b) => {
				const n = new Set(b)
				n.delete(id)
				return n
			}),
		)
	}
	const last = useLast(unlinking)
	const canLink = atLeast(c.w.role, 'developer')
	const canShare = atLeast(c.w.role, 'admin')
	const redis = redisLike(c.d.engine)
	const engineName = c.d.engine === 'valkey' ? 'Valkey' : 'Redis'
	const post = (serviceIds: string[], unlink?: boolean) =>
		api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/link`, {
			method: 'POST',
			body: unlink ? { serviceIds, unlink: true } : { serviceIds },
		}).then(() =>
			Promise.all([
				...serviceIds.map((id) => qc.invalidateQueries({ queryKey: ['service-variables', c.w.id, id] })),
				qc.invalidateQueries({ queryKey: ['database-links', c.w.id, c.s.id] }),
				qc.invalidateQueries({ queryKey: ['projects', c.w.id, c.s.projectId, 'map'] }),
			]),
		)
	// #2010: a MariaDB or MySQL link takes another linked part's database
	// (web and worker of one WordPress), its own user granted on it now.
	const [sharing, setSharing] = useState<{
		app: ServiceSummary
		from: { id: string; name: string; db: string }
	} | null>(null)
	const lastShare = useLast(sharing)
	const share = (app: ServiceSummary, from: string) =>
		api<{ ok: boolean; error?: string }>(
			`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/users/${app.id}/share`,
			{
				method: 'POST',
				body: { from },
			},
		).then((r) =>
			Promise.all([
				qc.invalidateQueries({ queryKey: ['service-variables', c.w.id, app.id] }),
				qc.invalidateQueries({ queryKey: ['database-links', c.w.id, c.s.id] }),
				qc.invalidateQueries({ queryKey: ['database-users', c.w.id, c.s.id] }),
			]).then(() => r),
		)
	// A link not deployed yet changes nothing live, so Undo takes it back at once.
	const undo = (app: ServiceSummary) =>
		post([app.id], true).then(
			() => toast(`Took back the link to ${app.name}. Nothing had changed yet.`),
			// Say so when it fails: the link is still there, and nothing else shows it (#957).
			(err: Error) =>
				toast.error(`Could not take back the link to ${app.name}. It is still linked. ${err.message}`),
		)

	let body: ReactNode
	if (!c.env || links.loading)
		body = (
			<p role="status" className="text-ink-2">
				Looking at the parts that use it…
			</p>
		)
	else if (links.error)
		body = (
			<div className="space-y-3">
				<FormError>{links.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => links.refetch()}>
					Try again
				</Button>
			</div>
		)
	else if (links.linked.length === 0)
		body = (
			<Empty
				title="No parts linked"
				text={`Link a part and it gets ${c.s.name}'s address as an environment variable at its next deploy.`}
			/>
		)
	else
		body = (
			<div className="overflow-x-auto">
				<Table
					label="Parts that use it"
					rows={links.linked}
					rowKey={(r) => r.app.id}
					empty=""
					cols={[
						{ id: 'app', h: 'Part', cell: (r) => <span className="font-medium">{r.app.name}</span> },
						{
							id: 'gets',
							h: 'Gets',
							cell: (r) =>
								r.staged ? (
									<span className="text-note text-ink-3">{`gets ${r.gets} at the next deploy`}</span>
								) : (
									<span className="font-mono text-note">{r.gets}</span>
								),
						},
						{
							id: 'actions',
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: (r) =>
								canLink &&
								(r.staged ? (
									<Button size="sm" variant="outline" onClick={() => undo(r.app)}>
										Undo
									</Button>
								) : (
									<Button size="sm" variant="outline" onClick={() => setUnlinking(r.app)}>
										Unlink
									</Button>
								)),
						},
					]}
				/>
			</div>
		)

	const unlinkQuestion = (
		<Confirm
			open={!!unlinking}
			onOpenChange={(o) => !o && setUnlinking(null)}
			title={`Unlink ${last?.name} from ${c.s.name}?`}
			desc={`${last?.name} loses the database's address with its next deploy. The database and its data are not changed.`}
			action="Unlink"
			onConfirm={async () => {
				if (!last) return
				await post([last.id], true)
				toast(`Unlinked ${last.name}. It changes with its next deploy.`)
			}}
		/>
	)

	const shareQuestion = (
		<Confirm
			open={!!sharing}
			onOpenChange={(o) => !o && setSharing(null)}
			title={`Use ${lastShare?.from.name}'s database for ${lastShare?.app.name}?`}
			desc={`${lastShare?.app.name} reads and writes ${lastShare?.from.db}, the database ${lastShare?.from.name} uses, still signing in as its own user. Deploy ${lastShare?.app.name} afterwards so it uses it. Its own database is left as it is.`}
			action="Use it"
			onConfirm={async () => {
				if (!lastShare) return
				const r = await share(lastShare.app, lastShare.from.id)
				if (r.ok)
					toast.success(
						`${lastShare.app.name} now uses ${lastShare.from.name}'s database. Deploy ${lastShare.app.name} so it reads it.`,
					)
				else
					toast.error(
						`${lastShare.app.name} now uses ${lastShare.from.name}'s database, but its user could not be given it yet: ${r.error ?? 'no reason given'}. Use Try again under Users.`,
					)
			}}
		/>
	)

	// #837: Who reaches it draws each of the app's parts as one line, linked
	// or not, with the variable it gets (the v7 drawing reach837.js).
	if (draw) {
		if (!c.env || links.loading || links.error) return body
		if (links.linked.length === 0 && links.candidates.length === 0)
			return (
				<p className="py-2 text-ui text-ink-3">No other part in this app can reach it yet. Add one first.</p>
			)
		const readonly = canLink ? undefined : 'Only developers, admins and owners link parts.'
		const tip = `The part gets ${c.s.name}'s whole address in one variable, with a user of its own. Not linked takes the variable and its user away at its next deploy.`
		const link = (app: ServiceSummary) =>
			post([app.id]).then(
				() => toast.success(`Linked ${c.s.name} to ${app.name}. It gets its address with the next deploy.`),
				(err: Error) => toast.error(`Could not link ${app.name}. ${err.message}`),
			)
		const lines: Line[] = [
			...links.linked.map((r): Line => {
				const db = r.databases[0]
				// Other linked parts whose database differs: this part can take theirs (#2010).
				const others = ownDatabaseEach(c.d.engine)
					? links.linked.filter((o) => o.app.id !== r.app.id && o.databases[0] && o.databases[0] !== db)
					: []
				const sharedWith =
					ownDatabaseEach(c.d.engine) && db
						? links.linked
								.filter((o) => o.app.id !== r.app.id && o.databases[0] === db)
								.map((o) => o.app.name)
						: []
				const where =
					!ownDatabaseEach(c.d.engine) || !db
						? ''
						: sharedWith.length > 0
							? `, on ${db} with ${sharedWith.join(', ')}`
							: `, on its own database ${db}`
				return {
					k: `link-${r.app.id}`,
					label: r.app.name,
					type: 'custom',
					apply: 'deploy',
					tip,
					readonly:
						canShare || !others.length ? readonly : "Only admins and owners choose another part's database.",
					hint: r.staged ? `Gets ${r.gets} at its next deploy` : `Signs in as its own user${where}`,
					render: () => (
						<Pick
							label={`${r.app.name}: ${c.s.name}`}
							value="link"
							disabled={!canLink || busy.has(r.app.id)}
							options={[
								['link', `Gets ${r.gets}`],
								...(canShare
									? others.map((o): [string, string] => [`share:${o.app.id}`, `Use ${o.app.name}'s database`])
									: []),
								['none', 'Not linked'],
							]}
							onChange={(v) => {
								if (v.startsWith('share:')) {
									const o = others.find((x) => `share:${x.app.id}` === v)
									if (o)
										setSharing({ app: r.app, from: { id: o.app.id, name: o.app.name, db: o.databases[0] } })
									return
								}
								if (v !== 'none') return
								if (r.staged) once(r.app.id, () => undo(r.app))
								else setUnlinking(r.app)
							}}
						/>
					),
				}
			}),
			...links.candidates.map(
				(r): Line => ({
					k: `link-${r.app.id}`,
					label: r.app.name,
					type: 'custom',
					apply: 'deploy',
					tip,
					readonly,
					hint: `Not linked: it cannot reach ${c.s.name}`,
					render: () => (
						<Pick
							label={`${r.app.name}: ${c.s.name}`}
							value="none"
							disabled={!canLink || busy.has(r.app.id)}
							options={[
								['link', `Gets ${r.next}`],
								['none', 'Not linked'],
							]}
							onChange={(v) => v === 'link' && once(r.app.id, () => link(r.app))}
						/>
					),
				}),
			),
		]
		return (
			<>
				{lines.map(draw)}
				{unlinkQuestion}
				{shareQuestion}
			</>
		)
	}

	return (
		<section aria-label="Linked parts">
			{/* The button stays on the heading's row whatever the text length: it never wraps under the heading. */}
			<div className="mb-3 flex items-start justify-between gap-3">
				<div className="min-w-0">
					<h2 className="text-sm font-semibold tracking-tight">Linked parts</h2>
					<p className="mt-1 max-w-170 text-note text-ink-3">
						{redis
							? `Each linked part gets REDIS_URL. A second linked ${engineName} gets its own name.`
							: 'Each linked part gets DATABASE_URL. A second linked SQL database (PostgreSQL, MariaDB or MySQL) gets its own name, for example DATABASE_URL_ANALYTICS_DB for analytics-db.'}
					</p>
				</div>
				{canLink && (
					<Button size="sm" variant="outline" className="shrink-0" onClick={() => setLinking(true)}>
						<LinkIcon data-icon="inline-start" />
						Link a part
					</Button>
				)}
			</div>
			{body}
			{canLink && (
				<LinkDialog
					c={c}
					open={linking}
					onOpenChange={setLinking}
					candidates={links.candidates}
					onLink={async (rows) => {
						await post(rows.map((r) => r.app.id))
						toast.success(
							`Linked ${c.s.name} to ${rows.map((r) => r.app.name).join(', ')}. ${rows.length === 1 ? 'It gets' : 'They get'} its address with the next deploy.`,
						)
					}}
				/>
			)}
			{unlinkQuestion}
		</section>
	)
}

/** Reach it from your computer (#837): the same steps as the part panel's Connect, in a dialog. */
function ReachFromComputer({ c }: { c: DatabaseCtx }) {
	const [open, setOpen] = useState(false)
	return (
		<>
			<Button size="sm" variant="outline" onClick={() => setOpen(true)}>
				Show the steps
			</Button>
			<Dialog open={open} onOpenChange={setOpen}>
				<DialogContent icon="database" wide>
					{/* The steps carry their own heading; the dialog's name is for screen readers. */}
					<DialogTitle className="sr-only">Reach {c.s.name} from your computer</DialogTitle>
					<DialogDescription className="sr-only">
						A private tunnel for a database tool, opened with the stackstead command.
					</DialogDescription>
					<ConnectFromComputer c={c} />
				</DialogContent>
			</Dialog>
		</>
	)
}

type Candidate = { app: ServiceSummary; next: string }

function LinkDialog({
	c,
	open,
	onOpenChange,
	candidates,
	onLink,
}: {
	c: DatabaseCtx
	open: boolean
	onOpenChange: (o: boolean) => void
	candidates: Candidate[]
	onLink: (rows: Candidate[]) => Promise<void>
}) {
	const [picked, setPicked] = useState<string[]>([])
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const close = (o: boolean) => {
		if (!o) {
			setPicked([])
			setError('')
		}
		onOpenChange(o)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent icon="database">
				<DialogHeader>
					<DialogTitle>Link a part to {c.s.name}</DialogTitle>
					<DialogDescription>
						The part gets the address, user and password in one variable at its next deploy.
					</DialogDescription>
				</DialogHeader>
				{candidates.length === 0 ? (
					<p className="text-ui text-ink-3">
						Every part in {c.env?.name ?? 'this environment'} is already linked, or there is none yet.
					</p>
				) : (
					<div className="grid gap-1.5 text-ui">
						{candidates.map((r) => (
							<label
								key={r.app.id}
								htmlFor={`link-${r.app.id}`}
								className="flex cursor-pointer items-center gap-2.5 rounded-md border p-2.5"
							>
								<Checkbox
									id={`link-${r.app.id}`}
									checked={picked.includes(r.app.id)}
									onCheckedChange={(on) =>
										setPicked((p) => (on ? [...p, r.app.id] : p.filter((x) => x !== r.app.id)))
									}
									aria-label={`${r.app.name}, gets ${r.next}`}
								/>
								<span className="font-medium">{r.app.name}</span>
								<span className="ml-auto font-mono text-note text-ink-3">{r.next}</span>
							</label>
						))}
					</div>
				)}
				<FormError>{error}</FormError>
				<DialogFooter>
					<Button variant="outline" onClick={() => close(false)}>
						Cancel
					</Button>
					<Button
						disabled={!picked.length || busy}
						onClick={async () => {
							setBusy(true)
							setError('')
							try {
								await onLink(candidates.filter((r) => picked.includes(r.app.id)))
								close(false)
							} catch (err) {
								setError(err instanceof Error ? err.message : 'Could not link. Try again.')
							} finally {
								setBusy(false)
							}
						}}
					>
						{busy && <Spinner data-icon="inline-start" />}
						Link
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** What Redis does when its memory is full (maxmemory-policy). */
const REDIS_POLICIES = [
	'noeviction',
	'allkeys-lru',
	'allkeys-lfu',
	'allkeys-random',
	'volatile-lru',
	'volatile-lfu',
	'volatile-random',
	'volatile-ttl',
]

/** Saves Redis settings (#116): it restarts once with them. */
/** The words the server ends a Redis change with when it needs a yes (deploys.RedisConfirmWords). */
const REDIS_CONFIRM = 'Confirm to apply.'

/** What the server asks about before a Redis change, or '' when it refused for another reason. */
export function redisAsks(e: unknown): string {
	const m = e instanceof Error ? e.message : ''
	return m.endsWith(REDIS_CONFIRM) ? m.slice(0, -REDIS_CONFIRM.length).trim() : ''
}

type RedisBody = { maxmemoryBytes?: number; policy?: string; persistence?: string; confirm?: boolean }

async function saveRedis(
	c: Pick<DatabaseCtx, 'w' | 's'>,
	refresh: ReturnType<typeof useRefreshService>,
	body: RedisBody,
) {
	await api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/redis`, { method: 'PUT', body })
	await refresh(c.w.id, c.s.id, c.s.environmentId)
	toast.success(`Saved. ${c.s.name} restarts once with its new settings.`)
}

/**
 * Saves a Redis change; when the server says what it would lose (keys
 * deleted under a lower limit, a nearly full Redis moved to a policy that
 * deletes keys, other changes its restart takes along), asks with its words
 * and saves only on a yes (#116 review).
 */
function useRedisSave(c: Pick<DatabaseCtx, 'w' | 's'>) {
	const refresh = useRefreshService()
	const [asks, setAsks] = useState<{ words: string; body: RedisBody } | null>(null)
	const save = async (body: RedisBody) => {
		try {
			await saveRedis(c, refresh, body)
		} catch (e) {
			const words = redisAsks(e)
			if (!words) {
				toast.error(e instanceof Error ? e.message : String(e))
				return
			}
			setAsks({ words, body })
		}
	}
	const dialog = (
		<Confirm
			open={!!asks}
			onOpenChange={(o) => !o && setAsks(null)}
			title={`Change ${c.s.name}’s Redis settings?`}
			desc={asks?.words ?? ''}
			action="Apply"
			onConfirm={() => saveRedis(c, refresh, { ...asks?.body, confirm: true })}
		/>
	)
	return { save, dialog }
}

/** A Redis setting picked from a list, saved through useRedisSave. */
function RedisPick({
	c,
	admin,
	label,
	value,
	options,
	body,
}: {
	c: DatabaseCtx
	admin: boolean
	label: string
	value: string
	options: [string, string][]
	body: (v: string) => RedisBody
}) {
	const { save, dialog } = useRedisSave(c)
	if (!admin) return <span>{options.find(([v]) => v === value)?.[1] ?? value}</span>
	return (
		<>
			<Pick
				label={label}
				value={value}
				options={options}
				onChange={(v) => v !== value && void save(body(v))}
			/>
			{dialog}
		</>
	)
}

/**
 * How Redis keeps its data. Moving to None asks first: a restart then
 * empties it, this one included.
 */
function PersistenceControl({ c, admin }: { c: DatabaseCtx; admin: boolean }) {
	const refresh = useRefreshService()
	const { save, dialog } = useRedisSave(c)
	const now = c.d.redis?.persistence ?? 'rdb'
	const [asking, setAsking] = useState(false)
	const opts = Object.entries(PERSISTENCE)
	if (!admin) return <span>{PERSISTENCE[now] ?? now}</span>
	return (
		<>
			<Pick
				label={`${c.s.name}: persistence`}
				value={now}
				options={opts}
				onChange={(v) => (v === 'none' ? setAsking(true) : v !== now && void save({ persistence: v }))}
			/>
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				title={`Keep nothing in ${c.s.name}?`}
				desc="With None, Redis keeps no data across restarts. The restart this change makes empties it now. Choose it only for a cache."
				action="Keep nothing"
				onConfirm={() => saveRedis(c, refresh, { persistence: 'none' })}
			/>
			{dialog}
		</>
	)
}
