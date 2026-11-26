import { describe, expect, it } from 'vitest'
import { groupOf } from '@/routes/apps/AppVariables'
import type { VarEntry } from '@/routes/services/queries'

const v = (over: Partial<VarEntry>): VarEntry => ({
	id: 'x',
	name: 'X',
	serviceId: null,
	secret: false,
	set: true,
	version: 1,
	...over,
})

describe('groupOf', () => {
	it('puts a set variable under Yours and an unset one under Empty', () => {
		expect(groupOf(v({ set: true }))).toBe('you')
		expect(groupOf(v({ set: false }))).toBe('empty')
	})
})
