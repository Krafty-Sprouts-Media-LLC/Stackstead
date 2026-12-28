// Tests for Home: the Overview, v10 (redesign/v10 overview.js, #2046 step 3). What needs you is
// worked out from real data and shown with its fix and "Ask why"; the totals, Performance, the
// apps, the activity and the servers come from the API; an empty workspace gets the first run; a source that cannot be read says so, and no traffic is
// never a made-up number.
import { cleanup, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Alert } from '@/api/alerts'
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
	it('says one backup cause once per app, naming its parts (#1637)', () => {
		const backup = (id: string, name: string, app = 'p1') =>
			({
				id,
				kind: 'backup-failing',
				subjectKind: 'service',
				subjectId: id,
				serviceId: id,
				name,
				severity: 'action',
				state: 'open',
				title: `Backup failing: ${name}`,
				what: `The backup of ${name} failed.`,
				detail: 'serverla does not hold the backup key',
				link: `/w/w1/backups?app=${app}&part=${id}`,
			}) as Alert
		const items = attention(
			[],
			[],
			[],
			[],
			[backup('a', 'worker'), backup('b', 'web'), backup('c', 'db', 'p2')],
		)
		expect(items.map((i) => i.title)).toEqual([
			'Backups failing for 2 parts: worker, web',
			'Backup failing: db',
		])
		expect(items[0]).toMatchObject({
			tone: 'warn',
			body: 'serverla does not hold the backup key',
			href: '/backups?app=p1',
		})
		expect(items[0].alert).toBeUndefined()
	})

	it("shows a server's grouped backup alert as one card, and none for its parts (#1951)", () => {
		const group = {
			id: 'g1',
			kind: 'backup-group',
			subjectKind: 'server',
			subjectId: 'hash',
			serviceId: null,
			name: 'biokpo',
			severity: 'action',
			state: 'open',
			title: 'Backups skipped on biokpo: 2 apps (3 parts)',
			what: 'biokpo skipped backups for 2 apps (3 parts): shop (web, db), blog (web).',
			detail: 'Skipped: the server was busy or offline for over 2 hours, so this backup did not start.',
			link: '/w1/backups',
			members: [
				{ serviceId: 's1', name: 'web', appId: 'p1', app: 'shop' },
				{ serviceId: 's2', name: 'db', appId: 'p1', app: 'shop' },
				{ serviceId: 's3', name: 'web', appId: 'p2', app: 'blog' },
			],
		} as Alert
		const cov = (serviceId: string, name: string, projectId: string) =>
			({
				serviceId,
				name,
				kind: 'app',
				projectId,
				project: projectId,
				state: 'failing',
				reason: 'Skipped',
			}) as never
		const items = attention(
			[],
			[],
			[],
			[cov('s1', 'web', 'p1'), cov('s2', 'db', 'p1'), cov('s3', 'web', 'p2')],
			[group],
		)
		expect(items).toHaveLength(1)
		expect(items[0]).toMatchObject({
			title: 'Backups skipped on biokpo: 2 apps (3 parts)',
			about: { kind: 'explain', alertId: 'g1' },
		})
	})

	it("a grouped strip's named link is used as it is, without its part (#1941)", () => {
		const named = (id: string, name: string) =>
			({
				id,
				kind: 'backup-failing',
				subjectKind: 'service',
				subjectId: id,
				serviceId: id,
				name,
				severity: 'action',
				state: 'open',
				title: `Backup failing: ${name}`,
				what: `The backup of ${name} failed.`,
				detail: 'serverla does not hold the backup key',
				link: `/w1/backups?app=p1&part=${name}`,
			}) as Alert
		const items = attention([], [], [], [], [named('a', 'worker'), named('b', 'web')])
		expect(items[0]).toMatchObject({
			title: 'Backups failing for 2 parts: worker, web',
			to: '/w1/backups?app=p1',
		})
	})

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

	it('a nearly full disk points to the server, with no clearing button', () => {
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
		expect(disk).not.toHaveProperty('soon')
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
	range: '24h',
	stepSeconds: 600,
	times: Array.from({ length: 144 }, (_, i) => new Date(Date.now() - (143 - i) * 600_000).toISOString()),
	traffic: { requests: Array(144).fill(null), r5xx: Array(144).fill(null), p50Ms: Array(144).fill(null) },
	lastMinute: { requests: 0, failedPct: 0, p50Ms: null },
	servers: [],
	...over,
})

