// Databases: the list, a new database, a database's page (connection details,
// linked apps, connect from your computer) and who may open a tunnel.
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({
	...ME,
	user: { ...ME.user, instanceAdmin: false },
	workspaces: [{ ...ME.workspaces[0], role }],
})

const DB = {
	id: 'd1',
	name: 'app-db',
	kind: 'database',
	status: 'running',
	image: 'postgres',
	tag: '17',
	groupId: null,
}
const WEB = {
	id: 'a1',
	name: 'web',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/acme/web',
	tag: '1.2',
	groupId: null,
}
const WORKER = {
	id: 'a2',
	name: 'worker',
	kind: 'app',
	status: 'new',
	image: 'ghcr.io/acme/worker',
	tag: '1.2',
	groupId: null,
}
const projects = (services: object[]) => ({
	body: {
		projects: [
			{
				id: 'p1',
				name: 'Shop',
				createdAt: '2026-11-01T10:00:00Z',
				environments: [{ id: 'e1', name: 'production', serverId: 's1', serverName: 'web-01', services }],
			},
		],
	},
})
const service = (database: object) => ({
	body: {
		...DB,
		environmentId: 'e1',
		projectId: 'p1',
		settings: {
			health: { kind: 'exec', timeout: '5s' },
			replicas: 1,
			stopGrace: '1m0s',
			port: 5432,
			database,
		},
		liveSettings: null,
		createdAt: '2026-11-01T10:00:00Z',
	},
})

