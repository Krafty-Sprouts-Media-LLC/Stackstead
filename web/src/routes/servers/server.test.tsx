// Tests for one server's page (redesign/v10-refresh refresh.js VIEWS.server): the header with its
// state, what needs you, how it is doing, what fills its disk, its apps, its memory and what still
// fits, and what it is.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Server } from '@/api/types'
import { chartTime, clock, when } from '@/lib/format'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const GB = 1024 ** 3
const server = (over: Partial<Server> & Record<string, unknown> = {}): Server => ({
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
const metrics = (range: string) => ({
	range,
	stepSeconds: 900,
	times: ['2026-11-18T09:00:00Z', '2026-11-18T09:15:00Z'],
	cpuPct: [10, 12],
	memUsedBytes: [GB, GB],
	diskUsedBytes: [80 * GB, 85 * GB],
	load1: [0.2, 0.4],
	netRxBps: [1, 1],
	netTxBps: [1, 1],
	memTotalBytes: 8 * GB,
	diskTotalBytes: 100 * GB,
})
const overview = {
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
					name: 'Booking',
					parts: [
						{
							serviceId: 'v1',
							name: 'web',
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
}

function api(s: Server, extra: Record<string, Reply> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [s] } },
		[`GET ${W}/servers/s1`]: { body: s },
		[`GET ${W}/servers/s1/metrics?range=24h`]: { body: metrics('24h') },
		[`GET ${W}/servers/s1/metrics?range=7d`]: { body: metrics('7d') },
		[`GET ${W}/overview?range=1h`]: { body: overview },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		...extra,
	})
}

