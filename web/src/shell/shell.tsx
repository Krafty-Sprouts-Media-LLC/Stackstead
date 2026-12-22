// The app's frame. The sidebar is V7's (redesign/v7 views/side7.js, approved
// 2026-11-30): the workspace; Find and New in one row; Home, Deployments and
// Alerts; your apps and your servers listed (side-lists.tsx), the control server
// first; the workspace's Backups, Addresses and Activity; you and a Settings
// gear at its foot. The top bar is v6's (redesign/v6 app.js chrome()): where you
// are, what is deploying, the bell, light or dark, and the assistant, which has
// no sidebar row (the top bar and Ctrl J keep it). Every page lists its own
// sections, so there is no second menu. The page is V7's width (up to 1720px).
// Below 1024 px the sidebar slides in over a veil.
// Only built areas show. Tokens only: src/test/drift.test.ts holds this file to it.
import { useQuery } from '@tanstack/react-query'
import { Link, useMatchRoute, useNavigate, useRouterState } from '@tanstack/react-router'
import { type ReactNode, useEffect, useState } from 'react'
import { alertCountQuery } from '@/api/alerts'
import { projectsQuery, type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import { Dock } from '@/assistant/Dock'
import { AssistantProvider, useOptionalAssistant } from '@/assistant/useAssistant'
import { useMe } from '@/auth/session'
import { PRODUCT_NAME } from '@/brand'
import { Dot } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useTheme } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { runningWords } from '@/lib/version'
import { defaultWorkspace, type MyWorkspace, useWorkspace } from '@/workspace'
import { AccountMenu } from './account-menu'
import { ChangesBar } from './ChangesBar'
import { type Area, pageLabel, TOP_AREAS, WORKSPACE_AREAS } from './nav'
import { NewMenu } from './new-menu'
import { SearchDialog, shortcutLabel } from './search/SearchDialog'
import { AppList, ServerList } from './side-lists'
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

const TILE = 'grid size-7.5 shrink-0 place-items-center rounded-lg bg-ink text-xs font-semibold text-surface'

/** Stackstead's mark (redesign/v7 app.js LOGO): three lines and a dot. */
function BrandMark() {
	return (
		<svg
			viewBox="0 0 24 24"
			fill="none"
			stroke="currentColor"
			strokeWidth="2.2"
			strokeLinecap="round"
			className="size-4.5"
			aria-hidden="true"
		>
			<path d="M5 7.5h14" />
			<path d="M5 12h14" opacity=".72" />
			<path d="M5 16.5h8" opacity=".45" />
			<circle cx="18" cy="16.5" r="1.6" fill="currentColor" stroke="none" />
		</svg>
	)
}

/** The workspace button: every workspace this person belongs to, and nothing else. */
function WorkspaceSwitcher({ current, folded }: { current?: MyWorkspace; folded: boolean }) {
	const me = useMe()
	const navigate = useNavigate()
	const list = me.data?.workspaces ?? []
	if (!current)
		return (
			<Link to="/" className="flex h-11 items-center gap-2.5 px-1">
				<span className={TILE}>
					<Glyph name="layers" className="size-4" />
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
						data-v7="s7ws"
						className="flex w-full items-center gap-2.5 rounded-10 px-2 py-1.5 text-left transition-bg hover:bg-fill-2"
					/>
				}
			>
				<span
					data-v7="logo"
					className="block size-7.5 shrink-0 items-center rounded-lg bg-ink text-xs leading-side text-ink-3"
				>
					<BrandMark />
				</span>
				{!folded && (
					<span className="block min-w-0 flex-1 text-left text-xs leading-side text-ink-3">
						<b
							data-v7="ws-name"
							className="block text-ui leading-ws font-semibold tracking-h2"
							title={current.name}
						>
							{current.name}
						</b>
						<span data-v7="ws-sub" className="block text-xs leading-side text-ink-3">
							{PRODUCT_NAME}, self-hosted
						</span>
					</span>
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
							{w.id === current.id && <Glyph name="check" />}
						</DropdownMenuItem>
					))}
				</DropdownMenuGroup>
				{me.data?.user.instanceAdmin && (
					<>
						<DropdownMenuSeparator />
						<DropdownMenuItem
							onClick={() => navigate({ href: `/${current.id}/control/settings?sec=workspaces` })}
						>
							<Glyph name="plus" />
							New workspace
							<span className="ml-auto rounded-md bg-sunken px-1.5 text-tag text-ink-2">Instance</span>
						</DropdownMenuItem>
					</>
				)}
			</DropdownMenuContent>
		</DropdownMenu>
	)
}

