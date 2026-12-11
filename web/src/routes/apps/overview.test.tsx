// Tests for an app's Overview, V7 version c (redesign/v7 views/apps.js tabOverview,
// approved 2026-11-30): problem strips first; one line when a copy differs from
// production; How it is doing as four chart cards against yesterday; the parts map
// beside What happened; What it is made of as one strip ending in the Stackstead way.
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

describe("an app's Overview, V7", () => {
	it('puts what needs you first, as flat strips with the fix inside', async () => {
		api({ [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert] } } })
		renderAt('/w1/apps/p1')
		const strip = await screen.findByRole('article', { name: 'web stopped answering' })
		expect(strip).toHaveAttribute('data-tone', 'err')
		expect(within(strip).getByRole('link', { name: 'Open it' })).toHaveAttribute('href', '/w1/alerts/a1')
		// The strip comes before How it is doing.
		const how = screen.getByRole('region', { name: 'How it is doing' })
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
		const parts = screen.getByRole('region', { name: 'Its parts' })
		expect(within(parts).getAllByRole('button', { name: 'web, Not known' }).length).toBeGreaterThan(0)
		expect(within(parts).getAllByText('Its server is not reporting').length).toBeGreaterThan(0)
		// The header and the count say so too, never a green Running (review).
		expect(parts).toHaveTextContent('0 of 2 running')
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
		await screen.findByRole('article', { name: "main-01's disk is filling" })
		const tones = screen.getAllByRole('article').map((x) => x.getAttribute('data-tone'))
		expect(tones.slice(0, 2)).toEqual(['err', 'warn'])
	})

	it('counts a part that has an open alert as running, as Metrics does', async () => {
		api({ [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert] } } })
		renderAt('/w1/apps/p1')
		const parts = await screen.findByRole('region', { name: 'Its parts' })
		expect(parts).toHaveTextContent('2 of 2 running')
	})

	it('says it is healthy in one quiet line when nothing needs you', async () => {
		api()
		renderAt('/w1/apps/p1')
		expect(await screen.findByText('Booking is healthy.')).toBeInTheDocument()
		expect(screen.getByText(/Every part runs, live on/)).toHaveTextContent('aaaaaaa')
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

	it('shows how it is doing as four cards against yesterday, with the range', async () => {
		const calls = api()
		renderAt('/w1/apps/p1')
		const how = await screen.findByRole('region', { name: 'How it is doing' })
		const requests = await within(how).findByRole('figure', { name: 'Requests a minute' })
		expect(within(requests).getByText('120')).toBeInTheDocument()
		expect(within(requests).getByText('Up 100% on yesterday')).toBeInTheDocument()
		const failed = within(how).getByRole('figure', { name: 'Failed' })
		expect(within(failed).getByText('1.0')).toBeInTheDocument()
		expect(within(failed).getByText('Down from 2.0% yesterday')).toBeInTheDocument()
		const half = within(how).getByRole('figure', { name: 'Half answer within' })
		expect(within(half).getByText('4 ms quicker than yesterday')).toBeInTheDocument()
		const mem = within(how).getByRole('figure', { name: 'Memory' })
		expect(within(mem).getByText('500 MB')).toBeInTheDocument()
		expect(within(mem).getByText('of 1 GB')).toBeInTheDocument()
		expect(within(mem).getByText('Same as yesterday')).toBeInTheDocument()
		expect(within(how).getByRole('link', { name: /Every chart/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/metrics',
		)
		await userEvent.click(within(how).getByRole('radio', { name: '7 days' }))
		await waitFor(() =>
			expect(calls.some((c) => c.path.endsWith('/services/v1/metrics?range=7d&compare=week'))).toBe(true),
		)
	})

	it('puts the parts map beside one timeline of deploys, problems and backups', async () => {
		api({ [`GET ${W}/alerts?state=open`]: { body: { alerts: [alert] } } })
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('group', { name: /parts and what reaches what/ })).toBeInTheDocument()
		const time = screen.getByRole('region', { name: 'What happened' })
		// Newest first: the alert (11:00), the deploy (10:00), the backup (03:00). Staging's deploy is not production's.
		await waitFor(() =>
			expect(
				within(time)
					.getAllByRole('listitem')
					.map((li) => li.querySelector('b')?.textContent),
			).toEqual(['web stopped answering', 'Fix the booking form', 'Backed up']),
		)
		expect(within(time).getByRole('link', { name: /Every deploy/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments',
		)
	})

	it('says what it is made of in one strip, the Stackstead way its last cell', async () => {
		api()
		renderAt('/w1/apps/p1')
		const made = await screen.findByLabelText('What Booking is made of')
		const terms = within(made)
			.getAllByRole('term')
			.map((t) => t.textContent)
		expect(terms[0]).toBe('Address')
		expect(terms.at(-1)).toMatch(/^The Stackstead way/)
		expect(within(made).getByText('book.example.com')).toBeInTheDocument()
		const way = await within(made).findByRole('link', { name: '2 To do left' })
		expect(way).toHaveAttribute('href', '/w1/apps/p1/way?env=production')
		expect(within(made).getByText('Next: Move uploads to R2')).toBeInTheDocument()
	})
})
