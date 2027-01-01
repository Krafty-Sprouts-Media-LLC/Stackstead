// Tests for an app's Overview, v10 (redesign/v10 overview.js tabOverview, #2046 step 4a; V7's
// version c before): warnings first; the Architecture beside the part chosen; the quick links with
// the Stackstead way; one line when a copy differs from production, in Copies and previews;
// Performance against yesterday beside What happened.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { AppMap } from '@/api/app-map'
import type { Project } from '@/api/apps'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const MB = 1024 ** 2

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
			gitBranch: 'main',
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
			gitBranch: 'develop',
			services: [
				{
					id: 'v3',
					name: 'web',
					kind: 'app',
					status: 'running',
					image: 'ghcr.io/acme/web',
					tag: '1.5',
					groupId: null,
				},
			],
		},
	],
}

const map: AppMap = {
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
			memBytes: 300 * MB,
			limitBytes: 512 * MB,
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
			memBytes: 200 * MB,
			limitBytes: 512 * MB,
			cpuPct: 1,
			reaches: [],
		},
	],
}

/** Twelve points of a web part: 120 requests a minute (60 yesterday), 1 failed in 100, 40 ms. */
const webMetrics = {
	range: '1h',
	stepSeconds: 300,
	times: Array.from({ length: 12 }, (_, i) => `2026-11-30T1${i % 10}:00:00Z`),
	cpu: { avg: Array(12).fill(5), peak: Array(12).fill(5) },
	mem: { avg: Array(12).fill(300 * MB), peak: Array(12).fill(300 * MB), before: Array(12).fill(300 * MB) },
	memLimitBytes: 512 * MB,
	requests: { sum: Array(12).fill(600), before: Array(12).fill(300) },
	r5xx: { sum: Array(12).fill(6), before: Array(12).fill(6) },
	p50Ms: { avg: Array(12).fill(40), before: Array(12).fill(44) },
	deaths: [],
}
const dbMetrics = {
	...webMetrics,
	mem: { avg: Array(12).fill(200 * MB), peak: Array(12).fill(200 * MB), before: Array(12).fill(200 * MB) },
	requests: undefined,
	r5xx: undefined,
	p50Ms: undefined,
}

const dep = (id: string, env: string, commit: string, at: string, msg: string) => ({
	id,
	serviceIds: [env === 'e1' ? 'v1' : 'v3'],
	serviceNames: ['web'],
	projectId: 'p1',
	projectName: 'Booking',
	environmentId: env,
	environmentName: env === 'e1' ? 'production' : 'staging',
	trigger: 'git',
	tag: '1',
	status: 'succeeded',
	startedBy: 'Ada',
	createdAt: at,
	source: 'git',
	commit,
	commitMessage: msg,
	label: '',
})

const alert = {
	id: 'a1',
	kind: 'down',
	subjectKind: 'service',
	subjectId: 'v1',
	serviceId: 'v1',
	name: 'web',
	severity: 'outage',
	state: 'open',
	openedAt: '2026-11-30T11:00:00Z',
	resolvedAt: null,
	snoozedUntil: null,
	snoozedTillResolved: false,
	title: 'web stopped answering',
	what: 'Its health check failed 3 times.',
	matters: 'Visitors see an error.',
	todo: 'Look at its logs.',
	detail: '',
	link: '/w1/alerts/a1',
}