describe('one server', () => {
	it('says how it is, with its numbers now and a warning when the disk fills', async () => {
		api(server())
		renderAt('/w1/servers/s1')
		// The heading is the name alone; its state sits beside it.
		expect(await screen.findByRole('heading', { level: 1, name: /^main-01/ })).toBeInTheDocument()
		expect(screen.getByText('Running, disk 85% full')).toBeInTheDocument()
		const row = screen.getByRole('article', { name: 'Disk 85% full' })
		expect(within(row).getByText(/15 GB of 100 GB is free/)).toBeInTheDocument()
		expect(within(row).getByRole('button', { name: 'Review clean-up' })).toBeInTheDocument()
		const figs = await screen.findByRole('region', { name: 'Resource usage' })
		expect(within(figs).getByText('12%')).toBeInTheDocument()
		expect(within(figs).getByText('85%')).toBeInTheDocument()
	})

	const buildsOf = (off: boolean) => ({
		limits: { cpu: 4, memoryBytes: 4 * GB, cacheBytes: 32 * GB, slots: 1 },
		defaults: { cpu: 4, memoryBytes: 4 * GB, cacheBytes: 32 * GB, slots: 1 },
		cacheUsedBytes: 0,
		running: [],
		off,
	})

	it('System details says builds run here when they are on', async () => {
		api(server({ builds: buildsOf(false) }))
		renderAt('/w1/servers/s1')
		expect(await screen.findByText(/^Run here, /)).toBeInTheDocument()
		expect(screen.getByText(/At most 1 at a time/)).toBeInTheDocument()
	})

	it('System details says builds are off on this server when they are off', async () => {
		api(server({ builds: buildsOf(true) }))
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('Off on this server')).toBeInTheDocument()
		expect(screen.queryByText(/^Run here, /)).not.toBeInTheDocument()
		expect(screen.queryByText(/At most 1 at a time/)).not.toBeInTheDocument()
	})

	// #1798: the header cannot say Healthy beside an open disk alert.
	it('says Healthy · disk filling, in amber, beside an open disk forecast', async () => {
		api(server({ latest: { ...server().latest, diskUsedBytes: 28 * GB } as Server['latest'] }), {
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
							name: 'main-01',
							title: 'Disk filling: main-01',
							what: "main-01's disk will be full in about 12 days at its pace (28% now).",
							link: '/w1/servers/s1',
						},
					],
				},
			},
		})
		renderAt('/w1/servers/s1')
		const word = await screen.findByText('Healthy · disk filling')
		expect(word).toHaveClass('text-warn-ink')
		expect(screen.queryByText('Healthy')).not.toBeInTheDocument()
	})

	it('says Disk full in about 2 days, in red, once the forecast is an outage', async () => {
		api(server({ latest: { ...server().latest, diskUsedBytes: 28 * GB } as Server['latest'] }), {
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						{
							id: 'a1',
							kind: 'disk-filling',
							subjectKind: 'server',
							subjectId: 's1',
							state: 'open',
							severity: 'outage',
							name: 'main-01',
							fullInDays: 2.2,
							what: 'x',
							link: '/w1/servers/s1',
						},
					],
				},
			},
		})
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('Disk full in about 2 days')).toHaveClass('text-err-ink')
		expect(screen.queryByText('Healthy')).not.toBeInTheDocument()
	})

	// The percentage never turns a red forecast amber; and no figure still says it is fast.
	it('stays red at 85% full, and says Disk filling fast when the alert carries no days', async () => {
		api(server(), {
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						{
							id: 'a1',
							kind: 'disk-filling',
							subjectKind: 'server',
							subjectId: 's1',
							state: 'open',
							severity: 'outage',
							name: 'main-01',
							what: 'x',
							link: '/w1/servers/s1',
						},
					],
				},
			},
		})
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('Disk filling fast')).toHaveClass('text-err-ink')
		expect(screen.queryByText('Running, disk 85% full')).not.toBeInTheDocument()
	})

	it('words each figure as drawn, and draws the chosen one: CPUs, steady, room for new apps', async () => {
		api(server())
		renderAt('/w1/servers/s1')
		const figs = await screen.findByRole('region', { name: 'Resource usage' })
		const cpu = within(figs).getByRole('button', { name: /^CPU: / })
		expect(cpu).toHaveTextContent(/of \d+ CPUs?/)
		expect(cpu).toHaveAttribute('aria-pressed', 'true')
		expect(await within(figs).findByText('Steady')).toBeInTheDocument()
		await userEvent.click(within(figs).getByRole('button', { name: /^Memory: / }))
		expect(within(figs).getByText(/room for new apps$/)).toBeInTheDocument()
		expect(within(figs).queryByText('Steady')).not.toBeInTheDocument()
		expect(within(figs).getByText('In and out')).toBeInTheDocument()
	})

	it('gives the network in megabytes a second: the helper sends bits a second (#827)', async () => {
		api(server(), {
			[`GET ${W}/servers/s1/metrics?range=24h`]: {
				body: { ...metrics('24h'), netRxBps: [null, 12e6], netTxBps: [null, 4e6] },
			},
		})
		renderAt('/w1/servers/s1')
		const figs = await screen.findByRole('region', { name: 'Resource usage' })
		// 16 million bits a second in and out is 2 MB/s, not 16.
		expect(await within(figs).findByText('2.0 MB/s')).toBeInTheDocument()
	})

	it('shows its address with a Copy, and its firewall only when its helper found one', async () => {
		api({ ...server(), ip: '203.0.113.7', firewall: { kind: 'ufw', closed: false } } as ReturnType<
			typeof server
		>)
		renderAt('/w1/servers/s1')
		expect(await screen.findByRole('button', { name: 'Copy the address 203.0.113.7' })).toBeInTheDocument()
		const what = await screen.findByRole('region', { name: 'System details' })
		expect(within(what).getByText('ufw, 80 and 443 open')).toBeInTheDocument()
	})

	// #1527 item 3: a helper that found its move record damaged says so on the server's page.
	it("says when its helper holds a damaged move record, in the helper's words", async () => {
		const words =
			"The record of a move on this server could not be read (lease.json: damaged), so the helper cannot tell whether that move committed. Run 'stackstead-agent move end' on this server."
		api({ ...server(), moveDamaged: words } as ReturnType<typeof server>)
		renderAt('/w1/servers/s1')
		expect(await screen.findByRole('alert')).toHaveTextContent('stackstead-agent move end')
	})

	it('says when security updates install, that they are off, or nothing when it cannot tell (#863)', async () => {
		const nextAt = new Date(Date.now() + 5 * 3_600_000).toISOString()
		api({ ...server(), securityUpdates: { on: true, nextAt } } as ReturnType<typeof server>)
		renderAt('/w1/servers/s1')
		expect(await screen.findByText(`Security updates at ${clock(nextAt)} your time`)).toBeInTheDocument()
	})

	it('says they run, with no time, when the reported next run is already past (#863)', async () => {
		const past = new Date(Date.now() - 3_600_000).toISOString()
		api({ ...server(), securityUpdates: { on: true, nextAt: past } } as ReturnType<typeof server>)
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('Security updates run by themselves')).toBeInTheDocument()
		expect(screen.queryByText(/your time/)).not.toBeInTheDocument()
	})

	it('says security updates are off (#863)', async () => {
		api({ ...server(), securityUpdates: { on: false } } as ReturnType<typeof server>)
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('Security updates are off on this server')).toBeInTheDocument()
	})

	it('says nothing about security updates when its helper cannot tell (#863)', async () => {
		api(server())
		renderAt('/w1/servers/s1')
		await screen.findByText('Operating system')
		expect(screen.queryByText(/Security updates/)).not.toBeInTheDocument()
	})

	it('shows what fills the disk with its history, and no Coming soon', async () => {
		api(server())
		renderAt('/w1/servers/s1')
		await screen.findByRole('heading', { level: 1, name: /^main-01/ })
		expect(screen.getByRole('region', { name: 'Disk space' })).toBeInTheDocument()
		expect(screen.queryByText(/Coming soon/)).not.toBeInTheDocument()
	})

	it('the disk figure says when the disk will be full at its pace, or that it is not filling', async () => {
		api(server(), {
			[`GET ${W}/servers/s1/metrics?range=24h`]: { body: { ...metrics('24h'), fullInDays: 21 } },
		})
		renderAt('/w1/servers/s1')
		const figs = await screen.findByRole('region', { name: 'Resource usage' })
		await userEvent.click(within(figs).getByRole('button', { name: /^Disk: / }))
		expect(await within(figs).findByText('Full in about 21 days')).toBeInTheDocument()
	})

	it('a disk that is not filling says so', async () => {
		api(server(), {
			[`GET ${W}/servers/s1/metrics?range=24h`]: { body: { ...metrics('24h'), fullInDays: null } },
		})
		renderAt('/w1/servers/s1')
		const figs = await screen.findByRole('region', { name: 'Resource usage' })
		await userEvent.click(within(figs).getByRole('button', { name: /^Disk: / }))
		expect(await within(figs).findByText('Not filling')).toBeInTheDocument()
	})

	it('changing the range asks for that range and keeps it in the address', async () => {
		const calls = api(server())
		const router = renderAt('/w1/servers/s1')
		await userEvent.click(await screen.findByRole('radio', { name: '7 days' }))
		await waitFor(() => expect(calls.some((c) => c.path.endsWith('metrics?range=7d'))).toBe(true))
		expect(router.state.location.search).toEqual({ range: '7d' })
	})

	it('shows what runs here, and the software Stackstead keeps', async () => {
		api(server({ dockerVersion: '29.1', caddyVersion: '2.11.7' }))
		renderAt('/w1/servers/s1')
		const here = await screen.findByRole('region', { name: 'Hosted apps' })
		expect((await within(here).findAllByRole('link', { name: /^Booking/ }))[0]).toHaveAttribute(
			'href',
			'/w1/apps/p1',
		)
		expect(screen.getByText('29.1')).toBeInTheDocument()
		expect(screen.getByText('2.11.7')).toBeInTheDocument()
	})

	it('says how much memory Stackstead itself uses beside the apps and the system (#781)', async () => {
		const MB = 1024 ** 2
		api(
			server({
				latest: {
					at: new Date().toISOString(),
					cpuPct: 12,
					memUsedBytes: 2 * GB,
					diskUsedBytes: 10 * GB,
					load1: 0.4,
					own: [
						{ name: 'helper', memBytes: 100 * MB },
						{ name: 'proxy', memBytes: 200 * MB },
					],
				},
			}),
		)
		renderAt('/w1/servers/s1')
		const bar = await screen.findByRole('img', { name: /^main-01 memory:/ })
		expect(bar).toHaveAccessibleName(/Stackstead 300 MB,/)
		expect(bar).toHaveAccessibleName(/, Kept free 1 GB,/)
	})

	it('leaves Stackstead out of the bar when an older helper does not say (#781)', async () => {
		api(server())
		renderAt('/w1/servers/s1')
		const bar = await screen.findByRole('img', { name: /^main-01 memory:/ })
		expect(bar).toHaveAccessibleName(/, Kept free 1 GB,/)
		expect(bar).not.toHaveAccessibleName(/Stackstead/)
	})

	it('the planner says 1 copy fits, not Up to 1 copies', async () => {
		api(server({ roomBytes: 512 * 2 ** 20 }))
		renderAt('/w1/servers/s1')
		const plan = await screen.findByRole('region', { name: 'Capacity planner' })
		expect(within(plan).getByText(/needed · 1 copy fits$/)).toBeInTheDocument()
	})

	it('the planner says what fits, what is tight, and never refuses', async () => {
		api(server({ roomBytes: 2 * GB }))
		renderAt('/w1/servers/s1')
		const plan = await screen.findByRole('region', { name: 'Capacity planner' })
		expect(within(plan).getByText('1 GB left')).toBeInTheDocument()
		expect(within(plan).getByText('1 GB needed · Up to 4 copies fit')).toBeInTheDocument()
		const copies = within(plan).getByLabelText('Copies')
		await userEvent.clear(copies)
		await userEvent.type(copies, '5')
		expect(plan).toHaveTextContent(/2\.5 GB needed/)
		expect(plan).not.toHaveTextContent('GB left')
	})

	describe('its memory: room for new apps, and each app used / limit (#2050)', () => {
		const MB = 1024 ** 2
		const withApp = (parts: { limitBytes: number; memBytes: number; cpuPct?: number }[]) => ({
			...overview,
			servers: [
				{
					id: 's1',
					apps: [
						{
							projectId: 'p1',
							name: 'Telema',
							parts: parts.map((p, i) => ({
								serviceId: `v${i}`,
								name: `web${i}`,
								kind: 'app',
								status: 'running',
								...p,
							})),
						},
					],
				},
			],
		})
		const big = server({
			memTotalBytes: 11.4 * GB,
			latest: {
				at: new Date().toISOString(),
				cpuPct: 12,
				memUsedBytes: 7 * GB,
				diskUsedBytes: 10 * GB,
				load1: 0.4,
			},
		})

		it('says the room the control server works out from what the server really uses', async () => {
			api(
				{ ...big, usedBytes: 7.2 * GB, roomBytes: 3.1 * GB },
				{ [`GET ${W}/overview?range=1h`]: { body: withApp([]) } },
			)
			renderAt('/w1/servers/s1')
			expect(await screen.findByText('3.1 GB room for new apps.')).toBeInTheDocument()
		})

		it('works the room out from the newest sample when an older control server sends none', async () => {
			api(big, { [`GET ${W}/overview?range=1h`]: { body: withApp([]) } })
			renderAt('/w1/servers/s1')
			// 11.4 less 7 in use less the 1.1 kept free.
			expect(await screen.findByText('3.3 GB room for new apps.')).toBeInTheDocument()
		})

		it('says each app as used / limit, with its CPU, and nothing counted', async () => {
			api(big, {
				[`GET ${W}/overview?range=1h`]: {
					body: withApp([
						{ limitBytes: GB, memBytes: 512 * MB, cpuPct: 20.5 },
						{ limitBytes: GB, memBytes: 300 * MB, cpuPct: 0.25 },
					]),
				},
			})
			renderAt('/w1/servers/s1')
			const row = await screen.findByRole('article', { name: 'Telema' })
			expect(within(row).getByText('Memory used / limit')).toBeInTheDocument()
			expect(within(row).getByText('0.8 GB / 2.0 GB')).toBeInTheDocument()
			expect(within(row).getByText('21%')).toBeInTheDocument()
			expect(screen.queryByText(/counted/)).not.toBeInTheDocument()
		})

		it('says no limit when a part has none', async () => {
			api(big, {
				[`GET ${W}/overview?range=1h`]: {
					body: withApp([{ limitBytes: 11.4 * GB, memBytes: 300 * MB }]),
				},
			})
			renderAt('/w1/servers/s1')
			expect(await screen.findByText('0.3 GB / no limit')).toBeInTheDocument()
		})
	})

	it('says when visitors cannot reach it, with the cause and Restart it for a stopped proxy (#455)', async () => {
		const low = {
			latest: {
				at: new Date().toISOString(),
				cpuPct: 12,
				memUsedBytes: 2 * GB,
				diskUsedBytes: 10 * GB,
				load1: 0.4,
			},
		}
		const calls = api(
			server({
				...low,
				reach: {
					checkedAt: '2026-11-24T12:00:00Z',
					http: 'refused',
					https: 'refused',
					reached: false,
					serves: true,
					cause: 'proxy',
				},
				firewall: { kind: 'ufw', opened: ['80/tcp'], checkedAt: '2026-11-24T11:00:00Z' },
			}),
			{ [`POST ${W}/servers/s1/proxy/restart`]: { status: 202, body: { restarting: true } } },
		)
		renderAt('/w1/servers/s1')
		// Its heading, and the app it hosts once that is read.
		expect((await screen.findAllByText('Running, but visitors cannot reach it')).length).toBeGreaterThan(0)
		expect(screen.getByText('Not answering from outside on ports 80 and 443')).toBeInTheDocument()
		expect(screen.getByText('ufw, 80 and 443 open')).toBeInTheDocument()
		const row = screen.getByRole('article', {
			name: 'main-01 does not answer from outside on ports 80 and 443',
		})
		expect(within(row).getByText(/web proxy is not running on main-01/)).toBeInTheDocument()
		await userEvent.click(within(row).getByRole('button', { name: 'Restart it' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/proxy/restart'))).toBe(true),
		)
	})

	it('says when a server reaches the control server through its old address, and why (#882)', async () => {
		api(
			server({
				helperLink: {
					using: 'wss://49-12-188-31.sslip.io:7443/connect',
					wanted: 'wss://panel.example.com:7443/connect',
					why: 'tls: failed to verify certificate',
				},
			}),
		)
		renderAt('/w1/servers/s1')
		const row = await screen.findByRole('article', {
			name: 'main-01 could not reach the control server at its new address',
		})
		expect(
			within(row).getByText(/connected through the old address 49-12-188-31\.sslip\.io:7443/),
		).toBeInTheDocument()
		expect(within(row).getByText(/panel\.example\.com:7443/)).toBeInTheDocument()
		expect(within(row).getByText('tls: failed to verify certificate')).toBeInTheDocument()
	})

	it('says when the address that worked stopped working and the helper is on its last resort (#955)', async () => {
		api(
			server({
				helperLink: {
					using: 'wss://49-12-188-31.sslip.io:7443/connect',
					wanted: 'wss://panel.example.com:7443/connect',
					why: 'tls: failed to verify certificate',
					lastResort: true,
				},
			}),
		)
		renderAt('/w1/servers/s1')
		const row = await screen.findByRole('article', {
			name: 'main-01 cannot reach the control server at panel.example.com:7443',
		})
		expect(
			within(row).getByText(/connected through the older address 49-12-188-31\.sslip\.io:7443/),
		).toBeInTheDocument()
		expect(within(row).getByText(/Cloudflare/)).toBeInTheDocument()
		expect(within(row).getByText('tls: failed to verify certificate')).toBeInTheDocument()
		expect(screen.queryByText(/at its new address/)).not.toBeInTheDocument()
	})

	it('a server on the address it was told shows no such row', async () => {
		api(server({}))
		renderAt('/w1/servers/s1')
		await within(await screen.findByRole('main')).findByText('main-01')
		expect(
			screen.queryByText(/could not reach the control server at its new address/),
		).not.toBeInTheDocument()
	})

	it('a firewall at the provider is the likely cause, with no Restart it', async () => {
		api(
			server({
				reach: {
					checkedAt: '2026-11-24T12:00:00Z',
					http: 'blocked',
					https: 'blocked',
					reached: false,
					serves: true,
					cause: 'provider-firewall',
				},
			}),
		)
		renderAt('/w1/servers/s1')
		const row = await screen.findByRole('article', {
			name: 'main-01 does not answer from outside on ports 80 and 443',
		})
		expect(within(row).getByText(/firewall at your provider/)).toBeInTheDocument()
		expect(within(row).queryByRole('button', { name: 'Restart it' })).not.toBeInTheDocument()
	})

	it('a server visitors reach says its proxy answers from outside', async () => {
		api(
			server({
				caddyVersion: '2.11.7',
				reach: {
					checkedAt: '2026-11-24T12:00:00Z',
					http: 'open',
					https: 'open',
					reached: true,
					serves: true,
				},
			}),
		)
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('Answers from outside')).toBeInTheDocument()
		expect(screen.queryByRole('article', { name: /does not answer from outside/ })).not.toBeInTheDocument()
	})

	it('the disk card draws its chart with the 90% line', async () => {
		api(server())
		renderAt('/w1/servers/s1')
		await userEvent.click(await screen.findByRole('button', { name: /^Disk: / }))
		expect(await screen.findByLabelText('main-01 disk')).toBeInTheDocument()
	})

	it('a server not reporting shows no numbers', async () => {
		api(server({ status: 'offline', latest: null, statusSentence: 'Not reporting since 09:00 (2 h).' }))
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('Not reporting since 09:00 (2 h).')).toBeInTheDocument()
		expect(screen.getByText('main-01 does not report now, so its memory is not known.')).toBeInTheDocument()
		expect(screen.getAllByText('No live data').length).toBeGreaterThan(0)
	})

	it("shows the time in the sentence on the viewer's clock, not as UTC (#1806)", async () => {
		const lastSeenAt = '2026-11-05T14:02:00Z'
		api(
			server({
				status: 'offline',
				latest: null,
				lastSeenAt,
				statusSentence: 'Not reporting since 14:02 UTC (4 minutes).',
			}),
		)
		renderAt('/w1/servers/s1')
		expect(
			await screen.findByText(`Not reporting since ${clock(lastSeenAt)} (4 minutes).`),
		).toBeInTheDocument()
	})

	// #1953: a short silence is not the red Offline, and what the helper reported is greyed.
	it('a silence of a minute says Reconnecting, not Offline, and greys Docker and the proxy with the time', async () => {
		const lastSeenAt = new Date(Date.now() - 90_000).toISOString()
		api(
			server({
				status: 'reconnecting',
				lastSeenAt,
				dockerVersion: '29.1.2',
				caddyVersion: '2.9.1',
				statusSentence: 'Not reporting for a moment: last heard from at 14:02 UTC (1 minute ago).',
			}),
		)
		renderAt('/w1/servers/s1')
		expect((await screen.findAllByText('Reconnecting…')).length).toBeGreaterThan(0)
		expect(screen.queryByText('Offline')).not.toBeInTheDocument()
		const at = chartTime(lastSeenAt, false)
		expect(await screen.findByText(`29.1.2, as of ${at}`)).toBeInTheDocument()
		expect(screen.getByText(`2.9.1, as of ${at}`)).toBeInTheDocument()
	})

	it('says the day in "as of" when the report is old, and never "just now" while reconnecting', async () => {
		const lastSeenAt = new Date(Date.now() - 30 * 3_600_000).toISOString()
		api(server({ status: 'offline', lastSeenAt, dockerVersion: '29.1.2', statusSentence: 'Not reporting.' }))
		renderAt('/w1/servers/s1')
		expect(await screen.findByText(`29.1.2, as of ${when(lastSeenAt)}`)).toBeInTheDocument()
	})

	it('says a date, not a weekday, in "as of" past a week', async () => {
		const lastSeenAt = new Date(Date.now() - 10 * 86_400_000).toISOString()
		api(server({ status: 'offline', lastSeenAt, dockerVersion: '29.1.2', statusSentence: 'Not reporting.' }))
		renderAt('/w1/servers/s1')
		const text = `29.1.2, as of ${when(lastSeenAt)}`
		expect(await screen.findByText(text)).toBeInTheDocument()
		expect(text).not.toMatch(/\b(Mon|Tue|Wed|Thu|Fri|Sat|Sun)\b/)
	})

	it('Docker and the proxy are not marked as of a time while the helper reports', async () => {
		api(server({ dockerVersion: '29.1.2' }))
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('29.1.2')).toBeInTheDocument()
		expect(screen.queryByText(/as of/)).not.toBeInTheDocument()
	})

	// #1953: the sidebar read its own list, so it could keep the old state after the page showed the new.
	// Since v10 the frame lists no server's state at all: the page alone says it, so nothing can disagree.
	it('nothing in the frame keeps an old state the page no longer shows', async () => {
		const gone = server({ status: 'offline', statusSentence: 'Not reporting.' })
		api(server(), { [`GET ${W}/servers`]: { body: { servers: [gone] } } })
		renderAt('/w1/servers/s1')
		await screen.findByRole('heading', { level: 1, name: /^main-01/ })
		expect(screen.queryByRole('img', { name: 'Offline' })).not.toBeInTheDocument()
	})

	it('its tabs lead to Terminal and Settings', async () => {
		api(server())
		renderAt('/w1/servers/s1')
		const tabs = await screen.findByRole('navigation', { name: 'Server sections' })
		expect(within(tabs).getByRole('link', { name: 'Settings' })).toHaveAttribute(
			'href',
			'/w1/servers/main-01/settings',
		)
		expect(within(tabs).getByRole('link', { name: 'Overview' })).toHaveAttribute('aria-current', 'page')
	})

	it('a server that is gone says so', async () => {
		api(server(), {
			[`GET ${W}/servers/s1`]: { status: 404, body: { error: { code: 'not_found', message: 'Not found.' } } },
		})
		renderAt('/w1/servers/s1')
		expect(await screen.findByRole('heading', { level: 1, name: 'Server not found' })).toBeInTheDocument()
	})

	it('a failed read of what runs here says so, not that nothing runs', async () => {
		api(server(), {
			[`GET ${W}/overview?range=1h`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1/servers/s1')
		const here = await screen.findByRole('region', { name: 'Hosted apps' })
		expect(await within(here).findByText(/could not be read/)).toBeInTheDocument()
		expect(within(here).queryByText('Nothing runs here yet.')).not.toBeInTheDocument()
	})

	it('an offline server draws no memory bar from stale numbers', async () => {
		api(server({ status: 'offline', statusSentence: 'Not reporting.' }))
		renderAt('/w1/servers/s1')
		const here = await screen.findByRole('region', { name: 'Hosted apps' })
		await within(here).findAllByRole('link', { name: /^Booking/ })
		expect(here).toHaveTextContent('Booking')
		expect(screen.getByText('main-01 does not report now, so its memory is not known.')).toBeInTheDocument()
		expect(screen.queryByRole('img', { name: /^main-01 memory:/ })).not.toBeInTheDocument()
	})

	it('draws CPU, memory, disk and network, each when it is chosen', async () => {
		api(server())
		renderAt('/w1/servers/s1')
		expect(await screen.findByLabelText(/^main-01 CPU/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: /^Memory: / }))
		expect(screen.getByLabelText('main-01 memory')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: /^Network: / }))
		expect(screen.getByLabelText('main-01 network')).toBeInTheDocument()
	})
})

