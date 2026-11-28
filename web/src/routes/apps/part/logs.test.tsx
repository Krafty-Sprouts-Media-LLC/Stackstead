// Phase 8 rest Task 5: Every part search on the Logs tab — matches over time,
// counts per part, missing servers, and address parameters for Find anything.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const FROM = '2026-11-25T13:00:00.000Z'
const TO = '2026-11-25T14:00:00.000Z'

const WEB = {
	id: 'web1',
	name: 'Web',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/acme/web',
	tag: '1',
	groupId: null,
}
const WORKER = {
	id: 'worker1',
	name: 'Worker',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/acme/worker',
	tag: '1',
	groupId: null,
}

const projects = {
	body: {
		projects: [
			{
				id: 'p1',
				slug: 'telema',
				name: 'Telema',
				createdAt: '2026-11-01T10:00:00Z',
				environments: [
					{
						id: 'e1',
						name: 'production',
						serverId: 'sv1',
						serverName: 'apps-01',
						services: [WEB, WORKER],
					},
				],
			},
		],
	},
}

const serviceBody = (s: typeof WEB) => ({
	body: {
		...s,
		environmentId: 'e1',
		projectId: 'p1',
		settings: { replicas: 1, port: 3000 },
		liveSettings: null,
		createdAt: '2026-11-01T10:00:00Z',
	},
})

const buckets = [
	{ at: '2026-11-25T13:00:00.000Z', matches: 2, errors: 0 },
	{ at: '2026-11-25T13:02:00.000Z', matches: 4, errors: 1 },
	{ at: '2026-11-25T13:04:00.000Z', matches: 11, errors: 6 },
]

const projectPage = {
	lines: [
		{
			at: '2026-11-25T13:58:00.000Z',
			stream: 'stderr',
			text: 'Error: timeout waiting for Redis',
			container: 'c1',
			level: 'error',
			cursor: '2026-11-25.1',
			serviceId: 'worker1',
		},
	],
	buckets,
	counts: [
		{ serviceId: 'worker1', errors: 12, warnings: 1, matches: 13 },
		{ serviceId: 'web1', errors: 0, warnings: 0, matches: 0 },
	],
	missing: [{ serverId: 'sv2', name: 'apps-02' }],
	next: '',
}

