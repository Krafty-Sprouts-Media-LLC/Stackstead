// Tests for Servers, v6 (redesign/v6/views/servers.js VIEWS.servers): the
// sentence on the fleet, a line per server with its size and its CPU, memory
// and disk now, its helper and when it last reported.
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
			body: { running: 'v0.3.0', sourceSet: false, days: [], progress: { step: '' } },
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
										// What it books (#1619), not its 2 GB ceiling, is what counts as set aside.
										bookedBytes: 1.5 * GB,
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

describe('Servers', () => {
	it('gives a row per server with its numbers now', async () => {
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
		expect(
			await within(await screen.findByRole('main')).findByRole('link', { name: /^control-01/ }),
		).toHaveAttribute('href', '/w1/control')
		const row = (
			await within(await screen.findByRole('main')).findByRole('link', { name: /^main-01/ })
		).closest('tr') as HTMLElement
		expect(within(row).getByRole('link', { name: /^main-01/ })).toHaveAttribute('href', '/w1/servers/main-01')
		expect(within(row).getByText(/^4 vCPU, /)).toBeInTheDocument()
		expect(within(row).getByRole('meter', { name: 'main-01 disk' })).toHaveAttribute('aria-valuenow', '85')
		expect(within(row).getByRole('meter', { name: 'main-01 cpu' })).toHaveAttribute('aria-valuenow', '12')
		// The helper's version is on the server's own page, not in the list.
		expect(within(row).queryByText('v0.8.0')).not.toBeInTheDocument()
	})

	it('a server not reporting shows no numbers', async () => {
		api([server({ status: 'offline', latest: null })])
		renderAt('/w1/servers')
		const row = (
			await within(await screen.findByRole('main')).findByRole('link', { name: /^main-01/ })
		).closest('tr') as HTMLElement
		expect(within(row).queryByRole('meter')).not.toBeInTheDocument()
		expect(within(row).getByText('Offline')).toBeInTheDocument()
		expect(within(row).getAllByText('No live data').length).toBe(3)
	})

	// V7 (redesign/v7 views/servers7.js VIEWS.servers): a number line, then one lined-up table.
	it('shows a workspace owner who is not an instance admin the control server, not a link to it (#1742)', async () => {
		api([server({})], { ...ME, user: { ...ME.user, instanceAdmin: false } })
		renderAt('/w1/servers')
		const main = await screen.findByRole('main')
		const name = await within(main).findByText('control-01')
		expect(name.closest('a')).toBeNull()
		expect(within(main).queryByRole('link', { name: /control-01/ })).toBeNull()
		// It is told an update is ready, but they could not do it.
		expect(within(main).queryByText('Update')).toBeNull()
	})

	// #1778: a member who is not an instance admin can't read its health, so its state says only
	// what they may know: Running, or Updating while an update runs.
	it('says Running, or Updating, to a member who is not an instance admin, never Healthy (#1778)', async () => {
		const notAdmin = { ...ME, user: { ...ME.user, instanceAdmin: false } }
		api([server({})], notAdmin)
		renderAt('/w1/servers')
		const row = (await within(await screen.findByRole('main')).findByText('control-01')).closest(
			'tr',
		) as HTMLElement
		expect(within(row).getByText('Running')).toBeInTheDocument()
		expect(within(row).queryByText('Healthy')).toBeNull()
		cleanup()
		api([server({})], notAdmin, true)
		renderAt('/w1/servers')
		const busy = (await within(await screen.findByRole('main')).findByText('control-01')).closest(
			'tr',
		) as HTMLElement
		expect(await within(busy).findByText('Updating')).toBeInTheDocument()
	})

	// #1731: each server's own booked total, not only the parts the viewer sees.
	it('sums what each server says it books', async () => {
		api([server({ bookedBytes: 3 * GB }), server({ id: 's2', name: 'edge-02', bookedBytes: GB })])
		renderAt('/w1/servers')
		const line = await screen.findByLabelText('The servers in numbers')
		await waitFor(() => expect(line.textContent).toContain('4 GB of 16 GB'))
	})

	it('opens with a number line, then one table with the control server first', async () => {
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
		const table = await screen.findByRole('table', { name: 'Servers' })
		const line = await screen.findByLabelText('The servers in numbers')
		await waitFor(() => expect(line.textContent).toContain('1.5 GB of 16 GB'))
		const cells = Array.from(line.querySelectorAll('div')).map((d) => d.textContent)
		expect(cells).toEqual(['Servers3', 'Apps1', 'Memory set aside1.5 GB of 16 GB', 'Needs you2'])
		expect(
			within(table)
				.getAllByRole('columnheader')
				.map((h) => h.textContent),
		).toEqual(['Server', 'State', 'Apps', 'CPU', 'Memory set aside', 'Disk', ''])
		const rows = within(table).getAllByRole('row').slice(1)
		expect(rows.map((r) => within(r).getAllByRole('link')[0].textContent)).toEqual([
			'control-01Control, Stackstead v0.3.0',
			'main-014 vCPU, 8 GB',
			'edge-024 vCPU, 8 GB. Not reporting.',
		])
		// The control server is told it has an update; the disk of a full one warns.
		expect(within(rows[0]).getByText('Update')).toBeInTheDocument()
		expect(within(rows[1]).getByText('Disk 85% full')).toBeInTheDocument()
	})

	// #1798: the list says the same as the header: never Healthy beside an open disk forecast.
	it('says Healthy · disk filling in amber on a row with an open disk forecast', async () => {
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
		const word = await screen.findByText('Healthy · disk filling')
		expect(word).toHaveClass('text-warn')
	})
})
