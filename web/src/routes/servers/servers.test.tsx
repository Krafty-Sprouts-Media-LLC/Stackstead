// Tests for Servers in v10's layout: a card per server with its state, its size and its CPU,
// memory and disk now, the control server first, and the map of which app runs where.
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { Server } from '@/api/types'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const GB = 1024 ** 3
const server = (over: Partial<Server> = {}): Server => ({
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

function api(
	servers: Server[],
	me: typeof ME = ME,
	updating = false,
	extra: Record<string, { body: unknown }> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: me },
		[`GET ${W}/servers`]: { body: { servers } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		'GET /api/v1/control': { body: { name: 'control-01', running: 'v0.3.0', newerReady: true, updating } },
		'GET /api/v1/admin/updates': {
			body: { running: 'v0.3.0', ownStorage: false, days: [], progress: { step: '' } },
		},
		[`GET ${W}/overview?range=1h`]: {
			body: {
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
								name: 'Teme',
								parts: [
									{
										serviceId: 'a',
										name: 'web',
										kind: 'app',
										status: 'running',
										memBytes: GB,
										limitBytes: 2 * GB,
									},
								],
							},
						],
					},
				],
			},
		},
		'GET /api/v1/admin/helper-updates': { body: { target: '0.8.0', paused: false, servers: [] } },
		...extra,
	})
}

/** The card of one server, by its name. */
const card = async (name: string) =>
	within(await screen.findByRole('main')).findByRole('article', { name }) as Promise<HTMLElement>

describe('Servers', () => {
	const silent = () =>
		server({ id: 's2', name: 'edge-02', status: 'offline', latest: null, statusSentence: 'Not reporting.' })

	it('gives a card per server with its numbers now, the control server first', async () => {
		api([server(), silent()])
		renderAt('/w1/servers')
		expect(await screen.findByRole('heading', { level: 1, name: 'Servers' })).toBeInTheDocument()
		const main = await card('main-01')
		expect(within(main).getByRole('link', { name: /^main-01/ })).toHaveAttribute(
			'href',
			'/w1/servers/main-01',
		)
		await within(main).findByText('1 app · 4 vCPU · 8 GB')
		expect(within(main).getByRole('meter', { name: 'main-01 Disk' })).toHaveAttribute('aria-valuenow', '85')
		expect(within(main).getByRole('meter', { name: 'main-01 CPU' })).toHaveAttribute('aria-valuenow', '12')
		expect(within(main).getByText('Disk 85% full')).toBeInTheDocument()
		expect(within(main).getByRole('link', { name: 'Teme' })).toHaveAttribute('href', '/w1/apps/p1')
		// The helper's version is on the server's own page, not in the list.
		expect(within(main).queryByText('v0.8.0')).not.toBeInTheDocument()
		const names = screen.getAllByRole('article').map((a) => a.getAttribute('aria-label'))
		expect(names).toEqual(['control-01', 'main-01', 'edge-02'])
	})

	it('a server not reporting shows no numbers, and says why', async () => {
		api([silent()])
		renderAt('/w1/servers')
		const c = await card('edge-02')
		expect(within(c).queryByRole('meter')).not.toBeInTheDocument()
		expect(within(c).getByText('Offline')).toBeInTheDocument()
		expect(within(c).getByText('Not reporting.')).toBeInTheDocument()
	})

	it('gives an instance admin the control server, its version and its update', async () => {
		api([server()])
		renderAt('/w1/servers')
		const c = await card('control-01')
		expect(await within(c).findByRole('link', { name: /^control-01/ })).toHaveAttribute('href', '/w1/control')
		expect(await within(c).findByText('Stackstead v0.3.0')).toBeInTheDocument()
		expect(await within(c).findByRole('link', { name: 'Update' })).toHaveAttribute(
			'href',
			'/w1/control/settings?sec=updates',
		)
	})

	it('shows a workspace owner who is not an instance admin the control server, not a link to it (#1742)', async () => {
		api([server({})], { ...ME, user: { ...ME.user, instanceAdmin: false } })
		renderAt('/w1/servers')
		const c = await card('control-01')
		expect(await within(c).findByText('Stackstead v0.3.0')).toBeInTheDocument()
		// No link to it, and no update offered: they could not do it.
		expect(within(c).queryByRole('link')).toBeNull()
	})

	// #1778: a member who is not an instance admin can't read its health, so its state says only
	// what they may know: Running, or Updating while an update runs.
	it('says Running, or Updating, to a member who is not an instance admin, never Healthy (#1778)', async () => {
		const notAdmin = { ...ME, user: { ...ME.user, instanceAdmin: false } }
		api([server({})], notAdmin)
		renderAt('/w1/servers')
		const c = await card('control-01')
		expect(within(c).getByText('Running')).toBeInTheDocument()
		expect(within(c).queryByText('Healthy')).toBeNull()
		cleanup()
		api([server({})], notAdmin, true)
		renderAt('/w1/servers')
		expect(await within(await card('control-01')).findByText('Updating')).toBeInTheDocument()
	})

	// #2050: what the servers really use, every part on them, not only the parts the viewer sees.
	it('sums what each server says it uses, and how many need you', async () => {
		api([server(), server({ id: 's2', name: 'edge-02' }), { ...silent(), id: 's3', name: 'edge-03' }])
		renderAt('/w1/servers')
		const fleet = await screen.findByRole('region', { name: 'Servers' })
		await waitFor(() => expect(fleet).toHaveTextContent('1 app · 4 GB of 24 GB memory in use · 3 need you'))
	})

	it('maps the apps to their servers, and offers an empty one its first app', async () => {
		api([server({ roomBytes: 4 * GB }), server({ id: 's2', name: 'edge-02' })])
		renderAt('/w1/servers')
		const map = await screen.findByRole('region', { name: 'Apps by server' })
		const one = await within(map).findByRole('region', { name: 'main-01' })
		expect(within(one).getByText('4 GB room')).toBeInTheDocument()
		expect(within(one).getByRole('link', { name: /^Teme/ })).toHaveTextContent('1 part')
		const two = within(map).getByRole('region', { name: 'edge-02' })
		expect(within(two).getByRole('link', { name: 'Add an app' })).toBeInTheDocument()
		expect(within(await card('edge-02')).getByRole('link', { name: 'Add first app' })).toHaveAttribute(
			'href',
			'/w1/new/app?server=s2',
		)
	})

	it('says so when there is no server yet, with the way to add one', async () => {
		api([])
		renderAt('/w1/servers')
		expect(await screen.findByText('No servers yet')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Add a server' })).toHaveAttribute('href', '/w1/new/server')
		expect(screen.queryByRole('region', { name: 'Apps by server' })).toBeNull()
	})

	// #1798: the list says the same as the header: never Healthy beside an open disk forecast.
	it('says Healthy · disk filling in amber on a card with an open disk forecast', async () => {
		api([server({ latest: { ...server().latest, diskUsedBytes: 28 * GB } as Server['latest'] })], ME, false, {
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						{
							id: 'a1',
							kind: 'disk-filling',
							subjectKind: 'server',
							subjectId: 's1',
							state: 'open',
							severity: 'action',
							name: 'edge-01',
							title: 'Disk filling: edge-01',
							what: "edge-01's disk will be full in about 12 days at its pace (28% now).",
							link: '/w1/servers/s1',
						},
					],
				},
			},
		})
		renderAt('/w1/servers')
		const word = await within(await card('main-01')).findByText('Healthy · disk filling')
		expect(word).toHaveClass('text-warn-ink')
	})
})
