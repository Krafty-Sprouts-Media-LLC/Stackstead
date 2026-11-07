// One database: its connection details (the password only for people allowed
// to reveal it), the apps linked to it and the variable each gets, "Connect
// from your computer" (stackstead db connect, for owners and admins, or
// developers where an admin allowed it), and its settings: version, who may
// connect, and Redis settings.
//
// Whether this person may open a tunnel is worked out here from their role
// and the database's allowDeveloperTunnel setting, the same rule tunnel.open
// applies. GET .../tunnel is the tunnel itself (a WebSocket that records
// "Opened a database tunnel" in Activity), so the page never calls it.
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CopyIcon, EyeIcon, EyeOffIcon, LinkIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import {
	type Environment,
	locate,
	projectsQuery,
	type Service,
	type ServiceSummary,
	serviceQuery,
} from '@/api/apps'
import { ApiError, api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, useLast } from '@/components/confirm'
import { A, EmptyState, Facts, Hint, PageHeader, Panel, SimpleTable, Status } from '@/components/kit'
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
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { when } from '@/lib/format'
import { Icon } from '@/lib/icons'
import { atLeast, type MyWorkspace, useCurrentWorkspace } from '@/workspace'
import { copy } from '../servers/AddServerDialog'
import { Choices } from './NewDatabaseDialog'
import {
	baseVariable,
	type DatabaseSettings,
	engineLabel,
	engineOf,
	envVariablesQuery,
	linkVariable,
	POSTGRES_VERSIONS,
	redisPassword,
	serviceState,
	serviceVariablesQuery,
} from './queries'

/** A database page tab. */
export type DatabaseTab = 'overview' | 'settings'

/** The API's own words for a developer who may not connect (databases.ErrTunnelForbidden). */
const FORBIDDEN =
	"Only owners and admins can connect to this database from their computer. An admin can allow developers in the database's settings."
const MASK = '••••••••'

/** Everything the page's parts need about the database. */
type Ctx = {
	w: MyWorkspace
	s: Service
	d: DatabaseSettings
	env?: Environment
	/** The revealed password, or null. */
	password: string | null
	reveal: () => void
	hide: () => void
	revealing: boolean
	revealError?: string
}

/** One database. */
export function DatabasePage({ id, tab }: { id: string; tab: DatabaseTab }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const svc = useQuery(serviceQuery(w.id, id))
	const projects = useQuery(projectsQuery(w.id))
	const [password, setPassword] = useState<string | null>(null)
	const s = svc.data
	const d = s?.kind === 'database' ? (s.settings.database as DatabaseSettings | undefined) : undefined
	const vars = useQuery({ ...envVariablesQuery(w.id, s?.environmentId ?? ''), enabled: !!d })
	const reveal = useMutation({
		mutationFn: async () => {
			const name = d?.engine === 'redis' ? 'REDIS_CONFIG' : 'POSTGRES_PASSWORD'
			const v = vars.data?.find((x) => x.serviceId === id && x.name === name)
			if (!v) throw new Error('The password is not set yet. Try again in a moment.')
			const r = await api<{ value: string }>(`/api/v1/workspaces/${w.id}/variables/${v.id}/reveal`, {
				method: 'POST',
			})
			return d?.engine === 'redis' ? redisPassword(r.value) : r.value
		},
		onSuccess: (pw) => setPassword(pw),
	})

	if (svc.isPending)
		return (
			<div className="space-y-3" role="status" aria-label="Loading database">
				<Skeleton className="h-8 w-60" />
				<Skeleton className="h-16 w-full" />
				<Skeleton className="h-40 w-full" />
			</div>
		)
	if (svc.isError || !s || !d) {
		const gone = !s || !d || (svc.error instanceof ApiError && svc.error.status === 404)
		return (
			<>
				<PageHeader
					title="Database"
					crumb={
						<A to="/w/$ws/databases" params={{ ws: w.id }}>
							Databases
						</A>
					}
				/>
				{gone ? (
					<EmptyState
						icon="ph-database"
						title="Database not found"
						text="It may have been deleted, or it belongs to a project you cannot see. Nothing else is affected."
						action={
							<Button
								size="sm"
								variant="outline"
								nativeButton={false}
								render={<A to="/w/$ws/databases" params={{ ws: w.id }} />}
							>
								All databases
							</Button>
						}
					/>
				) : (
					<div className="space-y-3">
						<FormError>{svc.error?.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => svc.refetch()}>
							Try again
						</Button>
					</div>
				)}
			</>
		)
	}

	const where = locate(projects.data, id)
	const projectCell = where ? (
		<A to="/w/$ws/projects/$id" params={{ ws: w.id, id: where.project.id }}>
			{where.project.name}
		</A>
	) : (
		'Not known'
	)
	const [tone, word] = serviceState(s.status)
	const ctx: Ctx = {
		w,
		s,
		d,
		env: where?.environment,
		password,
		reveal: () => reveal.mutate(),
		hide: () => setPassword(null),
		revealing: reveal.isPending,
		revealError: reveal.error?.message,
	}
	const setTab = (t: string) =>
		navigate({
			to: '/w/$ws/databases/$id',
			params: { ws: w.id, id },
			search: t === 'settings' ? { tab: 'settings' } : {},
		})

	return (
		<>
			<PageHeader
				crumb={
					<A to="/w/$ws/databases" params={{ ws: w.id }}>
						Databases
					</A>
				}
				title={<span className="font-mono">{s.name}</span>}
				status={{
					tone,
					word,
					sentence:
						s.status === 'new'
							? 'It starts with the next deploy of its environment. Until then it has no data.'
							: undefined,
				}}
			/>
			<Facts
				items={[
					['Engine', engineLabel(d)],
					['Project', projectCell],
					['Environment', where?.environment.name ?? 'Not known'],
					['Server', where?.environment.serverName || 'Not known'],
					['Copies', 'One copy, always'],
					['Added', when(s.createdAt)],
				]}
			/>
			<Tabs value={tab} onValueChange={setTab} className="mt-5 mb-5">
				<div className="overflow-x-auto border-b">
					<TabsList variant="line" className="h-9">
						<TabsTrigger value="overview" className="text-[13px]">
							<Icon name="ph-database" className="size-3.5" />
							Overview
						</TabsTrigger>
						<TabsTrigger value="settings" className="text-[13px]">
							<Icon name="ph-gear" className="size-3.5" />
							Settings
						</TabsTrigger>
					</TabsList>
				</div>
			</Tabs>
			{tab === 'settings' ? (
				<div className="space-y-5">
					<VersionPanel c={ctx} />
					<TunnelAccess c={ctx} />
					{d.engine === 'redis' && <RedisPanel d={d} />}
				</div>
			) : (
				<div className="space-y-5">
					<Connection c={ctx} />
					<LinkedApps c={ctx} />
					<ConnectFromComputer c={ctx} />
				</div>
			)}
		</>
	)
}

