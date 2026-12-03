import { describe, expect, it } from 'vitest'
import { cnameTarget, httpsBad, httpsWords, privateName } from '@/routes/apps/AppDomains'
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
		const failed = own({ cert: { host: 'x', notAfter: days(3), lastError: 'rate limited' } })
		expect(httpsWords(failed, now)).toBe('Not issued: rate limited')
		expect(httpsBad(failed, now)).toBe(true)
		const out = own({ cert: { host: 'x', notAfter: days(-2) } })
		expect(httpsWords(out, now)).toBe('Ran out')
		expect(httpsBad(out, now)).toBe(true)
		// Waiting is not a failure: it stays quiet.
		expect(httpsBad(own({ cert: undefined }), now)).toBe(false)
	})
	it('says a Stackstead address renews by itself', () => {
		expect(httpsWords({ kind: 'temporary', host: 'a.sslip.io', note: 'for testing' }, now)).toBe(
			'Renewed by itself',
		)
	})
})

describe('privateName', () => {
	it('is the part’s service name on the network', () => {
		expect(privateName('web')).toBe('web')
		expect(privateName('telema-pg')).toBe('telema-pg')
	})
	it('never keeps a space or capitals, which a name on the network cannot have', () => {
		expect(privateName('PostgreSQL 18')).toBe('postgresql-18')
	})
})

// #858: the record to add for a new domain points at an address that already
// reaches the app, never at the new domain itself.
describe('cnameTarget', () => {
	const temp: Address = { kind: 'temporary', host: 'web.203-0-113-7.sslip.io', note: '', role: 'redirect' }
	it('points at the Stackstead address when the new domain became the main one', () => {
		const added = own({
			id: 'd2',
			host: 'shop.example.com',
			role: 'main',
			dns: { state: 'missing', records: [] },
		})
		expect(cnameTarget([added, temp], 'shop.example.com')).toBe('web.203-0-113-7.sslip.io')
	})
	it('points at your main domain when the new one only sends visitors there', () => {
		const mainOwn = own({ host: 'www.shop.app', role: 'main' })
		const added = own({ id: 'd2', host: 'shop.example.com', role: 'redirect' })
		expect(cnameTarget([mainOwn, temp, added], 'shop.example.com')).toBe('www.shop.app')
	})
	it('points at the Stackstead address when there is no domain of yours', () => {
		expect(cnameTarget([{ ...temp, role: 'main' }], 'shop.example.com')).toBe('web.203-0-113-7.sslip.io')
	})
})
