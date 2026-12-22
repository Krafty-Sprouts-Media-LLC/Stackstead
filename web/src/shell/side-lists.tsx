// The sidebar's lists, V7 (redesign/v7 views/side7.js, approved 2026-11-30): what
// you work on, not only where it is. Your apps, the ones that need you first,
// each with its state (a count of what needs you, a spinner while it deploys,
// else its dot), five shown then "All N apps"; and your servers, the control
// server first with its Update tag or how far an update has gone.
import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { LoaderCircleIcon, ServerIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { type Project, projectsQuery, type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import type { Server } from '@/api/types'
import { controlInfoQuery, type UpdateProgress, updatesQuery } from '@/api/updates'
import { useMe } from '@/auth/session'
import { Dot, type DotTone } from '@/components/dot'
import { cn } from '@/lib/utils'
import { appState } from '@/routes/apps/AppsPage'
import { AppTile } from '@/routes/apps/app-header'
import {
	type BackupNote,
	mainEnv,
	onSilent,
	partBackups,
	partTrouble,
	silentServers,
	type Trouble,
	unreachableServers,
} from '@/routes/apps/trouble'
import { serversQuery } from '@/routes/servers/queries'
import { HrefLink } from './thing-nav'

/** How many apps show before "All N apps". */
export const APPS_SHOWN = 5

/** One app as the sidebar lists it. */
export interface SideApp {
	p: Project
	/** How many of its parts need you. */
	need: number
	/** How many of its parts have a backup problem: an amber count, never red (#1637). */
	backup: number
	tone: DotTone
	word: string
	deploying: boolean
}

/** The apps in sidebar order: those that need you first (most first), then by name. */
export function sideApps(
	projects: Project[],
	trouble: Map<string, Trouble>,
	running: WorkspaceDeployment[],
	cut: Set<string> = new Set(),
	backups: Map<string, BackupNote> = new Map(),
	silent: Set<string> = new Set(),
): SideApp[] {
	return projects
		.map((p) => {
			const e = mainEnv(p)
			const parts = e?.services ?? []
			// A silent server's parts are not known (#1716).
			const st = appState(
				onSilent(parts, !!e && silent.has(e.serverId)),
				trouble,
				!!e && cut.has(e.serverId),
				backups,
			)
			return {
				p,
				need: parts.filter((s) => trouble.has(s.id)).length,
				backup: parts.filter((s) => backups.has(s.id)).length,
				tone: st.tone,
				word: st.word,
				deploying: running.some((d) => d.projectId === p.id),
			}
		})
		.sort((a, b) => b.need - a.need || b.backup - a.backup || a.p.name.localeCompare(b.p.name))
}

/** The update's steps (internal/update Progress), each with the share done once it is reached. */
const UPDATE_STEPS = ['downloading', 'backing up', 'updating']

/**
 * How far an update has gone, as a share: each of its steps, and the restart after
 * the last, is a quarter. Undefined when no update runs.
 */
export function updateShare(p?: UpdateProgress): number | undefined {
	if (!p?.step || p.error) return undefined
	const at = UPDATE_STEPS.indexOf(p.step)
	return Math.round(((at < 0 ? 0 : at + 1) / (UPDATE_STEPS.length + 1)) * 100)
}

/** Memory in use on a server, as a share of what it has; undefined with no sample. */
export function memShare(s: Server): number | undefined {
	if (!s.latest || !s.memTotalBytes) return undefined
	return Math.round((s.latest.memUsedBytes / s.memTotalBytes) * 100)
}

// V7 .nav a.s7i (redesign/v7 app.css): 30px high, 9px gap, weight 450, the current one lifted.
const ROW =
	'group flex h-7.5 w-full items-center gap-2.25 rounded-lg px-2.5 font-row text-ink-2 transition-nav hover:bg-fill-2 hover:text-ink current:bg-surface current:text-ink current:shadow-on'
/** The mark at a row's right. */
const MARK = 'ml-auto inline-flex items-center text-tag text-ink-3 tabular-nums'

/** A group's heading: its name, as a link to the full list, and how many. */
function Head({ href, here, children }: { href?: string; here?: boolean; children: ReactNode }) {
	const cls = 'inline-flex items-center gap-1.5 text-tag font-medium text-ink-3'
	return (
		<div data-v7="s7h" className="flex items-center px-2.5 pt-2.5 pb-0.75">
			{href ? (
				<HrefLink href={href} current={here} className={cn(cls, 'hover:text-ink current:text-ink')}>
					{children}
				</HrefLink>
			) : (
				<span className={cls}>{children}</span>
			)}
		</div>
	)
}

/** A count beside a group's name. */
const Num = ({ n }: { n?: number }) =>
	n == null ? null : <span className="font-normal tabular-nums">{n}</span>

/** Your apps, under the heading Apps. */
export function AppList({ ws }: { ws: string }) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const projects = useQuery({ ...projectsQuery(ws), enabled: !!ws })
	const alerts = useQuery({ ...alertsQuery(ws), enabled: !!ws })
	const deps = useQuery({ ...workspaceDeploymentsQuery(ws, 'limit=50'), enabled: !!ws })
	const running = useQuery({ ...workspaceDeploymentsQuery(ws, 'status=running'), enabled: !!ws })
	const [all, setAll] = useState(false)
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	const list = sideApps(
		projects.data ?? [],
		trouble,
		running.data ?? [],
		unreachableServers(alerts.data ?? []),
		partBackups(alerts.data ?? []),
		silentServers(alerts.data ?? []),
	)
	const shown = all ? list : list.slice(0, APPS_SHOWN)
	const [, , area, id] = path.split('/')
	return (
		<>
			<Head href={`/${ws}/apps`} here={area === 'apps' && !id}>
				Apps <Num n={projects.data?.length} />
			</Head>
			{shown.map((a) => {
				const slug = a.p.slug ?? a.p.id
				return (
					<HrefLink
						key={a.p.id}
						href={`/${ws}/apps/${slug}`}
						current={area === 'apps' && (id === slug || id === a.p.id)}
						data-v7={area === 'apps' && (id === slug || id === a.p.id) ? 's7i-on' : 's7i'}
						className={ROW}
					>
						<AppTile name={a.p.name} tiny />
						<span className="min-w-0 flex-1 truncate">{a.p.name}</span>
						{a.deploying ? (
							<span className={cn(MARK, 'text-brand')}>
								<LoaderCircleIcon
									role="img"
									aria-label="Deploying"
									className="size-3.25 motion-safe:animate-spin"
								/>
							</span>
						) : a.need > 0 ? (
							<span
								data-v7="count-row"
								className="ml-auto grid h-4.5 min-w-4.5 place-items-center rounded-pill bg-err-ink px-1.25 text-mini font-medium text-brand-ink tabular-nums"
								role="img"
								aria-label={`${a.need} ${a.need === 1 ? 'thing needs' : 'things need'} you`}
								data-tip={`${a.need} ${a.need === 1 ? 'thing needs' : 'things need'} you`}
							>
								{a.need}
							</span>
						) : a.backup > 0 ? (
							<span
								data-v7="count-row"
								className="ml-auto grid h-4.5 min-w-4.5 place-items-center rounded-pill bg-warn-ink px-1.25 text-mini font-medium text-brand-ink tabular-nums"
								role="img"
								aria-label={`${a.backup} ${a.backup === 1 ? 'backup problem' : 'backup problems'}`}
								data-tip={`${a.backup} ${a.backup === 1 ? 'backup problem' : 'backup problems'}`}
							>
								{a.backup}
							</span>
						) : null}
						{a.deploying || a.need > 0 || a.backup > 0 ? null : (
							<span data-v7="s7m" className={MARK} role="img" aria-label={a.word} data-tip={a.word}>
								<Dot tone={a.tone} className="mx-1" />
							</span>
						)}
					</HrefLink>
				)
			})}
			{list.length > APPS_SHOWN && (
				<button
					type="button"
					onClick={() => setAll((x) => !x)}
					data-v7="s7more"
					className="flex h-6.5 w-full items-center gap-2.5 rounded-lg pr-2.5 pl-9.25 text-note font-normal text-ink-3 transition-nav hover:bg-fill-2"
				>
					{all ? 'Fewer' : `All ${list.length} apps`}
				</button>
			)}
		</>
	)
}

const STATUS_WORD: Record<Server['status'], string> = {
	online: 'Online',
	reconnecting: 'Reconnecting…',
	offline: 'Offline',
	waiting: 'Waiting to join',
}
const STATUS_TONE: Record<Server['status'], DotTone> = {
	online: 'ok',
	reconnecting: 'warn',
	offline: 'err',
	waiting: 'off',
}

/** Your servers, under the heading Servers: the control server first. */
export function ServerList({ ws }: { ws: string }) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const me = useMe().data
	const admin = !!me?.user.instanceAdmin
	// The Update tag is for owners and admins only (owner's decision).
	const role = me?.workspaces.find((x) => x.id === ws || x.uuid === ws || x.slug === ws)?.role
	const runsUpdates = role === 'owner' || role === 'admin'
	const info = useQuery(controlInfoQuery)
	const updates = useQuery({
		...updatesQuery,
		enabled: admin,
		refetchInterval: (q) => (q.state.data?.progress?.step ? 3000 : false),
	})
	const servers = useQuery({ ...serversQuery(ws), enabled: !!ws })
	const [, , area, id] = path.split('/')
	const share = admin ? updateShare(updates.data?.progress) : undefined
	const list = servers.data ?? []
	return (
		<>
			<Head href={`/${ws}/servers`} here={area === 'servers' && !id}>
				Servers <Num n={servers.data ? list.length + (info.data ? 1 : 0) : undefined} />
			</Head>
			{info.data && (
				// The control server's page is for instance admins (#1742): everyone else
				// sees it by its name, not as a link, and with no Update they could not do.
				<ControlRow admin={admin} href={`/${ws}/control`} current={area === 'control'}>
					<ServerIcon className="size-3.75 shrink-0 text-ink-3" aria-hidden="true" />
					<span className="min-w-0 flex-1 truncate">
						{info.data.name}
						<small className="ml-1.5 text-tag text-ink-3">Control</small>
					</span>
					{share != null ? (
						<span className={cn(MARK, 'text-brand')} data-tip="Updating">
							{share}%
						</span>
					) : info.data.newerReady && runsUpdates && admin ? (
						<span className="ml-auto inline-flex h-4.5 shrink-0 items-center rounded-md bg-brand-soft px-1.5 text-tag font-medium text-brand">
							Update
						</span>
					) : !admin && info.data.updating ? (
						// Its health is for instance admins: anyone else learns only that it updates (#1778).
						<span className={cn(MARK, 'text-brand')} role="img" aria-label="Updating" data-tip="Updating">
							<Dot tone="run" className="mx-1" />
						</span>
					) : (
						<span
							className={MARK}
							role="img"
							aria-label={`${admin ? 'Healthy' : 'Running'}, ${info.data.running}`}
						>
							<Dot tone="ok" className="mx-1" />
						</span>
					)}
				</ControlRow>
			)}
			{list.map((s) => {
				const mem = memShare(s)
				return (
					<HrefLink
						key={s.id}
						href={`/${ws}/servers/${s.name}`}
						current={area === 'servers' && (id === s.name || id === s.id)}
						className={ROW}
					>
						<ServerIcon className="size-3.75 shrink-0 text-ink-3" aria-hidden="true" />
						<span className="min-w-0 flex-1 truncate">{s.name}</span>
						{s.status === 'online' && mem != null && mem >= 85 ? (
							<span className={cn(MARK, 'text-warn-ink')} data-tip="Memory in use">
								{mem}%
							</span>
						) : (
							<span
								className={MARK}
								role="img"
								aria-label={STATUS_WORD[s.status]}
								data-tip={STATUS_WORD[s.status]}
							>
								<Dot tone={STATUS_TONE[s.status] ?? 'off'} className="mx-1" />
							</span>
						)}
					</HrefLink>
				)
			})}
		</>
	)
}

/** The control server's row: a link for instance admins, its name alone for everyone else (#1742). */
function ControlRow({
	admin,
	href,
	current,
	children,
}: {
	admin: boolean
	href: string
	current: boolean
	children: React.ReactNode
}) {
	return admin ? (
		<HrefLink href={href} current={current} className={ROW}>
			{children}
		</HrefLink>
	) : (
		<div className={ROW}>{children}</div>
	)
}
