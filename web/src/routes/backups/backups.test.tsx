// Backups, one page (the v6 drawing): one line per app, opening its parts'
// backups in place; viewers read but can't act; restore tests show the last
// result (Phase 8 rest). Storages and the recovery key are in Settings,
// Backups: a storage is unusable until its test passes, a storage near its
// limit warns, and only owners see the recovery key, each time with a fresh
// one-time key.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { fromB64, newPair, toB64, unwrap, wrap } from '@/lib/keywrap'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'
import { keyFromKit } from './KeyChange'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string, instanceAdmin = false) => ({
	...ME,
	user: { ...ME.user, instanceAdmin },
	workspaces: [{ ...ME.workspaces[0], role }],
})

const COVERAGE = {
	services: [
		{
			serviceId: 'a1',
			name: 'shop-web',
			kind: 'app',
			projectId: 'p1',
			project: 'Shop',
			env: 'production',
			policyId: 'pol1',
			policy: 'Daily',
			state: 'one-place',
			reason: 'The latest backup is not in every storage. Access Denied.',
			parts: [{ part: 'volumes', lastAt: '2026-11-17T03:04:00Z', held: 1, wanted: 2 }],
			lastOk: '2026-11-17T03:04:00Z',
			sqliteHint: false,
			places: [
				{ storageId: 's1', storage: 'B2 main', folder: 'shop-backups/stackstead/w1/', host: 'a1' },
				{
					storageId: 's2',
					storage: 'R2 copy',
					folder: 'r2-backups/stackstead/w1/',
					host: 'a1',
					wal: 'r2-backups/stackstead/wal/a1/',
				},
			],
		},
		{
			serviceId: 'd1',
			name: 'shop-db',
			kind: 'database',
			projectId: 'p1',
			project: 'Shop',
			env: 'production',
			policyId: 'pol1',
			policy: 'Daily',
			state: 'late',
			reason: 'Nothing has been backed up recently.',
			parts: [{ part: 'database', lastAt: '2026-11-15T03:00:00Z', held: 0, wanted: 2 }],
			lastOk: '2026-11-15T03:00:00Z',
			sqliteHint: false,
		},
	],
}
const STORAGES = {
	storages: [
		{
			id: 'st1',
			name: 'B2 main',
			endpoint: 's3.example.com',
			bucket: 'shop',
			region: '',
			prefix: '',
			accessKeyId: 'AK1',
			limitBytes: 100 * 2 ** 30,
			usedBytes: 85 * 2 ** 30,
			checkedAt: '2026-11-17T03:00:00Z',
			checkError: '',
			cleanupError: '',
			ready: true,
		},
	],
}

function api(
	role: string,
	extra: Record<string, Reply | ((b: unknown) => Reply | Promise<Reply>)> = {},
	instanceAdmin = false,
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role, instanceAdmin) },
		[`GET ${W}/backups/coverage`]: { body: COVERAGE },
		[`GET ${W}/backups/storages`]: { body: STORAGES },
		[`GET ${W}/backups/policies`]: { body: { policies: [] } },
		[`GET ${W}/backups/runs`]: { body: { runs: [] } },
		[`GET ${W}/backups/key`]: { body: { made: true, holding: [{ id: 's1', name: 'web-01' }], waiting: [] } },
		[`GET ${W}/backups/tests`]: { body: { setting: 'week', next: null, last: null } },
		[`GET ${W}/backups/key/change`]: { body: { change: null } },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		...extra,
	})
}

/** Opens a Settings, Backups line's panel (storages, policies, the key). */
async function panel(line: string) {
	renderAt('/w1/settings/backups')
	const row = await waitFor(() => {
		const el = document.getElementById(`set-${line}`)
		if (!el) throw new Error(`no line ${line}`)
		return el
	})
	await userEvent.click(await within(row).findByRole('button'))
	return screen.findByRole('dialog')
}

