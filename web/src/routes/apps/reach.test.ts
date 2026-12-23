// An app whose server visitors cannot reach says "Running, but visitors
// cannot reach it" (#455), from the server's open "unreachable" outage.
import { describe, expect, it } from 'vitest'
import type { Alert } from '@/api/alerts'
import { appState } from '@/routes/apps/app-state'
import {
	healthLine,
	partBackups,
	partsOnServer,
	partTrouble,
	silentServers,
	type Trouble,
	unreachableServers,
} from '@/routes/apps/trouble'
import { sideApps } from '@/shell/side-lists'

const alert = (over: Partial<Alert>): Alert => ({
	id: 'a1',
	kind: 'unreachable',
	subjectKind: 'server',
	subjectId: 'sv1',
	serviceId: null,
	name: 'ss1',
	severity: 'outage',
	state: 'open',
	openedAt: '2026-11-24T12:00:00Z',
	resolvedAt: null,
	snoozedUntil: null,
	snoozedTillResolved: false,
	title: 'ss1 does not answer from outside on ports 80 and 443',
	what: '',
	matters: '',
	todo: '',
	detail: '',
	link: '',
	...over,
})

describe('an app on a server visitors cannot reach', () => {
	it('knows the servers from their open outage only', () => {
		expect([...unreachableServers([alert({})])]).toEqual(['sv1'])
		// Tell me today: nothing on it has an address yet, so no app is affected.
		expect(unreachableServers([alert({ severity: 'action' })]).size).toBe(0)
		expect(unreachableServers([alert({ state: 'resolved' })]).size).toBe(0)
		expect(unreachableServers([alert({ kind: 'server-silent' })]).size).toBe(0)
	})

	it('says an app never deployed is not deployed yet, never Running (#1018)', () => {
		const parts = [
			{ id: 'app', status: 'new' },
			{ id: 'nginx', status: 'new' },
		]
		expect(appState(parts, new Map(), true)).toEqual({ tone: 'off', word: 'Not deployed yet' })
	})

	it('says a never-deployed app with trouble is a failed first deploy (#1026)', () => {
		const parts = [
			{ id: 'app', status: 'new' },
			{ id: 'nginx', status: 'new' },
		]
		const trouble = new Map<string, Trouble>([['app', { tone: 'err', why: 'x', deployFailed: true }]])
		expect(appState(parts, trouble, true)).toEqual({ tone: 'err', word: 'First deploy failed' })
	})

	it('does not call an advisory alert a failed first deploy (#1032)', () => {
		const parts = [{ id: 'app', status: 'new' }]
		const trouble = new Map<string, Trouble>([['app', { tone: 'warn', why: 'x' }]])
		expect(appState(parts, trouble)).toEqual({ tone: 'off', word: 'Not deployed yet' })
	})

	it('keeps the failed deploy mark when an alert on the part came first (#1032)', () => {
		const dep = (status: string) =>
			({ status, serviceIds: ['app'] }) as unknown as Parameters<typeof partTrouble>[1][number]
		const got = partTrouble([alert({ kind: 'disk', serviceId: 'app', severity: 'outage' })], [dep('failed')])
		expect(got.get('app')?.deployFailed).toBe(true)
		expect(
			partTrouble([alert({ serviceId: 'app', severity: 'advisory' })], []).get('app')?.deployFailed,
		).toBeFalsy()
	})

	it('says Running, but visitors cannot reach it', () => {
		const parts = [{ id: 'web', status: 'running' }]
		expect(appState(parts, new Map(), true)).toEqual({
			tone: 'warn',
			word: 'Running, but visitors cannot reach it',
		})
		expect(appState(parts, new Map(), false)).toEqual({ tone: 'ok', word: 'Running' })
		// A part in trouble says more, and keeps its word.
		expect(appState(parts, new Map([['web', { tone: 'err', why: 'x' }]]), true).word).toBe(
			'Running, 1 part needs you',
		)
	})
})

