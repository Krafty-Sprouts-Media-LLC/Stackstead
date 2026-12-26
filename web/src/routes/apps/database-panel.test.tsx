// A database's own numbers on its part panel (Phase 9 database tools, task
// 3): PostgreSQL's four numbers and where its time goes, Turn on when that is
// off, Redis's numbers, and no zeros before anything was read.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { MapPart } from '@/api/app-map'
import { TooltipProvider } from '@/components/ui/tooltip'
import { PartPanel } from '@/routes/apps/part-panel'
import { mockApi, type Reply } from '@/test/app'

vi.mock('@tanstack/react-router', async (orig) => ({
	...(await orig<typeof import('@tanstack/react-router')>()),
	useNavigate: () => () => {},
}))

afterEach(() => vi.unstubAllGlobals())

const S = '/api/v1/workspaces/w1/services'
const part = (over: Partial<MapPart>): MapPart => ({
	id: 'pg',
	name: 'telema-pg',
	kind: 'database',
	role: 'database',
	replicas: 1,
	status: 'running',
	port: 5432,
	public: false,
	domains: [],
	memBytes: 220 * 1024 ** 2,
	limitBytes: 0,
	cpuPct: 3,
	reaches: [],
	...over,
})
const metrics = (engine: unknown): Reply => ({
	body: {
		range: '1h',
		stepSeconds: 60,
		times: [],
		cpu: { avg: [], peak: [] },
		mem: { avg: [], peak: [] },
		memLimitBytes: 0,
		deaths: [],
		engine,
	},
})
const show = (p: MapPart, admin = false) =>
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<PartPanel ws="w1" app="telema" part={p} onClose={() => {}} admin={admin} />
			</TooltipProvider>
		</QueryClientProvider>,
	)

const PG = {
	latest: {
		connections: 12,
		max_connections: 100,
		queries_per_s: 41,
		size_bytes: 2.4 * 1024 ** 3,
		cache_hit_pct: 99.4,
	},
	at: '2026-11-26T10:00:00Z',
	growthWeekBytes: 60 * 1024 ** 2,
	evictedDay: null,
}

