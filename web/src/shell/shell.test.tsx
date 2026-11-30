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

function api(role: Role, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}, name = 'booking-api') {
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

describe('the platform menu', () => {
	it("lists v6's areas, in v6's order and words", async () => {
		api('owner')
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const names = within(nav)
			.getAllByRole('link')
			.map((a) => a.textContent?.replace(/\d+$/, '').trim())
		const order = ['Home', 'Apps', 'Deployments', 'Servers', 'Backups', 'Alerts', 'Addresses', 'Activity']
		expect(names.filter((n) => order.includes(n ?? ''))).toEqual(order)
		for (const group of ['Infrastructure', 'Watching', 'Help'])
			expect(within(nav).getByText(group)).toBeInTheDocument()
		expect(within(nav).getByRole('button', { name: /^Assistant/ })).toBeInTheDocument()
		for (const label of ['Projects', 'Databases', 'Templates']) {
			expect(within(nav).queryByRole('link', { name: new RegExp(`^${label}`) })).not.toBeInTheDocument()
		}
		expect(screen.getByRole('button', { name: /Find anything/ })).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /^New/ })).toBeInTheDocument()
	})

	it('Apps is the word, projects the address', async () => {
		api('owner')
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(within(nav).getByRole('link', { name: /^Apps/ })).toHaveAttribute('href', '/w1/apps')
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

	it('owners see the control server, healthy or with an update ready', async () => {
		const state = (offer: unknown) => ({ body: { running: '0.8.0', offer, channel: 'rc' } })
		api('owner', { 'GET /api/v1/admin/updates': state(null) })
		renderAt('/w1')
		expect(await screen.findByText('Healthy, 0.8.0')).toBeInTheDocument()
	})

	it('says when an update is ready', async () => {
		api('owner', {
			'GET /api/v1/admin/updates': {
				body: {
					running: '0.8.0',
					channel: 'rc',
					offer: { version: '0.8.1', channel: 'rc', date: '', changelog: '' },
				},
			},
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		expect(await screen.findByText('Healthy, 0.8.0')).toBeInTheDocument()
		expect(await screen.findByText('Update')).toBeInTheDocument()
	})

	it('everyone sees the control server by its name and version', async () => {
		api('developer')
		renderAt('/w1')
		expect(await screen.findByRole('link', { name: /control-01.*Healthy, 0.8.0/ })).toBeInTheDocument()
		expect(screen.getByText('Healthy, 0.8.0')).toBeInTheDocument()
	})

	it('the changes bar names the app its changes are waiting in, on any page', async () => {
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
		expect(await screen.findByText(/in Customer Portal, production/)).toBeInTheDocument()
	})

	it('the top bar says where you are, and the bell is a link to Alerts', async () => {
		api('owner')
		renderAt('/w1/control')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const crumbs = screen.getByRole('navigation', { name: 'You are here' })
		expect(within(crumbs).getByText('Control server')).toBeInTheDocument()
		expect(screen.queryByText('Page not found')).not.toBeInTheDocument()
		expect(screen.getByTitle('Alerts').closest('a')).toHaveAttribute('href', '/w1/alerts')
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
		expect(side).toHaveClass('max-lg:invisible')
		await userEvent.click(button)
		expect(button).toHaveAttribute('aria-expanded', 'true')
		await userEvent.keyboard('{Escape}')
		expect(side).toHaveAttribute('data-open', 'false')
	})

	it('no page opens a second menu: the platform menu stays whole, and the page has its own tabs', async () => {
		api('owner')
		renderAt('/w1/apps/p1/environments')
		const tabs = await screen.findByRole('navigation', { name: 'App sections' })
		expect(within(tabs).getByRole('link', { name: 'Environments' })).toHaveAttribute('aria-current', 'page')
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
		for (const label of [
			'Overview',
			'Deployments',
			'Environments',
			'Metrics',
			'Logs',
			'Terminal',
			'Variables',
			'Domains',
			'Settings',
		])
			expect(within(tabs).getByRole('link', { name: label })).toBeInTheDocument()
		expect(within(tabs).getByRole('link', { name: 'Overview' })).toHaveAttribute('aria-current', 'page')
		expect(within(tabs).getByRole('link', { name: 'Settings' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings',
		)
	})

	it("an app's Settings lists its sections beside the one shown", async () => {
		api('owner')
		renderAt('/w1/apps/p1/settings')
		const list = await screen.findByRole('navigation', { name: 'Sections' })
		for (const label of [
			'General',
			'Code & build',
			'Deploy behaviour',
			'Backups',
			'Notifications',
			'Its parts',
			'Danger zone',
		])
			expect(within(list).getByRole('link', { name: label })).toBeInTheDocument()
		expect(within(list).getByRole('link', { name: 'General' })).toHaveAttribute('aria-current', 'page')
		const tabs = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(tabs).getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page')
	})

	it('a viewer sees no Logs, Terminal, Variables, Domains or Settings', async () => {
		api('viewer')
		renderAt('/w1/apps/p1')
		const nav = await screen.findByRole('navigation', { name: 'App sections' })
		expect(within(nav).getByRole('link', { name: 'Overview' })).toBeInTheDocument()
		for (const label of ['Logs', 'Terminal', 'Variables', 'Domains', 'Settings'])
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
		const tabs = await screen.findByRole('navigation', { name: 'App sections' })
		expect(within(tabs).queryByRole('link', { name: 'Services' })).not.toBeInTheDocument()
		expect(within(tabs).queryByRole('link', { name: 'Backups' })).not.toBeInTheDocument()
	})
})

describe('the crumbs of an app made a moment ago (#1052)', () => {
	it('never say "Not found" while the apps list is read again', async () => {
		let reads = 0
		api('owner', {
			[`GET ${W}/projects`]: () => {
				reads++
				// The first list was read before the app was made.
				return { body: { projects: reads === 1 ? [] : projects() } }
			},
		})
		const seen: string[] = []
		const watch = new MutationObserver(() => {
			const nav = document.querySelector('nav[aria-label="You are here"]')
			if (nav?.textContent?.includes('Not found')) seen.push(nav.textContent)
		})
		watch.observe(document.body, { subtree: true, childList: true, characterData: true })
		renderAt('/w1/apps/p1')
		const crumbs = await screen.findByRole('navigation', { name: 'You are here' })
		await within(crumbs).findByText('Customer Portal')
		watch.disconnect()
		expect(seen).toEqual([])
	})
})
