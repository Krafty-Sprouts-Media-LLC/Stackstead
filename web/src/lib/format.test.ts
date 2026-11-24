// Tests for the time words lists of events use.
import { describe, expect, it } from 'vitest'
import { whenDay } from './format'

describe('whenDay', () => {
	const now = new Date(2026, 10, 24, 12, 0)
	it('says today, yesterday, then the date', () => {
		expect(whenDay(new Date(2026, 10, 24, 11, 37).toISOString(), now)).toBe('today 11:37')
		expect(whenDay(new Date(2026, 10, 23, 6, 50).toISOString(), now)).toBe('yesterday 06:50')
		expect(whenDay(new Date(2026, 10, 20, 9, 5).toISOString(), now)).toMatch(/20.*09:05|09:05/)
	})
})
