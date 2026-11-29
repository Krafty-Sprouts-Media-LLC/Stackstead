// Tests for the service page (Task 25): roles hide what they cannot use,
// secrets show only "set", the staged bar counts and discards, deploys show
// pre-deploy problems first, and the trigger log says why a deploy was ignored.
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const settings = {
	port: 8080,
	health: { kind: 'http', path: '/health', port: 8080, timeout: '5m0s' },
	replicas: 2,
	stopGrace: '30s',
	requiredVars: ['STRIPE_SECRET_KEY'],
}

const service = {
	id: 's1',
	name: 'booking-api',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/hp/booking-api',
	tag: 'v2.3.1',
	groupId: null,
	environmentId: 'e1',
	projectId: 'p1',
	settings,
	liveSettings: { ...settings, replicas: 1 },
	createdAt: '2026-11-01T10:00:00Z',
}

const projects = [
	{
		id: 'p1',
		name: 'portal',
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
						image: service.image,
						tag: service.tag,
						groupId: null,
					},
				],
			},
			{ id: 'e2', name: 'staging', serverId: 'sv1', serverName: 'edge-01', services: [] },
		],
	},
]

const deployment = {
	id: 'd1',
	trigger: 'dashboard',
	tag: 'v2.3.1',
	status: 'succeeded',
	failedStep: null,
	reason: null,
	startedBy: 'ada@example.com',
	createdAt: '2026-11-05T10:00:00Z',
	startedAt: '2026-11-05T10:00:01Z',
	finishedAt: '2026-11-05T10:01:00Z',
}

const STAGED = [
	{
		id: 'settings:s1:replicas',
		kind: 'settings',
		serviceId: 's1',
		serviceName: 'booking-api',
		target: 'replicas',
		change: 'changed',
		before: '1',
		after: '2',
	},
	{
		id: 'v1',
		kind: 'variable',
		serviceId: 's1',
		serviceName: 'booking-api',
		target: 'STRIPE_SECRET_KEY',
		change: 'changed',
		secret: true,
	},
]

