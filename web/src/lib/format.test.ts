// Tests for the time words lists of events use.
import { afterEach, describe, expect, it } from 'vitest'
import { LOCAL_TIMES_NOTE, localLogLine, localLogLines, mem, whenDay } from './format'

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

describe('localLogLines', () => {
	const was = process.env.TZ
	afterEach(() => {
		if (was === undefined) delete process.env.TZ
		else process.env.TZ = was
	})
	// Clocks in London went forward at 01:00 UTC on 29 March 2026: a log that crosses it
	// must not use the offset of its first line for the lines after (#1118).
	it('takes each line’s own offset across a daylight-saving change', () => {
		process.env.TZ = 'Europe/London'
		const out = localLogLines(['00:50:00  before', '01:10:00  after', 'app output'], '2026-03-29T00:30:00Z')
		expect(out).toEqual(['00:50:00  before', '02:10:00  after', 'app output'])
	})
	it('moves to the next day when the clock wraps', () => {
		process.env.TZ = 'Europe/London'
		// 23:50 on 28 March is still winter time; 00:10 the next day is the same offset, then 01:10 is summer.
		const out = localLogLines(['23:50:00  a', '00:10:00  b', '01:10:00  c'], '2026-03-28T23:40:00Z')
		expect(out).toEqual(['23:50:00  a', '00:10:00  b', '02:10:00  c'])
	})
	it('labels the clock of a log taken out of the page', () => {
		expect(LOCAL_TIMES_NOTE()).toMatch(/^# Times are in your local time \(UTC/)
	})
})

describe('mem', () => {
	it('says memory as the V7 drawing does', () => {
		const MB = 1024 ** 2
		expect(mem(512 * MB)).toBe('512 MB')
		expect(mem(2048 * MB)).toBe('2 GB')
		expect(mem(1536 * MB)).toBe('1.5 GB')
		expect(mem(0)).toBe('0 MB')
	})
})
