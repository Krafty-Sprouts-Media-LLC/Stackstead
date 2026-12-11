// Tests for which parts are in trouble and why (#1199): a failed deploy marks
// only the part whose own start failed, or one that runs nothing because of
// it; a later deploy that went live clears it; an alert says its own title.
import { describe, expect, it } from 'vitest'
import type { Alert } from '@/api/alerts'
import type { WorkspaceDeployment } from '@/api/apps'
import { alertStrip, partTrouble } from '@/routes/apps/trouble'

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
