// The app shell (demo v2's shell.js on shadcn): sidebar with workspace switcher,
// search, nav groups with counts and the project context block; topbar with
// breadcrumbs, deploys in progress, alerts and the assistant; the staged-changes
// bar; the command palette; and the assistant dock.
import { BellIcon, CheckIcon, ChevronsUpDownIcon, KeyRoundIcon, LayersIcon, LogOutIcon, MoonIcon, PlusIcon, RocketIcon, SearchIcon, SparklesIcon, SunIcon, UserIcon } from 'lucide-react'
import { Fragment, type ReactNode, useEffect } from 'react'
import { toast } from 'sonner'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Kbd } from '@/components/ui/kbd'
import { Separator } from '@/components/ui/separator'
import {
	Sidebar,
	SidebarContent,
	SidebarFooter,
	SidebarGroup,
	SidebarGroupLabel,
	SidebarHeader,
	SidebarInset,
	SidebarMenu,
	SidebarMenuBadge,
	SidebarMenuButton,
	SidebarMenuItem,
	SidebarProvider,
	SidebarRail,
	SidebarTrigger,
} from '@/components/ui/sidebar'
import { Switch } from '@/components/ui/switch'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { Dot, svcTone, Tag } from '../components/kit'
import { useApp } from '../state'
import { AssistantDock } from './dock'
import { CommandPalette } from './palette'

/** The workspace navigation: [group, [page, label, v2 icon]]. */
export const NAV: [string, [string, string, string][]][] = [
	['Overview', [['home', 'Home', 'ph-house'], ['activity', 'Activity', 'ph-list-checks']]],
	['Ship', [['projects', 'Projects', 'ph-folders'], ['deployments', 'Deployments', 'ph-rocket-launch'], ['templates', 'Templates', 'ph-squares-four']]],
	['Data', [['databases', 'Databases', 'ph-database'], ['backups', 'Backups', 'ph-shield-check']]],
	['Infrastructure', [['servers', 'Servers', 'ph-hard-drives'], ['domains', 'Domains & HTTPS', 'ph-globe-hemisphere-west']]],
	['Observe', [['metrics', 'Metrics', 'ph-chart-line'], ['logs', 'Logs', 'ph-scroll'], ['uptime', 'Uptime', 'ph-heartbeat'], ['alerts', 'Alerts', 'ph-bell-ringing']]],
	['Assistant', [['assistant', 'Approvals & AI', 'ph-sparkle']]],
]

const PAGE_LABEL: Record<string, string> = Object.fromEntries([...NAV.flatMap(([, items]) => items.map(([k, l]) => [k, l])), ['settings', 'Settings'], ['people', 'People']])

/** Which nav item a detail page belongs to. */
function activeNav(page: string) {
	return ({ service: 'projects', project: 'projects', database: 'databases', server: 'servers' } as Record<string, string>)[page] ?? page
}

