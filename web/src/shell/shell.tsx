// The app's frame, v6 (redesign/v6, app.js chrome() and app.css .side, .nav,
// .top): a sidebar with the workspace, "Find anything", "New", the platform
// menu in groups, and at its foot the control server, Settings and you; a top
// bar with where you are, what is deploying, the bell, light or dark, and the
// assistant. Every page lists its own sections, so there is no second menu.
// Below 1024 px the sidebar slides in over a veil.
// Only built areas show. Tokens only: src/test/drift.test.ts holds this file to it.
import { useQuery } from '@tanstack/react-query'
import { Link, useMatchRoute, useNavigate, useRouterState } from '@tanstack/react-router'
import {
	BellIcon,
	CheckIcon,
	ChevronRightIcon,
	ChevronsUpDownIcon,
	LayersIcon,
	MoonIcon,
	PanelLeftIcon,
	PlusIcon,
	SearchIcon,
	SparklesIcon,
	SunIcon,
} from 'lucide-react'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { alertCountQuery } from '@/api/alerts'
import { projectsQuery, type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { Dock, waitingCount } from '@/assistant/Dock'
import { AssistantProvider, useOptionalAssistant } from '@/assistant/useAssistant'
import { useMe } from '@/auth/session'
import { PRODUCT_NAME } from '@/brand'
import { Dot } from '@/components/dot'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Icon } from '@/lib/icons'
import { useTheme } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { serversQuery } from '@/routes/servers/queries'
import { defaultWorkspace, type MyWorkspace, useWorkspace } from '@/workspace'
import { AccountMenu } from './account-menu'
import { ChangesBar } from './ChangesBar'
import { AREAS, type Area, pageLabel } from './nav'
import { NewMenu } from './new-menu'
import { SearchDialog, shortcutLabel } from './search/SearchDialog'
import { HrefLink } from './thing-nav'

const initials = (name: string) =>
	name
		.split(/\s+/)
		.filter((w) => /^[\p{L}\p{N}]/u.test(w))
		.slice(0, 2)
		.map((w) => w[0].toUpperCase())
		.join('') || '?'

const ROLE_LABEL = { owner: 'Owner', admin: 'Admin', developer: 'Developer', viewer: 'Viewer' } as const

/** The workspace on screen: the one in the address, else the default (not-found pages). */
function useShellWorkspace(): MyWorkspace | undefined {
	const inUrl = useWorkspace()
	const me = useMe()
	return inUrl ?? (me.data ? defaultWorkspace(me.data) : undefined)
}

const TILE = 'grid size-7.5 shrink-0 place-items-center rounded-lg bg-ink text-xs font-semibold text-bg'

/** The workspace button: every workspace this person belongs to, and nothing else. */
function WorkspaceSwitcher({ current, folded }: { current?: MyWorkspace; folded: boolean }) {
	const me = useMe()
	const navigate = useNavigate()
	const list = me.data?.workspaces ?? []
	if (!current)
		return (
			<Link to="/" className="flex h-11 items-center gap-2.5 px-1">
				<span className={TILE}>
					<LayersIcon className="size-4" />
				</span>
				{!folded && <b className="truncate text-ui font-semibold">{PRODUCT_NAME}</b>}
			</Link>
		)
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<button
						type="button"
						aria-label={`Workspace: ${current.name}. Switch workspace`}
						className="mb-2 flex h-11 w-full items-center gap-2.5 rounded-lg px-1.5 text-left hover:bg-fill-2"
					/>
				}
			>
				<span className={TILE}>{initials(current.name)}</span>
				{!folded && (
					<>
						<span className="grid min-w-0 flex-1 leading-tight">
							<b className="truncate text-ui font-semibold tracking-tight" title={current.name}>
								{current.name}
							</b>
							<span className="truncate text-xs text-ink-3">{PRODUCT_NAME}, self-hosted</span>
						</span>
						<ChevronsUpDownIcon className="size-4 text-ink-3" />
					</>
				)}
			</DropdownMenuTrigger>
			<DropdownMenuContent align="start" className="min-w-60">
				<DropdownMenuGroup>
					<DropdownMenuLabel>Workspaces</DropdownMenuLabel>
					{list.map((w) => (
						<DropdownMenuItem key={w.id} onClick={() => navigate({ to: '/$ws', params: { ws: w.id } })}>
							<span className="grid size-5 place-items-center rounded bg-muted text-tag font-semibold">
								{initials(w.name)}
							</span>
							<span className="flex-1 truncate">{w.name}</span>
							{w.id === current.id && <CheckIcon />}
						</DropdownMenuItem>
					))}
				</DropdownMenuGroup>
				{me.data?.user.instanceAdmin && (
					<>
						<DropdownMenuSeparator />
						<DropdownMenuItem
							onClick={() => navigate({ href: `/${current.id}/control/settings?sec=workspaces` })}
						>
							<PlusIcon />
							New workspace
							<span className="ml-auto rounded-md bg-sunken px-1.5 text-tag text-ink-2">Instance</span>
						</DropdownMenuItem>
					</>
				)}
			</DropdownMenuContent>
		</DropdownMenu>
	)
}