function api(role: string, database: object, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/projects`]: projects([DB, WEB, WORKER]),
		[`GET ${W}/services/d1`]: service(database),
		[`GET ${W}/environments/e1/variables`]: {
			body: {
				variables: [
					{ id: 'v1', name: 'POSTGRES_PASSWORD', serviceId: 'd1', secret: true, set: true, version: 1 },
					{
						id: 'v2',
						name: 'POSTGRES_USER',
						serviceId: 'd1',
						secret: false,
						set: true,
						value: 'app',
						version: 1,
					},
				],
			},
		},
		[`GET ${W}/services/a1/variables`]: {
			body: { variables: [{ name: 'DATABASE_URL', source: 'automatic', secret: true }] },
		},
		[`GET ${W}/services/a2/variables`]: { body: { variables: [] } },
		...extra,
	})
}

const PG = { engine: 'postgres', version: '17' }
const FORBIDDEN =
	"Only owners and admins can connect to this database from their computer. An admin can allow developers in the database's settings."

describe('databases list', () => {
	it('lists every database with its engine, project and environment', async () => {
		api('owner', PG)
		renderAt('/w/w1/databases')
		const row = (await screen.findByRole('link', { name: 'app-db' }, { timeout: 5000 })).closest(
			'tr',
		) as HTMLElement
		expect(within(row).getByText('PostgreSQL 17')).toBeInTheDocument()
		expect(within(row).getByText('Shop')).toBeInTheDocument()
		expect(within(row).getByText('production')).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'web' })).not.toBeInTheDocument()
	})

	it('shows an empty state, and no New database for developers', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: as('developer') },
			[`GET ${W}/projects`]: projects([WEB]),
		})
		renderAt('/w/w1/databases')
		expect(await screen.findByText('No databases yet')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'New database' })).not.toBeInTheDocument()
	})

	it('shows the failure with Try again', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: as('owner') },
			[`GET ${W}/projects`]: apiError(500, 'internal', 'The control server could not load projects.'),
		})
		renderAt('/w/w1/databases')
		expect(await screen.findByText('The control server could not load projects.')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
	})

	it('creates a database and opens it', async () => {
		const calls = api('owner', PG, {
			[`POST ${W}/environments/e1/databases`]: { status: 201, body: { id: 'd1' } },
		})
		const router = renderAt('/w/w1/databases')
		await userEvent.click(await screen.findByRole('button', { name: 'New database' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Name'), 'orders-db')
		await userEvent.click(within(dialog).getByRole('checkbox', { name: 'With pgvector' }))
		await userEvent.click(within(dialog).getByRole('button', { name: 'Create database' }))
		await screen.findByRole('heading', { name: 'app-db' })
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'orders-db',
			engine: 'postgres',
			version: '18',
			extensions: ['pgvector'],
		})
		expect(router.state.location.pathname).toBe('/w/w1/databases/d1')
	}, 20_000) // types, clicks and navigates: slow on a cold start
})

describe('database page', () => {
	it('developer cannot open tunnel unless allowed', async () => {
		api('developer', PG)
		renderAt('/w/w1/databases/d1')
		expect(await screen.findByText(FORBIDDEN)).toBeInTheDocument()
		expect(screen.queryByText('stackstead db connect app-db')).not.toBeInTheDocument()
	})

	it('developer sees the connect steps once allowed, without the password', async () => {
		api('developer', { ...PG, allowDeveloperTunnel: true })
		renderAt('/w/w1/databases/d1')
		expect(await screen.findByText('stackstead db connect app-db')).toBeInTheDocument()
		expect(screen.queryByText(FORBIDDEN)).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Reveal password' })).not.toBeInTheDocument()
		expect(
			screen.getAllByText('The password is shown only to people allowed to reveal it.').length,
		).toBeGreaterThan(0)
	})

	it('connect steps start with downloading the command from this control server', async () => {
		api('developer', { ...PG, allowDeveloperTunnel: true })
		renderAt('/w/w1/databases/d1')
		const mac = await screen.findByRole('link', { name: 'macOS (Apple silicon)' })
		expect(mac).toHaveAttribute('href', '/downloads/cli/darwin/arm64')
		expect(screen.getByRole('link', { name: 'Windows' })).toHaveAttribute(
			'href',
			'/downloads/cli/windows/amd64',
		)
		expect(screen.getByRole('link', { name: 'Linux (x86_64)' })).toHaveAttribute(
			'href',
			'/downloads/cli/linux/amd64',
		)
	})

	it('viewers cannot connect from their computer', async () => {
		api('viewer', { ...PG, allowDeveloperTunnel: true })
		renderAt('/w/w1/databases/d1')
		expect(
			await screen.findByText(
				'Viewers cannot connect to databases from their computer. A tunnel gives full access to the data.',
			),
		).toBeInTheDocument()
	})

	it('lists linked apps with the variable each gets, and links another', async () => {
		const calls = api('owner', PG, { [`POST ${W}/databases/d1/link`]: { body: { ok: true } } })
		renderAt('/w/w1/databases/d1')
		const linked = await screen.findByRole('region', { name: 'Linked apps' })
		const row = (await within(linked).findByText('web')).closest('tr') as HTMLElement
		expect(within(row).getByText('DATABASE_URL')).toBeInTheDocument()
		expect(within(linked).queryByText('worker')).not.toBeInTheDocument()
		await userEvent.click(within(linked).getByRole('button', { name: 'Link an app' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.click(within(dialog).getByRole('checkbox', { name: /worker/ }))
		await userEvent.click(within(dialog).getByRole('button', { name: 'Link' }))
		expect(calls.find((c) => c.path.endsWith('/link'))?.body).toEqual({ serviceIds: ['a2'] })
	})

	it('reveals the password for owners, and records it', async () => {
		const calls = api('owner', PG, { [`POST ${W}/variables/v1/reveal`]: { body: { value: 'Zq8secretpw' } } })
		renderAt('/w/w1/databases/d1')
		await userEvent.click((await screen.findAllByRole('button', { name: 'Reveal password' }))[0])
		expect((await screen.findAllByText(/Zq8secretpw/)).length).toBeGreaterThan(0)
		expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/v1/reveal'))).toBe(true)
	})

	it('admins allow developers to connect', async () => {
		const calls = api('admin', PG, { [`PUT ${W}/databases/d1/tunnel-access`]: { body: { ok: true } } })
		renderAt('/w/w1/databases/d1?tab=settings')
		await userEvent.click(await screen.findByRole('switch', { name: 'Allow developers to connect' }))
		await userEvent.click(await screen.findByRole('button', { name: 'Allow developers' }))
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ allow: true })
	})

	it('developers do not see the tunnel switch or the version change', async () => {
		api('developer', PG)
		renderAt('/w/w1/databases/d1?tab=settings')
		expect(await screen.findByText('Only owners can change the version.')).toBeInTheDocument()
		expect(screen.queryByRole('switch', { name: 'Allow developers to connect' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Change version' })).not.toBeInTheDocument()
	})

	it("shows the API's refusal of a major version change", async () => {
		const msg = 'Major version upgrades need a dump and restore; they come with backups in Phase 4.'
		api('owner', PG, { [`POST ${W}/databases/d1/upgrade`]: apiError(422, 'invalid', msg) })
		renderAt('/w/w1/databases/d1?tab=settings')
		await userEvent.click(await screen.findByRole('radio', { name: '18' }))
		await userEvent.click(screen.getByRole('button', { name: 'Change version' }))
		expect(await screen.findByText(msg)).toBeInTheDocument()
	})
})

describe('a database in the redesign', () => {
	it('has no tabs, and its version is a panel in Settings', async () => {
		api('owner', PG)
		renderAt('/w/w1/databases/d1/settings')
		expect(await screen.findByRole('heading', { name: 'Version' })).toBeInTheDocument()
		expect(screen.queryByRole('tablist')).not.toBeInTheDocument()
		expect(screen.getByRole('heading', { level: 1, name: /db/ })).toBeInTheDocument()
	})
})
