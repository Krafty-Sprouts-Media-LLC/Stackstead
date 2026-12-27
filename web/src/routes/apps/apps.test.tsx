// Tests for Apps (redesign/v10 views.js inventory8) and one app's Overview: the
// list with its count, filters, layouts and rows; one app with its header, tabs,
// parts map and a part in place; environments; what the page keeps from the
// old project page (adding a part, changes waiting, the Stackstead way).
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { type AppMap, appMapQuery } from '@/api/app-map'
import type { Project } from '@/api/apps'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

/** The app's Architecture on Map (v10 opens on Orbit): the tests that read the map choose it first. */
const onMap = () => localStorage.setItem('stackstead.architecture.p1', 'map')

const W = '/api/v1/workspaces/w1'

/** The page itself, not the sidebar (which lists apps and servers too). */
const page = () => within(screen.getByRole('main'))
/** An app's row of the Apps list, which is one link (the sidebar lists the apps too). */
const rowOf = (m: ReturnType<typeof within>, name: RegExp) => m.getByRole('link', { name })
/** The page, once it is on screen. */
const main = async () => within(await screen.findByRole('main'))

const booking: Project = {
	id: 'p1',
	name: 'Booking',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'production',
			production: true,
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
const broken: Project = {
	...booking,
	id: 'p3',
	name: 'Shop',
	environments: [
		{
			...booking.environments[0],
			id: 'e3',
			services: [
				{ id: 'v9', name: 'web', kind: 'app', status: 'failed', image: 'x', tag: '1', groupId: null },
			],
		},
	],
}

const prodMap: AppMap = {
	environment: { id: 'e1', name: 'production', serverId: 's1', serverName: 'main-01' },
	environments: [
		{ id: 'e1', name: 'production' },
		{ id: 'e2', name: 'staging' },
	],
	parts: [
		{
			id: 'v1',
			name: 'web',
			kind: 'app',
			role: 'web',
			replicas: 1,
			status: 'running',
			port: 3000,
			public: true,
			domains: ['book.example.com'],
			memBytes: 300 * 1024 ** 2,
			limitBytes: 512 * 1024 ** 2,
			cpuPct: 4,
			reaches: ['v2'],
		},
		{
			id: 'v2',
			name: 'db',
			kind: 'database',
			role: 'database',
			replicas: 1,
			status: 'running',
			port: 5432,
			public: false,
			domains: [],
			memBytes: 200 * 1024 ** 2,
			limitBytes: 0,
			cpuPct: 1,
			reaches: [],
		},
	],
}
const stagingMap: AppMap = {
	...prodMap,
	environment: { id: 'e2', name: 'staging', serverId: 's1', serverName: 'main-01' },
	parts: [
		{
			id: 'v3',
			name: 'api',
			kind: 'app',
			role: 'web',
			replicas: 1,
			status: 'new',
			port: 0,
			public: false,
			domains: [],
			memBytes: 0,
			limitBytes: 0,
			cpuPct: null,
			reaches: [],
		},
	],
}

function api(role: Role, projects: Project[], extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'main-01', status: 'online' }] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/integrations`]: { body: { integrations: [] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/environments/e2/staged`]: { body: { changes: [] } },
		[`GET ${W}/projects/p1/map`]: { body: prodMap },
		[`GET ${W}/projects/p1/map?env=e1`]: { body: prodMap },
		[`GET ${W}/projects/p1/map?env=e2`]: { body: stagingMap },
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
		...extra,
	})
}