const NAV =
	'group relative flex h-8.5 w-full shrink-0 items-center gap-2.5 rounded-lg px-2.5 text-left text-sm font-medium text-ink-2 transition-colors hover:bg-fill-2 hover:text-ink current:bg-bg current:text-ink current:shadow-xs current:ring-1 current:ring-line'
const NAV_ICON =
	'size-4.5 shrink-0 text-ink-3 transition-colors group-hover:text-ink group-current:text-brand'
const GROUP = 'px-2.5 pt-3 pb-1 text-tag font-medium text-ink-3'
const KBD = 'rounded-md bg-sunken px-1.25 py-0.75 font-mono text-tag text-ink-3'

/** A count beside a menu entry: plain, or a pill for something live (brand) or wrong (err). */
function Count({ n, tone, folded }: { n?: number; tone?: 'brand' | 'err'; folded: boolean }) {
	if (n == null || n <= 0) return null
	return (
		<span
			className={cn(
				'ml-auto text-xs font-medium text-ink-3 tabular-nums',
				tone && 'grid h-4.5 min-w-4.5 place-items-center rounded-full px-1.25 text-tag font-semibold',
				tone === 'brand' && 'bg-brand text-brand-ink',
				tone === 'err' && 'bg-err text-brand-ink',
				folded && 'absolute top-0.5 right-0.5',
			)}
		>
			{n}
		</span>
	)
}

function AreaLink({
	area,
	ws,
	count,
	tone,
	folded,
}: {
	area: Area
	ws: string
	count?: number
	tone?: 'brand' | 'err'
	folded: boolean
}) {
	const matchRoute = useMatchRoute()
	const path = useRouterState({ select: (s) => s.location.pathname })
	// Home is lit only on Home; the rest also for the pages inside them.
	const here =
		area.to === '/$ws'
			? path.replace(/\/$/, '') === `/${ws}`
			: Boolean(matchRoute({ to: area.to, params: { ws }, fuzzy: true }))
	return (
		<Link
			to={area.to}
			params={{ ws }}
			// The router marks a link current for every page under its route;
			// Home's route holds every workspace page, so Home matches exactly.
			activeOptions={{ exact: area.to === '/$ws' }}
			className={NAV}
			aria-current={here ? 'page' : undefined}
			title={folded ? area.label : undefined}
		>
			<Icon name={area.icon} className={NAV_ICON} />
			<span className={cn('flex-1', folded && 'sr-only')}>{area.label}</span>
			<Count n={count} tone={tone} folded={folded} />
		</Link>
	)
}

/**
 * The control server at the foot of the sidebar, for everyone (ruling 2026-11-26): its name and
 * running version, and an Update tag when a newer version is ready. Instance admins also see it
 * update, through the updates state they can read.
 */
