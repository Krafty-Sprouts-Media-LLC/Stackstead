import { describe, expect, it } from 'vitest'
import { appliesText, groupOf, partView, scopeOf } from '@/routes/apps/AppVariables'
import type { VarEntry } from '@/routes/services/queries'

const v = (over: Partial<VarEntry>): VarEntry => ({
	id: over.name ?? 'x',
	name: 'X',
	serviceId: null,
	secret: false,
	set: true,
	version: 1,
	...over,
})

const WEB = 'web-id'
const WORKER = 'worker-id'
const names = new Map([
	[WEB, 'telema'],
	[WORKER, 'telema-worker'],
])

describe('groupOf', () => {
	it('puts an empty variable under Needs a value, a copied example value apart, and the rest under Yours', () => {
		expect(groupOf(v({ set: false }))).toBe('needs')
		expect(groupOf(v({ set: true, fromExample: true }))).toBe('example')
		expect(groupOf(v({ set: true }))).toBe('yours')
	})
})

describe('scopeOf and appliesText', () => {
	it('says which parts a variable reaches, in words', () => {
		expect(appliesText(v({ scope: 'all' }), names)).toBeNull()
		expect(appliesText(v({ scope: 'part', serviceId: WORKER }), names)).toBe('telema-worker only')
		expect(appliesText(v({ scope: 'parts', limitedTo: [WEB, WORKER] }), names)).toBe(
			'telema, telema-worker only',
		)
	})
	it('says when a variable reaches no part, because its parts were removed', () => {
		const gone = v({ scope: 'none', limitedTo: ['removed'] })
		expect(appliesText(gone, names)).toMatch(/^No part gets it/)
		expect(partView([gone], 'removed')).toEqual([])
	})
	it('works out the scope from the place when the server gave none', () => {
		expect(scopeOf(v({ serviceId: WEB }))).toBe('part')
		expect(scopeOf(v({ limitedTo: [WEB] }))).toBe('parts')
		expect(scopeOf(v({}))).toBe('all')
	})
})

describe('partView', () => {
	it('shows what one part gets, each name once, its own over a shared one', () => {
		const all = [
			v({ name: 'SHARED', scope: 'all' }),
			v({ name: 'ONLY_WORKER', scope: 'parts', limitedTo: [WORKER] }),
			v({ name: 'LOG_LEVEL', scope: 'all', value: 'info' }),
			v({ name: 'LOG_LEVEL', serviceId: WORKER, scope: 'part', value: 'debug' }),
		]
		const webNames = partView(all, WEB).map((x) => x.name)
		expect(webNames).toEqual(['SHARED', 'LOG_LEVEL'])
		expect(partView(all, WEB).find((x) => x.name === 'LOG_LEVEL')?.value).toBe('info')

		const workerRows = partView(all, WORKER)
		expect(workerRows.map((x) => x.name).sort()).toEqual(['LOG_LEVEL', 'ONLY_WORKER', 'SHARED'])
		expect(workerRows.find((x) => x.name === 'LOG_LEVEL')?.value).toBe('debug')
	})
})
