// Routes. Code-based TanStack Router routes: no file-based route generator,
// so the build has no extra plugin.
//
// Two kinds of page:
// - Signed-out screens (setup, sign in, the two-step code, invites, password
//   links) stand alone, without the shell.
// - Dashboard pages sit inside the shell, behind a guard: while first-time
//   setup is needed everything goes to /setup, and without a session to
//   /signin, which returns to the page asked for afterwards.

import type { QueryClient } from '@tanstack/react-query'
import {
	createRootRouteWithContext,
	createRoute,
	createRouter,
	type ErrorComponentProps,
	notFound,
	Outlet,
	redirect,
	useRouter,
} from '@tanstack/react-router'
import type { ActorKind, Me, MetricsRange } from './api/types'
import { AuthLayout, FormError } from './auth/layout'
import { isSignedOut, meQuery, safeRedirect, setupStatusQuery } from './auth/session'
import { Button } from './components/ui/button'
import { Shell } from './shell/shell'
import { THINGS, type ThingKind, visibleSections } from './shell/things'
import { ActivityPage, WHO } from './v6/activity/ActivityPage'
import { AlertsPage } from './v6/alerts/AlertsPage'
import { AddAppPage } from './v6/apps/AddAppPage'
import { AppPage } from './v6/apps/AppPage'
import { ProjectPage, type ProjectSection as ProjectPart } from './v6/apps/AppSection'
import { AppsPage } from './v6/apps/AppsPage'
import { CodePage } from './v6/auth/CodePage'
import { InvitePage } from './v6/auth/InvitePage'
import { Loading } from './v6/auth/Loading'
import { NoWorkspacePage } from './v6/auth/NoWorkspacePage'
import { ResetPage } from './v6/auth/ResetPage'
import { SetupPage } from './v6/auth/SetupPage'
import { SignInPage } from './v6/auth/SignInPage'
import { BACKUPS_PARTS, BackupsPage, type BackupsPart } from './v6/backups/BackupsPage'
import { RestorePage } from './v6/backups/RestorePage'
import { DatabasePage, type DatabaseTab } from './v6/databases/DatabasePage'
import { DatabasesPage } from './v6/databases/DatabasesPage'
import { DeploymentPage } from './v6/deployments/DeploymentPage'
import { DeploymentsPage } from './v6/deployments/DeploymentsPage'
import { HomePage } from './v6/home/HomePage'
import { ImportPage } from './v6/imports/ImportPage'
import { ImportsPage } from './v6/imports/ImportsPage'
import { NotFoundPage } from './v6/misc/NotFoundPage'
import { WorkspaceGate } from './v6/misc/WorkspaceGate'
import { ServicePage, type ServiceTab } from './v6/part/PartPage'
import type { SetupSection } from './v6/part/Settings'
import { RANGES } from './v6/ranges'
import { ServerPage as ServerOverview } from './v6/servers/ServerPage'
import { ServerPage, type ServerTab } from './v6/servers/ServerSection'
import { ServersPage } from './v6/servers/ServersPage'
import { GitHubLanding, type GitHubReturn } from './v6/settings/GitHubLanding'
import {
	CONTROL_SECTIONS,
	type ControlSection,
	ControlServerSettings,
} from './v6/settings/ws/ControlServerSettings'
import {
	WORKSPACE_SECTIONS,
	type WorkspaceSection,
	WorkspaceSettings,
} from './v6/settings/ws/WorkspaceSettings'
import { CheckPage } from './v6/uptime/CheckPage'
import { UptimePage } from './v6/uptime/UptimePage'
import { defaultWorkspace, rememberWorkspace } from './workspace'

/** What every route can reach: the query cache, for guards that fetch. */
export type RouterContext = { queryClient: QueryClient }

/** The signed-in person, or null when nobody is. Other failures throw. */
async function currentUser(qc: QueryClient): Promise<Me | null> {
	try {
		return await qc.ensureQueryData(meQuery)
	} catch (err) {
		if (isSignedOut(err)) return null
		throw err
	}
}

const str = (v: unknown) => (typeof v === 'string' && v !== '' ? v : undefined)

/**
 * A thing's section must exist on that kind of thing and be one the person
 * may open; anything else is not found (the same answer as a thing that is
 * not theirs). A scheduled service's runs are checked on its page.
 */
