// biome-ignore-all lint/suspicious/noTemplateCurlyInString: the string is a ${NAME} reference a file holds, not a template
// One row for each name (#2478, #2479): which parts read which value, and where an empty one is in the way.
import { describe, expect, it } from 'vitest'
import { emptyOn, groupName, groupNames, listed, whoReads } from '@/routes/apps/variable-names'
import type { VarEntry } from '@/routes/services/queries'

const PARTS = ['web', 'gen', 'mnt', 'med', 'sea'].map((id) => ({ id, name: id }))
const shared = (over: Partial<VarEntry> = {}): VarEntry => ({
	id: 's',
	name: 'X',
	serviceId: null,
	secret: false,
	set: true,
	version: 1,
	scope: 'all',
	value: 'a',
	...over,
})
const own = (part: string, over: Partial<VarEntry> = {}): VarEntry =>
	shared({ id: `o-${part}`, serviceId: part, scope: 'part', ...over })
const says = (rows: VarEntry[]) => groupName('X', rows, PARTS).values.map((v) => [v.row.value, v.parts])

describe('groupName', () => {
	it('gives each value once, with the parts that really read it', () => {
		expect(says([shared(), own('med', { value: 'b' })])).toEqual([
			['a', ['web', 'gen', 'mnt', 'sea']],
			['b', ['med']],
		])
	})

	it('puts parts with an equal own value together, the shared one too', () => {
		expect(says([shared(), own('web'), own('gen', { value: 'b' }), own('mnt', { value: 'b' })])).toEqual([
			['a', ['web', 'med', 'sea']],
			['b', ['gen', 'mnt']],
		])
	})

	it('a value limited to some parts does not claim those with their own', () => {
		const rows = [
			shared({ scope: 'parts', limitedTo: ['web', 'gen', 'mnt'] }),
			own('gen', { value: 'b' }),
			own('mnt', { value: 'c' }),
		]
		expect(says(rows)).toEqual([
			['a', ['web']],
			['b', ['gen']],
			['c', ['mnt']],
		])
	})

	it('compares secrets by what the server says, never by a value', () => {
		const secret = { secret: true, value: undefined }
		const g = groupName(
			'X',
			[
				own('web', { ...secret, sameAs: 'o-web' }),
				own('gen', { ...secret, sameAs: 'o-gen' }),
				own('mnt', { ...secret, sameAs: 'o-gen' }),
			],
			PARTS,
		)
		expect(g.values.map((v) => v.parts)).toEqual([['web'], ['gen', 'mnt']])
		expect(g.secret).toBe(true)
	})

	it('a shared value every part has replaced is still there, read by none', () => {
		const g = groupName('X', [shared(), ...PARTS.map((p) => own(p.id, { value: 'b' }))], PARTS)
		expect(g.values.map((v) => v.parts.length)).toEqual([0, 5])
		expect(g.unused).toEqual([])
	})

	it('names the parts whose empty value is in the way, secrets too', () => {
		const g = groupName(
			'X',
			[
				shared({ secret: true, value: undefined, sameAs: 's' }),
				own('web', { secret: true, value: undefined, empty: true }),
				own('gen', { secret: true, value: undefined, sameAs: 'o-gen' }),
			],
			PARTS,
		)
		expect(g.unused).toEqual([{ part: 'web', id: 'o-web' }])
	})

	it('an empty value is in nobody’s way when nothing is set for that part, or that is empty too', () => {
		expect(groupName('X', [own('web', { value: '' })], PARTS).unused).toEqual([])
		expect(groupName('X', [shared({ value: '' }), own('web', { value: '' })], PARTS).unused).toEqual([])
		expect(
			groupName('X', [shared({ scope: 'parts', limitedTo: ['gen'] }), own('web', { value: '' })], PARTS)
				.unused,
		).toEqual([])
	})

	it('a part that refers to its own name reads the shared value, or nothing', () => {
		const follows = own('web', { value: '${X:-}', follows: true })
		const g = groupName('X', [shared(), follows], PARTS)
		expect(g.values).toHaveLength(1)
		expect(g.values[0].parts).toHaveLength(5)
		expect(g.unused).toEqual([])
		const alone = groupName('X', [follows], PARTS)
		expect(alone.values.map((v) => [v.empty, v.parts])).toEqual([[true, ['web']]])
	})

	it('leaves out what is to be removed, unless all of it is', () => {
		const left = groupName('X', [shared(), own('web', { value: 'b', pending: 'deleted' })], PARTS)
		expect(left.values).toHaveLength(1)
		expect(left.staged).toHaveLength(1)
		expect(left.gone).toBe(false)
		const gone = groupName('X', [shared({ pending: 'deleted' })], PARTS)
		expect(gone.gone).toBe(true)
		expect(gone.values[0].row.value).toBe('a')
	})
})

describe('groupNames', () => {
	it('gives each name once, in order', () => {
		const rows = [shared({ name: 'B' }), own('web', { name: 'A' }), own('web', { name: 'B', value: 'c' })]
		expect(groupNames(rows, PARTS).map((g) => [g.name, g.values.length])).toEqual([
			['B', 2],
			['A', 1],
		])
	})
})

describe('the words', () => {
	it('says who reads a value without “only” and without a long list', () => {
		expect(whoReads(['web', 'gen', 'mnt', 'med', 'sea'], PARTS)).toBe('Every part')
		expect(whoReads(['web'], PARTS)).toBe('web')
		expect(whoReads(['web', 'med'], PARTS)).toBe('web and med')
		expect(whoReads(['web', 'gen', 'med'], PARTS)).toBe('web and 2 others')
		expect(whoReads([], PARTS)).toBe('No part')
	})

	it('says where a value is empty', () => {
		expect(emptyOn(['web', 'gen', 'mnt', 'med', 'sea'], PARTS)).toBe('all 5 parts')
		expect(emptyOn(['web', 'gen', 'med'], PARTS)).toBe('web, gen and med')
		expect(listed([])).toBe('')
	})
})
