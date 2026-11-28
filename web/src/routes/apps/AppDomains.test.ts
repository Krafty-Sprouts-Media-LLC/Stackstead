import { describe, expect, it } from 'vitest'
import { addressLine } from '@/routes/apps/AppDomains'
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

describe('addressLine', () => {
	it('says when the certificate renews, 30 days before it runs out', () => {
		expect(addressLine(own(), now)).toBe('Your domain. Certificate renews in 34 days.')
	})
	it('says a certificate inside the 30 days is being renewed', () => {
		expect(addressLine(own({ cert: { host: 'x', notAfter: days(12) } }), now)).toBe(
			'Your domain. The certificate is being renewed.',
		)
	})
	it('gives the DNS fix while the domain does not point here', () => {
		expect(addressLine(own({ dns: { state: 'missing', records: [], fix: 'Add an A record.' } }), now)).toBe(
			'Your domain. Add an A record.',
		)
	})
	it('names the www redirect', () => {
		expect(addressLine(own({ wwwRedirect: true }), now)).toBe(
			'Your domain, www.temecms.com sends visitors here. Certificate renews in 34 days.',
		)
	})
	it('calls a temporary address what it is', () => {
		expect(addressLine({ kind: 'temporary', host: 'a.sslip.io', note: 'for testing' }, now)).toBe(
			'Its temporary address, for testing.',
		)
	})
})
