import { describe, expect, it } from 'vitest'
import { fillOf, pathOf } from '@/components/chart7'

describe('a chart with a gap', () => {
	it('breaks the line and the fill where nothing was measured, and never draws it as zero', () => {
		const v = [5, 5, null, 5, 5]
		expect(pathOf(v, 10, 50).match(/M/g)).toHaveLength(2)
		expect(pathOf(v, 10, 50)).not.toContain('50.00,')
		expect(fillOf(v, 10, 50).match(/Z/g)).toHaveLength(2)
		expect(pathOf([null, null], 10, 50)).toBe('')
	})
})