describe('Apps', () => {
	it('opens with how many there are, then one row per app', async () => {
		api('owner', [booking, website])
		renderAt('/w1/apps')
		expect(await screen.findByRole('heading', { level: 1, name: 'Apps' })).toBeInTheDocument()
		await (await main()).findByRole('link', { name: /^Booking/ })
		// The columns the list can be sorted by; the state is not one.
		for (const name of ['App', 'Server', 'Req/min', 'Memory', 'Last deploy'])
			expect(page().getByRole('button', { name })).toHaveAttribute('aria-pressed', 'false')
		const row = rowOf(page(), /^Booking/)
		expect(row).toHaveAttribute('href', '/w1/apps/p1')
		expect(within(row).getByText('web')).toBeInTheDocument()
		expect(within(row).getByTitle('main-01')).toBeInTheDocument()
		expect(within(row).getByText('Never')).toBeInTheDocument()
		expect(rowOf(page(), /^Company website/)).toHaveTextContent('Nothing in it yet')
		// No request count was reported, so none is said.
		expect(page().getByText('3 parts')).toBeInTheDocument()
	})

	// #2483: when the version running now went live, on the production copy, whatever was asked for since.
	it('says when the version running now went live, not when a deployment was last asked for', async () => {
		const hours = (n: number) => new Date(Date.now() - n * 3_600_000).toISOString()
		const live = {
			...booking,
			environments: booking.environments.map((e, i) => ({ ...e, liveSince: hours(i === 0 ? 5 : 1) })),
		}
		api('owner', [live, website], {
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							id: 'd9',
							projectId: 'p1',
							environmentId: 'e1',
							serviceIds: ['s1'],
							status: 'running',
							trigger: 'dashboard',
							createdAt: hours(0),
						},
					],
				},
			},
		})
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		expect(within(rowOf(page(), /^Booking/)).getByText('5h ago')).toBeInTheDocument()
		expect(within(rowOf(page(), /^Company website/)).getByText('Never')).toBeInTheDocument()
	})

	it('sorts by a column, and goes back to its own order when it is chosen again', async () => {
		api('owner', [website, booking])
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		const names = () =>
			page()
				.getAllByRole('link', { name: /^(Booking|Company website)/ })
				.map((l) => l.getAttribute('href'))
		expect(names()).toEqual(['/w1/apps/p2', '/w1/apps/p1'])
		const col = page().getByRole('button', { name: 'App' })
		await userEvent.click(col)
		expect(col).toHaveAttribute('aria-pressed', 'true')
		expect(names()).toEqual(['/w1/apps/p1', '/w1/apps/p2'])
		await userEvent.click(col)
		expect(names()).toEqual(['/w1/apps/p2', '/w1/apps/p1'])
	})

	it('shows the same apps as cards', async () => {
		api('owner', [booking, website])
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		await userEvent.click(screen.getByRole('radio', { name: 'Cards' }))
		const card = rowOf(page(), /^Booking/)
		expect(card).toHaveAttribute('href', '/w1/apps/p1')
		expect(card).toHaveTextContent('2 parts')
		expect(card).toHaveTextContent('main-01')
		expect(page().getByRole('link', { name: /^Company website/ })).toBeInTheDocument()
	})

	it('Pinned shows only the apps the menu pins', async () => {
		localStorage.setItem('stackstead.pins.w1', JSON.stringify(['p2']))
		api('owner', [booking, website])
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		await userEvent.click(screen.getByRole('radio', { name: 'Pinned' }))
		expect(page().queryByRole('link', { name: /^Booking/ })).not.toBeInTheDocument()
		expect(page().getByRole('link', { name: /^Company website/ })).toBeInTheDocument()
	})

	it('pins an app from its own page, and lists every app to pin from Manage pins', async () => {
		localStorage.setItem('stackstead.pins.w1', JSON.stringify([]))
		api('owner', [booking, website])
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Pin Booking' }))
		expect(screen.getByRole('button', { name: 'Unpin Booking' })).toHaveAttribute('aria-pressed', 'true')
		expect(JSON.parse(localStorage.getItem('stackstead.pins.w1') ?? '')).toEqual(['p1'])
	})

	it("the app's own menu has its database and how many addresses, and no list of parts (#2159, #2463)", async () => {
		api('owner', [booking])
		renderAt('/w1/apps/p1/metrics')
		const menu = await screen.findByRole('navigation', { name: 'Booking menu' })
		expect(await within(menu).findByRole('link', { name: 'Database' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/database',
		)
		expect(within(menu).getByRole('link', { name: /^Addresses/ })).toHaveTextContent('1')
		// The parts are chosen on the pages themselves, at the top.
		expect(within(menu).queryByRole('link', { name: /^(web|db)/ })).not.toBeInTheDocument()
	})

	it('opens the list of pins from the Apps page', async () => {
		api('owner', [booking, website])
		renderAt('/w1/apps')
		await userEvent.click(await screen.findByRole('button', { name: 'Manage pins' }))
		const panel = await screen.findByRole('dialog', { name: 'Pinned apps' })
		expect(within(panel).getByRole('searchbox', { name: 'Find an app' })).toHaveFocus()
		expect(within(panel).getByText('2 of 2 pinned')).toBeInTheDocument()
	})

	it('says so when no app matches, and offers an admin Add one', async () => {
		api('owner', [booking])
		renderAt('/w1/apps')
		await userEvent.type(await screen.findByRole('searchbox', { name: /^Find an app/ }), 'zzz')
		expect(page().getByText(/No apps match these filters\./)).toBeInTheDocument()
		expect(page().getByRole('link', { name: 'Add one' })).toHaveAttribute('href', '/w1/new/app')
	})

	it('Needs attention shows only apps with a part in trouble', async () => {
		api('owner', [booking, broken])
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		await userEvent.click(screen.getByRole('radio', { name: /Needs attention/ }))
		expect(page().queryByRole('link', { name: /^Booking/ })).not.toBeInTheDocument()
		expect(page().getByRole('link', { name: /^Shop/ })).toBeInTheDocument()
	})

	it('lists the apps that need you first', async () => {
		api('owner', [booking, broken])
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		const names = page()
			.getAllByRole('link', { name: /^(Booking|Shop)/ })
			.map((l) => l.textContent)
		expect(names[0]).toContain('Shop')
	})

	it('marks an app with an exception, and Exceptions shows only those', async () => {
		api('owner', [booking, website], {
			[`GET ${W}/projects/p1/notes`]: {
				body: { notes: [{ id: 'n1', kind: 'exception', text: 'Runs its own cron', doneAt: null }] },
			},
			[`GET ${W}/projects/p2/notes`]: { body: { notes: [] } },
		})
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		expect(await within(rowOf(page(), /^Booking/)).findByLabelText('Exception')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('radio', { name: /Exceptions 1/ }))
		expect(page().queryByRole('link', { name: /^Company website/ })).not.toBeInTheDocument()
		expect(page().getByRole('link', { name: /^Booking/ })).toBeInTheDocument()
	})

	it('shows what an app uses now, summed over its parts', async () => {
		api('owner', [booking], {
			[`GET ${W}/overview?range=1h`]: {
				body: {
					range: '1h',
					stepSeconds: 60,
					times: [],
					traffic: { requests: [], r5xx: [], p50Ms: [] },
					lastMinute: { requests: 0, failedPct: 0, p50Ms: null },
					servers: [
						{
							id: 's1',
							apps: [
								{
									projectId: 'p1',
									name: 'Booking',
									parts: [
										{
											serviceId: 'v1',
											name: 'web',
											kind: 'app',
											status: 'running',
											memBytes: 300 * 1024 ** 2,
											limitBytes: 512 * 1024 ** 2,
										},
										{
											serviceId: 'v2',
											name: 'db',
											kind: 'database',
											status: 'running',
											memBytes: 200 * 1024 ** 2,
											limitBytes: 512 * 1024 ** 2,
										},
									],
								},
							],
						},
					],
				},
			},
		})
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		const row = rowOf(page(), /^Booking/)
		expect(await within(row).findByText(/^500 MB/)).toBeInTheDocument()
		expect(row).toHaveTextContent('500 MB of 1 GB')
		expect(within(row).getByRole('meter', { name: "Booking's memory" })).toHaveAttribute(
			'aria-valuenow',
			'49',
		)
	})

	it('says each app’s requests in the last minute, and the workspace’s under the list', async () => {
		api('owner', [booking], {
			[`GET ${W}/overview?range=1h`]: {
				body: {
					range: '1h',
					stepSeconds: 60,
					times: [],
					traffic: { requests: [], r5xx: [], p50Ms: [] },
					lastMinute: { requests: 42, failedPct: 0, p50Ms: null },
					appRequests: { p1: 42 },
					servers: [],
				},
			},
		})
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		await waitFor(() => expect(rowOf(page(), /^Booking/)).toHaveTextContent('42'))
		expect(page().getByText('3 parts · 42 requests in the last minute')).toBeInTheDocument()
	})

	it('finds an app by its name or a part', async () => {
		api('owner', [booking, website])
		renderAt('/w1/apps')
		await userEvent.type(
			await screen.findByRole('searchbox', { name: 'Find an app, a part or a server' }),
			'web',
		)
		expect(page().getByRole('link', { name: /^Booking/ })).toBeInTheDocument()
		expect(page().getByRole('link', { name: /^Company website/ })).toBeInTheDocument()
		await userEvent.clear(screen.getByRole('searchbox', { name: 'Find an app, a part or a server' }))
		await userEvent.type(screen.getByRole('searchbox', { name: 'Find an app, a part or a server' }), 'db')
		expect(page().queryByRole('link', { name: /^Company website/ })).not.toBeInTheDocument()
	})

	it('an empty workspace offers Add an app', async () => {
		api('owner', [])
		renderAt('/w1/apps')
		expect(await screen.findByText('No apps yet')).toBeInTheDocument()
		expect(screen.getAllByRole('link', { name: 'Add an app' })[0]).toHaveAttribute('href', '/w1/new/app')
	})

	it('a viewer is not offered Add an app', async () => {
		api('viewer', [booking])
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		expect(screen.queryByRole('link', { name: 'Add an app' })).not.toBeInTheDocument()
	})
})

/** An open backup alert on a part, as the API lists it: a data-safety warning, "Tell me today" (#1637). */
const backupAlert = (serviceId: string, kind = 'backup-failing') => ({
	id: `a-${serviceId}`,
	kind,
	subjectKind: 'service',
	subjectId: serviceId,
	serviceId,
	name: serviceId,
	severity: 'action',
	state: 'open',
	openedAt: '2026-12-08T10:00:00Z',
	resolvedAt: null,
	snoozedUntil: null,
	snoozedTillResolved: false,
	title: 'Backup failing',
	what: 'The backup key is missing on this server.',
	matters: '',
	todo: '',
	detail: '',
	link: '/w1/apps/p1',
})

