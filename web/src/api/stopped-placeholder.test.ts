// Tests that the last stopped answer stays on screen only for the same app and environment (#1861).
import { describe, expect, it } from 'vitest'
import { stoppedCopiesQuery, stoppedPlaceholder } from '@/api/observe'

describe('stoppedPlaceholder', () => {
	const prev = { copies: [], deaths: [] }
	const key = (project: string, env: string) => stoppedCopiesQuery('w1', project, env, { from: 'a' }).queryKey
	const keep = stoppedPlaceholder('p1', 'production')

	it('keeps the last answer for the same app and environment, whatever time it was for', () => {
		expect(keep(prev, { queryKey: key('p1', 'production') })).toBe(prev)
	})

	it("drops another environment's answer and another app's", () => {
		expect(keep(prev, { queryKey: key('p1', 'staging') })).toBeUndefined()
		expect(keep(prev, { queryKey: key('p2', 'production') })).toBeUndefined()
	})

	it('has nothing to keep before a first answer', () => {
		expect(keep(undefined, undefined)).toBeUndefined()
	})
})