/* ---------- Overview ---------- */

const PORT: Record<string, number> = { postgres: 5432, redis: 6379 }

/** The connection address with the given password, as an app or a tunnel sees it. */
function address(d: DatabaseSettings, host: string, port: number, pw: string) {
	return d.engine === 'redis'
		? `redis://:${pw}@${host}:${port}/0`
		: `postgresql://app:${pw}@${host}:${port}/app`
}

/** Reveal or hide the password, for people allowed to; a note for others. */
function PasswordControl({ c }: { c: Ctx }) {
	if (!atLeast(c.w.role, 'admin'))
		return (
			<span className="text-[12px] text-muted-foreground">
				The password is shown only to people allowed to reveal it.
			</span>
		)
	return (
		<span className="inline-flex flex-wrap items-center gap-2">
			<Button size="sm" variant="ghost" onClick={c.password ? c.hide : c.reveal} disabled={c.revealing}>
				{c.revealing ? (
					<Spinner data-icon="inline-start" />
				) : c.password ? (
					<EyeOffIcon data-icon="inline-start" />
				) : (
					<EyeIcon data-icon="inline-start" />
				)}
				{c.password ? 'Hide password' : 'Reveal password'}
			</Button>
			{!c.password && (
				<span className="text-[12px] text-muted-foreground">Revealing it is recorded in Activity.</span>
			)}
			<FormError>{c.revealError}</FormError>
		</span>
	)
}

function Row({ label, children, help }: { label: string; children: ReactNode; help?: ReactNode }) {
	return (
		<div className="grid gap-1 py-2.5 sm:grid-cols-[200px_1fr] sm:gap-4">
			<div className="text-[13px] font-medium">{label}</div>
			<div className="min-w-0 text-[13px]">
				{children}
				{help && <Hint className="mt-1">{help}</Hint>}
			</div>
		</div>
	)
}

