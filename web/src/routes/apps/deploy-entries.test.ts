// The Deployments tab's words and tones (deploy-entries.ts): how a part's
// result reads, which deploy can be rolled back to, and the version names.
import { describe, expect, it } from 'vitest'
import { canRollBack, type Entry, entryWord, partChip, shortVersion } from '@/routes/apps/deploy-entries'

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

describe('partChip', () => {
	it('names a failed part by its health check, and a waiting part by the one before it', () => {
		expect(partChip({ state: 'failed' } as never, '')).toEqual({
			tone: 'bad',
			word: 'failed its health check',
		})
		expect(partChip({ state: 'waiting' } as never, 'Web')).toEqual({ tone: 'wait', word: 'waits for Web' })
	})

	it('shows a part that kept its version as kept, not as failed', () => {
		expect(partChip({ state: 'kept' } as never, '').tone).toBe('wait')
	})
})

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

describe('shortVersion', () => {
	it('prefers the commit, then the first 7 of the digest', () => {
		expect(shortVersion({ image: 'x', tag: 'latest', commit: 'a41c9e2000' })).toBe('a41c9e2')
		expect(shortVersion({ image: 'x', tag: 'latest', digest: 'sha256:3a9d0b1ffff' })).toBe('3a9d0b1')
	})
})
