// How to reach a database part, shown in its panel on the app's Overview
// (the v6 drawing partDetail: a database is a part of its app, ruling
// 2026-11-24): its connection details, the password only for people allowed
// to reveal it (variable.reveal: admins and owners, recorded in Activity),
// and "Connect from your computer" (stackstead db connect) for owners and
// admins, or developers where an admin allowed it.
//
// Whether this person may open a tunnel comes from GET .../tunnel-check,
// which applies tunnel.open's rule and records nothing (#116); until it
// answers, the same rule is worked out here from their role and the
// database's allowDeveloperTunnel setting. GET .../tunnel is the tunnel
// itself (a WebSocket that records "Opened a database tunnel" in Activity),
// so the dashboard never calls it. The tunnels open now come from
// GET .../tunnels: all of them for owners and admins, a person's own else.
import { useMutation, useQuery } from '@tanstack/react-query'
import { CopyIcon, EyeIcon, EyeOffIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { type Environment, locate, projectsQuery, type Service, serviceQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { copy } from '@/components/copy'
import { A } from '@/components/link'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { when } from '@/lib/format'
import {
	connectionAddress,
	type DatabaseSettings,
	engineLabel,
	envVariablesQuery,
	redisLike,
	redisPassword,
} from '@/routes/apps/part/database/queries'
import { atLeast, type MyWorkspace, useCurrentWorkspace } from '@/workspace'

/** The API's own words for a developer who may not connect (databases.ErrTunnelForbidden). */
const FORBIDDEN =
	"Only owners and admins can connect to this database from their computer. An admin can allow developers in the database's settings."
const MASK = '••••••••'
/** The engines' usual ports. */
export const PORT: Record<string, number> = { postgres: 5432, redis: 6379, valkey: 6379 }

/** Everything a database part's pieces need. */
export type DatabaseCtx = {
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

/** The database's own settings, or undefined when s is not a database. */
export function databaseOf(s: Service | undefined): DatabaseSettings | undefined {
	return s?.kind === 'database' ? (s.settings.database as DatabaseSettings | undefined) : undefined
}

/** A database part, its environment and its password reveal, for the pieces below. */
export function useDatabase(s: Service): DatabaseCtx | undefined {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const [password, setPassword] = useState<string | null>(null)
	const d = databaseOf(s)
	const vars = useQuery({ ...envVariablesQuery(w.id, s.environmentId), enabled: !!d })
	const reveal = useMutation({
		mutationFn: async () => {
			const name = redisLike(d?.engine) ? 'REDIS_CONFIG' : 'POSTGRES_PASSWORD'
			const v = vars.data?.find((x) => x.serviceId === s.id && x.name === name)
			if (!v) throw new Error('The password is not set yet. Try again in a moment.')
			const r = await api<{ value: string }>(`/api/v1/workspaces/${w.id}/variables/${v.id}/reveal`, {
				method: 'POST',
			})
			return redisLike(d?.engine) ? redisPassword(r.value) : r.value
		},
		onSuccess: (pw) => setPassword(pw),
	})
	if (!d) return undefined
	return {
		w,
		s,
		d,
		env: locate(projects.data, s.id)?.environment,
		password,
		reveal: () => reveal.mutate(),
		hide: () => setPassword(null),
		revealing: reveal.isPending,
		revealError: reveal.error?.message,
	}
}

/** How to connect to a database part: its details, then from your computer. Reads the part itself. */
export function DatabaseConnect({ id }: { id: string }) {
	const w = useCurrentWorkspace()
	const svc = useQuery(serviceQuery(w.id, id))
	if (svc.isError) return <FormError>{svc.error.message}</FormError>
	if (!svc.data)
		return (
			<p role="status" className="text-ink-2">
				Looking at the database…
			</p>
		)
	// One of its own for each database: a password revealed is never shown as another's (#2410).
	return <ConnectBody key={svc.data.id} s={svc.data} />
}

function ConnectBody({ s }: { s: Service }) {
	const c = useDatabase(s)
	if (!c) return null
	return (
		<div className="grid grid-cols-1 gap-8">
			<Connection c={c} />
			<ConnectFromComputer c={c} />
		</div>
	)
}

/** Reveal or hide the password, for people allowed to; a note for others. */
export function PasswordControl({ c }: { c: DatabaseCtx }) {
	if (!atLeast(c.w.role, 'admin'))
		return (
			<span className="text-note text-ink-3">The password is shown only to people allowed to reveal it.</span>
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
			{!c.password && <span className="text-note text-ink-3">Revealing it is recorded in Activity.</span>}
			<FormError>{c.revealError}</FormError>
		</span>
	)
}

/** A label and its value, stacked on a phone. */
export function Row({ label, children, help }: { label: string; children: ReactNode; help?: ReactNode }) {
	return (
		<div className="flex flex-col gap-1 py-2.5 sm:flex-row sm:gap-4">
			<div className="text-ui font-medium sm:w-50 sm:shrink-0">{label}</div>
			<div className="min-w-0 flex-1 text-ui">
				{children}
				{help && <p className="mt-1 text-note text-ink-3">{help}</p>}
			</div>
		</div>
	)
}

function Connection({ c }: { c: DatabaseCtx }) {
	const port = c.s.settings.port || PORT[c.d.engine] || 5432
	const pw = c.password ?? MASK
	const redis = redisLike(c.d.engine)
	return (
		<Section
			title="Connection"
			hint={`The app's parts in ${c.env?.name ?? 'this environment'} reach it by name on the environment's private network. Nothing is open to the internet.`}
		>
			<div className="divide-y divide-line">
				<Row label="Host">
					<span className="font-mono">{c.s.name}</span>
				</Row>
				<Row label="Port">
					<span className="font-mono">{port}</span>
				</Row>
				{!redis && (
					<>
						<Row label="Database">
							<span className="font-mono">{c.d.dbName || 'app'}</span>
						</Row>
						<Row label="User">
							<span className="font-mono">{c.d.user || 'app'}</span>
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
				<Row label="Address for the app" help="Linked parts get this whole address in one variable.">
					<span className="font-mono break-all">
						{connectionAddress(c.d, c.s.name, port, c.password ?? '<password>')}
					</span>
				</Row>
			</div>
		</Section>
	)
}

/** A command in a dark block, with Copy and optional output. */
function Cmd({ text, out }: { text: string; out?: ReactNode }) {
	return (
		<div className="rounded-lg bg-term px-3 py-2 font-mono text-note break-all text-term-ink">
			<div className="flex items-start justify-between gap-2">
				<span className="break-all">{text}</span>
				<Button
					variant="ghost"
					size="icon-xs"
					className="text-term-ink opacity-70 hover:bg-term-ink/15 hover:opacity-100"
					aria-label="Copy command"
					onClick={() => copy(text)}
				>
					<CopyIcon />
				</Button>
			</div>
			{out && <div className="mt-1.5 opacity-70">{out}</div>}
		</div>
	)
}

/** The Windows builds the control server hands out (/downloads/cli/<os>/<arch>); macOS and Linux use install-cli.sh. */
const WINDOWS_BUILDS: [label: string, path: string][] = [
	['Windows', 'windows/amd64'],
	['Windows (ARM)', 'windows/arm64'],
]

/** GET .../tunnel-check: whether this person may open a tunnel now (#116). */
type TunnelCheck = { allowed: boolean; reason?: string; open: number; max: number; publicUrl?: string }
/** One tunnel open now (GET .../tunnels). */
type OpenTunnel = { id: number; by: string; from: string; openedAt: string }

export function ConnectFromComputer({ c }: { c: DatabaseCtx }) {
	const admin = atLeast(c.w.role, 'admin')
	const base = `/api/v1/workspaces/${c.w.id}/databases/${c.s.id}`
	const check = useQuery({
		queryKey: ['databases', c.w.id, c.s.id, 'tunnel-check', c.d.allowDeveloperTunnel],
		queryFn: () => api<TunnelCheck>(`${base}/tunnel-check`),
		enabled: c.w.role !== 'viewer',
	})
	const ruled = admin || (c.w.role === 'developer' && !!c.d.allowDeveloperTunnel)
	const allowed = check.data ? check.data.allowed : ruled
	const reason = check.data?.reason ?? FORBIDDEN
	// The address the install script downloads from; the browser's own only until the server says it.
	const cliOrigin = (check.data?.publicUrl ?? window.location.origin).replace(/\/+$/, '')
	const port = PORT[c.d.engine] ?? 5432
	const pw = admin ? (c.password ?? '<password>') : '<ask an admin for the password>'
	return (
		<Section title="Connect from your computer">
			{c.w.role === 'viewer' ? (
				<p className="text-ui">
					Viewers cannot connect to databases from their computer. A tunnel gives full access to the data.
				</p>
			) : !allowed && !ruled ? (
				<p className="text-ui">{reason}</p>
			) : (
				<div className="space-y-4 text-ui">
					<p>
						Use your own database tool (psql, TablePlus, DBeaver) on your computer, as if the database ran
						there.
					</p>
					<ol className="space-y-3">
						<li>
							<p className="mb-1.5 font-medium">1. Install the stackstead command</p>
							<p className="mb-1.5">On macOS and Linux, from this control server:</p>
							<Cmd text={`curl -fsSL ${cliOrigin}/install-cli.sh | sh`} />
							<p className="mt-1 text-note text-ink-3">
								On Windows, download it:{' '}
								{WINDOWS_BUILDS.map(([label, path], i) => (
									<span key={path}>
										{i > 0 && ', '}
										<a className="underline underline-offset-2" href={`/downloads/cli/${path}`} download>
											{label}
										</a>
									</span>
								))}
								.
							</p>
						</li>
						<li>
							<p className="mb-1.5 font-medium">2. Sign in with an API token</p>
							<Cmd text={`stackstead login --url ${cliOrigin} --token ss_p_...`} />
							<p className="mt-1 text-note text-ink-3">
								Make a personal token in{' '}
								<A to="/$ws/settings/$section" params={{ ws: c.w.id, section: 'account' }}>
									Settings, API tokens
								</A>
								. It is shown once.
							</p>
						</li>
						<li>
							<p className="mb-1.5 font-medium">3. Open the tunnel</p>
							<Cmd
								text={`stackstead db connect ${c.s.name}`}
								out={
									<>
										<div>
											Connected to {c.s.name} ({engineLabel({ ...c.d, extensions: [] })}). Use:{' '}
											<span className="break-all">{connectionAddress(c.d, 'localhost', port, pw)}</span>
										</div>
										<div className="opacity-60">Press Ctrl+C to close.</div>
									</>
								}
							/>
							<div className="mt-1.5">
								<PasswordControl c={c} />
							</div>
						</li>
					</ol>
					{!allowed && <p>{reason}</p>}
					<OpenTunnels base={base} ws={c.w.id} id={c.s.id} all={admin} />
					<p className="text-ink-3">
						Nothing opens on the server: the tunnel goes through the server's helper. It closes when the
						command stops, after 30 minutes without use, or after 8 hours. Each person can have 4 open.
						Opening one is recorded in Activity.
					</p>
				</div>
			)}
		</Section>
	)
}

/** The tunnels open to the database now: everyone's for owners and admins, your own for others. */
function OpenTunnels({ base, ws, id, all }: { base: string; ws: string; id: string; all: boolean }) {
	const q = useQuery({
		queryKey: ['databases', ws, id, 'tunnels'],
		queryFn: () => api<{ tunnels: OpenTunnel[] }>(`${base}/tunnels`),
		refetchInterval: 30_000,
	})
	const list = q.data?.tunnels ?? []
	return (
		<div>
			<p className="mb-1.5 font-medium">{all ? 'Open tunnels' : 'Your open tunnels'}</p>
			{list.length === 0 ? (
				<p className="text-ink-3">{q.isPending ? 'Reading…' : 'None open now.'}</p>
			) : (
				<ul className="space-y-1">
					{list.map((t) => (
						<li key={t.id}>
							{t.by}, from {t.from}, opened {when(t.openedAt)}
						</li>
					))}
				</ul>
			)}
		</div>
	)
}