function Connection({ c }: { c: Ctx }) {
	const port = c.s.settings.port || PORT[c.d.engine] || 5432
	const pw = c.password ?? MASK
	const redis = c.d.engine === 'redis'
	return (
		<Panel
			title="Connection"
			hint={`Apps in ${c.env?.name ?? 'this environment'} reach it by name on the environment's private network. Nothing is open to the internet.`}
		>
			<div className="divide-y">
				<Row label="Host">
					<span className="font-mono">{c.s.name}</span>
				</Row>
				<Row label="Port">
					<span className="font-mono">{port}</span>
				</Row>
				{!redis && (
					<>
						<Row label="Database">
							<span className="font-mono">app</span>
						</Row>
						<Row label="User">
							<span className="font-mono">app</span>
						</Row>
					</>
				)}
				<Row
					label="Password"
					help={
						redis ? (
							'Kept in the Redis configuration file inside the container, never in its environment.'
						) : (
							<>
								Read from <span className="font-mono">/run/secrets/postgres_password</span>, never from its
								environment, so it does not show in the container's settings.
							</>
						)
					}
				>
					<div className="flex flex-wrap items-center gap-2">
						<span className="font-mono">{pw}</span>
						<PasswordControl c={c} />
					</div>
				</Row>
				<Row label="Address for apps" help="Linked apps get this whole address in one variable.">
					<span className="font-mono break-all">
						{address(c.d, c.s.name, port, c.password ?? '<password>')}
					</span>
				</Row>
			</div>
		</Panel>
	)
}

/** Which apps are linked, worked out from the automatic variables each app gets. */
function useLinks(c: Ctx) {
	const apps = (c.env?.services ?? []).filter((x) => x.kind === 'app')
	const q = useQueries({
		queries: apps.map((a) => serviceVariablesQuery(c.w.id, a.id)),
	})
	const engine = c.d.engine
	const base = baseVariable(engine)
	const own = linkVariable(engine, c.s.name, true)
	const sameEngine = (c.env?.services ?? []).filter(
		(x) => x.kind === 'database' && engineOf(x).engine === engineOf(c.s).engine,
	)
	const rows = apps.map((app, i) => {
		const vars = q[i].data ?? []
		const auto = (n: string) => vars.some((v) => v.name === n && v.source === 'automatic')
		// The first linked database of an engine gets the plain name; others get
		// the suffix. With one database of this engine the plain name is ours.
		const gets = auto(own) ? own : auto(base) && sameEngine.length === 1 ? base : null
		const next = auto(base) ? own : base
		return { app, gets, next }
	})
	return {
		loading: q.some((x) => x.isPending),
		error: q.find((x) => x.isError)?.error,
		refetch: () => Promise.all(q.map((x) => x.refetch())),
		linked: rows.filter((r) => r.gets),
		candidates: rows.filter((r) => !r.gets),
	}
}

