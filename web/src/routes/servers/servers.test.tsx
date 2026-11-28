// Tests for Servers, v6 (redesign/v6/views/servers.js VIEWS.servers): the
// sentence on the fleet, a line per server with its size and its CPU, memory
// and disk now, its helper and when it last reported.
import { screen, within } from '@testing-library/react'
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

function api(servers: Server[]) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		'GET /api/v1/admin/helper-updates': { body: { target: '0.8.0', paused: false, servers: [] } },
	})
}

describe('Servers', () => {
	it('gives a line per server with its numbers now', async () => {
		api([
			server(),
			server({
				id: 's2',
				name: 'edge-02',
				status: 'offline',
				latest: null,
				statusSentence: 'Not reporting.',
			}),
		])
		renderAt('/w1/servers')
		expect(await screen.findByRole('heading', { level: 1, name: 'Servers' })).toBeInTheDocument()
		expect(
			await screen.findByText('The control server runs Stackstead; your apps run on the others.'),
		).toBeInTheDocument()
		expect(screen.getByRole('link', { name: /^The control server/ })).toHaveAttribute('href', '/w1/control')
		const line = screen.getAllByRole('link', { name: /^main-01/ }).at(-1) as HTMLElement
		expect(line).toHaveAttribute('href', '/w1/servers/main-01')
		expect(within(line).getByText(/^4 vCPU, /)).toBeInTheDocument()
		expect(within(line).getByRole('meter', { name: 'main-01 disk' })).toHaveAttribute('aria-valuenow', '85')
		// v6 lists size only; the helper's version is on the server's own page.
		expect(within(line).queryByText('v0.8.0')).not.toBeInTheDocument()
	})

	it('a server not reporting shows no numbers', async () => {
		api([server({ status: 'offline', latest: null })])
		renderAt('/w1/servers')
		const line = (await screen.findAllByRole('link', { name: /^main-01/ })).at(-1) as HTMLElement
		expect(within(line).queryByRole('meter')).not.toBeInTheDocument()
		expect(within(line).getByText('Offline')).toBeInTheDocument()
	})
})