describe('Backups', () => {
	it('one line per app, with the reason a part needs you', async () => {
		api('owner')
		renderAt('/w1/backups')
		expect(await screen.findByRole('link', { name: 'Shop' })).toHaveAttribute('href', '/w1/apps/p1')
		const list = screen.getByRole('region', { name: 'What is backed up' })
		expect(within(list).getByText('shop-web, shop-db')).toBeInTheDocument()
		expect(within(list).getByText(/not in every storage/)).toBeInTheDocument()
	})

	it('a night when backups were skipped is not one that finished (#2244)', async () => {
		const none = { ok: 0, failed: 0, skipped: 0 }
		const good = { ok: 20, failed: 0, skipped: 0, finishedAt: '2026-12-24T04:56:00Z' }
		const nights = [...Array(12).fill(none), good, { ok: 2, failed: 3, skipped: 64 }]
		const today = new Date()
		today.setHours(0, 0, 0, 0)
		const at = encodeURIComponent(today.toISOString())
		api('owner', { [`GET ${W}/backups/nights?today=${at}`]: { body: { nights, last: nights[13] } } })
		renderAt('/w1/backups')
		expect(await screen.findByText('3 failed, 64 skipped last night')).toBeInTheDocument()
		expect(screen.getByText(/The last 14 nights: 1 with a backup missed\./)).toBeInTheDocument()
		const bars = within(screen.getByRole('list', { name: 'The last 14 nights' })).getAllByRole('listitem')
		expect(bars[13].getAttribute('aria-label')).toMatch(/: 3 failed, 64 skipped$/)
		expect(bars[12].getAttribute('aria-label')).toMatch(/: all 20 finished$/)
		expect(bars[0].getAttribute('aria-label')).toMatch(/: nothing ran$/)
	})

	it('the 14 nights with where backups go beside the restore test, then one row per app', async () => {
		api('owner')
		renderAt('/w1/backups')
		const list = await screen.findByRole('region', { name: 'What is backed up' })
		expect(await within(list).findAllByRole('article')).toHaveLength(1)
		expect(screen.getByRole('list', { name: 'The last 14 nights' }).children).toHaveLength(14)
		expect(await screen.findByText(/^85 GB in B2 main/)).toBeInTheDocument()
		expect(screen.getByRole('link', { name: /Schedule and storage/ })).toHaveAttribute(
			'href',
			'/w1/settings/backups',
		)
		expect(screen.queryByText(/coming soon/i)).not.toBeInTheDocument()
		expect(screen.queryByLabelText(/Download a dump/)).not.toBeInTheDocument()
	})

	it('narrows to databases or files, and finds an app or a database by name', async () => {
		const services = [
			...COVERAGE.services,
			{ ...COVERAGE.services[0], serviceId: 'a2', name: 'blog-web', projectId: 'p2', project: 'Blog' },
		]
		api('owner', { [`GET ${W}/backups/coverage`]: { body: { services } } })
		renderAt('/w1/backups')
		const list = await screen.findByRole('region', { name: 'What is backed up' })
		await within(list).findByRole('article', { name: 'Blog' })
		await userEvent.click(within(list).getByRole('radio', { name: 'Databases' }))
		expect(within(list).queryByRole('article', { name: 'Blog' })).not.toBeInTheDocument()
		expect(within(list).getByRole('article', { name: 'Shop' })).toBeInTheDocument()
		await userEvent.click(within(list).getByRole('radio', { name: 'File storage' }))
		expect(within(list).getAllByRole('article')).toHaveLength(2)
		const find = screen.getByRole('searchbox', { name: 'Find an app or database' })
		await userEvent.type(find, 'shop-db')
		expect(within(list).queryByRole('article', { name: 'Blog' })).not.toBeInTheDocument()
		await userEvent.type(find, 'zzz')
		expect(within(list).getByText(/^No matching backups\./)).toBeInTheDocument()
	})

	it('the lead is the schedule alone; the nights carry the last-night line and a dashboard tooltip', async () => {
		api('owner')
		renderAt('/w1/backups')
		await screen.findByRole('list', { name: 'The last 14 nights' })
		expect(screen.getByRole('heading', { level: 1, name: 'Backups' }).parentElement).not.toHaveTextContent(
			/Last night every one finished/,
		)
		for (const li of screen.getByRole('list', { name: 'The last 14 nights' }).children)
			expect(li).not.toHaveAttribute('title')
	})

	it('while a backup runs, its Last night cell shows the share done and a meter', async () => {
		const since = new Date(Date.now() - 4000).toISOString()
		api('owner', {
			[`GET ${W}/backups/coverage`]: {
				body: {
					services: COVERAGE.services.map((c) => ({
						...c,
						now: { state: c.serviceId === 'a1' ? 'done' : 'running', since, bytes: 0 },
					})),
				},
			},
		})
		renderAt('/w1/backups')
		const table = await screen.findByRole('region', { name: 'What is backed up' })
		expect(await within(table).findByText('50%')).toBeInTheDocument()
		expect(within(table).getByRole('meter', { name: 'Shop backup' })).toHaveAttribute('aria-valuenow', '50')
	})

	it("an app's line opens its parts' backups in place, one part at a time", async () => {
		api('owner', {
			[`GET ${W}/backups/runs?service=a1&limit=50`]: { body: { runs: [] } },
			[`GET ${W}/backups/runs?service=d1&limit=50`]: { body: { runs: [] } },
		})
		const router = renderAt('/w1/backups')
		await userEvent.click(await screen.findByRole('button', { name: 'Restore' }))
		await waitFor(() => expect(router.state.location.search).toEqual({ app: 'p1' }))
		expect(await screen.findByText('What a backup of shop-web holds')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('radio', { name: 'shop-db' }))
		expect(await screen.findByText('What a backup of shop-db holds')).toBeInTheDocument()
		expect(await screen.findByText(/Nothing has been backed up recently/)).toBeInTheDocument()
	})

	it('a part says where in the bucket its backups are (#1097)', async () => {
		api('viewer', { [`GET ${W}/backups/runs?service=a1&limit=50`]: { body: { runs: [] } } })
		renderAt('/w1/backups?app=p1')
		expect(await screen.findByText('Where in the bucket')).toBeInTheDocument()
		expect(screen.getByText('shop-backups/stackstead/w1/')).toBeInTheDocument()
		expect(screen.getByText('r2-backups/stackstead/wal/a1/')).toBeInTheDocument()
		expect(screen.getByText(/has a README.txt/)).toBeInTheDocument()
	})

	it('a database part opens with its snapshots from before deploys; only admins restore them', async () => {
		const pg = (role: string) =>
			api(role, {
				[`GET ${W}/backups/runs?service=d1&limit=50`]: { body: { runs: [] } },
				[`GET ${W}/services/d1`]: {
					body: {
						id: 'd1',
						name: 'shop-db',
						kind: 'database',
						environmentId: 'e1',
						settings: { database: { engine: 'postgres', version: '18' } },
					},
				},
				[`GET ${W}/databases/d1/snapshots`]: {
					body: {
						snapshots: [
							{
								id: 'sn1',
								databaseId: 'd1',
								deploymentId: 'dep1',
								takenAt: '2026-11-20T10:00:00Z',
								size: 5 * 1024 ** 2,
								pgVersion: '18',
								commit: 'a1b2c3d',
							},
						],
					},
				},
			})
		const calls = pg('admin')
		renderAt('/w1/backups?app=p1&part=shop-db')
		expect(await screen.findByText('What a backup of shop-db holds')).toBeInTheDocument()
		const snaps = await screen.findByRole('region', { name: 'Snapshots before deploys' })
		expect(await within(snaps).findByText('a1b2c3d')).toBeInTheDocument()
		await userEvent.click(within(snaps).getByRole('button', { name: 'Restore' }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.type(within(dialog).getByRole('textbox'), 'shop-db')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Restore' }))
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path.endsWith('/snapshots/sn1/restore'))?.body,
			).toEqual({
				confirm: 'shop-db',
				rollbackApp: false,
			}),
		)
	})

	it('the restore point dialog has Cancel beside Restore into a test copy (#886)', async () => {
		const run = {
			id: 'r1',
			serviceId: 'd1',
			service: 'shop-db',
			storageId: 'st1',
			storage: 'B2 main',
			part: 'shop-db',
			status: 'succeeded',
			reason: '',
			snapshotId: 'sn1',
			bytes: 5 * 1024 ** 2,
			kept: false,
			trigger: 'schedule',
			queuedAt: '2026-11-20T10:00:00Z',
			startedAt: '2026-11-20T10:00:01Z',
			finishedAt: '2026-11-20T10:01:00Z',
		}
		api('admin', {
			[`GET ${W}/backups/runs?service=d1&limit=50`]: { body: { runs: [run] } },
			[`GET ${W}/services/d1`]: {
				body: {
					id: 'd1',
					name: 'shop-db',
					kind: 'database',
					environmentId: 'e1',
					settings: { database: { engine: 'postgres', version: '18' } },
				},
			},
			[`GET ${W}/databases/d1/snapshots`]: { body: { snapshots: [] } },
		})
		renderAt('/w1/backups?app=p1&part=shop-db')
		const restore = await screen.findAllByRole('button', { name: 'Restore' })
		await userEvent.click(restore[0])
		const dialog = await screen.findByRole('dialog', { name: /Restore shop-db/ })
		expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeInTheDocument()
	})

	it('a developer sees the snapshots without Restore', async () => {
		api('developer', {
			[`GET ${W}/backups/runs?service=d1&limit=50`]: { body: { runs: [] } },
			[`GET ${W}/services/d1`]: {
				body: {
					id: 'd1',
					name: 'shop-db',
					kind: 'database',
					settings: { database: { engine: 'postgres', version: '18' } },
				},
			},
			[`GET ${W}/databases/d1/snapshots`]: { body: { snapshots: [] } },
		})
		renderAt('/w1/backups?app=p1&part=shop-db')
		const snaps = await screen.findByRole('region', { name: 'Snapshots before deploys' })
		expect(await within(snaps).findByText(/No snapshots yet/)).toBeInTheDocument()
		expect(within(snaps).queryByRole('button', { name: 'Restore' })).not.toBeInTheDocument()
	})

	it('Back up now shows it running, cannot be pressed twice, then says how it ended (#1095)', async () => {
		let started = false
		let runs = 0
		const since = new Date(Date.now() - 4000).toISOString()
		const cov = () => ({
			body: {
				services: COVERAGE.services.map((c) =>
					c.serviceId === 'a1' && started ? { ...c, now: { state: 'running', since, bytes: 0 } } : c,
				),
			},
		})
		api('owner', {
			[`GET ${W}/backups/coverage`]: cov,
			[`POST ${W}/services/a1/backup/run`]: () => {
				started = true
				runs++
				return { body: { queued: 1 } }
			},
			[`POST ${W}/services/d1/backup/run`]: () => {
				runs++
				return { body: { queued: 1 } }
			},
		})
		renderAt('/w1/backups')
		await userEvent.click(await screen.findByRole('button', { name: 'Back up now' }))
		const busy = await screen.findByRole('button', { name: /Backing up… \d+ s/ })
		expect(busy).toBeDisabled()
		await userEvent.click(busy)
		expect(runs).toBe(2) // one press, both parts; the second press did nothing
	})

	// #1629: a backup whose server has not been given the key says so at once, with the way out, not 0%.
	it('says a backup waits for the backup key, with the reason under What', async () => {
		const since = new Date(Date.now() - 60_000).toISOString()
		const reason =
			'No server that holds the backup key is online (test001 holds it). Give it from your recovery kit in Settings, Backups, or bring test001 online.'
		api('owner', {
			[`GET ${W}/backups/coverage`]: {
				body: {
					services: COVERAGE.services.map((c) => ({
						...c,
						now: { state: 'running', since, bytes: 0, waitingForKey: true, reason },
					})),
				},
			},
		})
		renderAt('/w1/backups')
		expect(await screen.findByText('Waiting for key')).toBeInTheDocument()
		expect(screen.getByText(reason)).toBeInTheDocument()
		expect(screen.queryByText('0%')).not.toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Waiting for the key' })).toBeDisabled()
	})

	it('a backup started by hand that ended says so, with See it (#1095)', async () => {
		const at = new Date(Date.now() - 5000).toISOString()
		api('owner', {
			[`GET ${W}/backups/coverage`]: {
				body: {
					services: COVERAGE.services.map((c) =>
						c.serviceId === 'a1' ? { ...c, now: { state: 'done', at, bytes: 1536 } } : c,
					),
				},
			},
		})
		renderAt('/w1/backups')
		const status = (await screen.findByText(/Backed up, /)).closest('[role="status"]') as HTMLElement
		expect(status).toHaveTextContent('Backed up, 1.5 KB, just now · See it')
		expect(within(status).getByRole('link', { name: 'See it' })).toHaveAttribute('href', '/w1/backups?app=p1')
	})

	it('a viewer sees what is backed up but no Back up now', async () => {
		api('viewer')
		renderAt('/w1/backups')
		expect(await screen.findByRole('link', { name: 'Shop' })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /Back up now/ })).not.toBeInTheDocument()
	})

	it('a passed restore test shows counts and when the next run is due', async () => {
		const ended = new Date(Date.now() - 3 * 86_400_000).toISOString()
		const next = new Date(Date.now() + 4 * 86_400_000).toISOString()
		api('owner', {
			[`GET ${W}/backups/tests`]: {
				body: {
					setting: 'week',
					next,
					last: {
						part: 'database',
						app: 'Telema',
						label: 'PostgreSQL',
						state: 'passed',
						found: { tables: 4 },
						expected: { tables: 4 },
						reason: '',
						endedAt: ended,
					},
				},
			},
		})
		renderAt('/w1/backups')
		expect(await screen.findByText(/Restore test passed, 3 days ago/)).toBeInTheDocument()
		expect(screen.getByText(/Telema's PostgreSQL was restored into a throwaway copy/)).toBeInTheDocument()
		expect(screen.getByText(/its 4 tables counted/)).toBeInTheDocument()
		expect(screen.getByText(/Next in 4 days/)).toBeInTheDocument()
	})

	it('a failed restore test uses the error tone and its reason', async () => {
		api('owner', {
			[`GET ${W}/backups/tests`]: {
				body: {
					setting: 'week',
					next: null,
					last: {
						part: 'database',
						app: 'Telema',
						label: 'PostgreSQL',
						state: 'failed',
						found: { tables: 0 },
						expected: { tables: 4 },
						reason: 'restored, but 0 tables; its backup had 4',
						endedAt: new Date().toISOString(),
					},
				},
			},
		})
		renderAt('/w1/backups')
		expect(await screen.findByText(/Restore test failed/)).toBeInTheDocument()
		expect(screen.getByText(/restored, but 0 tables; its backup had 4/)).toBeInTheDocument()
	})

	it("a part's own failed restore test and its reason are on that part's panel (#1943)", async () => {
		const failed = {
			serviceId: 'd1',
			part: 'database',
			engine: 'redis',
			app: 'Shop',
			label: 'Redis',
			state: 'failed',
			found: { keys: 0 },
			reason: 'The restored copy had no keys; its backup had 12.',
			endedAt: new Date().toISOString(),
		}
		api('admin', {
			[`GET ${W}/backups/tests`]: { body: { setting: 'week', next: null, last: null, parts: [failed] } },
			[`GET ${W}/backups/runs?service=d1&limit=50`]: { body: { runs: [] } },
			[`GET ${W}/services/d1`]: {
				body: {
					id: 'd1',
					name: 'shop-db',
					kind: 'database',
					environmentId: 'e1',
					settings: { database: { engine: 'redis', version: '8' } },
				},
			},
		})
		renderAt('/w1/backups?app=p1&part=d1')
		expect(await screen.findByText(/Restore test failed/)).toBeInTheDocument()
		expect(screen.getByText(/The restored copy had no keys; its backup had 12/)).toBeInTheDocument()
	})

	it('Size is what the backups hold, from the server, with what was new and what is not measured (#1947)', async () => {
		const sized = {
			services: COVERAGE.services.map((c) =>
				c.serviceId === 'a1'
					? { ...c, sizeBytes: 400 * 1024 ** 2, addedBytes: 3 * 1024, unmeasured: 0 }
					: c.serviceId === 'd1'
						? { ...c, sizeBytes: 12 * 1024 ** 2, addedBytes: 2 * 1024, unmeasured: 1 }
						: c,
			),
		}
		api('owner', { [`GET ${W}/backups/coverage`]: { body: sized } })
		renderAt('/w1/backups')
		const table = await screen.findByRole('region', { name: 'What is backed up' })
		expect(
			await within(table).findByText('412 MB saved, 5.0 KB new, 1 part not measured yet'),
		).toBeInTheDocument()
		expect(screen.getByText(/ · 412 MB of app data \(1 part not measured yet\)$/)).toBeInTheDocument()
	})

	it('Test a restore is no longer Coming soon in Settings, Backups', async () => {
		api('owner')
		renderAt('/w1/settings/backups')
		const row = await waitFor(() => {
			const el = document.getElementById('set-bk-test')
			if (!el) throw new Error('no bk-test line')
			return el
		})
		expect(within(row).queryByText('Coming soon')).not.toBeInTheDocument()
		expect(within(row).getByText('Every week')).toBeInTheDocument()
	})

	it('the schedule and storage are in Settings, Backups', async () => {
		api('owner')
		renderAt('/w1/backups')
		expect(await screen.findByRole('link', { name: /Schedule and storage/ })).toHaveAttribute(
			'href',
			'/w1/settings/backups',
		)
	})

	it('Backups has no sections of its own', async () => {
		api('owner')
		renderAt('/w1/backups/storage')
		expect(await screen.findByText('This page is unavailable')).toBeInTheDocument()
	})

	it('a storage over 80% of its limit shows a warning', async () => {
		api('owner')
		const dialog = await panel('bk-store')
		expect(await within(dialog).findByText('B2 main')).toBeInTheDocument()
		expect(within(dialog).getByText(/85\.0 of 100\.0 GB/)).toBeInTheDocument()
		expect(within(dialog).getByText('Nearly full')).toBeInTheDocument()
	})

	it('storages in the side sheet are rows, never a table that scrolls sideways (#1036)', async () => {
		api('owner')
		const dialog = await panel('bk-store')
		const list = await within(dialog).findByRole('list', { name: 'Storages' })
		expect(within(dialog).queryByRole('table')).not.toBeInTheDocument()
		const row = within(list).getAllByRole('listitem')[0]
		expect(within(row).getByText('B2 main')).toBeInTheDocument()
		expect(within(row).getByText(/s3\.example\.com \/ shop/)).toBeInTheDocument()
		// The size keeps its unit on one line, and nothing is clipped or scrolled.
		expect(within(row).getByText(/85\.0 of 100\.0 GB/)).toHaveClass('whitespace-nowrap')
		expect(row.innerHTML).not.toMatch(/truncate|overflow-x-auto/)
	})

	it('a storage whose old points could not be removed says so (#600)', async () => {
		const failing = 'Removing old restore points did not finish: the bucket refused the delete.'
		api('owner', {
			[`GET ${W}/backups/storages`]: {
				body: { storages: [{ ...STORAGES.storages[0], cleanupError: failing }] },
			},
		})
		const dialog = await panel('bk-store')
		expect(await within(dialog).findByText('Old points not removed')).toBeInTheDocument()
		expect(within(dialog).getByText(/the bucket refused the delete\. Backups still work/)).toBeInTheDocument()
	})

	it('a storage whose stored data is damaged says so first (#601)', async () => {
		api('owner', {
			[`GET ${W}/backups/storages`]: {
				body: {
					storages: [
						{
							...STORAGES.storages[0],
							cleanupError: 'Removing old restore points did not finish.',
							damage: 'The stored data is damaged: pack 1a2b not found.',
						},
					],
				},
			},
		})
		const dialog = await panel('bk-store')
		expect(await within(dialog).findByText('Data damaged')).toBeInTheDocument()
		expect(
			within(dialog).getByText(/pack 1a2b not found\. Backups made since may depend on missing data/),
		).toBeInTheDocument()
	})

	it('a storage with a bucket rule that expires backups says so (#777)', async () => {
		const note =
			'A rule on the bucket (tidy-old) expires or deletes objects under stackstead/. Backups made here are at risk.'
		api('owner', {
			[`GET ${W}/backups/storages`]: {
				body: { storages: [{ ...STORAGES.storages[0], expiryState: 'rules', expiryNote: note }] },
			},
		})
		const dialog = await panel('bk-store')
		expect(await within(dialog).findByText('A rule may delete backups')).toBeInTheDocument()
		expect(
			within(dialog).getByText(/A rule on the bucket \(tidy-old\) expires or deletes objects/),
		).toBeInTheDocument()
	})

	it('a storage whose provider cannot list rules says to check by hand (#777)', async () => {
		const note = 'Could not check expiry rules: check by hand that nothing deletes stackstead/.'
		api('owner', {
			[`GET ${W}/backups/storages`]: {
				body: { storages: [{ ...STORAGES.storages[0], expiryState: 'unchecked', expiryNote: note }] },
			},
		})
		const dialog = await panel('bk-store')
		expect(await within(dialog).findByText(note)).toBeInTheDocument()
		expect(within(dialog).getByText('Working')).toBeInTheDocument()
	})

	it('Save and test keeps the dialog open on a bucket rule warning (#777)', async () => {
		api('owner', {
			[`POST ${W}/backups/storages`]: { body: { id: 'st2' } },
			[`POST ${W}/backups/storages/st2/test`]: {
				body: {
					ok: true,
					warning: 'A rule on the bucket (tidy) expires or deletes objects under stackstead/.',
					expiry: 'rules',
				},
			},
		})
		const sheet = await panel('bk-store')
		await userEvent.click(await within(sheet).findByRole('button', { name: /Add storage/ }))
		const dialog = (await screen.findAllByRole('dialog')).at(-1) as HTMLElement
		await userEvent.type(within(dialog).getByLabelText('Name'), 'R2 copy')
		await userEvent.type(within(dialog).getByLabelText('Address'), 'abc.r2.cloudflarestorage.com')
		await userEvent.type(within(dialog).getByLabelText('Bucket'), 'shop-copy')
		await userEvent.type(within(dialog).getByLabelText('Access key ID'), 'AK2')
		await userEvent.type(within(dialog).getByLabelText('Secret key'), 'secret')
		await userEvent.click(within(dialog).getByRole('button', { name: /Save and test/ }))
		expect(await within(dialog).findByText('A bucket rule may delete your backups')).toBeInTheDocument()
		expect(
			within(dialog).getByText(/R2 copy works and is saved\. A rule on the bucket \(tidy\)/),
		).toBeInTheDocument()
	})

	it('add storage stays unusable until its test passes', async () => {
		const tests: unknown[] = []
		api('owner', {
			[`POST ${W}/backups/storages`]: { body: { id: 'st2' } },
			[`POST ${W}/backups/storages/st2/test`]: (b) => {
				tests.push(b)
				return {
					body: { ok: false, message: 'The Access Key Id you provided does not exist in our records.' },
				}
			},
		})
		const sheet = await panel('bk-store')
		await userEvent.click(await within(sheet).findByRole('button', { name: /Add storage/ }))
		const dialog = (await screen.findAllByRole('dialog')).at(-1) as HTMLElement
		await userEvent.type(within(dialog).getByLabelText('Name'), 'R2 copy')
		await userEvent.type(within(dialog).getByLabelText('Address'), 'abc.r2.cloudflarestorage.com')
		await userEvent.type(within(dialog).getByLabelText('Bucket'), 'shop-copy')
		await userEvent.type(within(dialog).getByLabelText('Access key ID'), 'AK2')
		await userEvent.type(within(dialog).getByLabelText('Secret key'), 'secret')
		await userEvent.click(within(dialog).getByRole('button', { name: /Save and test/ }))
		expect(await within(dialog).findByText(/does not exist in our records/)).toBeInTheDocument()
		expect(tests).toHaveLength(1)
	})

	it('a second press updates the storage it saved, never adds another (#1678)', async () => {
		const posts: unknown[] = []
		const puts: unknown[] = []
		let tries = 0
		api('owner', {
			[`POST ${W}/backups/storages`]: (b) => {
				posts.push(b)
				return { body: { id: 'st2' } }
			},
			[`PUT ${W}/backups/storages/st2`]: (b) => {
				puts.push(b)
				return { body: { id: 'st2' } }
			},
			[`POST ${W}/backups/storages/st2/test`]: () =>
				++tries === 1
					? { body: { ok: false, message: 'Wrong key.' } }
					: {
							body: { ok: true, warning: 'Could not check expiry rules: check by hand.', expiry: 'unknown' },
						},
		})
		const sheet = await panel('bk-store')
		await userEvent.click(await within(sheet).findByRole('button', { name: /Add storage/ }))
		const dialog = (await screen.findAllByRole('dialog')).at(-1) as HTMLElement
		await userEvent.type(within(dialog).getByLabelText('Name'), 'R2 copy')
		await userEvent.type(within(dialog).getByLabelText('Address'), 'abc.r2.cloudflarestorage.com')
		await userEvent.type(within(dialog).getByLabelText('Bucket'), 'shop-copy')
		await userEvent.type(within(dialog).getByLabelText('Access key ID'), 'AK2')
		await userEvent.type(within(dialog).getByLabelText('Secret key'), 'secret')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save and test' }))
		expect(await within(dialog).findByText(/Wrong key/)).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save again and test' }))
		expect(await within(dialog).findByText('Expiry rules could not be checked')).toBeInTheDocument()
		expect(posts).toHaveLength(1)
		expect(puts).toHaveLength(1)
		// Saved and working: only Done is offered, so nothing invites a third save.
		expect(within(dialog).getByRole('button', { name: 'Done' })).toBeInTheDocument()
		expect(within(dialog).queryByRole('button', { name: /Save/ })).not.toBeInTheDocument()
	})

	it('the add storage dialog has Cancel beside Save and test (#886)', async () => {
		api('owner')
		const sheet = await panel('bk-store')
		await userEvent.click(await within(sheet).findByRole('button', { name: /Add storage/ }))
		const dialog = await screen.findByRole('dialog', { name: 'Add storage' })
		expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeInTheDocument()
	})

	it('the policy dialog has Cancel beside Save policy (#886)', async () => {
		api('owner')
		const sheet = await panel('bk-policies')
		await userEvent.click(await within(sheet).findByRole('button', { name: 'New policy' }))
		const dialog = await screen.findByRole('dialog', { name: 'New policy' })
		expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeInTheDocument()
	})

	const LONG = {
		id: 'pol9',
		name: 'Long',
		every: 'day',
		hours: 1,
		at: '03:00',
		at2: '',
		days: [],
		monthDay: 0,
		keepHourly: 0,
		keepDaily: 7,
		keepWeekly: 4,
		keepMonthly: 24,
		storageIds: ['s1'],
		isDefault: false,
		services: 2,
	}
	const editLong = async () => {
		const sheet = await panel('bk-policies')
		await userEvent.click(await within(sheet).findByRole('button', { name: 'Edit' }))
		return screen.findByRole('dialog', { name: 'Edit Long' })
	}

	it('#1271: a new schedule keeps the numbers that still fit', async () => {
		api('owner', { [`GET ${W}/backups/policies`]: { body: { policies: [{ ...LONG, keepDaily: 30 }] } } })
		const dialog = await editLong()
		await userEvent.selectOptions(within(dialog).getByLabelText('Runs'), 'week')
		expect(within(dialog).getByLabelText('Monthly')).toHaveValue(24)
		expect(within(dialog).getByLabelText('Weekly')).toHaveValue(4)
		expect(within(dialog).queryByLabelText('Daily')).not.toBeInTheDocument()
		await userEvent.selectOptions(within(dialog).getByLabelText('Runs'), 'day')
		expect(within(dialog).getByLabelText('Monthly')).toHaveValue(24)
		expect(within(dialog).getByLabelText('Daily')).toHaveValue(30)
	})

	const REFUSED = (words: string, tail: string) => ({
		status: 422,
		body: { error: { code: 'invalid', message: `${words} ${tail}` } },
	})

	it('#1271: removing a policy whose default keeps fewer says how many go and asks again', async () => {
		const sent: unknown[] = []
		const words =
			'Daily keeps fewer restore points: about 12 points there are now would be removed at the next backup.'
		api('owner', {
			[`GET ${W}/backups/policies`]: { body: { policies: [LONG] } },
			[`DELETE ${W}/backups/policies/pol9`]: (b) => {
				sent.push(b)
				return (b as { confirmLower?: boolean })?.confirmLower
					? { body: { id: 'pol9' } }
					: REFUSED(words, 'Confirm to remove the policy.')
			},
		})
		const sheet = await panel('bk-policies')
		await userEvent.click(await within(sheet).findByRole('button', { name: 'Remove' }))
		const ask = await screen.findByRole('alertdialog')
		await userEvent.click(within(ask).getByRole('button', { name: 'Remove' }))
		expect(await within(ask).findByText(words)).toBeInTheDocument()
		await userEvent.click(within(ask).getByRole('button', { name: 'Remove and keep fewer' }))
		await waitFor(() => expect(sent).toHaveLength(2))
		expect(sent[1]).toMatchObject({ confirmLower: true })
	})

	it('#1271: moving a part to a policy that keeps fewer asks first', async () => {
		const sent: unknown[] = []
		const words =
			'Short keeps fewer restore points: about 7 points there are now would be removed at the next backup.'
		api('admin', {
			[`GET ${W}/backups/runs?service=a1&limit=50`]: { body: { runs: [] } },
			[`GET ${W}/backups/policies`]: {
				body: {
					policies: [
						{ ...LONG, id: 'pol1', name: 'Daily' },
						{ ...LONG, name: 'Short', keepDaily: 3 },
					],
				},
			},
			[`PUT ${W}/services/a1/backup`]: (b) => {
				sent.push(b)
				return (b as { confirmLower?: boolean }).confirmLower
					? { body: {} }
					: REFUSED(words, 'Confirm to change the policy.')
			},
		})
		renderAt('/w1/backups?app=p1')
		const choice = await screen.findByLabelText('Policy')
		await waitFor(() => expect(within(choice).getByRole('option', { name: 'Short' })).toBeInTheDocument())
		await userEvent.selectOptions(choice, 'pol9')
		const ask = await screen.findByRole('alertdialog')
		expect(ask).toHaveTextContent('about 7 points')
		expect(ask).not.toHaveTextContent('Confirm to')
		await userEvent.click(within(ask).getByRole('button', { name: 'Change policy' }))
		await waitFor(() => expect(sent).toHaveLength(2))
		expect(sent[1]).toMatchObject({ policyId: 'pol9', confirmLower: true })
	})

	it('#1271: a save that keeps fewer points says how many go and asks first', async () => {
		const saved: unknown[] = []
		api('owner', {
			[`GET ${W}/backups/policies`]: { body: { policies: [LONG] } },
			[`POST ${W}/backups/policies/pol9/lowering`]: {
				body: {
					lowers: true,
					removes: 18,
					words:
						'This keeps fewer restore points than before: about 18 points there are now would be removed at the next backup.',
				},
			},
			[`PUT ${W}/backups/policies/pol9`]: (b) => {
				saved.push(b)
				return { body: { id: 'pol9' } }
			},
		})
		const dialog = await editLong()
		const monthly = within(dialog).getByLabelText('Monthly')
		await userEvent.clear(monthly)
		await userEvent.type(monthly, '6')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save policy' }))
		const ask = await screen.findByRole('alertdialog')
		expect(ask).toHaveTextContent('about 18 points')
		expect(saved).toHaveLength(0)
		await userEvent.click(within(ask).getByRole('button', { name: 'Keep fewer' }))
		await waitFor(() => expect(saved).toHaveLength(1))
		expect(saved[0]).toMatchObject({ keepMonthly: 6, confirmLower: true })
	})

	it('#1271: a save the server finds removes points asks too', async () => {
		const saved: { confirmLower?: boolean }[] = []
		const words =
			'This keeps fewer restore points than before: about 4 points there are now would be removed at the next backup.'
		api('owner', {
			[`GET ${W}/backups/policies`]: { body: { policies: [LONG] } },
			[`PUT ${W}/backups/policies/pol9`]: (b) => {
				saved.push(b as { confirmLower?: boolean })
				return (b as { confirmLower?: boolean }).confirmLower
					? { body: { id: 'pol9' } }
					: { status: 422, body: { error: { code: 'invalid', message: `${words} Confirm to save.` } } }
			},
		})
		const dialog = await editLong()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save policy' }))
		const ask = await screen.findByRole('alertdialog')
		expect(ask).toHaveTextContent('about 4 points')
		expect(within(dialog).queryByText(/Confirm to save/)).not.toBeInTheDocument()
		await userEvent.click(within(ask).getByRole('button', { name: 'Keep fewer' }))
		await waitFor(() => expect(saved).toHaveLength(2))
		expect(saved[1]).toMatchObject({ confirmLower: true })
	})

	it('#1271: twice a day suggests hourly keeps, or says one point a day is kept', async () => {
		api('owner', { [`GET ${W}/backups/policies`]: { body: { policies: [LONG] } } })
		const dialog = await editLong()
		await userEvent.type(within(dialog).getByLabelText('And at (UTC), optional'), '15:00')
		expect(within(dialog).getByLabelText('Hourly')).toHaveValue(14)
		const hourly = within(dialog).getByLabelText('Hourly')
		await userEvent.clear(hourly)
		await userEvent.type(hourly, '0')
		expect(within(dialog).getByText(/one point a day is kept/i)).toBeInTheDocument()
	})

	it('#1271: Settings, Kept for asks before keeping fewer nights', async () => {
		const saved: unknown[] = []
		api('owner', {
			[`GET ${W}/backups/policies`]: { body: { policies: [{ ...LONG, isDefault: true, keepDaily: 14 }] } },
			[`POST ${W}/backups/policies/pol9/lowering`]: {
				body: {
					lowers: true,
					removes: 7,
					words: 'This keeps fewer restore points than before: about 7 points.',
				},
			},
			[`PUT ${W}/backups/policies/pol9`]: (b) => {
				saved.push(b)
				return { body: { id: 'pol9' } }
			},
		})
		renderAt('/w1/settings/backups')
		const row = await waitFor(() => {
			const el = document.getElementById('set-bk-keep')
			if (!el) throw new Error('no line')
			return el
		})
		await userEvent.click(within(row).getByText('7 nights'))
		const ask = await screen.findByRole('alertdialog')
		expect(ask).toHaveTextContent('about 7 points')
		expect(saved).toHaveLength(0)
		await userEvent.click(within(ask).getByRole('button', { name: 'Keep fewer' }))
		await waitFor(() => expect(saved).toHaveLength(1))
		expect(saved[0]).toMatchObject({ keepDaily: 7, confirmLower: true })
	})

	it('show recovery key is only for owners', async () => {
		api('admin')
		const dialog = await panel('bk-key')
		expect((await within(dialog).findAllByText(/web-01/))[0]).toBeInTheDocument()
		expect(within(dialog).queryByRole('button', { name: /Show recovery key/ })).not.toBeInTheDocument()
	})

	it('show recovery key sends a fresh one-time public key each time', async () => {
		const keys: string[] = []
		api('owner', {
			[`POST ${W}/backups/key/show`]: (b) => {
				keys.push((b as { publicKey: string }).publicKey)
				return {
					status: 422,
					body: { error: { code: 'invalid', message: 'No server that holds the backup key is online.' } },
				}
			},
		})
		const sheet = await panel('bk-key')
		await userEvent.click(await within(sheet).findByRole('button', { name: /Show recovery key/ }))
		expect(await screen.findByText(/No server that holds the backup key is online/)).toBeInTheDocument()
		await userEvent.click(screen.getAllByRole('button', { name: /Close/ }).at(-1) as HTMLElement)
		await userEvent.click(await within(sheet).findByRole('button', { name: /Show recovery key/ }))
		await waitFor(() => expect(keys).toHaveLength(2))
		expect(atob(keys[0])).toHaveLength(65)
		expect(keys[0]).not.toBe(keys[1])
	})

	it('change the key: password again, the new kit, the kit uploaded again and checked on the server', async () => {
		const newKey = crypto.getRandomValues(new Uint8Array(32))
		const server = await newPair()
		const hexKey = Array.from(newKey, (x) => x.toString(16).padStart(2, '0')).join('')
		const sent: Record<string, unknown>[] = []
		api('owner', {
			[`POST ${W}/backups/key/change`]: async (b) => {
				const body = b as { publicKey: string; password: string }
				sent.push(body)
				const wrapped = await wrap(fromB64(body.publicKey), newKey)
				return {
					body: {
						id: 'c1',
						generation: 2,
						wrapped: toB64(wrapped),
						kit: "Backup key (restic's password): <YOUR KEY>\n",
						checkServer: 's1',
						checkPublicKey: btoa(String.fromCharCode(...server.publicRaw)),
					},
				}
			},
			[`POST ${W}/backups/key/change/confirm`]: async (b) => {
				const body = b as { server: string; candidate: string }
				sent.push(body)
				const got = await unwrap(server.privateKey, server.publicRaw, fromB64(body.candidate))
				return { body: { ok: toB64(got) === toB64(newKey) } }
			},
		})
		const sheet = await panel('bk-key')
		await userEvent.click(await within(sheet).findByRole('button', { name: 'Change the key' }))
		const dialog = await screen.findByRole('dialog', { name: 'Change the key' })
		const make = within(dialog).getByRole('button', { name: 'Make a new key' })
		expect(make).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText('Your password'), 'secret')
		await userEvent.click(make)
		expect(await within(dialog).findByText(new RegExp(hexKey))).toBeInTheDocument()
		expect(sent[0]).toMatchObject({ password: 'secret', rotateAccess: false })
		expect(atob(sent[0].publicKey as string)).toHaveLength(65)
		URL.createObjectURL = () => 'blob:kit'
		URL.revokeObjectURL = () => {}
		await userEvent.click(within(dialog).getByRole('button', { name: 'Download the new kit' }))
		const kit = new File([`Backup key (restic's password): ${hexKey}\n`], 'kit.txt', { type: 'text/plain' })
		await userEvent.upload(within(dialog).getByLabelText('Upload the kit you saved'), kit)
		await waitFor(() => expect(sent).toHaveLength(2))
		expect(sent[1]).toMatchObject({ server: 's1' })
		// The control server is sent the key wrapped to the checking server only.
		expect(JSON.stringify(sent)).not.toContain(hexKey)
	})

	// #1629: no server that holds the key is online, so the waiting one gets
	// it from the recovery kit, wrapped in the browser to its own key only.
	it('gives a waiting server the key from the recovery kit when no holder is online', async () => {
		const theKey = crypto.getRandomValues(new Uint8Array(32))
		const hexKey = Array.from(theKey, (x) => x.toString(16).padStart(2, '0')).join('')
		const serverla = await newPair()
		const sent: Record<string, unknown>[] = []
		api('owner', {
			[`GET ${W}/backups/key`]: {
				body: {
					made: true,
					holding: [{ id: 's0', name: 'test001', online: false }],
					waiting: [
						{
							id: 's2',
							name: 'serverla',
							online: true,
							publicKey: btoa(String.fromCharCode(...serverla.publicRaw)),
						},
					],
				},
			},
			[`POST ${W}/backups/key/give`]: async (b) => {
				const body = b as { server: string; wrapped: string; password: string }
				sent.push(body)
				const got = await unwrap(serverla.privateKey, serverla.publicRaw, fromB64(body.wrapped))
				return { body: { ok: toB64(got) === toB64(theKey) } }
			},
		})
		const sheet = await panel('bk-key')
		expect(await within(sheet).findByText(/no server that holds it is online/)).toBeInTheDocument()
		expect(within(sheet).getByText(/Only test001 holds it/)).toBeInTheDocument()
		await userEvent.click(within(sheet).getByRole('button', { name: 'Give it from your recovery kit' }))
		const dialog = await screen.findByRole('dialog', { name: /Give serverla the key/ })
		const give = within(dialog).getByRole('button', { name: 'Give serverla the key' })
		expect(give).toBeDisabled()
		const kit = new File([`Backup key (restic's password): ${hexKey}\n`], 'kit.txt', { type: 'text/plain' })
		await userEvent.upload(within(dialog).getByLabelText('Your recovery kit'), kit)
		await userEvent.type(within(dialog).getByLabelText('Your password'), 'secret')
		await userEvent.click(give)
		await waitFor(() => expect(sent).toHaveLength(1))
		expect(sent[0]).toMatchObject({ server: 's2', password: 'secret' })
		// Only the wrap leaves the browser, never the key itself.
		expect(JSON.stringify(sent)).not.toContain(hexKey)
	})

	it('offers no kit button while a server that holds the key is online', async () => {
		api('owner', {
			[`GET ${W}/backups/key`]: {
				body: {
					made: true,
					holding: [{ id: 's1', name: 'web-01', online: true }],
					waiting: [{ id: 's2', name: 'serverla', online: true, publicKey: 'AA==' }],
				},
			},
		})
		const sheet = await panel('bk-key')
		expect(await within(sheet).findByText(/shares it within a minute/)).toBeInTheDocument()
		expect(
			within(sheet).queryByRole('button', { name: 'Give it from your recovery kit' }),
		).not.toBeInTheDocument()
	})

	it('a change going on shows each step, storage and database, and cancels', async () => {
		const cancels: unknown[] = []
		api('owner', {
			[`GET ${W}/backups/key/change`]: {
				body: {
					change: {
						id: 'c1',
						state: 'removing',
						fromGeneration: 1,
						toGeneration: 2,
						startedBy: 'ada@example.com',
						rotateAccess: false,
						startedAt: '2026-12-06T03:00:00Z',
						savedAt: '2026-12-06T03:01:00Z',
						switchedAt: '2026-12-06T03:10:00Z',
						platformAt: '2026-12-06T03:20:00Z',
						finishedAt: null,
						message: 'Removing the old key from every storage.',
						cancellable: false,
						storages: [
							{ id: 's1', name: 'B2 main', status: 'removed', newRemoved: false },
							{
								id: 's2',
								name: 'Wasabi',
								status: 'proven',
								newRemoved: false,
								lastError: 'dial tcp: i/o timeout',
								waiting: 'Waiting for Wasabi: it did not answer at 03:30. Trying again every 10 minutes.',
							},
						],
						databases: [
							{ serviceId: 'd1', name: 'shop-db', switchedAt: '2026-12-06T03:10:00Z', baseAt: null },
						],
					},
				},
			},
			[`POST ${W}/backups/key/change/cancel`]: (b) => {
				cancels.push(b)
				return { body: { ok: true } }
			},
		})
		const sheet = await panel('bk-key')
		expect(await within(sheet).findByText('Removing the old key from every storage.')).toBeInTheDocument()
		await userEvent.click(within(sheet).getByRole('button', { name: 'Key change going on' }))
		const dialog = await screen.findByRole('dialog', { name: 'Change the key' })
		expect(within(dialog).getByText('Old key removed')).toBeInTheDocument()
		expect(within(dialog).getByText(/Waiting for Wasabi/)).toBeInTheDocument()
		expect(within(dialog).getByText('Waiting for its first base backup')).toBeInTheDocument()
		// Past the proof, the change only finishes: no Cancel, no new start.
		expect(within(dialog).queryByRole('button', { name: 'Cancel the change' })).not.toBeInTheDocument()
		expect(within(dialog).queryByRole('button', { name: 'Make a new key' })).not.toBeInTheDocument()
	})
})

