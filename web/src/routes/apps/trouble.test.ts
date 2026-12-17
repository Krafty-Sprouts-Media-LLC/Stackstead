// Tests for which parts are in trouble and why (#1199): a failed deploy marks
// only the part whose own start failed, or one that runs nothing because of
// it; a later deploy that went live clears it; an alert says its own title.
import { describe, expect, it } from 'vitest'
import type { Alert } from '@/api/alerts'
import type { WorkspaceDeployment } from '@/api/apps'
import { alertStrip, backupGroups, groupStrips, partBackups, partTrouble } from '@/routes/apps/trouble'

const dep = (over: Partial<WorkspaceDeployment>) =>
	({ id: 'd', status: 'succeeded', serviceIds: [], ...over }) as WorkspaceDeployment

describe('parts in trouble', () => {
	it('a failed deploy marks only the part whose own start failed', () => {
		const failed = dep({
			id: 'd1',
			status: 'failed',
			serviceIds: ['postgres', 'redis', 'web', 'worker'],
			partStates: { web: 'failed' },
		})
		const got = partTrouble([], [failed])
		expect(got.get('web')).toMatchObject({ tone: 'err', why: 'Its last start failed', deployFailed: true })
		for (const id of ['postgres', 'redis', 'worker']) expect(got.has(id)).toBe(false)
	})

	it('a later deploy of the app parts only leaves no part red, and the databases are not marked', () => {
		const failed = dep({
			id: 'd1',
			status: 'failed',
			serviceIds: ['postgres', 'redis', 'web', 'worker'],
			partStates: { web: 'failed' },
		})
		const live = dep({ id: 'd2', status: 'succeeded', serviceIds: ['web', 'worker'] })
		expect(partTrouble([], [live, failed]).size).toBe(0)
	})

	it('a part that runs nothing because a first deploy failed elsewhere says the deploy failed', () => {
		const failed = dep({
			id: 'd1',
			status: 'failed',
			serviceIds: ['db', 'web'],
			partStates: { web: 'failed', db: 'notStarted' },
		})
		const got = partTrouble([], [failed])
		expect(got.get('db')).toMatchObject({ tone: 'err', why: 'Its last deploy failed', deployFailed: true })
		expect(got.get('web')?.why).toBe('Its last start failed')
	})

	it("an open alert says the alert's own words", () => {
		const a = {
			state: 'open',
			serviceId: 'web',
			severity: 'outage',
			title: 'web does not answer on /health',
		} as Alert
		expect(partTrouble([a], []).get('web')).toMatchObject({
			tone: 'err',
			why: 'web does not answer on /health',
		})
	})
})

/** An open alert on a part, the fields grouping reads. */
const al = (id: string, kind: string, name: string, detail = 'no key') =>
	({
		id,
		kind,
		name,
		serviceId: id,
		state: 'open',
		severity: 'action',
		title: `${kind}: ${name}`,
		what: `About ${name}.`,
		detail,
		link: `/w1/backups?app=p1&part=${id}`,
	}) as Alert

describe('one strip per backup cause (#1637)', () => {
	it('folds the parts whose backups fail for the same reason into one strip', () => {
		const got = groupStrips([al('a', 'backup-failing', 'worker'), al('b', 'backup-failing', 'web')])
		expect(got).toHaveLength(1)
		expect(got[0]).toMatchObject({
			title: 'Backups failing for 2 parts: worker, web',
			cause: 'no key',
			link: '/w1/backups?app=p1',
			backup: true,
		})
		expect(got[0].alerts.map((a) => a.id)).toEqual(['a', 'b'])
	})

	it('keeps different reasons, kinds and other alerts apart, in their order', () => {
		const got = groupStrips([
			al('a', 'backup-failing', 'worker', 'no key'),
			al('c', 'part-down', 'redis'),
			al('b', 'backup-failing', 'web', 'disk full'),
			al('d', 'backup-late', 'db'),
			al('e', 'backup-late', 'cache'),
		])
		expect(got.map((s) => s.title)).toEqual([
			'backup-failing: worker',
			'part-down: redis',
			'backup-failing: web',
			'Backups late for 2 parts: db, cache',
		])
		expect(got[1].backup).toBe(false)
		expect(got[0].cause).toBe('About worker.')
	})

	it('never folds parts of different apps together', () => {
		const other = { ...al('b', 'backup-failing', 'web'), link: '/w1/backups?app=p2&part=b' }
		expect(groupStrips([al('a', 'backup-failing', 'web'), other])).toHaveLength(2)
	})

	it('keeps apart skipped restore tests whose reasons differ, saying each (#1637 review)', () => {
		const skipped = (id: string, name: string, short: string) =>
			({
				...al(id, 'restore-test-skipped', name, ''),
				what: `The restore test of ${name} was skipped: ${short}.`,
				cause: { strength: 'known', text: `${short}.`, short },
			}) as Alert
		const apart = groupStrips([
			skipped('a', 'db', 'not enough disk'),
			skipped('b', 'cache', 'a restore was running'),
		])
		expect(apart.map((s) => s.cause)).toEqual([
			'The restore test of db was skipped: not enough disk.',
			'The restore test of cache was skipped: a restore was running.',
		])
		const together = groupStrips([
			skipped('a', 'db', 'not enough disk'),
			skipped('b', 'cache', 'not enough disk'),
		])
		expect(together).toHaveLength(1)
		expect(together[0].cause).toBe('not enough disk.')
	})

	it('says late backups in one sentence, not the title again', () => {
		const got = groupStrips([al('d', 'backup-late', 'db', ''), al('e', 'backup-late', 'cache', '')])
		expect(got[0].cause).toBe('Neither part has been backed up on time.')
	})

	it('names restore tests in their own words', () => {
		const got = groupStrips([al('a', 'restore-test-failed', 'db'), al('b', 'restore-test-failed', 'db2')])
		expect(got[0].title).toBe('Restore tests failed for 2 parts: db, db2')
	})
})

