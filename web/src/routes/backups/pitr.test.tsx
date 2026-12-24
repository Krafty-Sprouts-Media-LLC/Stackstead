// Going back to any second on the Backups page (Phase 9 point-in-time, task
// 6; design 4): the app's line says how far its PostgreSQL can go back,
// green while sending, amber once it stopped, and what it says before the
// first base backup and on no policy; Restore offers a second (the window
// in the viewer's zone, the UTC echo, a refused second's words) or a named
// moment, still into a test copy.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { PITRWindow } from '@/api/pitr'
import { agoWords, clockOf, dayTime, refuseSecond, utcEcho, windowLine, zoneName } from '@/api/pitr'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({ ...ME, workspaces: [{ ...ME.workspaces[0], role }] })
const NOW = Date.now()
const iso = (ms: number) => new Date(ms).toISOString()
const DAY = 86_400_000

const FROM = iso(NOW - 5 * DAY)
const TO = iso(NOW - 40_000)
const WINDOW: PITRWindow = {
	on: true,
	from: FROM,
	to: TO,
	sending: true,
	lastSentAt: TO,
	stoppedAt: null,
	waitingFiles: 0,
	waitingBytes: 0,
	copying: false,
	pgWalBytes: 0,
	droppedAt: null,
	generations: [{ id: 'g1', startReason: 'on', startedAt: FROM, endedAt: null, from: FROM, to: TO }],
}

const DB = {
	id: 'd1',
	workspaceId: 'w1',
	environmentId: 'e1',
	projectId: 'p1',
	kind: 'database',
	name: 'telema-db',
	image: 'postgres',
	tag: '18',
	settings: { database: { engine: 'postgres', version: '18', user: 'app', dbName: 'app' } },
	liveSettings: { database: { engine: 'postgres', version: '18', user: 'app', dbName: 'app' } },
	liveImage: 'postgres',
	liveTag: '18',
	status: 'running',
	createdAt: '2026-11-01T10:00:00Z',
	groupId: null,
}
const COVERAGE = {
	services: [
		{
			serviceId: 'd1',
			name: 'telema-db',
			kind: 'database',
			engine: 'postgres',
			projectId: 'p1',
			project: 'Telema',
			env: 'production',
			policyId: 'pol1',
			policy: 'Daily',
			state: 'covered',
			reason: '',
			parts: [{ part: 'database', lastAt: iso(NOW - DAY / 2), held: 1, wanted: 1 }],
			lastOk: iso(NOW - DAY / 2),
			sqliteHint: false,
		},
	],
}
const RUN = {
	id: 'run1',
	serviceId: 'd1',
	service: 'telema-db',
	storageId: 'st1',
	storage: 'R2 main',
	part: 'database',
	status: 'succeeded',
	reason: '',
	snapshotId: 'abcd1234',
	bytes: 2 ** 30,
	kept: false,
	trigger: 'schedule',
	queuedAt: iso(NOW - DAY / 2 - 60_000),
	startedAt: iso(NOW - DAY / 2 - 60_000),
	finishedAt: iso(NOW - DAY / 2),
}
const PROJECTS = {
	body: {
		projects: [
			{
				id: 'p1',
				name: 'Telema',
				createdAt: '2026-11-01T10:00:00Z',
				environments: [
					{
						id: 'e1',
						name: 'production',
						serverId: 's1',
						serverName: 'web-01',
						services: [
							{
								id: 'd1',
								name: 'telema-db',
								kind: 'database',
								status: 'running',
								image: 'postgres',
								tag: '18',
								groupId: null,
							},
						],
					},
				],
			},
		],
	},
}
const MOMENTS = {
	moments: [
		{
			id: 'm1',
			name: 'Before the import',
			at: iso(NOW - DAY),
			by: 'dana',
			automatic: false,
			reachableUntil: iso(NOW + 6 * DAY),
			reachable: true,
		},
	],
}

