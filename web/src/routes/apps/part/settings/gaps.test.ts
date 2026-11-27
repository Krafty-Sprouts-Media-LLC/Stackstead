// Wording for the app gaps of 2026-11-27: an address's upload limit (#726)
// and a check-in on a schedule (#737).
import { describe, expect, it } from 'vitest'
import { rhythm } from '@/api/uptime'
import { uploadWords } from '@/routes/apps/part/settings/Domains'

describe('upload limits', () => {
	it('says the standard for 0, and MB or GB', () => {
		expect(uploadWords(0)).toBe('100 MB')
		expect(uploadWords(250 * 1024 * 1024)).toBe('250 MB')
		expect(uploadWords(2 * 1024 * 1024 * 1024)).toBe('2 GB')
	})
})

describe('check-in rhythm', () => {
	it('says a schedule with its time zone', () => {
		expect(rhythm({ everyMinutes: 0, dailyAt: '', schedule: '0 6 1 * *', timeZone: 'Africa/Lagos' })).toBe(
			'On the schedule 0 6 1 * * (Africa/Lagos)',
		)
		expect(rhythm({ everyMinutes: 0, dailyAt: '02:00', timeZone: 'UTC' })).toBe('Every day at 02:00 UTC')
	})
})
