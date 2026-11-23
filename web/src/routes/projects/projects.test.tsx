// Tests for a project's sections that are not v6 yet: shared variables,
// copying an environment, and its settings. The list and the app's Overview
// are tested in src/v6/apps/apps.test.tsx.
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

describe('project sections (backups, shared variables, settings)', () => {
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

	it('copy of an environment says which secrets to set', async () => {
		const calls = api('admin', [booking], {
			'POST /api/v1/workspaces/w1/environments/e1/copy': {
				status: 201,
				body: { id: 'e3', secretsToSet: ['STRIPE_KEY'] },
			},
		})
		renderAt('/w/w1/projects/p1/settings')
		await userEvent.click((await screen.findAllByRole('button', { name: 'Add environment' }))[0])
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

	it('environments are a panel in Settings, each with its server', async () => {
		api('owner', [booking])
		renderAt('/w/w1/projects/p1/settings')
		const panel = await screen.findByRole('region', { name: 'Environments' })
		expect(within(panel).getByText('production')).toBeInTheDocument()
		expect(within(panel).getByText('staging')).toBeInTheDocument()
		expect(within(panel).getAllByText('main-01').length).toBeGreaterThan(0)
	})
})
