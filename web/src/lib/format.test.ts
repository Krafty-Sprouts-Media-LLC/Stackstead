// Tests for the time words lists of events use.
import { afterEach, describe, expect, it } from 'vitest'
import {
	agoShort,
	asOf,
	LOCAL_TIMES_NOTE,
	localLogLine,
	localLogLines,
	localStamp,
	localUtcClocks,
	mem,
	when,
	whenExact,
	whenIn,
} from './format'

describe('when', () => {
	const now = new Date(2026, 10, 24, 12, 0)
	it('says today, yesterday, then the date', () => {
		expect(when(new Date(2026, 10, 24, 11, 37).toISOString(), now)).toBe('today 11:37')
		expect(when(new Date(2026, 10, 23, 6, 50).toISOString(), now)).toBe('yesterday 06:50')
		// Within the week, the weekday (the v7 drawing when()); older, the date.
		expect(when(new Date(2026, 10, 20, 9, 5).toISOString(), now)).toBe(
			`${new Date(2026, 10, 20).toLocaleDateString([], { weekday: 'short' })} 09:05`,
		)
		expect(when(new Date(2026, 10, 10, 9, 5).toISOString(), now)).toMatch(/10.*09:05/)
	})
	it('writes 24-hour clocks, never AM or PM', () => {
		expect(when(new Date(2026, 10, 24, 13, 36).toISOString(), now)).toBe('today 13:36')
	})
	const L = (y: number, m: number, d: number, h = 12, mi = 0) => new Date(y, m, d, h, mi).toISOString()
	it('tells 23:59 yesterday from 00:01 today', () => {
		expect(when(L(2026, 10, 23, 23, 59), now)).toBe('yesterday 23:59')
		expect(when(L(2026, 10, 24, 0, 1), now)).toBe('today 00:01')
		expect(when(L(2026, 10, 24, 23, 59), new Date(2026, 10, 24, 0, 1))).toBe('today 23:59')
	})
	it('writes the year only when it is not this year, across the year boundary', () => {
		const jan = new Date(2027, 0, 2, 12, 0)
		expect(when(L(2026, 11, 31, 23, 50), jan)).toBe('Thu 23:50')
		expect(when(L(2026, 11, 20, 9, 0), jan)).toBe('Dec 20 2026 09:00')
		expect(when(L(2026, 10, 28, 10, 35), now)).toBe('Nov 28 10:35')
		expect(when(L(2025, 10, 28, 10, 35), now)).toBe('Nov 28 2025 10:35')
	})
	it('counts days by the calendar over a clock change', () => {
		const was = process.env.TZ
		process.env.TZ = 'Europe/London'
		try {
			// Clocks went forward on 29 March 2026: the day is 23 hours long.
			const at = new Date(2026, 2, 30, 12, 0)
			expect(when(new Date(2026, 2, 29, 12, 0).toISOString(), at)).toBe('yesterday 12:00')
			expect(when(new Date(2026, 2, 28, 12, 0).toISOString(), at)).toMatch(/^Sat 12:00$/)
		} finally {
			if (was === undefined) delete process.env.TZ
			else process.env.TZ = was
		}
	})
	it('switches from the weekday to the date at exactly seven days', () => {
		expect(when(L(2026, 10, 18, 9, 0), now)).toMatch(/^Wed 09:00$/)
		expect(when(L(2026, 10, 17, 9, 0), now)).toBe('Nov 17 09:00')
	})
	it('says tomorrow for the next day, then a date, never a weekday', () => {
		expect(when(L(2026, 10, 25, 3, 0), now)).toBe('tomorrow 03:00')
		expect(when(L(2026, 10, 26, 3, 0), now)).toBe('Nov 26 03:00')
		expect(when(L(2026, 11, 2, 3, 0), now)).toBe('Dec 2 03:00')
		expect(when(L(2027, 0, 5, 3, 0), now)).toBe('Jan 5 2027 03:00')
	})
	it('gives nothing for a bad date', () => {
		expect(when('nonsense', now)).toBe('')
		expect(when('', now)).toBe('')
	})
	it('whenExact has the weekday, date, seconds and zone', () => {
		expect(whenExact(L(2026, 10, 24, 11, 37))).toMatch(/Tue.*2026.*11:37:00/)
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

describe('agoShort', () => {
	it('says how long ago as the V7 lists do', () => {
		const now = Date.parse('2026-11-30T12:00:00Z')
		const at = (s: number) => new Date(now - s * 1000).toISOString()
		expect(agoShort(at(20), now)).toBe('just now')
		expect(agoShort(at(300), now)).toBe('5 min ago')
		expect(agoShort(at(3 * 3600), now)).toBe('3 h ago')
		expect(agoShort(at(2 * 86400), now)).toBe('2 d ago')
	})
})

describe('whenIn', () => {
	it('is the clock today and the date with the clock on another day, never a word', () => {
		const now = new Date(2026, 11, 6, 22, 0)
		expect(whenIn(new Date(2026, 11, 6, 21, 7).toISOString(), now)).toBe('21:07')
		expect(whenIn(new Date(2026, 11, 5, 6, 50).toISOString(), now)).toMatch(/^Dec 5 06:50$|^5 Dec 06:50$/)
		expect(whenIn('nope', now)).toBe('')
	})
})

describe('localStamp', () => {
	const was = process.env.TZ
	afterEach(() => {
		if (was === undefined) delete process.env.TZ
		else process.env.TZ = was
	})
	it("gives the viewer's date, time and offset for a moment in UTC", () => {
		process.env.TZ = 'Africa/Lagos'
		expect(localStamp('2026-12-11T05:03:02.123Z')).toBe('2026-12-11 06:03:02.123+01:00')
	})
	it('says +00:00 on a UTC clock', () => {
		process.env.TZ = 'UTC'
		expect(localStamp('2026-12-11T05:03:02Z')).toBe('2026-12-11 05:03:02+00:00')
	})
	it('takes the offset at that moment, summer time included', () => {
		process.env.TZ = 'Europe/London'
		expect(localStamp('2026-07-01T12:00:00Z')).toBe('2026-07-01 13:00:00+01:00')
		expect(localStamp('2026-12-01T12:00:00Z')).toBe('2026-12-01 12:00:00+00:00')
	})
})

describe('asOf (#1795)', () => {
	it('says how old a figure is, in seconds while it is fresh', () => {
		const now = 1_000_000_000
		expect(asOf(now - 12_000, now)).toBe('as of 12 s ago')
		expect(asOf(now - 1_000, now)).toBe('as of just now')
		expect(asOf(now - 59_400, now)).toBe('as of 59 s ago')
		expect(asOf(now - 150_000, now)).toBe('as of 3 min ago')
		expect(asOf(now - 2 * 3600_000, now)).toBe('as of 2 h ago')
	})

	it('says nothing before there is a figure', () => {
		expect(asOf(0, 1_000_000)).toBe('')
	})
})

describe('localUtcClocks (#1806)', () => {
	const was = process.env.TZ
	afterEach(() => {
		if (was === undefined) delete process.env.TZ
		else process.env.TZ = was
	})
	it('shows each "HH:MM UTC" the control server wrote as the viewer’s own clock', () => {
		process.env.TZ = 'Africa/Lagos'
		expect(
			localUtcClocks(
				'Not reporting since 14:02 UTC (4 minutes). Turned away at 14:04 UTC: why.',
				'2026-11-05T14:02:00Z',
			),
		).toBe('Not reporting since 15:02 (4 minutes). Turned away at 15:04: why.')
	})
	it('takes the offset of the moment given, daylight saving included', () => {
		process.env.TZ = 'Europe/London'
		expect(localUtcClocks('next check at 12:30 UTC', '2026-07-01T12:00:00Z')).toBe('next check at 13:30')
		expect(localUtcClocks('next check at 12:30 UTC', '2026-12-01T12:00:00Z')).toBe('next check at 12:30')
	})
	it('leaves a dated time and a zone with an offset alone', () => {
		expect(localUtcClocks('Named at 2 Jan 15:04 UTC and 11 December 09:30 UTC', '2026-01-02T15:04:00Z')).toBe(
			'Named at 2 Jan 15:04 UTC and 11 December 09:30 UTC',
		)
		expect(localUtcClocks('at 14:02 UTC+1 and 14:02 UTC-5', '2026-01-02T15:04:00Z')).toBe(
			'at 14:02 UTC+1 and 14:02 UTC-5',
		)
	})
	it('leaves text without a UTC clock as it is', () => {
		expect(localUtcClocks('Online. The helper checked in 3 s ago.', null)).toBe(
			'Online. The helper checked in 3 s ago.',
		)
		expect(localUtcClocks('on 2 Jan 15:04:05 UTC', '2026-01-02T15:04:05Z')).toBe('on 2 Jan 15:04:05 UTC')
	})
})
