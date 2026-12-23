import { describe, expect, it } from 'vitest'
import { waitWords } from '@/routes/apps/AppDomains'
import { frontPart } from '@/routes/apps/app-state'
import type { Address } from '@/routes/services/queries'

const part = (name: string, p: object = {}) => ({ name, kind: 'app', role: 'web', public: true, ...p })

// #2008: an app with two parts on the internet has the address of the one visitors land on.
describe('frontPart', () => {
	it('is web, whatever the order', () => {
		expect(frontPart([part('api'), part('Web')])?.name).toBe('Web')
	})
	it('is the first that serves a site when none is called web, and never a closed part', () => {
		expect(
			frontPart([part('web', { public: false }), part('jobs', { role: 'worker' }), part('site')])?.name,
		).toBe('site')
		expect(frontPart([part('web', { public: false })])).toBeUndefined()
	})
})

// #2006: no record is suggested for a domain that already sends visitors here.
describe('waitWords', () => {
	const own = (state: string): Address =>
		({
			kind: 'own',
			id: 'd1',
			host: 'api.example.com',
			forceHttps: true,
			wwwRedirect: false,
			dns: { state, records: [] },
			record: { type: 'CNAME', value: 'api.203-0-113-7.sslip.io' },
		}) as unknown as Address

	it('gives the record only while the DNS does not point here', () => {
		expect(waitWords(own('missing'))).toMatchObject({ copy: 'api.203-0-113-7.sslip.io' })
		for (const state of ['points-here', 'proxied-cloudflare']) {
			const w = waitWords(own(state))
			expect(w).toMatchObject({ record: null, copy: null, line: { tone: 'found' } })
			expect(w.intro).toMatch(/nothing to add/)
		}
	})
})