function ControlLine({ ws, folded }: { ws: string; folded: boolean }) {
	const admin = !!useMe().data?.user.instanceAdmin
	const info = useQuery(controlInfoQuery)
	const updates = useQuery({ ...updatesQuery, enabled: admin })
	if (!info.data) return null
	const updating =
		admin && !!updates.data?.progress && updates.data.progress.step !== '' && !updates.data.progress.error
	const offer = !updating && info.data.newerReady
	return (
		<HrefLink
			href={`/${ws}/control`}
			className="flex items-center gap-2.5 rounded-lg px-2.5 py-1.75 hover:bg-fill-2"
			title={folded ? info.data.name : undefined}
		>
			<Dot tone={updating || offer ? 'run' : 'ok'} className="mx-1.25" />
			{!folded && (
				<>
					<span className="grid min-w-0 flex-1 leading-tight">
						<b className="truncate text-ui font-medium">{info.data.name}</b>
						<span className="text-xs text-ink-3">
							{updating
								? `Updating, ${updates.data?.progress?.step || 'starting'}`
								: `Healthy, ${info.data.running}`}
						</span>
					</span>
					{offer && (
						<span className="rounded-md bg-brand-soft px-1.5 text-tag font-medium text-brand">Update</span>
					)}
				</>
			)}
		</HrefLink>
	)
}

/**
 * Where you are (v6 app.js crumbs()): "Apps › Telema", "Servers › control-01", "Control server",
 * else the page's own name. The app's name comes from the workspace's apps list.
 */
function Crumbs({ ws, path }: { ws?: MyWorkspace; path: string }) {
	const apps = useQuery({ ...projectsQuery(ws?.id ?? ''), enabled: !!ws })
	const [, , area, id] = path.split('/')
	const appName = apps.data?.find((p) => (p.slug ?? p.id) === id)?.name
	// An app made a moment ago is not in the list read before it: look again once, and say
	// "Not found" only when the fresh list still lacks it (#1052).
	const lookedAgain = useRef<string | null>(null)
	const { data: appList, isFetching, refetch } = apps
	useEffect(() => {
		if (area !== 'apps' || !id || id === 'new' || !appList || appName || isFetching) return
		if (lookedAgain.current === id) return
		lookedAgain.current = id
		void refetch()
	}, [area, id, appList, appName, isFetching, refetch])
	if (!ws)
		return (
			<b className="truncate font-medium">
				{path === '/' ? 'Home' : path === '/github' ? 'Back from GitHub' : 'Page not found'}
			</b>
		)
	const base = `/${ws.id}`
	const trail: { label: string; href?: string }[] =
		area === 'apps' && id && id !== 'new'
			? [
					{ label: 'Apps', href: `${base}/apps` },
					{ label: appName ?? (apps.data && lookedAgain.current === id && !isFetching ? 'Not found' : '') },
				]
			: area === 'servers' && id
				? [{ label: 'Servers', href: `${base}/servers` }, { label: id }]
				: area === 'backups' && id === 'restores'
					? [{ label: 'Backups', href: `${base}/backups` }, { label: 'Restore' }]
					: area === 'new'
						? id === 'server'
							? [{ label: 'Servers', href: `${base}/servers` }, { label: 'Add a server' }]
							: [{ label: 'Apps', href: `${base}/apps` }, { label: 'Add an app' }]
						: [{ label: pageLabel(path) }]
	return (
		<>
			{trail.map((c, i) => (
				<span key={c.href ?? c.label} className="flex min-w-0 items-center gap-1.5">
					{i > 0 && <ChevronRightIcon className="size-3.25 shrink-0 text-ink-3" aria-hidden />}
					{c.href ? (
						<HrefLink href={c.href} className="whitespace-nowrap text-ink-3 hover:text-ink">
							{c.label}
						</HrefLink>
					) : (
						<b className="truncate font-medium">{c.label}</b>
					)}
				</span>
			))}
		</>
	)
}

