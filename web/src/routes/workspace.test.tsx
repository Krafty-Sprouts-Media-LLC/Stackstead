import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role, Server } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const me = (role: Role, instanceAdmin = false) => ({
	user: { ...ME.user, instanceAdmin },
	workspaces: [
		{ id: 'w1', name: 'Harbour & Pine', role },
		{ id: 'w2', name: 'Okafor Bakeries', role: 'viewer' as Role },
	],
})

const server = (over: Partial<Server> = {}): Server => ({
	id: 's1',
	name: 'main-01',
	hostname: 'main-01',
	os: 'ubuntu',
	osVersion: '26.04',
	arch: 'amd64',
	agentVersion: '0.1.0',
	cpuCount: 4,
	memTotalBytes: 8 * 1024 ** 3,
	diskTotalBytes: 160 * 1024 ** 3,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online. The helper checked in 4 s ago.',
	latest: {
		at: new Date().toISOString(),
		cpuPct: 12,
		memUsedBytes: 2 * 1024 ** 3,
		diskUsedBytes: 40 * 1024 ** 3,
		load1: 0.4,
	},
	...over,
})

const metrics = (range: string) => ({
	range,
	stepSeconds: 60,
	times: ['2026-11-06T10:00:00Z', '2026-11-06T10:01:00Z'],
	cpuPct: [10, null],
	memUsedBytes: [1, null],
	diskUsedBytes: [1, null],
	load1: [0.1, null],
	netRxBps: [100, null],
	netTxBps: [100, null],
	memTotalBytes: 8,
	diskTotalBytes: 160,
})

/** The API for a signed-in person in w1 with the given servers. */
function api(
	role: Role,
	servers: Server[],
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
	admin = false,
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: me(role, admin) },
		'GET /api/v1/workspaces/w1/servers': { body: { servers } },
		'GET /api/v1/workspaces/w1/activity?limit=5': { body: { items: [] } },
		'GET /api/v1/workspaces/w1/activity?limit=50': { body: { items: [] } },
		'GET /api/v1/workspaces/w1/members': { body: { members: [] } },
		'GET /api/v1/workspaces/w1/invites': { body: { invites: [] } },
		...extra,
	})
}

describe('servers', () => {
	it('viewer does not see Add server', async () => {
		api('viewer', [])
		renderAt('/w/w1/servers')
		expect(await screen.findByText('No servers yet')).toBeInTheDocument()
		expect(screen.getByText('An owner or admin of this workspace can add one.')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Add server' })).not.toBeInTheDocument()
	})

	it('empty servers list shows add action', async () => {
		api('admin', [])
		renderAt('/w/w1/servers')
		await userEvent.click(await screen.findByRole('button', { name: 'Add server' }))
		expect(await screen.findByRole('dialog', { name: 'Add a server' })).toBeInTheDocument()
	})

	it('shows no numbers for a server that is not reporting', async () => {
		api('owner', [server({ status: 'offline', statusSentence: 'Not reporting since 09:00 (2 h).' })])
		renderAt('/w/w1/servers')
		expect((await screen.findAllByText('No live data')).length).toBe(3)
		expect(screen.queryByRole('meter')).not.toBeInTheDocument()
	})

	it('server chart range change refetches with range param', async () => {
		const calls = api('owner', [server()], {
			'GET /api/v1/workspaces/w1/servers/s1': { body: server() },
			'GET /api/v1/workspaces/w1/servers/s1/metrics?range=24h': { body: metrics('24h') },
			'GET /api/v1/workspaces/w1/servers/s1/metrics?range=7d': { body: metrics('7d') },
		})
		const router = renderAt('/w/w1/servers/s1')
		await userEvent.click(await screen.findByRole('radio', { name: '7 days' }))
		await waitFor(() => expect(calls.some((c) => c.path.endsWith('metrics?range=7d'))).toBe(true))
		expect(router.state.location.search).toEqual({ range: '7d' })
	})

	it('remove requires typing name', async () => {
		const calls = api('owner', [server()], {
			'GET /api/v1/workspaces/w1/servers/s1': { body: server() },
			'DELETE /api/v1/workspaces/w1/servers/s1': { body: { ok: true } },
		})
		const router = renderAt('/w/w1/servers/s1?tab=settings')
		await userEvent.click(await screen.findByRole('button', { name: 'Remove server' }))
		const dialog = await screen.findByRole('alertdialog')
		const confirm = within(dialog).getByRole('button', { name: 'Remove main-01' })
		expect(confirm).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText(/to confirm/), 'main-0')
		expect(confirm).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText(/to confirm/), '1')
		await userEvent.click(confirm)
		await waitFor(() => expect(router.state.location.pathname).toBe('/w/w1/servers'))
		expect(calls.some((c) => c.method === 'DELETE')).toBe(true)
	})

	it('only owners can remove', async () => {
		api('admin', [server()], { 'GET /api/v1/workspaces/w1/servers/s1': { body: server() } })
		renderAt('/w/w1/servers/s1?tab=settings')
		expect(await screen.findByRole('button', { name: 'Remove server' })).toBeDisabled()
		expect(screen.getByText('Only owners can remove servers.')).toBeInTheDocument()
	})
})

