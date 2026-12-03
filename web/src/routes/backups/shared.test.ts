// A policy's schedule in words (#987).
import { describe, expect, it } from 'vitest'
import { askedToConfirm, nextWords, removesIn, scheduleWords } from '@/routes/backups/shared'

describe('scheduleWords', () => {
	it('says each schedule', () => {
		expect(scheduleWords({ every: 'hour', at: '' })).toBe('Every hour')
		expect(scheduleWords({ every: 'hour', hours: 6, at: '' })).toBe('Every 6 hours')
		expect(scheduleWords({ every: 'day', at: '03:00' })).toBe('Every day at 03:00 UTC')
		expect(scheduleWords({ every: 'day', at: '03:00', at2: '15:00', days: [] })).toBe(
			'Every day at 03:00 and 15:00 UTC',
		)
		expect(scheduleWords({ every: 'day', at: '02:00', days: [1, 3, 5] })).toBe('Mon, Wed, Fri at 02:00 UTC')
		expect(scheduleWords({ every: 'week', at: '04:00', days: [0] })).toBe('Every Sunday at 04:00 UTC')
		expect(scheduleWords({ every: 'month', at: '01:00', monthDay: 15 })).toBe(
			'Every month on the 15th at 01:00 UTC',
		)
		expect(scheduleWords({ every: 'month', at: '01:00', monthDay: -1 })).toBe(
			'Every month on the last day at 01:00 UTC',
		)
		expect(scheduleWords({ every: 'month', at: '01:00', monthDay: 2 })).toBe(
			'Every month on the 2nd at 01:00 UTC',
		)
		expect(scheduleWords({ every: 'month', at: '01:00', monthDay: 23 })).toBe(
			'Every month on the 23rd at 01:00 UTC',
		)
	})
})

describe('nextWords', () => {
	it('says the next run in UTC', () => {
		expect(nextWords('2026-12-06T04:00:00Z')).toBe('Next: Sun 6 Dec, 04:00 UTC')
		expect(nextWords(undefined)).toBe('')
	})
})

// #1290: a yes is sent with the count it was given for, so the server asks
// again when more points would go by then.
describe('removesIn', () => {
	it('reads the count from the server words', () => {
		expect(
			removesIn(
				'This keeps fewer restore points than before: about 7 points there are now would be removed at the next backup.',
			),
		).toBe(7)
		expect(
			removesIn(
				'Short keeps fewer restore points: about 1 point there is now would be removed at the next backup.',
			),
		).toBe(1)
		expect(
			removesIn(
				'This keeps fewer restore points than before. None of the points there are now would be removed.',
			),
		).toBe(0)
		expect(removesIn('This keeps fewer restore points than before.')).toBeUndefined()
	})
	it('reads it again from an ask that came back with more', () => {
		const words = askedToConfirm(
			new Error(
				'More restore points would go now than when you said yes. Short keeps fewer restore points: about 9 points there are now would be removed at the next backup. Confirm to change the policy.',
			),
		)
		expect(removesIn(words)).toBe(9)
	})
})