/** The bell is a link to Alerts with the open count, red while one is an outage (v6 app.js chrome()). */
function BellLink({ ws }: { ws: string }) {
	const count = useQuery(alertCountQuery(ws))
	const n = count.data?.open ?? 0
	const outage = (count.data?.outage ?? 0) > 0
	return (
		<HrefLink
			href={`/${ws}/alerts`}
			title="Alerts"
			className="relative grid size-8 place-items-center rounded-lg text-ink-2 hover:bg-sunken"
		>
			<BellIcon className="size-4" />
			<span className="sr-only">{n === 0 ? 'Alerts' : `Alerts, ${n} open`}</span>
			{n > 0 && (
				<span
					aria-hidden
					className={cn(
						'absolute -top-0.5 -right-0.5 grid h-4 min-w-4 place-items-center rounded-full px-1 text-tag font-semibold',
						outage ? 'bg-err text-bg' : 'bg-warn-soft text-warn-ink',
					)}
				>
					{n}
				</span>
			)}
		</HrefLink>
	)
}

/** The platform menu: full in a list or Home, an icon strip inside a thing. */
function PlatformNav({ folded, running, onFind }: { folded: boolean; running: number; onFind: () => void }) {
	const current = useShellWorkspace()
	const ws = current?.id ?? ''
	const apps = useQuery({ ...projectsQuery(ws), enabled: !!current })
	const servers = useQuery({ ...serversQuery(ws), enabled: !!current })
	const alerts = useQuery({ ...alertCountQuery(ws), enabled: !!current })
	const assistant = useOptionalAssistant()
	const counts: Record<string, { n?: number; tone?: 'brand' | 'err' }> = {
		projects: { n: apps.data?.length },
		deployments: { n: running, tone: 'brand' },
		servers: { n: servers.data?.length },
		alerts: { n: alerts.data?.open, tone: 'err' },
	}
	return (
		<nav
			aria-label="Stackstead"
			className={cn(
				'flex h-full flex-col overflow-hidden bg-side pt-3 pb-2.5 whitespace-nowrap',
				folded ? 'w-14 px-2' : 'w-62 px-2.5',
			)}
		>
			<WorkspaceSwitcher current={current} folded={folded} />
			{current && (
				<>
					<button
						type="button"
						className="flex h-8.5 w-full items-center gap-2 rounded-lg bg-bg px-2.5 text-left text-ink-3 ring-1 ring-line transition-colors ring-inset hover:text-ink hover:ring-line-strong"
						title={folded ? 'Find anything' : undefined}
						onClick={onFind}
					>
						<SearchIcon className="size-4 shrink-0" />
						<span className={cn('flex-1 text-ui', folded && 'sr-only')}>Find anything</span>
						{!folded && <kbd className={KBD}>{shortcutLabel()}</kbd>}
					</button>
					<NewMenu folded={folded} />
					<div className="mt-1.5 flex min-h-0 flex-1 flex-col gap-px overflow-y-auto">
						{AREAS.map((g) => (
							<div key={g.group ?? 'top'} className="flex flex-col gap-px">
								{g.group && !folded && <div className={GROUP}>{g.group}</div>}
								{g.group && folded && <div className="mx-2 my-2 border-t" />}
								{g.items.map((a) => (
									<AreaLink
										key={a.id}
										area={a}
										ws={current.id}
										folded={folded}
										count={counts[a.id]?.n}
										tone={counts[a.id]?.tone}
									/>
								))}
							</div>
						))}
						{assistant && (
							<div className="flex flex-col gap-px">
								{!folded && <div className={GROUP}>Help</div>}
								{folded && <div className="mx-2 my-2 border-t" />}
								<button
									type="button"
									onClick={assistant.toggle}
									aria-pressed={assistant.open}
									className={NAV}
									title={folded ? 'Assistant' : undefined}
								>
									<SparklesIcon className={NAV_ICON} />
									<span className={cn('flex-1', folded && 'sr-only')}>Assistant</span>
									{!folded && waitingCount() === 0 && (
										<span
											className="ml-auto rounded-full px-1.5 text-tag text-ink-3"
											title="Waiting for your OK: coming soon"
										>
											0
										</span>
									)}
									{!folded && <kbd className={cn(KBD, 'ml-auto')}>{shortcutLabel().slice(0, -1)}J</kbd>}
								</button>
							</div>
						)}
					</div>
					<div className="mt-2 flex flex-col gap-0.5 border-t pt-2">
						<ControlLine ws={current.id} folded={folded} />
						<Link
							to="/$ws/settings"
							params={{ ws: current.id }}
							className={NAV}
							title={folded ? 'Settings' : undefined}
						>
							<Icon name="settings" className={NAV_ICON} />
							<span className={cn(folded && 'sr-only')}>Settings</span>
						</Link>
						<AccountMenu folded={folded} role={ROLE_LABEL[current.role]} />
					</div>
				</>
			)}
		</nav>
	)
}

