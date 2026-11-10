// Test helpers: render the real router at an address, with fetch answered by
// a table of fake API responses.
import { QueryClientProvider } from '@tanstack/react-query'
import { createMemoryHistory, createRouter, RouterProvider } from '@tanstack/react-router'
import { render } from '@testing-library/react'
import { vi } from 'vitest'
import { TooltipProvider } from '@/components/ui/tooltip'
import { makeQueryClient, onSignedOutPage } from '@/query-client'
import { routeTree } from '@/router'

/** A fake answer: status and JSON body, or text as it is (a step's log). */
export type Reply = { status?: number; body?: unknown; text?: string }

/** Builds an API error body like internal/api writes. */
export const apiError = (status: number, code: string, message: string): Reply => ({
	status,
	body: { error: { code, message } },
})

/**
 * Routes "METHOD /path" to a reply (or a function of the request body).
 * Unlisted calls fail the test loudly with a 599.
 */
export function mockApi(routes: Record<string, Reply | ((body: unknown) => Reply)>) {
	const calls: { method: string; path: string; body: unknown }[] = []
	const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
		const path = typeof input === 'string' ? input : input.toString()
		const method = init?.method ?? 'GET'
		const body = init?.body ? JSON.parse(String(init.body)) : undefined
		calls.push({ method, path, body })
		const r = routes[`${method} ${path}`]
		const reply =
			typeof r === 'function' ? r(body) : (r ?? apiError(599, 'unmocked', `No mock for ${method} ${path}`))
		return new Response(reply.text ?? JSON.stringify(reply.body ?? {}), { status: reply.status ?? 200 })
	})
	vi.stubGlobal('fetch', fetchMock)
	return calls
}

/** Renders the app's router at path; returns the router to inspect where it went. */
export function renderAt(path: string) {
	const queryClient = makeQueryClient(
		() => {
			const loc = router.state.location
			if (onSignedOutPage(loc.pathname)) return
			queryClient.clear()
			router.navigate({ to: '/signin', search: { redirect: loc.href } })
		},
		{ retry: false },
	)
	const router = createRouter({
		routeTree,
		context: { queryClient },
		history: createMemoryHistory({ initialEntries: [path] }),
	})
	render(
		<QueryClientProvider client={queryClient}>
			<TooltipProvider>
				<RouterProvider router={router} />
			</TooltipProvider>
		</QueryClientProvider>,
	)
	return router
}

/** A signed-in person with one workspace. */
export const ME = {
	user: { id: 'u1', email: 'ada@example.com', instanceAdmin: true, totpEnabled: false },
	workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
}
