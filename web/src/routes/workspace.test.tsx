import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role, Server } from '@/api/types'
import { ME, mockApi, openHistory, type Reply, renderAt } from '@/test/app'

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
		renderAt('/w1/servers')
		expect(await screen.findByText('No servers yet')).toBeInTheDocument()
		expect(screen.getByText('An owner or admin of this workspace can add one.')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Add server' })).not.toBeInTheDocument()
	})

	it('empty servers list shows add action', async () => {
		api('admin', [])
		renderAt('/w1/servers')
		expect(await screen.findByRole('link', { name: 'Add a server' })).toHaveAttribute(
			'href',
			'/w1/new/server',
		)
	})

	it('shows no numbers for a server that is not reporting', async () => {
		api('owner', [server({ status: 'offline', statusSentence: 'Not reporting since 09:00 (2 h).' })])
		renderAt('/w1/servers')
		expect(await screen.findByText('Not reporting since 09:00 (2 h).')).toBeInTheDocument()
		expect(screen.queryByRole('meter')).not.toBeInTheDocument()
	})

	it('server chart range change refetches with range param', async () => {
		const calls = api('owner', [server()], {
			'GET /api/v1/workspaces/w1/servers/s1': { body: server() },
			'GET /api/v1/workspaces/w1/servers/s1/metrics?range=24h': { body: metrics('24h') },
			'GET /api/v1/workspaces/w1/servers/s1/metrics?range=7d': { body: metrics('7d') },
		})
		const router = renderAt('/w1/servers/s1')
		await openHistory()
		await userEvent.click(await screen.findByRole('radio', { name: '7 days' }))
		await waitFor(() => expect(calls.some((c) => c.path.endsWith('metrics?range=7d'))).toBe(true))
		expect(router.state.location.search).toEqual({ range: '7d' })
	})

	it('remove requires typing name', async () => {
		const calls = api('owner', [server()], {
			'GET /api/v1/workspaces/w1/servers/s1': { body: server() },
			'DELETE /api/v1/workspaces/w1/servers/s1': { body: { ok: true } },
		})
		const router = renderAt('/w1/servers/s1/settings?sec=danger')
		const danger = await screen.findByRole('region', { name: 'Danger zone' })
		await userEvent.click(within(danger).getByRole('button', { name: 'Remove' }))
		const dialog = await screen.findByRole('alertdialog')
		const confirm = within(dialog).getByRole('button', { name: 'Remove main-01' })
		expect(confirm).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText(/to confirm/), 'main-0')
		expect(confirm).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText(/to confirm/), '1')
		await userEvent.click(confirm)
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/servers'))
		expect(calls.some((c) => c.method === 'DELETE')).toBe(true)
	})

	it('only owners can remove', async () => {
		api('admin', [server()], { 'GET /api/v1/workspaces/w1/servers/s1': { body: server() } })
		renderAt('/w1/servers/s1/settings?sec=danger')
		const danger = await screen.findByRole('region', { name: 'Danger zone' })
		expect(within(danger).getByRole('button', { name: 'Remove' })).toBeDisabled()
	})
})

describe('shell', () => {
	it('opens the first workspace from /', async () => {
		api('owner', [])
		const router = renderAt('/')
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1'))
	})

	it('treats a workspace the person is not in as not found', async () => {
		api('owner', [])
		renderAt('/someone-else')
		expect(await screen.findByText('Nothing lives at this address')).toBeInTheDocument()
	})

	it('workspace switcher lists memberships only', async () => {
		api('owner', [])
		renderAt('/w1')
		await userEvent.click(await screen.findByRole('button', { name: /Switch workspace/ }))
		const items = await screen.findAllByRole('menuitem')
		// The workspaces this person is in, then the workspace's own Settings and People and access (v10).
		expect(items.map((i) => i.textContent)).toEqual([
			'HPHarbour & Pine',
			'OBOkafor Bakeries',
			'Workspace settings',
			'People and access',
		])
	})

	it("an instance admin reaches the control server's page; it is not one of the workspace's sections", async () => {
		api('owner', [], {}, true)
		renderAt('/w1/control/settings?sec=updates')
		expect(await screen.findByRole('heading', { level: 1, name: /^The control server/ })).toBeInTheDocument()
	})

	it("someone who is not an instance admin does not reach the control server's page", async () => {
		api('owner', [])
		renderAt('/w1/control/settings?sec=updates')
		expect(await screen.findByText('Nothing lives at this address')).toBeInTheDocument()
	})

	it("the workspace's Settings list only its own sections", async () => {
		api('owner', [])
		renderAt('/w1/settings/people')
		const nav = await screen.findByRole('navigation', { name: 'Groups' })
		expect(within(nav).getByRole('button', { name: /^People/ })).toHaveAttribute('aria-current', 'true')
		expect(
			within(nav).queryByRole('button', { name: /installation|control server/i }),
		).not.toBeInTheDocument()
	})
})

describe('sections as addresses', () => {
	// No address is kept for old pages (the owner, 2026-11-24): a part has no page of its own.
	it("a part's old address is not a page", async () => {
		api('owner', [])
		renderAt('/w1/services/s1')
		expect(await screen.findByText('Nothing lives at this address')).toBeInTheDocument()
	})

	it('an unknown section is not found', async () => {
		api('owner', [])
		renderAt('/w1/apps/p1/nope')
		expect(await screen.findByText('Nothing lives at this address')).toBeInTheDocument()
	})

	it("a viewer opening a service's variables is not found", async () => {
		api('viewer', [])
		renderAt('/w1/apps/p1/variables?part=s1')
		expect(await screen.findByText('Nothing lives at this address')).toBeInTheDocument()
	})
})
