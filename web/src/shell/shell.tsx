// The app's frame, v10 (redesign/v10 navigation.js, navigation.css, workspace.js top8; the
// owner's #2046, step 2). The workspace menu is dark in both themes (workspace-menu.tsx). On an
// app's, a server's or the control server's page it folds to a strip of icons and the page's
// own column stands beside it (local-nav.tsx), listing the sections its tabs list. The top bar:
// the menu's button, the workspace (switch it, its settings, people and access), where you are,
// what is deploying, Search anything (Ctrl K), light or dark, the bell, and Ask AI (Ctrl J). Below
// 1001 px the menu slides in over a veil, the keyboard stays in it, and Escape closes it.
// Before v10 the frame was V7's (the v7 drawing views/side7.js); the pull request for #2046 step 2
// says where each of its entries went. Tokens only: src/test/drift.test.ts holds this file to it.
import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import {
	type PointerEvent as PointerEventOf,
	type ReactNode,
	useCallback,
	useEffect,
	useLayoutEffect,
	useRef,
	useState,
} from 'react'
import { alertCountQuery } from '@/api/alerts'
import { projectsQuery, type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import { controlInfoQuery } from '@/api/updates'
import { Dock } from '@/assistant/Dock'
import { AssistantProvider, useOptionalAssistant } from '@/assistant/useAssistant'
import { useMe } from '@/auth/session'
import { PRODUCT_NAME } from '@/brand'
import { Dot } from '@/components/dot'
import { FrameSectionsProvider } from '@/components/frame-sections'
import { Glyph } from '@/components/glyph'
import { WorkspaceLetters, WorkspaceLogo } from '@/components/icon-mark'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { usePageScroll } from '@/hooks/use-page-scroll'
import { useTheme } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { runningWords } from '@/lib/version'
import { serversQuery } from '@/routes/servers/queries'
import { defaultWorkspace, type MyWorkspace, useWorkspace } from '@/workspace'
import { ChangesBar } from './ChangesBar'
import { OpenFind } from './find'
import { LocalNav, localAt } from './local-nav'
import { NewVersion } from './NewVersion'
import { pageLabel } from './nav'
import { SearchDialog, shortcutLabel } from './search/SearchDialog'
import { HrefLink } from './thing-nav'
import { WorkspaceMenu } from './workspace-menu'

/** The workspace on screen: the one in the address, else the default (not-found pages). */
function useShellWorkspace(): MyWorkspace | undefined {
	const inUrl = useWorkspace()
	const me = useMe()
	return inUrl ?? (me.data ? defaultWorkspace(me.data) : undefined)
}

/** Whether the screen is narrower than the frame's 1001 px: the menu slides in over the page there. */
function useNarrow(): boolean {
	const query = '(max-width: 1000px)'
	const [narrow, setNarrow] = useState(() => !!window.matchMedia?.(query).matches)
	useEffect(() => {
		const m = window.matchMedia?.(query)
		if (!m?.addEventListener) return
		const on = () => setNarrow(m.matches)
		m.addEventListener('change', on)
		return () => m.removeEventListener('change', on)
	}, [])
	return narrow
}

// redesign/v10 workspace.css .tool8: 32 by 34, 8px corners.
const TOOL =
	'relative flex min-h-8.5 w-8 shrink-0 items-center justify-center gap-2.25 rounded-8 text-more font-nav-on text-ink-2 transition-colors hover:bg-fill hover:text-ink'

/**
 * The workspace in the top bar (redesign/v10 top8 .org8): its mark and name. It opens every
 * workspace this person belongs to, New workspace for instance admins, and the workspace's
 * Settings and People and access.
 */
function WorkspaceSwitcher({ current }: { current?: MyWorkspace }) {
	const me = useMe()
	const navigate = useNavigate()
	const list = me.data?.workspaces ?? []
	if (!current)
		return (
			<Link
				to="/"
				className="flex h-8.5 min-w-0 items-center gap-2.25 rounded-8 text-more font-nav-on text-ink"
			>
				<span className="grid size-6.75 shrink-0 place-items-center rounded-7 bg-rail-on text-rail-bright">
					<Glyph name="layers" className="size-4" />
				</span>
				<span className="truncate">{PRODUCT_NAME}</span>
			</Link>
		)
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<button
						type="button"
						aria-label={`Workspace: ${current.name}. Switch workspace`}
						data-match="org"
						className="flex min-h-8.5 max-w-full min-w-0 shrink items-center justify-center gap-2.25 max-page:gap-1.5 rounded-8 text-center text-more font-nav-on text-ink transition-colors hover:bg-fill"
					/>
				}
			>
				<WorkspaceLogo name={current.name} className="size-6.75 rounded-7" />
				<span data-match="ws-name" className="min-w-0 truncate max-page:max-w-41" title={current.name}>
					{current.name}
				</span>
				<Glyph name="expand" className="size-3.75 shrink-0 text-ink-3" />
			</DropdownMenuTrigger>
			<DropdownMenuContent align="start" className="min-w-60">
				<DropdownMenuGroup>
					<DropdownMenuLabel>Workspaces</DropdownMenuLabel>
					{list.map((w) => (
						<DropdownMenuItem key={w.id} onClick={() => navigate({ to: '/$ws', params: { ws: w.id } })}>
							{w.id === current.id ? (
								<WorkspaceLogo name={w.name} className="size-5 rounded-5" />
							) : (
								<WorkspaceLetters name={w.name} className="size-5 rounded-5" />
							)}
							<span className="flex-1 truncate">{w.name}</span>
							{w.id === current.id && <Glyph name="check" />}
						</DropdownMenuItem>
					))}
				</DropdownMenuGroup>
				{me.data?.user.instanceAdmin && (
					<DropdownMenuItem
						onClick={() => navigate({ href: `/${current.id}/control/settings?sec=workspaces` })}
					>
						<Glyph name="plus" />
						New workspace
						<span className="ml-auto rounded-md bg-sunken px-1.5 text-tag text-ink-2">Instance</span>
					</DropdownMenuItem>
				)}
				<DropdownMenuSeparator />
				<DropdownMenuItem onClick={() => navigate({ href: `/${current.id}/settings` })}>
					<Glyph name="gear" />
					Workspace settings
				</DropdownMenuItem>
				<DropdownMenuItem onClick={() => navigate({ href: `/${current.id}/settings/people` })}>
					<Glyph name="users" />
					People and access
				</DropdownMenuItem>
			</DropdownMenuContent>
		</DropdownMenu>
	)
}

