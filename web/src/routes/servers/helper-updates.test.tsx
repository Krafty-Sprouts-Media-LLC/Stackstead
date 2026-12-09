// Helper updates on Servers: instance admins only, paused and stopped states,
// Pause and Resume; and the software versions on a server's page.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const SERVER = {
	id: 's1',
	name: 'web-01',
	hostname: 'web-01.example',
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '0.4.1',
	dockerVersion: '28.1.1',
	caddyVersion: 'v2.10.0',
	cpuCount: 2,
	memTotalBytes: 4e9,
	diskTotalBytes: 80e9,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: null,
}
const STATUS = { target: '0.5.0', updated: 3, total: 9, waiting: 1, stopped: false, paused: false }

function api(
	admin: boolean,
	status: () => Reply,
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: admin } } },
		'GET /api/v1/workspaces/w1/servers': { body: { servers: [SERVER] } },
		'GET /api/v1/admin/helper-updates': status,
		...extra,
	})
}

describe('helper updates', () => {
	it('shows the stages and pauses', async () => {
		const calls = api(true, () => ({ body: STATUS }), {
			'POST /api/v1/admin/helper-updates/pause': { body: { ok: true } },
		})
		renderAt('/w1/servers')
		const card = await screen.findByRole('region', { name: 'Helper updates' })
		expect(
			await within(card).findByText(
				'Updating in stages: one server first, then up to a quarter at a time. 3 of 9 servers updated.',
			),
		).toBeInTheDocument()
		await userEvent.click(within(card).getByRole('button', { name: 'Pause' }))
		await waitFor(() => expect(calls.some((c) => c.path.endsWith('/pause'))).toBe(true))
	})

	it('helper updates shows paused and resumes', async () => {
		let paused = true
		const calls = api(true, () => ({ body: { ...STATUS, paused } }), {
			'POST /api/v1/admin/helper-updates/resume': () => {
				paused = false
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/servers')
		const card = await screen.findByRole('region', { name: 'Helper updates' })
		expect(await within(card).findByText('Paused')).toBeInTheDocument()
		expect(
			within(card).getByText('Paused. Servers keep running their current helper until you resume.'),
		).toBeInTheDocument()
		await userEvent.click(within(card).getByRole('button', { name: 'Resume' }))
		expect(await within(card).findByText('Updating')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/resume'))).toBe(true)
	})

	it('shows why it stopped', async () => {
		api(true, () => ({
			body: {
				...STATUS,
				stopped: true,
				reason: 'a server could not update: the download does not match its checksum',
			},
		}))
		renderAt('/w1/servers')
		const card = await screen.findByRole('region', { name: 'Helper updates' })
		expect(
			await within(card).findByText(
				'Stopped: a server could not update: the download does not match its checksum. Resume when fixed.',
			),
		).toBeInTheDocument()
		expect(within(card).getByRole('button', { name: 'Resume' })).toBeInTheDocument()
	})

	it('says a server that could not update was skipped', async () => {
		api(true, () => ({ body: { ...STATUS, failed: 1, lastFailure: 'disk full' } }))
		renderAt('/w1/servers')
		const card = await screen.findByRole('region', { name: 'Helper updates' })
		expect(
			await within(card).findByText(
				'1 server could not update and was skipped: disk full. Resume tries again.',
			),
		).toBeInTheDocument()
	})

	it('says a server a move holds keeps its version', async () => {
		api(true, () => ({ body: { ...STATUS, held: 1 } }))
		renderAt('/w1/servers')
		const card = await screen.findByRole('region', { name: 'Helper updates' })
		expect(
			await within(card).findByText('1 server keeps its version while a move holds it.'),
		).toBeInTheDocument()
	})

	it('is not shown to people who are not instance admins', async () => {
		const calls = api(false, () => ({ body: STATUS }))
		renderAt('/w1/servers')
		await within(await screen.findByRole('main')).findByRole('link', { name: /^web-01/ })
		expect(screen.queryByRole('region', { name: 'Helper updates' })).not.toBeInTheDocument()
		expect(calls.some((c) => c.path === '/api/v1/admin/helper-updates')).toBe(false)
	})

	it('is not shown when updates are not set up', async () => {
		api(true, () => apiError(404, 'not_found', 'Not found.'))
		renderAt('/w1/servers')
		await within(await screen.findByRole('main')).findByRole('link', { name: /^web-01/ })
		await waitFor(() =>
			expect(screen.queryByRole('region', { name: 'Helper updates' })).not.toBeInTheDocument(),
		)
	})

	it('is not shown on a development build, which never rolls out', async () => {
		api(true, () => ({ body: { ...STATUS, target: 'dev', updated: 1, total: 1 } }))
		renderAt('/w1/servers')
		await within(await screen.findByRole('main')).findByRole('link', { name: /^web-01/ })
		// Give the status time to load before checking it stays hidden.
		await new Promise((r) => setTimeout(r, 300))
		expect(screen.queryByRole('region', { name: 'Helper updates' })).not.toBeInTheDocument()
	})
})

describe('server software', () => {
	it('shows the helper, Docker and web proxy versions', async () => {
		api(false, () => ({ body: STATUS }), {
			'GET /api/v1/workspaces/w1/servers/s1': { body: SERVER },
			'GET /api/v1/workspaces/w1/servers/s1/metrics?range=24h': {
				body: { range: '24h', stepSeconds: 60, times: [], cpuPct: [], memPct: [], diskPct: [] },
			},
		})
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('28.1.1')).toBeInTheDocument()
		expect(screen.getByText('v2.10.0')).toBeInTheDocument()
		expect(screen.getByText('Connected, v0.4.1')).toBeInTheDocument()
	})

	it('marks a Docker Engine that is behind, with how to upgrade it', async () => {
		const old = {
			...SERVER,
			dockerVersion: '27.0.1',
			dockerCurrent: '29.9.3',
			dockerBehind: true,
			dockerUpgrade:
				'sudo apt-get update && sudo apt-get install --only-upgrade docker-ce docker-ce-cli containerd.io',
		}
		api(false, () => ({ body: STATUS }), {
			'GET /api/v1/workspaces/w1/servers': { body: { servers: [old] } },
			'GET /api/v1/workspaces/w1/servers/s1': { body: old },
			'GET /api/v1/workspaces/w1/servers/s1/metrics?range=24h': {
				body: { range: '24h', stepSeconds: 60, times: [], cpuPct: [], memPct: [], diskPct: [] },
			},
		})
		renderAt('/w1/servers/s1')
		const panel = await screen.findByRole('region', { name: 'What runs here' })
		expect(within(panel).getByText(/29\.9\.3 is current/)).toBeInTheDocument()
		expect(within(panel).getByText(/apt-get install --only-upgrade docker-ce/)).toBeInTheDocument()
		// Stackstead does not claim to keep Docker Engine up to date.
		expect(within(panel).queryByText(/keeps these up to date/)).not.toBeInTheDocument()
	})

	it('marks the server in the list when its Docker Engine is behind', async () => {
		api(false, () => ({ body: STATUS }), {
			'GET /api/v1/workspaces/w1/servers': {
				body: { servers: [{ ...SERVER, dockerBehind: true, dockerCurrent: '29.9.3' }] },
			},
		})
		renderAt('/w1/servers')
		expect(await screen.findByText('Docker Engine is behind')).toBeInTheDocument()
	})
})
