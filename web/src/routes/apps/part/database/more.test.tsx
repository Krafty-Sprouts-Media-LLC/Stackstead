// #733: a PostgreSQL part's other databases in its Settings, under Who
// reaches it: each its own address, Add a database for admins and owners,
// and linking a part to one for developers.
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const LIST = {
	main: 'app',
	most: 20,
	databases: [{ name: 'shop', variable: 'DATABASE_URL_SHOP', parts: [{ id: 'a1', name: 'web' }] }],
}

const W = '/api/v1/workspaces/w1'
const SETTINGS = '/w1/apps/p1/settings?part=app-db&sec=users'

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

const projects = {
	body: {
		projects: [
			{
				id: 'p1',
				name: 'Shop',
				createdAt: '2026-11-01T10:00:00Z',
				environments: [
					{
						id: 'e1',
						name: 'production',
						serverId: 's1',
						serverName: 'web-01',
						services: [DB, WEB, WORKER],
					},
				],
			},
		],
	},
}

function api(role: string, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/projects`]: projects,
		[`GET ${W}/services/d1`]: {
			body: {
				...DB,
				environmentId: 'e1',
				projectId: 'p1',
				settings: { port: 5432, database: { engine: 'postgres', version: '17' } },
				liveSettings: null,
				createdAt: '2026-11-01T10:00:00Z',
			},
		},
		[`GET ${W}/environments/e1/variables`]: {
			body: {
				variables: [
					{ id: 'v1', name: 'POSTGRES_PASSWORD', serviceId: 'd1', secret: true, set: true, version: 1 },
				],
			},
		},
		[`GET ${W}/services/a1/variables`]: { body: { variables: [] } },
		[`GET ${W}/services/a2/variables`]: { body: { variables: [] } },
		[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'web-01', status: 'online' }] } },
		[`GET ${W}/projects/p1/map`]: {
			body: { environment: { id: 'e1', name: 'production' }, environments: [], parts: [] },
		},
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
		[`GET ${W}/databases/d1/users`]: { body: { users: [] } },
		[`GET ${W}/databases/d1/databases`]: { body: LIST },
		...extra,
	})
}

describe("a PostgreSQL part's databases", () => {
	it('lists its main database and each other one with its address and parts', async () => {
		api('developer')
		renderAt(SETTINGS)
		const region = await screen.findByRole('region', { name: 'Databases in it' }, { timeout: 5000 })
		expect(within(region).getByText('app')).toBeInTheDocument()
		expect(within(region).getByText('shop')).toBeInTheDocument()
		expect(within(region).getByText('DATABASE_URL_SHOP')).toBeInTheDocument()
		expect(within(region).getByText('web')).toBeInTheDocument()
		expect(within(region).queryByRole('button', { name: 'Add a database' })).not.toBeInTheDocument()
	})

	it('admins add a database', async () => {
		const calls = api('admin', {
			[`POST ${W}/databases/d1/databases`]: { body: { started: false, name: 'blog' } },
		})
		renderAt(SETTINGS)
		const region = await screen.findByRole('region', { name: 'Databases in it' }, { timeout: 5000 })
		await userEvent.click(within(region).getByRole('button', { name: 'Add a database' }))
		await userEvent.type(await screen.findByLabelText('Name'), 'blog')
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
		const post = calls.find((c) => c.method === 'POST')
		expect(post?.path).toBe(`${W}/databases/d1/databases`)
		expect(post?.body).toEqual({ name: 'blog' })
	})

	it('developers link a part to one of them', async () => {
		const calls = api('developer', {
			[`POST ${W}/databases/d1/link`]: { body: { ok: true } },
		})
		renderAt(SETTINGS)
		const region = await screen.findByRole('region', { name: 'Databases in it' }, { timeout: 5000 })
		await userEvent.click(within(region).getByRole('button', { name: 'Link a part to shop' }))
		await userEvent.click(await screen.findByRole('checkbox', { name: 'worker' }))
		await userEvent.click(screen.getByRole('button', { name: 'Link' }))
		const post = calls.find((c) => c.method === 'POST')
		expect(post?.body).toEqual({ serviceIds: ['a2'], database: 'shop' })
	})
})
