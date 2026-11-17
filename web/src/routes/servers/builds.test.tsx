// A server's builds: its limits beside the defaults for its size, which
// only owners and admins change or reset, and its build cache.
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const GiB = 2 ** 30
const W = '/api/v1/workspaces/w1'
const SERVER = {
	id: 'sv1',
	name: 'edge-01',
	hostname: 'edge-01.example',
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '0.4.1',
	cpuCount: 16,
	memTotalBytes: 32 * GiB,
	diskTotalBytes: 320 * GiB,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: null,
	builds: {
		limits: { cpu: 4, memoryBytes: 12 * GiB, cacheBytes: 32 * GiB, slots: 3 },
		defaults: { cpu: 8, memoryBytes: 12 * GiB, cacheBytes: 32 * GiB, slots: 3 },
		cacheUsedBytes: 9 * GiB,
		running: [],
	},
}

function api(role: Role) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role }] } },
		[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
		[`GET ${W}/servers/sv1`]: { body: SERVER },
		[`PUT ${W}/servers/sv1/build-limits`]: { body: { ok: true } },
		[`DELETE ${W}/servers/sv1/build-limits`]: { body: { ok: true } },
		[`DELETE ${W}/servers/sv1/build-cache`]: { status: 202, body: { ok: true } },
	})
}

describe('server builds', () => {
	it('build limits show defaults and only admins can change them', async () => {
		api('developer')
		const first = renderAt('/w/w1/servers/sv1/builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		expect(within(panel).getByText('4 CPUs')).toBeInTheDocument()
		expect(within(panel).getByText('Default 8 CPUs')).toBeInTheDocument()
		expect(within(panel).getByText('9 GB of 32 GB')).toBeInTheDocument()
		expect(within(panel).queryByRole('button', { name: 'Reset to defaults' })).not.toBeInTheDocument()
		expect(within(panel).queryByLabelText('CPUs for builds')).not.toBeInTheDocument()
		first.history.destroy()
	})

	it('an admin changes a limit, resets them, and clears the cache', async () => {
		const calls = api('admin')
		renderAt('/w/w1/servers/sv1/builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		const cpu = within(panel).getByLabelText('CPUs for builds')
		await userEvent.clear(cpu)
		await userEvent.type(cpu, '6')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save build limits' }))
		expect(calls.find((c) => c.method === 'PUT')?.body).toMatchObject({ cpu: 6 })
		await userEvent.click(within(panel).getByRole('button', { name: 'Reset to defaults' }))
		expect(calls.some((c) => c.method === 'DELETE' && c.path.endsWith('/build-limits'))).toBe(true)
		await userEvent.click(within(panel).getByRole('button', { name: 'Clear the build cache' }))
		await userEvent.click(
			within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Clear the cache' }),
		)
		expect(calls.some((c) => c.method === 'DELETE' && c.path.endsWith('/build-cache'))).toBe(true)
	})
})

describe('a server in the redesign', () => {
	it('Builds is a section of its own, apart from Settings', async () => {
		api('admin')
		renderAt('/w/w1/servers/sv1/builds')
		expect(await screen.findByRole('region', { name: 'Builds' })).toBeInTheDocument()
		expect(screen.queryByRole('heading', { name: 'General' })).not.toBeInTheDocument()
		expect(screen.queryByRole('tablist')).not.toBeInTheDocument()
	})

	it('Settings holds General and the danger zone, not Builds', async () => {
		api('admin')
		renderAt('/w/w1/servers/sv1/settings')
		expect(await screen.findByRole('heading', { name: 'General' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Builds' })).not.toBeInTheDocument()
	})
})
