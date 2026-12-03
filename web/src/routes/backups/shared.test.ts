// A policy's schedule in words (#987).
import { describe, expect, it } from 'vitest'
import { nextWords, scheduleWords } from '@/routes/backups/shared'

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