// V7 .nav a (redesign/v7 app.css): 32px high in the V7 sidebar (.s7nav > a), 9px corners, the current one lifted.
const NAV =
	'group flex h-8 w-full items-center gap-2.5 rounded-lg px-2.5 font-medium text-ink-2 transition-nav hover:bg-fill-2 hover:text-ink current:bg-surface current:text-ink current:shadow-on'
const NAV_ICON =
	'size-4.5 shrink-0 text-ink-3 transition-colors group-hover:text-ink group-current:text-brand'
const GROUP = 'px-2.5 pt-2.5 pb-0.75 text-tag font-medium text-ink-3'
// V7 .kbd: 500 11px/1 mono, 3px 5px, 5px corners, a line under it.
const KBD =
	'rounded-5 bg-fill px-1.25 py-0.75 font-mono text-mini leading-none font-medium whitespace-nowrap text-ink-3 shadow-kbd'

/** A count beside a menu entry: plain, or a pill for something live (brand) or wrong (err). */
function Count({ n, tone }: { n?: number; tone?: 'brand' | 'err' | 'warn' }) {
	if (n == null || n <= 0) return null
	return (
		<span
			data-v7={tone ? `count-${tone}` : 'count'}
			className={cn(
				'ml-auto font-medium text-ink-3 tabular-nums',
				tone ? 'grid h-4.5 min-w-4.5 place-items-center rounded-pill px-1.25 text-mini' : 'text-xs',
				tone === 'brand' && 'bg-brand text-brand-ink',
				tone === 'err' && 'bg-err-ink text-brand-ink',
				tone === 'warn' && 'bg-warn-ink text-brand-ink',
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
}: {
	area: Area
	ws: string
	count?: number
	tone?: 'brand' | 'err' | 'warn'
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
			data-v7={here ? 'nav-on' : 'nav-a'}
			aria-current={here ? 'page' : undefined}
		>
			<Glyph name={area.icon} className={NAV_ICON} />
			<span>{area.label}</span>
			<Count n={count} tone={tone} />
		</Link>
	)
}

/**
 * Where you are (v6 app.js crumbs()): "Apps › Telema", "Servers › control-01", "Control server",
 * else the page's own name. The app's name comes from the workspace's apps list; the address may
 * carry its id or its slug (#1052).
 */
function Crumbs({ ws, path }: { ws?: MyWorkspace; path: string }) {
	const apps = useQuery({ ...projectsQuery(ws?.id ?? ''), enabled: !!ws })
	if (!ws)
		return (
			<b className="truncate font-medium">
				{path === '/' ? 'Home' : path === '/github' ? 'Back from GitHub' : 'Not found'}
			</b>
		)
	const [, , area, id] = path.split('/')
	const base = `/${ws.id}`
	const trail: { label: string; href?: string }[] =
		area === 'apps' && id && id !== 'new'
			? [
					{ label: 'Apps', href: `${base}/apps` },
					{
						label: apps.data
							? (apps.data.find((p) => p.slug === id || p.id === id)?.name ?? 'Not found')
							: '',
					},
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
					{i > 0 && <Glyph name="right" className="size-3.25 shrink-0 text-ink-3" aria-hidden />}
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
			aria-label={n === 0 ? 'Alerts' : `Alerts, ${n} open`}
			className="relative grid size-8 place-items-center rounded-lg text-ink-2 hover:bg-sunken"
		>
			<Glyph name="bell" className="size-4" />
			{n > 0 && (
				<span
					aria-hidden
					className={cn(
						'absolute -top-0.5 -right-0.5 grid h-4 min-w-4 place-items-center rounded-full px-1 text-tag font-semibold',
						outage ? 'bg-err-ink text-surface' : 'bg-warn-soft text-warn-ink',
					)}
				>
					{n}
				</span>
			)}
		</HrefLink>
	)
}

/** The sidebar's contents, V7 (redesign/v7 views/side7.js). */
function PlatformNav({ running, onFind }: { running: number; onFind: () => void }) {
	const current = useShellWorkspace()
	const ws = current?.id ?? ''
	const alerts = useQuery({ ...alertCountQuery(ws), enabled: !!current })
	const path = useRouterState({ select: (s) => s.location.pathname })
	const counts: Record<string, { n?: number; tone?: 'brand' | 'err' | 'warn' }> = {
		deployments: { n: running, tone: 'brand' },
		// Red only while an outage is open, as the bell: a backup problem alone is amber (#1637).
		alerts: { n: alerts.data?.open, tone: (alerts.data?.outage ?? 0) > 0 ? 'err' : 'warn' },
	}
	return (
		<nav
			aria-label="Stackstead"
			data-v7="side"
			className="flex h-full min-h-0 w-62 flex-col border-r border-line bg-side px-2.5 pt-3 pb-2.5"
		>
			<WorkspaceSwitcher current={current} folded={false} />
			{current && (
				<>
					<div data-v7="s7top" className="mt-2 flex gap-1.5">
						<button
							type="button"
							data-v7="find"
							aria-label="Find anything"
							className="flex h-8.5 w-full min-w-0 flex-1 items-center gap-2 rounded-lg bg-surface px-2.5 text-ink-3 shadow-line transition-find hover:text-ink hover:shadow-edge"
							onClick={onFind}
						>
							<Glyph name="search" className="size-3.75 shrink-0" strokeWidth={1.75} />
							<span className="flex-1 text-left text-ui">Find</span>
							<kbd data-v7="kbd" className={KBD}>
								{shortcutLabel()}
							</kbd>
						</button>
						<NewMenu />
					</div>
					<div data-v7="s7nav" className="mt-3 flex-1 overflow-y-auto scroll-thin">
						{TOP_AREAS.map((a) => (
							<AreaLink
								key={a.id}
								area={a}
								ws={current.id}
								count={counts[a.id]?.n}
								tone={counts[a.id]?.tone}
							/>
						))}
						<AppList ws={current.id} />
						<ServerList ws={current.id} />
						<div className={GROUP}>Workspace</div>
						{WORKSPACE_AREAS.map((a) => (
							<AreaLink key={a.id} area={a} ws={current.id} />
						))}
					</div>
					<div
						data-v7="s7foot"
						className="mt-2 flex items-center gap-2.5 border-t border-line pt-2.5 pr-1.5 pb-0.5 pl-2.5"
					>
						<div className="min-w-0 flex-1">
							<AccountMenu role={ROLE_LABEL[current.role]} />
						</div>
						<Link
							to="/$ws/settings"
							params={{ ws: current.id }}
							aria-label="Settings"
							title="Settings"
							aria-current={path.startsWith(`/${current.id}/settings`) ? 'page' : undefined}
							className="grid size-8 shrink-0 place-items-center rounded-lg text-ink-3 hover:bg-fill-2 hover:text-ink current:bg-surface current:text-brand current:ring-1 current:ring-line"
						>
							<Glyph name="gear" className="size-4" />
						</Link>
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
		<header
			data-v7="top"
			className="relative flex h-13.5 shrink-0 items-center gap-2.5 border-b border-line px-6"
		>
			<button
				type="button"
				onClick={onMenu}
				aria-label="Open the menu"
				aria-expanded={menuOpen}
				aria-controls="sidebar"
				className={cn(
					'-ml-1 grid size-8 place-items-center rounded-lg text-ink-3 hover:bg-sunken hover:text-ink',
					!inThing && 'side:hidden',
				)}
			>
				<Glyph name="menu" className="size-4" />
			</button>
			<nav aria-label="You are here" data-v7="crumbs" className="flex min-w-0 items-center gap-1.5 text-ui">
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
					data-v7="livepill"
					className="inline-flex h-7 items-center gap-1.75 rounded-pill bg-brand-soft px-2.75 text-note font-medium whitespace-nowrap text-brand max-md:hidden"
				>
					<Dot tone="run" />
					{running.length === 1 ? runningWords(running[0]) : `${running.length} deploying`}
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
				{dark ? <Glyph name="sun" className="size-4" /> : <Glyph name="moon" className="size-4" />}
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
			className="inline-flex h-8 items-center gap-1.5 rounded-lg px-2.5 text-ui font-medium text-brand shadow-line hover:bg-brand-soft aria-pressed:bg-brand-soft"
		>
			<Glyph name="sparkle" className="size-4" />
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
					className="fixed inset-0 z-40 bg-scrim side:hidden"
				/>
			)}
			<aside
				id="sidebar"
				aria-label="Sidebar"
				data-open={open}
				className="fixed inset-y-0 left-0 z-50 flex h-svh shrink-0 -translate-x-full bg-side shadow-pop transition-all duration-200 data-open:translate-x-0 max-side:invisible max-side:data-open:visible side:sticky side:top-0 side:translate-x-0 side:shadow-none"
			>
				<PlatformNav running={running.data?.length ?? 0} onFind={() => setFinding(true)} />
			</aside>
			<div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
				<TopBar onMenu={() => setOpen((o) => !o)} running={running.data} inThing={false} menuOpen={open} />
				<div className="flex min-h-0 min-w-0 flex-1">
					{/* The page area scrolls, not the window: the scroll bar sits beside the dock (v6 app.css .scroll). */}
					<main className="min-h-0 min-w-0 flex-1 overflow-y-auto">
						<div
							data-v7="page"
							className="mx-auto w-full max-w-page px-4 pt-5.5 pb-30 page:px-page page:pt-8"
						>
							{children}
						</div>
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