// #1798: a disk forecast weeks away is the server's, and amber; only a disk about to fill is red.
describe('a disk forecast on an app page', () => {
	const disk = (over: Partial<Alert> = {}) =>
		({
			kind: 'disk-filling',
			subjectKind: 'server',
			subjectId: 's1',
			name: 'biokposerver',
			severity: 'action',
			title: 'Disk filling: biokposerver',
			what: "biokposerver's disk will be full in about 12 days at its pace (28% now). 8.6 GB of it is build cache, safe to clear.",
			link: '/w1/servers/s1',
			cause: {
				action: { label: 'Clear the build cache', link: '/w1/servers/s1/settings?sec=builds' },
			},
			...over,
		}) as Alert

	it('is amber, and speaks of the server, not of the app', () => {
		expect(alertStrip(disk())).toMatchObject({
			tone: 'warn',
			title: "biokposerver's disk is filling",
			action: { label: 'Clear the build cache', link: '/w1/servers/s1/settings?sec=builds' },
		})
	})

	it('is red once it is within days (an outage)', () => {
		expect(alertStrip(disk({ severity: 'outage' })).tone).toBe('err')
	})

	it('offers the way out only when the alert carries one, whatever its words say', () => {
		expect(alertStrip(disk({ cause: null })).action).toBeNull()
	})

	it('leaves other alerts as they were: action is red, advisory amber, own words', () => {
		const a = { kind: 'server-silent', severity: 'action', title: 'x stopped reporting', what: 'w' } as Alert
		expect(alertStrip(a)).toMatchObject({ tone: 'err', title: 'x stopped reporting', action: null })
		expect(alertStrip({ ...a, severity: 'advisory' } as Alert).tone).toBe('warn')
	})
})

describe("a server's grouped backup alert (#1951)", () => {
	const group = {
		id: 'g1',
		kind: 'backup-group',
		subjectKind: 'server',
		subjectId: 'hash',
		serviceId: null,
		name: 'biokpo',
		state: 'open',
		severity: 'action',
		title: 'Backups skipped on biokpo: 1 app (2 parts)',
		what: 'biokpo skipped backups for 1 app (2 parts): shop (web, db).',
		detail: 'Skipped',
		link: '/w1/backups',
		members: [
			{ serviceId: 's1', name: 'web', appId: 'p1', app: 'shop' },
			{ serviceId: 's2', name: 'db', appId: 'p1', app: 'shop' },
		],
	} as Alert

	it('is one strip, amber, and does not make a part red', () => {
		expect(groupStrips([group])).toHaveLength(1)
		expect(alertStrip(group).tone).toBe('warn')
		expect(partTrouble([group], []).size).toBe(0)
	})

	it('marks each of its parts as having failing backups', () => {
		const got = partBackups([group])
		expect([...got.keys()].sort()).toEqual(['s1', 's2'])
		expect(got.get('s1')).toMatchObject({ waiting: false, kind: 'backup-failing' })
	})

	it('is shown on its server, and on an app only when it holds one of its parts', () => {
		const g = { ...group, serverId: 'sv1' } as Alert
		expect(backupGroups([g], 'sv1')).toHaveLength(1)
		expect(backupGroups([g], 'sv2')).toHaveLength(0)
		expect(backupGroups([g], 'sv1', ['s2', 'x'])).toHaveLength(1)
		expect(backupGroups([g], 'sv1', ['other'])).toHaveLength(0)
	})
})
