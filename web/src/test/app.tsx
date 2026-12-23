// Test helpers: render the real router at an address, with fetch answered by
// a table of fake API responses.

import { QueryClientProvider } from '@tanstack/react-query'
import { createMemoryHistory, createRouter, RouterProvider } from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { vi } from 'vitest'
import { TooltipProvider } from '@/components/ui/tooltip'
import { ThemeProvider } from '@/lib/theme'
import { makeQueryClient, onSignedOutPage } from '@/query-client'
import { routeTree } from '@/router'

/**
 * A fake answer: status and JSON body, or text as it is (a step's log), or a
 * stream that is written as the test goes (an assistant answer); headers are
 * sent as given.
 */
export type Reply = {
	status?: number
	body?: unknown
	text?: string
	stream?: ReadableStream<Uint8Array>
	headers?: Record<string, string>
}

/** Builds an API error body like internal/api writes. */
export const apiError = (status: number, code: string, message: string): Reply => ({
	status,
	body: { error: { code, message } },
})

/**
 * Routes "METHOD /path" to a reply (or a function of the request body).
 * Unlisted calls fail the test loudly with a 599.
 */
export function mockApi(routes: Record<string, Reply | ((body: unknown) => Reply | Promise<Reply>)>) {
	const calls: { method: string; path: string; body: unknown }[] = []
	const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
		const path = typeof input === 'string' ? input : input.toString()
		const method = init?.method ?? 'GET'
		const body = init?.body ? JSON.parse(String(init.body)) : undefined
		calls.push({ method, path, body })
		const r = routes[`${method} ${path}`]
		const reply =
			typeof r === 'function'
				? await r(body)
				: (r ?? apiError(599, 'unmocked', `No mock for ${method} ${path}`))
		if (init?.signal?.aborted) throw new DOMException('The request was stopped.', 'AbortError')
		// A stream stops when the request is stopped, as a real fetch does.
		const sig = init?.signal
		const src = reply.stream
		const stream =
			src && sig
				? new ReadableStream<Uint8Array>({
						start(c) {
							const r = src.getReader()
							sig.addEventListener('abort', () =>
								c.error(new DOMException('The request was stopped.', 'AbortError')),
							)
							void (async () => {
								for (;;) {
									const next = await r.read().catch(() => ({ done: true, value: undefined }))
									if (next.done) {
										try {
											c.close()
										} catch {}
										return
									}
									try {
										if (next.value) c.enqueue(next.value)
									} catch {
										return
									}
								}
							})()
						},
					})
				: src
		return new Response(stream ?? reply.text ?? JSON.stringify(reply.body ?? {}), {
			status: reply.status ?? 200,
			headers: reply.headers,
		})
	})
	vi.stubGlobal('fetch', fetchMock)
	return calls
}

/** Renders the app's router at path; returns the router to inspect where it went. */
export function renderAt(path: string) {
	const queryClient = makeQueryClient(
		(codeOwed) => {
			const loc = router.state.location
			if (onSignedOutPage(loc.pathname)) return
			queryClient.clear()
			router.navigate({ to: codeOwed ? '/signin/code' : '/signin', search: { redirect: loc.href } })
		},
		{ retry: false },
	)
	const router = createRouter({
		routeTree,
		context: { queryClient },
		history: createMemoryHistory({ initialEntries: [path] }),
	})
	render(
		<ThemeProvider>
			<QueryClientProvider client={queryClient}>
				<TooltipProvider>
					<RouterProvider router={router} />
				</TooltipProvider>
			</QueryClientProvider>
		</ThemeProvider>,
	)
	return router
}

/** A signed-in person with one workspace. */
export const ME = {
	user: { id: 'u1', email: 'ada@example.com', instanceAdmin: true, totpEnabled: false },
	workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
}

/** Opens a server's fold: its charts, what fills the disk and what it is. */
export async function openHistory() {
	const fold = await screen.findByText('Resource history, storage and what it is')
	await userEvent.click(fold)
}
