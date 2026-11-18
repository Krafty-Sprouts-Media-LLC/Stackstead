// Tests for the new frame: the platform menu lists only what is built, the
// running count shows when something deploys, and a thing's sections take
// the sidebar, kept to what the person's role may open.
import { screen, within } from '@testing-library/react'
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
	it('lists only built areas', async () => {
		api('owner')
		renderAt('/w/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		for (const label of [
			'Home',
			'Activity',
			'Projects',
			'Deployments',
			'Alerts',
			'Uptime',
			'Servers',
			'Backups',
		]) {
			expect(within(nav).getByRole('link', { name: new RegExp(`^${label}`) })).toBeInTheDocument()
		}
		for (const label of ['Databases', 'Templates']) {
			expect(within(nav).queryByRole('link', { name: new RegExp(`^${label}`) })).not.toBeInTheDocument()
		}
		expect(screen.getByRole('button', { name: /Find anything/ })).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /^New/ })).toBeInTheDocument()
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
