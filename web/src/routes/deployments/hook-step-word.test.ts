// #1863: a failing hook is a step of its own, and a sentence says it as the
// control server does: "before-release", never "before".
import { describe, expect, it } from 'vitest'
import { stepWord } from '@/routes/deployments/model'

describe('stepWord for the hooks', () => {
	it('reads the hooks as the control server says them', () => {
		expect(stepWord('before')).toBe('before-release')
		expect(stepWord('after')).toBe('after-deploy')
		expect(stepWord('release')).toBe('release')
		expect(stepWord('health:x')).toBe('start')
	})
})
