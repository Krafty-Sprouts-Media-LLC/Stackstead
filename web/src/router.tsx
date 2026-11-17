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
import { RANGES } from './components/kit'
import { Button } from './components/ui/button'
import { ActivityPage, WHO } from './routes/ActivityPage'
import { CodePage } from './routes/auth/CodePage'
import { InvitePage } from './routes/auth/InvitePage'
import { Loading } from './routes/auth/Loading'
import { ResetPage } from './routes/auth/ResetPage'
import { SetupPage } from './routes/auth/SetupPage'
import { SignInPage } from './routes/auth/SignInPage'
import { DatabasePage, type DatabaseTab } from './routes/databases/DatabasePage'
import { DatabasesPage } from './routes/databases/DatabasesPage'
import { DeploymentPage } from './routes/deployments/DeploymentPage'
import { DeploymentsPage } from './routes/deployments/DeploymentsPage'
import { HomePage } from './routes/HomePage'
import { NotFoundPage } from './routes/NotFoundPage'
import { NoWorkspacePage } from './routes/NoWorkspacePage'
import { ProjectPage } from './routes/projects/ProjectPage'
import { ProjectsPage } from './routes/projects/ProjectsPage'
import { ServerPage, type ServerTab } from './routes/servers/ServerPage'
import { ServersPage } from './routes/servers/ServersPage'
import { ServicePage, type ServiceTab } from './routes/services/ServicePage'
import { GitHubLanding, type GitHubReturn } from './routes/settings/GitHubLanding'
import { SettingsPage, type SettingsTab } from './routes/settings/SettingsPage'
import { WorkspaceGate } from './routes/WorkspaceGate'
import { Shell } from './shell/shell'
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

const RANGE_KEYS = new Set<string>(RANGES)

const serverRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/servers/$id',
	validateSearch: (s: Record<string, unknown>): { tab?: ServerTab; range?: MetricsRange } => ({
		tab: s.tab === 'settings' ? 'settings' : undefined,
		range: typeof s.range === 'string' && RANGE_KEYS.has(s.range) ? (s.range as MetricsRange) : undefined,
	}),
	component: function ServerRoute() {
		const { id } = serverRoute.useParams()
		const { tab, range } = serverRoute.useSearch()
		return <ServerPage key={id} id={id} tab={tab ?? 'overview'} range={range ?? '24h'} />
	},
})

const projectsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/projects',
	component: ProjectsPage,
})

const projectRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/projects/$id',
	validateSearch: (s: Record<string, unknown>): { env?: string } => ({ env: str(s.env) }),
	component: function ProjectRoute() {
		const { id } = projectRoute.useParams()
		const { env } = projectRoute.useSearch()
		return <ProjectPage key={id} id={id} env={env} />
	},
})

const SERVICE_TABS = new Set<string>(['deployments', 'logs', 'settings', 'runs'])

const serviceRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/services/$id',
	validateSearch: (s: Record<string, unknown>): { tab?: ServiceTab } =>
		typeof s.tab === 'string' && SERVICE_TABS.has(s.tab) ? { tab: s.tab as ServiceTab } : {},
	component: function ServiceRoute() {
		const { id } = serviceRoute.useParams()
		const { tab } = serviceRoute.useSearch()
		return <ServicePage key={id} id={id} tab={tab ?? 'overview'} />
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
	component: function DatabaseRoute() {
		const { id } = databaseRoute.useParams()
		const { tab } = databaseRoute.useSearch()
		return <DatabasePage key={id} id={id} tab={tab ?? 'overview'} />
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

const SETTINGS_TABS = new Set<string>([
	'members',
	'integrations',
	'github',
	'tokens',
	'control',
	'people',
	'two-step',
	'workspaces',
])

const settingsRoute = createRoute({
	getParentRoute: () => wsRoute,
	path: '/settings',
	validateSearch: (s: Record<string, unknown>): { tab?: SettingsTab } =>
		typeof s.tab === 'string' && SETTINGS_TABS.has(s.tab) ? { tab: s.tab as SettingsTab } : {},
	component: function Settings() {
		const { tab } = settingsRoute.useSearch()
		return <SettingsPage tab={tab} />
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
			projectsRoute,
			projectRoute,
			serviceRoute,
			deploymentsRoute,
			deploymentRoute,
			databasesRoute,
			databaseRoute,
			serversRoute,
			serverRoute,
			activityRoute,
			settingsRoute,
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
