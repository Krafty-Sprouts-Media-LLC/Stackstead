// An app's Database page (#2467): every database of the app at the top, ClickHouse too; the tables of
// the one chosen; its rows read once, sorted and searched here; its columns; a question in SQL; and
// what each role and engine gets.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const mapPart = (id: string, name: string, engine?: string) => ({
	id,
	name,
	kind: engine ? 'database' : 'app',
	role: engine === 'redis' ? 'cache' : engine ? 'database' : 'web',
	engine,
	replicas: 1,
	status: 'running',
	port: 3000,
	public: false,
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: null,
	reaches: [],
})
const WEB = mapPart('web', 'web')
const PG = mapPart('pg', 'PostgreSQL', 'postgres')
const CH = mapPart('ch', 'ClickHouse', 'clickhouse')
const MY = mapPart('my', 'shopdb', 'mariadb')
const REDIS = mapPart('red', 'cache', 'redis')

const TABLES = {
	body: {
		tables: [
			{
				name: 'tasks',
				from: 'public.tasks',
				sizeBytes: 380 * 1024 ** 2,
				rows: 612004,
				estimated: false,
				columns: [
					{ name: 'id', type: 'integer', key: true },
					{ name: 'title', type: 'text' },
				],
			},
			{
				name: 'Old Keywords',
				from: 'public."Old Keywords"',
				sizeBytes: 8192,
				rows: 4210377,
				estimated: true,
			},
		],
	},
}
const ROWS = {
	body: {
		columns: ['id', 'title'],
		rows: [...Array.from({ length: 30 }, (_, i) => [String(i + 1), `Task ${i + 1}`]), ['31', null]],
		rowCount: 31,
		ms: 4,
	},
}

function api(
	parts: ReturnType<typeof mapPart>[],
	role = 'owner',
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: {
			body: {
				projects: [
					{
						id: 'p1',
						slug: 'counts',
						name: 'Counts',
						createdAt: '2026-11-01T10:00:00Z',
						environments: [
							{ id: 'e1', name: 'production', serverId: 's1', serverName: 'main-01', services: [] },
						],
					},
				],
			},
		},
		[`GET ${W}/projects/p1/map?env=e1`]: {
			body: {
				environment: { id: 'e1', name: 'production', serverId: 's1', serverName: 'main-01' },
				environments: [{ id: 'e1', name: 'production' }],
				parts,
			},
		},
		[`GET ${W}/services/pg/inside/tables`]: TABLES,
		[`GET ${W}/services/pg/inside/changes`]: { body: { window: null } },
		[`POST ${W}/services/pg/inside/query`]: ROWS,
		...extra,
	})
}
const asked = (calls: { path: string; body?: unknown }[]) =>
	calls.filter((c) => c.path.endsWith('/inside/query')).map((c) => (c.body as { sql: string }).sql)

