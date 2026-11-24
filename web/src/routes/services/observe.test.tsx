// Tests for a service's Metrics and searchable Logs: request charts only for
// a service with a site, a search sends its range and text as they are, the
// lines around one line, and the histogram of error minutes.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { ServiceMetrics } from '@/api/observe'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const service = (port: number) => ({
	id: 's1',
	name: 'booking-api',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/hp/booking-api',
	tag: 'v2',
	groupId: null,
	environmentId: 'e1',
	projectId: 'p1',
	settings: { port, replicas: 1 },
	liveSettings: { port, replicas: 1 },
	createdAt: '2026-11-01T10:00:00Z',
})

const projects = [
	{
		id: 'p1',
		name: 'portal',
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: 'e1',
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				services: [
					{
						id: 's1',
						name: 'booking-api',
						kind: 'app',
						status: 'running',
						image: 'x',
						tag: 'v2',
						groupId: null,
					},
				],
			},
		],
	},
]

const series = (n: number, v: number | null) => Array.from({ length: n }, () => v)

const metrics = (site: boolean): ServiceMetrics => ({
	range: '24h',
	stepSeconds: 900,
	times: Array.from({ length: 96 }, (_, i) => new Date(Date.now() - (96 - i) * 900_000).toISOString()),
	cpu: { avg: series(96, 12), peak: series(96, 40) },
	mem: { avg: series(96, 300e6), peak: series(96, 400e6) },
	memLimitBytes: 1e9,
	deaths: [{ at: new Date().toISOString(), exitCode: 137 }],
	...(site
		? {
				requests: { sum: series(96, 120) },
				r4xx: { sum: series(96, 3) },
				r5xx: { sum: series(96, 1) },
				p50Ms: { avg: series(96, 80) },
				p95Ms: { avg: series(96, 300), peak: series(96, 900) },
			}
		: {}),
})

function api(extra: Record<string, Reply | ((b: unknown) => Reply)> = {}, port = 8080) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'developer' }] },
		},
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/services/s1`]: { body: service(port) },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/services/s1/metrics?range=24h`]: { body: metrics(port > 0) },
		[`GET ${W}/services/s1/logs/counts?range=24h`]: {
			body: {
				range: '24h',
				stepSeconds: 900,
				times: ['2026-11-18T09:00:00Z', '2026-11-18T09:15:00Z', '2026-11-18T09:30:00Z'],
				errors: [0, 7, 0],
				warns: [1, 0, 0],
			},
		},
		...extra,
	})
}

describe('Metrics', () => {
	it('metrics shows requests and errors for a site', async () => {
		api()
		renderAt('/w/w1/projects/p1/metrics?part=s1')
		expect(await screen.findByRole('heading', { name: 'Requests' })).toBeInTheDocument()
		expect(screen.getByRole('heading', { name: 'Errors' })).toBeInTheDocument()
		expect(screen.getByRole('heading', { name: 'Response time' })).toBeInTheDocument()
		expect(screen.getByRole('heading', { name: 'CPU' })).toBeInTheDocument()
		expect(screen.getByText(/exit code 137/)).toBeInTheDocument()
	})

	it('a service without a site has no request charts', async () => {
		api({}, 0)
		renderAt('/w/w1/projects/p1/metrics?part=s1')
		expect(await screen.findByRole('heading', { name: 'CPU' })).toBeInTheDocument()
		expect(screen.queryByRole('heading', { name: 'Requests' })).not.toBeInTheDocument()
	})
})

describe('Logs search', () => {
	it('a log search sends the range and text', async () => {
		const calls = api({
			[`GET ${W}/services/s1/logs`]: { body: {} },
		})
		mockSearch(calls)
		renderAt('/w/w1/projects/p1/logs?part=s1')
		fireEvent.click(await screen.findByRole('button', { name: 'Search kept output' }))
		fireEvent.change(screen.getByLabelText('Search for'), { target: { value: "'; rm -rf /" } })
		fireEvent.click(screen.getByRole('button', { name: 'Search' }))
		await waitFor(() => expect(calls.some((c) => c.path.startsWith(`${W}/services/s1/logs?`))).toBe(true))
		const url = new URL(
			calls.find((c) => c.path.startsWith(`${W}/services/s1/logs?`))?.path ?? '',
			'http://x',
		)
		expect(url.searchParams.get('q')).toBe("'; rm -rf /")
		expect(
			Date.parse(url.searchParams.get('to') ?? '') - Date.parse(url.searchParams.get('from') ?? ''),
		).toBe(3_600_000)
		expect(await screen.findByText('ERROR payment failed')).toBeInTheDocument()
	})

	it('around this line shows the neighbours', async () => {
		const calls = api({
			[`GET ${W}/services/s1/logs/around?cursor=2026-11-18.7`]: {
				body: {
					lines: [
						{
							at: '2026-11-18T09:59:59Z',
							stream: 'stdout',
							text: 'before it',
							container: 'c1',
							cursor: '2026-11-18.6',
						},
						{
							at: '2026-11-18T10:00:00Z',
							stream: 'stdout',
							text: 'ERROR payment failed',
							container: 'c1',
							level: 'error',
							cursor: '2026-11-18.7',
						},
						{
							at: '2026-11-18T10:00:01Z',
							stream: 'stdout',
							text: 'after it',
							container: 'c1',
							cursor: '2026-11-18.8',
						},
					],
				},
			},
		})
		mockSearch(calls)
		renderAt('/w/w1/projects/p1/logs?part=s1')
		fireEvent.click(await screen.findByRole('button', { name: 'Search kept output' }))
		fireEvent.click(screen.getByRole('button', { name: 'Search' }))
		fireEvent.click(await screen.findByRole('button', { name: 'Lines around this one' }))
		const around = await screen.findByRole('region', { name: /^Around / })
		expect(within(around).getByText('before it')).toBeInTheDocument()
		expect(within(around).getByText('after it')).toBeInTheDocument()
	})

	it('the histogram marks error minutes', async () => {
		api()
		renderAt('/w/w1/projects/p1/logs?part=s1')
		fireEvent.click(await screen.findByRole('button', { name: 'Search kept output' }))
		expect(await screen.findByRole('button', { name: /7 errors/ })).toBeInTheDocument()
		expect(screen.getAllByRole('button', { name: /: \d+ errors?$/ })).toHaveLength(1)
	})
})

/** Answers any log search with one error line. */
function mockSearch(calls: { method: string; path: string }[]) {
	const real = globalThis.fetch
	globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
		const path = typeof input === 'string' ? input : input.toString()
		if (path.startsWith(`${W}/services/s1/logs?`)) {
			calls.push({ method: init?.method ?? 'GET', path })
			return new Response(
				JSON.stringify({
					lines: [
						{
							at: '2026-11-18T10:00:00Z',
							stream: 'stdout',
							text: 'ERROR payment failed',
							container: 'c1',
							level: 'error',
							cursor: '2026-11-18.7',
						},
					],
				}),
				{ status: 200 },
			)
		}
		return real(input, init)
	}) as typeof fetch
}
