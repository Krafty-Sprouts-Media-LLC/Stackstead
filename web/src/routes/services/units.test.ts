// #130: a deploy group is one deploy but counts by its parts.
import { describe, expect, it } from 'vitest'
import { unitsOf } from '@/routes/services/queries'

describe('unitsOf', () => {
	it('makes one unit per group with its parts, and one per lone part', () => {
		const svcs = [
			{ id: 'w', name: 'web', groupId: 'g' },
			{ id: 'a', name: 'api', groupId: 'g' },
			{ id: 'k', name: 'worker', groupId: 'g' },
			{ id: 'm', name: 'mailer', groupId: null },
		]
		const units = unitsOf(svcs)
		expect(units).toHaveLength(2)
		expect(units[0]).toEqual({
			kind: 'groups',
			id: 'g',
			name: 'web and its deploy group',
			serviceIds: ['w', 'a', 'k'],
		})
		expect(units[1]).toEqual({ kind: 'services', id: 'm', name: 'mailer' })
		expect(units.flatMap((u) => u.serviceIds ?? [u.id])).toHaveLength(4)
	})
	it('finds a group’s parts among all the services', () => {
		const all = [
			{ id: 'w', name: 'web', groupId: 'g' },
			{ id: 'a', name: 'api', groupId: 'g' },
		]
		expect(unitsOf([all[1]], all)[0].serviceIds).toEqual(['w', 'a'])
	})
})
