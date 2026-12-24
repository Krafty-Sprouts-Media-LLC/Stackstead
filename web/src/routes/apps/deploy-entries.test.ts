// The Deployments tab's words and tones (deploy-entries.ts): how a part's
// result reads, which deploy can be rolled back to, and the version names.
import { describe, expect, it } from 'vitest'
import { canRollBack, type Entry, entryWord } from '@/routes/apps/deploy-entries'

const base: Entry = {
	id: 'd1',
	deploymentIds: ['d1'],
	state: 'succeeded',
	trigger: 'dashboard',
	startedBy: 'you',
	startedByUserId: null,
	createdAt: '2026-11-20T10:00:00Z',
	startedAt: null,
	finishedAt: null,
	tag: 'latest',
	source: 'registry',
	commit: '',
	commitMessage: '',
	label: '',
	rollbackOf: null,
	live: false,
	versionLive: false,
	failedStep: '',
	reason: '',
	parts: [],
}

describe('entryWord', () => {
	it('says a partly failed deploy is partly failed', () => {
		expect(entryWord({ ...base, state: 'partial' })).toEqual({ text: 'Partly failed', tone: 'warn' })
	})

	it('says the live deploy is live', () => {
		expect(entryWord({ ...base, live: true })).toEqual({ text: 'Live now', tone: 'ok' })
	})
})

describe('canRollBack', () => {
	it('allows a rollback to a replaced deploy from the registry', () => {
		expect(canRollBack(base)).toBe(true)
	})

	it('never offers the live version, or a version already live', () => {
		expect(canRollBack({ ...base, live: true })).toBe(false)
		expect(canRollBack({ ...base, versionLive: true })).toBe(false)
	})

	it('offers a cancelled deploy only when a part of it went live', () => {
		const cancelled: Entry = { ...base, state: 'cancelled' }
		expect(canRollBack(cancelled)).toBe(false)
		expect(
			canRollBack({ ...cancelled, parts: [{ state: 'live' } as never, { state: 'cancelled' } as never] }),
		).toBe(true)
	})

	it('does not offer a rollback to a build made here from Git', () => {
		expect(canRollBack({ ...base, source: 'git' })).toBe(false)
	})
})
