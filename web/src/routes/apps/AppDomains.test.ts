import { describe, expect, it } from 'vitest'
import { httpsBad, httpsWords, privateName, waitWords } from '@/routes/apps/AppDomains'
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

// #858 review: what the block under a new domain says, from what the server says of it.
describe('waitWords', () => {
	const added = (over: Partial<Extract<Address, { kind: 'own' }>> = {}): Address =>
		own({ host: 'shop.example.com', cert: undefined, dns: { state: 'missing', records: [] }, ...over })
	it('shows the CNAME to the Stackstead address, with Copy', () => {
		const w = waitWords(added({ record: { type: 'CNAME', value: 'web.203-0-113-7.sslip.io' } }))
		expect(w.intro).toBe('Add this record where shop.example.com’s DNS is kept:')
		expect(w.record).toBe('shop.example.com  CNAME  web.203-0-113-7.sslip.io')
		expect(w.copy).toBe('web.203-0-113-7.sslip.io')
		expect(w.line).toEqual({
			tone: 'wait',
			text: 'Checking every few seconds. It usually takes a minute or two; it can take an hour.',
		})
	})
	it('says an apex takes an AAAA record on an IPv6 server', () => {
		const w = waitWords(added({ host: 'example.co.uk', record: { type: 'AAAA', value: '2001:db8::7' } }))
		expect(w.intro).toBe(
			'Add this record where example.co.uk’s DNS is kept (a bare domain takes an AAAA record):',
		)
		expect(w.record).toBe('example.co.uk  AAAA  2001:db8::7')
	})
	it('never shows a blank value: no record while the server address is not known, and no Copy', () => {
		const w = waitWords(added())
		expect(w.intro).toBe(
			'The server’s address is not known yet, so the record to add shows here once it has connected.',
		)
		expect(w.record).toBeNull()
		expect(w.copy).toBeNull()
	})
	it('says Stackstead makes the record in a zone it manages, with no record to add', () => {
		const w = waitWords(added({ managed: true, record: { type: 'CNAME', value: 'web.x.sslip.io' } }))
		expect(w.intro).toBe('Stackstead makes this record in Cloudflare.')
		expect(w.record).toBeNull()
		expect(w.copy).toBeNull()
	})
	it('stops checking and says where the domain points instead, with the record to change', () => {
		const w = waitWords(
			added({
				record: { type: 'A', value: '203.0.113.7' },
				host: 'example.com',
				dns: { state: 'elsewhere', records: ['198.51.100.4'] },
			}),
		)
		expect(w.intro).toBe(
			'Change this record where example.com’s DNS is kept (a bare domain takes an A record):',
		)
		expect(w.line).toEqual({ tone: 'warn', text: 'example.com points to 198.51.100.4, not this server.' })
	})
	it('names the records the server found are not its own, whatever addresses it has', () => {
		const w = waitWords(
			added({
				record: { type: 'A', value: '203.0.113.7' },
				host: 'example.com',
				dns: {
					state: 'elsewhere',
					records: ['203.0.113.7', '2001:db8::7', '198.51.100.9'],
					elsewhere: ['198.51.100.9'],
				},
			}),
		)
		expect(w.line.text).toBe('example.com points to 198.51.100.9, not this server.')
	})
	it('says when the Stackstead address is not ready yet, not that the server address is unknown', () => {
		const w = waitWords(added({ recordWait: 'stackstead' }))
		expect(w.intro).toBe(
			'The app’s Stackstead address is not ready yet, so the record to add shows here once it is.',
		)
		expect(w.record).toBeNull()
		expect(w.copy).toBeNull()
	})
	it('says when it was found', () => {
		const w = waitWords(
			added({ record: { type: 'CNAME', value: 'w' }, dns: { state: 'points-here', records: [] } }),
		)
		expect(w.line).toEqual({ tone: 'found', text: 'Found it. Issuing the certificate…' })
	})
})
