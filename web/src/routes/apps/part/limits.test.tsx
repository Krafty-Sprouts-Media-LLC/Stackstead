// Phase 8 rest Task 9: Suggest an alert on a spike in Metrics, and an app's
// own limits in Settings, Notifications: the spike rule with the same numbers
// as the Go one, the box, the side panel, Save, Change, Remove, and viewers.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Limit } from '@/api/limits'
import type { ServiceMetrics } from '@/api/observe'
import { findSpike, suggestLimit } from '@/routes/apps/part/spike'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

describe('the spike rule', () => {
	it('median 300 and a spike of 850 suggests 580', () => {
		expect(suggestLimit([300, 300, 290, 310, 300, 850, 300, 300, 310], 'requests')).toBe(580)
	})
	it('median 5 and a spike of 15 is under the floor: nothing', () => {
		expect(suggestLimit([5, 5, 6, 4, 5, 15, 5, 5], 'requests')).toBeNull()
	})
	it('a chart without a spike suggests nothing', () => {
		expect(suggestLimit([300, 310, 320, 330], 'requests')).toBeNull()
	})
	it('response time rounds to 50 ms and memory to 5%', () => {
		expect(suggestLimit([200, 220, 210, 1200, 200], 'response_ms')).toBe(700)
		expect(suggestLimit([40, 41, 40, 95, 40], 'mem_pct')).toBe(70)
	})
	it('knows when the newest reading is back', () => {
		expect(findSpike([300, 850, 300], 'requests')?.wentBack).toBe(true)
		expect(findSpike([300, 300, 850], 'requests')?.wentBack).toBe(false)
	})
	it('nulls are gaps, and errors have no spike box', () => {
		expect(findSpike([null, null], 'requests')).toBeNull()
		expect(findSpike([1, 1, 99], 'errors_pct')).toBeNull()
	})
})

const WEB = {
	id: 'web1',
	name: 'Web',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/acme/web',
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
						production: true,
						serverId: 'sv1',
						serverName: 'apps-01',
						services: [WEB],
					},
				],
			},
		],
	},
}

const SETTINGS = {
	port: 3000,
	health: { kind: 'http', path: '/', timeout: '5m0s' },
	replicas: 1,
	stopGrace: '30s',
}

const POINTS = 96
const flat = (v: number) => Array.from({ length: POINTS }, () => v)

/** Requests of 300 a minute for a day, with one point of 850 a minute (15-minute points). */
function metrics(spike: boolean): ServiceMetrics {
	const sum = flat(300 * 15)
	if (spike) sum[44] = 850 * 15
	return {
		range: '24h',
		stepSeconds: 900,
		times: Array.from({ length: POINTS }, (_, i) =>
			new Date(Date.UTC(2026, 10, 25, 0, i * 15)).toISOString(),
		),
		cpu: { avg: flat(12), peak: flat(30) },
		mem: { avg: flat(300e6), peak: flat(320e6) },
		memLimitBytes: 1e9,
		deaths: [],
		requests: { sum },
		r4xx: { sum: flat(3) },
		r5xx: { sum: flat(1) },
		p50Ms: { avg: flat(80) },
		p95Ms: { avg: flat(300), peak: flat(900) },
	}
}

const LIMIT: Limit = {
	id: 'l1',
	environmentId: 'e1',
	environment: 'production',
	serviceId: null,
	measure: 'requests',
	direction: 'above',
	value: 580,
	minutes: 5,
	level: 'today',
	line: 'Requests above 580 a minute for 5 minutes, Tell me today',
	createdBy: 'maya@example.com',
	createdAt: '2026-11-25T10:00:00Z',
	production: true,
}

