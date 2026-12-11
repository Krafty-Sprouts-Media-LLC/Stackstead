// Make it a managed database (#1567): the Settings line in each state, and
// the sheet: it looks inside the part, gives each app its database, adds
// extra apps to stop, and refuses when the look says why not.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import {
	ConvertDialog,
	type ConvertRun,
	convertLine,
	releaseLine,
	sqlImage,
} from '@/routes/apps/part/database/Convert'
import { mockApi } from '@/test/app'

const P = '/api/v1/workspaces/w1/services/p1'

const LOOK = {
	partId: 'p1',
	name: 'shopdb',
	engine: 'mariadb',
	rootKnown: true,
	apps: [
		{ id: 'a1', name: 'web', names: ['WORDPRESS_DB_HOST'], database: 'wordpress' },
		{ id: 'a2', name: 'worker', names: ['DB_HOST'] },
	],
	refused: [],
	newName: 'shopdb-managed',
	version: '11.4.5',
	line: '11.4',
	databases: [
		{ name: 'wordpress', bytes: 50 << 20 },
		{ name: 'stats', bytes: 1 << 20 },
	],
	bytes: 51 << 20,
	minutes: 2,
}

function open(look: object) {
	const calls = mockApi({
		[`POST ${P}/convert/look`]: { body: look },
		[`POST ${P}/convert`]: { body: { converting: true, runId: 'r1', newName: 'shopdb-managed' } },
		[`GET ${P}/convert`]: { body: { run: null } },
	})
	const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
	render(
		<QueryClientProvider client={qc}>
			<ConvertDialog
				ws="w1"
				part={{ id: 'p1', name: 'shopdb' }}
				others={[
					{
						id: 'p1',
						name: 'shopdb',
						kind: 'app',
						status: 'running',
						image: 'mariadb',
						tag: '11.4',
						groupId: null,
					},
					{
						id: 'a1',
						name: 'web',
						kind: 'app',
						status: 'running',
						image: 'wordpress',
						tag: '6',
						groupId: null,
					},
					{
						id: 'a2',
						name: 'worker',
						kind: 'app',
						status: 'running',
						image: 'wordpress',
						tag: '6',
						groupId: null,
					},
					{
						id: 'a3',
						name: 'cron',
						kind: 'app',
						status: 'running',
						image: 'wordpress',
						tag: '6',
						groupId: null,
					},
				]}
				open
				onOpenChange={() => {}}
			/>
		</QueryClientProvider>,
	)
	return calls
}

describe('the sheet', () => {
	it('gives each app its database, adds an app to stop, and starts', async () => {
		const calls = open(LOOK)
		expect(await screen.findByText(/becomes the managed database/)).toBeInTheDocument()
		expect(screen.getByText('shopdb-managed')).toBeInTheDocument()
		const go = screen.getByRole('button', { name: 'Make it managed' })
		// worker names no database and there are two: it must be given one first.
		expect(go).toBeDisabled()
		await userEvent.click(screen.getByRole('combobox', { name: "worker's database" }))
		await userEvent.click(await screen.findByRole('option', { name: /^wordpress/ }))
		// cron is not among the part's apps: it may be stopped too.
		await userEvent.click(screen.getByRole('checkbox', { name: 'cron' }))
		expect(screen.getByText(/web, worker, cron stop until it is done/)).toBeInTheDocument()
		expect(go).toBeEnabled()
		await userEvent.click(go)
		const start = calls.find((c) => c.method === 'POST' && c.path === `${P}/convert`)
		expect(start?.body).toEqual({ databases: { wordpress: ['a1', 'a2'] }, stop: ['a3'] })
	})

	it('says why it cannot, and offers nothing to start', async () => {
		open({
			...LOOK,
			refused: ["Root did not sign in to the database: Access denied for user 'root'@'localhost'"],
		})
		expect(await screen.findByText(/Root did not sign in/)).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Make it managed' })).toBeDisabled()
	})
})

