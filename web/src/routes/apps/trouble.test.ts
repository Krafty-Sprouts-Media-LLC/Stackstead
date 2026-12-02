// Tests for which parts are in trouble and why (#1199): a failed deploy marks
// only the part whose own start failed, or one that runs nothing because of
// it; a later deploy that went live clears it; an alert says its own title.
import { describe, expect, it } from 'vitest'
import type { Alert } from '@/api/alerts'
import type { WorkspaceDeployment } from '@/api/apps'
import { partTrouble } from '@/routes/apps/trouble'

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