function AppSidebar() {
	const { route, ws, meta, workspaces, switchWs, svc, project, hints, toggleHints, dark, toggleDark, setPaletteOpen } = useApp()
	const counts: Record<string, number> = {
		alerts: ws.issues.length,
		assistant: ws.approvals.length,
		deployments: ws.deployments.filter((d) => d.status === 'building').length,
	}
	const active = activeNav(route.page)

	// When inside a project or one of its services: that environment's services.
	const ctxSvc = route.page === 'service' || route.page === 'database' ? svc(route.parts[1]) : undefined
	const ctxProj = ctxSvc ? project(ctxSvc.project) : route.page === 'project' ? project(route.parts[1]) : undefined
	const ctxEnv = ctxSvc ? ctxSvc.env : (route.q.env ?? ctxProj?.envs[0])
	const ctxList = ctxProj ? ws.services.filter((s) => s.project === ctxProj.id && s.env === ctxEnv) : []

	return (
		<Sidebar collapsible="icon">
			<SidebarHeader>
				<SidebarMenu>
					<SidebarMenuItem>
						<DropdownMenu>
							<DropdownMenuTrigger render={<SidebarMenuButton size="lg" />}>
								<span className="grid size-8 shrink-0 place-items-center rounded-md bg-primary text-[11px] font-semibold text-primary-foreground">
									{meta.initials}
								</span>
								<span className="grid flex-1 text-left leading-tight">
									<span className="truncate text-[13px] font-semibold">{meta.name}</span>
									<span className="truncate text-[11px] text-muted-foreground">{meta.plan}</span>
								</span>
								<ChevronsUpDownIcon className="ml-auto text-muted-foreground" />
							</DropdownMenuTrigger>
							<DropdownMenuContent align="start" className="min-w-60">
								<DropdownMenuGroup>
									<DropdownMenuLabel>Workspaces</DropdownMenuLabel>
									{workspaces.map((w) => (
										<DropdownMenuItem key={w.id} onClick={() => switchWs(w.id)}>
											<span className="grid size-5 place-items-center rounded bg-muted text-[9px] font-semibold">{w.initials}</span>
											<span className="flex-1 truncate">{w.name}</span>
											{w.id === meta.id && <CheckIcon />}
										</DropdownMenuItem>
									))}
								</DropdownMenuGroup>
								<DropdownMenuSeparator />
								<DropdownMenuItem onClick={() => toast("Each client workspace has its own apps, servers, members, backups and bill. Nobody sees across workspaces.")}>
									<PlusIcon />
									New workspace
								</DropdownMenuItem>
							</DropdownMenuContent>
						</DropdownMenu>
					</SidebarMenuItem>
					<SidebarMenuItem>
						<SidebarMenuButton tooltip="Find anything (Ctrl+K)" onClick={() => setPaletteOpen(true)} className="border bg-background text-muted-foreground">
							<SearchIcon />
							<span className="flex-1">Find anything</span>
							<Kbd className="group-data-[collapsible=icon]:hidden">Ctrl K</Kbd>
						</SidebarMenuButton>
					</SidebarMenuItem>
				</SidebarMenu>
			</SidebarHeader>

			<SidebarContent>
				{ctxProj && (
					<SidebarGroup className="group-data-[collapsible=icon]:hidden">
						<div className="rounded-md border bg-background p-1.5">
							<a href={`#/project/${ctxProj.id}?env=${ctxEnv}`} className="flex items-center justify-between gap-2 px-1.5 py-1 text-[12px] font-semibold hover:underline">
								<span className="truncate">{ctxProj.name}</span>
								<Tag>{ctxEnv}</Tag>
							</a>
							{ctxList.map((s) => (
								<a
									key={s.id}
									href={`#/${s.kind === 'database' ? 'database' : 'service'}/${s.id}`}
									className={cn(
										'flex items-center gap-2 rounded px-1.5 py-1 text-[13px]',
										ctxSvc?.id === s.id ? 'bg-muted font-medium' : 'text-muted-foreground hover:bg-muted',
									)}
								>
									<Dot tone={svcTone(s.status)} />
									<span className="truncate">{s.name}</span>
								</a>
							))}
						</div>
					</SidebarGroup>
				)}
				{NAV.map(([group, items]) => (
					<SidebarGroup key={group} className="py-0.5">
						<SidebarGroupLabel className="h-6 text-[11px] uppercase tracking-wide">{group}</SidebarGroupLabel>
						<SidebarMenu>
							{items.map(([k, label, icon]) => (
								<SidebarMenuItem key={k}>
									<SidebarMenuButton isActive={active === k} tooltip={label} className="h-7 text-[13px]" render={<a href={`#/${k}`} />}>
										<Icon name={icon} />
										<span>{label}</span>
									</SidebarMenuButton>
									{counts[k] ? (
										<SidebarMenuBadge
											className={cn(
												'rounded px-1 text-[11px]',
												k === 'deployments'
													? 'bg-cobalt-100 text-cobalt-700 dark:bg-cobalt-900/50 dark:text-cobalt-200'
													: 'bg-amber-100 text-amber-800 dark:bg-amber-500/15 dark:text-amber-300',
											)}
										>
											{counts[k]}
										</SidebarMenuBadge>
									) : null}
								</SidebarMenuItem>
							))}
						</SidebarMenu>
					</SidebarGroup>
				))}
			</SidebarContent>

			<SidebarFooter>
				<SidebarMenu>
					<SidebarMenuItem>
						<SidebarMenuButton isActive={active === 'settings'} tooltip="Settings" className="h-7 text-[13px]" render={<a href="#/settings" />}>
							<Icon name="ph-gear" />
							<span>Settings</span>
						</SidebarMenuButton>
					</SidebarMenuItem>
					<SidebarMenuItem>
						<SidebarMenuButton tooltip="Guidance hints" className="h-7 text-[13px]" onClick={toggleHints}>
							<Icon name="ph-lightbulb" />
							<span className="flex-1">Guidance hints</span>
							<Switch size="sm" checked={hints} tabIndex={-1} aria-hidden className="pointer-events-none group-data-[collapsible=icon]:hidden" />
						</SidebarMenuButton>
					</SidebarMenuItem>
					<SidebarMenuItem>
						<SidebarMenuButton tooltip={dark ? 'Light mode' : 'Dark mode'} className="h-7 text-[13px]" onClick={toggleDark}>
							{dark ? <SunIcon /> : <MoonIcon />}
							<span>{dark ? 'Light' : 'Dark'} mode</span>
						</SidebarMenuButton>
					</SidebarMenuItem>
				</SidebarMenu>
				<div className="flex items-center gap-2 px-2 pb-1 text-[11px] text-muted-foreground group-data-[collapsible=icon]:hidden">
					<Dot tone="ok" />
					{ws.control.name} healthy
				</div>
			</SidebarFooter>
			<SidebarRail />
		</Sidebar>
	)
}

