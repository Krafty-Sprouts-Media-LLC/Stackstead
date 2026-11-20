// The app's frame, from the redesign (redesign/v3/shell.js and system.css):
// a left sidebar with the workspace, "Find anything", "New" and the platform
// menu; inside a thing the menu folds to an icon strip (it opens on hover or
// with the bar's button) and the thing's sections take the sidebar; a slim
// top bar says where you are and what is deploying. Only built areas show.
import { useQuery } from '@tanstack/react-query'
import { Link, useMatchRoute, useNavigate, useRouterState } from '@tanstack/react-router'
import {
	CheckIcon,
	ChevronsUpDownIcon,
	LayersIcon,
	PanelLeftIcon,
	PlusIcon,
	SearchIcon,
	SparklesIcon,
} from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'
import { workspaceDeploymentsQuery } from '@/api/apps'
import { Dock } from '@/assistant/Dock'
import { AssistantProvider, useOptionalAssistant } from '@/assistant/useAssistant'
import { useMe } from '@/auth/session'
import { PRODUCT_NAME } from '@/brand'
import { Tag } from '@/components/kit'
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
import { cn } from '@/lib/utils'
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

const ROLE_LABEL = { owner: 'Owner', admin: 'Admin', developer: 'Developer', viewer: 'Viewer' } as const

/** The workspace on screen: the one in the address, else the default (not-found pages). */
function useShellWorkspace(): MyWorkspace | undefined {
	const inUrl = useWorkspace()
	const me = useMe()
	return inUrl ?? (me.data ? defaultWorkspace(me.data) : undefined)
}

/** The workspace button: every workspace this person belongs to, and nothing else. */
function WorkspaceSwitcher({ current, folded }: { current?: MyWorkspace; folded: boolean }) {
	const me = useMe()
	const navigate = useNavigate()
	const list = me.data?.workspaces ?? []
	const tile =
		'grid size-8 shrink-0 place-items-center rounded-lg bg-ink text-[12px] font-semibold text-surface'
	if (!current)
		return (
			<Link to="/" className="flex h-11 items-center gap-2.5 px-1">
				<span className={tile}>
					<LayersIcon className="size-4" />
				</span>
				{!folded && <b className="truncate text-[13px] font-semibold">{PRODUCT_NAME}</b>}
			</Link>
		)
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<button
						type="button"
						aria-label={`Workspace: ${current.name}. Switch workspace`}
						className="flex h-11 w-full items-center gap-2.5 rounded-lg px-1 text-left hover:bg-sunken"
					/>
				}
			>
				<span className={tile}>{initials(current.name)}</span>
				{!folded && (
					<>
						<span className="grid min-w-0 flex-1 leading-tight">
							<b className="truncate text-[13px] font-semibold" title={current.name}>
								{current.name}
							</b>
							<span className="truncate text-[11.5px] text-ink-3">{ROLE_LABEL[current.role]}</span>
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
							<span className="grid size-5 place-items-center rounded bg-muted text-[9px] font-semibold">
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
							<Tag className="ml-auto">Instance</Tag>
						</DropdownMenuItem>
					</>
				)}
			</DropdownMenuContent>
		</DropdownMenu>
	)
}

const NAV =
	'relative flex h-[34px] shrink-0 items-center gap-[11px] rounded-lg px-[9px] text-[14px] font-medium text-ink-2 hover:bg-sunken hover:text-ink aria-[current=page]:bg-brand-soft aria-[current=page]:text-brand'

function AreaLink({ area, ws, count, folded }: { area: Area; ws: string; count?: number; folded: boolean }) {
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
			<Icon name={area.icon} className="size-[18px] shrink-0" />
			<span className={cn('flex-1', folded && 'sr-only')}>{area.label}</span>
			{count != null && count > 0 && (
				<span
					className={cn(
						'grid h-[18px] min-w-[18px] place-items-center rounded-full bg-run-soft px-[5px] text-[11px] font-semibold text-run-ink tabular-nums',
						folded && 'absolute top-0.5 right-0.5',
					)}
				>
					{count}
				</span>
			)}
		</Link>
	)
}

