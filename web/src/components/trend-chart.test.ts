// The trend chart's shapes (redesign/v10 performance8): a gap in the readings breaks the line and its fill.
import { describe, expect, it } from 'vitest'
import { trendArea, trendPath } from '@/components/trend-chart'

describe('TrendChart shapes', () => {
	it('fills each run of readings by itself, down to the bottom, and leaves a gap empty', () => {
		const v = [null, 1, 1, null, 1, 1]
		expect(trendPath(v, 0, 1).match(/M/g)).toHaveLength(2)
		expect(trendArea(v, 0, 1)).toBe(
			'M200.00 0.00L400.00 0.00L400.00 180L200.00 180Z' + 'M800.00 0.00L1000.00 0.00L1000.00 180L800.00 180Z',
		)
	})

	it('draws a reading alone as a dot, and carries the line across quiet steps only (#2157)', () => {
		expect(trendPath([1, null, 1], 0, 2)).toBe('M0.00 90.00L0.00 90.00M1000.00 90.00L1000.00 90.00')
		expect(trendArea([1, null, 1], 0, 2)).toBe('')
		expect(trendPath([1, null, 1], 0, 2, [false, true, false])).toBe('M0.00 90.00L1000.00 90.00')
	})

	it('draws nothing where nothing was measured', () => {
		expect(trendArea([null, null], 0, 1)).toBe('')
	})
})
