// The app's frame, v6 (redesign/v6, app.js chrome() and app.css .side, .nav,
// .top): a sidebar with the workspace, "Find anything", "New", the platform
// menu in groups, and at its foot the control server, Settings and you; a top
// bar with where you are, what is deploying, the bell, light or dark, and the
// assistant. Inside a thing the menu folds to an icon strip (it opens on hover
// or with the bar's button) and the thing's sections take the sidebar, until
// that thing's v6 screen lands. Below 1024 px the sidebar slides in over a veil.
// Only built areas show. Tokens only: src/test/drift.test.ts holds this file to it.
import { useQuery } from '@tanstack/react-query'
import { Link, useMatchRoute, useNavigate, useRouterState } from '@tanstack/react-router'
import {
	CheckIcon,
	ChevronsUpDownIcon,
	LayersIcon,
	MoonIcon,
	PanelLeftIcon,
	PlusIcon,
	SearchIcon,
	SparklesIcon,
	SunIcon,
} from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'
import { alertCountQuery } from '@/api/alerts'
import { projectsQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { updatesQuery } from '@/api/updates'
import { Dock } from '@/assistant/Dock'
import { AssistantProvider, useOptionalAssistant } from '@/assistant/useAssistant'
import { useMe } from '@/auth/session'
import { PRODUCT_NAME } from '@/brand'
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
import { Dot } from '@/v6/dot'
import { defaultWorkspace, type MyWorkspace, useWorkspace } from '@/workspace'
import { AccountMenu } from './account-menu'
import { Bell } from './Bell'
import { AREAS, type Area, pageLabel } from './nav'
import { NewMenu } from './new-menu'
import { SearchDialog, shortcutLabel } from './search/SearchDialog'
import { HrefLink, ThingNav } from './thing-nav'
import { thingAt } from './things'

const initials = (name: string) =>
	name
		.split(/\s+/)
		.filter((w) => /^[\p{L}\p{N}]/u.test(w))
		.slice(0, 2)
		.map((w) => w[0].toUpperCase())
		.join('') || '?'

/** Whether the screen is wide enough for the sidebar to sit beside the page (1024 px, Tailwind's lg). */
function useWide(): boolean {
	const query = '(min-width: 1024px)'
	const get = () => (typeof window.matchMedia === 'function' ? window.matchMedia(query).matches : true)
	const [wide, setWide] = useState(get)
	useEffect(() => {
		if (typeof window.matchMedia !== 'function') return
		const m = window.matchMedia(query)
		const on = () => setWide(m.matches)
		m.addEventListener('change', on)
		return () => m.removeEventListener('change', on)
	}, [])
	return wide
}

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
						<DropdownMenuItem key={w.id} onClick={() => navigate({ to: '/w/$ws', params: { ws: w.id } })}>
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
						<DropdownMenuItem onClick={() => navigate({ href: `/w/${current.id}/settings/installation` })}>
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
		area.to === '/w/$ws'
			? path.replace(/\/$/, '') === `/w/${ws}`
			: Boolean(matchRoute({ to: area.to, params: { ws }, fuzzy: true }))
	return (
		<Link
			to={area.to}
			params={{ ws }}
			// The router marks a link current for every page under its route;
			// Home's route holds every workspace page, so Home matches exactly.
			activeOptions={{ exact: area.to === '/w/$ws' }}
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

/** The control server at the foot of the sidebar, for instance admins: healthy, or an update ready. */
function ControlLine({ ws, folded }: { ws: string; folded: boolean }) {
	const admin = !!useMe().data?.user.instanceAdmin
	const q = useQuery({ ...updatesQuery, enabled: admin })
	if (!admin || !q.data) return null
	const offer = q.data.offer?.version
	return (
		<HrefLink
			href={`/w/${ws}/settings/control`}
			className="flex items-center gap-2.5 rounded-lg px-2.5 py-1.75 hover:bg-fill-2"
			title={folded ? 'The control server' : undefined}
		>
			<Dot tone={offer ? 'run' : 'ok'} className="mx-1.25" />
			{!folded && (
				<span className="grid min-w-0 flex-1 leading-tight">
					<b className="text-ui font-medium">Control server</b>
					<span className="text-xs text-ink-3">
						{offer ? `Update ready, ${offer}` : `Healthy, ${q.data.running}`}
					</span>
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
									{!folded && <kbd className={cn(KBD, 'ml-auto')}>{shortcutLabel().slice(0, -1)}J</kbd>}
								</button>
							</div>
						)}
					</div>
					<div className="mt-2 flex flex-col gap-0.5 border-t pt-2">
						<ControlLine ws={current.id} folded={folded} />
						<Link
							to="/w/$ws/settings"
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
	running?: { id: string }[]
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
			<nav aria-label="Breadcrumb" className="flex min-w-0 items-center gap-1.5 text-ui">
				<b className="truncate font-medium">
					{current ? pageLabel(path) : path === '/' ? 'Home' : 'Page not found'}
				</b>
			</nav>
			<span className="flex-1" />
			{current && running && running.length > 0 && (
				<HrefLink
					href={
						running.length === 1
							? `/w/${current.id}/deployments/${running[0].id}`
							: `/w/${current.id}/deployments`
					}
					className="inline-flex h-7 items-center gap-1.75 rounded-full bg-brand-soft px-2.75 text-note font-medium whitespace-nowrap text-brand"
				>
					<Dot tone="run" />
					{`${running.length} deploying`}
				</HrefLink>
			)}
			{current && <Bell ws={current.id} />}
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
	// v6 pages list their sections on the page (Settings, and the tabs of a
	// server, a part and a database), so they open no second menu.
	const at = ws ? thingAt(path) : undefined
	const thing =
		at && (at.kind === 'settings' || at.kind === 'server' || at.kind === 'service' || at.kind === 'database')
			? undefined
			: at
	const [open, setOpen] = useState(false)
	const running = useQuery({ ...workspaceDeploymentsQuery(ws?.id ?? '', 'status=running'), enabled: !!ws })
	// Inside a thing the platform menu folds to icons; on a narrow screen it stays
	// folded even when the menu slides in, so it and the thing's sections fit.
	const wide = useWide()
	const folded = !!thing && (!open || !wide)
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
		<div className="flex min-h-svh bg-bg">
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
				onMouseLeave={() => thing && setOpen(false)}
			>
				{/* biome-ignore lint/a11y/noStaticElementInteractions: hovering only previews the menu; the bar's "Open the menu" button is the keyboard way. */}
				<div
					onMouseEnter={() => thing && setOpen(true)}
					className={cn(open && thing && 'lg:absolute lg:z-30 lg:h-full lg:border-r lg:shadow-pop')}
				>
					<PlatformNav folded={folded} running={running.data?.length ?? 0} onFind={() => setFinding(true)} />
				</div>
				{thing && (
					<div className={cn('w-58 bg-bg', open && 'lg:ml-14')}>
						<ThingNav kind={thing.kind} id={thing.id} />
					</div>
				)}
			</aside>
			<div className="flex min-w-0 flex-1 flex-col">
				<TopBar onMenu={() => setOpen((o) => !o)} running={running.data} inThing={!!thing} menuOpen={open} />
				<div className="flex min-w-0 flex-1">
					<main className="mx-auto w-full max-w-350 min-w-0 flex-1 px-4 pt-5.5 pb-10 md:px-7">
						{children}
					</main>
					{ws && <Dock ws={ws.id} />}
				</div>
				{ws && <SearchDialog open={finding} onOpenChange={setFinding} />}
			</div>
		</div>
	)
}
