// Tests for the rebuild warning (#782): which addresses tie the control
// server to its IP, and what stands in the way of a rebuild.
import { describe, expect, it } from 'vitest'
import { ipBased, rebuildRisks } from '@/routes/settings/rebuild'

describe('ipBased', () => {
	it('finds addresses made from an IP', () => {
		for (const h of [
			'49-12-188-31.sslip.io',
			'2-29-105-75.sslip.io:7443',
			'10.0.0.5.nip.io',
			'203.0.113.7',
			'[2001:db8::1]',
			'2001:db8::1',
		]) {
			expect(ipBased(h), h).toBe(true)
		}
	})
	it('not a domain someone owns', () => {
		for (const h of ['panel.kraftysprouts.app', 'stackstead.example.com', 'deadbeef.io', 'cafe.example']) {
			expect(ipBased(h), h).toBe(false)
		}
	})
})

describe('rebuildRisks', () => {
	const good = { state: 'covered' as const, storage: true }
	it('says nothing when the address is a domain and the backup is fresh', () => {
		expect(rebuildRisks({ host: 'panel.kraftysprouts.app', backup: good })).toEqual([])
	})
	it('names an IP-based address, and how to fix it', () => {
		const r = rebuildRisks({ host: '49-12-188-31.sslip.io', backup: good })
		expect(r).toHaveLength(1)
		expect(r[0]).toMatch(/joined again/)
		expect(r[0]).toMatch(/your own domain/)
	})
	it('names a backup that is not set, late or failing', () => {
		expect(rebuildRisks({ host: 'panel.example.com', backup: null })[0]).toMatch(
			/Choose a storage under Its own backup.*Once State says Covered/,
		)
		expect(rebuildRisks({ host: 'panel.example.com', backup: { state: 'none', storage: true } })[0]).toMatch(
			/See Its own backup for its state/,
		)
		expect(
			rebuildRisks({ host: 'panel.example.com', backup: { state: 'covered', storage: false } })[0],
		).toMatch(/not set/)
		expect(rebuildRisks({ host: 'panel.example.com', backup: { state: 'late', storage: true } })[0]).toMatch(
			/late/,
		)
		expect(
			rebuildRisks({ host: 'panel.example.com', backup: { state: 'failing', storage: true } })[0],
		).toMatch(/failing/)
	})
	it('lists both when both stand in the way', () => {
		expect(rebuildRisks({ host: '49-12-188-31.sslip.io', backup: null })).toHaveLength(2)
	})
})

describe('rebuildRisks when the backup could not be read', () => {
	it('says nothing about it, rather than something that may be false', () => {
		expect(rebuildRisks({ host: 'panel.example.com', backup: undefined })).toEqual([])
	})
})
