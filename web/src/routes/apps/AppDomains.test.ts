import { describe, expect, it } from 'vitest'
import { httpsWords } from '@/routes/apps/AppDomains'
import type { Address } from '@/routes/services/queries'

const now = Date.parse('2026-11-28T00:00:00Z')
const days = (n: number) => new Date(now + n * 86_400_000).toISOString()
const own = (over: Partial<Extract<Address, { kind: 'own' }>> = {}): Address => ({
	kind: 'own',
	id: 'd1',
	host: 'temecms.com',
	forceHttps: true,
	wwwRedirect: false,
	dns: { state: 'points-here', records: [] },
	cert: { host: 'temecms.com', notAfter: days(64) },
	...over,
})

describe('httpsWords', () => {
	it('says how many days the certificate has left', () => {
		expect(httpsWords(own(), now)).toBe('64 days left')
		expect(httpsWords(own({ cert: { host: 'x', notAfter: days(1.5) } }), now)).toBe('1 day left')
	})
	it('says when it is not there yet or failed', () => {
		expect(httpsWords(own({ cert: undefined }), now)).toBe('Being issued')
		expect(httpsWords(own({ cert: undefined, dns: { state: 'missing', records: [] } }), now)).toBe(
			'Waits for DNS',
		)
		expect(httpsWords(own({ cert: { host: 'x', notAfter: days(3), lastError: 'rate limited' } }), now)).toBe(
			'Not issued',
		)
		expect(httpsWords(own({ cert: { host: 'x', notAfter: days(-2) } }), now)).toBe('Ran out')
	})
	it('says a Stackstead address renews by itself', () => {
		expect(httpsWords({ kind: 'temporary', host: 'a.sslip.io', note: 'for testing' }, now)).toBe(
			'Renewed by itself',
		)
	})
})