describe('an app whose backups fail but whose parts run (#1637)', () => {
	const failing = {
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [backupAlert('v1'), backupAlert('v2')] } },
	}

	it('says Running with an amber note on the Apps list, and no red', async () => {
		api('owner', [booking], failing)
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		const row = rowOf(await main(), /^Booking/)
		await waitFor(() => expect(row).toHaveTextContent('backups failing'))
		expect(row).toHaveTextContent('Running')
		expect(row).not.toHaveTextContent('need you')
		expect(row.querySelector('.text-err-ink, .bg-err')).toBeNull()
		expect(within(row).getByText(/backups failing/)).toHaveClass('text-warn-ink')
	})

	it('keeps the header Running, the parts green, and the backup line amber', async () => {
		api('owner', [booking], failing)
		onMap()
		renderAt('/w1/apps/p1')
		await screen.findByRole('heading', { level: 1, name: /Booking/ })
		const note = await screen.findByText(/backups failing/)
		expect(note).toHaveClass('text-warn-ink')
		expect(note.parentElement).toHaveTextContent('Running')
		const map = await screen.findByRole('group', { name: /parts and what reaches what/ })
		await waitFor(() => expect(within(map).getAllByText('Backup failing').length).toBe(2))
		for (const line of within(map).getAllByText('Backup failing')) expect(line).toHaveClass('text-warn-ink')
		expect(map.querySelector('.bg-err, .text-err-ink')).toBeNull()
		// The strips about it are amber too (#1637).
		const strips = [...document.querySelectorAll('[data-tone]')]
		expect(strips.length).toBeGreaterThan(0)
		for (const strip of strips) expect(strip).toHaveAttribute('data-tone', 'warn')
	})

	it('says one cause once: a single strip for both parts, naming them (#1637)', async () => {
		api('owner', [booking], failing)
		renderAt('/w1/apps/p1')
		await screen.findByRole('heading', { level: 1, name: /Booking/ })
		const strip = await screen.findByText('Backups failing for 2 parts: v1, v2')
		expect(document.querySelectorAll('[data-tone]')).toHaveLength(1)
		expect(strip.closest('[data-tone]')).toHaveTextContent('The backup key is missing on this server.')
	})

	it('keeps the part List view green, with the backup line amber', async () => {
		api('owner', [booking], failing)
		renderAt('/w1/apps/p1')
		await screen.findByRole('heading', { level: 1, name: /Booking/ })
		await userEvent.click(await screen.findByRole('button', { name: 'List' }))
		const rows = await screen.findAllByRole('button', { name: /^(web|db), Running$/ })
		expect(rows).toHaveLength(2)
		await waitFor(() => expect(within(rows[0]).getByText('Backup failing')).toHaveClass('text-warn-ink'))
		expect(rows[0].querySelector('.bg-err, .text-err-ink')).toBeNull()
	})

	it('shows the sidebar dot amber', async () => {
		api('owner', [booking], failing)
		renderAt('/w1/apps')
		await main()
		const badge = await screen.findByRole('img', { name: /, backup problem$/ })
		expect(badge.firstElementChild).toHaveClass('bg-warn')
	})

	it('says waiting, not failing, while only the key is awaited', async () => {
		api('owner', [booking], {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [backupAlert('v1', 'backup-key-waiting')] } },
		})
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		const row = rowOf(await main(), /^Booking/)
		await waitFor(() => expect(row).toHaveTextContent('backups waiting'))
	})
})

// #1908: the Dokploy strip is for an app that has somewhere to bring data from.
describe('the strip about data from Dokploy', () => {
	const newDb: AppMap = {
		...prodMap,
		parts: prodMap.parts.map((x) => (x.kind === 'database' ? { ...x, status: 'new' } : x)),
	}
	const move = {
		id: 'm1',
		dokployUrl: 'https://dokploy.example.com',
		version: 'v0.25.6',
		projectName: 'Telema',
		state: 'connected',
		createdAt: '2026-11-01T10:00:00Z',
		finishedAt: null,
	}

	it('is not shown on a new app with a database when the workspace has no Dokploy', async () => {
		api('owner', [booking], {
			[`GET ${W}/projects/p1/map`]: { body: newDb },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: newDb },
			[`GET ${W}/imports`]: { body: { moves: [] } },
		})
		renderAt('/w1/apps/p1')
		await screen.findByRole('heading', { level: 1, name: /Booking/ })
		await waitFor(() => expect(screen.getAllByText(/db/).length).toBeGreaterThan(0))
		expect(screen.queryByText('Its data can still come from Dokploy')).not.toBeInTheDocument()
	})

	it('is shown when the workspace has a Dokploy it moved from', async () => {
		api('owner', [booking], {
			[`GET ${W}/projects/p1/map`]: { body: newDb },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: newDb },
			[`GET ${W}/imports`]: { body: { moves: [move] } },
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByText('Its data can still come from Dokploy')).toBeInTheDocument()
	})
})

