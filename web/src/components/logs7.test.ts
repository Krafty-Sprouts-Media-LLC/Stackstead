// The CSV a log downloads as (#1259): a cell a spreadsheet would run as a
// formula (=, +, -, @, a tab or a return first) is kept as text.
import { describe, expect, it } from 'vitest'
import { toCsv } from '@/components/logs7'

describe('toCsv', () => {
	it('keeps formulas as text and quotes every cell', () => {
		const csv = toCsv([
			{ at: '2026-12-03 06:00', part: '=web', level: '+error', text: '=HYPERLINK("http://x","y")' },
			{ at: '2026-12-03 06:01', part: '@api', text: '-1 retries\tleft' },
			{ at: '2026-12-03 06:02', part: 'worker', text: 'all "fine"' },
		])
		expect(csv.split('\n')).toEqual([
			'time,part,level,message',
			`"2026-12-03 06:00","'=web","'+error","'=HYPERLINK(""http://x"",""y"")"`,
			`"2026-12-03 06:01","'@api","","'-1 retries\tleft"`,
			`"2026-12-03 06:02","worker","","all ""fine"""`,
		])
	})
})
