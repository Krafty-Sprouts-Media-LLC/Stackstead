// The metric chart's helpers: gaps stay gaps, and a lone sample still shows.
import { describe, expect, it } from 'vitest'
import { chartRows, isolated } from './metric-chart'

describe('chartRows', () => {
	it('keeps missing samples as null so the line breaks there', () => {
		const rows = chartRows(['10:00', '10:01', '10:02'], [{ key: 'cpu', name: 'CPU', values: [12, null, 30] }])
		expect(rows).toEqual([
			{ label: '10:00', cpu: 12 },
			{ label: '10:01', cpu: null },
			{ label: '10:02', cpu: 30 },
		])
	})

	it('fills a short series with null rather than zero', () => {
		const rows = chartRows(['a', 'b'], [{ key: 'm', name: 'Memory', values: [5] }])
		expect(rows[1].m).toBeNull()
	})
})

describe('isolated', () => {
	it('marks samples with no neighbour, which a line alone cannot show', () => {
		expect(isolated([null, 5, null, 3, 4, null])).toEqual([false, true, false, false, false, false])
		expect(isolated([7])).toEqual([true])
	})
})