function api(role: string, win: PITRWindow, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/services/d1`]: { body: DB },
		[`GET ${W}/services/d1/pitr`]: { body: win },
		[`GET ${W}/services/d1/moments`]: { body: MOMENTS },
		[`GET ${W}/services/d1/snapshots`]: { body: { snapshots: [] } },
		[`GET ${W}/projects`]: PROJECTS,
		[`GET ${W}/backups/coverage`]: { body: COVERAGE },
		[`GET ${W}/backups/policies`]: { body: { policies: [] } },
		[`GET ${W}/backups/runs?service=d1&limit=50`]: { body: { runs: [RUN] } },
		[`GET ${W}/backups/runs?limit=500`]: { body: { runs: [RUN] } },
		[`GET ${W}/backups/storages`]: { body: { storages: [] } },
		[`GET ${W}/backups/tests`]: { body: { setting: 'never', next: null, last: null } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		...extra,
	})
}

describe('the window line', () => {
	it('says how far back, green, amber, before the first base backup and on no policy', () => {
		expect(windowLine(WINDOW, NOW)).toEqual({
			tone: 'ok',
			text: `PostgreSQL: any second since ${dayTime(FROM)} · last sent 40 seconds ago`,
		})
		const stopped = { ...WINDOW, sending: false, stoppedAt: iso(NOW - 12 * 60_000) }
		expect(windowLine(stopped, NOW)).toEqual({
			tone: 'warn',
			text: `PostgreSQL: any second from ${dayTime(FROM)} to ${clockOf(TO)} · sending stopped 12 minutes ago`,
		})
		expect(windowLine({ ...WINDOW, from: null, to: null }, NOW)?.text).toBe(
			"Going back to any second starts after tonight's backup.",
		)
		expect(windowLine({ ...WINDOW, generations: [] }, NOW)?.text).toBe(
			'No backup policy covers it, so it cannot go back to any second.',
		)
		expect(windowLine({ ...WINDOW, on: false }, NOW)).toBeNull()
		expect(agoWords(iso(NOW - 3 * 3600e3), NOW)).toBe('3 hours ago')
	})

	it('says why no window opens, in a warning tone when it is a problem (#1949)', () => {
		const none = { ...WINDOW, from: null, to: null }
		expect(windowLine({ ...none, whyNone: 'its base backup is running now.', noneLate: false }, NOW)).toEqual(
			{
				tone: 'none',
				text: 'PostgreSQL: going back to any second is not open yet: its base backup is running now.',
			},
		)
		const failed = { ...none, whyNone: 'its base backup failed at 04:41 UTC: no space left.', noneLate: true }
		expect(windowLine(failed, NOW)).toEqual({
			tone: 'warn',
			text: 'PostgreSQL: going back to any second is not open yet: its base backup failed at 04:41 UTC: no space left.',
		})
		expect(windowLine(failed, NOW, '')?.text).not.toContain("tonight's backup")
		expect(refuseSecond(failed, new Date(NOW))).toBe(
			'It cannot go back to any second yet: its base backup failed at 04:41 UTC: no space left.',
		)
	})

	it('refuses a second outside the window, with the design’s words', () => {
		expect(refuseSecond(WINDOW, new Date(NOW - 6 * DAY))).toBe(
			`That is before the oldest second you can reach (${dayTime(FROM)}).`,
		)
		expect(refuseSecond(WINDOW, new Date(NOW))).toBe(`That is after the newest second sent (${clockOf(TO)}).`)
		expect(refuseSecond(WINDOW, new Date(NOW - DAY))).toBe('')
		expect(utcEcho(new Date('2026-11-24T13:31:58Z'))).toBe(
			'That is 13:31:58 UTC. The copy holds the data as of then, not what was written after it.',
		)
		expect(zoneName(new Date())).toMatch(/^UTC/)
	})
})

describe('Backups page', () => {
	it('shows the line under the app, green while sending', async () => {
		api('developer', WINDOW)
		renderAt('/w1/backups')
		expect(
			await screen.findByText(/PostgreSQL: any second since .* · last sent \d+ seconds ago/),
		).toBeInTheDocument()
	})

	it('turns amber when sending stopped', async () => {
		api('developer', { ...WINDOW, sending: false, stoppedAt: iso(NOW - 12 * 60_000) })
		renderAt('/w1/backups')
		expect(await screen.findByText(/sending stopped 12 minutes ago/)).toBeInTheDocument()
	})
})

/** A second as a datetime-local field takes it, in the viewer's zone. */
const local = (ms: number) => {
	const d = new Date(ms)
	const p = (n: number) => String(n).padStart(2, '0')
	return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

describe('Restore to a second or a moment', () => {
	it('offers a second, echoes it in UTC, refuses one outside the window, and sends the second', async () => {
		const calls = api('developer', WINDOW, {
			[`POST ${W}/backups/restores`]: { body: { id: 'r1', username: 'restore', password: 'pw' } },
			[`GET ${W}/backups/restores/r1`]: {
				body: {
					id: 'r1',
					state: 'preparing',
					parts: ['database'],
					checks: [],
					copies: {},
					members: [],
					alsoAffected: [],
				},
			},
		})
		renderAt('/w1/backups?app=p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Restore' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.click(await within(dialog).findByRole('radio', { name: 'A moment you choose' }))
		expect(
			within(dialog).getByText(/^Any second from .* to \d+ seconds ago, in your time zone \(UTC/),
		).toBeInTheDocument()
		const field = within(dialog).getByLabelText('The second to go back to')
		// Before the oldest second: refused before anything starts.
		await userEvent.type(field, local(NOW - 6 * DAY))
		expect(
			await within(dialog).findByText(/That is before the oldest second you can reach/),
		).toBeInTheDocument()
		expect(within(dialog).getByRole('button', { name: 'Restore into a test copy' })).toBeDisabled()
		// A second in the window: its UTC, and as of then.
		const second = Math.floor((NOW - DAY) / 1000) * 1000
		await userEvent.clear(field)
		await userEvent.type(field, local(second))
		expect(await within(dialog).findByText(utcEcho(new Date(second)))).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Restore into a test copy' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
				serviceId: 'd1',
				storageId: 'st1',
				point: 'second',
				at: iso(second),
				parts: ['database'],
			}),
		)
	})

	it('offers a named moment', async () => {
		const calls = api('developer', WINDOW, {
			[`POST ${W}/backups/restores`]: { body: { id: 'r1', username: 'restore', password: 'pw' } },
			[`GET ${W}/backups/restores/r1`]: {
				body: {
					id: 'r1',
					state: 'preparing',
					parts: ['database'],
					checks: [],
					copies: {},
					members: [],
					alsoAffected: [],
				},
			},
		})
		renderAt('/w1/backups?app=p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Restore' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.click(await within(dialog).findByRole('radio', { name: 'A named moment' }))
		await userEvent.selectOptions(within(dialog).getByLabelText('The named moment'), 'm1')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Restore into a test copy' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST')?.body).toMatchObject({
				point: 'moment',
				moment: 'm1',
				parts: ['database'],
			}),
		)
	})

	it('offers only the backup when it does not keep every change', async () => {
		api('developer', { ...WINDOW, on: false })
		renderAt('/w1/backups?app=p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Restore' }))
		const dialog = await screen.findByRole('dialog')
		await within(dialog).findByRole('button', { name: 'Restore into a test copy' })
		expect(within(dialog).queryByRole('radio', { name: 'A moment you choose' })).not.toBeInTheDocument()
	})
})
