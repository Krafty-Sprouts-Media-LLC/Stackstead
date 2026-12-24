// The workspace menu's lists, v10 (redesign/v10 navigation.js global82): the pinned apps, each
// with its state (a spinner while it deploys, else its dot), and the
// control server at the foot with its health, its Update tag or how far an update has gone.
// Before v10 the sidebar listed the apps that need you first, five of them, and every server
// (V7 side7.js); the apps it listed first are the pins until someone chooses (pins.ts).
import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { LoaderCircleIcon } from 'lucide-react'
import { useRef, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { type Project, projectsQuery, type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import type { Server } from '@/api/types'
import { controlInfoQuery, type UpdateProgress, updatesQuery } from '@/api/updates'
import { uptimeQuery } from '@/api/uptime'
import { useMe } from '@/auth/session'
import { Dot, type DotTone } from '@/components/dot'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { appState } from '@/routes/apps/app-state'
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
import { usePins } from './pins'
import { HrefLink } from './thing-nav'

/** How many apps are pinned until someone chooses (the V7 sidebar's five). */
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

/** The workspace's apps in menu order, with their state, as the menu and the columns show them. */
export function useSideApps(ws: string): { list: SideApp[]; loaded: boolean } {
	const projects = useQuery({ ...projectsQuery(ws), enabled: !!ws })
	const alerts = useQuery({ ...alertsQuery(ws), enabled: !!ws })
	const deps = useQuery({ ...workspaceDeploymentsQuery(ws, 'limit=50'), enabled: !!ws })
	const running = useQuery({ ...workspaceDeploymentsQuery(ws, 'status=running'), enabled: !!ws })
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	const list = sideApps(
		projects.data ?? [],
		trouble,
		running.data ?? [],
		unreachableServers(alerts.data ?? []),
		partBackups(alerts.data ?? []),
		silentServers(alerts.data ?? []),
	)
	return { list, loaded: !!projects.data }
}

/** An app's state at the right of its row (redesign/v10-refresh navigation.js .pin8): a spinner while it deploys, else a dot, its words on hover. */
export function AppMark({ a, compact = false }: { a: SideApp; compact?: boolean }) {
	if (compact) return null
	if (a.deploying)
		return (
			<span className="ml-auto inline-flex shrink-0 items-center text-rail-live">
				<LoaderCircleIcon role="img" aria-label="Deploying" className="size-3.25 motion-safe:animate-spin" />
			</span>
		)
	// A backup problem is amber, never red (#1637), and never hides what is worse.
	const backup = a.backup > 0 && a.need === 0
	const words = backup ? `${a.word}, backup problem` : a.word
	return (
		<span
			className="ml-auto inline-flex shrink-0 items-center"
			role="img"
			aria-label={words}
			data-tip={words}
		>
			<Dot tone={backup ? 'warn' : a.tone} className="mx-1 size-1.75" />
		</span>
	)
}

/** A row of the dark menu (redesign/v10 .rail8 a): 38px, its icon 18px, the page you are on lit. */
export const RAIL_ROW =
	'group relative mb-0.75 flex min-h-9.5 w-full shrink-0 items-center gap-4.25 rounded-9 px-2.75 text-ui font-nav whitespace-nowrap text-rail-text transition-colors hover:bg-rail-hover hover:text-rail-bright short:min-h-8.5 shorter:min-h-8 current:bg-rail-on current:font-nav-on current:text-rail-bright current:shadow-rail-on'
/** A row's icon. */
export const RAIL_ICON =
	'size-4.5 shrink-0 text-rail-icon group-hover:text-rail-bright group-current:text-rail-bright'

/** The pinned apps of a workspace, and what pins or unpins one. Until someone chooses, the ones that need you first. */
export function usePinned(ws: string) {
	const { list, loaded } = useSideApps(ws)
	const [saved, toggle] = usePins(ws)
	const fallback = list.slice(0, APPS_SHOWN).map((a) => a.p.id)
	const pins = saved ?? fallback
	return {
		list,
		loaded,
		chosen: saved != null,
		pins,
		pinned: pins.map((id) => list.find((a) => a.p.id === id)).filter((a): a is SideApp => !!a),
		toggle: (id: string) => toggle(id, fallback),
	}
}

/** Pins the app of the page you are on, or unpins it (redesign/v10-refresh overview.js appPin10): filled while it is pinned. */
export function PinButton({ ws, id, name }: { ws: string; id: string; name: string }) {
	const { pins, toggle, loaded } = usePinned(ws)
	const on = pins.includes(id)
	const label = `${on ? 'Unpin' : 'Pin'} ${name}`
	return (
		<Button
			variant="outline"
			size="icon"
			disabled={!loaded}
			aria-pressed={on}
			aria-label={label}
			data-tip={label}
			data-match={on ? 'app-pin-on' : 'app-pin'}
			onClick={() => toggle(id)}
			className="aria-pressed:border-transparent aria-pressed:bg-brand-soft aria-pressed:text-brand"
		>
			<Glyph name="pin" className={cn(on && 'fill-current')} />
		</Button>
	)
}

/**
 * The pinned apps (redesign/v10 global82 "Pinned apps"), with the button that chooses them. In
 * the folded strip only their tiles show, each named for the screen reader.
 */
export function PinnedApps({ ws, compact }: { ws: string; compact: boolean }) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const { chosen, pinned } = usePinned(ws)
	const [choosing, setChoosing] = useState(false)
	const [, , area, id] = path.split('/')
	return (
		<>
			<div
				data-match="pins-h"
				className={cn(
					'mt-2.5 flex h-11.25 shrink-0 items-center justify-between gap-0 border-t pt-1.25 border-rail-line text-cap-s font-semibold tracking-rail-cap text-rail-label uppercase short:h-9.5',
					compact ? 'w-10 pr-2.5' : 'pr-2.5',
				)}
			>
				{!compact && <span className="pl-2.75 text-rail-text">Pinned apps · {pinned.length}</span>}
				{/* A plus beside the words, a pin where the strip has none (redesign/v10-refresh .pinsHead10; #2141). */}
				<button
					type="button"
					onClick={() => setChoosing(true)}
					aria-label="Manage pinned apps"
					data-tip="Manage pinned apps"
					data-tip-side="right"
					className={cn(
						'grid h-8.5 shrink-0 place-items-center rounded-9 text-rail-label transition-colors hover:bg-rail-hover hover:text-rail-bright',
						compact ? 'w-10' : '-mr-1.75 w-8.5',
					)}
				>
					<Glyph name={compact ? 'pin' : 'plus'} className="size-4" />
				</button>
			</div>
			{chosen && pinned.length === 0 && !compact && (
				<button
					type="button"
					onClick={() => setChoosing(true)}
					className="w-full rounded-9 border border-dashed border-rail-line px-3 py-2.5 text-left text-ui text-rail-text hover:text-rail-bright"
				>
					Pin an app here
				</button>
			)}
			{pinned.map((a) => {
				const slug = a.p.slug ?? a.p.id
				const here = area === 'apps' && (id === slug || id === a.p.id)
				return (
					<HrefLink
						key={a.p.id}
						href={`/${ws}/apps/${slug}`}
						current={here}
						aria-label={compact ? `${a.p.name}, ${a.deploying ? 'deploying' : a.word}` : undefined}
						data-tip={compact ? `${a.p.name}, ${a.deploying ? 'deploying' : a.word}` : undefined}
						data-tip-side="right"
						data-match={here ? 'pin-on' : 'pin'}
						className={cn(
							RAIL_ROW,
							'min-h-8.5 gap-4 px-2.5 py-1 short:min-h-8 shorter:min-h-7.5',
							compact && 'w-10 overflow-hidden',
						)}
					>
						<AppTile name={a.p.name} tiny />
						{!compact && <span className="min-w-0 flex-1 truncate">{a.p.name}</span>}
						<AppMark a={a} compact={compact} />
					</HrefLink>
				)
			})}
			<PinChooser ws={ws} open={choosing} onOpenChange={setChoosing} />
		</>
	)
}

/** Chooses the pinned apps (redesign/v10-refresh drawers.js ACT.pins8): find one, press it. */
export function PinChooser({
	ws,
	open,
	onOpenChange,
}: {
	ws: string
	open: boolean
	onOpenChange: (open: boolean) => void
}) {
	const { list, pins, pinned, toggle } = usePinned(ws)
	const workspace = useMe().data?.workspaces.find((x) => x.id === ws || x.uuid === ws || x.slug === ws)
	const checks = useQuery({ ...uptimeQuery(ws), enabled: open && !!ws })
	const [q, setQ] = useState('')
	const field = useRef<HTMLInputElement>(null)
	const find = q.trim().toLowerCase()
	/** Its address, as the checks know it, else the server it is on. */
	const line = (a: SideApp) => {
		const e = mainEnv(a.p)
		const at = checks.data?.find((c) => e?.services.some((x) => x.id === c.serviceId))
		return at?.address.replace(/^https?:\/\//, '') ?? (e?.serverName ? `On ${e.serverName}` : 'No server yet')
	}
	// By name, so a row stays where it is while states change.
	const shown = [...list]
		.sort((a, b) => a.p.name.localeCompare(b.p.name))
		.filter((a) => `${a.p.name} ${line(a)}`.toLowerCase().includes(find))
	return (
		<SidePanel
			open={open}
			onOpenChange={(o) => {
				if (!o) setQ('')
				onOpenChange(o)
			}}
			icon="pin"
			context={workspace?.name}
			title="Pinned apps"
			focus={field}
		>
			<FindBox label="Find an app" value={q} onChange={setQ} className="w-full" tall inputRef={field} />
			<p className="mt-5 mb-3 flex flex-wrap items-center justify-between gap-1.25 text-note text-ink-2">
				<b className="font-semibold text-ink">
					{pinned.length} of {list.length} pinned
				</b>
				<span>Saved in this browser</span>
			</p>
			{list.length === 0 && <p className="py-4 text-ink-3">No apps yet.</p>}
			{list.length > 0 && shown.length === 0 && (
				<p className="py-4 text-ink-3">No app matches. Try its name or address.</p>
			)}
			{shown.map((a) => {
				const on = pins.includes(a.p.id)
				return (
					<button
						key={a.p.id}
						type="button"
						aria-pressed={on}
						onClick={() => toggle(a.p.id)}
						data-match={on ? 'pin-choice-on' : 'pin-choice'}
						className="mb-1 flex min-h-13.25 w-full items-center gap-3.25 rounded-11 border border-transparent px-3 py-2 text-left font-name text-ink hover:bg-fill aria-pressed:border-brand-edge aria-pressed:bg-brand-soft"
					>
						<AppTile name={a.p.name} pick />
						<span className="min-w-0 flex-1 wrap-anywhere">
							{a.p.name}
							<small className="mt-0.75 block text-note font-normal text-ink-3">{line(a)}</small>
						</span>
						<Glyph
							name="pin"
							className={cn(on ? 'fill-current text-brand' : 'text-ink-3')}
							label={on ? 'Pinned' : 'Not pinned'}
						/>
					</button>
				)
			})}
		</SidePanel>
	)
}

/**
 * The control server at the menu's foot (redesign/v10 global82 .health8): its health, a link for
 * instance admins (#1742), its name alone for everyone else; the Update tag or how far an update
 * has gone, for those who run updates.
 */
export function ControlRow({ ws, compact }: { ws: string; compact: boolean }) {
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
	if (!info.data) return null
	const share = admin ? updateShare(updates.data?.progress) : undefined
	const word =
		share != null
			? 'Updating'
			: !admin && info.data.updating
				? 'Updating'
				: `${admin ? 'Healthy' : 'Running'}, ${info.data.running}`
	const mark =
		share != null ? (
			<span className="ml-auto text-tag text-rail-live tabular-nums" data-tip="Updating">
				{share}%
			</span>
		) : info.data.newerReady && runsUpdates && admin ? (
			<span className="ml-auto inline-flex h-4.5 shrink-0 items-center rounded-md bg-rail-on px-1.5 text-tag font-medium text-rail-bright">
				Update
			</span>
		) : null
	const body = (
		<>
			<span
				role="img"
				aria-label={word}
				className={cn(
					'mx-1.5 inline-block size-1.75 shrink-0 rounded-pill',
					word === 'Updating' ? 'bg-rail-live' : 'bg-rail-ok ring-4 ring-rail-ok/15',
				)}
			/>
			{!compact && (
				<span className="min-w-0 flex-1 truncate" title={info.data.name}>
					Control server
					<span className="sr-only">: {info.data.name}</span>
				</span>
			)}
			{!compact && mark}
			{!compact && admin && !mark && <Glyph name="right" className="size-3.75 text-rail-label" />}
		</>
	)
	const cls = cn(RAIL_ROW, 'text-note text-rail-health', compact && 'w-10 overflow-hidden')
	return admin ? (
		// Its page lights Servers above, as any server's does: one entry says where you are.
		<HrefLink
			href={`/${ws}/control`}
			aria-label={compact ? `Control server, ${info.data.name}` : undefined}
			data-tip={compact ? `Control server, ${info.data.name}` : undefined}
			data-tip-side="right"
			className={cls}
		>
			{body}
		</HrefLink>
	) : (
		<div className={cls}>
			{body}
			{compact && <span className="sr-only">Control server, {info.data.name}</span>}
		</div>
	)
}