describe('a PostgreSQL part panel', () => {
	it('shows four numbers from PostgreSQL and where its time goes', async () => {
		mockApi({
			[`GET ${S}/pg/metrics?range=1h`]: metrics(PG),
			[`GET ${S}/pg/statements`]: {
				body: {
					on: true,
					statements: [
						{
							query: 'SELECT * FROM keywords WHERE project_id = $1',
							sharePct: 42.2,
							msPerCall: 18,
							calls: 9,
							wholeTable: false,
						},
						{
							query: 'SELECT count(*) FROM tasks WHERE status = $1',
							sharePct: 21,
							msPerCall: 300,
							calls: 2,
							wholeTable: true,
						},
						{
							query: 'UPDATE tasks SET updated_at = $1 WHERE id = $2',
							sharePct: 9,
							msPerCall: 2,
							calls: 40,
							wholeTable: false,
						},
					],
				},
			},
		})
		show(part({}))
		expect(await screen.findByText('Connections')).toBeInTheDocument()
		expect(screen.getByText('of 100')).toBeInTheDocument()
		expect(screen.getByText('41')).toBeInTheDocument()
		expect(screen.getByText('2.4 GB')).toBeInTheDocument()
		expect(screen.getByText('+60 MB this week')).toBeInTheDocument()
		expect(screen.getByText('99%')).toBeInTheDocument()
		expect(await screen.findByText('Where its time goes, last 24 hours')).toBeInTheDocument()
		expect(screen.getByText('42% of time')).toBeInTheDocument()
		expect(screen.getByText('18 ms each')).toBeInTheDocument()
		expect(screen.getByText('reads the whole table')).toBeInTheDocument()
		expect(screen.getByText('2 ms each')).toBeInTheDocument()
		expect(screen.queryByText('300 ms each')).not.toBeInTheDocument()
	})

	it('offers Turn on to an admin when its time is not tracked, and says what it does', async () => {
		const calls = mockApi({
			[`GET ${S}/pg/metrics?range=1h`]: metrics(PG),
			[`GET ${S}/pg/statements`]: { body: { on: false, statements: [] } },
			'POST /api/v1/workspaces/w1/databases/pg/statements': { body: { deploymentId: 'd1' } },
		})
		show(part({}), true)
		await userEvent.click(await screen.findByRole('button', { name: 'Turn on' }))
		expect(screen.getByText('Restarts the database once, for a few seconds.')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/databases/pg/statements'))).toBe(true)
	})

	it('a developer sees no Turn on', async () => {
		mockApi({
			[`GET ${S}/pg/metrics?range=1h`]: metrics(PG),
			[`GET ${S}/pg/statements`]: { body: { on: false, statements: [] } },
		})
		show(part({}))
		expect(await screen.findByText('Not tracked yet. An admin or owner can turn it on.')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Turn on' })).not.toBeInTheDocument()
	})

	it('says nothing of numbers it cannot read: a running ClickHouse has none yet (#2460)', async () => {
		const calls = mockApi({ [`GET ${S}/pg/metrics?range=1h`]: metrics(null) })
		show(part({ engine: 'clickhouse' }))
		await screen.findByRole('link', { name: 'Look inside' })
		expect(screen.queryByText(/numbers show/)).not.toBeInTheDocument()
		expect(calls.some((c) => c.path.endsWith('/statements'))).toBe(false)
	})

	it('says its numbers show once it is running, and shows no zeros', async () => {
		mockApi({
			[`GET ${S}/pg/metrics?range=1h`]: metrics(null),
			[`GET ${S}/pg/statements`]: { body: { on: true, statements: [] } },
		})
		show(part({ status: 'starting' }))
		expect(await screen.findByText('Its numbers show once it is running.')).toBeInTheDocument()
		expect(screen.queryByText('Connections')).not.toBeInTheDocument()
		expect(screen.queryByText('0')).not.toBeInTheDocument()
	})
})

describe('a Redis part panel', () => {
	it("shows Redis's own numbers and no statements", async () => {
		const calls = mockApi({
			[`GET ${S}/rd/metrics?range=1h`]: metrics({
				latest: { keys: 48120, mem_used: 48 * 1024 ** 2, mem_max: 128 * 1024 ** 2, hit_pct: 96.2 },
				at: '2026-11-26T10:00:00Z',
				growthWeekBytes: null,
				evictedDay: 0,
			}),
		})
		show(part({ id: 'rd', name: 'cache', role: 'cache', port: 6379 }))
		expect(await screen.findByText('48,120')).toBeInTheDocument()
		expect(screen.getByText('48')).toBeInTheDocument()
		expect(screen.getByText('of 128 MB')).toBeInTheDocument()
		expect(screen.getByText('96%')).toBeInTheDocument()
		expect(screen.getByText('Pushed out today')).toBeInTheDocument()
		expect(calls.some((c) => c.path.endsWith('/statements'))).toBe(false)
	})
})

describe('a MariaDB or MySQL part panel (decision 0020)', () => {
	it("shows the same four numbers, and none of PostgreSQL's own tools", async () => {
		mockApi({
			[`GET ${S}/my/metrics?range=1h`]: metrics(PG),
			'GET /api/v1/workspaces/w1/databases/my/users': { body: [] },
		})
		show(part({ id: 'my', name: 'shopdb', engine: 'mariadb', port: 3306 }), true)
		expect(await screen.findByText('Answered from memory')).toBeInTheDocument()
		expect(screen.getByText('Connections')).toBeInTheDocument()
		expect(screen.queryByText(/where its time goes/i)).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Look inside' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'How to connect' })).not.toBeInTheDocument()
	})
})
