// Orbit's shape (redesign/v10 orbit-topology.js): the middle part, the declared links only, the
// circle or the two rows, and no Orbit where it cannot be drawn legibly or past ten parts.
import { describe, expect, it } from 'vitest'
import type { MapPart } from '@/api/app-map'
import { hubOf, ORBIT_MAX_PARTS, openingView, orbitEdges, orbitShape } from '@/routes/apps/orbit-shape'

const part = (id: string, role: MapPart['role'], more: Partial<MapPart> = {}): MapPart => ({
	id,
	name: id,
	kind: ['database', 'cache', 'search'].includes(role) ? 'database' : 'app',
	role,
	replicas: 1,
	status: 'running',
	port: 0,
	public: false,
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: null,
	reaches: [],
	...more,
})

describe('orbitShape', () => {
	it('puts the public web part in the middle, its four stores around it (Bingegy)', () => {
		const parts = [
			part('pg', 'database'),
			part('web', 'web', { public: true, reaches: ['pg', 'redis', 'search', 'files'] }),
			part('redis', 'cache'),
			part('search', 'search'),
			part('files', 'files', { kind: 'outside', outside: true }),
		]
		const s = orbitShape(parts)
		expect(s?.hub.id).toBe('web')
		expect(s?.radial).toBe(true)
		expect(s?.edges).toEqual([
			['visitors', 'web'],
			['web', 'pg'],
			['web', 'redis'],
			['web', 'search'],
			['web', 'files'],
		])
	})

	it('draws rows when a worker shares the stores (Telema)', () => {
		const parts = [
			part('web', 'web', { public: true, reaches: ['pg', 'redis', 'files'] }),
			part('worker', 'worker', { reaches: ['pg', 'redis', 'files'] }),
			part('pg', 'database'),
			part('redis', 'cache'),
			part('files', 'files', { kind: 'outside', outside: true }),
		]
		const s = orbitShape(parts)
		expect(s?.radial).toBe(false)
		expect(s?.rows.map((r) => r.map((p) => p.id))).toEqual([
			['web', 'worker'],
			['pg', 'redis', 'files'],
		])
		// A shared database is drawn once, with a line from each part that reaches it.
		expect(s?.edges.filter(([, to]) => to === 'pg')).toEqual([
			['web', 'pg'],
			['worker', 'pg'],
		])
	})

	it('puts the middle part in the middle of three', () => {
		const parts = [
			part('web', 'web', { public: true }),
			part('job', 'job', { reaches: ['web'] }),
			part('worker', 'worker'),
		]
		expect(orbitShape(parts)?.rows[0].map((p) => p.id)).toEqual(['job', 'web', 'worker'])
	})

	it('never links a part to itself, twice, or to a part not in the app', () => {
		const parts = [
			part('web', 'web', { public: true, reaches: ['web', 'pg', 'pg', 'gone'] }),
			part('pg', 'database'),
		]
		expect(orbitEdges(parts)).toEqual([
			['visitors', 'web'],
			['web', 'pg'],
		])
	})

	it('draws a private app with no Visitors and a lone part with no link (Almanica)', () => {
		const s = orbitShape([part('worker', 'worker')])
		expect(s?.hub.id).toBe('worker')
		expect(s?.edges).toEqual([])
		expect(s?.radial).toBe(true)
	})

	it('has no Orbit for no parts or more than ten', () => {
		expect(orbitShape([])).toBeNull()
		const many = Array.from({ length: ORBIT_MAX_PARTS + 1 }, (_, i) => part(`p${i}`, 'worker'))
		expect(orbitShape(many)).toBeNull()
	})

	// #2148: it was offered only up to three parts that run code and four that keep data.
	it('draws any app up to ten parts, in as many rows as it needs, each part once', () => {
		const ids = (n: number, p: string) => Array.from({ length: n }, (_, i) => `${p}${i}`)
		const parts = [
			part('web', 'web', { public: true }),
			...ids(4, 'w').map((x) => part(x, 'worker', { reaches: ['d0'] })),
			...ids(5, 'd').map((x) => part(x, 'database')),
		]
		const s = orbitShape(parts)
		expect(s?.rows.map((r) => r.map((p) => p.id))).toEqual([
			['w0', 'web', 'w1'],
			['w2', 'w3'],
			['d0', 'd1', 'd2'],
			['d3', 'd4'],
		])
		expect(openingView(parts, s, null)).toBe('orbit')
	})

	it('picks the middle part: public, else web, else an app part, else the first', () => {
		expect(hubOf([part('pg', 'database'), part('w', 'worker')])?.id).toBe('w')
		expect(hubOf([part('pg', 'database')])?.id).toBe('pg')
	})
})

describe('openingView', () => {
	const few = [part('web', 'web', { public: true })]
	it('opens on Orbit when it can, keeps the person’s choice', () => {
		expect(openingView(few, orbitShape(few), null)).toBe('orbit')
		expect(openingView(few, orbitShape(few), 'map')).toBe('map')
	})
	it('opens on List above ten parts, on Map when Orbit cannot draw it', () => {
		const many = Array.from({ length: 11 }, (_, i) => part(`p${i}`, 'worker'))
		expect(openingView(many, null, null)).toBe('list')
		expect(openingView(many, null, 'orbit')).toBe('list')
		expect(openingView(few, null, null)).toBe('map')
	})
})
