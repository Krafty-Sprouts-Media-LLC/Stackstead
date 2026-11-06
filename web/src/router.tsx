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
	Outlet,
	redirect,
	useRouter,
} from '@tanstack/react-router'
import type { Me } from './api/types'
import { AuthLayout, FormError } from './auth/layout'
import { isSignedOut, meQuery, safeRedirect, setupStatusQuery } from './auth/session'
import { Button } from './components/ui/button'
import { CodePage } from './routes/auth/CodePage'
import { InvitePage } from './routes/auth/InvitePage'
import { Loading } from './routes/auth/Loading'
import { ResetPage } from './routes/auth/ResetPage'
import { SetupPage } from './routes/auth/SetupPage'
import { SignInPage } from './routes/auth/SignInPage'
import { HomePage } from './routes/HomePage'
import { NotFoundPage } from './routes/NotFoundPage'
import { Shell } from './shell/shell'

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
		if (!(await currentUser(context.queryClient)))
			throw redirect({ to: '/signin', search: { redirect: location.href } })
	},
	errorComponent: Unreachable,
	component: () => (
		<Shell>
			<Outlet />
		</Shell>
	),
})

const homeRoute = createRoute({ getParentRoute: () => shellRoute, path: '/', component: HomePage })

/** The route tree, exported for tests. */
export const routeTree = rootRoute.addChildren([
	setupRoute,
	signInRoute,
	codeRoute,
	inviteRoute,
	resetRoute,
	shellRoute.addChildren([homeRoute]),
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
