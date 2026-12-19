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
		expect(await screen.findByText('Nothing lives at this address')).toBeInTheDocument()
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
		const row = (await screen.findByText('STRIPE_SECRET_KEY')).closest('li') as HTMLElement
		expect(within(row).getByText('••••••••••••')).toBeInTheDocument()
		const shared = screen.getByText('APP_ENV').closest('li') as HTMLElement
		expect(within(shared).getByText('production')).toBeInTheDocument()
		expect(screen.queryByText('sk_live_51abc')).not.toBeInTheDocument()

		await userEvent.click(within(row).getByRole('button', { name: 'Show STRIPE_SECRET_KEY' }))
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
		const row = (await screen.findByText('STRIPE_SECRET_KEY')).closest('li') as HTMLElement
		expect(within(row).getByText('••••••••••••')).toBeInTheDocument()
		expect(within(row).queryByRole('button', { name: /Show/ })).not.toBeInTheDocument()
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

	it('adding a domain makes it the main address unless asked not to', async () => {
		const temporary = { kind: 'temporary', host: 'web.sslip.io', note: 'for testing', role: 'main' }
		let added = false
		const calls = api('admin', {
			[`POST ${W}/services/s1/domains`]: () => {
				added = true
				return { body: { host: 'shop.example.com' } }
			},
			// Once added, the server lists the domain with the record it needs (#858).
			[`GET ${W}/services/s1/addresses`]: () => ({
				body: {
					addresses: added
						? [
								{ ...temporary, role: 'other' },
								{
									kind: 'own',
									id: 'd1',
									host: 'shop.example.com',
									role: 'main',
									dns: { state: 'missing', records: [] },
									record: { type: 'CNAME', value: 'web.sslip.io' },
								},
							]
						: [temporary],
				},
			}),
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
		await userEvent.type(await screen.findByRole('textbox', { name: 'Add a domain' }), 'Shop.example.com')
		expect(screen.getByRole('checkbox', { name: 'Make it the main address' })).toBeChecked()
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST' && c.path === `${W}/services/s1/domains`)?.body).toEqual({
				host: 'shop.example.com',
				forceHttps: true,
				role: 'main',
			}),
		)
		// Its DNS record to add, said by the server, shows until the domain points here.
		expect(await screen.findByText(/Add this record where/)).toBeInTheDocument()
		expect(screen.getByText(/^shop\.example\.com CNAME web\.sslip\.io$/)).toBeInTheDocument()
	})

	// #1983: an app with two public parts gives a domain to the part chosen (web by
	// default, not the first by name), and each address says the part it reaches.
	it('adds a domain to the part chosen, web first, and names the part on each address', async () => {
		const part = (id: string, name: string) => ({
			id,
			name,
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
		})
		const calls = api('admin', {
			[`GET ${W}/services/s0/addresses`]: {
				body: { addresses: [{ kind: 'temporary', host: 'api.sslip.io', note: 'for testing', role: 'main' }] },
			},
			[`GET ${W}/services/s1/addresses`]: {
				body: { addresses: [{ kind: 'temporary', host: 'web.sslip.io', note: 'for testing', role: 'main' }] },
			},
			[`POST ${W}/services/s1/domains`]: { body: { host: 'example.com' } },
			[`POST ${W}/services/s0/domains`]: { body: { host: 'api.example.com' } },
			[`GET ${W}/projects/p1/map?env=e1`]: {
				body: {
					environment: { id: 'e1', name: 'production', serverId: 'srv1', serverName: 'apps-01' },
					environments: [{ id: 'e1', name: 'production' }],
					parts: [part('s0', 'api'), part('s1', 'web')],
				},
			},
		})
		renderAt('/w1/apps/p1/domains')
		const pick = await screen.findByRole('combobox', { name: 'For which part' })
		expect(pick).toHaveValue('s1')
		const row = (host: string) => document.querySelector(`[data-host="${host}"]`) as HTMLElement
		expect(within(row('api.sslip.io')).getByText('api')).toBeInTheDocument()
		expect(within(row('web.sslip.io')).getByText('web')).toBeInTheDocument()
		await userEvent.type(screen.getByRole('textbox', { name: 'Add a domain' }), 'example.com')
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/services/s1/domains`)).toBe(true),
		)
		expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/services/s0/domains`)).toBe(false)
	})

	it('an address of an app with a password can be made public on purpose', async () => {
		const calls = api('admin', {
			[`GET ${W}/services/s1/addresses`]: {
				body: {
					appHasPassword: true,
					addresses: [
						{ kind: 'temporary', host: 'web.sslip.io', note: 'for testing', role: 'main' },
						{
							kind: 'own',
							id: 'd2',
							host: 'shop.example.com',
							role: 'serves',
							forceHttps: true,
							wwwRedirect: false,
							password: 'app',
							noPassword: false,
							dns: { state: 'points-here', records: [] },
						},
					],
				},
			},
			[`PUT ${W}/domains/d2/no-password`]: { body: {} },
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
		await screen.findByText('shop.example.com')
		// The row's own More, after the app's.
		await userEvent.click(screen.getAllByRole('button', { name: 'More' }).at(-1) as HTMLElement)
		await userEvent.click(screen.getByRole('menuitemcheckbox', { name: 'No password on this address' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path === `${W}/domains/d2/no-password`)?.body).toEqual(
				{
					on: true,
				},
			),
		)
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
		renderAt('/w1/apps/p1/settings?sec=deploys')
		await userEvent.click(
			within((await screen.findAllByText('In booking'))[0].closest('[data-line]') as HTMLElement).getByRole(
				'button',
				{ name: 'Change' },
			),
		)
		expect(await screen.findByDisplayValue('php artisan migrate --force')).toBeInTheDocument()
		expect(screen.getByDisplayValue('v2.*')).toBeInTheDocument()
	})
	it('Deploy behaviour and the part’s Danger zone draw only what is built: no Coming soon', async () => {
		api('owner')
		renderAt('/w1/apps/p1/settings?sec=deploys')
		const deploys = await screen.findByRole('region', { name: 'Deploy behaviour' })
		expect(within(deploys).getByText('Deploy group')).toBeInTheDocument()
		// Its lines are on the page, as drawn: the release command and No downtime.
		expect(within(deploys).getByText('Release command')).toBeInTheDocument()
		expect(within(deploys).getByRole('switch', { name: 'No downtime' })).toBeInTheDocument()
		expect(screen.queryByText('A newer push replaces an older one')).not.toBeInTheDocument()
		expect(document.body.textContent).not.toContain('Coming soon')
		cleanup()
		renderAt('/w1/apps/p1/settings?part=s1&sec=danger')
		const danger = await screen.findByRole('region', { name: 'Danger zone' })
		expect(within(danger).getByText('Delete booking-api')).toBeInTheDocument()
		expect(screen.queryByText('Stop every part')).not.toBeInTheDocument()
		expect(document.body.textContent).not.toContain('Coming soon')
	})
	it('Reaching it holds the health check and the ports, and nothing else', async () => {
		api('developer')
		renderAt('/w1/apps/p1/settings?part=s1&sec=health')
		const health = await screen.findByRole('region', { name: 'Health & restarts' })
		expect(within(health).getByText('Health check path')).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Parts & resources' })).not.toBeInTheDocument()
	})

	it('each Setup address opens on its own group, with every group of the part on the page', async () => {
		api('developer')
		renderAt('/w1/apps/p1/settings?part=s1&sec=size')
		const parts = await screen.findByRole('region', { name: 'Memory, CPU & copies' })
		expect(within(parts).getByText('Copies')).toBeInTheDocument()
		// V7 keeps every group of the open part on one page (redesign/v7 settings7.js).
		expect(screen.getByRole('region', { name: 'Health & restarts' })).toBeInTheDocument()
	})

	// #1619: a part says what it books of its server, beside its ceiling.
	it('says what a part books, and why', async () => {
		api('developer', {
			[`GET ${W}/services/s1`]: {
				body: {
					...service,
					bookedBytes: 448 * 2 ** 20,
					bookedWhy: 'measured',
					bookedPeakBytes: 336 * 2 ** 20,
				},
			},
		})
		renderAt('/w1/apps/p1/settings?part=s1&sec=size')
		const parts = await screen.findByRole('region', { name: 'Memory, CPU & copies' })
		expect(within(parts).getByText('Set aside on the server')).toBeInTheDocument()
		expect(within(parts).getByText('448 MB')).toBeInTheDocument()
		expect(
			within(parts).getByText(
				/its busiest moment this week was 336 MB, and it keeps a quarter more for room\./,
			),
		).toBeInTheDocument()
		cleanup()
		api('developer', {
			[`GET ${W}/services/s1`]: { body: { ...service, bookedBytes: 512 * 2 ** 20, bookedWhy: 'half' } },
		})
		renderAt('/w1/apps/p1/settings?part=s1&sec=size')
		expect(await screen.findByText('about 512 MB')).toBeInTheDocument()
		expect(screen.getByText(/that's half of its .+ limit/)).toBeInTheDocument()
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
	it('the schedule is a line in the part’s How it runs', async () => {
		api('developer')
		renderAt('/w1/apps/p1/settings?part=s1&sec=run')
		const jobs = await screen.findByRole('region', { name: 'How it runs' })
		expect(within(jobs).getByText('Run on a schedule')).toBeInTheDocument()
		expect(within(jobs).getByText('Not scheduled: kept running')).toBeInTheDocument()
	})
})

describe('the app tabs on a phone (#1779)', () => {
	it('bring the open tab into view and fade the edge that has more tabs past it', async () => {
		// jsdom has no layout: a row of 9 tabs 80px wide, in a bar 300px wide.
		const props = ['offsetLeft', 'offsetWidth', 'clientWidth', 'scrollWidth'] as const
		const saved = props.map((p) => [p, Object.getOwnPropertyDescriptor(HTMLElement.prototype, p)] as const)
		Object.defineProperty(HTMLElement.prototype, 'offsetWidth', { configurable: true, get: () => 80 })
		Object.defineProperty(HTMLElement.prototype, 'clientWidth', { configurable: true, get: () => 300 })
		Object.defineProperty(HTMLElement.prototype, 'scrollWidth', {
			configurable: true,
			get(this: HTMLElement) {
				return this.children.length * 80
			},
		})
		Object.defineProperty(HTMLElement.prototype, 'offsetLeft', {
			configurable: true,
			get(this: HTMLElement) {
				return this.parentElement ? [...this.parentElement.children].indexOf(this) * 80 : 0
			},
		})
		try {
			api('owner')
			renderAt('/w1/apps/p1/settings')
			const nav = await screen.findByRole('navigation', { name: 'App sections' })
			const on = within(nav).getByRole('link', { current: 'page' })
			const at = [...nav.children].indexOf(on) * 80
			await waitFor(() => expect(nav.scrollLeft).toBeGreaterThan(0))
			expect(at).toBeGreaterThanOrEqual(nav.scrollLeft)
			expect(at + 80).toBeLessThanOrEqual(nav.scrollLeft + 300)
			expect(nav).toHaveAttribute('data-more-before')
		} finally {
			for (const [p, d] of saved) if (d) Object.defineProperty(HTMLElement.prototype, p, d)
		}
	})
})