function checkSection(kind: ThingKind, section: string, me: Me, ws: string) {
	if (!THINGS[kind].some((g) => g.items.some((s) => s.id === section))) throw notFound()
	const role = me.workspaces.find((w) => w.id === ws)?.role
	const open = visibleSections(kind, { role, instanceAdmin: me.user.instanceAdmin }, { scheduled: true })
	if (!open.some((g) => g.items.some((s) => s.id === section))) throw notFound()
}

/** Shown when a guard cannot reach the control server. */
function Unreachable({ error }: ErrorComponentProps) {
	const router = useRouter()
	return (
		<AuthLayout title="The control server is not answering">
			<div className="space-y-3">
				<FormError>
					{error instanceof Error ? error.message : 'Something went wrong on the control server.'}
				</FormError>
				<Button variant="outline" onClick={() => router.invalidate()}>
					Try again
				</Button>
			</div>
		</AuthLayout>
	)
}

const rootRoute = createRootRouteWithContext<RouterContext>()({
	component: () => <Outlet />,
	pendingComponent: Loading,
	notFoundComponent: () => (
		<Shell>
			<NotFoundPage />
		</Shell>
	),
})

/* ---------- Signed-out screens ---------- */

const setupRoute = createRoute({
	getParentRoute: () => rootRoute,
	path: '/setup',
	validateSearch: (s: Record<string, unknown>): { token?: string } => ({ token: str(s.token) }),
	errorComponent: Unreachable,
	component: function Setup() {
		const { token } = setupRoute.useSearch()
		return <SetupPage token={token} />
	},
})

const signInRoute = createRoute({
	getParentRoute: () => rootRoute,
	path: '/signin',
	validateSearch: (s: Record<string, unknown>): { redirect?: string; email?: string } => ({
		redirect: str(s.redirect),
		email: str(s.email),
	}),
	beforeLoad: async ({ context, search }) => {
		if ((await context.queryClient.ensureQueryData(setupStatusQuery)).needed) throw redirect({ to: '/setup' })
		if (await currentUser(context.queryClient)) throw redirect({ href: safeRedirect(search.redirect) })
	},
	errorComponent: Unreachable,
	component: function SignIn() {
		const { redirect: to, email } = signInRoute.useSearch()
		return <SignInPage redirect={safeRedirect(to)} email={email} />
	},
})

const codeRoute = createRoute({
	getParentRoute: () => rootRoute,
	path: '/signin/code',
	validateSearch: (s: Record<string, unknown>): { redirect?: string } => ({ redirect: str(s.redirect) }),
	component: function Code() {
		const { redirect: to } = codeRoute.useSearch()
		return <CodePage redirect={safeRedirect(to)} />
	},
})

const inviteRoute = createRoute({
	getParentRoute: () => rootRoute,
	path: '/invite/$token',
	component: function Invite() {
		const { token } = inviteRoute.useParams()
		return <InvitePage token={token} />
	},
})

const resetRoute = createRoute({
	getParentRoute: () => rootRoute,
	path: '/reset/$token',
	component: function Reset() {
		const { token } = resetRoute.useParams()
		return <ResetPage token={token} />
	},
})

/* ---------- Dashboard ---------- */

const shellRoute = createRoute({
	getParentRoute: () => rootRoute,
	id: 'shell',
	beforeLoad: async ({ context, location }) => {
		if ((await context.queryClient.ensureQueryData(setupStatusQuery)).needed) throw redirect({ to: '/setup' })
		const me = await currentUser(context.queryClient)
		if (!me) throw redirect({ to: '/signin', search: { redirect: location.href } })
		return { me }
	},
	errorComponent: Unreachable,
	component: () => (
		<Shell>
			<Outlet />
		</Shell>
	),
})

/** "/" opens the workspace used last in this browser, or the first one. */
const githubLandingRoute = createRoute({
	getParentRoute: () => shellRoute,
	path: '/github',
	validateSearch: (s: Record<string, unknown>): GitHubReturn => ({
		step: typeof s.step === 'string' ? s.step : undefined,
		ws: typeof s.ws === 'string' ? s.ws : undefined,
		ref: typeof s.ref === 'string' ? s.ref : undefined,
	}),
	component: function GitHubLandingRoute() {
		return <GitHubLanding {...githubLandingRoute.useSearch()} />
	},
})

