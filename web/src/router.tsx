// Routes. Code-based TanStack Router routes: no file-based route generator,
// so the build has no extra plugin. Dashboard pages sit inside the shell;
// signed-out screens (setup, sign in, invites) arrive with #13 outside it.
import { createRootRoute, createRoute, createRouter, Outlet } from '@tanstack/react-router'
import { HomePage } from './routes/HomePage'
import { NotFoundPage } from './routes/NotFoundPage'
import { Shell } from './shell/shell'

const rootRoute = createRootRoute({
	component: () => <Outlet />,
	notFoundComponent: () => (
		<Shell>
			<NotFoundPage />
		</Shell>
	),
})

const shellRoute = createRoute({
	getParentRoute: () => rootRoute,
	id: 'shell',
	component: () => (
		<Shell>
			<Outlet />
		</Shell>
	),
})

const homeRoute = createRoute({ getParentRoute: () => shellRoute, path: '/', component: HomePage })

/** The dashboard router. */
export const router = createRouter({
	routeTree: rootRoute.addChildren([shellRoute.addChildren([homeRoute])]),
})

declare module '@tanstack/react-router' {
	interface Register {
		router: typeof router
	}
}