describe('one read that fails (#2425)', () => {
	it('keeps the page as it was', async () => {
		let down = false
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/servers`]: { body: { servers: [server()] } },
			[`GET ${W}/servers/s1`]: () =>
				down
					? { status: 500, body: { error: { code: 'internal', message: 'Something went wrong.' } } }
					: { body: server() },
		})
		renderAt('/w1/servers/s1')
		await screen.findByRole('heading', { level: 1, name: /^main-01/ })
		down = true
		const before = calls.filter((c) => c.path === `${W}/servers/s1`).length
		window.dispatchEvent(new Event('visibilitychange'))
		await waitFor(() =>
			expect(calls.filter((c) => c.path === `${W}/servers/s1`).length).toBeGreaterThan(before),
		)
		await new Promise((r) => setTimeout(r, 100))
		expect(screen.getByRole('heading', { level: 1, name: /^main-01/ })).toBeInTheDocument()
		expect(screen.queryByText(/It could not be read/)).not.toBeInTheDocument()
	})

	it('offers no Change beside a firewall Stackstead does not manage (#2423)', async () => {
		api(server({ firewall: { kind: 'ufw' } }))
		renderAt('/w1/servers/s1')
		expect(await screen.findByText('Firewall')).toBeInTheDocument()
		expect(document.querySelector('a[href$="settings?sec=security"]')).toBeNull()
	})
})
