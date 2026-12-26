// An app's Metrics, the per-part section (#1639): V7 cards in the top half's style, one time
// control for the page, charts only for what the part has, the memory limit the table shows,
// and the Running count Overview shows.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { AppMap } from '@/api/app-map'
import type { Project } from '@/api/apps'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const MB = 1024 ** 2

const project: Project = {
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
				{ id: 'v1', name: 'web', kind: 'app', status: 'running', image: 'x', tag: '1', groupId: null },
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
	],
}

const part = (id: string, name: string, kind: 'app' | 'database', pub: boolean) => ({
	id,
	name,
	kind,
	role: kind === 'database' ? ('database' as const) : ('web' as const),
	replicas: 1,
	status: 'running',
	port: 3000,
	public: pub,
	domains: pub ? ['book.example.com'] : [],
	memBytes: 300 * MB,
	// A limit that is not a round number of decimal megabytes: 384 MiB reads 403 MB when divided by 1e6.
	limitBytes: 384 * MB,
	cpuPct: 4,
	reaches: [],
})

const map: AppMap = {
	environment: { id: 'e1', name: 'production', serverId: 's1', serverName: 'main-01' },
	environments: [{ id: 'e1', name: 'production' }],
	parts: [part('v1', 'web', 'app', true), part('v2', 'db', 'database', false)],
}

const web = {
	range: '1h',
	stepSeconds: 300,
	times: Array.from({ length: 12 }, (_, i) => `2026-11-30T1${i % 10}:00:00Z`),
	cpu: { avg: Array(12).fill(5), peak: Array(12).fill(5) },
	mem: { avg: Array(12).fill(300 * MB), peak: Array(12).fill(300 * MB) },
	memLimitBytes: 384 * MB,
	requests: { sum: Array(12).fill(600) },
	r5xx: { sum: Array(12).fill(6) },
	p50Ms: { avg: Array(12).fill(40) },
	deaths: [],
}
const stopped = { ...web, deaths: [{ at: '2026-11-30T11:00:00Z', exitCode: 137 }] }
const stopped0: typeof stopped = { ...web, deaths: [] }
const db = { ...web, requests: undefined, r5xx: undefined, p50Ms: undefined }

const alert = {
	id: 'a1',
	kind: 'down',
	subjectKind: 'service',
	subjectId: 'v2',
	serviceId: 'v2',
	name: 'db',
	severity: 'outage',
	state: 'open',
	openedAt: '2026-11-30T11:00:00Z',
	resolvedAt: null,
	snoozedUntil: null,
	snoozedTillResolved: false,
	title: 'db restore test failed',
	what: 'x',
	matters: 'x',
	todo: 'x',
	detail: '',
	link: '/w1/alerts/a1',
}

