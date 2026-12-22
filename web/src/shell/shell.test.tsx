// Tests for v6's frame (redesign/v6, chrome()): the platform menu lists only what is built, the
// running count shows when something deploys, and a thing's sections take
// the sidebar, kept to what the person's role may open.
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const settings = {
	port: 8080,
	health: { kind: 'http', path: '/health', port: 8080, timeout: '5m0s' },
	replicas: 1,
	stopGrace: '30s',
}

const service = (name = 'booking-api') => ({
	id: 's1',
	name,
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/hp/booking-api',
	tag: 'v2.3.1',
	groupId: null,
	environmentId: 'e1',
	projectId: 'p1',
	settings,
	liveSettings: settings,
	createdAt: '2026-11-01T10:00:00Z',
})

const projects = (name = 'booking-api') => [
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
					{ id: 's1', name, kind: 'app', status: 'running', image: 'x', tag: '1', groupId: null },
					{
						id: 's2',
						name: 'portal-web',
						kind: 'app',
						status: 'running',
						image: 'y',
						tag: '1',
						groupId: null,
					},
				],
			},
		],
	},
]

function api(role: Role, extra: Record<string, Reply> = {}, name = 'booking-api') {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/projects`]: { body: { projects: projects(name) } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=10`]: { body: { deployments: [] } },
		[`GET ${W}/activity?limit=5`]: { body: { items: [] } },
		[`GET ${W}/services/s1`]: { body: service(name) },
		[`GET ${W}/services/s1/deployments`]: { body: { deployments: [] } },
		[`GET ${W}/services/s1/addresses`]: { body: { addresses: [] } },
		[`GET ${W}/environments/e1/staged`]: { body: { items: [] } },
		'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: false } },
		...extra,
	})
}

/** Seven apps, the fourth with an open alert on its part, for the sidebar's list. */
const seven = () =>
	['Alpha', 'Bravo', 'Charlie', 'Delta', 'Echo', 'Foxtrot', 'Golf'].map((name, i) => ({
		id: `p${i + 1}`,
		name,
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: `e${i + 1}`,
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				services: [
					{
						id: `s${i + 1}`,
						name: 'web',
						kind: 'app',
						status: 'running',
						image: 'x',
						tag: '1',
						groupId: null,
					},
				],
			},
		],
	}))

