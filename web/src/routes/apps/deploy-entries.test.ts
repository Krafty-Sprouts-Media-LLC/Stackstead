// The Deployments tab's words and tones (deploy-entries.ts): how a part's
// result reads, which deploy can be rolled back to, and the version names.
import { describe, expect, it } from 'vitest'
import {
	canRollBack,
	type Entry,
	entryTitle,
	entryWord,
	partChip,
	shortVersion,
} from '@/routes/apps/deploy-entries'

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
	it('never shows a pinned tag raw: the digest in it is shortened (#812)', () => {
		const pinned = '8@sha256:56a1737794e36c3eb8a4544a8ab421af3ab1a6488fb2238aec228c404933fed'
		expect(shortVersion({ image: 'redis', tag: pinned })).toBe('8 · 56a1737')
	})
})

describe('entryTitle', () => {
	const DIGEST = 'sha256:56a1737794e36c3eb8a4544a8ab421af3ab1a6488fb2238aec228c404933fed'
	const dbPart = {
		serviceId: 's1',
		name: 'Redis',
		kind: 'database' as const,
		deploymentId: 'dep1',
		state: 'live' as const,
		version: { image: 'redis', tag: '8', digest: DIGEST },
		before: null,
	}
	it('shows a pinned database version as tag and short digest, never the full digest (#812)', () => {
		const e: Entry = { ...base, tag: `8@${DIGEST}`, parts: [dbPart] }
		const title = entryTitle(e, 'SISE')
		expect(title).toBe('8 · 56a1737')
		expect(title).not.toContain('sha256')
	})
	it('shows the tag and short digest from the part when the entry tag has no digest', () => {
		expect(entryTitle({ ...base, tag: '8', parts: [dbPart] }, 'SISE')).toBe('8 · 56a1737')
	})
	it('shows a plain tag as it is', () => {
		expect(entryTitle({ ...base, tag: 'latest', parts: [] }, 'SISE')).toBe('latest')
	})
})