/** The API for a signed-in person with role in w1, looking at booking-api. */
function api(role: Role, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/services/s1`]: { body: service },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: STAGED } },
		[`GET ${W}/services/s1/deployments`]: { body: { deployments: [deployment] } },
		[`GET ${W}/services/s1/triggers`]: { body: { triggers: [] } },
		[`GET ${W}/services/s1/addresses`]: { body: { addresses: [] } },
		[`GET ${W}/services/s1/variables`]: { body: { variables: [] } },
		[`GET ${W}/environments/e1/variables`]: { body: { variables: [] } },
		...extra,
	})
}

describe('service page', () => {
	it('viewer sees no deploy or settings controls and no logs', async () => {
		api('viewer')
		// The part's old address opens its app, where a viewer has no Deploy, Logs or Settings.
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('heading', { level: 1, name: /portal/ })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Deploy' })).not.toBeInTheDocument()
		const nav = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(nav).getByRole('link', { name: 'Deployments' })).toBeInTheDocument()
		expect(within(nav).queryByRole('link', { name: 'Logs' })).not.toBeInTheDocument()
		expect(within(nav).queryByRole('link', { name: 'Settings' })).not.toBeInTheDocument()
	})

	it('viewer opening the logs address finds no such page', async () => {
		api('viewer')
		renderAt('/w1/apps/p1/logs?part=s1')
		expect(await screen.findByText('This page does not exist')).toBeInTheDocument()
		expect(screen.queryByRole('log')).not.toBeInTheDocument()
	})

	it('secret variable shows set, never its value', async () => {
		const calls = api('admin', {
			[`GET ${W}/services/s1/variables`]: {
				body: {
					variables: [
						{ name: 'STRIPE_SECRET_KEY', source: 'service', secret: true },
						{ name: 'APP_ENV', source: 'environment', value: 'production' },
						{ name: 'DATABASE_URL', source: 'automatic', secret: true },
					],
				},
			},
			[`GET ${W}/environments/e1/variables`]: {
				body: {
					variables: [
						{ id: 'v1', name: 'STRIPE_SECRET_KEY', serviceId: 's1', secret: true, set: true, version: 2 },
						{
							id: 'v2',
							name: 'APP_ENV',
							serviceId: null,
							secret: false,
							set: true,
							value: 'production',
							version: 1,
						},
					],
				},
			},
			[`POST ${W}/variables/v1/reveal`]: { body: { value: 'sk_live_51abc' } },
		})
		renderAt('/w1/apps/p1/variables')
		const row = (await screen.findByText('STRIPE_SECRET_KEY', { selector: 'td *' })).closest(
			'tr',
		) as HTMLElement
		expect(within(row).getByText('set')).toBeInTheDocument()
		expect(within(row).getByText('Service')).toBeInTheDocument()
		const shared = screen
			.getAllByText('APP_ENV', { selector: 'td *' })
			.map((x) => x.closest('tr') as HTMLElement)
			.find((tr) => within(tr).queryByText('Environment, shared')) as HTMLElement
		expect(within(shared).getByText('production')).toBeInTheDocument()
		expect(within(shared).getByText('Environment, shared')).toBeInTheDocument()
		expect(screen.queryByText('sk_live_51abc')).not.toBeInTheDocument()

		await userEvent.click(within(row).getByRole('button', { name: 'Reveal STRIPE_SECRET_KEY' }))
		expect(await screen.findByText('sk_live_51abc')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/variables/v1/reveal`)).toBe(true)
	})

	it('developer cannot reveal a secret', async () => {
		api('developer', {
			[`GET ${W}/services/s1/variables`]: {
				body: { variables: [{ name: 'STRIPE_SECRET_KEY', source: 'service', secret: true }] },
			},
			[`GET ${W}/environments/e1/variables`]: {
				body: {
					variables: [
						{ id: 'v1', name: 'STRIPE_SECRET_KEY', serviceId: 's1', secret: true, set: true, version: 2 },
					],
				},
			},
		})
		renderAt('/w1/apps/p1/variables')
		const row = (await screen.findByText('STRIPE_SECRET_KEY', { selector: 'td *' })).closest(
			'tr',
		) as HTMLElement
		expect(within(row).getByText('set')).toBeInTheDocument()
		expect(within(row).queryByRole('button', { name: /Reveal/ })).not.toBeInTheDocument()
	})

	it('staged bar counts and discards', async () => {
		let staged = [...STAGED]
		const calls = api('developer', {
			[`GET ${W}/environments/e1/staged`]: () => ({ body: { changes: staged } }),
			[`POST ${W}/environments/e1/staged/discard`]: (b) => {
				const ids = (b as { ids?: string[] }).ids
				staged = ids ? staged.filter((c) => !ids.includes(c.id)) : []
				return { body: { discarded: 1, pending: staged.length } }
			},
		})
		renderAt('/w1/apps/p1/variables')
		expect(await screen.findByText('2 changes not deployed yet')).toBeInTheDocument()

		await userEvent.click(screen.getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(within(sheet).getByText('replicas')).toBeInTheDocument()
		expect(within(sheet).getByText('set, changed')).toBeInTheDocument()
		await userEvent.click(within(sheet).getByRole('button', { name: 'Discard replicas' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${W}/environments/e1/staged/discard`)?.body).toEqual({
				ids: ['settings:s1:replicas'],
			}),
		)
		expect(await screen.findAllByText('1 change not deployed yet')).not.toHaveLength(0)
		await userEvent.keyboard('{Escape}')

		await userEvent.click(await screen.findByRole('button', { name: 'Discard all' }))
		await waitFor(() => expect(screen.queryByText(/not deployed yet/)).not.toBeInTheDocument())
		const discards = calls.filter((c) => c.path === `${W}/environments/e1/staged/discard`)
		expect(discards).toHaveLength(2)
		// On the app's page the bar is the environment's: Discard all discards everything waiting there.
		expect(discards[1].body).toEqual({})
	})

	it('the bar folds into a chip and opens again for a new change (#712)', async () => {
		sessionStorage.clear()
		let staged = [STAGED[0]]
		api('developer', { [`GET ${W}/environments/e1/staged`]: () => ({ body: { changes: staged } }) })
		renderAt('/w1/apps/p1/variables')
		expect(await screen.findByText('1 change not deployed yet')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Tuck away' }))
		expect(await screen.findByRole('button', { name: '1 change not deployed yet: show' })).toBeInTheDocument()
		expect(screen.queryByText('1 change not deployed yet')).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: '1 change not deployed yet: show' }))
		expect(await screen.findByText('1 change not deployed yet')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Tuck away' }))
		cleanup()
		// A new change waiting: the bar is open again.
		staged = [...STAGED]
		renderAt('/w1/apps/p1/variables')
		expect(await screen.findByText('2 changes not deployed yet')).toBeInTheDocument()
	})

	it('values that changed since a deploy wait for the next one and cannot be discarded', async () => {
		api('developer', {
			[`GET ${W}/environments/e1/staged`]: {
				body: {
					changes: [
						{
							id: 'waiting:s1',
							kind: 'waiting',
							serviceId: 's1',
							serviceName: 'booking-api',
							target: 'MODE, PUBLIC_URL',
							change: 'changed',
						},
					],
				},
			},
		})
		renderAt('/w1/apps/p1/variables')
		expect(await screen.findByText('1 change not deployed yet')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Discard all' })).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(within(sheet).getByText('MODE, PUBLIC_URL')).toBeInTheDocument()
		expect(within(sheet).getByText(/Changed since this service was deployed/)).toBeInTheDocument()
		expect(within(sheet).queryByRole('button', { name: /^Discard/ })).not.toBeInTheDocument()
	})

	it('a part whose first deploy failed is not called added (#902)', async () => {
		api('developer', {
			[`GET ${W}/environments/e1/staged`]: {
				body: {
					changes: [
						{
							id: 'service:s1',
							kind: 'service',
							serviceId: 's1',
							serviceName: 'booking-api',
							target: 'booking-api',
							change: 'added',
							tried: true,
						},
					],
				},
			},
		})
		renderAt('/w1/apps/p1/variables')
		await userEvent.click(await screen.findByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(within(sheet).getByText(/first deploy failed/)).toBeInTheDocument()
		expect(within(sheet).queryByText(/Nothing runs until its first deploy/)).not.toBeInTheDocument()
	})

	it('the deploy dialog says which new databases it starts first (#902)', async () => {
		api('developer', {
			[`GET ${W}/services/s1/deploy-check`]: { body: { problems: [], also: ['booking-db'] } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Deploy' }))
		const dialog = await screen.findByRole('dialog')
		expect(await within(dialog).findByText('Also deployed, first')).toBeInTheDocument()
		expect(within(dialog).getByText(/booking-db is linked to what you are deploying/)).toBeInTheDocument()
	})

	it('the bar cannot start a deploy while one of the same parts runs (#908)', async () => {
		api('developer', {
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							id: 'd9',
							serviceIds: ['s1'],
							serviceNames: ['booking-api'],
							projectId: 'p1',
							environmentId: 'e1',
							status: 'running',
							tag: 'v1',
							trigger: 'dashboard',
							startedBy: 'you',
							createdAt: '2026-11-20T10:00:00Z',
						},
					],
				},
			},
		})
		renderAt('/w1/apps/p1/variables')
		const bar = (await screen.findByText('2 changes not deployed yet')).closest(
			'[role="status"]',
		) as HTMLElement
		expect(within(bar).getByRole('button', { name: 'Deploying' })).toBeDisabled()
		expect(within(bar).getByText(/A deploy is running/)).toBeInTheDocument()
	})

	it('a shared variable does not deploy a database (#908)', async () => {
		const withDb = projects.map((p) => ({
			...p,
			environments: p.environments.map((e) =>
				e.id === 'e1'
					? {
							...e,
							services: [
								...e.services,
								{
									id: 's2',
									name: 'booking-db',
									kind: 'database',
									status: 'running',
									image: 'postgres',
									tag: '18',
									groupId: null,
								},
							],
						}
					: e,
			),
		}))
		const calls = api('developer', {
			[`GET ${W}/projects`]: { body: { projects: withDb } },
			[`GET ${W}/environments/e1/staged`]: {
				body: {
					changes: [
						{
							id: 'v9',
							kind: 'variable',
							serviceId: null,
							target: 'MODE',
							change: 'added',
							before: '',
							after: 'x',
						},
					],
				},
			},
			[`GET ${W}/services/s1/deploy-check`]: { body: { problems: [] } },
			[`GET ${W}/services/s2/deploy-check`]: { body: { problems: [] } },
		})
		renderAt('/w1/apps/p1/variables')
		const bar = (await screen.findByText('1 change not deployed yet')).closest(
			'[role="status"]',
		) as HTMLElement
		await userEvent.click(within(bar).getByRole('button', { name: 'Deploy' }))
		await screen.findByRole('dialog')
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/services/s1/deploy-check`)).toBe(true))
		expect(calls.some((c) => c.path === `${W}/services/s2/deploy-check`)).toBe(false)
	})

	it('deploy shows pre-deploy problems before confirming', async () => {
		const calls = api('developer', {
			[`GET ${W}/services/s1/deploy-check`]: {
				body: {
					problems: [
						{
							what: 'booking-api is missing STRIPE_SECRET_KEY',
							matters: 'The app reads it when it starts; without it, it usually fails to start.',
							todo: "Set it in booking-api's variables, then deploy again.",
						},
						{
							what: 'shop.example.com does not point to this server yet',
							matters: 'Visitors using that address do not reach it.',
							todo: 'Add an A record pointing to 203.0.113.9.',
							warning: true,
						},
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Deploy' }))
		const dialog = await screen.findByRole('dialog')
		expect(await within(dialog).findByText('booking-api is missing STRIPE_SECRET_KEY')).toBeInTheDocument()
		expect(within(dialog).getByText(/without it, it usually fails to start/)).toBeInTheDocument()
		expect(
			within(dialog).getByText("Set it in booking-api's variables, then deploy again."),
		).toBeInTheDocument()
		expect(within(dialog).getByText('Blocks the deploy')).toBeInTheDocument()
		expect(within(dialog).getByText('Warning')).toBeInTheDocument()
		expect(within(dialog).getByRole('button', { name: 'Deploy now' })).toBeDisabled()
		expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/deploy'))).toBe(false)
	})

	it('deploy goes ahead when there are only warnings', async () => {
		const calls = api('developer', {
			[`GET ${W}/services/s1/deploy-check`]: {
				body: { problems: [{ what: 'Weak health check', matters: 'm', todo: 't', warning: true }] },
			},
			[`POST ${W}/services/s1/deploy`]: { body: { deploymentId: 'd2' } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Deploy' }))
		const dialog = await screen.findByRole('dialog')
		await within(dialog).findByText('Weak health check')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Deploy now' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST' && c.path === `${W}/services/s1/deploy`)?.body).toEqual(
				{},
			),
		)
	})

	it('a first deploy says nothing runs yet', async () => {
		api('developer', {
			[`GET ${W}/services/s1`]: { body: { ...service, status: 'new', liveSettings: null } },
			[`GET ${W}/environments/e1/staged`]: {
				body: {
					changes: [
						{
							id: 'service:s1',
							kind: 'service',
							serviceId: 's1',
							serviceName: 'booking-api',
							target: 'booking-api',
							change: 'added',
						},
					],
				},
			},
			[`GET ${W}/services/s1/deploy-check`]: { body: { problems: [] } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Deploy' }))
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).getByText(/Nothing runs yet, so nothing is interrupted/)).toBeInTheDocument()
		expect(
			within(dialog).queryByText(/the version that is running now keeps serving/),
		).not.toBeInTheDocument()
		expect(within(dialog).queryByText(/next to the old ones/)).not.toBeInTheDocument()
	})

	it('adding a domain sends its password, path and HTTPS choice', async () => {
		const calls = api('admin', {
			[`POST ${W}/services/s1/domains`]: { body: { host: 'shop.example.com' } },
			[`GET ${W}/projects/p1/map?env=e1`]: {
				body: {
					environment: { id: 'e1', name: 'production', serverId: 'srv1', serverName: 'apps-01' },
					environments: [{ id: 'e1', name: 'production' }],
					parts: [
						{
							id: 's1',
							name: 'web',
							kind: 'app',
							role: 'web',
							replicas: 1,
							status: 'running',
							port: 8080,
							public: true,
							domains: [],
							memBytes: 0,
							limitBytes: 0,
							cpuPct: null,
							reaches: [],
						},
					],
				},
			},
		})
		renderAt('/w1/apps/p1/domains')
		await userEvent.type(await screen.findByRole('textbox', { name: 'Your domain' }), 'shop.example.com')
		await userEvent.click(screen.getByRole('button', { name: 'More options' }))
		await userEvent.click(screen.getByRole('checkbox', { name: /Send visitors from http to https/ }))
		await userEvent.type(screen.getByRole('textbox', { name: 'Only this path' }), '/api')
		await userEvent.type(screen.getByRole('textbox', { name: 'User name' }), 'team')
		await userEvent.type(screen.getByLabelText('Password'), 'a-long-password-1')
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST' && c.path === `${W}/services/s1/domains`)?.body).toEqual({
				host: 'shop.example.com',
				wwwRedirect: false,
				proxied: false,
				forceHttps: false,
				pathPrefix: '/api',
				basicAuth: { username: 'team', password: 'a-long-password-1' },
			}),
		)
	})

	it('trigger log shows why a deploy was ignored', async () => {
		api('developer', {
			[`GET ${W}/environments/e1/triggers`]: {
				body: {
					triggers: [
						{
							id: 't1',
							at: '2026-11-06T09:00:00Z',
							source: 'registry',
							outcome: 'ignored',
							reason: 'v3.0.0 does not match the pattern v2.*',
							deployId: null,
							parts: [{ id: 's1', name: 'booking-api' }],
							startedBy: '',
						},
					],
					registry: [],
				},
			},
		})
		renderAt('/w1/apps/p1/deployments?part=s1')
		expect(await screen.findByRole('heading', { name: 'What asked for a deploy' })).toBeInTheDocument()
		const row = (await screen.findByText('v3.0.0 does not match the pattern v2.*')).closest(
			'tr',
		) as HTMLElement
		expect(within(row).getByText('Ignored')).toBeInTheDocument()
		expect(within(row).getByText('Registry')).toBeInTheDocument()
	})
	it('deploy behaviour starts from the group saved values', async () => {
		api('admin', {
			[`GET ${W}/services/s1`]: {
				body: {
					...service,
					groupId: 'g1',
					group: {
						id: 'g1',
						name: 'booking',
						releaseCommand: ['php', 'artisan', 'migrate', '--force'],
						watchPattern: 'v2.*',
						watchEvery: '5m0s',
					},
				},
			},
		})
		renderAt('/w1/apps/p1/settings?part=s1&sec=deploys')
		await userEvent.click(await screen.findByRole('button', { name: 'In booking' }))
		expect(await screen.findByDisplayValue('php artisan migrate --force')).toBeInTheDocument()
		expect(screen.getByDisplayValue('v2.*')).toBeInTheDocument()
	})
	it('Deploy behaviour and Danger zone carry the drawing’s lines, the unbuilt ones as Coming soon', async () => {
		api('owner')
		renderAt('/w1/apps/p1/settings?part=s1&sec=deploys')
		const replace = await screen.findByText('A newer push replaces an older one')
		expect(replace.closest('.border-b, [class*=border]')).toHaveTextContent('Coming soon')
		renderAt('/w1/apps/p1/settings?part=s1&sec=danger')
		expect(await screen.findByText('Stop every part')).toBeInTheDocument()
	})
	it('Reaching it holds the health check and the ports, and nothing else', async () => {
		api('developer')
		renderAt('/w1/apps/p1/settings?part=s1&sec=health')
		const health = await screen.findByRole('region', { name: 'Health & restarts' })
		expect(within(health).getByText('Health check path')).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Parts & resources' })).not.toBeInTheDocument()
	})

	it('each Setup address shows its own section', async () => {
		api('developer')
		renderAt('/w1/apps/p1/settings?part=s1&sec=parts')
		const parts = await screen.findByRole('region', { name: 'Parts & resources' })
		expect(within(parts).getByText('booking-api: copies')).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Health & restarts' })).not.toBeInTheDocument()
	})

	it('a service never deployed does not connect to its output', async () => {
		const opened: string[] = []
		vi.stubGlobal(
			'EventSource',
			class {
				static CLOSED = 2
				readyState = 0
				onopen: (() => void) | null = null
				onerror: (() => void) | null = null
				constructor(url: string) {
					opened.push(url)
				}
				addEventListener() {}
				removeEventListener() {}
				close() {}
			},
		)
		api('developer', {
			[`GET ${W}/services/s1`]: { body: { ...service, status: 'new', liveSettings: null } },
		})
		renderAt('/w1/apps/p1/logs?part=s1')
		expect(await screen.findByText(/not been deployed/)).toBeInTheDocument()
		expect(screen.queryByText('Connecting')).not.toBeInTheDocument()
		expect(opened.filter((u) => u.includes('/logs/stream'))).toEqual([])
		vi.unstubAllGlobals()
	})
})

describe('a service, final review', () => {
	it('the schedule is a line in Scheduled jobs', async () => {
		api('developer')
		renderAt('/w1/apps/p1/settings?part=s1&sec=jobs')
		const jobs = await screen.findByRole('region', { name: 'Scheduled jobs' })
		expect(within(jobs).getByText('Run booking-api on a schedule')).toBeInTheDocument()
		expect(within(jobs).getByText('Not scheduled: kept running')).toBeInTheDocument()
	})
})
