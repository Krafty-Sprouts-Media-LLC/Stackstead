// Names in addresses (issue 453): a workspace is reached by its short name,
// and the API is asked with it; an app by its short name; a server by its
// name; a part on an app's tab by its name. Ids in an address still work.
import { screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const UUID = '0193c1a2-0000-7000-8000-000000000001'
const W = '/api/v1/workspaces/harbour-pine'
const me = {
	...ME,
	workspaces: [{ id: UUID, slug: 'harbour-pine', name: 'Harbour & Pine', role: 'owner' }],
}
const server = {
	id: 'sv1',
	name: 'edge-01',
	hostname: 'edge-01.example',
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '0.8.0',
	cpuCount: 2,
	memTotalBytes: 4 * 2 ** 30,
	diskTotalBytes: 80 * 2 ** 30,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: null,
}
const projects = [
	{
		id: 'p1',
		name: 'Test Sprouts',
		slug: 'test-sprouts',
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: 'e1',
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				services: [
					{ id: 's1', name: 'web', kind: 'app', status: 'running', image: 'x', tag: '1', groupId: null },
				],
			},
		],
	},
]

function api(extra = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: me },
		[`GET ${W}/servers`]: { body: { servers: [server] } },
		[`GET ${W}/servers/sv1`]: { body: server },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		...extra,
	})
}

describe('names in addresses', () => {
	it('a workspace is reached by its short name, and the API is asked with it', async () => {
		const calls = api()
		renderAt('/harbour-pine/servers')
		// The page's line, and the frame's column's link to the server the app runs on (v10).
		for (const line of await screen.findAllByRole('link', { name: /edge-01/ }))
			expect(line).toHaveAttribute('href', '/harbour-pine/servers/edge-01')
		expect(calls.some((c) => c.path === `${W}/servers`)).toBe(true)
		expect(calls.some((c) => c.path.includes(UUID))).toBe(false)
	})

	it('a server is reached by its name', async () => {
		api({ [`GET ${W}/servers/sv1/settings`]: { body: {} } })
		renderAt('/harbour-pine/servers/edge-01/settings')
		expect(await screen.findByRole('heading', { level: 1, name: 'Server settings' })).toBeInTheDocument()
		expect(await screen.findByRole('link', { name: 'Back to edge-01' })).toHaveAttribute(
			'href',
			'/harbour-pine/servers/edge-01',
		)
	})

	it('an app is reached by its short name, and its tabs carry it', async () => {
		api()
		renderAt('/harbour-pine/apps/test-sprouts/environments')
		// Environments is a tool of the app (v10): its own heading, the app's name beside it.
		expect(await screen.findByRole('heading', { level: 1, name: 'Environments' })).toBeInTheDocument()
		const back = within(screen.getByRole('main')).getByRole('link', { name: /Test Sprouts/ })
		expect(back).toHaveAttribute('href', '/harbour-pine/apps/test-sprouts')
		const tabs = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(tabs).getByRole('link', { name: 'Deployments' })).toHaveAttribute(
			'href',
			'/harbour-pine/apps/test-sprouts/deployments',
		)
	})

	it('a workspace that is not yours is not found by its short name', async () => {
		api()
		renderAt('/someone-else/servers')
		expect((await screen.findAllByText(/not found|does not exist|not a member/i)).length).toBeGreaterThan(0)
	})
})
