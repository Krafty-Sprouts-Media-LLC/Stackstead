// Tests for Home, v6 (redesign/v6/views/home.js): what needs you is worked out
// from real data; the headline, the figures from the overview, the servers as
// lanes of app blocks, the Stackstead way; an empty workspace gets the guide;
// a source that cannot be read says so, and no traffic is never a made-up number.
import { screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { WorkspaceDeployment } from '@/api/apps'
import type { Server } from '@/api/types'
import { attention } from '@/routes/home/attention'
import { headline } from '@/routes/home/HomePage'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const server = (over: Partial<Server> = {}): Server => ({
	id: 'sv1',
	name: 'edge-01',
	hostname: 'edge-01',
	os: 'ubuntu',
	osVersion: '26.04',
	arch: 'amd64',
	agentVersion: '0.1.0',
	cpuCount: 4,
	memTotalBytes: 8 * 1024 ** 3,
	diskTotalBytes: 100 * 1024 ** 3,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: {
		at: new Date().toISOString(),
		cpuPct: 12,
		memUsedBytes: 2 * 1024 ** 3,
		diskUsedBytes: 40 * 1024 ** 3,
		load1: 0.4,
	},
	...over,
})

const dep = (over: Partial<WorkspaceDeployment>): WorkspaceDeployment => ({
	id: 'd1',
	serviceIds: ['s1'],
	serviceNames: ['booking-api'],
	projectId: 'p1',
	projectName: 'Customer Portal',
	environmentId: 'e1',
	environmentName: 'production',
	trigger: 'git',
	tag: 'v1',
	status: 'succeeded',
	startedBy: 'ada',
	createdAt: '2026-11-10T22:00:00Z',
	source: 'git',
	commit: '8c41f0e0',
	commitMessage: 'Add SMS booking reminders',
	label: '',
	...over,
})

describe('attention', () => {
	it('gives each failed deploy and silent server what "Ask why" needs, ids only', () => {
		const items = attention(
			[server({ id: 'a', name: 'old-web-02', status: 'offline' })],
			[dep({ id: 'd2', serviceIds: ['s2'], serviceNames: ['portal-web'], status: 'failed' })],
			[],
		)
		expect(items.map((i) => i.about)).toEqual([
			{ kind: 'explain', serverId: 'a' },
			{ kind: 'explain', deploymentId: 'd2' },
		])
	})

	it('lists a failed latest deployment and not an older one', () => {
		const items = attention(
			[],
			[
				dep({ id: 'd3', serviceIds: ['s1'], status: 'succeeded', createdAt: '2026-11-10T22:30:00Z' }),
				dep({
					id: 'd2',
					serviceIds: ['s2'],
					serviceNames: ['portal-web'],
					status: 'failed',
					reason: 'The health check never passed.',
				}),
				dep({ id: 'd1', serviceIds: ['s1'], status: 'failed', createdAt: '2026-11-10T21:00:00Z' }),
			],
			[],
		)
		expect(items.map((i) => i.title)).toEqual(["portal-web's last deploy failed"])
		expect(items[0].href).toBe('/deployments/d2')
	})

	it('a nearly full disk offers its clearing as coming soon, not as a working button', () => {
		const items = attention(
			[
				server({
					id: 'b',
					latest: { at: '', cpuPct: 1, memUsedBytes: 1, diskUsedBytes: 90 * 1024 ** 3, load1: 0 },
				}),
			],
			[],
			[],
		)
		const disk = items.find((i) => i.key.startsWith('disk-'))
		expect(disk?.soon).toBe('Clear the build cache and unused images')
		expect(disk?.href).toBe('/servers/edge-01')
	})

	it('names a silent server, a nearly full disk and changes waiting to deploy', () => {
		const items = attention(
			[
				server({ id: 'a', name: 'old-web-02', status: 'offline' }),
				server({
					id: 'b',
					latest: { at: '', cpuPct: 1, memUsedBytes: 1, diskUsedBytes: 90 * 1024 ** 3, load1: 0 },
				}),
			],
			[],
			[{ envId: 'e1', where: 'Customer Portal · production', count: 2 }],
		)
		expect(items.map((i) => i.title)).toEqual([
			'old-web-02 is not reporting',
			"edge-01's disk is 90% full",
			'2 changes wait to deploy in Customer Portal · production',
		])
	})
})

const projects = [
	{
		id: 'p1',
		name: 'Customer Portal',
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
						tag: '1',
						groupId: null,
					},
				],
			},
		],
	},
]

