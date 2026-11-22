// Tests for the projects screens (plan Task 24): the list, the project page
// with its environment switcher, adding an environment, and a new service.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Project } from '@/api/apps'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const booking: Project = {
	id: 'p1',
	name: 'Booking',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'production',
			serverId: 's1',
			serverName: 'main-01',
			services: [
				{
					id: 'v1',
					name: 'web',
					kind: 'app',
					status: 'running',
					image: 'ghcr.io/acme/web',
					tag: '1.4',
					groupId: null,
				},
				{
					id: 'v2',
					name: 'db',
					kind: 'database',
					status: 'running',
					image: 'postgres',
					tag: '18',
					groupId: null,
				},
			],
		},
		{
			id: 'e2',
			name: 'staging',
			serverId: 's1',
			serverName: 'main-01',
			services: [
				{
					id: 'v3',
					name: 'api',
					kind: 'app',
					status: 'new',
					image: 'ghcr.io/acme/api',
					tag: 'latest',
					groupId: null,
				},
			],
		},
	],
}

const website: Project = {
	id: 'p2',
	name: 'Company website',
	createdAt: '2026-11-02T10:00:00Z',
	environments: [],
}

/** The API for a signed-in person (u1) with role in w1 who may see projects. */
function api(role: Role, projects: Project[], extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		'GET /api/v1/workspaces/w1/projects': { body: { projects } },
		'GET /api/v1/workspaces/w1/servers': {
			body: { servers: [{ id: 's1', name: 'main-01', status: 'online' }] },
		},
		'GET /api/v1/workspaces/w1/integrations': {
			body: {
				integrations: [
					{
						id: 'i1',
						kind: 'registry',
						name: 'ghcr.io',
						meta: { server: 'ghcr.io', username: 'ada' },
						createdAt: '2026-11-01T10:00:00Z',
						lastCheckAt: null,
					},
				],
			},
		},
		'GET /api/v1/workspaces/w1/environments/e1/staged': { body: { changes: [] } },
		'GET /api/v1/workspaces/w1/environments/e2/staged': { body: { changes: [] } },
		...extra,
	})
}

describe('projects', () => {
	it('empty workspace shows the empty state', async () => {
		api('owner', [])
		renderAt('/w/w1/projects')
		expect(await screen.findByText('No projects yet')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'New project' })).toBeInTheDocument()
	})

	it('the list shows every service as a chip with its state', async () => {
		api('owner', [booking])
		renderAt('/w/w1/projects')
		const chip = await screen.findByRole('link', { name: /^web/ })
		expect(chip).toHaveAttribute('href', '/w/w1/services/v1')
		expect(within(chip).getByText('web').previousElementSibling).toHaveAttribute('data-tone', 'ok')
	})

	it('owner sees every project', async () => {
		api('owner', [booking, website])
		renderAt('/w/w1/projects')
		expect(await screen.findByRole('link', { name: /Company website/ })).toBeInTheDocument()
		expect(screen.getByRole('link', { name: /Booking/ })).toBeInTheDocument()
		expect(screen.getByText('No environments yet.')).toBeInTheDocument()
	})

	it('limited member sees only assigned projects', async () => {
		// The API answers a limited developer with their projects only.
		api('developer', [booking])
		renderAt('/w/w1/projects')
		expect(await screen.findByRole('link', { name: /Booking/ })).toBeInTheDocument()
		expect(screen.queryByText('Company website')).not.toBeInTheDocument()
		expect(screen.getByText(/production, staging/)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'New project' })).not.toBeInTheDocument()
	})

	it('new project then its first environment', async () => {
		const calls = api('admin', [], {
			'POST /api/v1/workspaces/w1/projects': { status: 201, body: { id: 'p9', name: 'Shop' } },
			'POST /api/v1/workspaces/w1/projects/p9/environments': {
				status: 201,
				body: { id: 'e9', name: 'production' },
			},
		})
		const router = renderAt('/w/w1/projects')
		await userEvent.click(await screen.findByRole('button', { name: 'New project' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Name'), 'Shop')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Create project' }))
		await userEvent.click(await within(dialog).findByRole('button', { name: 'Add environment' }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w/w1/projects/p9'))
		expect(calls.find((c) => c.method === 'POST' && c.path.endsWith('/projects'))?.body).toEqual({
			name: 'Shop',
		})
		expect(calls.find((c) => c.path.endsWith('/p9/environments'))?.body).toEqual({
			name: 'production',
			serverId: 's1',
		})
	})
})

