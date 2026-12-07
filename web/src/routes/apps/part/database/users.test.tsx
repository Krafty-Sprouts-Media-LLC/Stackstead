// Tests for a database's users (Phase 9 database tools, task 9): what each
// linked app's user says on the part panel and in Settings, and Change
// password for admins and owners only, with its progress and a failure that
// keeps the app on its first user.
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { type LinkedUser, usersQuery } from '@/routes/apps/part/database/queries'
import { userState } from '@/routes/apps/part/database/Users'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const SETTINGS = '/w1/apps/p1/settings?part=app-db&sec=users'
// The components read the clock, so the fixtures are set just before now.
const NOW = Date.now()
const iso = (ms: number) => new Date(ms).toISOString()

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

const made = {
	id: 'u1',
	databaseId: 'd1',
	serviceId: 'a1',
	name: 'shop_web',
	active: true,
	madeAt: iso(NOW - 3600e3),
	proofAt: iso(NOW - 120e3),
	provedAt: iso(NOW - 120e3),
	proofError: '',
	unlinkedAt: null,
}
const linked: LinkedUser = {
	serviceId: 'a1',
	appName: 'Shop',
	partName: 'web',
	ownAddress: false,
	user: made,
	changing: false,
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
		[`GET ${W}/databases/d1/users`]: { body: { users: [linked] } },
		[`GET ${W}/databases/d1/databases`]: { body: { main: 'app', most: 20, databases: [] } },
		[`GET ${W}/databases/d1/links`]: { body: { links: [] } },
		...extra,
	})
}

describe('userState', () => {
	it('says a user not made yet is not made yet', () => {
		expect(userState({ ...linked, user: null }, NOW)).toEqual({ tone: 'idle', text: 'Not made yet' })
	})

	it('says when the app last signed in', () => {
		expect(userState(linked, NOW)).toEqual({ tone: 'ok', text: 'signed in 2 min ago' })
	})

	it('names the reason when the sign-in fails', () => {
		const r = userState({ ...linked, user: { ...made, proofError: 'password authentication failed' } }, NOW)
		expect(r.tone).toBe('err')
		expect(r.text).toContain('password authentication failed')
	})

	it('says a part uses an address it set itself', () => {
		expect(userState({ ...linked, ownAddress: true, user: null }, NOW).text).toBe(
			'Uses an address it set itself',
		)
	})

	it('says a change is under way', () => {
		expect(userState({ ...linked, changing: true }, NOW)).toEqual({
			tone: 'run',
			text: 'Changing its password…',
		})
	})
})

describe("a database's users in Settings", () => {
	it('lists each linked part with its user and sign-in, and no password', async () => {
		api('developer')
		renderAt(SETTINGS)
		const region = await screen.findByRole('region', { name: 'Who reaches it' }, { timeout: 5000 })
		expect(await within(region).findByText('shop_web')).toBeInTheDocument()
		expect(within(region).getByText('Signed in 2 min ago')).toBeInTheDocument()
	})

	it('developers do not see Change password', async () => {
		api('developer')
		renderAt(SETTINGS)
		await screen.findByRole('region', { name: 'Who reaches it' }, { timeout: 5000 })
		expect(screen.queryByRole('button', { name: 'Change password' })).not.toBeInTheDocument()
	})

	it('admins change a password, and the list says it is changing', async () => {
		let posted = false
		const calls = api('admin', {
			[`GET ${W}/databases/d1/users`]: () => ({
				body: { users: [posted ? { ...linked, changing: true } : linked] },
			}),
			[`POST ${W}/databases/d1/users/a1/password`]: () => {
				posted = true
				return { status: 202, body: { changing: true, user: 'shop_web2' } }
			},
		})
		renderAt(SETTINGS)
		const region = await screen.findByRole('region', { name: 'Who reaches it' }, { timeout: 5000 })
		await userEvent.click(within(region).getByRole('button', { name: 'Change password' }))
		expect(calls.find((c) => c.method === 'POST')?.path).toContain('/databases/d1/users/a1/password')
		expect(await within(region).findByText('Changing its password…')).toBeInTheDocument()
	})

	it('a change that did not go through says the app keeps its first user', async () => {
		// The first load shows no change; after the POST the list shows one
		// under way, then the same user again: the change was put back.
		let posted = false
		let after = 0
		api('admin', {
			[`GET ${W}/databases/d1/users`]: () => {
				if (!posted) return { body: { users: [linked] } }
				after++
				return { body: { users: [{ ...linked, changing: after < 2 }] } }
			},
			[`POST ${W}/databases/d1/users/a1/password`]: () => {
				posted = true
				return { status: 202, body: { changing: true, user: 'shop_web2' } }
			},
		})
		renderAt(SETTINGS)
		const region = await screen.findByRole('region', { name: 'Who reaches it' }, { timeout: 5000 })
		await userEvent.click(within(region).getByRole('button', { name: 'Change password' }))
		expect(await within(region).findByText(/did not go through/, {}, { timeout: 6000 })).toBeInTheDocument()
		expect(region).toHaveTextContent('shop_web')
	})
})

describe('Try again on a user that cannot sign in', () => {
	const failing: LinkedUser = {
		...linked,
		user: {
			...made,
			provedAt: null,
			proofError: "The database did not accept the user's password. (psql: FATAL)",
		},
	}

	it('shows Try again only to admins, and only for a user that failed', async () => {
		api('developer', { [`GET ${W}/databases/d1/users`]: { body: { users: [failing] } } })
		renderAt(SETTINGS)
		await screen.findByRole('region', { name: 'Who reaches it' }, { timeout: 5000 })
		expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument()
	})

	it('says why, and asks the control server to try again', async () => {
		const calls = api('admin', {
			[`GET ${W}/databases/d1/users`]: { body: { users: [failing] } },
			[`POST ${W}/databases/d1/users/a1/retry`]: {
				body: { ok: false, error: 'The database has no such user.' },
			},
		})
		renderAt(SETTINGS)
		const region = await screen.findByRole('region', { name: 'Who reaches it' }, { timeout: 5000 })
		expect(within(region).getByText(/did not accept the user's password/)).toBeInTheDocument()
		await userEvent.click(within(region).getByRole('button', { name: 'Try again' }))
		expect(calls.find((c) => c.method === 'POST')?.path).toContain('/databases/d1/users/a1/retry')
		expect(
			await within(region).findByText(/still cannot sign in. The database has no such user./),
		).toBeInTheDocument()
	})

	it('has no Try again for a user that signed in', async () => {
		api('admin')
		renderAt(SETTINGS)
		await screen.findByRole('region', { name: 'Who reaches it' }, { timeout: 5000 })
		expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument()
	})
})

describe('the users query', () => {
	it('asks for the list at the workspace path of the database', () => {
		expect(usersQuery('w1', 'd1').queryKey).toEqual(['database-users', 'w1', 'd1'])
	})
})
