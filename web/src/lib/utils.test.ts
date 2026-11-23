import { describe, expect, it } from 'vitest'
import { cn } from './utils'

describe('cn', () => {
	it("keeps v6's font sizes beside a text colour", () => {
		for (const size of ['text-title', 'text-ui', 'text-note', 'text-tag'])
			expect(cn(size, 'text-ink-3').split(' ')).toEqual([size, 'text-ink-3'])
	})
	it('a later v6 size still replaces an earlier one', () => {
		expect(cn('text-sm', 'text-ui')).toBe('text-ui')
	})
})