describe('the sidebar, V7 (redesign/v7 side7.js)', () => {
	it('has Find and New in one row, then Home, Deployments and Alerts, the apps, the servers and the workspace', async () => {
		api('owner')
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const find = screen.getByRole('button', { name: /Find anything/ })
		const add = screen.getByRole('button', { name: /^New/ })
		expect(find.parentElement).toBe(add.parentElement)
		expect(await within(nav).findByRole('link', { name: /Customer Portal/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1',
		)
		await within(nav).findByRole('link', { name: /control-01/ })
		const hrefs = within(nav)
			.getAllByRole('link')
			.map((a) => a.getAttribute('href'))
		const order = [
			'/w1',
			'/w1/deployments',
			'/w1/alerts',
			'/w1/apps',
			'/w1/apps/p1',
			'/w1/servers',
			'/w1/control',
			'/w1/backups',
			'/w1/addresses',
			'/w1/activity',
			'/w1/settings',
		]
		expect(hrefs).toEqual(order)
		for (const gone of ['Infrastructure', 'Watching', 'Help'])
			expect(within(nav).queryByText(gone)).not.toBeInTheDocument()
		expect(within(nav).getByText('Workspace')).toBeInTheDocument()
		// The assistant keeps its top-bar button and Ctrl J; it has no row of its own.
		expect(within(nav).queryByRole('button', { name: /^Assistant/ })).not.toBeInTheDocument()
		expect(screen.getByTitle('Ask the assistant (Ctrl J)')).toBeInTheDocument()
	})

	it('keeps the Alerts count amber while only backup alerts are open, red once an outage is (#1637)', async () => {
		api('owner', { [`GET ${W}/alerts/count`]: { body: { open: 2, outage: 0 } } })
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const count = await within(within(nav).getByRole('link', { name: /^Alerts/ })).findByText('2')
		expect(count).toHaveClass('bg-warn-ink')
		expect(count).not.toHaveClass('bg-err-ink')
	})

	it('turns the Alerts count red while an outage is open', async () => {
		api('owner', { [`GET ${W}/alerts/count`]: { body: { open: 2, outage: 1 } } })
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const count = await within(within(nav).getByRole('link', { name: /^Alerts/ })).findByText('2')
		expect(count).toHaveClass('bg-err-ink')
	})

	it('Apps is the word, projects the address', async () => {
		api('owner')
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('link', { name: /^Apps\s*1$/ })).toHaveAttribute('href', '/w1/apps')
	})

	it('lists the apps that need you first, five of them, then All N apps', async () => {
		api('owner', {
			[`GET ${W}/projects`]: { body: { projects: seven() } },
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						{
							id: 'a1',
							kind: 'down',
							subjectKind: 'service',
							subjectId: 's4',
							serviceId: 's4',
							name: 'web',
							severity: 'outage',
							state: 'open',
							openedAt: '2026-11-30T10:00:00Z',
							resolvedAt: null,
							snoozedUntil: null,
							snoozedTillResolved: false,
							title: 'Delta is down',
							what: 'web stopped answering.',
							matters: 'Visitors see an error.',
							todo: 'Look at its logs.',
							detail: '',
							link: '/w1/apps/p4',
						},
					],
				},
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const first = await within(nav).findByRole('link', { name: /^Delta/ })
		expect(first).toHaveTextContent('1')
		const apps = () =>
			within(nav)
				.getAllByRole('link')
				.filter((a) => a.getAttribute('href')?.match(/^\/w1\/apps\/p\d$/))
				.map((a) => a.textContent?.match(/Alpha|Bravo|Charlie|Delta|Echo|Foxtrot|Golf/)?.[0])
		expect(apps()).toEqual(['Delta', 'Alpha', 'Bravo', 'Charlie', 'Echo'])
		await userEvent.click(within(nav).getByRole('button', { name: 'All 7 apps' }))
		expect(apps()).toHaveLength(7)
		expect(within(nav).getByRole('button', { name: 'Fewer' })).toBeInTheDocument()
	})

	it('spins beside an app while it deploys', async () => {
		api('owner', {
			[`GET ${W}/deployments?status=running`]: {
				body: {
					deployments: [
						{
							id: 'd9',
							serviceNames: ['booking-api'],
							status: 'running',
							projectId: 'p1',
							projectName: 'Customer Portal',
						},
					],
				},
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const app = await within(nav).findByRole('link', { name: /Customer Portal/ })
		expect(await within(app).findByLabelText('Deploying')).toBeInTheDocument()
	})

	it('lists the control server first among the servers, with the servers after it', async () => {
		api('owner', {
			[`GET ${W}/servers`]: {
				body: {
					servers: [
						{
							id: 'sv1',
							name: 'edge-01',
							status: 'online',
							memTotalBytes: 100,
							latest: { memUsedBytes: 90 },
						},
						{ id: 'sv2', name: 'edge-02', status: 'offline', memTotalBytes: 100, latest: null },
					],
				},
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		await within(nav).findByRole('link', { name: /edge-01/ })
		const servers = within(nav)
			.getAllByRole('link')
			.filter((a) => /\/(control|servers\/.+)$/.test(a.getAttribute('href') ?? ''))
		expect(servers.map((a) => a.getAttribute('href'))).toEqual([
			'/w1/control',
			'/w1/servers/edge-01',
			'/w1/servers/edge-02',
		])
		// Memory nearly full shows its share; a server that is gone shows a red dot and says so.
		expect(servers[1]).toHaveTextContent('90%')
		expect(servers[2]).toHaveAccessibleName(/edge-02.*Offline/)
	})

	it('shows Update on the control server when one is ready', async () => {
		api('owner', {
			'GET /api/v1/admin/updates': { body: { running: '0.8.0', channel: 'rc', offer: null } },
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /control-01/ })
		expect(await within(row).findByText('Update')).toBeInTheDocument()
	})

	// Owner's decision: the Update tag is for owners and admins only.
	it.each(['developer', 'viewer'] as Role[])('shows no Update tag to a %s', async (role) => {
		api(role, {
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /control-01/ })
		expect(within(row).queryByText('Update')).toBeNull()
	})

	it('shows the Update tag to an admin', async () => {
		api('admin', {
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /control-01/ })
		expect(await within(row).findByText('Update')).toBeInTheDocument()
	})

	it('shows how far an update has gone, live', async () => {
		api('owner', {
			'GET /api/v1/admin/updates': {
				body: {
					running: '0.8.0',
					channel: 'rc',
					offer: null,
					progress: { version: '0.8.1', step: 'backing up', error: '' },
				},
			},
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /control-01/ })
		expect(await within(row).findByText('50%')).toBeInTheDocument()
		expect(within(row).queryByText('Update')).not.toBeInTheDocument()
	})

	it('everyone sees the control server by its name', async () => {
		api('developer')
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('link', { name: /control-01/ })).toHaveAttribute(
			'href',
			'/w1/control',
		)
	})

	// The control server's page is for instance admins (#1742): a workspace owner who is not one
	// sees it by its name, as everyone does, but not as a link to a page that would say it is not
	// there, and with no Update they could not do.
	it('shows a workspace owner who is not an instance admin the control server, not a link to it', async () => {
		api('owner', {
			'GET /api/v1/me': {
				body: {
					user: { ...ME.user, instanceAdmin: false },
					workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
				},
			},
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const name = await within(nav).findByText('control-01')
		expect(name.closest('a')).toBeNull()
		expect(within(nav).queryByText('Update')).toBeNull()
	})

	// #1778: to someone who is not an instance admin it says Running, never a Healthy nobody checked,
	// and that it updates while it does.
	it('says Running, or that it updates, to someone who is not an instance admin (#1778)', async () => {
		api('owner', {
			'GET /api/v1/me': {
				body: {
					user: { ...ME.user, instanceAdmin: false },
					workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
				},
			},
			'GET /api/v1/control': {
				body: { name: 'control-01', running: '0.8.0', newerReady: false, updating: false },
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('img', { name: 'Running, 0.8.0' })).toBeInTheDocument()
		expect(within(nav).queryByRole('img', { name: /Healthy/ })).toBeNull()
	})

	it('marks the control server Updating, to someone who is not an instance admin, while it updates (#1778)', async () => {
		api('owner', {
			'GET /api/v1/me': {
				body: {
					user: { ...ME.user, instanceAdmin: false },
					workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
				},
			},
			'GET /api/v1/control': {
				body: { name: 'control-01', running: '0.8.0', newerReady: false, updating: true },
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('img', { name: 'Updating' })).toBeInTheDocument()
	})

	it('has you and a Settings gear at its foot', async () => {
		api('owner')
		renderAt('/w1')
		const side = await screen.findByRole('complementary', { name: 'Sidebar' })
		expect(within(side).getByRole('link', { name: 'Settings' })).toHaveAttribute('href', '/w1/settings')
	})

	it('the menu button opens the sidebar on a narrow screen, and the veil closes it', async () => {
		api('owner')
		renderAt('/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const side = screen.getByRole('complementary', { name: 'Sidebar' })
		expect(side).toHaveAttribute('data-open', 'false')
		await userEvent.click(screen.getByRole('button', { name: 'Open the menu' }))
		expect(side).toHaveAttribute('data-open', 'true')
		await userEvent.click(screen.getByRole('button', { name: 'Close the menu' }))
		expect(side).toHaveAttribute('data-open', 'false')
	})

	// #1190 replaced #951's "on any page": another app's changes, and their
	// Deploy, never float over a page that is not about that app.
	it('the changes bar stays off pages that are not its app', async () => {
		api('owner', {
			[`GET ${W}/environments/e1/staged`]: {
				body: {
					changes: [
						{
							id: 'c1',
							kind: 'variable',
							target: 'LOG_LEVEL',
							change: 'changed',
							before: 'info',
							after: 'debug',
							serviceId: null,
							secret: false,
						},
					],
				},
			},
		})
		renderAt('/w1/alerts')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		await new Promise((r) => setTimeout(r, 50))
		expect(screen.queryByText(/change waiting/)).not.toBeInTheDocument()
	})

	it('the top bar says where you are, and the bell is a link to Alerts', async () => {
		api('owner')
		renderAt('/w1/control')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const crumbs = screen.getByRole('navigation', { name: 'You are here' })
		expect(within(crumbs).getByText('Control server')).toBeInTheDocument()
		expect(screen.queryByText('Nothing lives at this address')).not.toBeInTheDocument()
		expect(screen.getByTitle('Alerts').closest('a')).toHaveAttribute('href', '/w1/alerts')
	})

	it('an address that leads nowhere says "Not found" in the top bar, as drawn', async () => {
		api('owner')
		renderAt('/w1/nowhere')
		await screen.findByText('Nothing lives at this address')
		const crumbs = screen.getByRole('navigation', { name: 'You are here' })
		expect(within(crumbs).getByText('Not found')).toBeInTheDocument()
		expect(within(crumbs).queryByText('Page not found')).not.toBeInTheDocument()
	})

	it('the theme button switches light and dark', async () => {
		api('owner')
		renderAt('/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const dark = () => document.documentElement.classList.contains('dark')
		const before = dark()
		await userEvent.click(screen.getByRole('button', { name: /colours$/ }))
		expect(dark()).toBe(!before)
	})

	it('a viewer, who can make nothing, sees no New button', async () => {
		api('viewer')
		renderAt('/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(screen.queryByRole('button', { name: /^New/ })).not.toBeInTheDocument()
	})

	it('Escape closes the menu, and the button says whether it is open', async () => {
		api('owner')
		renderAt('/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const side = screen.getByRole('complementary', { name: 'Sidebar' })
		const button = screen.getByRole('button', { name: 'Open the menu' })
		expect(button).toHaveAttribute('aria-expanded', 'false')
		expect(side).toHaveClass('max-side:invisible')
		await userEvent.click(button)
		expect(button).toHaveAttribute('aria-expanded', 'true')
		await userEvent.keyboard('{Escape}')
		expect(side).toHaveAttribute('data-open', 'false')
	})

	it('no page opens a second menu: the platform menu stays whole, and the page has its own tabs', async () => {
		api('owner')
		renderAt('/w1/apps/p1/metrics')
		const tabs = await screen.findByRole('navigation', { name: 'App sections' })
		expect(within(tabs).getByRole('link', { name: 'Metrics' })).toHaveAttribute('aria-current', 'page')
		const nav = screen.getByRole('navigation', { name: 'Stackstead' })
		expect(within(nav).getByText('Home')).not.toHaveClass('sr-only')
		expect(screen.queryByRole('navigation', { name: 'Customer Portal' })).not.toBeInTheDocument()
	})

	it('the signed-in person is at the foot of the sidebar', async () => {
		api('owner')
		renderAt('/w1')
		const side = await screen.findByRole('complementary', { name: 'Sidebar' })
		expect(within(side).getByRole('button', { name: /Your account: ada@example.com/ })).toBeInTheDocument()
	})

	it('shows the deploying count when something runs', async () => {
		api('owner', {
			[`GET ${W}/deployments?status=running`]: {
				body: {
					deployments: [
						{
							id: 'd9',
							serviceNames: ['booking-api'],
							status: 'running',
							projectId: 'p1',
							projectName: 'Customer Portal',
						},
					],
				},
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('link', { name: /Deployments\s*1/ })).toBeInTheDocument()
		expect(await screen.findByRole('link', { name: 'Customer Portal deploying' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments',
		)
	})
})

describe("a thing's sections", () => {
	it("an app's tabs are the drawing's, each at the app's own address", async () => {
		api('owner')
		renderAt('/w1/apps/p1')
		const tabs = await screen.findByRole('navigation', { name: 'App sections' })
		const names = within(tabs)
			.getAllByRole('link')
			.map((a) => a.textContent)
		expect(names).toEqual([
			'Overview',
			'Deployments',
			'Metrics',
			'Logs',
			'Terminal',
			'Files',
			'Variables',
			'Addresses',
			'Settings',
		])
		// Environments and the Stackstead way left the row (V7); their pages stay at their addresses.
		expect(within(tabs).queryByRole('link', { name: 'Environments' })).not.toBeInTheDocument()
		expect(within(tabs).getByRole('link', { name: 'Addresses' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/domains',
		)
		expect(within(tabs).getByRole('link', { name: 'Overview' })).toHaveAttribute('aria-current', 'page')
		expect(within(tabs).getByRole('link', { name: 'Settings' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings',
		)
	})

	it("an app's Settings lists its sections beside the one shown", async () => {
		api('owner')
		renderAt('/w1/apps/p1/settings')
		const list = await screen.findByRole('group', { name: 'Groups' })
		for (const label of [
			'General',
			'Code & build',
			'Copies & previews',
			'Deploy behaviour',
			'Backups',
			'Notifications',
			'Its parts',
			'Danger zone',
		])
			expect(within(list).getByRole('button', { name: label })).toBeInTheDocument()
		expect(within(list).getByRole('button', { name: 'General' })).toHaveAttribute('aria-current', 'true')
		const tabs = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(tabs).getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page')
	})

	it('a viewer sees no Logs, Terminal, Variables, Addresses or Settings', async () => {
		api('viewer')
		renderAt('/w1/apps/p1')
		const nav = await screen.findByRole('navigation', { name: 'App sections' })
		expect(within(nav).getByRole('link', { name: 'Overview' })).toBeInTheDocument()
		for (const label of ['Logs', 'Terminal', 'Variables', 'Addresses', 'Settings'])
			expect(within(nav).queryByRole('link', { name: label })).not.toBeInTheDocument()
	})

	it('a long part name wraps in its settings instead of widening the page', async () => {
		const long = 'a-very-long-service-name-that-goes-on-and-on-past-sixty-chars'
		api('owner', {}, long)
		renderAt('/w1/apps/p1/settings?part=s1&sec=danger')
		const label = await screen.findByText(`Delete ${long}`)
		expect(label).toHaveClass('min-w-0')
	})
})

describe('the browser walk', () => {
	it('Home is lit only on Home', async () => {
		api('owner')
		renderAt('/w1/servers')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(within(nav).getByRole('link', { name: /^Servers/ })).toHaveAttribute('aria-current', 'page')
		expect(within(nav).getByRole('link', { name: /^Home/ })).not.toHaveAttribute('aria-current')
	})
})

describe('an app in the sidebar', () => {
	it("an app's tabs offer no Services section: the parts are on its Overview", async () => {
		api('owner')
		renderAt('/w1/apps/p1/environments')
		// The Environments page stays reachable at its address, though it has no tab.
		expect(await screen.findByRole('heading', { level: 1, name: /Customer Portal/ })).toBeInTheDocument()
		const tabs = await screen.findByRole('navigation', { name: 'App sections' })
		expect(within(tabs).queryByRole('link', { name: 'Services' })).not.toBeInTheDocument()
		expect(within(tabs).queryByRole('link', { name: 'Backups' })).not.toBeInTheDocument()
	})
})

describe('the crumbs of an app opened by its id (#1052)', () => {
	it('name the app, not "Not found", when the address carries the id and the app has a slug', async () => {
		api('owner', {
			[`GET ${W}/projects`]: {
				body: { projects: projects().map((p) => ({ ...p, slug: 'customer-portal' })) },
			},
		})
		renderAt('/w1/apps/p1')
		const crumbs = await screen.findByRole('navigation', { name: 'You are here' })
		expect(await within(crumbs).findByText('Customer Portal')).toBeInTheDocument()
		expect(within(crumbs).queryByText('Not found')).not.toBeInTheDocument()
	})
})