describe('backup problems are amber, never a part failing (#1637)', () => {
	const backup = (id: string, kind = 'backup-failing') =>
		alert({
			id: `a-${id}`,
			kind,
			serviceId: id,
			severity: 'action',
			subjectKind: 'service',
			title: 'Backup failing',
		})
	const parts = ['worker', 'web', 'redis', 'mariadb'].map((id) => ({ id, status: 'running' }))

	it("leaves backup alerts out of a part's trouble and notes them apart", () => {
		const alerts = parts.map((p) => backup(p.id))
		expect(partTrouble(alerts, []).size).toBe(0)
		expect(partBackups(alerts).size).toBe(4)
		// A crashing part is still trouble, red, whatever its backups say.
		const mixed = [
			...alerts,
			alert({ kind: 'crashing', serviceId: 'web', severity: 'outage', title: 'web crashing' }),
		]
		expect(partTrouble(mixed, []).get('web')?.tone).toBe('err')
	})

	it('keeps an app whose four parts run at Running, with an amber note', () => {
		const backups = partBackups(parts.map((p) => backup(p.id)))
		expect(appState(parts, partTrouble([], []), false, backups)).toEqual({
			tone: 'ok',
			word: 'Running',
			note: 'backups failing',
		})
	})

	it('says waiting when every backup problem only awaits the key', () => {
		const backups = partBackups(parts.map((p) => backup(p.id, 'backup-key-waiting')))
		expect(appState(parts, new Map(), false, backups).note).toBe('backups waiting')
	})

	it('still turns red for a part in trouble, and keeps the note', () => {
		const backups = partBackups([backup('web')])
		const st = appState(parts, new Map([['web', { tone: 'err', why: 'x' }]]), false, backups)
		expect(st).toMatchObject({ tone: 'err', word: 'Running, 1 part needs you', note: 'backups failing' })
	})
})

describe('restore-test problems are amber, never a part failing (#1651)', () => {
	const test = (id: string, kind: string) =>
		alert({
			id: `a-${id}-${kind}`,
			kind,
			serviceId: id,
			severity: 'action',
			subjectKind: 'service',
			title: 'Restore test problem',
		})
	const parts = ['web', 'mariadb'].map((id) => ({ id, status: 'running' }))

	it.each([
		['restore-test-failed', 'restore test failing'],
		['restore-test-none', 'no recent restore test'],
		['restore-test-skipped', 'restore test skipped'],
	])('keeps %s out of part trouble, said as %s', (kind, note) => {
		const alerts = [test('mariadb', kind)]
		expect(partTrouble(alerts, []).size).toBe(0)
		expect(partBackups(alerts).size).toBe(1)
		expect(appState(parts, partTrouble(alerts, []), false, partBackups(alerts))).toEqual({
			tone: 'ok',
			word: 'Running',
			note: note,
		})
	})

	it('still says backups failing when a backup also fails', () => {
		const alerts = [test('mariadb', 'restore-test-failed'), test('mariadb', 'backup-failing')]
		expect(appState(parts, new Map(), false, partBackups(alerts)).note).toBe('backups failing')
	})
})

describe('an outside part (#1712)', () => {
	it('never makes the app need you: it is not on a server', () => {
		const parts = [
			{ id: 'web', status: 'running' },
			{ id: 'files', status: 'outside' },
		]
		expect(appState(parts, new Map())).toEqual({ tone: 'ok', word: 'Running' })
	})
	it('alone, the app has nothing on a server yet', () => {
		expect(appState([{ id: 'files', status: 'outside' }], new Map())).toEqual({
			tone: 'off',
			word: 'Nothing in it yet',
		})
	})
})

describe('a part Stackstead holds stopped (#1712)', () => {
	// A part kept stopped after a conversion can stay so for good: like a
	// stopped part, it never takes the app's state from the others (review).
	it('beside running parts, the app still runs', () => {
		const parts = [
			{ id: 'web', status: 'paused' },
			{ id: 'db', status: 'running' },
		]
		expect(appState(parts, new Map())).toEqual({ tone: 'ok', word: 'Running' })
	})
	it('all of them held, the app says so', () => {
		expect(appState([{ id: 'web', status: 'paused' }], new Map())).toEqual({
			tone: 'off',
			word: 'Held stopped by Stackstead',
		})
	})
	it('a failing part still comes first', () => {
		const parts = [
			{ id: 'web', status: 'paused' },
			{ id: 'worker', status: 'failed' },
		]
		expect(appState(parts, new Map()).tone).toBe('err')
	})
})

