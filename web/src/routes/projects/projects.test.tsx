// Tests for a project's sections that are not v6 yet: shared variables,
// copying an environment, and its settings. The list and the app's Overview
// are tested in src/v6/apps/apps.test.tsx.
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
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
	it('variables: one list, secrets as dots, a part’s own one too, and a new one is staged for every part', async () => {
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
		renderAt('/w1/apps/p1/variables')
		const row = (await screen.findByText('MAIL_PASSWORD')).closest('li') as HTMLElement
		expect(within(row).getByText('••••••••••••')).toBeInTheDocument()
		expect(
			within(screen.getByText('APP_ENV').closest('li') as HTMLElement).getByText('production'),
		).toBeInTheDocument()
		// One list: a part's own variable is here too (#900). web is the one part that reads variables,
		// so what it alone has is what every part has (#2478).
		const only = (await screen.findByText('ONLY_WEB')).closest('li') as HTMLElement
		expect(within(only).getByText('Every part')).toBeInTheDocument()
		await userEvent.type(screen.getByLabelText('Name'), 'TZ')
		await userEvent.type(screen.getByLabelText('Value'), 'Europe/Berlin')
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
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
		renderAt('/w1/apps/p1/environments')
		await userEvent.click(await screen.findByRole('button', { name: 'Add a copy' }))
		const dialog = await screen.findByRole('region', { name: 'Add a copy' })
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
		renderAt('/w1/apps/p1/settings')
		// Renaming is About this app's, not Delete's (ruling 2026-11-29).
		const about = await screen.findByRole('region', { name: 'About this app' })
		expect(within(about).getByRole('button', { name: 'Change Name' })).toBeEnabled()
		cleanup()
		renderAt('/w1/apps/p1/settings?sec=danger')
		const danger = await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		expect(within(danger).queryByRole('button', { name: 'Change Name' })).not.toBeInTheDocument()
		const line = document.getElementById('set-deleteApp') as HTMLElement
		expect(within(line).getByRole('button', { name: 'Delete' })).toBeDisabled()
	})

	it('a part named app never reads as the app: Danger zone has one Delete line, the part keeps its own (#1018)', async () => {
		const named: Project = {
			...booking,
			environments: [
				{
					...booking.environments[0],
					services: booking.environments[0].services.map((s) => (s.id === 'v1' ? { ...s, name: 'app' } : s)),
				},
			],
		}
		const web = {
			id: 'v1',
			name: 'app',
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
		}
		api('owner', [named], { 'GET /api/v1/workspaces/w1/services/v1': { body: web } })
		renderAt('/w1/apps/p1/settings?sec=danger')
		const danger = await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		// One delete, the app's; nothing in the section names a part.
		expect(within(danger).getAllByRole('button', { name: 'Delete' })).toHaveLength(1)
		expect(danger.querySelector('#set-deleteApp')).not.toBeNull()
		expect(danger.textContent).toContain('Delete Booking')
		expect(danger.textContent).not.toMatch(/Delete app|Delete the part|app: name/)
		cleanup()
		// The part has its own Settings, picked beside The app: its own Name and its own Delete.
		renderAt('/w1/apps/p1/settings?part=app')
		const run = await screen.findByRole('region', { name: 'How it runs' })
		expect(within(run).getByText('Its name')).toBeInTheDocument()
		cleanup()
		renderAt('/w1/apps/p1/settings?part=app&sec=danger')
		const own = await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		expect(own.querySelector('#set-deletePart')).toHaveTextContent('Delete app')
		expect(own.textContent).not.toContain('Delete Booking')
		// Its confirm dialog names the part as a part, not "Delete app?" (#1026).
		await userEvent.click(within(own).getByRole('button', { name: 'Delete' }))
		expect(await screen.findByRole('heading', { name: 'Delete the part app?' })).toBeInTheDocument()
	})

	it('an owner deletes the app from Danger zone', async () => {
		api('owner', [booking])
		renderAt('/w1/apps/p1/settings?sec=danger')
		await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		const owned = document.getElementById('set-deleteApp') as HTMLElement
		expect(within(owned).getByRole('button', { name: 'Delete' })).toBeEnabled()
	})

	it('an app with no parts left can still be deleted from its Settings (#627)', async () => {
		const empty: Project = {
			...booking,
			environments: [{ ...booking.environments[0], services: [] }],
		}
		const calls = api('owner', [empty], {
			'DELETE /api/v1/workspaces/w1/projects/p1': { body: { ok: true } },
		})
		renderAt('/w1/apps/p1/settings?sec=danger')
		await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		const line = document.getElementById('set-deleteApp') as HTMLElement
		await userEvent.click(within(line).getByRole('button', { name: 'Delete' }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText(/The app has no parts/)).toBeInTheDocument()
		const button = within(dialog).getByRole('button', { name: 'Delete Booking' })
		// It asks first: nothing happens until the app's name is typed.
		expect(button).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText(/Type/), 'Booking')
		await userEvent.click(button)
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'DELETE' && c.path.endsWith('/projects/p1'))).toBe(true),
		)
		expect(calls.some((c) => c.method === 'DELETE' && c.path.includes('/services/'))).toBe(false)
	})

	it('an app with parts still asks, says what goes with it, and removes it with its parts in one step (#627, #1007 review)', async () => {
		const calls = api('owner', [booking], {
			'DELETE /api/v1/workspaces/w1/projects/p1': { body: { ok: true } },
		})
		renderAt('/w1/apps/p1/settings?sec=danger')
		await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		const line = document.getElementById('set-deleteApp') as HTMLElement
		await userEvent.click(within(line).getByRole('button', { name: 'Delete' }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText(/its 3 parts: web, db, api/)).toBeInTheDocument()
		expect(within(dialog).getByText(/Volumes are kept/)).toBeInTheDocument()
		const button = within(dialog).getByRole('button', { name: 'Delete Booking' })
		expect(button).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText(/Type/), 'Booking')
		await userEvent.click(button)
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'DELETE' && c.path.endsWith('/projects/p1'))).toBe(true),
		)
		const deleted = calls
			.filter((c) => c.method === 'DELETE')
			.map((c) => c.path.split('/').slice(-2).join('/'))
		// One request: the server deletes the app and its parts together, or nothing.
		expect(deleted).toEqual(['projects/p1'])
		expect(calls.find((c) => c.method === 'DELETE')?.body).toEqual({ withParts: true, deleteBackups: false })
	})

	// #2196: the protected parts are agreed to in the question itself, by name.
	it('asks once for the protected databases, and deletes them with the app', async () => {
		const guarded = {
			...booking,
			environments: booking.environments.map((e) => ({
				...e,
				services: e.services.map((s) => (s.kind === 'database' ? { ...s, protected: true } : s)),
			})),
		}
		const calls = api('owner', [guarded], {
			'DELETE /api/v1/workspaces/w1/projects/p1': { body: { ok: true } },
		})
		renderAt('/w1/apps/p1/settings?sec=danger')
		await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		const line = document.getElementById('set-deleteApp') as HTMLElement
		await userEvent.click(within(line).getByRole('button', { name: 'Delete' }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.type(within(dialog).getByLabelText(/Type/), 'Booking')
		const button = within(dialog).getByRole('button', { name: 'Delete Booking' })
		expect(button).toBeDisabled()
		await userEvent.click(within(dialog).getByRole('checkbox', { name: /Also delete db/ }))
		expect(button).toBeEnabled()
		await userEvent.click(button)
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'DELETE')?.body).toEqual({
				withParts: true,
				deleteBackups: false,
				unprotect: ['v2'],
			}),
		)
	})

	it('a protected database refuses the delete, and the dialog links to where Protect is turned off (#1425)', async () => {
		api('owner', [booking], {
			'DELETE /api/v1/workspaces/w1/projects/p1': {
				status: 422,
				body: {
					error: {
						code: 'invalid',
						message:
							'db is protected from deletion, so Booking is kept. Turn Protect off first: Settings → db → Stop or protect → Protect from deletion.',
					},
				},
			},
		})
		renderAt('/w1/apps/p1/settings?sec=danger')
		await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		const line = document.getElementById('set-deleteApp') as HTMLElement
		await userEvent.click(within(line).getByRole('button', { name: 'Delete' }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.type(within(dialog).getByLabelText(/Type/), 'Booking')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete Booking' }))
		expect(
			await within(dialog).findByText(/Settings → db → Stop or protect → Protect from deletion\./),
		).toBeInTheDocument()
		const link = within(dialog).getByRole('link', { name: 'Settings → db → Stop or protect' })
		expect(link).toHaveAttribute('href', '/w1/apps/p1/settings?part=db&sec=danger&env=production')
	})

	const ON_DELETE = {
		points: 9,
		bytes: 3 * 1024 ** 3,
		keepUntil: '2026-12-30T10:00:00Z',
		storages: ['B2'],
		parts: [
			{ id: 'v1', name: 'web', kind: 'app', environment: 'production', parts: ['volumes', 'settings'] },
			{
				id: 'v2',
				name: 'db',
				kind: 'database',
				environment: 'production',
				engine: 'postgres',
				parts: ['database'],
			},
		],
	}

	/** Opens the delete dialog of Booking, which has backups, and types its name. */
	async function openDelete() {
		await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		const line = document.getElementById('set-deleteApp') as HTMLElement
		await userEvent.click(within(line).getByRole('button', { name: 'Delete' }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.type(within(dialog).getByLabelText(/Type/), 'Booking')
		return dialog
	}

	it('deleting an app keeps its backups for 30 days by default, and says until when (#1031)', async () => {
		const calls = api('owner', [booking], {
			'GET /api/v1/workspaces/w1/projects/p1/backups-on-delete': { body: ON_DELETE },
			'DELETE /api/v1/workspaces/w1/projects/p1': {
				body: { ok: true, backupsKeptUntil: '2026-12-30T10:00:00Z' },
			},
		})
		renderAt('/w1/apps/p1/settings?sec=danger')
		const dialog = await openDelete()
		const keep = await within(dialog).findByRole('radio', {
			name: /Keep its backups for 30 days, until [A-Z][a-z]{2} \d{1,2}/,
		})
		expect(keep).toBeChecked()
		expect(within(dialog).getByText(/9 restore points, 3 GB/)).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete Booking' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'DELETE')).toBe(true))
		expect(calls.find((c) => c.method === 'DELETE')?.body).toEqual({ withParts: true, deleteBackups: false })
	})

	it('"Delete its backups now" asks a second time, naming what goes, before it deletes them (#1031)', async () => {
		const calls = api('owner', [booking], {
			'GET /api/v1/workspaces/w1/projects/p1/backups-on-delete': { body: ON_DELETE },
			'DELETE /api/v1/workspaces/w1/projects/p1': { body: { ok: true, backupsDeleted: 9 } },
		})
		renderAt('/w1/apps/p1/settings?sec=danger')
		const dialog = await openDelete()
		await userEvent.click(await within(dialog).findByRole('radio', { name: 'Delete its backups now' }))
		await userEvent.click(within(dialog).getByRole('button', { name: 'Next' }))
		const second = await screen.findByRole('alertdialog', { name: 'Also delete the backups of Booking?' })
		expect(calls.some((c) => c.method === 'DELETE')).toBe(false)
		expect(
			within(second).getByText(/9 restore points, 3 GB in B2: web \(files, settings\); db \(data\)/),
		).toBeInTheDocument()
		await userEvent.click(within(second).getByRole('button', { name: 'Delete Booking and its backups' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'DELETE')).toBe(true))
		expect(calls.find((c) => c.method === 'DELETE')?.body).toEqual({ withParts: true, deleteBackups: true })
	})

	it('environments are their own tab, each with its server', async () => {
		api('owner', [booking])
		renderAt('/w1/apps/p1/environments')
		expect((await screen.findAllByText('production')).length).toBeGreaterThan(0)
		expect(screen.getAllByText('staging').length).toBeGreaterThan(0)
		expect(screen.getAllByText('main-01').length).toBeGreaterThan(0)
	})

	it("an app's Notifications: where its outages go, matters less, also tell, production and loud copies", async () => {
		let put: unknown
		const calls = api('developer', [booking], {
			'GET /api/v1/workspaces/w1/projects/p1/notifications': {
				body: {
					mattersLess: false,
					people: [{ userId: 'u2', email: 'bea@example.com' }],
					productionEnvId: 'e1',
					environments: [
						{ id: 'e1', name: 'production', loud: false, quiet: false },
						{ id: 'e2', name: 'staging', loud: false, quiet: true },
					],
					outageSentence:
						'An outage of Booking reaches the Telegram chat Ops and email to ada@example.com, at any hour.',
				},
			},
			'GET /api/v1/workspaces/w1/members': {
				body: {
					members: [
						{ userId: 'u1', email: 'ada@example.com', role: 'owner' },
						{ userId: 'u2', email: 'bea@example.com', role: 'developer' },
					],
				},
			},
			'PUT /api/v1/workspaces/w1/projects/p1/notifications': (b) => {
				put = b
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/apps/p1/settings?sec=notify')
		const sec = await screen.findByRole('region', { name: 'Tell me when' })
		expect(
			await within(sec).findByText(/An outage of Booking reaches the Telegram chat Ops/),
		).toBeInTheDocument()
		// The per-kind switches are gone: the spec's lines replace them.
		expect(within(sec).queryByText('It is down')).not.toBeInTheDocument()
		expect(within(sec).getByText('bea@example.com')).toBeInTheDocument()
		expect(within(sec).getByRole('combobox', { name: 'staging copy' })).toHaveValue('quiet')

		await userEvent.click(within(sec).getByRole('switch', { name: 'It can wait for the morning' }))
		await waitFor(() => expect(put).toEqual({ mattersLess: true }))
		await userEvent.selectOptions(within(sec).getByRole('combobox', { name: 'staging copy' }), 'loud')
		await waitFor(() => expect(put).toEqual({ loudEnvIds: ['e2'] }))
		await userEvent.selectOptions(within(sec).getByRole('combobox', { name: 'Add a person to tell' }), 'u1')
		await waitFor(() => expect(put).toEqual({ people: ['u2', 'u1'] }))
		await userEvent.click(within(sec).getByRole('button', { name: 'Stop telling bea@example.com' }))
		await waitFor(() => expect(put).toEqual({ people: [] }))
		expect(calls.filter((c) => c.method === 'PUT').length).toBe(4)
	})
})

it('says when who is told could not be changed (#2411)', async () => {
	const failed = vi.spyOn(toast, 'error')
	api('owner', [booking], {
		'GET /api/v1/workspaces/w1/projects/p1/notifications': {
			body: {
				outageSentence: 'An outage reaches everyone.',
				mattersLess: false,
				people: [{ userId: 'u2', email: 'bea@example.com' }],
				productionEnvId: 'e1',
				environments: [],
			},
		},
		'PUT /api/v1/workspaces/w1/projects/p1/notifications': {
			status: 500,
			body: { error: { code: 'internal', message: 'Something went wrong.' } },
		},
	})
	renderAt('/w1/apps/p1/settings?sec=notify')
	await userEvent.click(await screen.findByRole('button', { name: 'Stop telling bea@example.com' }))
	await waitFor(() =>
		expect(failed).toHaveBeenCalledWith('Who is told was not changed', {
			description: 'Something went wrong.',
		}),
	)
})