/** The platform menu: full in a list or Home, an icon strip inside a thing. */
function PlatformNav({ folded, running, onFind }: { folded: boolean; running: number; onFind: () => void }) {
	const current = useShellWorkspace()
	return (
		<nav
			aria-label="Stackstead"
			className={cn(
				'flex h-full flex-col gap-0.5 overflow-hidden bg-bg py-3 whitespace-nowrap',
				folded ? 'w-14 px-2' : 'w-[272px] px-2.5',
			)}
		>
			<WorkspaceSwitcher current={current} folded={folded} />
			{current && (
				<>
					<button
						type="button"
						className={cn(
							'mt-2 flex h-[34px] w-full items-center gap-[11px] rounded-lg border bg-surface px-2 text-left text-ink-3 hover:border-line-strong',
						)}
						title={folded ? 'Find anything' : undefined}
						onClick={onFind}
					>
						<SearchIcon className="size-[18px] shrink-0" />
						<span className={cn('flex-1', folded && 'sr-only')}>Find anything</span>
						{!folded && (
							<kbd className="rounded border bg-sunken px-1.5 text-[11px] text-ink-3">{shortcutLabel()}</kbd>
						)}
					</button>
					<NewMenu folded={folded} />
					<div className="flex min-h-0 flex-1 flex-col gap-px overflow-y-auto">
						{AREAS.map((g) => (
							<div key={g.group ?? 'top'} className="flex flex-col gap-px">
								{g.group && !folded && (
									<div className="mx-[9px] mt-3 mb-[3px] text-[12px] font-medium text-ink-3">{g.group}</div>
								)}
								{g.group && folded && <div className="mx-2 my-2 border-t" />}
								{g.items.map((a) => (
									<AreaLink
										key={a.id}
										area={a}
										ws={current.id}
										folded={folded}
										count={a.id === 'deployments' ? running : undefined}
									/>
								))}
							</div>
						))}
					</div>
					<div className="flex flex-col gap-0.5 border-t pt-1.5">
						<Link
							to="/w/$ws/settings"
							params={{ ws: current.id }}
							className={NAV}
							title={folded ? 'Settings' : undefined}
						>
							<Icon name="settings" className="size-[18px] shrink-0" />
							<span className={cn(folded && 'sr-only')}>Settings</span>
						</Link>
					</div>
				</>
			)}
		</nav>
	)
}

function TopBar({
	onMenu,
	folded,
	running,
}: {
	onMenu: () => void
	folded: boolean
	running?: { id: string }[]
}) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const current = useWorkspace()
	return (
		<header className="sticky top-0 z-20 flex h-[52px] shrink-0 items-center gap-2 border-b bg-bg/80 px-4 backdrop-blur md:px-7">
			{folded && (
				<button
					type="button"
					onClick={onMenu}
					aria-label="Open the menu"
					className="-ml-1 grid size-8 place-items-center rounded-lg text-ink-3 hover:bg-sunken"
				>
					<PanelLeftIcon className="size-4" />
				</button>
			)}
			<nav
				aria-label="Breadcrumb"
				className="flex min-w-0 items-center gap-1.5 truncate text-[13px] text-ink-3"
			>
				<span className="text-ink">
					{current ? pageLabel(path) : path === '/' ? 'Home' : 'Page not found'}
				</span>
			</nav>
			{current && running && running.length > 0 && (
				<HrefLink
					href={
						running.length === 1
							? `/w/${current.id}/deployments/${running[0].id}`
							: `/w/${current.id}/deployments`
					}
					className="ml-3 inline-flex items-center gap-1.5 rounded-full bg-run-soft px-2.5 py-0.5 text-[12.5px] font-medium text-run-ink"
				>
					{`${running.length} deploying`}
				</HrefLink>
			)}
			<div className="ml-auto flex items-center gap-2">
				{current && <AssistantButton />}
				{current && <Bell ws={current.id} />}
				<AccountMenu />
			</div>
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
			className="inline-flex h-8 items-center gap-1.5 rounded-lg px-2 text-[13px] font-medium text-ink-2 hover:bg-sunken aria-pressed:bg-brand-soft aria-pressed:text-brand"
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
	const thing = ws ? thingAt(path) : undefined
	const [open, setOpen] = useState(false)
	const running = useQuery({ ...workspaceDeploymentsQuery(ws?.id ?? '', 'status=running'), enabled: !!ws })
	const folded = !!thing && !open
	const [finding, setFinding] = useState(false)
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
			<aside
				className="sticky top-0 hidden h-svh shrink-0 border-r md:flex"
				onMouseLeave={() => setOpen(false)}
			>
				{/* biome-ignore lint/a11y/noStaticElementInteractions: hovering only previews the menu; the bar's "Open the menu" button is the keyboard way. */}
				<div
					onMouseEnter={() => thing && setOpen(true)}
					className={cn(open && thing && 'absolute z-30 h-full border-r shadow-pop')}
				>
					<PlatformNav folded={folded} running={running.data?.length ?? 0} onFind={() => setFinding(true)} />
				</div>
				{thing && (
					<div className={cn('w-[232px] bg-bg', open && 'ml-14')}>
						<ThingNav kind={thing.kind} id={thing.id} />
					</div>
				)}
			</aside>
			<div className="flex min-w-0 flex-1 flex-col">
				<TopBar onMenu={() => setOpen((o) => !o)} folded={!!thing} running={running.data} />
				<div className="flex min-w-0 flex-1">
					<main className="mx-auto w-full min-w-0 max-w-[1400px] flex-1 px-4 pt-[22px] pb-10 md:px-7">
						{children}
					</main>
					{ws && <Dock ws={ws.id} />}
				</div>
				{ws && <SearchDialog open={finding} onOpenChange={setFinding} />}
			</div>
		</div>
	)
}
