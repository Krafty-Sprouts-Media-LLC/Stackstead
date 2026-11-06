// The app shell, from the approved design (docs/prototype/demo-v4/src/shell):
// a collapsible sidebar (brand, navigation groups, settings, guidance hints,
// light or dark) with the workspace switcher on top, and a topbar with the
// sidebar toggle, breadcrumbs and the account menu. Navigation lists only
// screens that exist: an entry that leads nowhere is a broken state.
import { Link, useMatchRoute, useNavigate, useRouterState } from '@tanstack/react-router'
import { CheckIcon, ChevronsUpDownIcon, LayersIcon, MoonIcon, PlusIcon, SunIcon } from 'lucide-react'
import type { ReactNode } from 'react'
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
	SidebarMenuButton,
	SidebarMenuItem,
	SidebarProvider,
	SidebarRail,
	SidebarTrigger,
} from '@/components/ui/sidebar'
import { Switch } from '@/components/ui/switch'
import { Icon } from '@/lib/icons'
import { usePrefs } from '@/lib/prefs'
import { useTheme } from '@/lib/theme'
import { defaultWorkspace, type MyWorkspace, useWorkspace } from '@/workspace'
import { AccountMenu } from './account-menu'
import { NAV, type NavItem, pageLabel, SETTINGS } from './nav'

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

/** The workspace switcher: every workspace this person belongs to, and nothing else. */
function WorkspaceSwitcher({ current }: { current?: MyWorkspace }) {
	const me = useMe()
	const navigate = useNavigate()
	const list = me.data?.workspaces ?? []
	if (!current)
		return (
			<SidebarMenuButton size="lg" render={<Link to="/" />}>
				<span className="grid size-8 shrink-0 place-items-center rounded-md bg-cobalt-600 text-white">
					<LayersIcon className="size-4" />
				</span>
				<span className="truncate text-[13px] font-semibold">{PRODUCT_NAME}</span>
			</SidebarMenuButton>
		)
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={<SidebarMenuButton size="lg" aria-label={`Workspace: ${current.name}. Switch workspace`} />}
			>
				<span className="grid size-8 shrink-0 place-items-center rounded-md bg-primary text-[11px] font-semibold text-primary-foreground">
					{initials(current.name)}
				</span>
				<span className="grid flex-1 text-left leading-tight">
					<span className="truncate text-[13px] font-semibold">{current.name}</span>
					<span className="truncate text-[11px] text-muted-foreground">{ROLE_LABEL[current.role]}</span>
				</span>
				<ChevronsUpDownIcon className="ml-auto text-muted-foreground" />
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
						<DropdownMenuItem
							onClick={() =>
								navigate({ to: '/w/$ws/settings', params: { ws: current.id }, search: { tab: 'workspaces' } })
							}
						>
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

function NavButton({ item, ws }: { item: NavItem; ws: string }) {
	const matchRoute = useMatchRoute()
	return (
		<SidebarMenuItem>
			<SidebarMenuButton
				isActive={Boolean(matchRoute({ to: item.to, params: { ws }, fuzzy: item.to !== '/w/$ws' }))}
				tooltip={item.label}
				className="h-7 text-[13px]"
				render={<Link to={item.to} params={{ ws }} />}
			>
				<Icon name={item.icon} />
				<span>{item.label}</span>
			</SidebarMenuButton>
		</SidebarMenuItem>
	)
}

function AppSidebar() {
	const current = useShellWorkspace()
	const { hints, setHints } = usePrefs()
	const { resolvedTheme, setTheme } = useTheme()
	const dark = resolvedTheme === 'dark'
	return (
		<Sidebar collapsible="icon">
			<SidebarHeader>
				<SidebarMenu>
					<SidebarMenuItem>
						<WorkspaceSwitcher current={current} />
					</SidebarMenuItem>
				</SidebarMenu>
			</SidebarHeader>

			<SidebarContent>
				{current &&
					NAV.map(({ group, items }) => (
						<SidebarGroup key={group} className="py-0.5">
							<SidebarGroupLabel className="h-6 text-[11px] uppercase tracking-wide">
								{group}
							</SidebarGroupLabel>
							<SidebarMenu>
								{items.map((it) => (
									<NavButton key={it.to} item={it} ws={current.id} />
								))}
							</SidebarMenu>
						</SidebarGroup>
					))}
			</SidebarContent>

			<SidebarFooter>
				<SidebarMenu>
					{current && <NavButton item={SETTINGS} ws={current.id} />}
					<SidebarMenuItem>
						<SidebarMenuButton
							tooltip="Guidance hints"
							className="h-7 text-[13px]"
							onClick={() => setHints(!hints)}
							aria-pressed={hints}
						>
							<Icon name="ph-lightbulb" />
							<span className="flex-1">Guidance hints</span>
							<Switch
								size="sm"
								checked={hints}
								tabIndex={-1}
								aria-hidden
								className="pointer-events-none group-data-[collapsible=icon]:hidden"
							/>
						</SidebarMenuButton>
					</SidebarMenuItem>
					<SidebarMenuItem>
						<SidebarMenuButton
							tooltip={dark ? 'Light mode' : 'Dark mode'}
							className="h-7 text-[13px]"
							onClick={() => setTheme(dark ? 'light' : 'dark')}
						>
							{dark ? <SunIcon /> : <MoonIcon />}
							<span>{dark ? 'Light' : 'Dark'} mode</span>
						</SidebarMenuButton>
					</SidebarMenuItem>
				</SidebarMenu>
			</SidebarFooter>
			<SidebarRail />
		</Sidebar>
	)
}

function Topbar() {
	const path = useRouterState({ select: (s) => s.location.pathname })
	const current = useWorkspace()
	return (
		<header className="sticky top-0 z-20 flex h-12 shrink-0 items-center gap-2 border-b bg-background/90 px-3 backdrop-blur md:px-5">
			<SidebarTrigger className="-ml-1" />
			<Separator orientation="vertical" className="mr-1 h-4 data-vertical:self-center" />
			<nav
				aria-label="Breadcrumb"
				className="flex min-w-0 items-center gap-1.5 truncate text-[13px] text-muted-foreground"
			>
				{current && (
					<>
						<span className="font-medium text-foreground">{current.name}</span>
						<span className="text-muted-foreground/50">/</span>
					</>
				)}
				<span>{current ? pageLabel(path) : path === '/' ? 'Home' : 'Page not found'}</span>
			</nav>
			<AccountMenu />
		</header>
	)
}

/** The signed-in frame around every dashboard page. */
export function Shell({ children }: { children: ReactNode }) {
	return (
		<SidebarProvider>
			<AppSidebar />
			<SidebarInset>
				<Topbar />
				<main className="mx-auto w-full max-w-[1400px] flex-1 px-4 py-5 md:px-6">{children}</main>
			</SidebarInset>
		</SidebarProvider>
	)
}