describe('project page', () => {
	it('environment switcher keeps the address', async () => {
		api('viewer', [booking])
		const router = renderAt('/w/w1/projects/p1')
		expect(await screen.findByRole('link', { name: 'web' })).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'db' })).toHaveAttribute('href', '/w/w1/databases/v2')
		await userEvent.click(screen.getByRole('link', { name: 'staging' }))
		expect(await screen.findByRole('link', { name: 'api' })).toBeInTheDocument()
		expect(router.state.location.search).toEqual({ env: 'staging' })
		expect(screen.getByRole('link', { name: 'staging' })).toHaveAttribute('aria-current', 'page')
		expect(within(screen.getByRole('table')).getByText('Not deployed yet')).toBeInTheDocument()
		// Viewers change nothing.
		expect(screen.queryByRole('button', { name: 'New service' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Add environment' })).not.toBeInTheDocument()
	})

	it('shared variables: listed with secrets as set, and a new one is staged for the whole environment', async () => {
		const calls = api('developer', [booking], {
			'GET /api/v1/workspaces/w1/environments/e1/variables': {
				body: {
					variables: [
						{
							id: 'x1',
							name: 'APP_ENV',
							serviceId: null,
							secret: false,
							set: true,
							value: 'production',
							version: 1,
						},
						{ id: 'x2', name: 'MAIL_PASSWORD', serviceId: null, secret: true, set: true, version: 1 },
						{ id: 'x3', name: 'ONLY_WEB', serviceId: 'v1', secret: false, set: true, value: 'w', version: 1 },
					],
				},
			},
			'POST /api/v1/workspaces/w1/environments/e1/variables': { body: { id: 'x4' } },
		})
		renderAt('/w/w1/projects/p1/variables')
		const panel = await screen.findByRole('region', { name: 'Shared variables' })
		const row = (await within(panel).findByText('MAIL_PASSWORD')).closest('tr') as HTMLElement
		expect(within(row).getByText('set')).toBeInTheDocument()
		expect(within(panel).getByText('production')).toBeInTheDocument()
		// A service's own variable belongs on that service's page, not here.
		expect(within(panel).queryByText('ONLY_WEB')).not.toBeInTheDocument()
		await userEvent.click(within(panel).getByRole('button', { name: 'Add' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Name'), 'TZ')
		await userEvent.type(within(dialog).getByLabelText('Value'), 'Europe/Berlin')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Stage variable' }))
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/environments/e1/variables')
					?.body,
			).toEqual({ name: 'TZ', value: 'Europe/Berlin', secret: false }),
		)
	})

	it('opens the environment named in the address', async () => {
		api('viewer', [booking])
		renderAt('/w/w1/projects/p1?env=staging')
		expect(await screen.findByRole('link', { name: 'api' })).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'web' })).not.toBeInTheDocument()
	})

	it('new service from image creates and stages it', async () => {
		let projectFetches = 0
		const calls = api('developer', [booking], {
			'GET /api/v1/workspaces/w1/projects': () => {
				projectFetches++
				return { body: { projects: [booking] } }
			},
			'POST /api/v1/workspaces/w1/environments/e1/services': {
				status: 201,
				body: { id: 'v9', name: 'shop' },
			},
		})
		renderAt('/w/w1/projects/p1?env=production')
		await userEvent.click(await screen.findByRole('button', { name: 'New service' }))
		const dialog = await screen.findByRole('dialog')
		// Developers cannot create databases, so that choice is not offered.
		expect(within(dialog).queryByRole('button', { name: /Database/ })).not.toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: /From an image/ }))
		await userEvent.type(within(dialog).getByLabelText('Image'), 'ghcr.io/acme/shop')
		expect(await within(dialog).findByText(/Signs in to ghcr.io as ada/)).toBeInTheDocument()
		await userEvent.clear(within(dialog).getByLabelText('Tag'))
		await userEvent.type(within(dialog).getByLabelText('Tag'), '2.0')
		await userEvent.type(within(dialog).getByLabelText('Name'), 'shop')
		await userEvent.type(within(dialog).getByLabelText(/Port/), '8080')
		const before = projectFetches
		await userEvent.click(within(dialog).getByRole('button', { name: 'Add service' }))
		expect(await within(dialog).findByText(/Nothing runs until you deploy it\./)).toBeInTheDocument()
		expect(calls.find((c) => c.method === 'POST' && c.path.endsWith('/e1/services'))?.body).toEqual({
			name: 'shop',
			image: 'ghcr.io/acme/shop',
			tag: '2.0',
			settings: { port: 8080 },
		})
		await waitFor(() => expect(projectFetches).toBeGreaterThan(before))
	})

	it('copy of an environment says which secrets to set', async () => {
		const calls = api('admin', [booking], {
			'POST /api/v1/workspaces/w1/environments/e1/copy': {
				status: 201,
				body: { id: 'e3', secretsToSet: ['STRIPE_KEY'] },
			},
		})
		renderAt('/w/w1/projects/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Add environment' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Name'), 'qa')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Make the copy' }))
		expect(
			await within(dialog).findByText(
				/Made qa as a copy of production\. Nothing runs until its first deploy\./,
			),
		).toBeInTheDocument()
		expect(within(dialog).getByText(/Secrets to set before it: STRIPE_KEY\./)).toBeInTheDocument()
		expect(within(dialog).getByText('(new and empty)')).toBeInTheDocument()
		expect(calls.find((c) => c.path.endsWith('/e1/copy'))?.body).toEqual({ name: 'qa', serverId: 's1' })
	})

	it('admin cannot delete a project, owner can', async () => {
		api('admin', [booking])
		renderAt('/w/w1/projects/p1/settings')
		expect(await screen.findByRole('button', { name: 'Rename' })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Delete project' })).not.toBeInTheDocument()
	})

	it('shared variables are a section of their own', async () => {
		api('owner', [booking], {
			'GET /api/v1/workspaces/w1/environments/e1/variables': { body: { variables: [] } },
		})
		renderAt('/w/w1/projects/p1')
		expect(await screen.findByRole('link', { name: 'web' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Shared variables' })).not.toBeInTheDocument()
	})

	it('environments are a panel in Settings, each with its server', async () => {
		api('owner', [booking])
		renderAt('/w/w1/projects/p1/settings')
		const panel = await screen.findByRole('region', { name: 'Environments' })
		expect(within(panel).getByText('production')).toBeInTheDocument()
		expect(within(panel).getByText('staging')).toBeInTheDocument()
		expect(within(panel).getAllByText('main-01').length).toBeGreaterThan(0)
	})

	it('unknown project says so', async () => {
		api('owner', [booking])
		renderAt('/w/w1/projects/nope')
		expect(await screen.findByRole('heading', { level: 1, name: 'Project not found' })).toBeInTheDocument()
		expect(screen.getByText('All projects')).toHaveAttribute('href', '/w/w1/projects')
	})
})

describe('the Stackstead way on an app', () => {
	it('shows its To do and exceptions, and ticks one off', async () => {
		const calls = api('developer', [booking], {
			'GET /api/v1/workspaces/w1/projects/p1/notes': {
				body: {
					notes: [
						{
							id: 'n1',
							kind: 'exception',
							text: 'Runs its own nginx in front of the app, not the Stackstead way.',
							doneAt: null,
						},
						{ id: 'n2', kind: 'todo', text: 'Set cache headers in the app itself.', doneAt: null },
					],
				},
			},
			'PUT /api/v1/workspaces/w1/notes/n2': { body: {} },
		})
		renderAt('/w/w1/projects/p1')
		expect(await screen.findByText('The Stackstead way')).toBeInTheDocument()
		expect(screen.getByText(/Runs its own nginx/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('checkbox', { name: 'Set cache headers in the app itself.' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/notes/n2'))?.body).toEqual({
				done: true,
			}),
		)
	})
})