const overview = (over: Record<string, unknown> = {}) => ({
	range: '1h',
	stepSeconds: 60,
	times: Array.from({ length: 60 }, (_, i) => new Date(Date.now() - (59 - i) * 60_000).toISOString()),
	traffic: { requests: Array(60).fill(null), r5xx: Array(60).fill(null), p50Ms: Array(60).fill(null) },
	lastMinute: { requests: 0, failedPct: 0, p50Ms: null },
	servers: [],
	...over,
})

function api(extra: Record<string, Reply> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [server()] } },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({})] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/overview?range=1h`]: { body: overview() },
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/activity?limit=6`]: { body: { items: [] } },
		[`GET ${W}/uptime`]: { body: { checks: [] } },
		[`GET ${W}/backups/runs?limit=300`]: { body: { runs: [] } },
		[`GET ${W}/backups/coverage`]: { body: { services: [] } },
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		...extra,
	})
}

describe('Home', () => {
	it('says when an outage would reach nobody, and links to Where alerts go', async () => {
		api({
			[`GET ${W}/notifications`]: {
				body: {
					outage: {
						nobody: true,
						sentence: 'An outage would reach nobody: no channel is on and nobody gets email.',
					},
					quiet: { on: false, from: '23:00', until: '07:00', zone: 'UTC', now: false, next: null, says: '' },
					roleDefaults: {},
					admin: false,
				},
			},
		})
		renderAt('/w1')
		expect(await screen.findByText('An outage would reach nobody')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: /Choose where alerts go/ })).toHaveAttribute(
			'href',
			'/w1/settings/alerts',
		)
	})

	it('the headline says what needs you', async () => {
		api({ [`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'failed' })] } } })
		renderAt('/w1')
		expect(
			await screen.findByRole('heading', { level: 1, name: 'Running. One thing needs you.' }),
		).toBeInTheDocument()
	})

	it('says everything is running when nothing needs you', async () => {
		api()
		renderAt('/w1')
		expect(
			await screen.findByRole('heading', { level: 1, name: 'Everything is running.' }),
		).toBeInTheDocument()
	})

	it('the figures come from the overview', async () => {
		const requests = Array(60).fill(10)
		api({
			[`GET ${W}/overview?range=1h`]: {
				body: overview({
					traffic: { requests, r5xx: Array(60).fill(0), p50Ms: Array(60).fill(84) },
					lastMinute: { requests: 120, failedPct: 0.5, p50Ms: 84 },
				}),
			},
		})
		renderAt('/w1')
		const figs = await screen.findByRole('region', { name: 'Figures' })
		expect(await within(figs).findByText('120')).toBeInTheDocument()
		expect(within(figs).getByText('0.5')).toBeInTheDocument()
		expect(within(figs).getByText('84')).toBeInTheDocument()
		expect(screen.getByRole('img', { name: /Requests a minute/ })).toBeInTheDocument()
	})

	it('no traffic says so, and draws no chart', async () => {
		api()
		renderAt('/w1')
		const figs = await screen.findByRole('region', { name: 'Figures' })
		expect((await within(figs).findAllByText('No traffic yet')).length).toBeGreaterThan(0)
		expect(screen.queryByRole('img', { name: /Requests a minute/ })).not.toBeInTheDocument()
	})

	it('a server shows its apps as blocks', async () => {
		api({
			[`GET ${W}/overview?range=1h`]: {
				body: overview({
					servers: [
						{
							id: 'sv1',
							apps: [
								{
									projectId: 'p1',
									name: 'Customer Portal',
									parts: [
										{
											serviceId: 's1',
											name: 'booking-api',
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
				}),
			},
		})
		renderAt('/w1')
		const where = await screen.findByRole('region', { name: 'Where everything runs' })
		expect(await within(where).findByRole('link', { name: 'Customer Portal' })).toHaveAttribute(
			'href',
			'/w1/apps/p1',
		)
		expect(within(where).getByText('edge-01')).toBeInTheDocument()
	})

	it('the Stackstead way counts apps that follow it', async () => {
		api({
			[`GET ${W}/projects/p1/notes`]: {
				body: { notes: [{ id: 'n1', kind: 'todo', text: 'Stop cleanly on SIGTERM', doneAt: null }] },
			},
		})
		renderAt('/w1')
		expect(await screen.findByText('0 of 1')).toBeInTheDocument()
		expect(screen.getByText(/1 To do left across apps/)).toBeInTheDocument()
	})

	it('a new workspace gets the guide, and no figures', async () => {
		api({
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		expect(await screen.findByText('Join your first server')).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Figures' })).not.toBeInTheDocument()
	})

	it('the guide stays after the server joins, until there is an app (#414)', async () => {
		api({
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		const add = await screen.findByRole('link', { name: 'Add an app' })
		expect(add).toHaveAttribute('href', '/w1/new/app')
	})

	it('an unread source is named, and the rest still shows', async () => {
		api({
			[`GET ${W}/servers`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1')
		expect(await screen.findByText(/the servers did not answer/)).toBeInTheDocument()
		expect(
			screen.queryByRole('heading', { level: 1, name: 'Everything is running.' }),
		).not.toBeInTheDocument()
		expect(await screen.findByRole('region', { name: 'Figures' })).toBeInTheDocument()
	})

	it('never says nothing needs you when the deployments could not be read', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1')
		expect(await screen.findByText(/the deployments did not answer/)).toBeInTheDocument()
		expect(screen.queryByText(/Nothing needs you/)).not.toBeInTheDocument()
	})

	it("a viewer's first-run guide does not offer what they cannot do", async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': {
				body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'viewer' }] },
			},
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		expect(await screen.findByText('Join your first server')).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'Add a server' })).not.toBeInTheDocument()
		expect(screen.getByText('An owner or admin of this workspace adds servers.')).toBeInTheDocument()
	})
})

describe('Home, review fixes', () => {
	it('says nothing is all clear while it is still looking', () => {
		expect(headline(0, false, true)).toBe('Looking at everything…')
		expect(headline(0, false, false)).toBe('Everything is running.')
	})

	it('a failed overview says so, not no traffic and empty servers', async () => {
		api({
			[`GET ${W}/overview?range=1h`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1')
		const figs = await screen.findByRole('region', { name: 'Figures' })
		expect((await within(figs).findAllByText('Could not be read')).length).toBeGreaterThan(0)
		expect(within(figs).queryByText('No traffic yet')).not.toBeInTheDocument()
		const where = screen.getByRole('region', { name: 'Where everything runs' })
		expect(await within(where).findByText(/could not be read/)).toBeInTheDocument()
		expect(within(where).queryByText('Nothing runs here yet.')).not.toBeInTheDocument()
		expect(screen.getByText(/the traffic and memory/)).toBeInTheDocument()
	})

	it('apps whose notes could not be read do not count as following the Stackstead way', async () => {
		api({
			[`GET ${W}/projects/p1/notes`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1')
		const way = await screen.findByRole('region', { name: 'The Stackstead way' })
		expect(await within(way).findByText(/could not be read/)).toBeInTheDocument()
		expect(within(way).queryByText('1 of 1')).not.toBeInTheDocument()
	})

	it('with no backups set up, says so instead of a missed night', async () => {
		api()
		renderAt('/w1')
		const backups = await screen.findByRole('region', { name: 'Backups' })
		expect(await within(backups).findByText(/No backups are set up yet/)).toBeInTheDocument()
	})

	it('"last night" is the last 24 hours, not the calendar date', async () => {
		const at = new Date(Date.now() - 20 * 3_600_000).toISOString()
		api({
			[`GET ${W}/backups/coverage`]: {
				body: { services: [{ serviceId: 's1', service: 'booking-api', kind: 'app', state: 'covered' }] },
			},
			[`GET ${W}/backups/runs?limit=300`]: {
				body: { runs: [{ id: 'r1', serviceId: 's1', status: 'succeeded', queuedAt: at, finishedAt: at }] },
			},
		})
		renderAt('/w1')
		const backups = await screen.findByRole('region', { name: 'Backups' })
		expect(await within(backups).findByText(/In the last 24 hours every backup finished/)).toBeInTheDocument()
	})
})
