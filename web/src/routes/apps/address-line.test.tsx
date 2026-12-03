import { describe, expect, it } from 'vitest'
import { addressLine } from '@/routes/apps/AppDomains'
import type { Address } from '@/routes/services/queries'

// #1245: a DNS record Stackstead left alone because it was changed at
// Cloudflare is said on its address, in the server's words.
describe('addressLine', () => {
	const own: Address = {
		kind: 'own',
		id: 'd1',
		host: 'shop.example.com',
		forceHttps: true,
		wwwRedirect: false,
		dns: { state: 'elsewhere', records: ['198.51.100.77'], fix: 'Point an A record at 203.0.113.8.' },
	}

	it('says why the record was left alone, rather than asking to point it here', () => {
		const note =
			'You changed the DNS record for shop.example.com at Cloudflare, so Stackstead left it alone: it still points at 198.51.100.77, not 203.0.113.8.'
		expect(addressLine({ ...own, note })).toBe(`Your domain. ${note}`)
		expect(addressLine(own)).toBe('Your domain. Point an A record at 203.0.113.8.')
	})

	it('keeps the certificate line under a note when the name points here', () => {
		const note = 'The DNS record for shop.example.com is missing in Cloudflare.'
		const ok = { ...own, dns: { state: 'points-here', records: ['203.0.113.8'] }, note }
		expect(
			addressLine({ ...ok, cert: { host: 'shop.example.com', notAfter: '', lastError: 'rate limited' } }),
		).toBe(`Your domain. ${note} The certificate was not issued: rate limited`)
	})

	it('says why the temporary address is used instead of the app-domain one', () => {
		expect(addressLine({ kind: 'temporary', host: 'web.example.sslip.io', note: 'for testing' })).toBe(
			'Its temporary address, for testing.',
		)
		const note =
			'You changed the DNS record for web.apps.example.com at Cloudflare, so Stackstead left it alone.'
		expect(addressLine({ kind: 'temporary', host: 'web.example.sslip.io', note })).toBe(
			`Its temporary address. ${note}`,
		)
	})
})
