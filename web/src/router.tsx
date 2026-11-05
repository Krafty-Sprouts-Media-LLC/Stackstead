// Routes. Code-based TanStack Router routes: no file-based route generator,
// so the build has no extra plugin. Screens arrive in Tasks 16 and 17.
import { createRootRoute, createRoute, createRouter, Outlet } from '@tanstack/react-router'
import { HomePage } from './routes/HomePage'
import { NotFoundPage } from './routes/NotFoundPage'

const rootRoute = createRootRoute({
	component: () => <Outlet />,
	notFoundComponent: NotFoundPage,
})

const homeRoute = createRoute({ getParentRoute: () => rootRoute, path: '/', component: HomePage })

/** The dashboard router. */
export const router = createRouter({ routeTree: rootRoute.addChildren([homeRoute]) })

declare module '@tanstack/react-router' {
	interface Register {
		router: typeof router
	}
}