function api(role: string, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}, spike = true) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] },
		},
		[`GET ${W}/projects`]: projects,
		[`GET ${W}/services/web1`]: {
			body: {
				...WEB,
				environmentId: 'e1',
				projectId: 'p1',
				settings: SETTINGS,
				liveSettings: SETTINGS,
				createdAt: '2026-11-01T10:00:00Z',
			},
		},
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/projects/p1/map?env=e1`]: {
			body: {
				environment: { id: 'e1', name: 'production', serverId: 'sv1', serverName: 'apps-01' },
				environments: [{ id: 'e1', name: 'production' }],
				parts: [
					{
						id: 'web1',
						name: 'Web',
						kind: 'app',
						role: 'web',
						replicas: 1,
						status: 'running',
						port: 3000,
						public: true,
						domains: ['telema.example.com'],
						memBytes: 300e6,
						limitBytes: 1e9,
						cpuPct: 12,
						reaches: [],
					},
				],
			},
		},
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		[`GET ${W}/services/web1/metrics?range=24h`]: { body: metrics(spike) },
		[`GET ${W}/services/web1/metrics?range=24h&compare=day`]: { body: metrics(spike) },
		[`GET ${W}/services/web1/metrics?range=1h`]: { body: metrics(spike) },
		[`GET ${W}/projects/p1/limits`]: { body: { limits: [] } },
		[`GET ${W}/projects/p1/notifications`]: {
			body: {
				mattersLess: false,
				people: [],
				productionEnvId: 'e1',
				environments: [{ id: 'e1', name: 'production', loud: false, quiet: false }],
				outageSentence: 'An outage of Telema reaches nobody yet.',
			},
		},
		[`GET ${W}/members`]: { body: { members: [] } },
		[`GET ${W}/servers`]: { body: { servers: [{ id: 'sv1', name: 'apps-01', status: 'online' }] } },
		[`GET ${W}/integrations`]: { body: { integrations: [] } },
		...extra,
	})
}

describe('Suggest an alert', () => {
	it('a chart with a spike shows what happened and Suggest an alert', async () => {
		api('developer')
		renderAt('/w1/apps/telema/metrics?part=Web')
		const box = await screen.findByText(/Requests more than doubled at/)
		expect(box.closest('div')).toHaveTextContent('to 850 a minute, then went back.')
		expect(screen.getByRole('button', { name: 'Suggest an alert' })).toBeInTheDocument()
	})

	it('a chart without a spike shows nothing', async () => {
		api('developer', {}, false)
		renderAt('/w1/apps/telema/metrics?part=Web')
		await screen.findByText('Of 954 MB, its limit')
		expect(screen.queryByText(/more than doubled/)).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Suggest an alert' })).not.toBeInTheDocument()
	})

	it('a viewer sees the spike but cannot suggest an alert', async () => {
		api('viewer')
		renderAt('/w1/apps/telema/metrics?part=Web')
		expect(await screen.findByText(/Requests more than doubled at/)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Suggest an alert' })).not.toBeInTheDocument()
	})

	it('opens the panel with the limit filled in, and Save adds it', async () => {
		let posted: unknown
		api('developer', {
			[`POST ${W}/projects/p1/limits`]: (b) => {
				posted = b
				return { body: { id: 'l1' } }
			},
		})
		renderAt('/w1/apps/telema/metrics?part=Web')
		await userEvent.click(await screen.findByRole('button', { name: 'Suggest an alert' }))
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).getByText("Telema's requests a minute")).toBeInTheDocument()
		expect(within(dialog).getByLabelText('Above or below')).toHaveValue('above')
		expect(within(dialog).getByLabelText('Limit')).toHaveValue('580')
		expect(within(dialog).getByLabelText('Minutes')).toHaveValue('5')
		expect(within(dialog).getByLabelText('How loud')).toHaveValue('today')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(posted).toEqual({
				environmentId: 'e1',
				serviceId: null,
				measure: 'requests',
				direction: 'above',
				value: 580,
				minutes: 5,
				level: 'today',
			}),
		)
	})

	it('Cancel leaves nothing behind', async () => {
		const calls = api('developer')
		renderAt('/w1/apps/telema/metrics?part=Web')
		await userEvent.click(await screen.findByRole('button', { name: 'Suggest an alert' }))
		await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Cancel' }))
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
		expect(calls.some((c) => c.method === 'POST')).toBe(false)
	})
})

describe("An app's limits in Notifications", () => {
	const limits = { [`GET ${W}/projects/p1/limits`]: { body: { limits: [LIMIT] } } }

	it('shows each limit as a line, with Change and Remove, and Add a limit', async () => {
		api('developer', limits)
		renderAt('/w1/apps/telema/settings?sec=notify')
		const sec = await screen.findByRole('region', { name: 'Notifications' })
		expect(
			await within(sec).findByText('Requests above 580 a minute for 5 minutes, Tell me today'),
		).toBeInTheDocument()
		expect(within(sec).getByRole('button', { name: /^Change: Requests above 580/ })).toBeInTheDocument()
		expect(within(sec).getByRole('button', { name: /^Remove: Requests above 580/ })).toBeInTheDocument()
		expect(within(sec).getByRole('button', { name: 'Add a limit' })).toBeInTheDocument()
	})

	it('Add a limit opens the same form, empty, and Save adds it', async () => {
		let posted: unknown
		api('developer', {
			[`POST ${W}/projects/p1/limits`]: (b) => {
				posted = b
				return { body: { id: 'l2' } }
			},
		})
		renderAt('/w1/apps/telema/settings?sec=notify')
		const sec = await screen.findByRole('region', { name: 'Notifications' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Add a limit' }))
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).getByLabelText('Limit')).toHaveValue('')
		await userEvent.type(within(dialog).getByLabelText('Limit'), '400')
		await userEvent.selectOptions(within(dialog).getByLabelText('How loud'), 'wake')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(posted).toEqual({
				environmentId: 'e1',
				serviceId: null,
				measure: 'requests',
				direction: 'above',
				value: 400,
				minutes: 5,
				level: 'wake',
			}),
		)
	})

	it('Change opens the limit filled in and Save sends the change', async () => {
		let put: unknown
		api('developer', {
			...limits,
			[`PUT ${W}/projects/p1/limits/l1`]: (b) => {
				put = b
				return { body: { id: 'l1' } }
			},
		})
		renderAt('/w1/apps/telema/settings?sec=notify')
		await userEvent.click(await screen.findByRole('button', { name: /^Change: Requests above 580/ }))
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).getByLabelText('Limit')).toHaveValue('580')
		await userEvent.clear(within(dialog).getByLabelText('Limit'))
		await userEvent.type(within(dialog).getByLabelText('Limit'), '700')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save the change' }))
		await waitFor(() => expect(put).toMatchObject({ value: 700, measure: 'requests', minutes: 5 }))
	})

	it('Remove deletes the limit', async () => {
		const calls = api('developer', {
			...limits,
			[`DELETE ${W}/projects/p1/limits/l1`]: { body: { id: 'l1' } },
		})
		renderAt('/w1/apps/telema/settings?sec=notify')
		await userEvent.click(await screen.findByRole('button', { name: /^Remove: Requests above 580/ }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'DELETE' && c.path === `${W}/projects/p1/limits/l1`)).toBe(true),
		)
	})
})

// #1351: the bare address follows production, so moving it shows what moves
// first and carries the list's hash back.
describe('Move production', () => {
	const two = {
		[`GET ${W}/projects/p1/notifications`]: {
			body: {
				mattersLess: false,
				people: [],
				productionEnvId: 'e1',
				environments: [
					{ id: 'e1', name: 'production', loud: false, quiet: false },
					{ id: 'e2', name: 'live', loud: false, quiet: true },
				],
				outageSentence: 'An outage of Telema reaches nobody yet.',
			},
		},
		[`GET ${W}/projects/p1/production-move?to=e2`]: {
			body: {
				from: { id: 'e1', name: 'production' },
				to: { id: 'e2', name: 'live' },
				addresses: [
					{ part: 'web', copy: 'live', from: 'web-live.shop.app', to: 'web.shop.app' },
					{ part: 'web', copy: 'production', from: 'web.shop.app', to: 'web-production.shop.app' },
				],
				records: [{ change: 'make', host: 'web.shop.app', ip: '203.0.113.8' }],
				certificates: [],
				ownDomains: [
					{
						host: 'shop.example.com',
						via: 'web.shop.app',
						fix: 'shop.example.com points to web.shop.app, which moves to live’s server: it will stop reaching production’s web. Point it to web-production.shop.app first.',
					},
				],
				sameServer: false,
				hash: 'h1',
			},
		},
	}

	it('an owner sees what moves, and Move production sends the hash', async () => {
		let posted: unknown
		api('owner', {
			...two,
			[`POST ${W}/projects/p1/production-move`]: (b) => {
				posted = b
				return { body: {} }
			},
		})
		renderAt('/w1/apps/telema/settings?sec=notify')
		const sec = await screen.findByRole('region', { name: 'Notifications' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Move production' }))
		const dialog = await screen.findByRole('dialog')
		expect(await within(dialog).findByText(/Point it to web-production.shop.app first/)).toBeInTheDocument()
		expect(within(dialog).getByText('web-production.shop.app')).toBeInTheDocument()
		expect(within(dialog).getByRole('region', { name: 'DNS records' })).toHaveTextContent(
			'Stackstead points web.shop.app at 203.0.113.8',
		)
		await userEvent.click(within(dialog).getByRole('button', { name: 'Move production' }))
		await waitFor(() => expect(posted).toEqual({ environmentId: 'e2', hash: 'h1' }))
	})

	it('below owner, production is shown and not moved', async () => {
		api('admin', two)
		renderAt('/w1/apps/telema/settings?sec=notify')
		const sec = await screen.findByRole('region', { name: 'Notifications' })
		expect(await within(sec).findByText('production')).toBeInTheDocument()
		expect(within(sec).queryByRole('button', { name: 'Move production' })).not.toBeInTheDocument()
	})

	it('an app with one copy and nothing marked can still be given production', async () => {
		const one = {
			[`GET ${W}/projects/p1/notifications`]: {
				body: {
					mattersLess: false,
					people: [],
					productionEnvId: null,
					environments: [{ id: 'e2', name: 'live', loud: false, quiet: true }],
					outageSentence: 'An outage of Telema reaches nobody yet.',
				},
			},
		}
		api('owner', one)
		renderAt('/w1/apps/telema/settings?sec=notify')
		const sec = await screen.findByRole('region', { name: 'Notifications' })
		expect(await within(sec).findByText('None')).toBeInTheDocument()
		expect(within(sec).getByRole('button', { name: 'Move production' })).toBeInTheDocument()
	})
})
