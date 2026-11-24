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

const WEB_SETTINGS = {
	port: 3000,
	health: { kind: 'http', path: '/', timeout: '5m0s' },
	replicas: 1,
	stopGrace: '30s',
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
		'GET /api/v1/workspaces/w1/services/v1': {
			body: {
				id: 'v1',
				name: 'web',
				kind: 'app',
				status: 'running',
				image: 'ghcr.io/acme/web',
				tag: '1.4',
				groupId: null,
				environmentId: 'e1',
				projectId: 'p1',
				settings: WEB_SETTINGS,
				liveSettings: WEB_SETTINGS,
				createdAt: '2026-11-01T10:00:00Z',
			},
		},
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
		renderAt('/w/w1/projects/p1/environments')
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

	it('admin renames the app but cannot delete it, owner can', async () => {
		api('admin', [booking])
		renderAt('/w/w1/projects/p1/settings?sec=danger')
		await screen.findByRole('region', { name: 'Danger zone' })
		expect(screen.getByRole('button', { name: 'Change Name of the app' })).toBeInTheDocument()
		const line = document.getElementById('set-deleteApp') as HTMLElement
		expect(within(line).getByRole('button', { name: 'Delete' })).toBeDisabled()
	})

	it('an owner deletes the app from Danger zone', async () => {
		api('owner', [booking])
		renderAt('/w/w1/projects/p1/settings?sec=danger')
		await screen.findByRole('region', { name: 'Danger zone' })
		const owned = document.getElementById('set-deleteApp') as HTMLElement
		expect(within(owned).getByRole('button', { name: 'Delete' })).toBeEnabled()
	})

	it('environments are their own tab, each with its server', async () => {
		api('owner', [booking])
		renderAt('/w/w1/projects/p1/environments')
		const panel = await screen.findByRole('region', { name: 'Environments' })
		expect(within(panel).getByText('production')).toBeInTheDocument()
		expect(within(panel).getByText('staging')).toBeInTheDocument()
		expect(within(panel).getAllByText('main-01').length).toBeGreaterThan(0)
	})
})