describe('shell', () => {
	it('opens the first workspace from /', async () => {
		api('owner', [])
		const router = renderAt('/')
		await waitFor(() => expect(router.state.location.pathname).toBe('/w/w1'))
	})

	it('treats a workspace the person is not in as not found', async () => {
		api('owner', [])
		renderAt('/w/someone-else')
		expect(await screen.findByText('This page does not exist')).toBeInTheDocument()
	})

	it('workspace switcher lists memberships only', async () => {
		api('owner', [])
		renderAt('/w/w1')
		await userEvent.click(await screen.findByRole('button', { name: /Switch workspace/ }))
		const items = await screen.findAllByRole('menuitem')
		expect(items.map((i) => i.textContent)).toEqual(['HPHarbour & Pine', 'OBOkafor Bakeries'])
	})

	it("an instance admin reaches the control server's page; it is not one of the workspace's sections", async () => {
		api('owner', [], {}, true)
		renderAt('/w/w1/settings/control')
		expect(await screen.findByRole('heading', { level: 1, name: 'The control server' })).toBeInTheDocument()
	})

	it("someone who is not an instance admin does not reach the control server's page", async () => {
		api('owner', [])
		renderAt('/w/w1/settings/control')
		expect(await screen.findByText('This page does not exist')).toBeInTheDocument()
	})

	it("the workspace's Settings list only its own sections", async () => {
		api('owner', [])
		renderAt('/w/w1/settings/members')
		const nav = await screen.findByRole('navigation', { name: 'Sections' })
		expect(within(nav).getByRole('link', { name: 'People' })).toHaveAttribute('aria-current', 'page')
		expect(within(nav).queryByRole('link', { name: /installation|control server/i })).not.toBeInTheDocument()
	})
})

describe('sections as addresses', () => {
	const old = async (from: string, to: string, role: Role = 'owner') => {
		api(role, [])
		const router = renderAt(from)
		await waitFor(() => expect(router.state.location.pathname).toBe(to))
	}

	it('old tab addresses redirect to their sections', async () => {
		await old('/w/w1/services/s1?tab=settings', '/w/w1/services/s1/source')
	})
	it('a service tab of deployments redirects', async () => {
		await old('/w/w1/services/s1?tab=deployments', '/w/w1/services/s1/deployments')
	})
	it('a settings tab redirects to its new name', async () => {
		await old('/w/w1/settings?tab=github', '/w/w1/settings/github')
		await old('/w/w1/settings?tab=people', '/w/w1/settings/control/people')
	})
	it('a database tab redirects', async () => {
		await old('/w/w1/databases/d1?tab=settings', '/w/w1/databases/d1/settings')
	})
	it('a server tab redirects', async () => {
		await old('/w/w1/servers/s1?tab=settings', '/w/w1/servers/s1/settings')
	})

	it('an unknown section is not found', async () => {
		api('owner', [])
		renderAt('/w/w1/services/s1/nope')
		expect(await screen.findByText('This page does not exist')).toBeInTheDocument()
	})

	it("a viewer opening a service's variables is not found", async () => {
		api('viewer', [])
		renderAt('/w/w1/services/s1/variables')
		expect(await screen.findByText('This page does not exist')).toBeInTheDocument()
	})
})
