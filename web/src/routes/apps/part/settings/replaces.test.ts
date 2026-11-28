// #529: a variable taking the place of one Stackstead sets says so.
import { describe, expect, it } from 'vitest'
import { overridesLink, replaces } from '@/routes/apps/part/settings/Variables'

describe('replaces', () => {
	it('names what Stackstead sets', () => {
		expect(replaces('PORT', true)).toBe('Replaces the one Stackstead sets.')
		expect(replaces('PORT', false)).toBe('')
		expect(replaces('DATABASE_URL', false)).toBe(
			'Replaces the address Stackstead sets when a database is linked: the app may not reach it.',
		)
		expect(replaces('SMTP_HOST', true)).toBe('')
		expect(overridesLink('REDIS_URL')).toBe(true)
		expect(overridesLink('PORT')).toBe(false)
	})
})