const OV = `GET ${W}/overview?range=24h&compare=day`

function api(extra: Parameters<typeof mockApi>[0] = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [server()] } },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({})] } },
		[`GET ${W}/deployments?limit=200`]: { body: { deployments: [dep({})] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[OV]: { body: overview() },
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/activity?limit=12`]: { body: { items: [] } },
		[`GET ${W}/uptime`]: { body: { checks: [] } },
		[`GET ${W}/backups/runs?limit=300`]: { body: { runs: [] } },
		[`GET ${W}/backups/coverage`]: { body: { services: [] } },
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		...extra,
	})
}

const region = (name: string) => screen.findByRole('region', { name })

/** One open alert, as the alerts list gives it. */
const alert = (over: Partial<Alert> = {}) =>
	({
		id: 'a1',
		kind: 'restore-test-failed',
		subjectKind: 'service',
		subjectId: 's1',
		serviceId: 's1',
		name: 'redis',
		severity: 'action',
		state: 'open',
		openedAt: new Date().toISOString(),
		resolvedAt: null,
		snoozedUntil: null,
		snoozedTillResolved: false,
		title: 'Restore test failed: redis',
		what: 'A restore test of redis failed.',
		matters: '',
		todo: '',
		detail: '',
		link: '/w1/backups?app=p1&part=redis',
		...over,
	}) as Alert

describe('Home', () => {
	it('is the Overview: its heading, Create and the six panels in the drawing’s order', async () => {
		api()
		renderAt('/w1')
		expect(await screen.findByRole('heading', { level: 1, name: /^Overview/ })).toBeInTheDocument()
		// The drawing's Customize waits on #2091.
		expect(screen.queryByRole('button', { name: /Customize/ })).not.toBeInTheDocument()
		expect(screen.getAllByRole('button', { name: /^Create/ }).length).toBeGreaterThan(0)
		const names = ['Workspace totals', 'Performance', 'Needs attention', 'Apps', 'Recent activity', 'Servers']
		const found = await Promise.all(names.map((n) => region(n)))
		for (let i = 1; i < found.length; i++)
			expect(found[i - 1].compareDocumentPosition(found[i]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	})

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
		const needs = await region('Needs attention')
		expect(await within(needs).findByText('An outage would reach nobody')).toBeInTheDocument()
		expect(within(needs).getByRole('link', { name: /Choose where alerts go/ })).toHaveAttribute(
			'href',
			'/w1/settings/alerts',
		)
	})

	it('an open alert is one row to the alert itself, where its fix is (#2159)', async () => {
		api({ [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert()] } } })
		renderAt('/w1')
		const needs = await region('Needs attention')
		const row = await within(needs).findByRole('article', { name: alert().title })
		expect(within(row).getByRole('link')).toHaveAttribute('href', `/w1/alerts?alert=${alert().id}`)
	})

	it('counts what needs you, and the failed deploy is in the list', async () => {
		api({ [`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'failed' })] } } })
		renderAt('/w1')
		const needs = await region('Needs attention')
		expect(await within(needs).findByText("booking-api's last deploy failed")).toBeInTheDocument()
		expect(within(needs).getByRole('heading', { level: 2 })).toHaveTextContent('Needs attention1')
	})

	it('says everything is running when nothing needs you', async () => {
		api()
		renderAt('/w1')
		const needs = await region('Needs attention')
		expect(await within(needs).findByText('Everything is running. Nothing needs you.')).toBeInTheDocument()
	})

	it('shows five problems, and the rest one press away, never hidden', async () => {
		const many = Array.from({ length: 8 }, (_, i) =>
			alert({
				id: `a${i}`,
				kind: `kind-${i}`,
				subjectKind: 'server',
				subjectId: `sv${i}`,
				serviceId: null,
				title: `Problem ${i + 1}`,
			}),
		)
		api({ [`GET ${W}/alerts?state=open`]: { body: { alerts: many } } })
		renderAt('/w1')
		const needs = await region('Needs attention')
		await within(needs).findByText('Problem 1')
		expect(within(needs).queryByText('Problem 6')).not.toBeInTheDocument()
		await userEvent.click(within(needs).getByRole('button', { name: 'Show all 8' }))
		expect(within(needs).getByText('Problem 8')).toBeInTheDocument()
		expect(within(needs).getByRole('link', { name: 'View alert history' })).toHaveAttribute(
			'href',
			'/w1/alerts',
		)
	})

	it('the figures come from the overview, over the range chosen', async () => {
		const requests = Array(144).fill(100)
		api({
			[OV]: {
				body: overview({
					traffic: { requests, r5xx: Array(144).fill(1), p50Ms: Array(144).fill(84) },
					lastMinute: { requests: 120, failedPct: 0.5, p50Ms: 84 },
				}),
			},
		})
		renderAt('/w1')
		const perf = await region('Performance')
		expect(await within(perf).findByText('14.4K')).toBeInTheDocument()
		expect(within(perf).getByText('84 ms')).toBeInTheDocument()
		expect(within(perf).getByText('1%')).toBeInTheDocument()
		expect(within(perf).getByRole('slider', { name: /Requests per minute/ })).toBeInTheDocument()
		expect(within(perf).getByText(/120 in the last minute/)).toBeInTheDocument()
	})

	it('no traffic says so, and draws no chart', async () => {
		api()
		renderAt('/w1')
		const perf = await region('Performance')
		expect(await within(perf).findByText('No traffic yet')).toBeInTheDocument()
		expect(within(perf).queryByRole('slider')).not.toBeInTheDocument()
	})

	it('compares with the same hours a day before, and the arrow keys move the reading', async () => {
		api({
			[OV]: {
				body: overview({
					traffic: { requests: Array(144).fill(20), r5xx: Array(144).fill(0), p50Ms: Array(144).fill(84) },
					before: { requests: Array(144).fill(10), r5xx: Array(144).fill(0), p50Ms: Array(144).fill(84) },
				}),
			},
		})
		renderAt('/w1')
		const perf = await region('Performance')
		const up = await within(perf).findByTitle('Compared with: previous 24h')
		expect(up).toHaveTextContent('Up100%')
		const plot = within(perf).getByRole('slider')
		plot.focus()
		await userEvent.keyboard('{ArrowLeft}')
		expect(plot).toHaveAttribute('aria-valuenow', '141')
		expect(plot.getAttribute('aria-valuetext')).toMatch(/: 2$/)
		await userEvent.click(within(perf).getByRole('button', { name: 'Previous 24h' }))
		expect(within(perf).getByRole('button', { name: 'Previous 24h' })).toHaveAttribute(
			'aria-pressed',
			'false',
		)
	})

	it('leaves the step still being counted out of the line, and draws a quiet app whole (#2157)', async () => {
		const n = 144
		const some = (v: number) => Array.from({ length: n }, (_, i) => (i % 3 ? 0 : v))
		api({
			[OV]: {
				body: overview({
					traffic: {
						requests: some(6),
						r5xx: Array(n).fill(0),
						p50Ms: Array.from({ length: n }, (_, i) => (i % 3 ? null : 84)),
					},
				}),
			},
		})
		renderAt('/w1')
		const perf = await region('Performance')
		const plot = await within(perf).findByRole('slider')
		expect(plot).toHaveAttribute('aria-valuemax', '142')
		// Under one request a minute, each mark of the axis says its own number.
		const axis = perf.querySelector('[data-match="axis"]')?.textContent
		expect(axis).toBe('10.750.50.250')
		await userEvent.click(within(perf).getByRole('button', { name: /^Response time/ }))
		const line = plot.querySelector('path.stroke-brand')?.getAttribute('d') ?? ''
		expect(line.match(/M/g)).toHaveLength(1)
		expect(line.match(/L/g)?.length).toBeGreaterThan(40)
	})

	it('lists the apps with their state, server and last deploy, and lays them out as a map by server', async () => {
		api({
			[OV]: {
				body: overview({
					appRequests: { p1: 42 },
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
		const apps = await region('Apps')
		const row = await within(apps).findByRole('link', { name: /^Customer Portal/ })
		expect(row).toHaveAttribute('href', '/w1/apps/p1')
		expect(within(row).getByText('edge-01')).toBeInTheDocument()
		expect(await within(row).findByText('42')).toBeInTheDocument()
		await userEvent.click(within(apps).getByRole('radio', { name: 'Server map' }))
		const host = within(apps).getByRole('region', { name: 'edge-01' })
		expect(within(host).getByRole('link', { name: /Customer Portal/ })).toHaveAttribute('href', '/w1/apps/p1')
	})

	it('the Stackstead way counts apps that follow it', async () => {
		api({
			[`GET ${W}/projects/p1/notes`]: {
				body: { notes: [{ id: 'n1', kind: 'todo', text: 'Stop cleanly on SIGTERM', doneAt: null }] },
			},
		})
		renderAt('/w1')
		const apps = await region('Apps')
		expect(await within(apps).findByText(/0 of 1 apps follow it, 1 To do left/)).toBeInTheDocument()
	})

	it('apps whose notes could not be read do not count as following the Stackstead way', async () => {
		api({
			[`GET ${W}/projects/p1/notes`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1')
		const apps = await region('Apps')
		expect(await within(apps).findByText(/could not be read/)).toBeInTheDocument()
		expect(within(apps).queryByText(/1 of 1 apps follow it/)).not.toBeInTheDocument()
	})

	it('each server shows its apps, size, room and meters; an empty one offers its first app', async () => {
		api({
			[`GET ${W}/servers`]: { body: { servers: [server({ roomBytes: 3 * 1024 ** 3 })] } },
			[OV]: { body: overview({ servers: [{ id: 'sv1', apps: [] }] }) },
		})
		renderAt('/w1')
		const fleet = await region('Servers')
		expect(await within(fleet).findByText(/0 apps · 4 vCPU · 8 GB · 3 GB room left/)).toBeInTheDocument()
		expect(within(fleet).getByRole('meter', { name: 'edge-01 Disk' })).toHaveAttribute('aria-valuenow', '40')
		expect(within(fleet).getByRole('link', { name: 'Add its first app' })).toHaveAttribute(
			'href',
			'/w1/new/app',
		)
	})

	it('Recent activity shows a deploy under way first, with its step', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'running' })] } },
			[`GET ${W}/activity?limit=12`]: {
				body: {
					items: [
						{
							id: 1,
							at: new Date().toISOString(),
							actorKind: 'user',
							actorLabel: 'Ada',
							action: 'deploy',
							targetKind: 'project',
							targetId: 'p1',
							summary: 'Deployed Customer Portal',
							tag: '',
							detail: null,
						},
					],
				},
			},
		})
		renderAt('/w1')
		const act = await region('Recent activity')
		const going = await within(act).findByText(/Customer Portal is deploying/)
		const done = within(act).getByText('Deployed Customer Portal')
		expect(going.compareDocumentPosition(done) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
		expect(within(act).getByRole('link', { name: 'View all' })).toHaveAttribute('href', '/w1/activity')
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
		expect(screen.queryByText('Everything is running. Nothing needs you.')).not.toBeInTheDocument()
		expect(await region('Performance')).toBeInTheDocument()
		expect(within(await region('Servers')).getByText(/The servers could not be read/)).toBeInTheDocument()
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

	it('a failed overview says so, not no traffic and empty servers', async () => {
		api({
			[OV]: { status: 500, body: { error: { code: 'internal', message: 'Something went wrong.' } } },
		})
		renderAt('/w1')
		const perf = await region('Performance')
		expect(await within(perf).findByText('Could not be read')).toBeInTheDocument()
		expect(within(perf).queryByText('No traffic yet')).not.toBeInTheDocument()
		expect(within(await region('Servers')).getByText(/What runs here could not be read/)).toBeInTheDocument()
		expect(screen.getByText(/the traffic and memory/)).toBeInTheDocument()
	})
})

describe('Home, the first run', () => {
	it('a new workspace gets the first run, and no panels', async () => {
		api({
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		expect(await screen.findByText('Join your first server')).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Performance' })).not.toBeInTheDocument()
	})

	it('draws the first run as v10 does: a welcome, three steps, the first thing to do marked, the rest waiting', async () => {
		api({
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		expect(
			await screen.findByRole('heading', { level: 1, name: 'Welcome to Stackstead.' }),
		).toBeInTheDocument()
		expect(screen.getByRole('progressbar', { name: 'Steps done' })).toHaveAttribute('aria-valuenow', '0')
		const steps = within(screen.getByRole('list', { name: 'Getting started' })).getAllByRole('listitem')
		expect(steps.map((c) => within(c).getByRole('heading', { level: 2 }).textContent)).toEqual([
			'Join your first server',
			'Add your first app',
			'Deploy it',
		])
		expect(steps.map((c) => c.dataset.state)).toEqual(['now', 'wait', 'wait'])
		expect(steps[0]).toHaveAttribute('aria-current', 'step')
		expect(within(steps[0]).getByRole('link', { name: 'Add a server' })).toHaveAttribute(
			'href',
			'/w1/new/server',
		)
		// With no server, the app step says what it waits for and offers nothing.
		expect(within(steps[1]).getByText('Once a server has joined.')).toBeInTheDocument()
		expect(within(steps[1]).queryByRole('link')).not.toBeInTheDocument()
	})

	const states = () =>
		within(screen.getByRole('list', { name: 'Getting started' }))
			.getAllByRole('listitem')
			.map((c) => c.dataset.state)

	it('keeps the first run after the app is added, until its first deploy has succeeded (#1801)', async () => {
		api({ [`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } } })
		renderAt('/w1')
		const open = await screen.findByRole('link', { name: 'Open the app' })
		expect(open).toHaveAttribute('href', '/w1/apps/p1')
		expect(states()).toEqual(['done', 'done', 'now'])
		expect(screen.getByText('2 of 3 done')).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Performance' })).not.toBeInTheDocument()
	})

	it('a first deploy that failed ends the first run: its failure is what needs you (#1801)', async () => {
		api({ [`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'failed' })] } } })
		renderAt('/w1')
		expect(await region('Needs attention')).toBeInTheDocument()
		expect(screen.queryByRole('list', { name: 'Getting started' })).not.toBeInTheDocument()
	})

	it('an old deploy of a deleted app does not tick the deploy step (#1801)', async () => {
		api({
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'succeeded' })] } },
		})
		renderAt('/w1')
		await screen.findByRole('list', { name: 'Getting started' })
		await screen.findByRole('link', { name: 'Add an app' })
		expect(states()).toEqual(['done', 'now', 'wait'])
	})

	it('ticks no step while the servers are being read (#1801)', async () => {
		api({
			[`GET ${W}/servers`]: (): Promise<Reply> => new Promise(() => {}),
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		await screen.findByRole('list', { name: 'Getting started' })
		expect(states()).toEqual(['wait', 'wait', 'wait'])
		expect(screen.queryByRole('link', { name: 'Add a server' })).not.toBeInTheDocument()
	})

	it('says the servers could not be read, and ticks nothing (#1801)', async () => {
		api({
			[`GET ${W}/servers`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		expect((await screen.findAllByText('The servers could not be read.')).length).toBeGreaterThan(0)
		expect(states()).toEqual(['wait', 'wait', 'wait'])
	})

	it('a viewer in a workspace with a server sees step 2 as the one to do, with no link (#1801)', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': {
				body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'viewer' }] },
			},
			[`GET ${W}/servers`]: { body: { servers: [server()] } },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		expect(await screen.findByText('An owner or admin of this workspace adds apps.')).toBeInTheDocument()
		expect(states()).toEqual(['done', 'now', 'wait'])
		expect(screen.queryByRole('link', { name: 'Add an app' })).not.toBeInTheDocument()
	})

	it('a workspace with a server and no app has step 1 ticked and Add an app as the thing to do (#1801)', async () => {
		api({
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		await screen.findByRole('list', { name: 'Getting started' })
		const add = await screen.findByRole('link', { name: 'Add an app' })
		expect(add).toHaveAttribute('href', '/w1/new/app')
		const steps = within(screen.getByRole('list', { name: 'Getting started' })).getAllByRole('listitem')
		expect(steps.map((c) => c.dataset.state)).toEqual(['done', 'now', 'wait'])
		expect(within(steps[0]).getAllByText('Done').length).toBeGreaterThan(0)
		expect(within(steps[0]).queryByRole('link')).not.toBeInTheDocument()
		expect(within(steps[2]).getByText('Ticks when the app is live.')).toBeInTheDocument()
	})

	it("a viewer's first run does not offer what they cannot do", async () => {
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

describe('Home, the Stackstead fact and the control server', () => {
	it('says how far an update has gone', async () => {
		api({
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: false } },
			'GET /api/v1/admin/updates': {
				body: {
					running: '0.8.0',
					channel: 'rc',
					offer: null,
					progress: { version: '0.8.1', step: 'backing up', error: '' },
				},
			},
		})
		renderAt('/w1')
		const fleet = await region('Servers')
		expect(await within(fleet).findByText('Stackstead 0.8.0, updating, 50%')).toBeInTheDocument()
	})

	it('an offer says it is ready, with Update now beside it', async () => {
		api({
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
			'GET /api/v1/admin/updates': { body: { running: '0.8.0', channel: 'rc', offer: { version: '0.8.1' } } },
		})
		renderAt('/w1')
		const fleet = await region('Servers')
		expect(await within(fleet).findByText(/0\.8\.1 is ready/)).toBeInTheDocument()
		expect(within(fleet).getByRole('link', { name: 'Update now' })).toBeInTheDocument()
	})

	it('shows a workspace owner who is not an instance admin the control server, not a link to it (#1742)', async () => {
		api({
			'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: false } } },
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const fleet = await region('Servers')
		const name = await within(fleet).findByText('control-01')
		expect(name.closest('a')).toBeNull()
		expect(within(fleet).getByText('Control server · runs Stackstead')).toBeInTheDocument()
		expect(within(fleet).getByText('Stackstead 0.8.0')).toBeInTheDocument()
	})
})

describe('Home, backups and certificates', () => {
	it('says the words today’s Home led with', () => {
		expect(headline(0, false, true)).toBe('Looking at everything…')
		expect(headline(0, false, false)).toBe('Everything is running. Nothing needs you.')
		expect(headline(2, false, false, 5)).toBe('5 apps are running. 2 things need you.')
	})

	it('with no backups set up, says so instead of a missed night', async () => {
		api()
		renderAt('/w1')
		const totals = await region('Workspace totals')
		expect(await within(totals).findByText('No backups are set up yet')).toBeInTheDocument()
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
		const totals = await region('Workspace totals')
		expect(await within(totals).findByText('All finished')).toBeInTheDocument()
	})

	it('backups that wait are not being made, and skipped ones are said (#2253)', async () => {
		const at = new Date(Date.now() - 3 * 3_600_000).toISOString()
		const old = new Date(Date.now() - 3 * 86_400_000).toISOString()
		const today = new Date()
		today.setHours(0, 0, 0, 0)
		const nights = `GET ${W}/backups/nights?today=${encodeURIComponent(today.toISOString())}`
		const cover = {
			[`GET ${W}/backups/coverage`]: {
				body: {
					services: [{ serviceId: 's1', service: 'booking-api', kind: 'app', state: 'late', lastOk: old }],
				},
			},
		}
		const run = (status: string) => ({
			[`GET ${W}/backups/runs?limit=300`]: {
				body: { runs: [{ id: 'r1', serviceId: 's1', status, queuedAt: at, finishedAt: null }] },
			},
		})
		const last = (skipped: number) => ({
			[nights]: { body: { nights: [], last: { ok: 2, failed: 0, skipped } } },
		})
		const said = async (words: string) => {
			const totals = await region('Workspace totals')
			expect(await within(totals).findByText(words)).toBeInTheDocument()
			expect(within(totals).getByText('3d ago')).toBeInTheDocument()
		}
		api({ ...cover, ...run('queued'), ...last(0) })
		renderAt('/w1')
		await said('Waiting to start')
		cleanup()
		api({ ...cover, ...run('running'), ...last(0) })
		renderAt('/w1')
		await said('Backing up now')
		cleanup()
		api({ ...cover, ...run('succeeded'), ...last(64) })
		renderAt('/w1')
		await said('64 skipped in the last 24 hours')
	})

	it('an old backup says how long ago it was, never only a clock time', async () => {
		const at = new Date(Date.now() - 5 * 86_400_000).toISOString()
		api({
			[`GET ${W}/backups/coverage`]: {
				body: { services: [{ serviceId: 's1', service: 'booking-api', kind: 'app', state: 'covered' }] },
			},
			[`GET ${W}/backups/runs?limit=300`]: {
				body: { runs: [{ id: 'r1', serviceId: 's1', status: 'succeeded', queuedAt: at, finishedAt: at }] },
			},
		})
		renderAt('/w1')
		const totals = await region('Workspace totals')
		expect(await within(totals).findByText('Nothing backed up in the last 24 hours')).toBeInTheDocument()
		expect(within(totals).getByText('5d ago')).toBeInTheDocument()
	})

	it('totals still being read say so, never 0', async () => {
		const wait = () => new Promise<never>(() => {})
		const fetched = globalThis.fetch
		api()
		const answered = globalThis.fetch
		globalThis.fetch = ((input: RequestInfo | URL, init?: RequestInit) =>
			/\/(projects|servers|deployments\?limit=200|backups\/runs\?limit=300)$/.test(String(input))
				? wait()
				: answered(input, init)) as typeof fetch
		try {
			renderAt('/w1')
			const totals = await region('Workspace totals')
			expect(within(totals).getAllByText('Looking…')).toHaveLength(4)
			expect(within(totals).getAllByText('—')).toHaveLength(4)
			expect(within(totals).queryByText('0')).not.toBeInTheDocument()
		} finally {
			globalThis.fetch = fetched
		}
	})

	it('certificates say all valid and when the next one renews (#862)', async () => {
		const next = new Date(Date.now() + 41 * 86_400_000 - 3_600_000).toISOString()
		api({ [OV]: { body: overview({ certificates: { count: 3, notValid: 0, nextRenewAt: next } }) } })
		renderAt('/w1')
		expect(
			await screen.findByText(/Certificates: all valid, the next renews in 41 days, by itself/),
		).toBeInTheDocument()
	})

	it('certificates name how many are not valid and point to Addresses', async () => {
		api({ [OV]: { body: overview({ certificates: { count: 3, notValid: 1, nextRenewAt: null } }) } })
		renderAt('/w1')
		const line = await screen.findByText(/Certificates: 1 of 3 not valid/)
		expect(within(line).getByRole('link', { name: 'Addresses' })).toHaveAttribute('href', '/w1/addresses')
	})

	it('with no certificate known, leaves them out', async () => {
		api()
		renderAt('/w1')
		await region('Workspace totals')
		expect(screen.queryByText(/Certificates:/)).not.toBeInTheDocument()
	})
})

it('Recent activity names the app of a part, and tells a problem that grew once (#2514)', async () => {
	const oom = (id: number, app: string, lost: number, action = 'alert.opened') => ({
		id,
		at: new Date().toISOString(),
		actorKind: 'system',
		actorLabel: 'Alerts',
		action,
		targetKind: 'service',
		targetId: `scheduler-of-${app}`,
		summary: `scheduler lost ${lost} processes.`,
		tag: '',
		detail: { kind: 'oom-kill' },
		app: { name: app, part: 'scheduler' },
	})
	api({
		[`GET ${W}/activity?limit=12`]: {
			body: {
				items: [oom(5, 'Blog', 9), oom(4, 'Blog', 4), oom(3, 'Shop', 3), oom(2, 'Shop', 2, 'alert.resolved')],
			},
		},
	})
	renderAt('/w1')
	const act = await region('Recent activity')
	expect(await within(act).findByText('Blog · scheduler · Alerts')).toBeInTheDocument()
	expect(within(act).getByText('scheduler lost 9 processes.')).toBeInTheDocument()
	expect(within(act).queryByText('scheduler lost 4 processes.')).not.toBeInTheDocument()
	expect(within(act).getAllByText('Shop · scheduler · Alerts')).toHaveLength(2)
})
