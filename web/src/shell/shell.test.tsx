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
		...extra,
	})
}

describe('the platform menu', () => {
	it("lists v6's areas, in v6's order and words", async () => {
		api('owner')
		renderAt('/w/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const names = within(nav)
			.getAllByRole('link')
			.map((a) => a.textContent?.replace(/\d+$/, '').trim())
		const order = ['Home', 'Apps', 'Deployments', 'Servers', 'Backups', 'Alerts', 'Uptime', 'Activity']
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
		renderAt('/w/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(within(nav).getByRole('link', { name: /^Apps/ })).toHaveAttribute('href', '/w/w1/projects')
	})

	it('the menu button opens the sidebar on a narrow screen, and the veil closes it', async () => {
		api('owner')
		renderAt('/w/w1')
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
		renderAt('/w/w1')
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
		})
		renderAt('/w/w1')
		expect(await screen.findByText('Update ready, 0.8.1')).toBeInTheDocument()
	})

	it('the theme button switches light and dark', async () => {
		api('owner')
		renderAt('/w/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const dark = () => document.documentElement.classList.contains('dark')
		const before = dark()
		await userEvent.click(screen.getByRole('button', { name: /colours$/ }))
		expect(dark()).toBe(!before)
	})

	it('a viewer, who can make nothing, sees no New button', async () => {
		api('viewer')
		renderAt('/w/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(screen.queryByRole('button', { name: /^New/ })).not.toBeInTheDocument()
	})

	it('Escape closes the menu, and the button says whether it is open', async () => {
		api('owner')
		renderAt('/w/w1')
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

	it('on a phone inside a thing, the open menu keeps the platform menu folded so both fit', async () => {
		const mm = window.matchMedia
		window.matchMedia = ((q: string) => ({
			matches: false,
			media: q,
			addEventListener() {},
			removeEventListener() {},
		})) as unknown as typeof window.matchMedia
		try {
			api('owner')
			renderAt('/w/w1/services/s1')
			await screen.findByRole('navigation', { name: 'booking-api' })
			await userEvent.click(screen.getByRole('button', { name: 'Open the menu' }))
			const nav = screen.getByRole('navigation', { name: 'Stackstead' })
			expect(within(nav).getByText('Home')).toHaveClass('sr-only')
		} finally {
			window.matchMedia = mm
		}
	})

	it('the signed-in person is at the foot of the sidebar', async () => {
		api('owner')
		renderAt('/w/w1')
		const side = await screen.findByRole('complementary', { name: 'Sidebar' })
		expect(within(side).getByRole('button', { name: /Your account: ada@example.com/ })).toBeInTheDocument()
	})

	it('shows the deploying count when something runs', async () => {
		api('owner', {
			[`GET ${W}/deployments?status=running`]: {
				body: {
					deployments: [
						{ id: 'd9', serviceNames: ['booking-api'], status: 'running', projectName: 'Customer Portal' },
					],
				},
			},
		})
		renderAt('/w/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('link', { name: /Deployments\s*1/ })).toBeInTheDocument()
		expect(await screen.findByRole('link', { name: '1 deploying' })).toHaveAttribute(
			'href',
			'/w/w1/deployments/d9',
		)
	})
})

describe("a thing's sections", () => {
	it('a service shows its sections in the sidebar', async () => {
		api('owner')
		renderAt('/w/w1/services/s1')
		const nav = await screen.findByRole('navigation', { name: 'booking-api' })
		for (const label of [
			'Overview',
			'Deployments',
			'Logs',
			'Source & build',
			'Environment variables',
			'Domains & routing',
			'Reaching it',
			'Resources & copies',
			'Deploy behaviour',
			'Danger zone',
		]) {
			expect(within(nav).getByRole('link', { name: label })).toBeInTheDocument()
		}
		expect(within(nav).getByRole('link', { name: 'Environment variables' })).toHaveAttribute(
			'href',
			'/w/w1/services/s1/variables',
		)
		expect(within(nav).getByRole('link', { name: /Customer Portal/ })).toHaveAttribute(
			'href',
			'/w/w1/projects/p1',
		)
		expect(within(nav).getByRole('link', { name: /portal-web/ })).toHaveAttribute('href', '/w/w1/services/s2')
	})

	it('a viewer sees no Setup and no Logs', async () => {
		api('viewer')
		renderAt('/w/w1/services/s1')
		const nav = await screen.findByRole('navigation', { name: 'booking-api' })
		expect(within(nav).getByRole('link', { name: 'Overview' })).toBeInTheDocument()
		expect(within(nav).queryByRole('link', { name: 'Environment variables' })).not.toBeInTheDocument()
		expect(within(nav).queryByRole('link', { name: 'Logs' })).not.toBeInTheDocument()
	})

	it('a long service name is cut short, with the full name as its title', async () => {
		const long = 'a-very-long-service-name-that-goes-on-and-on-past-sixty-chars'
		api('owner', {}, long)
		renderAt('/w/w1/services/s1')
		const nav = await screen.findByRole('navigation', { name: long })
		expect(within(nav).getByTitle(long)).toHaveClass('truncate')
	})
})

describe('the browser walk', () => {
	it('Home is lit only on Home', async () => {
		api('owner')
		renderAt('/w/w1/servers')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(within(nav).getByRole('link', { name: /^Servers/ })).toHaveAttribute('aria-current', 'page')
		expect(within(nav).getByRole('link', { name: /^Home/ })).not.toHaveAttribute('aria-current')
	})
})

describe('an app in the sidebar', () => {
	it('offers no Services section: the parts are on the app page itself', async () => {
		api('owner')
		renderAt('/w/w1/projects/p1/backups')
		const nav = await screen.findByRole('navigation', { name: 'Customer Portal' })
		expect(within(nav).queryByRole('link', { name: 'Services' })).not.toBeInTheDocument()
		expect(within(nav).getByRole('link', { name: 'Backups' })).toBeInTheDocument()
	})
})
