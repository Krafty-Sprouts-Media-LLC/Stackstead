import { describe, expect, it } from 'vitest'
import { dnsNote } from '@/routes/apps/AppDomains'
import type { Address } from '@/routes/services/queries'

// #1245: a DNS record Stackstead left alone because it was changed at
// Cloudflare is said on its address, in the server's words. On V7's
// Addresses the note takes the place of the DNS fix when the name does not
// point here, and shows under the address otherwise.
describe('dnsNote', () => {
	const own: Address = {
		kind: 'own',
		id: 'd1',
		host: 'shop.example.com',
		forceHttps: true,
		wwwRedirect: false,
		dns: { state: 'elsewhere', records: ['198.51.100.77'], fix: 'Point an A record at 203.0.113.8.' },
	}

	it('gives the server’s note on an own address, and nothing without one', () => {
		const note = 'You changed the DNS record for shop.example.com at Cloudflare, so Stackstead left it alone.'
		expect(dnsNote({ ...own, note })).toBe(note)
		expect(dnsNote(own)).toBeUndefined()
	})

	it('gives a temporary address’s note, but not its "for testing"', () => {
		expect(dnsNote({ kind: 'temporary', host: 'web.example.sslip.io', note: 'for testing' })).toBeUndefined()
		const note =
			'You changed the DNS record for web.apps.example.com at Cloudflare, so Stackstead left it alone.'
		expect(dnsNote({ kind: 'temporary', host: 'web.example.sslip.io', note })).toBe(note)
	})
})