describe("an app's Database page", () => {
	it('offers every database it can open at the top, and opens the one chosen', async () => {
		const calls = api([WEB, PG, CH, REDIS], 'owner', {
			[`GET ${W}/services/ch/inside/tables`]: {
				body: {
					tables: [{ name: 'counts.visits', from: 'counts.visits', sizeBytes: 1, rows: 1, estimated: false }],
				},
			},
			[`POST ${W}/services/ch/inside/query`]: {
				body: { columns: ['day'], rows: [['2026-12-26']], rowCount: 1, ms: 2 },
			},
		})
		renderAt('/w1/apps/counts/database')
		const bar = within(await screen.findByRole('navigation', { name: 'Which part' }))
		expect(bar.getAllByRole('link').map((a) => a.querySelector('b')?.textContent)).toEqual([
			'PostgreSQL',
			'ClickHouse',
		])
		expect(await screen.findByRole('region', { name: 'Inside PostgreSQL' })).toBeInTheDocument()
		await userEvent.click(bar.getByRole('link', { name: /^ClickHouse/ }))
		const inside = within(await screen.findByRole('region', { name: 'Inside ClickHouse' }))
		expect(await inside.findByText('2026-12-26')).toBeInTheDocument()
		expect(asked(calls)).toContain('SELECT * FROM counts.visits LIMIT 500')
		// ClickHouse is read only, for owners too.
		expect(screen.queryByText('Change data')).not.toBeInTheDocument()
		expect(calls.some((c) => c.path.includes('/ch/inside/changes'))).toBe(false)
		const menu = within(await screen.findByRole('navigation', { name: 'Counts menu' }))
		expect(menu.getByRole('link', { name: 'Database' })).toHaveAttribute('aria-current', 'page')
	})

	it('reads the rows of a table once, then sorts, searches and turns pages here', async () => {
		const calls = api([WEB, PG])
		renderAt('/w1/apps/counts/database')
		expect(await screen.findByText('612,004 rows · 2 columns · 380 MB')).toBeInTheDocument()
		const cells = async () =>
			within(await screen.findByRole('region', { name: 'Rows' }))
				.getAllByRole('row')
				.slice(1)
				.map((r) => within(r).getAllByRole('cell')[1].textContent)
		expect((await cells())[0]).toBe('Task 1')
		expect(screen.getByText('1–25 of 31 rows')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Next page' }))
		expect(await cells()).toHaveLength(6)
		// Numbers sort as numbers, and an empty value last whichever way.
		await userEvent.click(screen.getByRole('button', { name: 'title' }))
		expect((await cells()).slice(0, 3)).toEqual(['Task 1', 'Task 2', 'Task 3'])
		await userEvent.click(screen.getByRole('button', { name: 'title' }))
		expect((await cells())[0]).toBe('Task 30')
		await userEvent.type(screen.getByRole('searchbox', { name: 'Search rows' }), 'task 7')
		expect(await cells()).toEqual(['Task 7'])
		await userEvent.selectOptions(screen.getByLabelText('Search in'), 'id')
		expect(screen.getByText('No row matches.')).toBeInTheDocument()
		expect(asked(calls)).toEqual(['SELECT * FROM public.tasks LIMIT 500'])
	})

	it('opens one row at the side with its types', async () => {
		api([WEB, PG])
		renderAt('/w1/apps/counts/database')
		await userEvent.click(await screen.findByRole('button', { name: 'Open row 2' }))
		const side = within(await screen.findByRole('dialog'))
		expect(side.getByText('Task 2')).toBeInTheDocument()
		expect(side.getByText('integer')).toBeInTheDocument()
	})

	it('names a table as SQL needs it, and shows its columns when the server sends them', async () => {
		const calls = api([WEB, PG])
		renderAt('/w1/apps/counts/database')
		const list = within(await screen.findByRole('list', { name: 'Tables' }))
		await userEvent.click(await screen.findByRole('radio', { name: 'Structure' }))
		const columns = within(screen.getByRole('table', { name: 'Columns of tasks' }))
		expect(columns.getByRole('row', { name: 'id integer Primary key' })).toBeInTheDocument()
		await userEvent.click(list.getByRole('button', { name: /^Old Keywords/ }))
		expect(screen.getByText(/once the helper on its server is updated/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('radio', { name: 'Rows' }))
		await waitFor(() => expect(asked(calls)).toContain('SELECT * FROM public."Old Keywords" LIMIT 500'))
	})

	it("answers a question in SQL, and shows the database's own words when it refuses", async () => {
		const calls = api([WEB, PG], 'owner', {
			[`POST ${W}/services/pg/inside/query`]: (b) =>
				/DELETE/.test((b as { sql: string }).sql)
					? { body: { rowCount: 0, ms: 2, error: 'cannot execute DELETE in a read-only transaction' } }
					: { body: { columns: ['n'], rows: [['581230']], rowCount: 1, ms: 41, truncated: true } },
		})
		renderAt('/w1/apps/counts/database')
		await userEvent.click(await screen.findByRole('radio', { name: 'SQL' }))
		expect(
			screen.getByText('Only reads. Stops after 30 seconds or 1,000 rows. Recorded in Activity.'),
		).toBeInTheDocument()
		const box = screen.getByLabelText('Ask in SQL')
		expect(box).toHaveValue('SELECT * FROM public.tasks LIMIT 100;')
		await userEvent.clear(box)
		await userEvent.type(box, 'SELECT count(*) AS n FROM tasks')
		await userEvent.click(screen.getByRole('button', { name: 'Run' }))
		expect(await screen.findByText('1 row, 41 ms. Stopped at the limit; there is more.')).toBeInTheDocument()
		expect(asked(calls)).toContain('SELECT count(*) AS n FROM tasks')
		await userEvent.clear(box)
		await userEvent.type(box, 'DELETE FROM tasks')
		await userEvent.click(screen.getByRole('button', { name: 'Run' }))
		expect(await screen.findByText('cannot execute DELETE in a read-only transaction')).toBeInTheDocument()
	})

	it('says why when it may not be read, and says so when the app has no such database', async () => {
		api([WEB, PG], 'developer', {
			[`GET ${W}/services/pg/inside/tables`]: {
				status: 403,
				body: {
					error: { code: 'forbidden', message: 'Only owners and admins can look inside this database.' },
				},
			},
		})
		renderAt('/w1/apps/counts/database')
		expect(await screen.findByRole('alert')).toHaveTextContent(
			'Only owners and admins can look inside this database.',
		)
	})

	it('has only the changes of a MariaDB, for owners', async () => {
		const calls = api([WEB, MY], 'owner', {
			[`GET ${W}/services/my/inside/changes`]: { body: { window: null } },
		})
		renderAt('/w1/apps/counts/database')
		expect(await screen.findByText('Change data')).toBeInTheDocument()
		expect(screen.getByRole('main')).toHaveTextContent(
			'To read the tables of shopdb, use its Terminal: MariaDB opens there.',
		)
		expect(calls.some((c) => c.path.endsWith('/inside/tables'))).toBe(false)
	})

	it('says so when the app has no database to open', async () => {
		api([WEB, REDIS])
		renderAt('/w1/apps/counts/database')
		expect(await screen.findByText('No database to look inside')).toBeInTheDocument()
	})
})