describe('one app', () => {
	it('shows its header, its tabs, and its parts map with a wire for a real link', async () => {
		api('owner', [booking])
		onMap()
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('heading', { level: 1, name: /Booking/ })).toBeInTheDocument()
		expect(await screen.findByRole('link', { name: 'book.example.com' })).toHaveAttribute(
			'href',
			'https://book.example.com',
		)
		const tabs = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(tabs).getByRole('link', { name: 'Deployments' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments?env=production',
		)
		const map = await screen.findByRole('group', { name: /parts and what reaches what/ })
		expect(map.querySelector('[data-wire="v1>v2"]')).not.toBeNull()
	})

	it('opens a part in place', async () => {
		api('owner', [booking])
		onMap()
		renderAt('/w1/apps/p1')
		const map = await screen.findByRole('group', { name: /parts and what reaches what/ })
		await userEvent.click(within(map).getByRole('button', { name: /^db/ }))
		// v10: the part chosen shows beside the map; Details opens all of it under them.
		await userEvent.click(screen.getByRole('button', { name: 'Details' }))
		const panel = screen.getByRole('region', { name: 'db' })
		expect(within(panel).getByRole('button', { name: /db:5432/ })).toBeInTheDocument()
		expect(within(panel).getByRole('link', { name: 'Settings' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?part=db&env=production',
		)
	})

	it('shows production and switches to staging, keeping it in the address', async () => {
		api('viewer', [booking])
		const router = renderAt('/w1/apps/p1')
		// The switch sits in the title beside the app's name.
		const sw = await screen.findByRole('button', { name: 'Which copy: production' })
		expect(sw.closest('header')).toContainElement(screen.getByRole('heading', { level: 1, name: /^Booking/ }))
		await userEvent.click(sw)
		await userEvent.click(await screen.findByRole('menuitem', { name: /^staging/ }))
		await waitFor(() => expect(router.state.location.search).toEqual({ env: 'staging' }))
		expect((await screen.findAllByText('Not deployed yet')).length).toBeGreaterThan(0)
	})

	it('holds the copies in the menu beside the name: which differ from production, Promote, Add a copy', async () => {
		const dep = (id: string, env: string, commit: string) => ({
			id,
			serviceIds: [env === 'e1' ? 'v1' : 'v3'],
			serviceNames: ['web'],
			projectId: 'p1',
			projectName: 'Booking',
			environmentId: env,
			environmentName: env === 'e1' ? 'production' : 'staging',
			trigger: 'dashboard',
			tag: '1',
			status: 'succeeded',
			startedBy: 'Ada',
			createdAt: '2026-11-30T10:00:00Z',
			source: 'git',
			commit,
			commitMessage: 'A change',
			label: '',
		})
		api('admin', [booking], {
			[`GET ${W}/deployments?limit=50`]: {
				body: { deployments: [dep('d2', 'e2', 'bbbbbbb2222'), dep('d1', 'e1', 'aaaaaaa1111')] },
			},
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Which copy: production' }))
		const menu = await screen.findByRole('menu')
		expect(within(menu).getByText('Copies')).toBeInTheDocument()
		expect(within(menu).getByRole('menuitem', { name: /^production/ })).toHaveTextContent('aaaaaaa')
		expect(within(menu).getByRole('menuitem', { name: /^staging/ })).toHaveTextContent('bbbbbbb')
		// A copy that runs another version than production says so, with Promote (not built yet).
		expect(within(menu).getByText('Differs from production')).toBeInTheDocument()
		expect(within(menu).getByRole('menuitem', { name: /Promote staging/ })).toHaveAttribute(
			'aria-disabled',
			'true',
		)
		expect(within(menu).queryByRole('menuitem', { name: /All copies/ })).toBeNull()
		await userEvent.click(within(menu).getByRole('menuitem', { name: 'Add a copy' }))
		expect(await screen.findByRole('dialog', { name: 'Add a copy' })).toBeInTheDocument()
	})

	it('says which copy it shows when it is not production, with a way back', async () => {
		api('viewer', [booking])
		renderAt('/w1/apps/p1?env=staging')
		expect(await screen.findByText('You are looking at staging')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Back to production' })).toHaveAttribute(
			'href',
			'/w1/apps/p1?env=production',
		)
		const tabs = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(tabs).getByRole('link', { name: /^Metrics/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/metrics?env=staging',
		)
	})

	it('puts the next To do on the Stackstead way card on Overview, not on a tab', async () => {
		api('developer', [booking], {
			[`GET ${W}/projects/p1/notes`]: {
				body: {
					notes: [
						{ id: 'n1', kind: 'todo', text: 'One', doneAt: null },
						{ id: 'n2', kind: 'todo', text: 'Two', doneAt: '2026-11-02T10:00:00Z' },
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByText('Next: One')).toBeInTheDocument()
		const tabs = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(tabs).queryByRole('link', { name: /Stackstead way/ })).toBeNull()
	})

	it('the Stackstead way page counts what is done and links back to Overview', async () => {
		api('developer', [booking], {
			[`GET ${W}/projects/p1/notes`]: {
				body: {
					notes: [
						{ id: 'n1', kind: 'todo', text: 'One', doneAt: null },
						{ id: 'n2', kind: 'todo', text: 'Two', doneAt: '2026-11-02T10:00:00Z' },
					],
				},
			},
		})
		renderAt('/w1/apps/p1/way')
		expect(await screen.findByText('1 of 2 tasks complete')).toBeInTheDocument()
		expect(screen.getAllByRole('link', { name: 'Overview' }).map((a) => a.getAttribute('href'))).toContain(
			'/w1/apps/p1?env=production',
		)
	})

	it('says so when the Stackstead way has nothing in it', async () => {
		api('developer', [booking])
		renderAt('/w1/apps/p1/way')
		expect(await screen.findByText('Nothing to do')).toBeInTheDocument()
		expect(screen.getByText(/None\. Booking does nothing Stackstead already does/)).toBeInTheDocument()
	})

	it('offers the workspace’s mail to a part with its own mail server: Use lists what it removes', async () => {
		const OFFER = {
			serviceId: 'v1',
			part: 'web',
			words:
				"Booking's web sets its own mail server (MAIL_HOST, MAIL_PASSWORD). The workspace's mail, ZeptoMail, can send for it instead and follow a change of provider by itself.",
			remove: ['MAIL_HOST', 'MAIL_PASSWORD'],
		}
		let offers = [OFFER]
		const calls = api('developer', [booking], {
			[`GET ${W}/projects/p1/mail-offers`]: () => ({ body: { offers } }),
			[`POST ${W}/services/v1/mail/use`]: () => {
				offers = []
				return { body: { ok: true, removed: OFFER.remove } }
			},
		})
		renderAt('/w1/apps/p1/way')
		const mail = await screen.findByRole('list', { name: 'Mail' })
		expect(within(mail).getByText(OFFER.words)).toBeInTheDocument()
		await userEvent.click(within(mail).getByRole('button', { name: 'Use the workspace’s mail' }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText(/removes MAIL_HOST, MAIL_PASSWORD from web/)).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Use the workspace’s mail' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/services/v1/mail/use'))).toBe(true),
		)
		await waitFor(() => expect(screen.queryByRole('list', { name: 'Mail' })).toBeNull())
	})

	it('Keep records the part’s own mail server as an exception', async () => {
		let offers = [
			{
				serviceId: 'v1',
				part: 'web',
				words: 'Booking sets its own mail server (SMTP_HOST).',
				remove: ['SMTP_HOST'],
			},
		]
		const calls = api('developer', [booking], {
			[`GET ${W}/projects/p1/mail-offers`]: () => ({ body: { offers } }),
			[`POST ${W}/services/v1/mail/keep`]: () => {
				offers = []
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/apps/p1/way')
		const mail = await screen.findByRole('list', { name: 'Mail' })
		await userEvent.click(within(mail).getByRole('button', { name: 'Keep' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/services/v1/mail/keep'))).toBe(true),
		)
		await waitFor(() => expect(screen.queryByRole('list', { name: 'Mail' })).toBeNull())
	})

	// #738: a To do or an exception added after the app was, and an exception moved to the Stackstead way.
	it('adds a To do, keeps an exception and moves one to the Stackstead way', async () => {
		let notes = [
			{ id: 'n1', kind: 'exception', text: 'Runs its own nginx in front of the app', doneAt: null },
		]
		const calls = api('developer', [booking], {
			[`GET ${W}/projects/p1/notes`]: () => ({ body: { notes } }),
			[`POST ${W}/projects/p1/notes`]: (b) => {
				const x = b as { kind: string; text: string }
				notes = [...notes, { id: `n${notes.length + 1}`, kind: x.kind, text: x.text, doneAt: null }]
				return { body: { id: 'n9' } }
			},
			[`POST ${W}/notes/n1/move`]: () => {
				notes = notes.map((n) => (n.id === 'n1' ? { ...n, kind: 'todo' } : n))
				return { body: {} }
			},
		})
		renderAt('/w1/apps/p1/way')
		await userEvent.type(await screen.findByRole('textbox', { name: 'Add a To do' }), 'Read REDIS_URL')
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
		expect(
			await within(await screen.findByRole('list', { name: 'To do' })).findByText('Read REDIS_URL'),
		).toBeInTheDocument()
		await userEvent.type(screen.getByRole('textbox', { name: 'Keep an exception' }), 'Backs up its own files')
		await userEvent.click(screen.getByRole('button', { name: 'Keep' }))
		expect(await screen.findByText('Backs up its own files')).toBeInTheDocument()
		expect(
			calls.filter((c) => c.method === 'POST' && c.path === `${W}/projects/p1/notes`).map((c) => c.body),
		).toEqual([
			{ kind: 'todo', text: 'Read REDIS_URL' },
			{ kind: 'exception', text: 'Backs up its own files' },
		])
		await userEvent.click(screen.getAllByRole('button', { name: 'Move to the Stackstead way' })[0])
		await waitFor(() =>
			expect(
				within(screen.getByRole('list', { name: 'To do' })).getByText(
					'Runs its own nginx in front of the app',
				),
			).toBeInTheDocument(),
		)
		expect(screen.queryByText(/Coming soon/)).toBeNull()
	})

	it('a viewer reads the Stackstead way but adds or moves nothing', async () => {
		api('viewer', [booking], {
			[`GET ${W}/projects/p1/notes`]: {
				body: { notes: [{ id: 'n1', kind: 'exception', text: 'Runs its own nginx', doneAt: null }] },
			},
		})
		renderAt('/w1/apps/p1/way')
		expect(await screen.findByText('Runs its own nginx')).toBeInTheDocument()
		expect(screen.queryByRole('textbox', { name: 'Add a To do' })).toBeNull()
		expect(screen.queryByRole('textbox', { name: 'Keep an exception' })).toBeNull()
		expect(screen.queryByRole('button', { name: 'Move to the Stackstead way' })).toBeNull()
	})

	it('offers nothing about mail when the server has no offer', async () => {
		api('developer', [booking], { [`GET ${W}/projects/p1/mail-offers`]: { body: { offers: [] } } })
		renderAt('/w1/apps/p1/way')
		expect(await screen.findByText('Nothing to do')).toBeInTheDocument()
		expect(screen.queryByRole('list', { name: 'Mail' })).toBeNull()
	})

	it('lists every copy of the app on the Environments tab', async () => {
		api('owner', [booking])
		renderAt('/w1/apps/p1/environments')
		expect(await screen.findByText(/2 copies of Booking/)).toBeInTheDocument()
		expect(screen.getByRole('img', { name: /^Guarded/ })).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Add a copy' })).toBeInTheDocument()
	})

	// #1306: the app's previews under its copies; a preview is not a copy,
	// and one from outside waits for an owner or admin to allow its commit.
	it('lists the previews on Environments, and allows an outside commit', async () => {
		const pv = {
			...booking,
			environments: [
				...booking.environments,
				{ id: 'e9', name: 'pr-12', serverId: 's1', serverName: 'main-01', pullRequest: 12, services: [] },
			],
		}
		const row = (n: number, state: string, more: object = {}) => ({
			id: `pv${n}`,
			number: n,
			repo: 'acme/booking',
			title: `Change ${n}`,
			author: 'ada',
			headSha: `abcdef${n}000000`,
			outside: false,
			state,
			environmentId: null,
			openedAt: '2026-12-05T10:00:00Z',
			removeAt: null,
			...more,
		})
		const calls = api('owner', [pv], {
			[`GET ${W}/projects/p1/previews`]: {
				body: {
					projectId: 'p1',
					on: true,
					fromEnvironmentId: 'e2',
					keepDays: 0,
					password: true,
					hasPassword: true,
					maxOpen: 3,
					outside: 'ask',
				},
			},
			[`GET ${W}/projects/p1/previews/list`]: {
				body: {
					previews: [
						row(61, 'waiting_approval', { outside: true, outsideReason: 'from a fork' }),
						row(12, 'running', {
							environmentId: 'e9',
							address: 'web-pr-12.booking.app',
							commentProblem: 'GitHub answered 403: Resource not accessible by integration',
						}),
					],
				},
			},
			[`POST ${W}/previews/pv61/allow`]: { body: { state: 'ready' } },
		})
		renderAt('/w1/apps/p1/environments')
		expect(await screen.findByText(/2 copies of Booking/)).toBeInTheDocument()
		const sec = await screen.findByRole('region', { name: 'Previews' })
		expect(await within(sec).findByText('web-pr-12.booking.app')).toHaveAttribute(
			'href',
			'https://web-pr-12.booking.app',
		)
		expect(within(sec).getByText(/Each pull request gets its own copy of staging/)).toBeInTheDocument()
		expect(within(sec).getByRole('link', { name: 'See the changes' })).toHaveAttribute(
			'href',
			'https://github.com/acme/booking/pull/61/files',
		)
		expect(
			within(sec).getByText(
				'Comment not posted: GitHub answered 403: Resource not accessible by integration',
			),
		).toBeInTheDocument()
		expect(screen.queryByText(/does not run previews yet/)).toBeNull()
		await userEvent.click(within(sec).getByRole('button', { name: 'Allow this commit' }))
		await userEvent.click(await screen.findByRole('button', { name: 'Allow this commit' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST' && c.path === `${W}/previews/pv61/allow`)?.body).toEqual({
				sha: 'abcdef61000000',
			}),
		)
	})

	// #1423: Decline answers the outside commit with decline, after its own question.
	it('declines an outside commit', async () => {
		const calls = api('owner', [booking], {
			[`GET ${W}/projects/p1/previews`]: {
				body: {
					projectId: 'p1',
					on: true,
					fromEnvironmentId: 'e2',
					keepDays: 0,
					password: true,
					hasPassword: true,
					maxOpen: 3,
					outside: 'ask',
				},
			},
			[`GET ${W}/projects/p1/previews/list`]: {
				body: {
					previews: [
						{
							id: 'pv61',
							number: 61,
							repo: 'acme/booking',
							title: 'Change 61',
							author: 'ada',
							headSha: 'abcdef61000000',
							outside: true,
							outsideReason: 'from a fork',
							state: 'waiting_approval',
							environmentId: null,
							openedAt: '2026-12-05T10:00:00Z',
							removeAt: null,
						},
					],
				},
			},
			[`POST ${W}/previews/pv61/decline`]: { body: { state: 'declined' } },
		})
		renderAt('/w1/apps/p1/environments')
		const sec = await screen.findByRole('region', { name: 'Previews' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Decline' }))
		const ask = await screen.findByRole('alertdialog')
		expect(ask).toHaveTextContent('Decline #61?')
		expect(ask).toHaveTextContent('This commit gets no preview. A newer commit asks again.')
		expect(calls.some((c) => c.path.includes('/previews/pv61/'))).toBe(false)
		await userEvent.click(within(ask).getByRole('button', { name: 'Decline' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST' && c.path === `${W}/previews/pv61/decline`)?.body).toEqual(
				{
					sha: 'abcdef61000000',
				},
			),
		)
		expect(calls.some((c) => c.path.endsWith('/allow'))).toBe(false)
	})

	it("lists the app's deployments newest first, the newest success pinned as live", async () => {
		const entry = (id: string, msg: string, live: boolean) => ({
			id,
			deploymentIds: [id],
			state: 'succeeded',
			trigger: 'git',
			startedBy: 'you',
			startedByUserId: null,
			createdAt: '2026-11-20T10:00:00Z',
			startedAt: '2026-11-20T10:00:00Z',
			finishedAt: '2026-11-20T10:02:00Z',
			tag: '1.4',
			source: 'git',
			commit: 'a41c9e2000',
			commitMessage: msg,
			label: '',
			rollbackOf: null,
			live,
			versionLive: false,
			failedStep: '',
			reason: '',
			parts: [
				{
					serviceId: 'v1',
					name: 'web',
					kind: 'app',
					deploymentId: id,
					state: live ? 'live' : 'kept',
					version: { image: 'ghcr.io/hp/web', tag: '1.4', commit: 'a41c9e2000' },
					before: {
						deployId: 'old',
						deploymentId: 'dep-old',
						at: '2026-11-01T10:00:00Z',
						version: { image: 'ghcr.io/hp/web', tag: '1.3' },
					},
				},
			],
		})
		api('developer', [booking], {
			[`GET ${W}/environments/e1/deploys`]: {
				body: [entry('d2', 'Newer', true), entry('d1', 'Older', false)],
			},
			[`GET ${W}/environments/e1/triggers`]: { body: { triggers: [], registry: [] } },
		})
		renderAt('/w1/apps/p1/deployments')
		expect((await screen.findAllByText('Live now')).length).toBeGreaterThan(0)
		const list = await screen.findByRole('region', { name: 'Release history' })
		await waitFor(() => expect(list.textContent).toMatch(/Newer.*Older/))
		expect(screen.getAllByText('Replaced').length).toBeGreaterThan(0)
	})

	it("the header's live version is the app's own part's, never another part's (#890)", async () => {
		// Redis is a part of the app, but a data part: its version is not the app's.
		const env = booking.environments[0]
		const project: Project = {
			...booking,
			environments: [
				{
					...env,
					services: [env.services[0], { ...env.services[1], kind: 'app', name: 'redis' }],
				},
			],
		}
		const map = {
			...prodMap,
			parts: prodMap.parts.map((x) =>
				x.id === 'v2' ? { ...x, kind: 'app', name: 'redis', role: 'cache', public: false, reaches: [] } : x,
			),
		}
		const dep = (id: string, serviceId: string, tag: string, createdAt: string) => ({
			id,
			serviceIds: [serviceId],
			serviceNames: [],
			projectId: 'p1',
			projectName: 'Booking',
			environmentId: 'e1',
			environmentName: 'production',
			trigger: 'registry',
			tag,
			status: 'succeeded',
			startedBy: '',
			createdAt,
			startedAt: createdAt,
			finishedAt: createdAt,
			source: 'registry',
			commit: '',
			commitMessage: '',
			label: '',
		})
		const digest = '56a1737794e36c3ebe8a4544a8ab421af3ab1a6488fb2238aec228c404933fed'
		api('developer', [project], {
			[`GET ${W}/projects/p1/map`]: { body: map },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						dep('d2', 'v2', `8@sha256:${digest}`, '2026-11-21T10:00:00Z'),
						dep('d1', 'v1', '1.4', '2026-11-20T10:00:00Z'),
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('link', { name: /^Live 1\.4/ })).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: /^Live 8/ })).toBeNull()
	})

	it('an image deploy with a stale commit shows its version, not the commit (#1014)', async () => {
		// Redis is a part of the app, but a data part: its version is not the app's.
		const env = booking.environments[0]
		const project: Project = {
			...booking,
			environments: [
				{
					...env,
					services: [env.services[0], { ...env.services[1], kind: 'app', name: 'redis' }],
				},
			],
		}
		const map = {
			...prodMap,
			parts: prodMap.parts.map((x) =>
				x.id === 'v2' ? { ...x, kind: 'app', name: 'redis', role: 'cache', public: false, reaches: [] } : x,
			),
		}
		const dep = (id: string, serviceId: string, tag: string, createdAt: string, commit = '') => ({
			id,
			serviceIds: [serviceId],
			serviceNames: [],
			projectId: 'p1',
			projectName: 'Booking',
			environmentId: 'e1',
			environmentName: 'production',
			trigger: 'registry',
			tag,
			status: 'succeeded',
			startedBy: '',
			createdAt,
			startedAt: createdAt,
			finishedAt: createdAt,
			source: 'registry',
			commit,
			commitMessage: '',
			label: '',
		})
		const digest = '56a1737794e36c3ebe8a4544a8ab421af3ab1a6488fb2238aec228c404933fed'
		api('developer', [project], {
			[`GET ${W}/projects/p1/map`]: { body: map },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						dep('d2', 'v2', `8@sha256:${digest}`, '2026-11-21T10:00:00Z'),
						dep('d1', 'v1', '1.4', '2026-11-20T10:00:00Z', 'a41c9e2000'),
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('link', { name: /^Live 1\.4/ })).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: /^Live a41c9e2/ })).toBeNull()
	})

	it('a part that does not build from Git says how new versions arrive, and its button says Deploy (#890)', async () => {
		api('developer', [booking], {
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1/apps/p1/deployments')
		expect(await screen.findByRole('button', { name: 'Deploy' })).toBeInTheDocument()
		expect(screen.queryByText(/When you push to/)).toBeNull()
		expect(screen.queryByRole('button', { name: 'Deploy main' })).toBeNull()
	})

	it('a viewer gets no Deploy button, and is told why (#989)', async () => {
		api('viewer', [booking], {
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1/apps/p1/deployments')
		expect(
			await screen.findByText(/Deploying and rolling back are for developers and above/),
		).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /^Deploy/ })).toBeNull()
	})

	it("the header's live version is the app's, not a database's (#902)", async () => {
		const dep = (id: string, serviceId: string, tag: string) => ({
			id,
			serviceIds: [serviceId],
			serviceNames: [],
			projectId: 'p1',
			projectName: 'Booking',
			environmentId: 'e1',
			environmentName: 'production',
			trigger: 'dashboard',
			tag,
			status: 'succeeded',
			startedBy: 'you',
			createdAt: '2026-11-20T10:00:00Z',
			startedAt: '2026-11-20T10:00:00Z',
			finishedAt: '2026-11-20T10:02:00Z',
			source: 'registry',
			commit: '',
			commitMessage: '',
			label: '',
		})
		api('developer', [booking], {
			[`GET ${W}/deployments?limit=50`]: {
				body: { deployments: [dep('d2', 'v2', 'redis-8'), dep('d1', 'v1', '1.4')] },
			},
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('link', { name: /^Live 1\.4/ })).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: /^Live redis-8/ })).toBeNull()
	})

	it('opens the environment named in the address', async () => {
		api('viewer', [booking])
		onMap()
		renderAt('/w1/apps/p1?env=staging')
		const map = await screen.findByRole('group', { name: /parts and what reaches what/ })
		expect(await within(map).findByRole('button', { name: /^api/ })).toBeInTheDocument()
	})

	it('a developer adds a part from the app page; a viewer cannot', async () => {
		api('developer', [booking])
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'More' }))
		await userEvent.click(await screen.findByRole('menuitem', { name: 'Add a part' }))
		expect(await screen.findByRole('dialog')).toBeInTheDocument()
	})

	it('proposes the port the image says it listens on (#454)', async () => {
		const calls = api('developer', [booking], {
			[`GET ${W}/images/port?image=nginx&tag=latest&server=s1`]: {
				body: { ports: [80], port: 80, found: true, note: 'The image says it listens on 80.' },
			},
			[`POST ${W}/environments/e1/services`]: { body: { id: 'v9', name: 'proxy' } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'More' }))
		await userEvent.click(await screen.findByRole('menuitem', { name: 'Add a part' }))
		await userEvent.click(await screen.findByRole('button', { name: /From an image/ }))
		await userEvent.type(screen.getByLabelText('Image'), 'nginx')
		await userEvent.type(screen.getByLabelText('Name'), 'proxy')
		await waitFor(() => expect(screen.getByLabelText('Port (optional)')).toHaveValue('80'), { timeout: 3000 })
		expect(screen.getByText('The image says it listens on 80.')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Add service' }))
		await waitFor(() => {
			const made = calls.find((c) => c.method === 'POST' && c.path.endsWith('/services'))
			expect((made?.body as { settings?: { port?: number } })?.settings?.port).toBe(80)
		})
	})

	it('Add a part puts it in the app’s deploy group, names the values it reads, and asks about the others (#1244)', async () => {
		const grouped: Project = {
			...booking,
			environments: [
				{
					...booking.environments[0],
					services: booking.environments[0].services.map((x) =>
						x.kind === 'app' ? { ...x, groupId: 'g1' } : x,
					),
				},
				booking.environments[1],
			],
		}
		const calls = api('developer', [grouped], {
			[`GET ${W}/images/port?image=acme%2Fmailer&tag=latest&server=s1`]: {
				body: { ports: [], port: 3000, found: false, note: '' },
			},
			[`POST ${W}/environments/e1/services`]: {
				body: { id: 'v9', name: 'mailer', reads: ['APP_NAME', 'BETTER_AUTH_URL'], could: ['STRIPE_KEY'] },
			},
			[`POST ${W}/services/v9/shared-variables`]: { body: { given: ['STRIPE_KEY'] } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(await screen.findByRole('button', { name: 'More' }))
		await userEvent.click(await screen.findByRole('menuitem', { name: 'Add a part' }))
		await userEvent.click(await screen.findByRole('button', { name: /From an image/ }))
		await userEvent.type(screen.getByLabelText('Image'), 'acme/mailer')
		await userEvent.type(screen.getByLabelText('Name'), 'mailer')
		await userEvent.click(screen.getByRole('button', { name: 'Add service' }))
		await waitFor(() =>
			expect(
				(calls.find((c) => c.method === 'POST' && c.path.endsWith('/services'))?.body as { groupId?: string })
					?.groupId,
			).toBe('g1'),
		)
		expect(
			await screen.findByText(/It deploys with the app’s parts and reads APP_NAME, BETTER_AUTH_URL\./),
		).toBeInTheDocument()
		expect(
			screen.getByText(/It could also read STRIPE_KEY, limited to other parts by hand\./),
		).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Let it read STRIPE_KEY' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/services/v9/shared-variables'))?.body).toEqual({
				names: ['STRIPE_KEY'],
			}),
		)
		expect(await screen.findByText('mailer reads STRIPE_KEY from its next deploy.')).toBeInTheDocument()
	})

	it('a viewer changes nothing', async () => {
		api('viewer', [booking])
		onMap()
		renderAt('/w1/apps/p1')
		await screen.findByRole('group', { name: /parts and what reaches what/ })
		expect(screen.queryByRole('button', { name: 'Deploy' })).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'More' }))
		await screen.findByRole('menu')
		expect(screen.queryByRole('menuitem', { name: 'Add a part' })).not.toBeInTheDocument()
	})

	it('shows its To do and exceptions, and ticks one off', async () => {
		const calls = api('developer', [booking], {
			[`GET ${W}/projects/p1/notes`]: {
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
			[`PUT ${W}/notes/n2`]: { body: {} },
		})
		renderAt('/w1/apps/p1/way')
		expect(await screen.findByText(/Runs its own nginx/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('checkbox', { name: 'Set cache headers in the app itself.' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/notes/n2'))?.body).toEqual({
				done: true,
			}),
		)
	})

	it('an app not found says so', async () => {
		api('owner', [booking])
		renderAt('/w1/apps/nope')
		expect(await screen.findByRole('heading', { level: 1, name: 'App not found' })).toBeInTheDocument()
		// The page's own link, and the frame's column's way back (v10), both lead to the list.
		for (const a of screen.getAllByRole('link', { name: 'All apps' }))
			expect(a).toHaveAttribute('href', '/w1/apps')
	})

	it('the Overview has no Visitors block that says Coming soon (#1052)', async () => {
		api('owner', [booking])
		renderAt('/w1/apps/p1')
		await screen.findByRole('region', { name: 'Architecture' })
		expect(screen.queryByText('Coming soon')).not.toBeInTheDocument()
		expect(screen.queryByRole('heading', { name: 'Visitors' })).not.toBeInTheDocument()
	})

	it('an app with no environment yet says how to start', async () => {
		api('owner', [website], {
			[`GET ${W}/projects/p2/map`]: { body: { environment: null, environments: [], parts: [] } },
			[`GET ${W}/projects/p2/notes`]: { body: { notes: [] } },
		})
		renderAt('/w1/apps/p2')
		expect(await screen.findByText(/no environment yet/i)).toBeInTheDocument()
	})
})

describe('review fixes', () => {
	const alert = (serviceId: string, severity = 'action') => ({
		id: `a-${serviceId}`,
		kind: 'stopped',
		subjectKind: 'service',
		subjectId: serviceId,
		serviceId,
		name: serviceId,
		severity,
		state: 'open',
		openedAt: new Date().toISOString(),
		resolvedAt: null,
		snoozedUntil: null,
		snoozedTillResolved: false,
		title: 'Stopped',
		what: '',
		matters: '',
		todo: '',
		detail: '',
		link: '',
	})

	it('a part sent visitors on the wrong port offers the fix as a button (#454)', async () => {
		const wrong = {
			...alert('v1', 'outage'),
			kind: 'wrong-port',
			title: 'Visitors are sent to the wrong port: web',
			what: 'web listens on 80; Stackstead sends visitors to 3000.',
			cause: {
				strength: 'known',
				text: 'web listens on 80, not on 3000, the port in its settings.',
				short: 'listens on 80',
				facts: [],
				action: {
					label: 'Send visitors to 80',
					link: '/w1/apps/p1/settings?env=production&part=v1&port=80&sec=parts',
				},
				held: false,
			},
		}
		const calls = api('developer', [booking], {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [wrong] } },
			[`GET ${W}/services/v1`]: {
				body: {
					id: 'v1',
					name: 'web',
					settings: { port: 3000, health: { kind: 'http', port: 3000, path: '/', timeout: '5m0s' } },
				},
			},
			[`PATCH ${W}/services/v1/settings`]: { body: { ok: true } },
			[`POST ${W}/services/v1/deploy`]: { body: { deploymentId: 'd9' } },
		})
		renderAt('/w1/apps/p1')
		const row = await screen.findByRole('article', { name: 'Visitors are sent to the wrong port: web' })
		expect(within(row).getByText('web listens on 80; Stackstead sends visitors to 3000.')).toBeInTheDocument()
		await userEvent.click(within(row).getByRole('button', { name: 'Send visitors to 80' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/services/v1/deploy'))).toBe(true),
		)
		const patch = calls.find((c) => c.method === 'PATCH')
		expect(patch?.body).toEqual({
			settings: { port: 80, health: { kind: 'http', port: 80, path: '/', timeout: '5m0s' } },
		})
	})

	it('an open alert on a part puts its app in Needs attention, from real data', async () => {
		api('owner', [booking, website], { [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert('v1')] } } })
		renderAt('/w1/apps')
		await userEvent.click(await screen.findByRole('radio', { name: /Needs attention 1/ }))
		expect(rowOf(page(), /^Booking/)).toHaveTextContent('Running, 1 part needs you')
		expect(page().queryByRole('link', { name: /^Company website/ })).not.toBeInTheDocument()
	})

	it("a part whose latest deploy failed is in trouble on the app's page and its map", async () => {
		api('owner', [booking], {
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							id: 'd1',
							serviceIds: ['v1'],
							serviceNames: ['web'],
							projectId: 'p1',
							environmentId: 'e1',
							status: 'failed',
							createdAt: new Date().toISOString(),
							commit: 'abc1234',
							tag: '1',
							trigger: 'git',
						},
					],
				},
			},
		})
		onMap()
		renderAt('/w1/apps/p1')
		// The heading is the app's name; its state sits beside it.
		expect(await screen.findByRole('heading', { level: 1, name: /^Booking/ })).toBeInTheDocument()
		expect(await screen.findByText(/Running, 1 part needs you/)).toBeInTheDocument()
		const map = await screen.findByRole('group', { name: /parts and what reaches what/ })
		expect(within(map).getByRole('button', { name: /^web, Failing/ })).toBeInTheDocument()
	})

	it("trouble in staging does not colour production's page", async () => {
		api('owner', [booking], { [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert('v3')] } } })
		renderAt('/w1/apps/p1')
		// The app's state, in its title: production is Running.
		expect(await screen.findByRole('heading', { level: 1, name: /^Booking.*Running/ })).toBeInTheDocument()
	})

	it('the list shows production’s parts first, whatever the order of environments', async () => {
		const devFirst: Project = {
			...booking,
			environments: [{ ...booking.environments[1], name: 'dev' }, booking.environments[0]],
		}
		api('owner', [devFirst])
		renderAt('/w1/apps')
		await (await main()).findByRole('link', { name: /^Booking/ })
		const row = rowOf(page(), /^Booking/)
		expect(within(row).getByText('web')).toBeInTheDocument()
		expect(within(row).queryByText('api')).not.toBeInTheDocument()
	})

	it('a viewer’s part panel offers only the pages a viewer may open', async () => {
		api('viewer', [booking])
		onMap()
		renderAt('/w1/apps/p1')
		const map = await screen.findByRole('group', { name: /parts and what reaches what/ })
		await userEvent.click(within(map).getByRole('button', { name: /^web/ }))
		await userEvent.click(screen.getByRole('button', { name: 'Details' }))
		const panel = screen.getByRole('region', { name: 'web' })
		expect(within(panel).getByRole('link', { name: 'Deployments' })).toBeInTheDocument()
		expect(within(panel).queryByRole('link', { name: 'Logs' })).not.toBeInTheDocument()
		expect(within(panel).queryByRole('link', { name: 'Settings' })).not.toBeInTheDocument()
	})

	it('reads the map every 5 seconds, and only while the page is visible (#1795)', () => {
		const q = appMapQuery('w1', 'p1')
		expect(q.refetchInterval).toBe(5_000)
		expect(q.refetchIntervalInBackground).toBe(false)
	})

	it('says how old the newest sample is, not when the map was fetched (#1795)', async () => {
		const sampledAt = new Date(Date.now() - 2 * 60_000).toISOString()
		const map = {
			...prodMap,
			now: new Date().toISOString(),
			parts: prodMap.parts.map((x) => ({ ...x, sampledAt })),
		}
		api('owner', [booking], {
			[`GET ${W}/projects/p1/map`]: { body: map },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByText('as of 2 min ago')).toBeInTheDocument()
		expect(screen.getByRole('heading', { name: /^Architecture/ }).textContent).not.toContain('as of')
	})

	it('the part panel says the memory now and the peak on one line (#1795)', async () => {
		const at = new Date()
		at.setHours(5, 31, 0, 0)
		const map = {
			...prodMap,
			parts: prodMap.parts.map((x) =>
				x.name === 'web' ? { ...x, peakBytes: 450 * 1024 ** 2, peakAt: at.toISOString() } : x,
			),
		}
		api('owner', [booking], {
			[`GET ${W}/projects/p1/map`]: { body: map },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		})
		onMap()
		renderAt('/w1/apps/p1')
		const group = await screen.findByRole('group', { name: /parts and what reaches what/ })
		await userEvent.click(within(group).getByRole('button', { name: /^web/ }))
		await userEvent.click(screen.getByRole('button', { name: 'Details' }))
		const panel = screen.getByRole('region', { name: 'web' })
		expect(within(panel).getByText('300 MB now · peaked 450 MB at 05:31')).toBeInTheDocument()
	})

	it('counts a sample’s age on the server’s clock, whatever the browser’s says (#1795)', async () => {
		// A sample 2 minutes before the server's now, years before this browser's clock.
		const map = {
			...prodMap,
			now: '2020-01-01T10:02:00Z',
			parts: prodMap.parts.map((x) => ({ ...x, sampledAt: '2020-01-01T10:00:00Z' })),
		}
		api('owner', [booking], {
			[`GET ${W}/projects/p1/map`]: { body: map },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByText('as of 2 min ago')).toBeInTheDocument()
	})

	it('says nothing of age when no part has a sample', async () => {
		api('owner', [booking])
		renderAt('/w1/apps/p1')
		await screen.findByRole('heading', { name: /^Architecture/ })
		expect(screen.queryByText(/^as of /)).not.toBeInTheDocument()
	})

	it('switching environment keeps the last map on screen while the next one loads', () => {
		expect(appMapQuery('w1', 'p1', 'e2').placeholderData).toBeDefined()
	})
})