function api(extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'developer' }] },
		},
		[`GET ${W}/projects`]: projects,
		[`GET ${W}/services/web1`]: serviceBody(WEB),
		[`GET ${W}/services/worker1`]: serviceBody(WORKER),
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/services/web1/logs/counts?range=24h`]: {
			body: { range: '24h', stepSeconds: 900, times: [], errors: [], warns: [] },
		},
		[`GET ${W}/services/worker1/logs/counts?range=24h`]: {
			body: { range: '24h', stepSeconds: 900, times: [], errors: [], warns: [] },
		},
		...extra,
	})
}

/** Answers project log searches (path includes ?). */
function mockProjectSearch(calls: { method: string; path: string }[], body = projectPage) {
	const real = globalThis.fetch
	globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
		const path = typeof input === 'string' ? input : input.toString()
		if (path.startsWith(`${W}/projects/p1/logs?`)) {
			calls.push({ method: init?.method ?? 'GET', path })
			return new Response(JSON.stringify(body), { status: 200 })
		}
		return real(input, init)
	}) as typeof fetch
}

describe('Logs tab: Every part', () => {
	it('on Every part with a search, the chart shows one bar per bucket and red where errors are most', async () => {
		const calls = api()
		mockProjectSearch(calls)
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByRole('radio', { name: 'Every part' })).toHaveAttribute('aria-checked', 'true')
		fireEvent.change(screen.getByLabelText('Search for'), { target: { value: 'timeout' } })
		fireEvent.click(screen.getByRole('button', { name: 'Search' }))
		await waitFor(() => expect(calls.some((c) => c.path.startsWith(`${W}/projects/p1/logs?`))).toBe(true))
		const chart = await screen.findByRole('group', { name: /Matches over/ })
		const bars = within(chart).getAllByRole('button')
		expect(bars).toHaveLength(3)
		// The busiest-error bar is marked as mostly errors (red).
		expect(bars[2]).toHaveAttribute('data-mostly-errors', 'true')
		expect(bars[0]).not.toHaveAttribute('data-mostly-errors')
	})

	it('"12 errors in Worker" appears and clicking it chooses Worker and Errors', async () => {
		const calls = api()
		mockProjectSearch(calls)
		const router = renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.click(await screen.findByRole('button', { name: 'Search' }))
		const count = await screen.findByRole('button', { name: /12 errors in Worker/ })
		await userEvent.click(count)
		await waitFor(() => expect(router.state.location.href).toMatch(/part=Worker/))
		expect(router.state.location.href).toMatch(/level=error/)
		expect(await screen.findByLabelText('Level')).toHaveValue('error')
	})

	it('clicking a bar sets from/to to that bucket', async () => {
		const calls = api()
		mockProjectSearch(calls)
		renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.click(await screen.findByRole('button', { name: 'Search' }))
		const chart = await screen.findByRole('group', { name: /Matches over/ })
		const bars = within(chart).getAllByRole('button')
		await userEvent.click(bars[1])
		await waitFor(() => {
			const last = [...calls].reverse().find((c) => c.path.startsWith(`${W}/projects/p1/logs?`))
			expect(last).toBeTruthy()
			const url = new URL(last?.path ?? '', 'http://x')
			expect(url.searchParams.get('from')).toBe(buckets[1].at)
			expect(url.searchParams.get('to')).toBe(buckets[2].at)
		})
	})

	it('a missing server shows it is not connected', async () => {
		const calls = api()
		mockProjectSearch(calls)
		renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.click(await screen.findByRole('button', { name: 'Search' }))
		expect(await screen.findByText('apps-02 is not connected; its lines are not here')).toBeInTheDocument()
	})

	it('the range picker keeps its five choices with the last hour default', async () => {
		api()
		renderAt('/w1/apps/telema/logs?part=all')
		const range = await screen.findByLabelText('In')
		expect(range).toHaveValue('0')
		const labels = [...range.querySelectorAll('option')].map((o) => o.textContent)
		expect(labels).toEqual([
			'the last hour',
			'the last 6 hours',
			'the last day',
			'the last 7 days',
			'the last 14 days',
		])
	})

	it('?q=timeout&from=… opens with the search filled', async () => {
		const calls = api()
		mockProjectSearch(calls)
		renderAt(
			`/w1/apps/telema/logs?part=all&q=timeout&from=${encodeURIComponent(FROM)}&to=${encodeURIComponent(TO)}`,
		)
		expect(await screen.findByLabelText('Search for')).toHaveValue('timeout')
		await waitFor(() => expect(calls.some((c) => c.path.startsWith(`${W}/projects/p1/logs?`))).toBe(true))
		const url = new URL(
			calls.find((c) => c.path.startsWith(`${W}/projects/p1/logs?`))?.path ?? '',
			'http://x',
		)
		expect(url.searchParams.get('q')).toBe('timeout')
		expect(url.searchParams.get('from')).toBe(FROM)
		expect(url.searchParams.get('to')).toBe(TO)
	})
})

describe('Logs tab: a part that never ran (#896)', () => {
	it('shows what the failed copy wrote, kept with its failed deploy', async () => {
		const NEW = { ...WEB, status: 'new' }
		api({
			[`GET ${W}/services/web1`]: serviceBody(NEW),
			[`GET ${W}/services/web1/deployments`]: {
				body: {
					deployments: [
						{
							id: 'd1',
							trigger: 'dashboard',
							tag: '1',
							status: 'failed',
							failedStep: 'health',
							reason: 'Web stopped',
							startedBy: 'you',
							createdAt: '2026-11-28T19:11:00Z',
							startedAt: null,
							finishedAt: null,
						},
					],
				},
			},
			[`GET ${W}/deployments/d1`]: {
				body: {
					id: 'd1',
					status: 'failed',
					log: '19:11:27  Checking Web is healthy (http)\n19:11:29  The last lines Web wrote:\nError: DATABASE_URL is not set\nconnect ECONNREFUSED 127.0.0.1:6379\n19:11:31  Failed at health: Web stopped\n',
					serviceIds: ['web1'],
				},
			},
		})
		renderAt('/w1/apps/telema/logs?part=Web')
		expect(await screen.findByText(/From the failed deploy/)).toBeInTheDocument()
		expect(await screen.findByText(/DATABASE_URL is not set/)).toBeInTheDocument()
		expect(screen.queryByText(/Failed at health/)).not.toBeInTheDocument()
	})
})