describe('the healthy line says only what is so (#1712)', () => {
	const p = (name: string, status: string, healthKind?: string, kind = 'app') => ({
		name,
		status,
		healthKind,
		kind,
	})
	it('every part runs and has a check', () => {
		expect(healthLine([p('web', 'running', 'http'), p('pg', 'running', 'exec', 'database')])).toBe(
			'Every part runs and answers its health check',
		)
	})
	it('no part has a check: it only says they run', () => {
		expect(healthLine([p('web', 'running', 'stays-up'), p('worker', 'running')])).toBe('Every part runs')
	})
	it('names the parts that answer a check when only some have one', () => {
		expect(healthLine([p('web', 'running', 'http'), p('worker', 'running', 'stays-up')])).toBe(
			'Every part runs; web answers its health check',
		)
		expect(
			healthLine([
				p('web', 'running', 'http'),
				p('api', 'running', 'tcp'),
				p('worker', 'running', 'stays-up'),
			]),
		).toBe('Every part runs; web and api answer their health checks')
	})
	it('speaks of several running parts in the plural (review)', () => {
		expect(
			healthLine([p('web', 'running', 'http'), p('api', 'running', 'tcp'), p('worker', 'stopped', 'http')]),
		).toBe('2 of 3 parts run and answer their health checks; worker is stopped')
	})
	it('says a held part is held by Stackstead', () => {
		expect(healthLine([p('web', 'running', 'http'), p('old', 'paused')])).toBe(
			'1 of 2 parts runs and answers its health check; old is held stopped by Stackstead',
		)
	})
	it('names a part that does not run, and leaves outside parts out', () => {
		expect(
			healthLine([
				p('web', 'running', 'http'),
				p('pg', 'stopped', 'exec', 'database'),
				p('cron', 'new'),
				p('Files', 'outside', undefined, 'outside'),
			]),
		).toBe('1 of 3 parts runs and answers its health check; pg is stopped and cron is not deployed yet')
	})
})

describe('a part on a silent server (#1712)', () => {
	it('is not known, never running', () => {
		expect(appState([{ id: 'web', status: 'unknown' }], new Map())).toEqual({
			tone: 'warn',
			word: 'Not known: its server is not reporting',
		})
	})
})

describe('nothing runs: never "Running" (#1716)', () => {
	it('held by Stackstead, the rest stopped', () => {
		expect(
			appState(
				[
					{ id: 'web', status: 'paused' },
					{ id: 'db', status: 'stopped' },
				],
				new Map(),
			),
		).toEqual({ tone: 'off', word: 'Held stopped by Stackstead' })
	})
	it('every part stopped', () => {
		expect(
			appState(
				[
					{ id: 'web', status: 'stopped' },
					{ id: 'db', status: 'new' },
				],
				new Map(),
			),
		).toEqual({ tone: 'off', word: 'Stopped' })
	})
})

describe('nothing runs, but a part needs you: never "Running" (#1744)', () => {
	const trouble = new Map([['db', { tone: 'err' as const, why: 'Its last deploy failed' }]])
	it('held by Stackstead, and a stopped part with trouble', () => {
		expect(
			appState(
				[
					{ id: 'web', status: 'paused' },
					{ id: 'db', status: 'stopped' },
				],
				trouble,
			),
		).toEqual({ tone: 'err', word: 'Held stopped by Stackstead, 1 part needs you' })
	})
	it('every part stopped, two with trouble', () => {
		expect(
			appState(
				[
					{ id: 'web', status: 'failed' },
					{ id: 'db', status: 'stopped' },
				],
				trouble,
			),
		).toEqual({ tone: 'err', word: 'Stopped, 2 parts need you' })
	})
	it('a part still running keeps "Running"', () => {
		expect(
			appState(
				[
					{ id: 'web', status: 'running' },
					{ id: 'db', status: 'stopped' },
				],
				trouble,
			),
		).toEqual({ tone: 'err', word: 'Running, 1 part needs you' })
	})
})

describe('a silent server leaves known states as they are (#1716)', () => {
	const silent = [alert({ kind: 'server-silent', subjectId: 'sv1' })]
	it('only what the server reports turns unknown', () => {
		const parts = [
			{ kind: 'app', status: 'running' },
			{ kind: 'app', status: 'new' },
			{ kind: 'database', status: 'stopped' },
			{ kind: 'app', status: 'paused' },
			{ kind: 'outside', status: 'outside' },
		]
		expect(partsOnServer(parts, silent, 'sv1').map((x) => x.status)).toEqual([
			'unknown',
			'new',
			'stopped',
			'paused',
			'outside',
		])
		expect(partsOnServer(parts, silent, 'sv2').map((x) => x.status)).toEqual(parts.map((x) => x.status))
	})
	it('the Apps list and the sidebar say so too', () => {
		expect(silentServers(silent).has('sv1')).toBe(true)
		const project = {
			id: 'p1',
			name: 'Shop',
			createdAt: '2026-11-01T10:00:00Z',
			environments: [
				{
					id: 'e1',
					name: 'production',
					production: true,
					serverId: 'sv1',
					serverName: 'ss1',
					services: [{ id: 'web', name: 'web', kind: 'app', status: 'running', image: 'x', groupId: null }],
				},
			],
		}
		const [side] = sideApps([project] as never, new Map(), [], new Set(), new Map(), silentServers(silent))
		expect(side.word).toBe('Not known: its server is not reporting')
	})
})