const indexRoute = createRoute({
	getParentRoute: () => shellRoute,
	path: '/',
	beforeLoad: ({ context }) => {
		const w = defaultWorkspace(context.me)
		if (w) throw redirect({ to: '/w/$ws', params: { ws: w.id } })
	},
	component: NoWorkspacePage,
})

/** Everything inside one workspace: /w/<id>/... */
const wsRoute = createRoute({
	getParentRoute: () => shellRoute,
	path: '/w/$ws',
	beforeLoad: ({ context, params }) => {
		if (!context.me.workspaces.some((w) => w.id === params.ws)) throw notFound()
		rememberWorkspace(params.ws)
	},
	component: WorkspaceGate,
})

const homeRoute = createRoute({ getParentRoute: () => wsRoute, path: '/', component: HomePage })

const addAppRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/new/app',
	validateSearch: (s: Record<string, unknown>): { server?: string } =>
		typeof s.server === 'string' ? { server: s.server } : {},
	component: function AddApp() {
		const { server } = addAppRoute.useSearch()
		return <AddAppPage server={server} />
	},
})

const serversRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/servers',
	validateSearch: (s: Record<string, unknown>): { add?: boolean } =>
		s.add === true || s.add === '1' || s.add === 'true' ? { add: true } : {},
	component: function Servers() {
		const { add } = serversRoute.useSearch()
		return <ServersPage adding={Boolean(add)} />
	},
})

const RANGE_KEYS = new Set<string>(RANGES.map(([r]) => r))

const serverRange = (s: Record<string, unknown>): { range?: MetricsRange } => ({
	range: typeof s.range === 'string' && RANGE_KEYS.has(s.range) ? (s.range as MetricsRange) : undefined,
})

const serverRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/servers/$id',
	validateSearch: (s: Record<string, unknown>): { tab?: ServerTab; range?: MetricsRange } => ({
		tab: s.tab === 'settings' ? 'settings' : undefined,
		...serverRange(s),
	}),
	// An old ?tab= address lands on its section.
	beforeLoad: ({ params, search }) => {
		if (search.tab === 'settings')
			throw redirect({ to: '/w/$ws/servers/$id/$section', params: { ...params, section: 'settings' } })
	},
	component: function ServerRoute() {
		const { id } = serverRoute.useParams()
		const { range } = serverRoute.useSearch()
		return <ServerOverview key={id} id={id} range={range ?? '24h'} />
	},
})

const serverSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/servers/$id/$section',
	validateSearch: serverRange,
	beforeLoad: ({ context, params, search }) => {
		// The Overview is the server's own address (v6); the sidebar's link to it lands there.
		if (params.section === 'overview')
			throw redirect({ to: '/w/$ws/servers/$id', params: { ws: params.ws, id: params.id }, search })
		return checkSection('server', params.section, context.me, params.ws)
	},
	component: function ServerSection() {
		const { id, section } = serverSectionRoute.useParams()
		const { range } = serverSectionRoute.useSearch()
		return <ServerPage key={id} id={id} tab={section as ServerTab} range={range ?? '24h'} />
	},
})

const projectsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/projects',
	component: AppsPage,
})

const projectRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/projects/$id',
	validateSearch: (s: Record<string, unknown>): { env?: string } => ({ env: str(s.env) }),
	component: function ProjectRoute() {
		const { id } = projectRoute.useParams()
		const { env } = projectRoute.useSearch()
		return <AppPage key={id} id={id} env={env} />
	},
})

const projectSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/projects/$id/$section',
	validateSearch: (s: Record<string, unknown>): { env?: string } => ({ env: str(s.env) }),
	beforeLoad: ({ context, params }) => checkSection('project', params.section, context.me, params.ws),
	component: function ProjectSection() {
		const { id, section } = projectSectionRoute.useParams()
		const { env } = projectSectionRoute.useSearch()
		return <ProjectPage key={id} id={id} env={env} section={section as ProjectPart} />
	},
})

const SERVICE_TABS = new Set<string>(['deployments', 'logs', 'settings', 'runs'])

const serviceRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/services/$id',
	validateSearch: (s: Record<string, unknown>): { tab?: ServiceTab } =>
		typeof s.tab === 'string' && SERVICE_TABS.has(s.tab) ? { tab: s.tab as ServiceTab } : {},
	// An old ?tab= address lands on its section; settings opens Source & build.
	beforeLoad: ({ params, search }) => {
		if (search.tab)
			throw redirect({
				to: '/w/$ws/services/$id/$section',
				params: { ...params, section: search.tab === 'settings' ? 'source' : search.tab },
			})
	},
	component: function ServiceRoute() {
		const { id } = serviceRoute.useParams()
		return <ServicePage key={id} id={id} tab="overview" />
	},
})

/** The service page's tab for a section; Setup's sections are its settings until Task 10 splits them. */
const SERVICE_TAB: Record<string, ServiceTab> = {
	overview: 'overview',
	metrics: 'metrics',
	deployments: 'deployments',
	runs: 'runs',
	logs: 'logs',
	backups: 'backups',
}

const serviceSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/services/$id/$section',
	beforeLoad: ({ context, params }) => checkSection('service', params.section, context.me, params.ws),
	component: function ServiceSection() {
		const { id, section } = serviceSectionRoute.useParams()
		return (
			<ServicePage
				key={id}
				id={id}
				tab={SERVICE_TAB[section] ?? 'settings'}
				setup={section as SetupSection}
			/>
		)
	},
})

const deploymentsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/deployments',
	component: DeploymentsPage,
})

const deploymentRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/deployments/$id',
	component: function DeploymentRoute() {
		const { id } = deploymentRoute.useParams()
		return <DeploymentPage key={id} id={id} />
	},
})

const databasesRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/databases',
	component: DatabasesPage,
})

const databaseRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/databases/$id',
	validateSearch: (s: Record<string, unknown>): { tab?: DatabaseTab } =>
		s.tab === 'settings' ? { tab: 'settings' } : {},
	beforeLoad: ({ params, search }) => {
		if (search.tab === 'settings')
			throw redirect({ to: '/w/$ws/databases/$id/$section', params: { ...params, section: 'settings' } })
	},
	component: function DatabaseRoute() {
		const { id } = databaseRoute.useParams()
		return <DatabasePage key={id} id={id} tab="overview" />
	},
})

const databaseSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/databases/$id/$section',
	beforeLoad: ({ context, params }) => checkSection('database', params.section, context.me, params.ws),
	component: function DatabaseSection() {
		const { id, section } = databaseSectionRoute.useParams()
		return (
			<DatabasePage
				key={id}
				id={id}
				tab={section === 'settings' ? 'settings' : section === 'backups' ? 'backups' : 'overview'}
			/>
		)
	},
})

const ACTORS = new Set(WHO.map(([k]) => k))

const activityRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/activity',
	validateSearch: (s: Record<string, unknown>): { who?: ActorKind } =>
		typeof s.who === 'string' && s.who !== 'all' && ACTORS.has(s.who as ActorKind)
			? { who: s.who as ActorKind }
			: {},
	component: function Activity() {
		const { who } = activityRoute.useSearch()
		return <ActivityPage who={who ?? 'all'} />
	},
})

/** Settings' old section names, and where their contents are now. */
const OLD_SECTIONS: Record<string, string> = {
	members: 'people',
	connections: 'general',
	git: 'github',
	tokens: 'account',
	ai: 'account',
	'ai-assistant': 'assistant',
	notifications: 'alerts',
	installation: 'control/people',
}

/** Settings' older ?tab= names (before the sections had addresses), and where they lead now. */
const OLD_TABS: Record<string, string> = {
	members: 'people',
	integrations: 'general',
	github: 'github',
	tokens: 'account',
	control: 'control',
	'two-step': 'account',
	people: 'control/people',
	workspaces: 'control/workspaces',
}

/** Goes to where an old Settings name's contents are now. */
function toSettings(ws: string, to: string | undefined): void {
	if (!to) return
	const [section, sub] = to.split('/')
	if (sub) throw redirect({ to: '/w/$ws/settings/control/$sub', params: { ws, sub } })
	throw redirect({ to: '/w/$ws/settings/$section', params: { ws, section } })
}

const settingsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/settings',
	validateSearch: (s: Record<string, unknown>): { tab?: string } =>
		typeof s.tab === 'string' ? { tab: s.tab } : {},
	beforeLoad: ({ params, search }) => {
		if (search.tab) toSettings(params.ws, OLD_TABS[search.tab])
	},
	component: function Settings() {
		return <WorkspaceSettings section="general" />
	},
})

