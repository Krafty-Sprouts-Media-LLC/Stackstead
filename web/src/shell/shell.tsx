// The app shell, from the approved design (docs/prototype/demo-v4/src/shell):
// a collapsible sidebar (brand, navigation groups, settings, guidance hints,
// light or dark) and a topbar with the sidebar toggle, breadcrumbs and the
// account menu. Navigation lists only screens that exist: an entry that leads
// nowhere is a broken state. The workspace switcher arrives with #14.
import { Link, useMatchRoute, useRouterState } from '@tanstack/react-router'
import { LayersIcon, MoonIcon, SunIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { PRODUCT_NAME } from '@/brand'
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
import { AccountMenu } from './account-menu'
import { NAV, pageLabel } from './nav'

function AppSidebar() {
	const matchRoute = useMatchRoute()
	const { hints, setHints } = usePrefs()
	const { resolvedTheme, setTheme } = useTheme()
	const dark = resolvedTheme === 'dark'
	return (
		<Sidebar collapsible="icon">
			<SidebarHeader>
				<SidebarMenu>
					<SidebarMenuItem>
						<SidebarMenuButton size="lg" render={<Link to="/" />}>
							<span className="grid size-8 shrink-0 place-items-center rounded-md bg-cobalt-600 text-white">
								<LayersIcon className="size-4" />
							</span>
							<span className="grid flex-1 text-left leading-tight">
								<span className="truncate text-[13px] font-semibold">{PRODUCT_NAME}</span>
								<span className="truncate text-[11px] text-muted-foreground">Control centre</span>
							</span>
						</SidebarMenuButton>
					</SidebarMenuItem>
				</SidebarMenu>
			</SidebarHeader>

			<SidebarContent>
				{NAV.map(({ group, items }) => (
					<SidebarGroup key={group} className="py-0.5">
						<SidebarGroupLabel className="h-6 text-[11px] uppercase tracking-wide">{group}</SidebarGroupLabel>
						<SidebarMenu>
							{items.map((it) => (
								<SidebarMenuItem key={it.to}>
									<SidebarMenuButton
										isActive={Boolean(matchRoute({ to: it.to, fuzzy: it.to !== '/' }))}
										tooltip={it.label}
										className="h-7 text-[13px]"
										render={<Link to={it.to} />}
									>
										<Icon name={it.icon} />
										<span>{it.label}</span>
									</SidebarMenuButton>
								</SidebarMenuItem>
							))}
						</SidebarMenu>
					</SidebarGroup>
				))}
			</SidebarContent>

			<SidebarFooter>
				<SidebarMenu>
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
	return (
		<header className="sticky top-0 z-20 flex h-12 shrink-0 items-center gap-2 border-b bg-background/90 px-3 backdrop-blur md:px-5">
			<SidebarTrigger className="-ml-1" />
			<Separator orientation="vertical" className="mr-1 h-4 data-vertical:self-center" />
			<nav aria-label="Breadcrumb" className="min-w-0 truncate text-[13px] text-muted-foreground">
				{pageLabel(path)}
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