function LinkedApps({ c }: { c: Ctx }) {
	const qc = useQueryClient()
	const links = useLinks(c)
	const [linking, setLinking] = useState(false)
	const [unlinking, setUnlinking] = useState<ServiceSummary | null>(null)
	const last = useLast(unlinking)
	const canLink = atLeast(c.w.role, 'developer')
	const redis = c.d.engine === 'redis'
	const post = (serviceIds: string[], unlink?: boolean) =>
		api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/link`, {
			method: 'POST',
			body: unlink ? { serviceIds, unlink: true } : { serviceIds },
		}).then(() =>
			Promise.all(
				serviceIds.map((id) => qc.invalidateQueries({ queryKey: ['service-variables', c.w.id, id] })),
			),
		)

	let body: ReactNode
	if (!c.env || links.loading)
		body = (
			<div className="space-y-2 p-4" role="status" aria-label="Loading linked apps">
				<Skeleton className="h-8 w-full" />
			</div>
		)
	else if (links.error)
		body = (
			<div className="space-y-3 p-4">
				<FormError>{links.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => links.refetch()}>
					Try again
				</Button>
			</div>
		)
	else if (links.linked.length === 0)
		body = (
			<EmptyState
				icon="ph-link"
				title="No apps linked"
				text={`Link an app in ${c.env.name} and it gets this database's address as an environment variable at its next deploy.`}
			/>
		)
	else
		body = (
			<div className="overflow-x-auto">
				<SimpleTable
					rows={links.linked}
					rowKey={(r) => r.app.id}
					cols={[
						{
							id: 'app',
							h: 'App',
							cell: (r) => (
								<A to="/w/$ws/services/$id" params={{ ws: c.w.id, id: r.app.id }}>
									{r.app.name}
								</A>
							),
						},
						{ id: 'gets', h: 'Gets', cell: (r) => <span className="font-mono text-[12px]">{r.gets}</span> },
						{
							id: 'actions',
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: (r) =>
								canLink && (
									<Button size="sm" variant="outline" onClick={() => setUnlinking(r.app)}>
										Unlink
									</Button>
								),
						},
					]}
				/>
			</div>
		)

	return (
		<section aria-label="Linked apps">
			<Panel
				title="Linked apps"
				hint={
					redis
						? 'Each linked app gets REDIS_URL. A second linked Redis gets its own name.'
						: 'Each linked app gets DATABASE_URL. A second linked PostgreSQL gets its own name, for example DATABASE_URL_ANALYTICS_DB for analytics-db.'
				}
				pad={false}
				actions={
					canLink && (
						<Button size="sm" variant="outline" onClick={() => setLinking(true)}>
							<LinkIcon data-icon="inline-start" />
							Link an app
						</Button>
					)
				}
			>
				{body}
			</Panel>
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
		</section>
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
	c: Ctx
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
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Link an app to {c.s.name}</DialogTitle>
					<DialogDescription>
						The app gets the address, user and password in one variable at its next deploy.
					</DialogDescription>
				</DialogHeader>
				{candidates.length === 0 ? (
					<p className="text-[13px] text-muted-foreground">
						Every app in {c.env?.name ?? 'this environment'} is already linked, or there is none yet.
					</p>
				) : (
					<div className="grid gap-1.5 text-[13px]">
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
								<span className="ml-auto font-mono text-[12px] text-muted-foreground">{r.next}</span>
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

/** A command in a dark block, with Copy and optional output. */
function Cmd({ text, out }: { text: string; out?: ReactNode }) {
	return (
		<div className="rounded-md bg-zinc-950 px-3 py-2 font-mono text-[12px] text-zinc-100">
			<div className="flex items-start justify-between gap-2">
				<span className="break-all">{text}</span>
				<Button
					variant="ghost"
					size="icon-xs"
					className="text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
					aria-label="Copy command"
					onClick={() => copy(text)}
				>
					<CopyIcon />
				</Button>
			</div>
			{out && <div className="mt-1.5 text-zinc-400">{out}</div>}
		</div>
	)
}

/** The command-line tool builds the control server hands out (/downloads/cli/<os>/<arch>). */
const CLI_BUILDS: [label: string, path: string][] = [
	['macOS (Apple silicon)', 'darwin/arm64'],
	['macOS (Intel)', 'darwin/amd64'],
	['Windows', 'windows/amd64'],
	['Windows (ARM)', 'windows/arm64'],
	['Linux (x86_64)', 'linux/amd64'],
	['Linux (ARM)', 'linux/arm64'],
]

function ConnectFromComputer({ c }: { c: Ctx }) {
	const admin = atLeast(c.w.role, 'admin')
	const allowed = admin || (c.w.role === 'developer' && !!c.d.allowDeveloperTunnel)
	const port = PORT[c.d.engine] ?? 5432
	const pw = admin ? (c.password ?? MASK) : '<ask an admin for the password>'
	return (
		<Panel title="Connect from your computer">
			{c.w.role === 'viewer' ? (
				<p className="text-[13px]">
					Viewers cannot connect to databases from their computer. A tunnel gives full access to the data.
				</p>
			) : !allowed ? (
				<p className="text-[13px]">{FORBIDDEN}</p>
			) : (
				<div className="space-y-4 text-[13px]">
					<p>
						Use your own database tool (psql, TablePlus, DBeaver) on your computer, as if the database ran
						there.
					</p>
					<ol className="space-y-3">
						<li>
							<p className="mb-1.5 font-medium">1. Install the stackstead command</p>
							<p>
								Download it from this control server:{' '}
								{CLI_BUILDS.map(([label, path], i) => (
									<span key={path}>
										{i > 0 && ', '}
										<a className="underline underline-offset-2" href={`/downloads/cli/${path}`} download>
											{label}
										</a>
									</span>
								))}
								.
							</p>
							<Hint className="mt-1">
								On macOS and Linux, make it runnable and put it on your path, for example: chmod +x stackstead
								&amp;&amp; sudo mv stackstead /usr/local/bin/
							</Hint>
						</li>
						<li>
							<p className="mb-1.5 font-medium">2. Sign in with an API token</p>
							<Cmd text={`stackstead login --url ${window.location.origin} --token ss_p_...`} />
							<Hint className="mt-1">
								Make a personal token in{' '}
								<A to="/w/$ws/settings" params={{ ws: c.w.id }} search={{ tab: 'tokens' }}>
									Settings, API tokens
								</A>
								. It is shown once.
							</Hint>
						</li>
						<li>
							<p className="mb-1.5 font-medium">3. Open the tunnel</p>
							<Cmd
								text={`stackstead db connect ${c.s.name}`}
								out={
									<>
										<div>
											Connected to {c.s.name} ({engineLabel({ ...c.d, extensions: [] })}). Use:{' '}
											<span className="break-all text-zinc-100">{address(c.d, 'localhost', port, pw)}</span>
										</div>
										<div className="text-zinc-500">Press Ctrl+C to close.</div>
									</>
								}
							/>
							<div className="mt-1.5">
								<PasswordControl c={c} />
							</div>
						</li>
					</ol>
					<p className="text-muted-foreground">
						Nothing opens on the server: the tunnel goes through the server's helper. It closes when the
						command stops, after 30 minutes without use, or after 8 hours. Each person can have 4 open.
						Opening one is recorded in Activity.
					</p>
				</div>
			)}
		</Panel>
	)
}

/* ---------- Settings ---------- */

function VersionPanel({ c }: { c: Ctx }) {
	const owner = c.w.role === 'owner'
	const [want, setWant] = useState(c.d.version)
	const upgrade = useMutation({
		mutationFn: () =>
			api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/upgrade`, {
				method: 'POST',
				body: { version: want },
			}),
		onSuccess: () => toast.success(`${c.s.name} changes to version ${want} with its next deploy.`),
	})
	const redis = c.d.engine === 'redis'
	return (
		<Panel title="Version">
			<div className="divide-y">
				<Row
					label="Engine"
					help={
						redis
							? 'Redis 8 is the version offered. Minor updates come with the image.'
							: 'PostgreSQL 16, 17 or 18. Minor updates come with the image; a major version stays until you change it.'
					}
				>
					{engineLabel(c.d)}
				</Row>
				{!redis && (
					<Row label="Major version">
						{owner ? (
							<div className="space-y-2">
								<div className="flex flex-wrap items-center gap-2">
									<Choices
										label="Major version"
										value={want}
										onChange={(v) => {
											setWant(v)
											upgrade.reset()
										}}
										options={POSTGRES_VERSIONS.map((v) => [v, v])}
									/>
									<Button
										size="sm"
										variant="outline"
										disabled={want === c.d.version || upgrade.isPending}
										onClick={() => upgrade.mutate()}
									>
										{upgrade.isPending && <Spinner data-icon="inline-start" />}
										Change version
									</Button>
								</div>
								{upgrade.error && <Status tone="warn">{upgrade.error.message}</Status>}
							</div>
						) : (
							<span className="text-muted-foreground">Only owners can change the version.</span>
						)}
					</Row>
				)}
			</div>
		</Panel>
	)
}

function TunnelAccess({ c }: { c: Ctx }) {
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
	return (
		<Panel title="Connect from your computer">
			<Row
				label="Allow developers to connect"
				help="A tunnel gives full access to the data. Owners and admins can always connect; viewers never."
			>
				{admin ? (
					<Switch
						aria-label="Allow developers to connect"
						checked={on}
						disabled={set.isPending}
						onCheckedChange={(v) => (v ? setAsking(true) : set.mutate(false))}
					/>
				) : (
					<span className="space-y-1">
						<span className="block">
							{on ? 'Developers can connect.' : 'Only owners and admins can connect.'}
						</span>
						<span className="block text-[12px] text-muted-foreground">
							Only owners and admins can change this.
						</span>
					</span>
				)}
			</Row>
			{admin && (
				<Confirm
					open={asking}
					onOpenChange={setAsking}
					destructive={false}
					title={`Allow developers to connect to ${c.s.name}?`}
					desc="Developers in this workspace can then open a tunnel from their computer, with full access to the data. Each tunnel is recorded in Activity."
					action="Allow developers"
					onConfirm={() => set.mutateAsync(true)}
				/>
			)}
		</Panel>
	)
}

const PERSISTENCE: Record<string, string> = {
	none: 'None (a restart empties it)',
	rdb: 'Snapshots (rdb)',
	aof: 'Every write (aof)',
}

function RedisPanel({ d }: { d: DatabaseSettings }) {
	const r = d.redis ?? {}
	const mb = r.maxmemoryBytes ? Math.round(r.maxmemoryBytes / 1024 / 1024) : 0
	return (
		<Panel
			title="Redis"
			hint="Set when the database was created. To change them, create a new Redis database with the settings you want."
		>
			<div className="divide-y">
				<Row
					label="Redis memory limit"
					help="How much Redis may keep before the eviction policy applies (maxmemory)."
				>
					{mb ? `${mb} MB` : 'No limit'}
				</Row>
				<Row
					label="When memory is full"
					help="noeviction is safest for data you need; allkeys-lru suits a cache."
				>
					<span className="font-mono">{r.policy ?? 'noeviction'}</span>
				</Row>
				<Row label="Persistence">{PERSISTENCE[r.persistence ?? 'rdb'] ?? r.persistence}</Row>
			</div>
		</Panel>
	)
}
