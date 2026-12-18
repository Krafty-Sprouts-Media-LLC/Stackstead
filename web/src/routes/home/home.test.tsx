// Tests for Home, v6 (redesign/v6/views/home.js): what needs you is worked out
// from real data; the headline, the figures from the overview, the servers as
// lanes of app blocks, the Stackstead way; an empty workspace gets the guide;
// a source that cannot be read says so, and no traffic is never a made-up number.
import { screen, waitFor, within } from '@testing-library/react'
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
	range: '1h',
	stepSeconds: 60,
	times: Array.from({ length: 60 }, (_, i) => new Date(Date.now() - (59 - i) * 60_000).toISOString()),
	traffic: { requests: Array(60).fill(null), r5xx: Array(60).fill(null), p50Ms: Array(60).fill(null) },
	lastMinute: { requests: 0, failedPct: 0, p50Ms: null },
	servers: [],
	...over,
})

function api(extra: Parameters<typeof mockApi>[0] = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [server()] } },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({})] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/overview?range=1h&compare=day`]: { body: overview() },
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/activity?limit=6`]: { body: { items: [] } },
		[`GET ${W}/uptime`]: { body: { checks: [] } },
		[`GET ${W}/backups/runs?limit=300`]: { body: { runs: [] } },
		[`GET ${W}/backups/coverage`]: { body: { services: [] } },
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		...extra,
	})
}

