// Tests for the time words lists of events use.
import { describe, expect, it } from 'vitest'
import { localLogLine, whenDay } from './format'

describe('whenDay', () => {
	const now = new Date(2026, 10, 24, 12, 0)
	it('says today, yesterday, then the date', () => {
		expect(whenDay(new Date(2026, 10, 24, 11, 37).toISOString(), now)).toBe('today 11:37')
		expect(whenDay(new Date(2026, 10, 23, 6, 50).toISOString(), now)).toBe('yesterday 06:50')
		expect(whenDay(new Date(2026, 10, 20, 9, 5).toISOString(), now)).toMatch(/20.*09:05|09:05/)
	})
})

describe('localLogLine', () => {
	it('moves the clock time of an engine line to the viewer’s zone', () => {
		// The helper writes "15:04:05" in UTC followed by two spaces; the line is stored that way.
		expect(localLogLine('16:49:07  Pulling the image', 60)).toBe('17:49:07  Pulling the image')
		expect(localLogLine('16:49:07  Pulling the image', -300)).toBe('11:49:07  Pulling the image')
		expect(localLogLine('16:49:07  Pulling the image', 345)).toBe('22:34:07  Pulling the image')
	})
	it('wraps past midnight in either direction', () => {
		expect(localLogLine('23:30:00  Done', 60)).toBe('00:30:00  Done')
		expect(localLogLine('00:15:00  Done', -60)).toBe('23:15:00  Done')
	})
	it('leaves lines without an engine time as they are', () => {
		expect(localLogLine('2026-11-30 16:49:07 app started', 60)).toBe('2026-11-30 16:49:07 app started')
		expect(localLogLine('12:00:00 app output with one space', 60)).toBe('12:00:00 app output with one space')
		expect(localLogLine('', 60)).toBe('')
	})
})