function TopBar({
	onMenu,
	running,
	inThing,
	menuOpen,
}: {
	onMenu: () => void
	running?: WorkspaceDeployment[]
	inThing: boolean
	menuOpen: boolean
}) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const current = useWorkspace()
	const { resolvedTheme, setTheme } = useTheme()
	const dark = resolvedTheme === 'dark'
	return (
		<header className="sticky top-0 z-20 flex h-13.5 shrink-0 items-center gap-2.5 border-b bg-bg/85 px-3 backdrop-blur md:px-6">
			<button
				type="button"
				onClick={onMenu}
				aria-label="Open the menu"
				aria-expanded={menuOpen}
				aria-controls="sidebar"
				className={cn(
					'-ml-1 grid size-8 place-items-center rounded-lg text-ink-3 hover:bg-sunken hover:text-ink',
					!inThing && 'lg:hidden',
				)}
			>
				<PanelLeftIcon className="size-4" />
			</button>
			<nav aria-label="You are here" className="flex min-w-0 items-center gap-1.5 text-ui">
				<Crumbs ws={current} path={path} />
			</nav>
			<span className="flex-1" />
			{current && running && running.length > 0 && (
				<HrefLink
					href={
						running.length === 1
							? `/${current.id}/apps/${running[0].projectId}/deployments`
							: `/${current.id}/deployments`
					}
					className="inline-flex h-7 items-center gap-1.75 rounded-full bg-brand-soft px-2.75 text-note font-medium whitespace-nowrap text-brand max-md:hidden"
				>
					<Dot tone="run" />
					{running.length === 1 ? `${running[0].projectName} deploying` : `${running.length} deploying`}
				</HrefLink>
			)}
			{current && <BellLink ws={current.id} />}
			<button
				type="button"
				onClick={() => setTheme(dark ? 'light' : 'dark')}
				aria-label={dark ? 'Use light colours' : 'Use dark colours'}
				title={dark ? 'Light colours' : 'Dark colours'}
				className="grid size-8 place-items-center rounded-lg text-ink-2 hover:bg-sunken hover:text-ink"
			>
				{dark ? <SunIcon className="size-4" /> : <MoonIcon className="size-4" />}
			</button>
			{current && <AssistantButton />}
			{running && running.length > 0 && (
				<span aria-hidden className="progress-indeterminate absolute inset-x-0 -bottom-px h-0.5 text-brand" />
			)}
		</header>
	)
}

/** Opens and closes the assistant dock (also Ctrl J, Cmd J on a Mac). */
function AssistantButton() {
	const a = useOptionalAssistant()
	if (!a) return null
	return (
		<button
			type="button"
			onClick={a.toggle}
			aria-pressed={a.open}
			title={`Ask the assistant (${shortcutLabel().slice(0, -1)}J)`}
			className="inline-flex h-8 items-center gap-1.5 rounded-lg px-2.5 text-ui font-medium text-brand ring-1 ring-line ring-inset hover:bg-brand-soft aria-pressed:bg-brand-soft"
		>
			<SparklesIcon className="size-4" />
			<span className="hidden sm:inline">Assistant</span>
		</button>
	)
}

