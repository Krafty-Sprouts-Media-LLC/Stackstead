// The rule descriptions say the lines the control server uses (#1728).
import { describe, expect, it } from 'vitest'
import { RULES } from '@/api/alerts'

describe('RULES', () => {
	it('says Memory nearly full clears at 85% or under', () => {
		expect(RULES['server-memory-short']).toContain('falls back to 85% or under')
	})
})