const isInstanceAdmin = (me: Me) => !!me.user.instanceAdmin

const settingsSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/settings/$section',
	beforeLoad: ({ context, params }) => {
		toSettings(params.ws, OLD_SECTIONS[params.section])
		if (params.section === 'control') {
			if (!isInstanceAdmin(context.me)) throw notFound()
			return
		}
		if (!(WORKSPACE_SECTIONS as readonly string[]).includes(params.section)) throw notFound()
	},
	component: function SettingsSection() {
		const { section } = settingsSectionRoute.useParams()
		if (section === 'control') return <ControlServerSettings section="updates" />
		return <WorkspaceSettings section={section as WorkspaceSection} />
	},
})

const controlSettingsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/settings/control/$sub',
	beforeLoad: ({ context, params }) => {
		if (!isInstanceAdmin(context.me) || !(CONTROL_SECTIONS as readonly string[]).includes(params.sub))
			throw notFound()
	},
	component: function ControlSettingsSection() {
		const { sub } = controlSettingsRoute.useParams()
		return <ControlServerSettings section={sub as ControlSection} />
	},
})

const backupsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/backups',
	beforeLoad: ({ params }) => {
		throw redirect({ to: '/w/$ws/backups/$section', params: { ...params, section: 'coverage' } })
	},
})

const backupsSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/backups/$section',
	beforeLoad: ({ params }) => {
		if (!BACKUPS_PARTS.some(([id]) => id === params.section)) throw notFound()
	},
	component: function BackupsSection() {
		const { section } = backupsSectionRoute.useParams()
		return <BackupsPage section={section as BackupsPart} />
	},
})

const alertsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/alerts',
	component: () => <AlertsPage />,
})

const alertsHistoryRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/alerts/history',
	component: () => <AlertsPage ended />,
})

const importsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/imports',
	// into: the app (made by Add an app) the move fills.
	validateSearch: (s: Record<string, unknown>): { into?: string } =>
		typeof s.into === 'string' ? { into: s.into } : {},
	component: function Imports() {
		const { into } = importsRoute.useSearch()
		return <ImportsPage into={into} />
	},
})

const importRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/imports/$id',
	component: function Import() {
		const { id } = importRoute.useParams()
		return <ImportPage key={id} id={id} />
	},
})

const uptimeRoute = createRoute({ getParentRoute: () => wsRoute, path: '/uptime', component: UptimePage })

const checkinsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/uptime/checkins',
	component: UptimePage,
})

const checkRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/uptime/$id',
	component: function Check() {
		const { id } = checkRoute.useParams()
		return <CheckPage key={id} id={id} />
	},
})

const restoreRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/backups/restores/$id',
	component: function Restore() {
		const { id } = restoreRoute.useParams()
		return <RestorePage key={id} id={id} />
	},
})

/** The route tree, exported for tests. */
export const routeTree = rootRoute.addChildren([
	setupRoute,
	signInRoute,
	codeRoute,
	inviteRoute,
	resetRoute,
	shellRoute.addChildren([
		indexRoute,
		githubLandingRoute,
		wsRoute.addChildren([
			homeRoute,
			addAppRoute,
			projectsRoute,
			projectRoute,
			projectSectionRoute,
			serviceRoute,
			serviceSectionRoute,
			deploymentsRoute,
			deploymentRoute,
			databasesRoute,
			databaseRoute,
			databaseSectionRoute,
			serversRoute,
			serverRoute,
			serverSectionRoute,
			activityRoute,
			settingsRoute,
			settingsSectionRoute,
			controlSettingsRoute,
			backupsRoute,
			backupsSectionRoute,
			restoreRoute,
			alertsRoute,
			alertsHistoryRoute,
			uptimeRoute,
			importsRoute,
			importRoute,
			checkinsRoute,
			checkRoute,
		]),
	]),
])

/** Builds the dashboard router around a query cache. */
export function makeRouter(queryClient: QueryClient) {
	return createRouter({ routeTree, context: { queryClient }, defaultPreload: false })
}

declare module '@tanstack/react-router' {
	interface Register {
		router: ReturnType<typeof makeRouter>
	}
}
