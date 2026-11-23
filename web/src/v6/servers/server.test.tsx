// Tests for one server's page, v6 (redesign/v6/views/servers.js srvOverview):
// the header with its state, the figures now, the charts over a range, what
// runs here (the apps by memory, and the software Stackstead keeps), and the
// tabs to Builds and Settings.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Server } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const GB = 1024 ** 3
const server = (over: Partial<Server> & Record<string, unknown> = {}): Server => ({
	id: 's1',
	name: 'main-01',
	hostname: 'main-01.example',
	os: 'ubuntu',
	osVersion: '26.04',
	arch: 'amd64',
	agentVersion: '0.8.0',
	cpuCount: 4,
	memTotalBytes: 8 * GB,
	diskTotalBytes: 100 * GB,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: {
		at: new Date().toISOString(),
		cpuPct: 12,
		memUsedBytes: 2 * GB,
		diskUsedBytes: 85 * GB,
		load1: 0.4,
	},
	...over,
})
const metrics = (range: string) => ({
	range,
	stepSeconds: 900,
	times: ['2026-11-18T09:00:00Z', '2026-11-18T09:15:00Z'],
	cpuPct: [10, 12],
	memUsedBytes: [GB, GB],
	diskUsedBytes: [80 * GB, 85 * GB],
	load1: [0.2, 0.4],
	netRxBps: [1, 1],
	netTxBps: [1, 1],
	memTotalBytes: 8 * GB,
	diskTotalBytes: 100 * GB,
})
const overview = {
	range: '1h',
	stepSeconds: 60,
	times: [],
	traffic: { requests: [], r5xx: [], p50Ms: [] },
	lastMinute: { requests: 0, failedPct: 0, p50Ms: null },
	servers: [
		{
			id: 's1',
			apps: [
				{
					projectId: 'p1',
					name: 'Booking',
					parts: [
						{
							serviceId: 'v1',
							name: 'web',
							kind: 'app',
							status: 'running',
							memBytes: 300 * 1024 ** 2,
							limitBytes: 512 * 1024 ** 2,
						},
					],
				},
			],
		},
	],
}

function api(s: Server, extra: Record<string, Reply> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [s] } },
		[`GET ${W}/servers/s1`]: { body: s },
		[`GET ${W}/servers/s1/metrics?range=24h`]: { body: metrics('24h') },
		[`GET ${W}/servers/s1/metrics?range=7d`]: { body: metrics('7d') },
		[`GET ${W}/overview?range=1h`]: { body: overview },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		...extra,
	})
}

describe('one server', () => {
	it('says how it is, with its numbers now and a warning when the disk fills', async () => {
		api(server())
		renderAt('/w/w1/servers/s1')
		// The heading is the name alone; its state sits beside it.
		expect(await screen.findByRole('heading', { level: 1, name: 'main-01' })).toBeInTheDocument()
		expect(screen.getByText('Needs attention')).toBeInTheDocument()
		expect(screen.getByText(/The disk is 85% full/)).toBeInTheDocument()
		const figs = screen.getByRole('region', { name: 'Figures' })
		expect(within(figs).getByText('12')).toBeInTheDocument()
		expect(within(figs).getByText('85')).toBeInTheDocument()
	})

	it('changing the range asks for that range and keeps it in the address', async () => {
		const calls = api(server())
		const router = renderAt('/w/w1/servers/s1')
		await userEvent.click(await screen.findByRole('radio', { name: '7 days' }))
		await waitFor(() => expect(calls.some((c) => c.path.endsWith('metrics?range=7d'))).toBe(true))
		expect(router.state.location.search).toEqual({ range: '7d' })
	})

	it('shows what runs here: the apps by memory, and the software Stackstead keeps', async () => {
		api(server({ dockerVersion: '29.1', caddyVersion: '2.11.7' }))
		renderAt('/w/w1/servers/s1')
		const here = await screen.findByRole('region', { name: 'What runs here' })
		expect((await within(here).findAllByRole('link', { name: 'Booking' }))[0]).toHaveAttribute(
			'href',
			'/w/w1/projects/p1',
		)
		expect(within(here).getByText('29.1')).toBeInTheDocument()
		expect(within(here).getByText('2.11.7')).toBeInTheDocument()
	})

	it('a server not reporting shows no numbers', async () => {
		api(server({ status: 'offline', latest: null, statusSentence: 'Not reporting since 09:00 (2 h).' }))
		renderAt('/w/w1/servers/s1')
		expect(await screen.findByText('Not reporting since 09:00 (2 h).')).toBeInTheDocument()
		expect(screen.getAllByText('No live data').length).toBeGreaterThan(0)
	})

	it('its tabs lead to Builds and Settings', async () => {
		api(server())
		renderAt('/w/w1/servers/s1')
		const tabs = await screen.findByRole('navigation', { name: 'Server sections' })
		expect(within(tabs).getByRole('link', { name: 'Builds' })).toHaveAttribute(
			'href',
			'/w/w1/servers/s1/builds',
		)
		expect(within(tabs).getByRole('link', { name: 'Overview' })).toHaveAttribute('aria-current', 'page')
	})

	it('a server that is gone says so', async () => {
		api(server(), {
			[`GET ${W}/servers/s1`]: { status: 404, body: { error: { code: 'not_found', message: 'Not found.' } } },
		})
		renderAt('/w/w1/servers/s1')
		expect(await screen.findByRole('heading', { level: 1, name: 'Server not found' })).toBeInTheDocument()
	})

	it('the sidebar’s Overview address opens the Overview, not Settings', async () => {
		api(server())
		const router = renderAt('/w/w1/servers/s1/overview')
		await waitFor(() => expect(router.state.location.pathname).toBe('/w/w1/servers/s1'))
		expect(await screen.findByRole('region', { name: 'Figures' })).toBeInTheDocument()
	})

	it('a failed read of what runs here says so, not that nothing runs', async () => {
		api(server(), {
			[`GET ${W}/overview?range=1h`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w/w1/servers/s1')
		const here = await screen.findByRole('region', { name: 'What runs here' })
		expect(await within(here).findByText(/could not be read/)).toBeInTheDocument()
		expect(within(here).queryByText('No app runs here yet.')).not.toBeInTheDocument()
	})

	it('an offline server draws no memory bar from stale numbers', async () => {
		api(server({ status: 'offline', statusSentence: 'Not reporting.' }))
		renderAt('/w/w1/servers/s1')
		const here = await screen.findByRole('region', { name: 'What runs here' })
		await within(here).findAllByRole('link', { name: 'Booking' })
		expect(here.querySelector('[data-part]')).toBeNull()
	})

	it('keeps the load chart and a way to ask the assistant about a chart', async () => {
		api(server(), {
			[`GET ${W}/assistant/settings`]: {
				body: {
					on: true,
					provider: 'anthropic',
					model: 'claude-sonnet-5-5',
					capCents: 2000,
					keySet: true,
					installationOn: true,
					spentMicros: 0,
					allKnown: true,
					models: {},
					canChange: true,
				},
			},
		})
		renderAt('/w/w1/servers/s1')
		expect(await screen.findByLabelText('main-01 load')).toBeInTheDocument()
		expect((await screen.findAllByRole('button', { name: /Explain/ })).length).toBeGreaterThan(0)
	})
})