function Crumbs() {
	const { route, meta, svc, project } = useApp()
	const sep = <span className="text-muted-foreground/50">/</span>
	const items: ReactNode[] = [<span key="ws" className="font-medium text-foreground">{meta.name}</span>]
	if (route.page === 'service' || route.page === 'database') {
		const s = svc(route.parts[1])
		const p = s && project(s.project)
		if (s && p)
			items.push(
				<a key="p" className="hover:underline" href={`#/project/${p.id}?env=${s.env}`}>{p.name}</a>,
				<span key="e">{s.env}</span>,
				<span key="s" className="font-medium text-foreground">{s.name}</span>,
			)
	} else if (route.page === 'project') {
		items.push(<a key="ps" className="hover:underline" href="#/projects">Projects</a>, <span key="p" className="font-medium text-foreground">{project(route.parts[1])?.name}</span>)
	} else if (route.page === 'server') {
		items.push(<a key="ss" className="hover:underline" href="#/servers">Servers</a>, <span key="s" className="font-medium text-foreground">{route.parts[1]}</span>)
	} else {
		items.push(<span key="pg">{PAGE_LABEL[route.page] ?? 'Home'}</span>)
	}
	return (
		<nav aria-label="Breadcrumb" className="flex min-w-0 items-center gap-1.5 truncate text-[13px] text-muted-foreground">
			{items.map((it, i) => (
				<Fragment key={i}>
					{i > 0 && sep}
					{it}
				</Fragment>
			))}
		</nav>
	)
}

