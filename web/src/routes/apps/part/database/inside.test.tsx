// The Look inside side panel (Phase 9 database tools, task 6): its title and
// "Reading only", tables largest first, a question answered or refused, the
// limits said, and for owners the 15 minutes of changes: Allow, the open
// time with End now, "Change 12 rows" after a try, the table's name for a
// change to every row, and a database too large for a snapshot.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@/components/ui/tooltip'
import { InsidePanel } from '@/routes/apps/part/database/Inside'
import { mockApi, type Reply } from '@/test/app'

afterEach(() => vi.unstubAllGlobals())

const I = '/api/v1/workspaces/w1/services/pg/inside'
const at = (h: number, m: number) => new Date(2026, 10, 26, h, m).toISOString()
const TABLES: Reply = {
	body: {
		tables: [
			{ name: 'keywords', sizeBytes: 1.9 * 1024 ** 3, rows: 4210377, estimated: true },
			{ name: 'tasks', sizeBytes: 380 * 1024 ** 2, rows: 612004, estimated: false },
		],
	},
}
const OPEN = {
	window: {
		id: 'w',
		openedBy: 'k@example.com',
		openedAt: at(14, 17),
		until: at(14, 32),
		snapshotId: 's',
		snapshotAt: at(14, 17),
		mine: true,
	},
}

const show = (owner = false) =>
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<InsidePanel ws="w1" id="pg" title="Telema’s PostgreSQL" owner={owner} open onOpenChange={() => {}} />
			</TooltipProvider>
		</QueryClientProvider>,
	)

