// Back up now's combined state over several parts (#1095).
import { describe, expect, it } from 'vitest'
import { backUpNowOf, elapsedWords } from './BackUpNow'

describe('backUpNowOf', () => {
	it('runs while any part runs, from the first start', () => {
		expect(
			backUpNowOf([
				{ now: { state: 'running', since: '2026-11-30T10:00:05Z' } },
				{ now: { state: 'running', since: '2026-11-30T10:00:01Z' } },
				{ now: { state: 'done', at: '2026-11-30T10:00:03Z', bytes: 5 } },
			]),
		).toEqual({ state: 'running', since: '2026-11-30T10:00:01Z' })
	})
	it('a failed part wins over the done ones; bytes add up when all are done', () => {
		expect(
			backUpNowOf([
				{ now: { state: 'done', at: '2026-11-30T10:00:03Z', bytes: 5 } },
				{ now: { state: 'failed', at: '2026-11-30T10:00:04Z', reason: 'No room.' } },
			]),
		).toEqual({ state: 'failed', at: '2026-11-30T10:00:04Z', reason: 'No room.' })
		expect(
			backUpNowOf([
				{ now: { state: 'done', at: '2026-11-30T10:00:03Z', bytes: 5 } },
				{ now: { state: 'done', at: '2026-11-30T10:00:04Z', bytes: 7 } },
				{ now: null },
			]),
		).toEqual({ state: 'done', at: '2026-11-30T10:00:04Z', bytes: 12 })
		expect(backUpNowOf([{ now: null }, {}])).toEqual({ state: 'idle' })
	})
	it('says the time running in seconds, then minutes', () => {
		const t = Date.parse('2026-11-30T10:00:00Z')
		expect(elapsedWords('2026-11-30T09:59:56Z', t)).toBe('4 s')
		expect(elapsedWords('2026-11-30T09:58:48Z', t)).toBe('1 min 12 s')
	})
})
