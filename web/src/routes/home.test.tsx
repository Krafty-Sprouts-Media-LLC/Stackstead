// Tests for Home in the redesign's order: what needs attention is worked out
// from real data, the blocks come in the agreed order with nothing a later
// phase brings, an empty workspace gets the first-run guide, and a block that
// cannot be read says so while the rest still shows.
import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { WorkspaceDeployment } from '@/api/apps'
import type { Server } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'
import { attention } from './home/attention'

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

function api(extra: Record<string, Reply> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [server()] } },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({})] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		...extra,
	})
}

describe('Home', () => {
	it('shows the agreed blocks in order, and nothing a later phase brings', async () => {
		api()
		renderAt('/w/w1')
		await screen.findByRole('heading', { name: 'Your projects' })
		const heads = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
		const want = ['Needs attention', 'Your projects', 'Servers', 'Recent deployments']
		expect(heads.filter((h) => want.includes(h ?? ''))).toEqual(want)
		for (const later of ['Traffic', 'Backups', 'Waiting for your approval']) {
			expect(screen.queryByRole('heading', { name: later })).not.toBeInTheDocument()
		}
		expect(screen.getByRole('region', { name: 'Key numbers' })).toBeInTheDocument()
	})

	it('an empty workspace shows the first-run guide', async () => {
		api({
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w/w1')
		expect(await screen.findByText('Join your first server')).toBeInTheDocument()
		expect(screen.queryByRole('heading', { name: 'Your projects' })).not.toBeInTheDocument()
	})

	it('the guide stays after the server joins, until there is an app (#414)', async () => {
		api({
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w/w1')
		const add = await screen.findByRole('link', { name: 'Add an app' })
		expect(add).toHaveAttribute('href', '/w/w1/new/app')
	})

	it('a block that cannot be read says so, and the rest still shows', async () => {
		api({
			[`GET ${W}/servers`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w/w1')
		expect(await screen.findByText(/The servers could not be read/)).toBeInTheDocument()
		expect(await screen.findByRole('heading', { name: 'Your projects' })).toBeInTheDocument()
	})
})

describe('Home, final review', () => {
	it('never says nothing needs you when the deployments could not be read', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w/w1')
		expect(await screen.findByText(/What needs attention could not all be read/)).toBeInTheDocument()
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
		renderAt('/w/w1')
		expect(await screen.findByText('Join your first server')).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'Add a server' })).not.toBeInTheDocument()
		expect(screen.getByText('An owner or admin of this workspace adds servers.')).toBeInTheDocument()
	})
})

describe('Home, the browser walk', () => {
	it('says there are no projects yet, instead of an empty panel', async () => {
		api({ [`GET ${W}/projects`]: { body: { projects: [] } } })
		renderAt('/w/w1')
		expect(await screen.findByText(/No projects yet/)).toBeInTheDocument()
	})
})