function api(extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }] },
		},
		[`GET ${W}/projects`]: { body: { projects: [booking] } },
		[`GET ${W}/servers`]: {
			body: { servers: [{ id: 's1', name: 'main-01', status: 'online', memTotalBytes: 4096 * MB }] },
		},
		[`GET ${W}/deployments?limit=50`]: {
			body: {
				deployments: [
					dep('d3', 'e2', 'bbbbbbb2222', '2026-11-30T12:00:00Z', 'Try the new calendar'),
					dep('d2', 'e1', 'aaaaaaa1111', '2026-11-30T10:00:00Z', 'Fix the booking form'),
				],
			},
		},
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/projects/p1/map`]: { body: map },
		[`GET ${W}/projects/p1/notes`]: {
			body: {
				notes: [
					{ id: 'n1', kind: 'todo', text: 'Move uploads to R2', doneAt: null },
					{ id: 'n2', kind: 'todo', text: 'Add a health check', doneAt: null },
					{ id: 'n3', kind: 'todo', text: 'Done one', doneAt: '2026-11-02T10:00:00Z' },
				],
			},
		},
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
		[`GET ${W}/services/v1/metrics?range=1h&compare=day`]: { body: webMetrics },
		[`GET ${W}/services/v2/metrics?range=1h&compare=day`]: { body: dbMetrics },
		// Performance opens on 24 hours (v10).
		[`GET ${W}/services/v1/metrics?range=24h&compare=day`]: { body: { ...webMetrics, range: '24h' } },
		[`GET ${W}/services/v2/metrics?range=24h&compare=day`]: { body: { ...dbMetrics, range: '24h' } },
		[`GET ${W}/backups/coverage`]: {
			body: {
				services: [
					{
						serviceId: 'v2',
						name: 'db',
						kind: 'database',
						projectId: 'p1',
						project: 'Booking',
						env: 'production',
						policyId: 'pol1',
						policy: 'every night, kept 14 days',
						state: 'covered',
						reason: '',
						parts: [],
						lastOk: '2026-11-30T03:00:00Z',
						sqliteHint: false,
					},
				],
			},
		},
		...extra,
	})
}

describe("an app's Overview, v10", () => {
	// #2192: the menu stops the app after a question, and a stopped app has Start in Deploy's place.
	it('stops the app from its menu, then offers Start', async () => {
		let status = 'running'
		const calls = api({
			[`GET ${W}/projects/p1/map?env=e1`]: () => ({
				body: { ...map, parts: map.parts.map((x) => ({ ...x, status })) },
			}),
			[`POST ${W}/environments/e1/stop`]: () => {
				status = 'stopped'
				return { body: { ok: true } }
			},
			[`POST ${W}/environments/e1/start`]: () => {
				status = 'running'
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/apps/p1')
		await screen.findAllByText('book.example.com')
		await userEvent.click(screen.getByRole('button', { name: 'More' }))
		expect(await screen.findByRole('menuitem', { name: 'Delete' })).toBeInTheDocument()
		await userEvent.click(screen.getByRole('menuitem', { name: 'Stop' }))
		const ask = await screen.findByRole('alertdialog')
		expect(ask).toHaveTextContent('databases, addresses and backups are kept')
		await userEvent.click(within(ask).getByRole('button', { name: 'Stop Booking' }))
		const start = await screen.findByRole('button', { name: 'Start' })
		expect(screen.queryByRole('button', { name: /^Deploy/ })).not.toBeInTheDocument()
		await userEvent.click(start)
		await waitFor(() => expect(calls.some((c) => c.path.endsWith('/environments/e1/start'))).toBe(true))
		expect(await screen.findByRole('button', { name: /^Deploy/ })).toBeInTheDocument()
	})

	it('puts what needs you first, as flat strips with the fix inside', async () => {
		api({ [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert] } } })
		renderAt('/w1/apps/p1')
		const strip = await screen.findByRole('article', { name: 'web stopped answering' })
		expect(strip).toHaveAttribute('data-tone', 'err')
		expect(within(strip).getByRole('link', { name: 'Open it' })).toHaveAttribute('href', '/w1/alerts/a1')
		// The warning comes before Performance.
		const how = screen.getByRole('region', { name: 'Performance' })
		expect(strip.compareDocumentPosition(how) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	})

	// #1712: a server's own alerts have no part, but they are the app's trouble too.
	it("shows its server's alerts, and calls its parts unknown while the server is silent", async () => {
		const silent = {
			...alert,
			id: 'a2',
			kind: 'server-silent',
			subjectKind: 'server',
			subjectId: 's1',
			serviceId: null,
			name: 'main-01',
			title: 'main-01 stopped reporting',
			link: '/w1/alerts/a2',
		}
		const other = { ...silent, id: 'a3', subjectId: 's9', title: 'other-01 stopped reporting' }
		api({
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [silent, other] } },
			// The header reads the map of the environment it names.
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		})
		renderAt('/w1/apps/p1')
		const strip = await screen.findByRole('article', { name: 'main-01 stopped reporting' })
		expect(strip).toHaveAttribute('data-tone', 'err')
		expect(screen.queryByRole('article', { name: 'other-01 stopped reporting' })).not.toBeInTheDocument()
		expect(screen.queryByText('Booking is healthy.')).not.toBeInTheDocument()
		const parts = screen.getByRole('region', { name: 'Architecture' })
		expect(within(parts).getAllByRole('button', { name: 'web, Not known' }).length).toBeGreaterThan(0)
		expect(within(parts).getAllByText('Its server is not reporting').length).toBeGreaterThan(0)
		// The header and the count say so too, never a green Running (review).
		expect(parts).toHaveTextContent('0 of 2 parts run')
		expect(screen.getAllByText('Not known: its server is not reporting').length).toBeGreaterThan(0)
	})

	// #1798: a forecast weeks away is amber, the server's own, with the way out one click away.
	it("shows its server's disk forecast in amber, in the server's words, with Clear the build cache", async () => {
		const filling = {
			...alert,
			id: 'a5',
			kind: 'disk-filling',
			subjectKind: 'server',
			subjectId: 's1',
			serviceId: null,
			name: 'main-01',
			severity: 'action',
			title: 'Disk filling: main-01',
			what: "main-01's disk will be full in about 12 days at its pace (28% now). 8.6 GB of it is build cache, safe to clear.",
			link: '/w1/servers/s1',
			cause: { action: { label: 'Clear the build cache', link: '/w1/servers/s1/settings?sec=builds' } },
		}
		api({
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [filling] } },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		})
		renderAt('/w1/apps/p1')
		const strip = await screen.findByRole('article', { name: "main-01's disk is filling" })
		expect(strip).toHaveAttribute('data-tone', 'warn')
		expect(strip).toHaveTextContent("main-01's disk will be full in about 12 days")
		expect(within(strip).getByRole('link', { name: 'Clear the build cache' })).toHaveAttribute(
			'href',
			'/w1/servers/s1/settings?sec=builds',
		)
	})

	// #1798: red comes first, so the page's first strip is the one that affects visitors.
	it("puts a red strip before its server's amber disk forecast", async () => {
		const filling = {
			...alert,
			id: 'a5',
			kind: 'disk-filling',
			subjectKind: 'server',
			subjectId: 's1',
			serviceId: null,
			name: 'main-01',
			severity: 'action',
			title: 'Disk filling: main-01',
			what: "main-01's disk will be full in about 12 days at its pace (28% now).",
			link: '/w1/servers/s1',
		}
		api({
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [filling, alert] } },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		})
		renderAt('/w1/apps/p1')
		// Only the worst shows until the rest is asked for, so the app stays in view (#2169).
		const more = await screen.findByRole('button', { name: '1 more thing needs you' })
		expect(screen.queryByRole('article', { name: "main-01's disk is filling" })).not.toBeInTheDocument()
		await userEvent.click(more)
		await screen.findByRole('article', { name: "main-01's disk is filling" })
		const tones = screen.getAllByRole('article').map((x) => x.getAttribute('data-tone'))
		expect(tones.slice(0, 2)).toEqual(['err', 'warn'])
	})

	it('counts a part that has an open alert as running, as Metrics does', async () => {
		api({ [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert] } } })
		renderAt('/w1/apps/p1')
		const parts = await screen.findByRole('region', { name: 'Architecture' })
		expect(parts).toHaveTextContent('Every part runs')
	})

	it('says it runs in its heading, with the version live, when nothing needs you', async () => {
		api({ [`GET ${W}/projects/p1/map?env=e1`]: { body: map } })
		renderAt('/w1/apps/p1')
		const head = await screen.findByRole('heading', { level: 1, name: /Booking/ })
		await waitFor(() => expect(head).toHaveTextContent('Running'))
		expect(screen.getByRole('link', { name: /Live aaaaaaa/ })).toBeInTheDocument()
		expect(document.querySelector('[data-tone]')).toBeNull()
		expect(screen.getByRole('region', { name: 'Architecture' })).toHaveTextContent('Every part runs')
	})

	it('says in one line when a copy runs another version than production', async () => {
		api()
		renderAt('/w1/apps/p1')
		const line = await screen.findByRole('region', { name: 'staging differs from production' })
		expect(line).toHaveTextContent('staging runs bbbbbbb, production runs aaaaaaa')
		expect(within(line).getByRole('link', { name: 'Look' })).toHaveAttribute(
			'href',
			'/w1/apps/p1?env=staging',
		)
		expect(within(line).getByRole('button', { name: /Promote/ })).toBeDisabled()
	})

	it('shows Performance over 24 hours against yesterday, memory last, with the range', async () => {
		const calls = api()
		renderAt('/w1/apps/p1')
		const perf = await screen.findByRole('region', { name: 'Performance' })
		// 600 requests in each of 12 steps; 1 in 100 failed; half answered within 40 ms.
		const requests = await within(perf).findByRole('button', { name: /^Requests/ })
		await waitFor(() => expect(requests).toHaveTextContent('7.2K'))
		expect(requests).toHaveTextContent('100%')
		expect(within(perf).getByRole('button', { name: /^Response time/ })).toHaveTextContent('40 ms')
		expect(within(perf).getByRole('button', { name: /^Error rate/ })).toHaveTextContent('1%')
		const mem = within(perf).getByRole('button', { name: /^Memory/ })
		await waitFor(() => expect(mem).toHaveTextContent('500 MB'))
		expect(mem).toHaveTextContent('of 1 GB')
		expect(within(perf).getByRole('link', { name: /All metrics/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/metrics',
		)
		await userEvent.click(within(perf).getByRole('radio', { name: '7d' }))
		await waitFor(() =>
			expect(calls.some((c) => c.path.endsWith('/services/v1/metrics?range=7d&compare=week'))).toBe(true),
		)
		// 30 days has nothing before it.
		await userEvent.click(within(perf).getByRole('radio', { name: '30d' }))
		await waitFor(() =>
			expect(calls.some((c) => c.path.endsWith('/services/v1/metrics?range=30d'))).toBe(true),
		)
	})

	it('puts one timeline of deploys, problems and backups beside Performance', async () => {
		api({ [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert] } } })
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('region', { name: 'Architecture' })).toBeInTheDocument()
		const time = screen.getByRole('region', { name: 'What happened' })
		// Newest first: the alert (11:00), the deploy (10:00), the backup (03:00). Staging's deploy is not production's.
		await waitFor(() =>
			expect(
				within(time)
					.getAllByRole('listitem')
					.map((li) => li.querySelector('b')?.textContent),
			).toEqual(['web stopped answering', 'Fix the booking form', 'Backed up']),
		)
		expect(within(time).getByRole('link', { name: /^Deploys/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments',
		)
		expect(within(time).getByRole('link', { name: /^Alerts/ })).toHaveAttribute('href', '/w1/apps/p1/alerts')
		expect(screen.queryByText('All is well now.')).not.toBeInTheDocument()
	})

	// #2530: a problem that ended by itself was nowhere on the app's page.
	it('says what ended in the last day, and keeps it in What happened', async () => {
		const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString()
		const gone = { ...alert, id: 'a9', state: 'resolved', openedAt: ago(74), resolvedAt: ago(60) }
		const old = { ...gone, id: 'a8', openedAt: ago(4000), resolvedAt: ago(3000) }
		const ended = `GET ${W}/alerts?state=resolved&project=p1&env=e1&limit=500`
		api({ [ended]: { body: { alerts: [gone, old] } } })
		renderAt('/w1/apps/p1')
		const line = await screen.findByRole('link', {
			name: /All is well now\. 1 alert ended in the last 24 hours/,
		})
		expect(line).toHaveAttribute('href', '/w1/apps/p1/alerts')
		const row = within(screen.getByRole('region', { name: 'What happened' })).getByRole('link', {
			name: /Ended after 14 min/,
		})
		expect(row).toHaveAttribute('href', '/w1/apps/p1/alerts?alert=a9')
	})

	it('keeps what it is made of: the address, its code, its variables, backups and the Stackstead way', async () => {
		api({
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
			[`GET ${W}/services/v1`]: {
				body: { id: 'v1', name: 'web', image: 'ghcr.io/acme/web', tag: '1.4', source: { active: 'image' } },
			},
			[`GET ${W}/services/v1/variables`]: {
				body: {
					variables: [
						{ key: 'A', value: '', secret: false },
						{ key: 'B', value: 'x', secret: false },
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		// The address is in the heading; Add a domain beside the quick links.
		expect(await screen.findByRole('link', { name: 'book.example.com' })).toHaveAttribute(
			'href',
			'https://book.example.com',
		)
		const way = await screen.findByRole('link', { name: /2 setup tasks left/ })
		expect(way).toHaveAttribute('href', '/w1/apps/p1/way?env=production')
		expect(screen.getByText('Next: Move uploads to R2')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: /Add a domain/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/domains?env=production&part=web',
		)
		expect(screen.getByRole('link', { name: /Backup settings/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?env=production&sec=backups',
		)
		expect(await screen.findByText(/^Last good copy/)).toBeInTheDocument()
		// Where the code comes from is at the foot of the Architecture.
		const arch = screen.getByRole('region', { name: 'Architecture' })
		expect(await within(arch).findByRole('link', { name: /ghcr.io\/acme\/web/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?env=production&sec=code',
		)
	})
})

describe("an app's Overview tells the truth while it reads", () => {
	it('counts visitors by the last whole minute, not the one still running', async () => {
		const hour = { ...webMetrics, stepSeconds: 60, requests: { sum: [...Array(11).fill(240), 3] } }
		api({
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
			[`GET ${W}/services/v1/metrics?range=1h`]: { body: hour },
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByText('240 req/min')).toBeInTheDocument()
	})

	it('never says Setup complete before the setup list is read', async () => {
		api({
			[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
			[`GET ${W}/projects/p1/notes`]: { status: 500, body: { message: 'no' } },
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('link', { name: 'The Stackstead way' })).toBeInTheDocument()
		expect(screen.queryByText(/Setup complete/)).not.toBeInTheDocument()
	})

	it('Environments says what a copy does now, not that it once deployed', async () => {
		const stopped = { ...map, parts: map.parts.map((x) => ({ ...x, status: 'stopped' })) }
		api({
			[`GET ${W}/projects/p1/map?env=e1`]: { body: stopped },
			[`GET ${W}/projects/p1/map?env=e2`]: { body: map },
		})
		renderAt('/w1/apps/p1/environments')
		const copies = await screen.findByRole('region', { name: 'Copies' })
		expect(await within(copies).findByText('Stopped')).toBeInTheDocument()
		expect(await within(copies).findByText('Running')).toBeInTheDocument()
	})
})

describe("an app's Architecture, v10", () => {
	it('opens on Orbit: Visitors, the part they reach in the middle, the part chosen beside it', async () => {
		api({ [`GET ${W}/projects/p1/map?env=e1`]: { body: map } })
		renderAt('/w1/apps/p1')
		const arch = await screen.findByRole('region', { name: 'Architecture' })
		expect(within(arch).getByRole('button', { name: 'Orbit' })).toHaveAttribute('aria-pressed', 'true')
		expect(within(arch).getByText('Visitors')).toBeInTheDocument()
		// Its dots are decoration: nothing in Orbit calls them requests.
		expect(within(arch).queryByText(/request/i)).not.toBeInTheDocument()
		const web = within(arch).getByRole('button', { name: 'web, Running' })
		expect(web).toHaveAttribute('aria-pressed', 'true')
		const part = screen.getByRole('region', { name: 'web, the part chosen' })
		expect(part).toHaveTextContent('300 MB of 512 MB')
		await userEvent.click(within(arch).getByRole('button', { name: 'db, Running' }))
		expect(screen.getByRole('region', { name: 'db, the part chosen' })).toBeInTheDocument()
		// Details opens the whole part under the pair, with every link and action.
		await userEvent.click(screen.getByRole('button', { name: 'Details' }))
		expect(screen.getByRole('region', { name: 'db' })).toBeInTheDocument()
	})

	it('keeps the view chosen, per app', async () => {
		api({ [`GET ${W}/projects/p1/map?env=e1`]: { body: map } })
		renderAt('/w1/apps/p1')
		const arch = await screen.findByRole('region', { name: 'Architecture' })
		await userEvent.click(within(arch).getByRole('button', { name: 'List' }))
		expect(localStorage.getItem('stackstead.architecture.p1')).toBe('list')
		expect(within(arch).getByRole('button', { name: 'List' })).toHaveAttribute('aria-pressed', 'true')
	})

	it('opens on List above ten parts, and offers no Orbit', async () => {
		const many: AppMap = {
			...map,
			parts: Array.from({ length: 11 }, (_, i) => ({ ...map.parts[0], id: `x${i}`, name: `part-${i}` })),
		}
		api({
			[`GET ${W}/projects/p1/map`]: { body: many },
			[`GET ${W}/projects/p1/map?env=e1`]: { body: many },
		})
		renderAt('/w1/apps/p1')
		const arch = await screen.findByRole('region', { name: 'Architecture' })
		expect(within(arch).getByRole('button', { name: 'List' })).toHaveAttribute('aria-pressed', 'true')
		expect(within(arch).queryByRole('button', { name: 'Orbit' })).not.toBeInTheDocument()
	})

	it('starts paused when reduced motion is asked for, and plays on Play', async () => {
		const before = window.matchMedia
		window.matchMedia = ((q: string) => ({
			matches: q.includes('reduce'),
			media: q,
			addEventListener: () => {},
			removeEventListener: () => {},
		})) as unknown as typeof window.matchMedia
		try {
			api({ [`GET ${W}/projects/p1/map?env=e1`]: { body: map } })
			renderAt('/w1/apps/p1')
			const arch = await screen.findByRole('region', { name: 'Architecture' })
			await userEvent.click(within(arch).getByRole('button', { name: 'Play animation' }))
			expect(within(arch).getByRole('button', { name: 'Pause animation' })).toBeInTheDocument()
		} finally {
			window.matchMedia = before
		}
	})
})
