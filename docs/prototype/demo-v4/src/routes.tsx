// Which page shows for each address (#/<page>/<id>?tab=...). Each area folder
// exports its pages from its index.tsx; anything unknown shows "not found".
import type { ComponentType } from 'react'
import { EmptyState, PageHeader } from './components/kit'
import { ActivityPage } from './pages/activity'
import { CodePage, InvitePage, ResetPage, SetupPage, SignInPage } from './pages/auth'
import { HomePage } from './pages/home'
import { BackupsPage, DatabasePage, DatabasesPage, DomainsPage, ServerPage, ServersPage } from './pages/infra'
import { AlertsPage, AssistantPage, LogsPage, MetricsPage, SettingsPage, UptimePage } from './pages/observe'
import { DeploymentsPage, ProjectPage, ProjectsPage, ServicePage, TemplatesPage } from './pages/ship'
import { useApp } from './state'

export const PAGES: Record<string, ComponentType> = {
	home: HomePage,
	activity: ActivityPage,
	// Ship
	projects: ProjectsPage,
	project: ProjectPage,
	service: ServicePage,
	deployments: DeploymentsPage,
	templates: TemplatesPage,
	// Data and Infrastructure
	databases: DatabasesPage,
	database: DatabasePage,
	backups: BackupsPage,
	servers: ServersPage,
	server: ServerPage,
	domains: DomainsPage,
	// Observe, Assistant, Settings
	metrics: MetricsPage,
	logs: LogsPage,
	uptime: UptimePage,
	alerts: AlertsPage,
	assistant: AssistantPage,
	settings: SettingsPage,
}

function NotFound() {
	return (
		<>
			<PageHeader title="Page not found" />
			<EmptyState
				icon="ph-warning-circle"
				title="This page does not exist"
				text="The address may be mistyped, or the page was moved."
				action={
					<a href="#/home" className="text-[13px] font-medium underline underline-offset-2">
						Go to Home
					</a>
				}
			/>
		</>
	)
}

/** The page for the current address. */
export function CurrentPage() {
	const { route } = useApp()
	const Page = PAGES[route.page] ?? NotFound
	return <Page />
}

/** Signed-out screens render without the shell (no sidebar, no workspace). */
export function authPage(parts: string[]): ComponentType | null {
	if (parts[0] === 'setup') return SetupPage
	if (parts[0] === 'signin') return parts[1] === 'code' ? CodePage : SignInPage
	if (parts[0] === 'invite') return InvitePage
	if (parts[0] === 'reset') return ResetPage
	return null
}
