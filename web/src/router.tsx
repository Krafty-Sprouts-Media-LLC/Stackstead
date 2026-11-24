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
import { RANGES } from '@/components/ranges'
import { ActivityPage } from '@/screens/activity/ActivityPage'
import { AddressesPage } from '@/screens/addresses/AddressesPage'
import { AlertsPage } from '@/screens/alerts/AlertsPage'
import { AddAppPage } from '@/screens/apps/AddAppPage'
import { AppPage } from '@/screens/apps/AppPage'
import { APP_SECTIONS, ProjectPage, type ProjectSection as ProjectPart } from '@/screens/apps/AppSection'
import { AppsPage } from '@/screens/apps/AppsPage'
import { CodePage } from '@/screens/auth/CodePage'
import { InvitePage } from '@/screens/auth/InvitePage'
import { Loading } from '@/screens/auth/Loading'
import { NoWorkspacePage } from '@/screens/auth/NoWorkspacePage'
import { ResetPage } from '@/screens/auth/ResetPage'
import { SetupPage } from '@/screens/auth/SetupPage'
import { SignInPage } from '@/screens/auth/SignInPage'
import { BackupsPage } from '@/screens/backups/BackupsPage'
import { RestorePage } from '@/screens/backups/RestorePage'
import { DatabasePage } from '@/screens/databases/DatabasePage'
import { DatabasesPage } from '@/screens/databases/DatabasesPage'
import { DeploymentPage } from '@/screens/deployments/DeploymentPage'
import { DeploymentsPage } from '@/screens/deployments/DeploymentsPage'
import { HomePage } from '@/screens/home/HomePage'
import { ImportPage } from '@/screens/imports/ImportPage'
import { ImportsPage } from '@/screens/imports/ImportsPage'
import { NotFoundPage } from '@/screens/misc/NotFoundPage'
import { WorkspaceGate } from '@/screens/misc/WorkspaceGate'
import { AddServerPage } from '@/screens/servers/AddServerPage'
import { ServerByName } from '@/screens/servers/ServerByName'
import { ServerPage as ServerOverview } from '@/screens/servers/ServerPage'
import { ServerPage, type ServerTab } from '@/screens/servers/ServerSection'
import { ServersPage } from '@/screens/servers/ServersPage'
import { GitHubLanding, type GitHubReturn } from '@/screens/settings/GitHubLanding'
import { ControlPage, type ControlTab } from '@/screens/settings/ws/ControlPage'
import { CONTROL_SECTIONS, type ControlSection } from '@/screens/settings/ws/ControlServerSettings'
import {
	WORKSPACE_SECTIONS,
	type WorkspaceSection,
	WorkspaceSettings,
} from '@/screens/settings/ws/WorkspaceSettings'
import type { Me, MetricsRange } from './api/types'
import { AuthLayout, FormError } from './auth/layout'
import { isSignedOut, meQuery, safeRedirect, setupStatusQuery } from './auth/session'
import { Button } from './components/ui/button'
import { Shell } from './shell/shell'
import { type SectionKind, THINGS, visibleSections } from './shell/things'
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
function checkSection(kind: SectionKind, section: string, me: Me, ws: string) {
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
		if (w) throw redirect({ to: '/$ws', params: { ws: w.id } })
	},
	component: NoWorkspacePage,
})

/** Everything inside one workspace: /<its short name>/... (issue 453). */
const wsRoute = createRoute({
	getParentRoute: () => shellRoute,
	path: '/$ws',
	beforeLoad: ({ context, params }) => {
		if (!context.me.workspaces.some((w) => w.id === params.ws)) throw notFound()
		rememberWorkspace(params.ws)
	},
	component: WorkspaceGate,
})

const homeRoute = createRoute({ getParentRoute: () => wsRoute, path: '/', component: HomePage })

const addServerRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/new/server',
	validateSearch: (s: Record<string, unknown>): { name?: string } => ({ name: str(s.name) }),
	component: function AddServer() {
		const { name } = addServerRoute.useSearch()
		return <AddServerPage name={name} />
	},
})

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
	component: ServersPage,
})

const RANGE_KEYS = new Set<string>(RANGES.map(([r]) => r))

const serverRange = (s: Record<string, unknown>): { range?: MetricsRange } => ({
	range: typeof s.range === 'string' && RANGE_KEYS.has(s.range) ? (s.range as MetricsRange) : undefined,
})

const serverRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/servers/$id',
	validateSearch: serverRange,
	component: function ServerRoute() {
		const { id: key } = serverRoute.useParams()
		const { range } = serverRoute.useSearch()
		return (
			<ServerByName name={key}>
				{(id) => <ServerOverview key={id} id={id} range={range ?? '24h'} />}
			</ServerByName>
		)
	},
})

const serverSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/servers/$id/$section',
	validateSearch: (s: Record<string, unknown>): { sec?: string } => ({ sec: str(s.sec) }),
	beforeLoad: ({ context, params }) => checkSection('server', params.section, context.me, params.ws),
	component: function ServerSection() {
		const { id: key, section } = serverSectionRoute.useParams()
		const { sec } = serverSectionRoute.useSearch()
		return (
			<ServerByName name={key}>
				{(id) => <ServerPage key={id} id={id} tab={section as ServerTab} sec={sec} />}
			</ServerByName>
		)
	},
})

const projectsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/apps',
	component: AppsPage,
})

const projectRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/apps/$id',
	validateSearch: (s: Record<string, unknown>): { env?: string } => ({ env: str(s.env) }),
	component: function ProjectRoute() {
		const { id } = projectRoute.useParams()
		const { env } = projectRoute.useSearch()
		return <AppPage key={id} id={id} env={env} />
	},
})

/** An app's tabs only developers and above open (they show output, secrets or controls). */
const DEV_TABS = new Set(['logs', 'terminal', 'variables', 'domains', 'settings'])

const projectSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/apps/$id/$section',
	validateSearch: (
		s: Record<string, unknown>,
	): { env?: string; part?: string; sec?: string; at?: string } => ({
		env: str(s.env),
		part: str(s.part),
		sec: str(s.sec),
		// Logs open at this moment (an alert's "See its logs from then").
		at: str(s.at),
	}),
	beforeLoad: ({ context, params }) => {
		if (!(APP_SECTIONS as readonly string[]).includes(params.section)) throw notFound()
		const role = context.me.workspaces.find((w) => w.id === params.ws)?.role
		if (DEV_TABS.has(params.section) && !(role && role !== 'viewer')) throw notFound()
	},
	component: function ProjectSection() {
		const { id, section } = projectSectionRoute.useParams()
		const { env, part, sec } = projectSectionRoute.useSearch()
		return <ProjectPage key={id} id={id} env={env} part={part} sec={sec} section={section as ProjectPart} />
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

const activityRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/activity',
	component: ActivityPage,
})

const settingsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/settings',
	component: function Settings() {
		return <WorkspaceSettings section="general" />
	},
})

const isInstanceAdmin = (me: Me) => !!me.user.instanceAdmin

const settingsSectionRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/settings/$section',
	beforeLoad: ({ params }) => {
		if (!(WORKSPACE_SECTIONS as readonly string[]).includes(params.section)) throw notFound()
	},
	component: function SettingsSection() {
		const { section } = settingsSectionRoute.useParams()
		return <WorkspaceSettings section={section as WorkspaceSection} />
	},
})

const controlRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/control',
	beforeLoad: ({ context }) => {
		if (!isInstanceAdmin(context.me)) throw notFound()
	},
	component: () => <ControlPage tab="overview" />,
})

const CONTROL_TABS = new Set(['terminal', 'settings'])

const controlTabRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/control/$tab',
	validateSearch: (s: Record<string, unknown>): { sec?: ControlSection } =>
		typeof s.sec === 'string' && (CONTROL_SECTIONS as readonly string[]).includes(s.sec)
			? { sec: s.sec as ControlSection }
			: {},
	beforeLoad: ({ context, params }) => {
		if (!isInstanceAdmin(context.me) || !CONTROL_TABS.has(params.tab)) throw notFound()
	},
	component: function ControlTabRoute() {
		const { tab } = controlTabRoute.useParams()
		const { sec } = controlTabRoute.useSearch()
		return <ControlPage tab={tab as ControlTab} sec={sec} />
	},
})

const backupsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/backups',
	validateSearch: (s: Record<string, unknown>): { app?: string } => ({ app: str(s.app) }),
	component: function Backups() {
		const { app } = backupsRoute.useSearch()
		return <BackupsPage app={app} />
	},
})

const alertsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/alerts',
	component: () => <AlertsPage />,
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

const addressesRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/addresses',
	validateSearch: (s: Record<string, unknown>): { open?: string; needs?: string } => ({
		open: str(s.open),
		needs: s.needs === '1' || s.needs === 1 ? '1' : undefined,
	}),
	component: function Addresses() {
		const { open, needs } = addressesRoute.useSearch()
		return <AddressesPage open={open} needs={needs === '1'} />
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
			addServerRoute,
			projectsRoute,
			projectRoute,
			projectSectionRoute,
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
			controlRoute,
			controlTabRoute,
			backupsRoute,
			restoreRoute,
			alertsRoute,
			addressesRoute,
			importsRoute,
			importRoute,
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
