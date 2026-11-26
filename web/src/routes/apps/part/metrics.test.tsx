// Phase 8 rest Task 7: Metrics against yesterday. The switch on 24 hours and
// 7 days, the dashed line and its legend on every chart, and no switch on
// ranges that cannot be compared.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { ServiceMetrics } from '@/api/observe'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const service = {
	id: 's1',
	name: 'booking-api',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/hp/booking-api',
	tag: 'v2',
	groupId: null,
	environmentId: 'e1',
	projectId: 'p1',
	settings: { port: 8080, replicas: 1 },
	liveSettings: { port: 8080, replicas: 1 },
	createdAt: '2026-11-01T10:00:00Z',
}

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

const flat = (v: number | null) => Array.from({ length: 24 }, () => v)

function metrics(range: '24h' | '7d', withBefore: boolean): ServiceMetrics {
	const b = (v: number) => (withBefore ? { before: flat(v) } : {})
	return {
		range,
		stepSeconds: 900,
		times: Array.from({ length: 24 }, (_, i) => new Date(Date.UTC(2026, 10, 25, i)).toISOString()),
		cpu: { avg: flat(12), peak: flat(40), ...b(9) },
		mem: { avg: flat(300e6), peak: flat(400e6), ...b(250e6) },
		memLimitBytes: 1e9,
		deaths: [],
		requests: { sum: flat(120), ...b(100) },
		r4xx: { sum: flat(3), ...b(2) },
		r5xx: { sum: flat(1), ...b(1) },
		p50Ms: { avg: flat(80), ...b(70) },
		p95Ms: { avg: flat(300), peak: flat(900), ...b(250) },
	}
}

function api() {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'developer' }] },
		},
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/services/s1`]: { body: service },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/services/s1/metrics?range=24h`]: { body: metrics('24h', false) },
		[`GET ${W}/services/s1/metrics?range=24h&compare=day`]: { body: metrics('24h', true) },
		[`GET ${W}/services/s1/metrics?range=7d`]: { body: metrics('7d', false) },
		[`GET ${W}/services/s1/metrics?range=7d&compare=week`]: { body: metrics('7d', true) },
		[`GET ${W}/services/s1/metrics?range=1h`]: { body: metrics('24h', false) },
	})
}

describe('Metrics against yesterday', () => {
	it('on 24 hours the switch reads Just today / Against yesterday, and Just today shows no legend', async () => {
		api()
		renderAt('/w1/apps/p1/metrics?part=s1')
		const sw = await screen.findByRole('radiogroup', { name: 'Compare' })
		expect(within(sw).getByRole('radio', { name: 'Just today' })).toHaveAttribute('aria-checked', 'true')
		expect(within(sw).getByRole('radio', { name: 'Against yesterday' })).toBeInTheDocument()
		expect(screen.queryByText('Yesterday, same hours')).not.toBeInTheDocument()
	})

	it('Against yesterday asks for compare=day and puts the legend under every chart', async () => {
		const calls = api()
		renderAt('/w1/apps/p1/metrics?part=s1')
		await userEvent.click(await screen.findByRole('radio', { name: 'Against yesterday' }))
		await waitFor(() =>
			expect(calls.some((c) => c.path === `${W}/services/s1/metrics?range=24h&compare=day`)).toBe(true),
		)
		// Requests, Errors, Response time, CPU and Memory: five charts, five legends.
		await waitFor(() => expect(screen.getAllByText('Yesterday, same hours')).toHaveLength(5))
		expect(screen.getAllByText('Today')).toHaveLength(5)
	})

	it('on 7 days the switch reads Just this week / Against the week before', async () => {
		const calls = api()
		renderAt('/w1/apps/p1/metrics?part=s1')
		await userEvent.click(await screen.findByRole('radio', { name: '7 days' }))
		await userEvent.click(await screen.findByRole('radio', { name: 'Against the week before' }))
		expect(screen.getByRole('radio', { name: 'Just this week' })).toBeInTheDocument()
		await waitFor(() =>
			expect(calls.some((c) => c.path === `${W}/services/s1/metrics?range=7d&compare=week`)).toBe(true),
		)
	})

	it('ranges that cannot be compared show no switch', async () => {
		api()
		renderAt('/w1/apps/p1/metrics?part=s1')
		await userEvent.click(await screen.findByRole('radio', { name: '1 hour' }))
		await screen.findByRole('heading', { name: 'CPU' })
		expect(screen.queryByRole('radiogroup', { name: 'Compare' })).not.toBeInTheDocument()
	})
})
