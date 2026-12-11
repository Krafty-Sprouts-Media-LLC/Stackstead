// The alerts page's words for a deploy left waiting for a choice (#1760).
import { describe, expect, it } from 'vitest'
import { RULES } from './alerts'

describe('the deploy-waiting rule (#1760)', () => {
	it('says when it raises and when it ends', () => {
		expect(RULES['deploy-waiting']).toContain('over an hour')
		expect(RULES['deploy-waiting']).toContain('It ends when the deploy goes on or ends.')
	})
})