function api(alerts: unknown[] = [], webData: typeof stopped = stopped0) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }] },
		},
		[`GET ${W}/projects`]: { body: { projects: [project] } },
		[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'main-01', status: 'online' }] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/alerts?state=open`]: { body: { alerts } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		...Object.fromEntries(
			['1h', '24h', '7d'].flatMap((r) => [
				[`GET ${W}/services/v1/metrics?range=${r}`, { body: { ...webData, range: r } }],
				[`GET ${W}/services/v2/metrics?range=${r}`, { body: { ...db, range: r } }],
				[`GET ${W}/services/v1/metrics?range=${r}&compare=day`, { body: { ...webData, range: r } }],
				[`GET ${W}/services/v2/metrics?range=${r}&compare=day`, { body: { ...db, range: r } }],
			]),
		),
	})
}

describe("an app's Metrics, a part's own charts", () => {
	it('draws the part as V7 cards under one time control, with no second picker or Explain buttons', async () => {
		api()
		renderAt('/w1/apps/p1/metrics?part=web')
		const sec = await screen.findByRole('region', { name: 'web, its own' })
		expect(within(sec).getByText('Requests a minute')).toBeInTheDocument()
		expect(within(sec).getByText('CPU')).toBeInTheDocument()
		expect(within(sec).getByText('Memory')).toBeInTheDocument()
		// One time control for the page, Performance's; no picker of the part's own.
		expect(screen.getAllByRole('radiogroup', { name: 'Time range' })).toHaveLength(1)
		expect(screen.queryByRole('button', { name: /Explain/ })).not.toBeInTheDocument()
	})

	it('shows no request charts for a database, and says why in one line', async () => {
		api()
		renderAt('/w1/apps/p1/metrics?part=db')
		const sec = await screen.findByRole('region', { name: 'db, its own' })
		expect(await within(sec).findByText(/db is not reached over the web/)).toBeInTheDocument()
		expect(within(sec).queryByText('Requests a minute')).not.toBeInTheDocument()
		expect(within(sec).queryByText('Failed')).not.toBeInTheDocument()
		expect(within(sec).queryByText('How long answers take')).not.toBeInTheDocument()
		expect(within(sec).getByText('CPU')).toBeInTheDocument()
	})

	it("reads the memory limit as the part's own, 384 MB, the number the table shows", async () => {
		api()
		renderAt('/w1/apps/p1/metrics?part=db')
		const sec = await screen.findByRole('region', { name: 'db, its own' })
		expect(await within(sec).findByText('Of 384 MB, its limit')).toBeInTheDocument()
		expect(screen.queryByText(/403 MB/)).not.toBeInTheDocument()
	})

	it('says when a copy stopped, and why, in one line', async () => {
		api([], stopped)
		renderAt('/w1/apps/p1/metrics?part=web')
		expect(await screen.findByText(/Stopped once in this time, last .*exit code 137/)).toBeInTheDocument()
	})

	it('draws the dashed earlier line and its legend when the page compares against yesterday', async () => {
		api()
		renderAt('/w1/apps/p1/metrics?part=web')
		const sec = await screen.findByRole('region', { name: 'web, its own' })
		await waitFor(() => expect(within(sec).getAllByText('Yesterday, same hours').length).toBeGreaterThan(0))
		await userEvent.click(screen.getByRole('button', { name: 'Previous 24h' }))
		await waitFor(() => expect(within(sec).queryByText('Yesterday, same hours')).toBeNull())
	})

	it('agrees with Overview on how many parts run, even with an open alert on one', async () => {
		api([alert])
		renderAt('/w1/apps/p1/metrics')
		const table = await screen.findByRole('region', { name: 'Resource use by part' })
		const running = await within(table).findAllByText('Running')
		expect(running).toHaveLength(2)
	})

	it('marks a stop on the chart and the timeline; pressing it opens the log around it', async () => {
		const at = new Date(Date.now() - 3_600_000).toISOString()
		const calls: string[] = []
		api([], { ...web, deaths: [{ at, exitCode: 137 }] })
		const real = globalThis.fetch
		globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
			calls.push(String(input))
			return real(input, init)
		}) as typeof fetch
		const router = renderAt('/w1/apps/p1/metrics')
		const line = await screen.findByRole('region', { name: 'Timeline' })
		// The log is on Logs only (#2463): from Metrics a moment opens it there.
		expect(screen.queryByLabelText('Search logs')).toBeNull()
		await userEvent.click(await within(line).findByRole('button', { name: /web stopped.*Exit code 137/ }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/apps/p1/logs'))
		expect(await screen.findByLabelText('Search logs')).toBeInTheDocument()
		const asked = (minutes: number) => {
			const from = encodeURIComponent(new Date(Date.parse(at) - minutes * 60_000).toISOString())
			return waitFor(() => expect(calls.some((c) => c.includes('/logs?') && c.includes(from))).toBe(true))
		}
		// An address with a moment opens ten minutes either side of it, as a line's own link does.
		await asked(10)
		// On Logs the same moment is chosen in place, five minutes either side, and let go of.
		const again = within(await screen.findByRole('region', { name: 'Timeline' }))
		const stop = await again.findByRole('button', { name: /web stopped.*Exit code 137/ })
		await userEvent.click(stop)
		expect(stop).toHaveAttribute('aria-pressed', 'true')
		await asked(5)
		await userEvent.click(screen.getByRole('button', { name: 'Full range' }))
		expect(stop).toHaveAttribute('aria-pressed', 'false')
	})

	it("a part's Logs button opens Logs on that part, and the other pages keep it", async () => {
		api()
		const router = renderAt('/w1/apps/p1/metrics')
		await userEvent.click(await screen.findByRole('button', { name: 'Logs of db' }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/apps/p1/logs'))
		expect(router.state.location.search).toMatchObject({ part: 'db' })
		const bar = within(await screen.findByRole('navigation', { name: 'Which part' }))
		expect(bar.getByRole('link', { name: /^db/ })).toHaveAttribute('aria-current', 'true')
		const menu = within(screen.getAllByRole('navigation', { name: 'App sections' })[0])
		expect(menu.getByRole('link', { name: 'Terminal' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/terminal?part=db',
		)
		expect(menu.getByRole('link', { name: 'Overview' }).getAttribute('href')).not.toContain('part=')
	})
})