function Topbar() {
	const { ws, ask, go, setPaletteOpen } = useApp()
	const building = ws.deployments.filter((d) => d.status === 'building')
	return (
		<header className="sticky top-0 z-20 flex h-12 shrink-0 items-center gap-2 border-b bg-background/90 px-3 backdrop-blur md:px-5">
			<SidebarTrigger className="-ml-1" />
			<Separator orientation="vertical" className="mr-1 h-4 data-vertical:self-center" />
			<Crumbs />
			<div className="ml-auto flex items-center gap-1.5">
				<span className="hidden text-[11px] text-muted-foreground xl:inline">Demo. Sample data, nothing is sent anywhere.</span>
				{building.length > 0 && (
					<a
						href="#/deployments"
						className="hidden h-7 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-md border border-cobalt-200 bg-cobalt-50 px-2 text-[12px] font-medium text-cobalt-700 sm:inline-flex dark:border-cobalt-900 dark:bg-cobalt-950/40 dark:text-cobalt-200"
					>
						<Dot tone="run" />
						{building.length} deploying
					</a>
				)}
				<Button variant="ghost" size="icon-sm" className="sm:hidden" aria-label="Search" onClick={() => setPaletteOpen(true)}>
					<SearchIcon />
				</Button>
				<Button variant="ghost" size="icon-sm" aria-label={`Alerts, ${ws.issues.length} open`} className="relative" nativeButton={false} render={<a href="#/alerts" />}>
					<BellIcon />
					{ws.issues.length > 0 && <span className="absolute top-1 right-1 size-2 rounded-full bg-amber-500" />}
				</Button>
				<Button size="sm" onClick={() => ask()}>
					<SparklesIcon data-icon="inline-start" />
					<span className="hidden sm:inline">Assistant</span>
				</Button>
				<DropdownMenu>
					<DropdownMenuTrigger render={<button type="button" className="ml-1 rounded-full" aria-label="Your account: Kingsley, Owner" />}>
						<Avatar size="sm">
							<AvatarFallback>K</AvatarFallback>
						</Avatar>
					</DropdownMenuTrigger>
					<DropdownMenuContent align="end" className="min-w-56">
						<DropdownMenuGroup>
							<DropdownMenuLabel>
								<span className="block text-[13px] font-medium text-foreground">Kingsley</span>
								<span className="block text-[12px] font-normal">kingsley@harbourpine.example</span>
							</DropdownMenuLabel>
						</DropdownMenuGroup>
						<DropdownMenuSeparator />
						<DropdownMenuItem onClick={() => go('#/settings?tab=profile')}>
							<UserIcon />
							Your account
						</DropdownMenuItem>
						<DropdownMenuItem onClick={() => go('#/settings?tab=profile')}>
							<KeyRoundIcon />
							Password and two-step sign-in
						</DropdownMenuItem>
						<DropdownMenuSeparator />
						<DropdownMenuItem onClick={() => go('#/signin')}>
							<LogOutIcon />
							Sign out
						</DropdownMenuItem>
					</DropdownMenuContent>
				</DropdownMenu>
			</div>
		</header>
	)
}

/** Staged changes: saved but not live until deployed together (ZaneOps pattern). */
function PendingBar() {
	const { pending, discardPending, route, go, svc } = useApp()
	// Service and project pages show their own staged-changes bar, with the
	// review and the pre-deploy checks; this one only points there.
	if (pending.length === 0 || route.page === 'service' || route.page === 'project') return null
	const first = svc(pending[0].svc)
	const target = first?.kind === 'database' ? `#/database/${first.id}` : `#/service/${pending[0].svc}`
	const svcs = [...new Set(pending.map((p) => p.svc))].join(', ')
	return (
		<div className="flex flex-wrap items-center gap-3 border-b bg-muted/60 px-4 py-2 text-[13px] md:px-6">
			<LayersIcon className="size-4 text-amber-600" />
			<span className="flex-1">
				<b>
					{pending.length} change{pending.length > 1 ? 's' : ''} not applied yet
				</b>{' '}
				on {svcs}. <span className="text-muted-foreground">Nothing changes on the server until you deploy them.</span>
			</span>
			<Button size="sm" variant="ghost" onClick={discardPending}>
				Discard all
			</Button>
			<Button size="sm" onClick={() => go(target)}>
				<RocketIcon data-icon="inline-start" />
				Review and deploy
			</Button>
		</div>
	)
}

/** The whole frame around a page. */
export function Shell({ children }: { children: ReactNode }) {
	const { setPaletteOpen, closeDock, dockOpen } = useApp()
	useEffect(() => {
		const on = (e: KeyboardEvent) => {
			if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
				e.preventDefault()
				setPaletteOpen(true)
			}
			if (e.key === 'Escape' && dockOpen) closeDock()
		}
		window.addEventListener('keydown', on)
		return () => window.removeEventListener('keydown', on)
	}, [setPaletteOpen, closeDock, dockOpen])
	return (
		<SidebarProvider>
			<AppSidebar />
			<SidebarInset>
				<Topbar />
				<PendingBar />
				<main className="mx-auto w-full max-w-[1400px] px-4 py-6 md:px-8">{children}</main>
			</SidebarInset>
			<CommandPalette />
			<AssistantDock />
		</SidebarProvider>
	)
}
