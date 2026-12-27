// A database is a part of its app (ruling 2026-11-24): its panel on the app's
// Overview (how to connect, the password only for admins and owners, the
// tunnel for whoever may open one), its Settings tab (version for owners,
// tunnel access for admins, linked parts), its snapshots on Backups, and no
// Databases list or pages.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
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
const MAP = {
	environment: { id: 'e1', name: 'production', serverId: 's1', serverName: 'web-01' },
	environments: [{ id: 'e1', name: 'production' }],
	parts: [
		{
			id: 'd1',
			name: 'app-db',
			kind: 'database',
			status: 'running',
			port: 5432,
			public: false,
			domains: [],
			memBytes: 0,
			limitBytes: 0,
			cpuPct: null,
			reaches: [],
		},
	],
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

/** web's link to app-db, deployed: the server's read names its variable (#115). */
const WEB_LINK = {
	serviceId: 'a1',
	name: 'web',
	variable: 'DATABASE_URL',
	plain: true,
	deployed: true,
	live: true,
	linkedAt: '2026-11-01T10:00:00Z',
}
/** worker's link, made since its last deploy. */
const WORKER_LINK = { ...WEB_LINK, serviceId: 'a2', name: 'worker', deployed: false, live: false }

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
		[`GET ${W}/databases/d1/links`]: { body: { links: [WEB_LINK] } },
		[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'web-01', status: 'online' }] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/projects/p1/map`]: { body: MAP },
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
		...extra,
	})
}

const PG = { engine: 'postgres', version: '17' }
const FORBIDDEN =
	"Only owners and admins can connect to this database from their computer. An admin can allow developers in the database's settings."
const SETTINGS = '/w1/apps/p1/settings'

/** Opens app-db's panel on the app's Overview, then How to connect. */
async function openConnect() {
	localStorage.setItem('stackstead.architecture.p1', 'map')
	renderAt('/w1/apps/p1')
	const map = await screen.findByRole('group', { name: /parts and what reaches what/ }, { timeout: 5000 })
	await userEvent.click(within(map).getByRole('button', { name: /^app-db/ }))
	// v10: the part chosen shows beside the map; Details opens all of it under them.
	await userEvent.click(screen.getByRole('button', { name: 'Details' }))
	const panel = screen.getByRole('region', { name: 'app-db' })
	await userEvent.click(within(panel).getByRole('button', { name: 'How to connect' }))
	return panel
}

describe('no Databases pages', () => {
	it('the old addresses are not found', async () => {
		api('owner', PG)
		renderAt('/w1/databases')
		expect(
			await screen.findByRole('heading', { name: 'This page is unavailable' }, { timeout: 5000 }),
		).toBeInTheDocument()
	})

	it("a database part's panel links to the app's tabs with the part chosen", async () => {
		api('owner', PG)
		localStorage.setItem('stackstead.architecture.p1', 'map')
		renderAt('/w1/apps/p1')
		const map = await screen.findByRole('group', { name: /parts and what reaches what/ }, { timeout: 5000 })
		await userEvent.click(within(map).getByRole('button', { name: /^app-db/ }))
		// v10: the part chosen shows beside the map; Details opens all of it under them.
		await userEvent.click(screen.getByRole('button', { name: 'Details' }))
		const panel = screen.getByRole('region', { name: 'app-db' })
		expect(within(panel).getByRole('link', { name: 'Settings' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?part=app-db',
		)
		expect(within(panel).getByRole('link', { name: 'Metrics' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/metrics?part=app-db',
		)
		expect(within(panel).getByRole('link', { name: 'Backups' })).toHaveAttribute(
			'href',
			'/w1/backups?app=p1&part=app-db',
		)
		for (const a of within(panel).getAllByRole('link'))
			expect(a.getAttribute('href')).not.toContain('/databases')
	})

	it('adding a database opens it as a part of its app', async () => {
		const calls = api('owner', PG, {
			[`POST ${W}/environments/e1/databases`]: { status: 201, body: { id: 'd1' } },
		})
		const router = renderAt(`${SETTINGS}?sec=parts`)
		// Add a part is one of the things to do at the top; a database is one of its choices.
		await userEvent.click(await screen.findByRole('button', { name: /^Add a part/ }, { timeout: 5000 }))
		await userEvent.click(
			await within(await screen.findByRole('dialog')).findByRole('button', { name: /^Database/ }),
		)
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Name'), 'orders-db')
		await userEvent.click(within(dialog).getByRole('checkbox', { name: 'With pgvector' }))
		await userEvent.click(within(dialog).getByRole('button', { name: 'Create database' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'orders-db',
			engine: 'postgres',
			version: '18',
			extensions: ['pgvector'],
		})
		await waitFor(() => expect(router.state.location.href).toBe('/w1/apps/p1/settings?part=app-db'))
	}, 20_000) // types, clicks and navigates: slow on a cold start

	it('adding a Valkey says how it differs from Redis and sends Valkey 9 with its settings (#864)', async () => {
		const calls = api('owner', PG, {
			[`POST ${W}/environments/e1/databases`]: { status: 201, body: { id: 'd1' } },
		})
		renderAt(`${SETTINGS}?sec=parts`)
		await userEvent.click(await screen.findByRole('button', { name: /^Add a part/ }, { timeout: 5000 }))
		await userEvent.click(
			await within(await screen.findByRole('dialog')).findByRole('button', { name: /^Database/ }),
		)
		const dialog = await screen.findByRole('dialog')
		const engines = within(dialog).getByRole('radiogroup', { name: 'Engine' })
		for (const sentence of [/Relational data/, /Redis Ltd's own/, /open-source fork of Redis/])
			expect(within(engines).getByText(sentence)).toBeInTheDocument()
		await userEvent.click(within(engines).getByRole('radio', { name: /Valkey/ }))
		expect(within(dialog).getByText('Valkey 9')).toBeInTheDocument()
		await userEvent.type(within(dialog).getByLabelText('Name'), 'cache')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Create database' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'cache',
			engine: 'valkey',
			version: '9',
			redis: { policy: 'noeviction', persistence: 'rdb' },
		})
	}, 20_000)

	it('adding a MariaDB offers its new lines, 12.3 first, and MySQL 8.4 (decision 0020)', async () => {
		const calls = api('owner', PG, {
			[`POST ${W}/environments/e1/databases`]: { status: 201, body: { id: 'd1' } },
		})
		renderAt(`${SETTINGS}?sec=parts`)
		await userEvent.click(await screen.findByRole('button', { name: /^Add a part/ }, { timeout: 5000 }))
		await userEvent.click(
			await within(await screen.findByRole('dialog')).findByRole('button', { name: /^Database/ }),
		)
		const dialog = await screen.findByRole('dialog')
		const engines = within(dialog).getByRole('radiogroup', { name: 'Engine' })
		await userEvent.click(within(engines).getByRole('radio', { name: /MySQL/ }))
		const mysql = within(dialog).getByRole('radiogroup', { name: 'MySQL version' })
		expect(
			within(mysql)
				.getAllByRole('radio')
				.map((r) => r.getAttribute('aria-label')),
		).toEqual(['8.4'])
		await userEvent.click(within(engines).getByRole('radio', { name: /MariaDB/ }))
		const lines = within(dialog).getByRole('radiogroup', { name: 'MariaDB version' })
		// 11.4 and 10.11 are for imports only.
		expect(
			within(lines)
				.getAllByRole('radio')
				.map((r) => r.getAttribute('aria-label')),
		).toEqual(['12.3', '11.8'])
		await userEvent.type(within(dialog).getByLabelText('Name'), 'shopdb')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Create database' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'shopdb',
			engine: 'mariadb',
			version: '12.3',
		})
	}, 20_000)

	it('adding a ClickHouse offers its long-term lines, 26.8 first, and says it needs 1 GB (#715)', async () => {
		const calls = api('owner', PG, {
			[`POST ${W}/environments/e1/databases`]: { status: 201, body: { id: 'd1' } },
		})
		renderAt(`${SETTINGS}?sec=parts`)
		await userEvent.click(await screen.findByRole('button', { name: /^Add a part/ }, { timeout: 5000 }))
		await userEvent.click(
			await within(await screen.findByRole('dialog')).findByRole('button', { name: /^Database/ }),
		)
		const dialog = await screen.findByRole('dialog')
		const engines = within(dialog).getByRole('radiogroup', { name: 'Engine' })
		expect(within(engines).getByText(/Needs 1 GB of memory at least/)).toBeInTheDocument()
		await userEvent.click(within(engines).getByRole('radio', { name: /ClickHouse/ }))
		const lines = within(dialog).getByRole('radiogroup', { name: 'ClickHouse version' })
		expect(
			within(lines)
				.getAllByRole('radio')
				.map((r) => r.getAttribute('aria-label')),
		).toEqual(['26.8', '26.3'])
		await userEvent.type(within(dialog).getByLabelText('Name'), 'events')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Create database' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'events',
			engine: 'clickhouse',
			version: '26.8',
		})
	}, 20_000)

	// #2509: turned off with one restart; what they wrote goes only when it is ticked.
	it.each([
		['on, keeping what they wrote', { off: false, bytes: 4.4 * 1024 ** 3 }, false],
		['on, deleting it too', { off: false, bytes: 4.4 * 1024 ** 3 }, true],
		['off, with old ones left', { off: true, bytes: 4.4 * 1024 ** 3 }, true],
	])('a ClickHouse’s heavy logs: %s', async (_, state, deleteOld) => {
		const ch = { engine: 'clickhouse', version: '26.8' }
		const made = service(ch).body as { settings: object }
		const calls = api('owner', ch, {
			[`GET ${W}/services/d1`]: { body: { ...made, liveSettings: made.settings } },
			[`GET ${W}/databases/d1/own-logs`]: { body: state },
			[`POST ${W}/databases/d1/own-logs/off`]: { body: { deploymentId: 'x' } },
		})
		renderAt(`${SETTINGS}?part=app-db`)
		await userEvent.click(
			await screen.findByRole(
				'button',
				{ name: state.off ? 'Delete them…' : 'Turn them off…' },
				{ timeout: 5000 },
			),
		)
		const dialog = within(await screen.findByRole('alertdialog'))
		if (!state.off) {
			const box = dialog.getByRole('checkbox', { name: /Also delete what they wrote \(4\.4 GB\)/ })
			expect(box).not.toBeChecked()
			if (deleteOld) await userEvent.click(box)
		}
		await userEvent.click(
			dialog.getByRole('button', { name: state.off ? 'Delete them' : 'Back up and restart' }),
		)
		await waitFor(() =>
			expect(calls.filter((c) => c.method === 'POST').map((c) => c.body)).toEqual([{ deleteOld }]),
		)
	})

	it('developers add a part, but a database is only for owners and admins', async () => {
		api('developer', PG)
		renderAt(`${SETTINGS}?sec=parts`)
		await userEvent.click(await screen.findByRole('button', { name: /^Add a part/ }, { timeout: 5000 }))
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).queryByRole('button', { name: /^Database/ })).not.toBeInTheDocument()
	})
})

describe("how to connect, in the part's panel", () => {
	it('developer cannot open tunnel unless allowed', async () => {
		api('developer', PG)
		await openConnect()
		expect(await screen.findByText(FORBIDDEN)).toBeInTheDocument()
		expect(screen.queryByText('stackstead db connect app-db')).not.toBeInTheDocument()
	})

	it('developer sees the connect steps once allowed, without the password', async () => {
		api('developer', { ...PG, allowDeveloperTunnel: true })
		await openConnect()
		expect(await screen.findByText('stackstead db connect app-db')).toBeInTheDocument()
		expect(screen.queryByText(FORBIDDEN)).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Reveal password' })).not.toBeInTheDocument()
		expect(
			screen.getAllByText('The password is shown only to people allowed to reveal it.').length,
		).toBeGreaterThan(0)
	})

	it('connect steps start with installing the command from this control server (#116)', async () => {
		api('developer', { ...PG, allowDeveloperTunnel: true })
		await openConnect()
		expect(
			await screen.findByText(`curl -fsSL ${window.location.origin}/install-cli.sh | sh`),
		).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Windows' })).toHaveAttribute(
			'href',
			'/downloads/cli/windows/amd64',
		)
	})

	it("the command uses the public address the server gives, not the browser's host (#1494)", async () => {
		api(
			'developer',
			{ ...PG, allowDeveloperTunnel: true },
			{
				[`GET ${W}/databases/d1/tunnel-check`]: {
					body: { allowed: true, open: 0, max: 4, publicUrl: 'https://stack.example.com/' },
				},
			},
		)
		await openConnect()
		expect(
			await screen.findByText('curl -fsSL https://stack.example.com/install-cli.sh | sh'),
		).toBeInTheDocument()
		expect(
			screen.getByText('stackstead login --url https://stack.example.com --token ss_p_...'),
		).toBeInTheDocument()
	})

	it("says the server's reason when the person may not open another tunnel, and lists the open ones (#116)", async () => {
		const full = 'You already have 4 database tunnels open. Close one first.'
		const calls = api('owner', PG, {
			[`GET ${W}/databases/d1/tunnel-check`]: { body: { allowed: false, reason: full, open: 4, max: 4 } },
			[`GET ${W}/databases/d1/tunnels`]: {
				body: {
					all: true,
					tunnels: [
						{ id: 7, by: 'ada@example.com', from: '203.0.113.9', openedAt: new Date().toISOString() },
					],
				},
			},
		})
		await openConnect()
		expect(await screen.findByText(full)).toBeInTheDocument()
		expect(await screen.findByText(/ada@example\.com, from 203\.0\.113\.9, opened/)).toBeInTheDocument()
		expect(screen.getByText('Open tunnels')).toBeInTheDocument()
		// Only reads: the tunnel itself is never opened from the dashboard.
		expect(calls.some((c) => c.path.endsWith('/tunnel'))).toBe(false)
	})

	it('a developer the check refuses sees its words, not the steps', async () => {
		api(
			'developer',
			{ ...PG, allowDeveloperTunnel: false },
			{
				[`GET ${W}/databases/d1/tunnel-check`]: {
					body: { allowed: false, reason: FORBIDDEN, open: 0, max: 4 },
				},
			},
		)
		await openConnect()
		expect(await screen.findByText(FORBIDDEN)).toBeInTheDocument()
		expect(screen.queryByText('stackstead db connect app-db')).not.toBeInTheDocument()
	})

	it('viewers cannot connect from their computer, nor reveal the password', async () => {
		api('viewer', { ...PG, allowDeveloperTunnel: true })
		await openConnect()
		expect(
			await screen.findByText(
				'Viewers cannot connect to databases from their computer. A tunnel gives full access to the data.',
			),
		).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Reveal password' })).not.toBeInTheDocument()
	})

	it('reveals the password for owners, and records it', async () => {
		const calls = api('owner', PG, { [`POST ${W}/variables/v1/reveal`]: { body: { value: 'Zq8secretpw' } } })
		await openConnect()
		await userEvent.click((await screen.findAllByRole('button', { name: 'Reveal password' }))[0])
		expect((await screen.findAllByText(/Zq8secretpw/)).length).toBeGreaterThan(0)
		expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/v1/reveal'))).toBe(true)
	})

	it('admins can reveal it too; developers cannot', async () => {
		api('admin', PG)
		await openConnect()
		expect((await screen.findAllByRole('button', { name: 'Reveal password' })).length).toBeGreaterThan(0)
	})
})

describe("a database part's Settings", () => {
	it('lists linked parts with the variable each gets, and links another', async () => {
		const calls = api('owner', PG, { [`POST ${W}/databases/d1/link`]: { body: { ok: true } } })
		renderAt(`${SETTINGS}?part=app-db&sec=users`)
		const linked = await screen.findByRole('region', { name: 'Who can use it' }, { timeout: 5000 })
		// #837: one line per part, linked or not, with the variable it gets.
		const web = await within(linked).findByRole('combobox', { name: 'web: app-db' })
		expect(web).toHaveTextContent('Gets DATABASE_URL')
		const worker = within(linked).getByRole('combobox', { name: 'worker: app-db' })
		expect(worker).toHaveTextContent('Not linked')
		expect(within(linked).getByText('Not linked: it cannot reach app-db')).toBeInTheDocument()
		await userEvent.click(worker)
		await userEvent.click(await screen.findByRole('option', { name: 'Gets DATABASE_URL' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/link'))?.body).toEqual({ serviceIds: ['a2'] }),
		)
	})

	it("a MariaDB part's worker takes web's database, after confirming (#2010)", async () => {
		const both = {
			...MAP,
			parts: [
				...MAP.parts,
				{ ...MAP.parts[0], id: 'a2', name: 'worker', kind: 'app', role: 'worker', reaches: ['d1'] },
			],
		}
		const calls = api(
			'owner',
			{ engine: 'mariadb', version: '11.8' },
			{
				[`GET ${W}/projects/p1/map?env=e1`]: { body: both },
				[`GET ${W}/databases/d1/links`]: {
					body: {
						links: [
							{ ...WEB_LINK, databases: ['shop_web'] },
							{ ...WORKER_LINK, deployed: true, live: true, databases: ['shop_worker'] },
						],
					},
				},
				[`POST ${W}/databases/d1/users/a2/share`]: { body: { ok: true, databases: ['shop_web'] } },
			},
		)
		renderAt(`${SETTINGS}?part=app-db&sec=users`)
		const linked = await screen.findByRole('region', { name: 'Who can use it' }, { timeout: 5000 })
		expect(
			await within(linked).findByText('Signs in as its own user, on its own database shop_worker'),
		).toBeInTheDocument()
		await userEvent.click(within(linked).getByRole('combobox', { name: 'worker: app-db' }))
		await userEvent.click(await screen.findByRole('option', { name: "Use web's database" }))
		// Nothing is sent before the question is answered.
		expect(calls.some((c) => c.path.endsWith('/share'))).toBe(false)
		const ask = await screen.findByRole('alertdialog')
		expect(ask).toHaveTextContent('shop_web')
		await userEvent.click(within(ask).getByRole('button', { name: 'Use it' }))
		await waitFor(() => expect(calls.find((c) => c.path.endsWith('/share'))?.body).toEqual({ from: 'a1' }))
	})

	it('shows a link made but not deployed yet at once, with Undo', async () => {
		// The link is made; the part has not deployed since.
		const staged = {
			...MAP,
			parts: [
				...MAP.parts,
				{ ...MAP.parts[0], id: 'a2', name: 'worker', kind: 'app', role: 'worker', reaches: ['d1'] },
			],
		}
		const calls = api('owner', PG, {
			[`GET ${W}/projects/p1/map?env=e1`]: { body: staged },
			[`POST ${W}/databases/d1/link`]: { body: { ok: true } },
			[`GET ${W}/databases/d1/links`]: { body: { links: [WEB_LINK, WORKER_LINK] } },
		})
		renderAt(`${SETTINGS}?part=app-db&sec=users`)
		const linked = await screen.findByRole('region', { name: 'Who can use it' }, { timeout: 5000 })
		expect(await within(linked).findByText('Gets DATABASE_URL at its next deploy')).toBeInTheDocument()
		// Not linked before a deploy takes it back at once, with no question.
		await userEvent.click(within(linked).getByRole('combobox', { name: 'worker: app-db' }))
		await userEvent.click(await screen.findByRole('option', { name: 'Not linked' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/link'))?.body).toEqual({ serviceIds: ['a2'], unlink: true }),
		)
		expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
	})

	it('says so when Undo of a link not deployed yet fails', async () => {
		const staged = {
			...MAP,
			parts: [
				...MAP.parts,
				{ ...MAP.parts[0], id: 'a2', name: 'worker', kind: 'app', role: 'worker', reaches: ['d1'] },
			],
		}
		const err = vi.spyOn(toast, 'error')
		api('owner', PG, {
			[`GET ${W}/projects/p1/map?env=e1`]: { body: staged },
			[`POST ${W}/databases/d1/link`]: apiError(500, 'internal', 'The server could not save it.'),
			[`GET ${W}/databases/d1/links`]: { body: { links: [WEB_LINK, WORKER_LINK] } },
		})
		renderAt(`${SETTINGS}?part=app-db&sec=users`)
		const linked = await screen.findByRole('region', { name: 'Who can use it' }, { timeout: 5000 })
		await userEvent.click(await within(linked).findByRole('combobox', { name: 'worker: app-db' }))
		await userEvent.click(await screen.findByRole('option', { name: 'Not linked' }))
		await waitFor(() =>
			expect(err).toHaveBeenCalledWith(
				expect.stringMatching(/Could not take back the link to worker\. It is still linked/),
			),
		)
	})

	it('admins allow developers to connect, after confirming', async () => {
		const calls = api('admin', PG, { [`PUT ${W}/databases/d1/tunnel-access`]: { body: { ok: true } } })
		renderAt(`${SETTINGS}?part=app-db&sec=users`)
		await userEvent.click(
			await screen.findByRole('switch', { name: 'Allow developers to connect' }, { timeout: 5000 }),
		)
		expect(calls.some((c) => c.method === 'PUT')).toBe(false)
		await userEvent.click(await screen.findByRole('button', { name: 'Allow developers' }))
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ allow: true })
	})

	it('admins turn pgvector on after confirming; developers only read it (#1453)', async () => {
		const calls = api('admin', PG, { [`POST ${W}/databases/d1/pgvector`]: { body: { deploymentId: 'x1' } } })
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		await userEvent.click(await screen.findByRole('button', { name: 'Turn on' }, { timeout: 5000 }))
		expect(calls.some((c) => c.path.endsWith('/pgvector'))).toBe(false)
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText(/It can’t be turned off after/)).toBeInTheDocument()
		// #1494 item 5: pgvector's image follows its own minor of the major, so the minor can move.
		expect(within(dialog).getByText(/minor version of PostgreSQL 17 can change too/)).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Turn on' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/pgvector'))).toBe(true),
		)
	})

	it('developers see pgvector Off, without Turn on', async () => {
		api('developer', PG)
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(await screen.findByText('PostgreSQL 17', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Turn on' })).not.toBeInTheDocument()
	})

	it('pgvector on shows On, with nothing to turn off', async () => {
		api('owner', { ...PG, extensions: ['pgvector'] })
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(await screen.findByText('PostgreSQL 17 with pgvector', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Turn on' })).not.toBeInTheDocument()
	})

	it('developers do not see the version change', async () => {
		api('developer', PG)
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(await screen.findByText('PostgreSQL 17', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Try on a copy' })).not.toBeInTheDocument()
	})

	it('developers read who may connect, without the switch', async () => {
		api('developer', PG)
		renderAt(`${SETTINGS}?part=app-db&sec=users`)
		expect(await screen.findByText('Only owners and admins', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.queryByRole('switch', { name: 'Allow developers to connect' })).not.toBeInTheDocument()
	})

	it('admins cannot change the version; only owners can', async () => {
		api('admin', PG)
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(await screen.findByText('PostgreSQL 17', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Try on a copy' })).not.toBeInTheDocument()
	})

	it("shows the API's refusal of a major version change", async () => {
		const msg =
			'app-db has not started yet, so it has nothing to move. Change its version in its settings instead.'
		api('owner', PG, { [`POST ${W}/databases/d1/upgrade`]: apiError(422, 'invalid', msg) })
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		await userEvent.click(await screen.findByRole('radio', { name: '18' }, { timeout: 5000 }))
		await userEvent.click(screen.getByRole('button', { name: 'Try on a copy' }))
		expect(await screen.findByText(msg)).toBeInTheDocument()
	})

	it('tries a new major version on a copy, and shows how the try went', async () => {
		let asked: unknown
		api('owner', PG, {
			[`POST ${W}/databases/d1/upgrade`]: (b) => {
				asked = b
				return { status: 202, body: { trying: true, from: '17', to: '18' } }
			},
			[`GET ${W}/services/d1/upgrade`]: {
				body: {
					run: {
						id: 'r1',
						kind: 'rehearsal',
						from: '17',
						to: '18',
						state: 'failed',
						rowsMatch: false,
						queriesMatch: true,
						tables: 2,
						took: 120000,
						differences: ['table tasks has 2999 rows after the move, 3000 before'],
						reason: '',
						startedAt: '2026-11-26T10:00:00Z',
						endedAt: '2026-11-26T10:03:00Z',
					},
				},
			},
		})
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(
			await screen.findByText(
				'PostgreSQL 18 tried on a copy did not match: table tasks has 2999 rows after the move, 3000 before. Nothing live changed.',
				{},
				{ timeout: 5000 },
			),
		).toBeInTheDocument()
		await userEvent.click(screen.getByRole('radio', { name: '18' }))
		await userEvent.click(screen.getByRole('button', { name: 'Try on a copy' }))
		await waitFor(() => expect(asked).toEqual({ version: '18' }))
	})

	it('moves MariaDB only up to a newer line, tried on a copy first (#96)', async () => {
		let asked: unknown
		api(
			'owner',
			{ engine: 'mariadb', version: '11.4' },
			{
				[`POST ${W}/databases/d1/upgrade`]: (b) => {
					asked = b
					return { status: 202, body: { trying: true, from: '11.4', to: '12.3' } }
				},
				[`GET ${W}/services/d1/upgrade`]: {
					body: {
						run: {
							id: 'r1',
							kind: 'rehearsal',
							from: '11.4',
							to: '12.3',
							state: 'passed',
							rowsMatch: true,
							queriesMatch: true,
							tables: 9,
							took: 60000,
							differences: [],
							reason: '',
							startedAt: '2026-12-07T08:00:00Z',
							endedAt: '2026-12-07T08:01:00Z',
							keptUntil: null,
							wentBackAt: null,
							canGoBack: false,
						},
					},
				},
			},
		)
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(
			await screen.findByText(
				'MariaDB 12.3 tried on a copy: the same rows in all 9 tables and the same answers. The move took about a minute.',
				{},
				{ timeout: 5000 },
			),
		).toBeInTheDocument()
		const lines = screen.getByRole('radiogroup', { name: 'Line' })
		// Never down: 10.11 is not offered to an 11.4.
		expect(
			within(lines)
				.getAllByRole('radio')
				.map((r) => r.getAttribute('aria-label')),
		).toEqual(['12.3', '11.8', '11.4'])
		await userEvent.click(within(lines).getByRole('radio', { name: '12.3' }))
		await userEvent.click(screen.getByRole('button', { name: 'Try on a copy' }))
		await waitFor(() => expect(asked).toEqual({ version: '12.3' }))
		await userEvent.click(screen.getByRole('button', { name: 'Upgrade now' }))
		expect(await screen.findByText('Upgrade app-db to MariaDB 12.3?')).toBeInTheDocument()
	})

	it('MySQL has no line to move to', async () => {
		api('owner', { engine: 'mysql', version: '8.4' })
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(await screen.findByText('MySQL 8.4', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Try on a copy' })).not.toBeInTheDocument()
	})

	const RUN = {
		id: 'r1',
		kind: 'rehearsal',
		from: '17',
		to: '18',
		state: 'passed',
		rowsMatch: true,
		queriesMatch: true,
		tables: 12,
		took: 180000,
		differences: [],
		reason: '',
		startedAt: '2026-11-26T10:00:00Z',
		endedAt: '2026-11-26T10:03:00Z',
		keptUntil: null,
		wentBackAt: null,
		canGoBack: false,
	}

	it('a passed try says when the copy lost its tables owners (#1268)', async () => {
		const why =
			"Restored without the app's own owners: the dump's table owners could not be read (it was empty). Its own database user may not reach these tables."
		api('owner', PG, { [`GET ${W}/services/d1/upgrade`]: { body: { run: { ...RUN, reason: why } } } })
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(
			await screen.findByText(
				`PostgreSQL 18 tried on a copy: the same rows in all 12 tables and the same answers. The move took about 3 minutes. ${why}`,
				{},
				{ timeout: 5000 },
			),
		).toBeInTheDocument()
	})

	it('opens Upgrade now after a passed try, confirmed, for owners only', async () => {
		let asked: unknown
		api('owner', PG, {
			[`GET ${W}/services/d1/upgrade`]: { body: { run: RUN } },
			[`POST ${W}/databases/d1/upgrade/run`]: (b) => {
				asked = b
				return { status: 202, body: { upgrading: true, minutes: 6 } }
			},
		})
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(
			await screen.findByText(
				'PostgreSQL 18 tried on a copy: the same rows in all 12 tables and the same answers. The move took about 3 minutes.',
				{},
				{ timeout: 5000 },
			),
		).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Upgrade now' }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText(/stop while it moves, for about 6 minutes/)).toBeInTheDocument()
		expect(within(dialog).getByText(/old data is kept for 7 days/)).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Upgrade now' }))
		await waitFor(() => expect(asked).toEqual({ version: '18' }))
	})

	it('admins see how a try went, without Upgrade now', async () => {
		api('admin', PG, { [`GET ${W}/services/d1/upgrade`]: { body: { run: RUN } } })
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(
			await screen.findByText(/PostgreSQL 18 tried on a copy/, {}, { timeout: 5000 }),
		).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Upgrade now' })).not.toBeInTheDocument()
	})

	it('says when an upgrade is under way', async () => {
		api('owner', PG, {
			[`GET ${W}/services/d1/upgrade`]: {
				body: { run: { ...RUN, kind: 'upgrade', state: 'running', took: 360000, endedAt: null } },
			},
		})
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(
			await screen.findByText(
				'Upgrading its database to PostgreSQL 18: back in about 6 minutes.',
				{},
				{ timeout: 5000 },
			),
		).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Try on a copy' })).toBeDisabled()
	})

	it('goes back within 7 days, warning that writes since are lost', async () => {
		let went = false
		api(
			'owner',
			{ engine: 'postgres', version: '18' },
			{
				[`GET ${W}/services/d1/upgrade`]: {
					body: { run: { ...RUN, kind: 'upgrade', keptUntil: '2026-12-03T10:03:00Z', canGoBack: true } },
				},
				[`POST ${W}/databases/d1/upgrade/back`]: () => {
					went = true
					return { status: 202, body: { goingBack: true, to: '17' } }
				},
			},
		)
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(
			await screen.findByText(
				/Upgraded from PostgreSQL 17. The old data is kept until/,
				{},
				{ timeout: 5000 },
			),
		).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Go back to 17' }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText(/Anything written since is lost/)).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Go back' }))
		await waitFor(() => expect(went).toBe(true))
	})

	it('asks with the server’s words before a lower Redis limit deletes keys, and sends the yes (#116 review)', async () => {
		const words =
			'app-db holds 500 MB now. Under a 64 MB limit it deletes keys (allkeys-lru) until it fits: about 436 MB goes, and only a backup brings it back.'
		const sent: unknown[] = []
		api(
			'owner',
			{
				engine: 'redis',
				version: '8',
				redis: { maxmemoryBytes: 512 << 20, policy: 'allkeys-lru', persistence: 'rdb' },
			},
			{
				[`PUT ${W}/databases/d1/redis`]: (b) => {
					sent.push(b)
					return (b as { confirm?: boolean }).confirm
						? { body: { deploymentId: 'x1' } }
						: apiError(422, 'invalid', `${words} Confirm to apply.`)
				},
			},
		)
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		await userEvent.click(
			await screen.findByRole('combobox', { name: 'app-db: Redis memory limit' }, { timeout: 5000 }),
		)
		await userEvent.click(await screen.findByRole('option', { name: '64 MB' }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText(words)).toBeInTheDocument()
		expect(sent).toEqual([{ maxmemoryBytes: 64 << 20 }])
		await userEvent.click(within(dialog).getByRole('button', { name: 'Apply' }))
		await waitFor(() =>
			expect(sent).toEqual([{ maxmemoryBytes: 64 << 20 }, { maxmemoryBytes: 64 << 20, confirm: true }]),
		)
	})

	it('shows Redis settings for a Redis part, and no version change', async () => {
		api('owner', { engine: 'redis', version: '8', redis: { policy: 'allkeys-lru', persistence: 'aof' } })
		renderAt(`${SETTINGS}?part=app-db&sec=engine`)
		expect(await screen.findByText('allkeys-lru', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.getByText('Every write (aof)')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Try on a copy' })).not.toBeInTheDocument()
	})
})
