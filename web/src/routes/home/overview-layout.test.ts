// Tests for the Overview's rows (overview-layout.ts), where a wide panel beside a narrow one share
// a row on the side it came from, and for the Performance panel's figures and chart.
import { describe, expect, it } from 'vitest'
import { niceTop, trendPath } from '@/components/trend-chart'
import { change, upByDay } from '@/routes/home/overview-performance'
import { rowsOf } from './overview-layout'

describe('the Overview layout', () => {
	it('pairs a wide panel with the narrow one beside it, as the drawing does', () => {
		expect(rowsOf()).toEqual([
			{ one: 'summary' },
			{ wide: 'performance', narrow: 'attention', narrowFirst: false },
			{ wide: 'apps', narrow: 'activity', narrowFirst: false },
			{ one: 'servers' },
		])
		expect(rowsOf(['activity', 'apps'])).toEqual([{ wide: 'apps', narrow: 'activity', narrowFirst: true }])
		expect(rowsOf(['performance', 'servers'])).toEqual([{ one: 'performance' }, { one: 'servers' }])
	})
})

describe('the Performance figures', () => {
	it('moves in percent, and says nothing with nothing to compare', () => {
		expect(change(20, 10)).toBe(100)
		expect(change(5, 10)).toBe(-50)
		expect(change(5, 0)).toBeUndefined()
		expect(change(undefined, 10)).toBeUndefined()
	})

	it('averages each day across every checked address', () => {
		const checks = [
			{
				days: [
					{ day: '2026-12-20', upShare: 1 },
					{ day: '2026-12-21', upShare: 0.5 },
				],
			},
			{
				days: [
					{ day: '2026-12-21', upShare: 1 },
					{ day: '2026-12-22', upShare: null },
				],
			},
		] as unknown as Parameters<typeof upByDay>[0]
		expect(upByDay(checks)).toEqual([
			{ day: '2026-12-20', up: 100 },
			{ day: '2026-12-21', up: 75 },
		])
	})

	it('tops the axis at a round step, and breaks the line where nothing was measured', () => {
		expect(niceTop(3170)).toBe(5000)
		expect(niceTop(86)).toBe(100)
		expect(niceTop(0)).toBe(1)
		expect(trendPath([1, null, 1], 0, 2)).toBe('M0.00 90.00L0.00 90.00M1000.00 90.00L1000.00 90.00')
	})
})
