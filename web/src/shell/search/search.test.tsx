// Tests for Find anything: it opens with Ctrl K and the sidebar button, shows
// what waits for you and the last places with nothing typed, groups what it
// finds, opens a whole commit at once, shows a service's sections on Tab
// (never Delete), and says what it looked through when nothing matches.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const group = (
	kind: string,
	total: number,
	items: { id: string; label: string; hint?: string; state?: string; to: string }[],
) => ({
	kind,
	total,
	items: items.map((i) => ({ hint: '', ...i })),
})

const looked = { services: 11, servers: 4, deployments: 37, people: 3, projects: 3 }

function api(extra: Record<string, Reply> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=50`]: {
			body: {
				deployments: [
					{
						id: 'd2',
						serviceIds: ['s2'],
						serviceNames: ['portal-web'],
						projectId: 'p1',
						projectName: 'Customer Portal',
						environmentId: 'e1',
						environmentName: 'production',
						status: 'failed',
						createdAt: '2026-11-10T22:00:00Z',
						commit: 'abc',
						commitMessage: '',
						tag: '1',
						label: '',
						trigger: 'git',
						startedBy: 'ada',
						source: 'git',
					},
				],
			},
		},
		[`GET ${W}/activity?limit=5`]: { body: { items: [] } },
		...extra,
	})
}

const open = async () => {
	await screen.findByRole('navigation', { name: 'Stackstead' })
	await userEvent.keyboard('{Control>}k{/Control}')
	return screen.findByRole('dialog', { name: 'Find anything' })
}

describe('Find anything', () => {
	it('Ctrl K opens it and Escape closes it', async () => {
		api()
		renderAt('/w1')
		const dialog = await open()
		expect(within(dialog).getByRole('combobox')).toHaveFocus()
		await userEvent.keyboard('{Escape}')
		await waitFor(() =>
			expect(screen.queryByRole('dialog', { name: 'Find anything' })).not.toBeInTheDocument(),
		)
	})

	it('with nothing typed it shows Go to (the pages) and Do', async () => {
		api()
		renderAt('/w1')
		const dialog = await open()
		const goTo = await within(dialog).findByRole('group', { name: 'Go to' })
		expect(within(goTo).getByRole('option', { name: /^Apps/ })).toBeInTheDocument()
		const doGroup = within(dialog).getByRole('group', { name: 'Do' })
		expect(within(doGroup).getByRole('option', { name: /^Add an app/ })).toBeInTheDocument()
		expect(within(doGroup).getByRole('option', { name: /^Add a server/ })).toBeInTheDocument()
		expect(within(doGroup).getByRole('option', { name: /^Ask the assistant/ })).toBeInTheDocument()
	})

	it('typing groups what it finds, five each, and says how many more', async () => {
		api({
			[`GET ${W}/search?q=api`]: {
				body: {
					query: 'api',
					groups: [
						group(
							'services',
							8,
							[1, 2, 3, 4, 5].map((n) => ({
								id: `s${n}`,
								label: `api-${n}`,
								state: 'running',
								to: `/w1/services/s${n}`,
							})),
						),
						group('people', 0, []),
					],
					looked,
				},
			},
		})
		renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'api')
		const parts = await within(dialog).findByRole('group', { name: 'Parts' })
		expect(within(parts).getAllByRole('option')).toHaveLength(5)
		expect(within(parts).getByText('3 more')).toBeInTheDocument()
		expect(within(dialog).queryByRole('group', { name: 'People' })).not.toBeInTheDocument()
	})

	it('a whole commit opens its deployment at once', async () => {
		api({
			[`GET ${W}/search?q=e5d9a40`]: {
				body: {
					query: 'e5d9a40',
					exact: { kind: 'deployment', id: 'd9', to: '/w1/deployments/d9' },
					groups: [],
					looked,
				},
			},
			[`GET ${W}/deployments/d9`]: {
				status: 404,
				body: { error: { code: 'not_found', message: 'Not found.' } },
			},
		})
		const router = renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'e5d9a40{Enter}')
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/deployments/d9'))
	})

	// #2323: after the pause, the first row is the log search, and Enter ran it.
	it('a whole commit opens its deployment after a pause too', async () => {
		const exact = { kind: 'deployment', id: 'd9', to: '/w1/deployments/d9' }
		const calls = api({
			[`GET ${W}/search?q=e5d9a40`]: { body: { query: 'e5d9a40', exact, groups: [], looked } },
			[`GET ${W}/deployments/d9`]: {
				status: 404,
				body: { error: { code: 'not_found', message: 'Not found.' } },
			},
		})
		const router = renderAt('/w1')
		const dialog = await open()
		const box = within(dialog).getByRole('combobox')
		await userEvent.type(box, 'e5d9a40')
		await within(dialog).findByRole('option', { name: /Search logs in every app/ })
		await userEvent.type(box, '{Enter}')
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/deployments/d9'))
		expect(calls.some((c) => c.path.includes('/logs?'))).toBe(false)
	})

	// #2324: it looked like a search that found nothing.
	it('says when the logs could not be searched', async () => {
		api({
			[`GET ${W}/search?q=timeout`]: { body: { query: 'timeout', groups: [], looked } },
			[`GET ${W}/logs?q=timeout`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'The server did not answer.' } },
			},
		})
		renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'timeout')
		await userEvent.click(await within(dialog).findByRole('option', { name: /Search logs in every app/ }))
		expect(await within(dialog).findByText(/The logs could not be searched\./)).toBeInTheDocument()
	})

	it('Tab on a service shows its sections and Deploy, never Delete', async () => {
		api({
			[`GET ${W}/search?q=book`]: {
				body: {
					query: 'book',
					groups: [
						group('services', 1, [{ id: 's1', label: 'booking-api', state: 'running', to: '/w1/apps/p1' }]),
					],
					looked,
				},
			},
		})
		renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'book')
		const service = await within(dialog).findByRole('option', { name: /booking-api/ })
		// Logs sits above Services once three characters are typed; move onto the service.
		await userEvent.keyboard('{ArrowDown}')
		expect(service).toHaveAttribute('aria-selected', 'true')
		await userEvent.keyboard('{Tab}')
		const acts = await within(dialog).findByRole('group', { name: 'What to do with booking-api' })
		expect(within(acts).getByRole('option', { name: /^Variables/ })).toBeInTheDocument()
		expect(within(acts).getByRole('option', { name: /^Deploy…/ })).toBeInTheDocument()
		expect(within(acts).queryByRole('option', { name: /Delete/ })).not.toBeInTheDocument()
	})

	it('nothing found says "Nothing called that." and offers to ask the assistant', async () => {
		api({ [`GET ${W}/search?q=zzz`]: { body: { query: 'zzz', groups: [], looked } } })
		renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'zzz')
		expect(await within(dialog).findByText('Nothing called that.')).toBeInTheDocument()
		expect(within(dialog).getByRole('option', { name: /Ask the assistant: "zzz"/ })).toBeInTheDocument()
	})

	it('a failing search says it could not search, not "nothing"', async () => {
		api({
			[`GET ${W}/search?q=boom`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'boom')
		expect(await within(dialog).findByText(/Could not search/)).toBeInTheDocument()
		expect(within(dialog).queryByText(/Nothing called that/)).not.toBeInTheDocument()
	})
})

describe('Find anything: Logs', () => {
	it('shows the Logs group only from 3 characters', async () => {
		api({
			[`GET ${W}/search?q=to`]: { body: { query: 'to', groups: [], looked } },
			[`GET ${W}/search?q=tom`]: { body: { query: 'tom', groups: [], looked } },
		})
		renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'to')
		await waitFor(() => expect(within(dialog).queryByText(/Nothing called that/)).toBeInTheDocument())
		expect(within(dialog).queryByRole('group', { name: 'Logs' })).not.toBeInTheDocument()
		await userEvent.type(within(dialog).getByRole('combobox'), 'm')
		expect(await within(dialog).findByRole('group', { name: 'Logs' })).toBeInTheDocument()
		expect(
			within(dialog).getByRole('option', { name: /Search logs in every app for "tom"/ }),
		).toBeInTheDocument()
		expect(within(dialog).getByText('Last 24 hours')).toBeInTheDocument()
	})

	it('does not request logs while typing; one request when Search logs is chosen', async () => {
		const calls = api({
			[`GET ${W}/search?q=timeout`]: { body: { query: 'timeout', groups: [], looked } },
		})
		renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'timeout')
		await within(dialog).findByRole('group', { name: 'Logs' })
		expect(calls.some((c) => c.path.includes('/logs?'))).toBe(false)
		const real = globalThis.fetch
		globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = typeof input === 'string' ? input : input.toString()
			if (path.startsWith(`${W}/logs?`)) {
				calls.push({ method: init?.method ?? 'GET', path, body: undefined })
				return new Response(
					JSON.stringify({
						hits: [
							{
								appId: 'p1',
								appSlug: 'telema',
								app: 'Telema',
								partName: 'Worker',
								part: 'worker1',
								matches: 14,
								newestAt: new Date(Date.now() - 3 * 60_000).toISOString(),
							},
						],
						missing: [{ serverId: 'sv2', name: 'apps-02' }],
					}),
					{ status: 200 },
				)
			}
			return real(input, init)
		}) as typeof fetch
		await userEvent.click(
			within(dialog).getByRole('option', { name: /Search logs in every app for "timeout"/ }),
		)
		await waitFor(() => expect(calls.filter((c) => c.path.startsWith(`${W}/logs?`))).toHaveLength(1))
		expect(await within(dialog).findByText(/Telema, Worker: 14 lines/)).toBeInTheDocument()
		expect(within(dialog).getByText(/newest 3 min ago/)).toBeInTheDocument()
		expect(
			within(dialog).getByText(/apps-02 is not connected; its apps were not searched/),
		).toBeInTheDocument()
	})

	it('Open goes to the app Logs tab with part, q and from', async () => {
		api({
			[`GET ${W}/search?q=timeout`]: { body: { query: 'timeout', groups: [], looked } },
		})
		const router = renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'timeout')
		await within(dialog).findByRole('group', { name: 'Logs' })
		const newest = '2026-11-25T13:58:00.000Z'
		const real = globalThis.fetch
		globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = typeof input === 'string' ? input : input.toString()
			if (path.startsWith(`${W}/logs?`)) {
				return new Response(
					JSON.stringify({
						hits: [
							{
								appId: 'p1',
								appSlug: 'telema',
								app: 'Telema',
								partName: 'Worker',
								part: 'worker1',
								matches: 14,
								newestAt: newest,
							},
						],
						missing: [],
					}),
					{ status: 200 },
				)
			}
			return real(input, init)
		}) as typeof fetch
		await userEvent.click(
			within(dialog).getByRole('option', { name: /Search logs in every app for "timeout"/ }),
		)
		const openBtn = await within(dialog).findByRole('button', { name: 'Open' })
		await userEvent.click(openBtn)
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/apps/telema/logs'))
		expect(router.state.location.href).toMatch(/part=Worker/)
		expect(router.state.location.href).toMatch(/q=timeout/)
		expect(router.state.location.href).toContain(encodeURIComponent(newest))
	})

	it('closing the palette cancels the logs request', async () => {
		api({
			[`GET ${W}/search?q=timeout`]: { body: { query: 'timeout', groups: [], looked } },
		})
		renderAt('/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'timeout')
		await within(dialog).findByRole('group', { name: 'Logs' })
		let aborted = false
		const real = globalThis.fetch
		globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = typeof input === 'string' ? input : input.toString()
			if (path.startsWith(`${W}/logs?`)) {
				await new Promise<void>((resolve, reject) => {
					const onAbort = () => {
						aborted = true
						reject(new DOMException('The request was stopped.', 'AbortError'))
					}
					if (init?.signal?.aborted) return onAbort()
					init?.signal?.addEventListener('abort', onAbort)
					setTimeout(resolve, 5_000)
				})
			}
			return real(input, init)
		}) as typeof fetch
		await userEvent.click(
			within(dialog).getByRole('option', { name: /Search logs in every app for "timeout"/ }),
		)
		await userEvent.keyboard('{Escape}')
		await waitFor(() =>
			expect(screen.queryByRole('dialog', { name: 'Find anything' })).not.toBeInTheDocument(),
		)
		await waitFor(() => expect(aborted).toBe(true))
	})
})

describe('Find anything, final review', () => {
	it('Enter typed before the pause opens the first thing found, not what was on screen', async () => {
		api({
			[`GET ${W}/search?q=api`]: {
				body: {
					query: 'api',
					groups: [
						group('services', 1, [{ id: 's1', label: 'booking-api', state: 'running', to: '/w1/apps/p1' }]),
					],
					looked,
				},
			},
		})
		const router = renderAt('/w1')
		const dialog = await open()
		await within(dialog).findByRole('group', { name: 'Go to' })
		await userEvent.type(within(dialog).getByRole('combobox'), 'api{Enter}')
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/apps/p1'))
	})
})