describe('keyFromKit', () => {
	it('reads the key line of a kit, and nothing else', () => {
		const k = keyFromKit(`x\nBackup key (restic's password): ${'ab'.repeat(32)}\n`)
		expect(k && Array.from(k)).toEqual(Array(32).fill(0xab))
		expect(keyFromKit("Backup key (restic's password): <YOUR KEY>")).toBeNull()
	})
})

const DELETED = {
	apps: [
		{
			id: 'da1',
			projectId: 'p9',
			name: 'Booking',
			description: '',
			deletedAt: '2026-11-30T10:00:00Z',
			deletedBy: 'ada@example.com',
			keepUntil: '2026-12-30T10:00:00Z',
			state: 'kept',
			deleteNow: false,
			points: 9,
			bytes: 2 * 1024 ** 3,
			newest: '2026-11-30T03:00:00Z',
			parts: [
				{ id: 'x1', name: 'web', kind: 'app', environment: 'production', parts: ['volumes', 'settings'] },
				{
					id: 'x2',
					name: 'db',
					kind: 'database',
					environment: 'production',
					engine: 'postgres',
					parts: ['database'],
				},
			],
			restore: null,
		},
	],
}

describe('Deleted apps on Backups (#1031)', () => {
	it('lists a deleted app with until when its backups are kept, and Restore into a new app for admins', async () => {
		api('admin', { [`GET ${W}/backups/deleted`]: { body: DELETED } })
		renderAt('/w1/backups')
		const list = await screen.findByRole('region', { name: 'Deleted apps' })
		expect(within(list).getByText('Booking')).toBeInTheDocument()
		expect(within(list).getByText(/web, db: 9 restore points, 2 GB/)).toBeInTheDocument()
		expect(within(list).getByText(/Kept until [A-Z][a-z]{2} \d{1,2}/)).toBeInTheDocument()
		expect(within(list).getByRole('button', { name: 'Restore into a new app' })).toBeInTheDocument()
	})

	it('a developer sees the deleted app but cannot restore it', async () => {
		api('developer', { [`GET ${W}/backups/deleted`]: { body: DELETED } })
		renderAt('/w1/backups')
		const list = await screen.findByRole('region', { name: 'Deleted apps' })
		expect(within(list).queryByRole('button', { name: 'Restore into a new app' })).toBeNull()
	})

	it('restoring never takes a name in use: it suggests another and sends the one chosen', async () => {
		let sent: unknown
		api('admin', {
			[`GET ${W}/backups/deleted`]: { body: DELETED },
			[`GET ${W}/projects`]: { body: { projects: [{ id: 'p1', name: 'Booking', environments: [] }] } },
			[`POST ${W}/backups/deleted/da1/restore`]: (b) => {
				sent = b
				return { body: { id: 'r1', projectId: 'p2', name: 'Booking restored' } }
			},
		})
		renderAt('/w1/backups')
		const list = await screen.findByRole('region', { name: 'Deleted apps' })
		await userEvent.click(within(list).getByRole('button', { name: 'Restore into a new app' }))
		const dialog = await screen.findByRole('dialog')
		const name = within(dialog).getByLabelText('Name of the new app')
		await waitFor(() => expect(name).toHaveValue('Booking restored'))
		await userEvent.clear(name)
		await userEvent.type(name, 'booking')
		expect(within(dialog).getByText(/already exists. Choose another name/)).toBeInTheDocument()
		expect(within(dialog).getByRole('button', { name: 'Restore into a new app' })).toBeDisabled()
		await userEvent.clear(name)
		await userEvent.type(name, 'Booking again')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Restore into a new app' }))
		await waitFor(() => expect(sent).toEqual({ name: 'Booking again' }))
	})

	it('shows nothing when no deleted app has backups', async () => {
		api('owner', { [`GET ${W}/backups/deleted`]: { body: { apps: [] } } })
		renderAt('/w1/backups')
		await screen.findByRole('region', { name: 'What is backed up' })
		expect(screen.queryByRole('region', { name: 'Deleted apps' })).toBeNull()
	})
})