describe('the Settings line', () => {
	const run = (over: Partial<ConvertRun>): ConvertRun => ({
		id: 'r1',
		state: 'running',
		step: 4,
		stepName: 'the copy and the checks',
		reason: '',
		newName: 'shopdb-managed',
		startedAt: '2026-12-08T10:00:00Z',
		endedAt: null,
		keptUntil: null,
		...over,
	})

	it('offers the sheet to admins only', () => {
		expect(convertLine({ run: null, admin: true, open: () => {} }).run).toBeDefined()
		const dev = convertLine({ run: null, admin: false, open: () => {} })
		expect(dev.run).toBeUndefined()
		expect(dev.readonly).toMatch(/owner or admin/)
	})

	it('follows a run, then says what it became', () => {
		expect(convertLine({ run: run({}), admin: true, open: () => {} }).type).toBe('info')
		const done = convertLine({
			run: run({ state: 'passed', endedAt: '2026-12-08T10:05:00Z', keptUntil: '2027-01-07T10:05:00Z' }),
			admin: true,
			open: () => {},
		})
		expect(String(done.note)).toMatch(/Became the managed database shopdb-managed/)
		expect(String(done.hint)).toMatch(/kept stopped with its data/)
	})

	it('offers again after an undone try, with its reason', () => {
		const l = convertLine({
			run: run({ state: 'failed', reason: 'a table has 3 rows, the old one 4' }),
			admin: true,
			open: () => {},
		})
		expect(l.cta).toBe('Try again…')
		expect(String(l.hint)).toMatch(/3 rows/)
	})
})

describe('sqlImage', () => {
	it('knows MariaDB and MySQL images by name only', () => {
		for (const i of [
			'mariadb',
			'mariadb:11.8',
			'docker.io/library/mysql:8.4',
			'bitnami/mariadb:11',
			'percona/percona-server:8.0',
		])
			expect(sqlImage(i)).toBe(true)
		for (const i of ['wordpress:6', 'postgres:18', 'percona:8', 'ghcr.io/acme/mariadb-backup:1', ''])
			expect(sqlImage(i)).toBe(false)
	})
})

describe('an undone run not yet writable (#1541)', () => {
	const stuck: ConvertRun = {
		id: 'r1',
		state: 'failed',
		step: 4,
		stepName: 'the copy and the checks',
		reason: 'shopdb could not be made writable again yet (Access denied)',
		newName: 'shopdb-managed',
		startedAt: '2026-12-08T10:00:00Z',
		endedAt: '2026-12-08T10:05:00Z',
		keptUntil: null,
		writableLeft: true,
	}
	it('lets an owner say it is writable again, and only an owner', () => {
		const said: string[] = []
		const own = convertLine({
			run: stuck,
			admin: true,
			owner: true,
			open: () => {},
			writable: () => said.push('yes'),
		})
		expect(own.cta).toBe('It is writable again…')
		expect(String(own.hint)).toMatch(/Access denied/)
		own.run?.()
		expect(said).toEqual(['yes'])
		const adm = convertLine({
			run: stuck,
			admin: true,
			owner: false,
			open: () => {},
			writable: () => said.push('no'),
		})
		expect(adm.run).toBeUndefined()
		expect(adm.readonly).toMatch(/owner/)
	})
})

describe('an undone run whose helper may still hold the part (#1574)', () => {
	const undone: ConvertRun = {
		id: 'r2',
		state: 'failed',
		step: 4,
		stepName: 'the copy and the checks',
		reason: 'The copy did not match.',
		newName: 'shopdb-managed',
		startedAt: '2026-12-08T10:00:00Z',
		endedAt: '2026-12-08T10:05:00Z',
		keptUntil: null,
	}
	it('lets an owner ask the helper to let go, and only an owner', () => {
		const said: string[] = []
		const own = releaseLine({ run: undone, owner: true, release: () => said.push('yes') })
		expect(own?.cta).toBe('Let the helper start it…')
		own?.run?.()
		expect(said).toEqual(['yes'])
		const adm = releaseLine({ run: undone, owner: false, release: () => said.push('no') })
		expect(adm?.run).toBeUndefined()
		expect(adm?.readonly).toMatch(/owner/)
	})
	it('shows nothing while no run, a running or passed run, or a retry for writable is under way', () => {
		const rel = () => {}
		expect(releaseLine({ run: null, owner: true, release: rel })).toBeNull()
		expect(releaseLine({ run: { ...undone, state: 'running' }, owner: true, release: rel })).toBeNull()
		expect(releaseLine({ run: { ...undone, state: 'passed' }, owner: true, release: rel })).toBeNull()
		expect(releaseLine({ run: { ...undone, writableLeft: true }, owner: true, release: rel })).toBeNull()
	})
})