describe('Look inside', () => {
	it('shows the tables largest first and answers a question that only reads', async () => {
		const calls = mockApi({
			[`GET ${I}/tables`]: TABLES,
			[`GET ${I}/changes`]: { body: { window: null } },
			[`POST ${I}/query`]: {
				body: {
					columns: ['status', 'count'],
					rows: [
						['done', '581230'],
						['open', null],
					],
					rowCount: 2,
					ms: 41,
				},
			},
		})
		show()
		expect(screen.getByText('Inside Telema’s PostgreSQL')).toBeInTheDocument()
		expect(screen.getByText('Reading only')).toBeInTheDocument()
		const names = (await screen.findAllByRole('cell')).map((c) => c.textContent)
		expect(names.indexOf('keywords')).toBeLessThan(names.indexOf('tasks'))
		expect(screen.getByText('about 4,210,377 rows')).toBeInTheDocument()
		expect(screen.getByText('612,004 rows')).toBeInTheDocument()
		expect(
			screen.getByText('Only reads. Stops after 30 seconds or 1,000 rows. Recorded in Activity.'),
		).toBeInTheDocument()

		await userEvent.type(
			screen.getByLabelText('Ask in SQL'),
			'SELECT status, count(*) FROM tasks GROUP BY status',
		)
		await userEvent.click(screen.getByRole('button', { name: 'Run' }))
		expect(await screen.findByText('581230')).toBeInTheDocument()
		expect(screen.getByText('NULL')).toBeInTheDocument()
		expect(screen.getByText('2 rows, 41 ms')).toBeInTheDocument()
		expect(calls.find((c) => c.path === `${I}/query`)?.body).toEqual({
			sql: 'SELECT status, count(*) FROM tasks GROUP BY status',
		})
	})

	it("shows the database's own words when it refuses", async () => {
		mockApi({
			[`GET ${I}/tables`]: TABLES,
			[`GET ${I}/changes`]: { body: { window: null } },
			[`POST ${I}/query`]: {
				body: { rowCount: 0, ms: 2, error: 'cannot execute DELETE in a read-only transaction' },
			},
		})
		show()
		await userEvent.type(screen.getByLabelText('Ask in SQL'), 'DELETE FROM tasks')
		await userEvent.click(screen.getByRole('button', { name: 'Run' }))
		expect(await screen.findByText('cannot execute DELETE in a read-only transaction')).toBeInTheDocument()
	})

	it('does not offer Change data to anyone but an owner', async () => {
		mockApi({ [`GET ${I}/tables`]: TABLES, [`GET ${I}/changes`]: { body: { window: null } } })
		show(false)
		await screen.findByText('tasks')
		expect(screen.queryByText('Change data')).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Allow changes for 15 minutes' })).not.toBeInTheDocument()
	})

	it('lets an owner allow changes, after a snapshot', async () => {
		let open = false
		const calls = mockApi({
			[`GET ${I}/tables`]: TABLES,
			[`GET ${I}/changes`]: () => ({ body: open ? OPEN : { window: null } }),
			[`POST ${I}/changes`]: () => {
				open = true
				return { body: { id: 'w', until: at(14, 32) } }
			},
		})
		show(true)
		expect(await screen.findByText('Change data')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Allow changes for 15 minutes' }))
		expect(await screen.findByText('Changes allowed until 14:32 · snapshot taken 14:17')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'End now' })).toBeInTheDocument()
		expect(screen.getByText('Changes allowed')).toBeInTheDocument()
		expect(calls.filter((c) => c.method === 'POST' && c.path === `${I}/changes`)).toHaveLength(1)
	})

	it('names the newest backup when the database is too large for a snapshot', async () => {
		const calls = mockApi({
			[`GET ${I}/tables`]: TABLES,
			[`GET ${I}/changes`]: { body: { window: null } },
			[`POST ${I}/changes`]: (b) =>
				(b as { goOnWithoutSnapshot?: boolean } | undefined)?.goOnWithoutSnapshot
					? { body: { id: 'w', until: at(14, 32) } }
					: { body: { tooLarge: true, sizeBytes: 12 * 1024 ** 3, backupAt: at(2, 0) } },
		})
		show(true)
		await userEvent.click(await screen.findByRole('button', { name: 'Allow changes for 15 minutes' }))
		expect(
			await screen.findByText(
				'Too large for a snapshot (12 GB). Going back would use its newest backup, from 02:00.',
			),
		).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Go on without a snapshot' }))
		await vi.waitFor(() =>
			expect(calls.filter((c) => c.method === 'POST').map((c) => c.body)).toEqual([
				undefined,
				{ goOnWithoutSnapshot: true },
			]),
		)
	})

	it('tries a change first and says how many rows it changes', async () => {
		const calls = mockApi({
			[`GET ${I}/tables`]: TABLES,
			[`GET ${I}/changes`]: { body: OPEN },
			[`POST ${I}/changes/try`]: { body: { rowsAffected: 12, needsTableName: false, ms: 3 } },
			[`POST ${I}/changes/run`]: { body: { rowsAffected: 12, ms: 4 } },
		})
		show(true)
		await userEvent.type(
			await screen.findByLabelText('Change in SQL'),
			"UPDATE tasks SET status = 'done' WHERE id < 13",
		)
		await userEvent.click(screen.getByRole('button', { name: 'Try' }))
		await userEvent.click(await screen.findByRole('button', { name: 'Change 12 rows' }))
		expect(calls.find((c) => c.path === `${I}/changes/run`)?.body).toEqual({
			sql: "UPDATE tasks SET status = 'done' WHERE id < 13",
		})
	})

	it("asks for the table's name before changing every row", async () => {
		const calls = mockApi({
			[`GET ${I}/tables`]: TABLES,
			[`GET ${I}/changes`]: { body: OPEN },
			[`POST ${I}/changes/try`]: {
				body: { rowsAffected: 612004, needsTableName: true, table: 'tasks', ms: 90 },
			},
			[`POST ${I}/changes/run`]: { body: { rowsAffected: 612004, ms: 900 } },
		})
		show(true)
		await userEvent.type(await screen.findByLabelText('Change in SQL'), 'DELETE FROM tasks')
		await userEvent.click(screen.getByRole('button', { name: 'Try' }))
		const change = await screen.findByRole('button', { name: 'Change 612004 rows' })
		expect(
			screen.getByText('This changes every row of tasks. Type the table’s name to go on.'),
		).toBeInTheDocument()
		expect(change).toBeDisabled()
		await userEvent.type(screen.getByLabelText('The table’s name'), 'tasks')
		await userEvent.click(change)
		expect(calls.find((c) => c.path === `${I}/changes/run`)?.body).toEqual({
			sql: 'DELETE FROM tasks',
			tableName: 'tasks',
		})
	})

	it('tells others who is changing data', async () => {
		mockApi({
			[`GET ${I}/tables`]: TABLES,
			[`GET ${I}/changes`]: { body: { window: { ...OPEN.window, mine: false } } },
		})
		show(false)
		expect(await screen.findByText('k@example.com is changing data until 14:32.')).toBeInTheDocument()
		expect(screen.queryByLabelText('Change in SQL')).not.toBeInTheDocument()
	})
})

// MariaDB and MySQL (decision 0020; owner, 2026-12-07): Look inside holds
// only Change data, which takes a backup first, and asks when the database
// follows no backup plan.
describe('Look inside a MariaDB database', () => {
	const showMy = () =>
		render(
			<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
				<TooltipProvider>
					<InsidePanel ws="w1" id="pg" title="Shop’s MariaDB" owner mysql open onOpenChange={() => {}} />
				</TooltipProvider>
			</QueryClientProvider>,
		)

	it('shows only Change data, and asks before going on without a backup', async () => {
		let asked = 0
		const calls = mockApi({
			[`GET ${I}/changes`]: { body: { window: null } },
			[`POST ${I}/changes`]: (b) => {
				asked++
				return (b as { goOnWithoutSnapshot?: boolean } | undefined)?.goOnWithoutSnapshot
					? { body: { id: 'w', until: at(14, 32) } }
					: { body: { noBackup: true } }
			},
		})
		showMy()
		expect(await screen.findByText(/Takes a backup first/)).toBeInTheDocument()
		expect(screen.queryByText('Tables, largest first')).not.toBeInTheDocument()
		expect(calls.some((c) => c.path.endsWith('/tables'))).toBe(false)
		await userEvent.click(screen.getByRole('button', { name: 'Allow changes for 15 minutes' }))
		expect(await screen.findByText(/follows no backup plan/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Go on without a backup' }))
		await vi.waitFor(() => expect(asked).toBe(2))
	})
})