/**
 * Where you are (redesign/v10 top8 .trail8): "Apps / Telema", "Servers / apps-01", "Servers /
 * control-01". A page that is one level deep has its own heading, so its name is said to the
 * screen reader only. The app's name comes from the workspace's apps list; the address may carry
 * its id or its slug (#1052); a server's, from its servers.
 */
function Crumbs({ ws, path }: { ws?: MyWorkspace; path: string }) {
	const apps = useQuery({ ...projectsQuery(ws?.id ?? ''), enabled: !!ws })
	const servers = useQuery({ ...serversQuery(ws?.id ?? ''), enabled: !!ws })
	const control = useQuery({ ...controlInfoQuery, enabled: !!ws && path.split('/')[2] === 'control' })
	if (!ws)
		return (
			<b className="sr-only">
				{path === '/' ? 'Home' : path === '/github' ? 'Back from GitHub' : 'Not found'}
			</b>
		)
	const [, , area, raw] = path.split('/')
	const id = raw ? decodeURIComponent(raw) : raw
	const base = `/${ws.id}`
	const serverName = id ? (servers.data?.find((s) => s.name === id || s.id === id)?.name ?? id) : ''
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
				? [{ label: 'Servers', href: `${base}/servers` }, { label: serverName }]
				: area === 'control'
					? [{ label: 'Servers', href: `${base}/servers` }, { label: control.data?.name ?? 'Control server' }]
					: area === 'backups' && id === 'restores'
						? [{ label: 'Backups', href: `${base}/backups` }, { label: 'Restore' }]
						: area === 'deployments' && id
							? [{ label: 'Deployments', href: `${base}/deployments` }, { label: 'Deployment' }]
							: area === 'new'
								? id === 'server'
									? [{ label: 'Servers', href: `${base}/servers` }, { label: 'Add a server' }]
									: [{ label: 'Apps', href: `${base}/apps` }, { label: 'Add an app' }]
								: [{ label: pageLabel(path) }]
	if (trail.length === 1) return <b className="sr-only">{trail[0].label}</b>
	return (
		<>
			{trail.map((c) => (
				<span
					key={c.href ?? c.label}
					// The page's own name gives way first, never the list it is in.
					className={cn('flex items-center gap-3', c.href ? 'shrink-0' : 'min-w-0')}
				>
					<span aria-hidden className="text-ink-3">
						/
					</span>
					{c.href ? (
						<HrefLink href={c.href} className="whitespace-nowrap text-ink-2 hover:text-ink">
							{c.label}
						</HrefLink>
					) : (
						<b className="truncate font-medium text-ink">{c.label}</b>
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
			className={TOOL}
		>
			<Glyph name="bell" className="size-4.5" />
			{n > 0 && (
				<span
					aria-hidden
					className={cn(
						'absolute -top-0.5 -right-0.5 grid h-4 min-w-4 place-items-center rounded-full px-1 text-tag font-semibold ring-2 ring-surface',
						outage ? 'bg-err-ink text-surface' : 'bg-warn-soft text-warn-ink',
					)}
				>
					{n}
				</span>
			)}
		</HrefLink>
	)
}

function TopBar({
	onMenu,
	running,
	menuOpen,
	onFind,
	current,
}: {
	onMenu: () => void
	running?: WorkspaceDeployment[]
	menuOpen: boolean
	onFind: () => void
	current?: MyWorkspace
}) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const inUrl = useWorkspace()
	const { resolvedTheme, setTheme } = useTheme()
	const dark = resolvedTheme === 'dark'
	return (
		<header
			data-match="top"
			className="relative z-20 flex h-16 shrink-0 items-center gap-3 border-b border-line bg-surface px-gutter tracking-body short:h-14.5 shorter:h-13.5 max-page:h-13.75 max-page:gap-0.75"
		>
			<button
				type="button"
				id="menu-button"
				data-match="tool"
				onClick={onMenu}
				aria-label="Menu"
				aria-expanded={menuOpen}
				aria-controls="sidebar"
				title="Show or hide the menu"
				className={cn(TOOL, '-ml-1.5')}
			>
				<Glyph name="sidebar" className="size-4.5" />
			</button>
			<span aria-hidden className="h-5 w-px shrink-0 bg-line-strong max-page:hidden" />
			<WorkspaceSwitcher current={current} />
			<nav
				aria-label="You are here"
				data-match="crumbs"
				className="flex min-w-0 items-center gap-3 text-more text-ink-2 max-page:hidden"
			>
				<Crumbs ws={inUrl} path={path} />
			</nav>
			<span className="min-w-0 flex-1" />
			{inUrl && running && running.length > 0 && (
				<HrefLink
					href={
						running.length === 1
							? `/${inUrl.id}/apps/${running[0].projectId}/deployments`
							: `/${inUrl.id}/deployments`
					}
					data-match="livepill"
					className="inline-flex h-7 shrink-0 items-center gap-1.75 rounded-pill bg-brand-soft px-2.75 text-note font-medium whitespace-nowrap text-brand max-bk:hidden"
				>
					<Dot tone="run" />
					{running.length === 1 ? runningWords(running[0]) : `${running.length} deploying`}
				</HrefLink>
			)}
			{inUrl && (
				<button
					type="button"
					data-match="search"
					onClick={onFind}
					className="flex min-h-8.5 w-68.5 min-w-8 shrink items-center justify-center gap-2.25 rounded-8 bg-bg pr-2 pl-3 text-note text-ink-3 shadow-line transition-colors hover:text-ink max-page:w-8 max-page:bg-transparent max-page:p-0 max-page:text-ink-2 max-page:shadow-off"
				>
					<Glyph name="search" className="size-3.75 shrink-0" />
					<span className="min-w-0 truncate text-left max-page:sr-only">Search anything...</span>
					<kbd
						data-match="kbd"
						className="ml-auto shrink-0 rounded-4 border border-line bg-surface px-1.25 py-0.5 font-sans text-kbd-s leading-font font-medium text-ink-3 max-page:hidden"
					>
						{shortcutLabel()}
					</kbd>
				</button>
			)}
			<button
				type="button"
				onClick={() => setTheme(dark ? 'light' : 'dark')}
				aria-label={dark ? 'Use light colours' : 'Use dark colours'}
				title={dark ? 'Light colours' : 'Dark colours'}
				className={TOOL}
			>
				{dark ? <Glyph name="sun" className="size-4.5" /> : <Glyph name="moon" className="size-4.5" />}
			</button>
			{inUrl && <BellLink ws={inUrl.id} />}
			{inUrl && <AssistantButton />}
			{running && running.length > 0 && (
				<span aria-hidden className="progress-indeterminate absolute inset-x-0 -bottom-px h-0.5 text-brand" />
			)}
		</header>
	)
}

/** Opens and closes the assistant dock (also Ctrl J, Cmd J on a Mac): v10's Ask AI. */
function AssistantButton() {
	const a = useOptionalAssistant()
	if (!a) return null
	return (
		<button
			type="button"
			onClick={a.toggle}
			aria-pressed={a.open}
			title={`Ask the assistant (${shortcutLabel().slice(0, -1)}J)`}
			data-match="ask"
			className="inline-flex min-h-8.5 shrink-0 items-center justify-center gap-1.75 rounded-8 bg-brand-soft px-3 text-more font-nav-on text-brand transition-colors hover:bg-brand hover:text-brand-ink aria-pressed:bg-brand aria-pressed:text-brand-ink max-page:w-8 max-page:bg-transparent max-page:px-0"
		>
			<Glyph name="sparkle" className="size-4" />
			<span className="max-page:sr-only">Ask AI</span>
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
	if (!ws)
		return (
			<FrameSectionsProvider>
				<Frame>{children}</Frame>
			</FrameSectionsProvider>
		)
	return (
		<AssistantProvider ws={ws.id}>
			<AssistantKey />
			<FrameSectionsProvider>
				<Frame>{children}</Frame>
			</FrameSectionsProvider>
		</AssistantProvider>
	)
}

/** The controls a menu may hold, in order, that are on screen. */
function focusables(root: HTMLElement | null): HTMLElement[] {
	const all = root ? [...root.querySelectorAll<HTMLElement>('a[href], button:not([disabled])')] : []
	const seen = all.filter((el) => el.getClientRects().length > 0)
	// A page that lays nothing out (a test's) has no boxes at all: every control counts then.
	return seen.length > 0 ? seen : all
}

const FOLD_KEY = 'stackstead.menu.folded'

/** Whether the menu was left folded in this browser. */
function savedFold(): boolean {
	try {
		return localStorage.getItem(FOLD_KEY) === '1'
	} catch {
		return false
	}
}

function saveFold(folded: boolean) {
	try {
		if (folded) localStorage.setItem(FOLD_KEY, '1')
		else localStorage.removeItem(FOLD_KEY)
	} catch {
		// A browser that keeps nothing opens the menu again on the next visit.
	}
}

/** How long the mouse rests on the strip before it opens (redesign/v10-refresh navigation.css .compact82:hover). */
const REST_MS = 280
/** Moving sideways faster than this, in pixels between two events, is crossing the strip, not resting on it. */
const CROSSING = 3

/**
 * Whether the mouse has settled on the strip. The strip lies beside the page's own menu, so crossing
 * it on the way there must not open it over what the person is pointing at (#2122); nor may a page
 * that changes under a still mouse. It closes when the mouse leaves, but not while a menu opened
 * from it is still open.
 */
function useRest(on: boolean) {
	const [rested, setRestedState] = useState(false)
	const timer = useRef<number | undefined>(undefined)
	const setRested = useCallback((v: boolean) => {
		window.clearTimeout(timer.current)
		timer.current = undefined
		setRestedState(v)
	}, [])
	useEffect(() => {
		if (!on) setRested(false)
		return () => window.clearTimeout(timer.current)
	}, [on, setRested])
	// Before the open menu is painted, so a mouse that leaves at once is seen leaving.
	useLayoutEffect(() => {
		if (!rested) return
		const look = (e: PointerEvent) => {
			const strip = document.querySelector('[data-match="side"]')
			if (strip?.contains(e.target as Node) || strip?.querySelector('[aria-expanded="true"]')) return
			setRested(false)
		}
		document.addEventListener('pointermove', look)
		return () => document.removeEventListener('pointermove', look)
	}, [rested, setRested])
	const rest = {
		onPointerMove: (e: PointerEventOf<HTMLElement>) => {
			if (!on || rested || e.pointerType === 'touch') return
			// A menu opened from the strip is drawn elsewhere, but its events come through here too.
			if (!e.currentTarget.contains(e.target as Node)) return
			// The browser sends a move with no movement when the page changes under the mouse.
			if (!e.movementX && !e.movementY) return
			if (timer.current !== undefined && Math.abs(e.movementX) <= CROSSING) return
			window.clearTimeout(timer.current)
			timer.current = window.setTimeout(() => setRested(true), REST_MS)
		},
		onPointerLeave: (e: PointerEventOf<HTMLElement>) => {
			if (rested && e.currentTarget.querySelector('[aria-expanded="true"]')) return
			setRested(false)
		},
	}
	return [rested, setRested, rest] as const
}

function Frame({ children }: { children: ReactNode }) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const main = useRef<HTMLElement>(null)
	usePageScroll(main)
	// Settings opens its groups by the address's search part (?sec=), on the same path.
	const search = useRouterState({ select: (s) => s.location.searchStr })
	const ws = useWorkspace()
	const shown = useShellWorkspace()
	const narrow = useNarrow()
	const running = useQuery({ ...workspaceDeploymentsQuery(ws?.id ?? '', 'status=running'), enabled: !!ws })
	const [finding, setFinding] = useState(false)
	const find = useCallback(() => setFinding(true), [])
	// On a phone: the menu slid in. On a wide screen: the workspace pages' menu folded to its strip,
	// or, on an app's or server's page, the strip opened over the page by its button.
	const [open, setOpen] = useState(false)
	const [folded, setFolded] = useState(savedFold)
	const [held, setHeld] = useState(false)
	// The strip also opens while the keyboard is in it, and when the mouse settles on it.
	const [focusIn, setFocusIn] = useState(false)
	const side = useRef<HTMLElement>(null)
	const me = useMe()
	// The control server's page is for instance admins (#1742): nobody else gets its column.
	const at = ws ? localAt(path) : undefined
	const local = at?.kind === 'control' && !me.data?.user.instanceAdmin ? undefined : at
	const compact = narrow ? !!local : !!local || folded
	const [rested, setRested, rest] = useRest(compact && !narrow)
	const wide = compact && !narrow && (held || focusIn || rested)
	const menuOpen = narrow ? open : local ? wide : !folded
	const close = useCallback(
		(focusButton: boolean) => {
			setOpen(false)
			setHeld(false)
			setFocusIn(false)
			setRested(false)
			if (focusButton) document.getElementById('menu-button')?.focus()
		},
		[setRested],
	)
	const onMenu = () => {
		if (narrow) setOpen((o) => !o)
		else if (local) setHeld((h) => !h)
		else {
			saveFold(!folded)
			setFolded(!folded)
		}
	}
	// Opening the menu on a phone puts the keyboard in it; Escape closes it and gives the keyboard
	// back to its button; Tab goes round inside it while it is open (redesign/v10 navigation.js).
	useEffect(() => {
		if (!open && !held && !focusIn && !rested) return
		const t = open ? window.setTimeout(() => focusables(side.current)[0]?.focus(), 30) : undefined
		const onKey = (e: globalThis.KeyboardEvent) => {
			if (e.key === 'Escape') {
				// A dialog or menu inside handles its own Escape first.
				if (document.querySelector('[role="dialog"], [role="menu"]')) return
				close(true)
			}
			if (e.key !== 'Tab' || !open) return
			const all = focusables(side.current)
			if (all.length === 0) return
			const end = e.shiftKey ? all[0] : all[all.length - 1]
			if (document.activeElement === end) {
				e.preventDefault()
				;(e.shiftKey ? all[all.length - 1] : all[0]).focus()
			}
		}
		// The strip held open closes when you press anywhere else (redesign/v10 pointerdown).
		const onDown = (e: PointerEvent) => {
			if (!held) return
			const t = e.target as Node
			if (side.current?.contains(t) || document.getElementById('menu-button')?.contains(t)) return
			setHeld(false)
		}
		window.addEventListener('keydown', onKey, true)
		document.addEventListener('pointerdown', onDown)
		return () => {
			if (t) window.clearTimeout(t)
			window.removeEventListener('keydown', onKey, true)
			document.removeEventListener('pointerdown', onDown)
		}
	}, [open, held, focusIn, rested, close])
	// A new page closes the menu that slid in over the last one.
	// biome-ignore lint/correctness/useExhaustiveDependencies: closing on every change of page is the point.
	useEffect(() => {
		setOpen(false)
		setHeld(false)
		setRested(false)
	}, [path, search])
	// Ctrl K (Cmd K on a Mac) opens Search anything on every page.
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
		<div className="flex h-svh overflow-clip bg-bg">
			{open && (
				<button
					type="button"
					aria-label="Close the menu"
					tabIndex={-1}
					onClick={() => close(true)}
					className="fixed inset-0 z-40 bg-scrim side:hidden"
				/>
			)}
			<aside
				id="sidebar"
				ref={side}
				aria-label="Sidebar"
				data-open={open}
				onFocus={(e) => {
					let keyboard = true
					try {
						keyboard = (e.target as HTMLElement).matches(':focus-visible')
					} catch {}
					if (compact && keyboard && e.target.closest('[data-match="side"]')) setFocusIn(true)
				}}
				onBlur={(e) => {
					if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setFocusIn(false)
					else if (!(e.relatedTarget as HTMLElement | null)?.closest('[data-match="side"]')) setFocusIn(false)
				}}
				className={cn(
					'fixed inset-y-0 left-0 z-50 flex h-svh shrink-0 -translate-x-full shadow-pop transition-all duration-200 data-open:translate-x-0 max-side:invisible max-side:data-open:visible side:sticky side:top-0 side:translate-x-0 side:shadow-none',
					local ? 'w-71 max-side:w-84.5 max-side:max-w-phone-menu' : compact ? 'w-15.5' : 'w-58',
				)}
			>
				{/* Narrow, the menu slides over the page: this closes it, as pressing beside it does. */}
				{open && (
					<button
						type="button"
						aria-label="Close navigation"
						onClick={() => close(true)}
						className={cn(
							'absolute top-3 right-3.25 z-10 hidden size-7.5 place-items-center rounded-9 max-side:grid',
							local ? 'bg-fill text-ink-2' : 'bg-rail-hover text-rail-bright',
						)}
					>
						<Glyph name="x" size="sm" />
					</button>
				)}
				<WorkspaceMenu
					current={shown}
					running={running.data?.length ?? 0}
					compact={compact}
					wide={wide}
					rest={rest}
				/>
				{local && ws && <LocalNav ws={ws.id} local={local} />}
			</aside>
			<div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
				<TopBar onMenu={onMenu} running={running.data} menuOpen={menuOpen} onFind={find} current={shown} />
				<NewVersion path={path} />
				<div className="flex min-h-0 min-w-0 flex-1">
					{/* The page area scrolls, not the window: the scroll bar sits beside the dock (v6 app.css .scroll). */}
					<main ref={main} className="min-h-0 min-w-0 flex-1 overflow-y-auto">
						<div
							data-match="page"
							className="mx-auto w-full max-w-page px-4 pt-5.5 pb-30 page:px-page page:pt-8"
						>
							<OpenFind value={ws ? find : null}>{children}</OpenFind>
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