describe('Home', () => {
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
		expect(await screen.findByText('An outage would reach nobody')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: /Choose where alerts go/ })).toHaveAttribute(
			'href',
			'/w1/settings/alerts',
		)
	})

	it("an alert's 'Open it' goes to its link as given, with the workspace once (#1941)", async () => {
		api({
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						{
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
							// Alert links are stored named: the workspace's slug, not /w/<id>.
							link: '/w1/backups?app=p1&part=redis',
						},
					],
				},
			},
		})
		renderAt('/w1')
		expect(await screen.findByRole('link', { name: 'Open it' })).toHaveAttribute(
			'href',
			'/w1/backups?app=p1&part=redis',
		)
	})

	it("an open alert with a fix shows it in place of 'Open it', and applies it", async () => {
		const MB = 1024 * 1024
		const calls = api({
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						{
							id: 'a1',
							kind: 'crashing',
							subjectKind: 'service',
							subjectId: 's1',
							serviceId: 's1',
							name: 'web',
							severity: 'outage',
							state: 'open',
							openedAt: new Date().toISOString(),
							resolvedAt: null,
							snoozedUntil: null,
							snoozedTillResolved: false,
							title: 'Crashing: web',
							what: 'web keeps stopping.',
							matters: '',
							todo: '',
							detail: '',
							link: '/w1/apps/p1',
							cause: {
								strength: 'known',
								text: 'It ran out of memory.',
								short: 'out of memory',
								facts: [],
								held: false,
							},
							fix: {
								kind: 'memory',
								serviceId: 's1',
								service: 'web',
								serverId: 'sv1',
								server: 'edge-01',
								currentMb: 512,
								sizes: [
									{ mb: 512, current: true },
									{ mb: 1024, suggested: true },
								],
							},
						},
					],
				},
			},
			[`PATCH ${W}/services/s1/settings`]: { body: {} },
			[`POST ${W}/services/s1/deploy`]: { body: {} },
			[`GET ${W}/services/s1`]: {
				body: { id: 's1', name: 'web', status: 'running', environmentId: 'e1', projectId: 'p1' },
			},
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		})
		renderAt('/w1')
		const apply = await screen.findByRole('button', { name: 'Apply and restart' })
		expect(screen.queryByRole('link', { name: 'Open it' })).not.toBeInTheDocument()
		await userEvent.click(apply)
		const box = await screen.findByRole('alertdialog')
		expect(within(box).getByText('Give web 1 GB and restart it')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PATCH')).toBe(false)
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and restart' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/services/s1/deploy`)).toBe(true))
		expect(calls.find((c) => c.path === `${W}/services/s1/settings`)?.body).toEqual({
			settings: { memoryBytes: 1024 * MB },
		})
	})

	it('the headline says what needs you', async () => {
		api({ [`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'failed' })] } } })
		renderAt('/w1')
		expect(
			await screen.findByRole('heading', { level: 1, name: '1 app is running. One thing needs you.' }),
		).toBeInTheDocument()
	})

	it('says everything is running when nothing needs you', async () => {
		api()
		renderAt('/w1')
		expect(
			await screen.findByRole('heading', { level: 1, name: 'Everything is running. Nothing needs you.' }),
		).toBeInTheDocument()
	})

	it('the figures come from the overview', async () => {
		const requests = Array(60).fill(10)
		api({
			[`GET ${W}/overview?range=1h&compare=day`]: {
				body: overview({
					traffic: { requests, r5xx: Array(60).fill(0), p50Ms: Array(60).fill(84) },
					lastMinute: { requests: 120, failedPct: 0.5, p50Ms: 84 },
				}),
			},
		})
		renderAt('/w1')
		const figs = await screen.findByRole('region', { name: 'How everything is doing' })
		expect(await within(figs).findByText('120')).toBeInTheDocument()
		expect(within(figs).getByText('0.5')).toBeInTheDocument()
		expect(within(figs).getByText('84')).toBeInTheDocument()
		expect(screen.getByRole('img', { name: /Requests a minute/ })).toBeInTheDocument()
	})

	it('no traffic says so, and draws no chart', async () => {
		api()
		renderAt('/w1')
		const figs = await screen.findByRole('region', { name: 'How everything is doing' })
		expect((await within(figs).findAllByText('No traffic yet')).length).toBeGreaterThan(0)
		expect(screen.queryByRole('img', { name: /Requests a minute/ })).not.toBeInTheDocument()
	})

	it('a server shows its apps as blocks', async () => {
		api({
			[`GET ${W}/overview?range=1h&compare=day`]: {
				body: overview({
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
		const where = await screen.findByRole('region', { name: 'Where everything runs' })
		expect(await within(where).findByRole('link', { name: 'Customer Portal' })).toHaveAttribute(
			'href',
			'/w1/apps/p1',
		)
		expect(within(where).getByText('edge-01')).toBeInTheDocument()
	})

	// #1954: each app under the lane has a swatch in its block's colour, so a block too
	// narrow for its name is still known without hovering.
	it("the legend gives each app a swatch in its block's colour", async () => {
		api({
			[`GET ${W}/overview?range=1h&compare=day`]: {
				body: overview({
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
		const where = await screen.findByRole('region', { name: 'Where everything runs' })
		const block = await within(where).findByRole('link', { name: 'Customer Portal' })
		const entry = within(where).getByRole('link', { name: 'Customer Portal 1' })
		const swatch = entry.querySelector('[data-swatch]') as HTMLElement
		expect(swatch).not.toBeNull()
		expect(swatch.style.getPropertyValue('--h')).toBe(block.style.getPropertyValue('--h'))
	})

	it('the Stackstead way counts apps that follow it', async () => {
		api({
			[`GET ${W}/projects/p1/notes`]: {
				body: { notes: [{ id: 'n1', kind: 'todo', text: 'Stop cleanly on SIGTERM', doneAt: null }] },
			},
		})
		renderAt('/w1')
		const rest = await screen.findByLabelText('And the rest')
		expect(await within(rest).findByText('0 of 1 apps follow it')).toBeInTheDocument()
		expect(within(rest).getByText(/1 To do left/)).toBeInTheDocument()
	})

	it('a new workspace gets the guide, and no figures', async () => {
		api({
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		expect(await screen.findByText('Join your first server')).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'How everything is doing' })).not.toBeInTheDocument()
	})

	it('draws the guide as v7 does (#1801): three step cards, the first thing to do marked, the rest waiting', async () => {
		api({
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		expect(
			await screen.findByRole('heading', {
				level: 1,
				name: 'Welcome to Stackstead. Three steps to your first app.',
			}),
		).toBeInTheDocument()
		const guide = screen.getByRole('region', { name: 'Getting started' })
		const cards = within(guide).getAllByRole('listitem')
		expect(cards.map((c) => within(c).getByRole('heading', { level: 2 }).textContent)).toEqual([
			'Join your first server',
			'Add your first app',
			'Deploy it',
		])
		expect(cards.map((c) => c.dataset.state)).toEqual(['now', 'wait', 'wait'])
		expect(within(cards[0]).getByRole('link', { name: 'Add a server' })).toHaveAttribute(
			'href',
			'/w1/new/server',
		)
		// With no server, the app step says what it waits for and offers nothing.
		expect(within(cards[1]).getByText('Once a server has joined.')).toBeInTheDocument()
		expect(within(cards[1]).queryByRole('link')).not.toBeInTheDocument()
	})

	const states = () =>
		within(screen.getByRole('region', { name: 'Getting started' }))
			.getAllByRole('listitem')
			.map((c) => c.dataset.state)

	it('keeps the guide after the app is added, until its first deploy has succeeded (#1801)', async () => {
		api({ [`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } } })
		renderAt('/w1')
		const open = await screen.findByRole('link', { name: 'Open the app' })
		expect(open).toHaveAttribute('href', '/w1/apps/p1')
		expect(states()).toEqual(['done', 'done', 'now'])
		expect(screen.queryByRole('region', { name: 'How everything is doing' })).not.toBeInTheDocument()
	})

	it('a first deploy that failed ends the guide: its failure is what needs you (#1801)', async () => {
		api({ [`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'failed' })] } } })
		renderAt('/w1')
		expect(await screen.findByRole('region', { name: 'How everything is doing' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Getting started' })).not.toBeInTheDocument()
	})

	it('an old deploy of a deleted app does not tick the deploy step (#1801)', async () => {
		api({
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'succeeded' })] } },
		})
		renderAt('/w1')
		await screen.findByRole('link', { name: 'Add an app' })
		expect(states()).toEqual(['done', 'now', 'wait'])
	})

	it('a workspace whose app has deployed gets the main Home, not the guide (#1801)', async () => {
		api()
		renderAt('/w1')
		expect(await screen.findByRole('region', { name: 'How everything is doing' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Getting started' })).not.toBeInTheDocument()
	})

	it('ticks no step while the servers are being read (#1801)', async () => {
		api({
			[`GET ${W}/servers`]: (): Promise<Reply> => new Promise(() => {}),
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		await screen.findByRole('region', { name: 'Getting started' })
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
		expect(await screen.findByText('The servers could not be read.')).toBeInTheDocument()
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
		await screen.findByRole('link', { name: 'Add an app' })
		const cards = within(screen.getByRole('region', { name: 'Getting started' })).getAllByRole('listitem')
		expect(cards.map((c) => c.dataset.state)).toEqual(['done', 'now', 'wait'])
		expect(within(cards[0]).getByText('Done')).toBeInTheDocument()
		expect(within(cards[0]).queryByRole('link')).not.toBeInTheDocument()
		expect(within(cards[2]).getByText('Ticks when the app is live.')).toBeInTheDocument()
	})

	it('the guide stays after the server joins, until there is an app (#414)', async () => {
		api({
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1')
		const add = await screen.findByRole('link', { name: 'Add an app' })
		expect(add).toHaveAttribute('href', '/w1/new/app')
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
		expect(
			screen.queryByRole('heading', { level: 1, name: 'Everything is running. Nothing needs you.' }),
		).not.toBeInTheDocument()
		expect(await screen.findByRole('region', { name: 'How everything is doing' })).toBeInTheDocument()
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
		renderAt('/w1')
		expect(await screen.findByText('Join your first server')).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'Add a server' })).not.toBeInTheDocument()
		expect(screen.getByText('An owner or admin of this workspace adds servers.')).toBeInTheDocument()
	})
})

describe('Home, V7', () => {
	it('what needs you comes first as flat strips, with the fix beside', async () => {
		api({ [`GET ${W}/deployments?limit=50`]: { body: { deployments: [dep({ status: 'failed' })] } } })
		renderAt('/w1')
		const strip = (await screen.findAllByRole('article')).find((a) => a.dataset.tone === 'err')
		expect(strip).toBeDefined()
		const where = screen.getByRole('region', { name: 'How everything is doing' })
		expect(strip?.compareDocumentPosition(where) ?? 0).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
	})

	it('says in words how the last hour compares with the same hour yesterday', async () => {
		const mine = Array(60).fill(20)
		const was = Array(60).fill(10)
		api({
			[`GET ${W}/overview?range=1h&compare=day`]: {
				body: overview({
					traffic: { requests: mine, r5xx: Array(60).fill(0), p50Ms: Array(60).fill(84) },
					before: { requests: was, r5xx: Array(60).fill(0), p50Ms: Array(60).fill(84) },
					lastMinute: { requests: 20, failedPct: 0, p50Ms: 84 },
				}),
			},
		})
		renderAt('/w1')
		const figs = await screen.findByRole('region', { name: 'How everything is doing' })
		expect(await within(figs).findByText('Up 100% on yesterday')).toBeInTheDocument()
	})

	it('Where everything runs and Now sit side by side, and the rest is one strip of facts', async () => {
		api()
		renderAt('/w1')
		const rest = await screen.findByLabelText('And the rest')
		expect(within(rest).getByText('Backups', { selector: 'dt' })).toBeInTheDocument()
		expect(within(rest).getByText('The Stackstead way')).toBeInTheDocument()
		expect(await within(rest).findByText(/^1 app, \d+ parts?$/)).toBeInTheDocument()
		expect(screen.getByRole('region', { name: 'Now' })).toBeInTheDocument()
	})
})

describe('Home, the Stackstead fact (home7)', () => {
	it('says how far an update has gone, and has no What changes? (the drawing has none on Home)', async () => {
		api({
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
		const rest = await screen.findByLabelText('And the rest')
		expect(await within(rest).findByText('Updating, 50%')).toBeInTheDocument()
		expect(within(rest).queryByText('What changes?')).not.toBeInTheDocument()
	})

	it('an offer says it is ready, with Update now beside it', async () => {
		api({
			'GET /api/v1/admin/updates': {
				body: { running: '0.8.0', channel: 'rc', offer: { version: '0.8.1' } },
			},
		})
		renderAt('/w1')
		const rest = await screen.findByLabelText('And the rest')
		expect(await within(rest).findByText(/0\.8\.1 is ready/)).toBeInTheDocument()
		expect(within(rest).getByRole('link', { name: 'Update now' })).toBeInTheDocument()
	})
})

describe('Home, review fixes', () => {
	it('says nothing is all clear while it is still looking', () => {
		expect(headline(0, false, true)).toBe('Looking at everything…')
		expect(headline(0, false, false)).toBe('Everything is running. Nothing needs you.')
		expect(headline(2, false, false, 5)).toBe('5 apps are running. 2 things need you.')
	})

	it('a failed overview says so, not no traffic and empty servers', async () => {
		api({
			[`GET ${W}/overview?range=1h&compare=day`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1')
		const figs = await screen.findByRole('region', { name: 'How everything is doing' })
		expect((await within(figs).findAllByText('Could not be read')).length).toBeGreaterThan(0)
		expect(within(figs).queryByText('No traffic yet')).not.toBeInTheDocument()
		const where = screen.getByRole('region', { name: 'Where everything runs' })
		expect(await within(where).findByText(/could not be read/)).toBeInTheDocument()
		expect(within(where).queryByText('Nothing runs here yet.')).not.toBeInTheDocument()
		expect(screen.getByText(/the traffic and memory/)).toBeInTheDocument()
	})

	it('apps whose notes could not be read do not count as following the Stackstead way', async () => {
		api({
			[`GET ${W}/projects/p1/notes`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1')
		const rest = await screen.findByLabelText('And the rest')
		expect(await within(rest).findByText(/could not be read/)).toBeInTheDocument()
		expect(within(rest).queryByText(/1 of 1 apps follow it/)).not.toBeInTheDocument()
	})

	it('with no backups set up, says so instead of a missed night', async () => {
		api()
		renderAt('/w1')
		const rest = await screen.findByLabelText('And the rest')
		expect(await within(rest).findByText(/No backups are set up yet/)).toBeInTheDocument()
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
		const rest = await screen.findByLabelText('And the rest')
		expect(await within(rest).findByText('Every night finished')).toBeInTheDocument()
	})

	it('Certificates says all valid and when the next one renews (#862)', async () => {
		const next = new Date(Date.now() + 41 * 86_400_000 - 3_600_000).toISOString()
		api({
			[`GET ${W}/overview?range=1h&compare=day`]: {
				body: overview({ certificates: { count: 3, notValid: 0, nextRenewAt: next } }),
			},
		})
		renderAt('/w1')
		const rest = await screen.findByLabelText('And the rest')
		expect(await within(rest).findByText('All valid')).toBeInTheDocument()
		expect(within(rest).getByText('Next renews in 41 days, by itself')).toBeInTheDocument()
	})

	it('Certificates names how many are not valid and points to Addresses', async () => {
		api({
			[`GET ${W}/overview?range=1h&compare=day`]: {
				body: overview({ certificates: { count: 3, notValid: 1, nextRenewAt: null } }),
			},
		})
		renderAt('/w1')
		const rest = await screen.findByLabelText('And the rest')
		expect(await within(rest).findByText('1 of 3 not valid')).toBeInTheDocument()
		expect(within(rest).getByRole('link', { name: 'Addresses' })).toHaveAttribute('href', '/w1/addresses')
	})

	it('with no certificate known, leaves Certificates out', async () => {
		api()
		renderAt('/w1')
		const rest = await screen.findByLabelText('And the rest')
		await within(rest).findByText(/No backups are set up yet/)
		expect(within(rest).queryByText('Certificates')).not.toBeInTheDocument()
	})
})

describe('the control server (#1742)', () => {
	it('shows a workspace owner who is not an instance admin the control server, not a link to it (#1742)', async () => {
		api({
			'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: false } } },
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const name = await screen.findByText('control-01', { selector: 'b' })
		expect(name.closest('a')).toBeNull()
		expect(screen.getByText('Runs Stackstead')).toBeInTheDocument()
	})
})