/** Ctrl J (Cmd J on a Mac) opens and closes the dock on every page. */
function AssistantKey() {
	const a = useOptionalAssistant()
	const toggle = a?.toggle
	useEffect(() => {
		if (!toggle) return
		const onKey = (e: globalThis.KeyboardEvent) => {
			if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'j') {
				e.preventDefault()
				toggle()
			}
		}
		window.addEventListener('keydown', onKey)
		return () => window.removeEventListener('keydown', onKey)
	}, [toggle])
	return null
}

/** The signed-in frame around every dashboard page. */
export function Shell({ children }: { children: ReactNode }) {
	const ws = useWorkspace()
	if (!ws) return <Frame>{children}</Frame>
	return (
		<AssistantProvider ws={ws.id}>
			<AssistantKey />
			<Frame>{children}</Frame>
		</AssistantProvider>
	)
}

function Frame({ children }: { children: ReactNode }) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const ws = useWorkspace()
	const [open, setOpen] = useState(false)
	const running = useQuery({ ...workspaceDeploymentsQuery(ws?.id ?? '', 'status=running'), enabled: !!ws })
	const [finding, setFinding] = useState(false)
	// Escape closes the menu that slid in; opening it puts the keyboard in it.
	useEffect(() => {
		if (!open) return
		// The menu becomes visible on the next frame; focus can only land once it is.
		const t = window.setTimeout(
			() => document.querySelector<HTMLElement>('#sidebar a, #sidebar button')?.focus(),
			30,
		)
		const onKey = (e: globalThis.KeyboardEvent) => e.key === 'Escape' && setOpen(false)
		window.addEventListener('keydown', onKey)
		return () => {
			window.clearTimeout(t)
			window.removeEventListener('keydown', onKey)
		}
	}, [open])
	// A new page closes the menu that slid in over the last one.
	// biome-ignore lint/correctness/useExhaustiveDependencies: closing on every change of page is the point.
	useEffect(() => setOpen(false), [path])
	// Ctrl K (Cmd K on a Mac) opens Find anything on every page.
	useEffect(() => {
		const onKey = (e: globalThis.KeyboardEvent) => {
			if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k' && ws) {
				e.preventDefault()
				setFinding((f) => !f)
			}
		}
		window.addEventListener('keydown', onKey)
		return () => window.removeEventListener('keydown', onKey)
	}, [ws])
	return (
		<div className="flex h-svh overflow-hidden bg-bg">
			{open && (
				<button
					type="button"
					aria-label="Close the menu"
					onClick={() => setOpen(false)}
					className="fixed inset-0 z-40 bg-scrim lg:hidden"
				/>
			)}
			<aside
				id="sidebar"
				aria-label="Sidebar"
				data-open={open}
				className="fixed inset-y-0 left-0 z-50 flex h-svh shrink-0 -translate-x-full border-r bg-side shadow-pop transition-all duration-200 data-open:translate-x-0 max-lg:invisible max-lg:data-open:visible lg:sticky lg:top-0 lg:translate-x-0 lg:shadow-none"
			>
				<PlatformNav folded={false} running={running.data?.length ?? 0} onFind={() => setFinding(true)} />
			</aside>
			<div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
				<TopBar onMenu={() => setOpen((o) => !o)} running={running.data} inThing={false} menuOpen={open} />
				<div className="flex min-h-0 min-w-0 flex-1">
					{/* The page area scrolls, not the window: the scroll bar sits beside the dock (v6 app.css .scroll). */}
					<main className="min-h-0 min-w-0 flex-1 overflow-y-auto">
						<div className="mx-auto w-full max-w-270 px-4 pt-2.5 pb-30 md:px-10 md:pt-6">{children}</div>
					</main>
				</div>
				{ws && <SearchDialog open={finding} onOpenChange={setFinding} />}
				{ws && <ChangesBar ws={ws.id} path={path} />}
			</div>
			{/* The dock is the full height of the screen beside the page; the top bar narrows to meet it (v6 .aipanel). */}
			{ws && <Dock ws={ws.id} />}
		</div>
	)
}
