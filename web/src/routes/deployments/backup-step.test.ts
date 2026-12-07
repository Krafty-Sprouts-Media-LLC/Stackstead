// #96 (review of #1489): a MariaDB or MySQL update's own backup is a step of
// its own, named plainly with its database, before the old copy stops.
import { describe, expect, it } from 'vitest'
import { type Pipeline, rows, type Step } from '@/routes/deployments/model'

const d = {
	services: [{ id: 'db1', name: 'shopdb' }],
	images: {},
	source: 'registry',
} as unknown as Pipeline

const at = '2026-12-07T06:00:00Z'
const step = (key: string, state: Step['state']): Step => ({
	key,
	state,
	startedAt: at,
	runAt: at,
	finishedAt: at,
})

describe('the backup step of a database update', () => {
	it('is named Backup, with its database under it, before the stop', () => {
		const list = rows(d, [
			step('queued', 'succeeded'),
			step('pull', 'succeeded'),
			step('backup:db1', 'succeeded'),
			step('start:db1', 'succeeded'),
			step('stop', 'succeeded'),
		])
		const top = list.find((r) => r.key === 'backup')
		expect(top?.label).toBe('Backup')
		expect(list.find((r) => r.key === 'backup:db1')?.label).toBe('shopdb')
		const tops = list.filter((r) => !r.parent).map((r) => r.key)
		expect(tops.indexOf('backup')).toBeLessThan(tops.indexOf('start'))
		expect(tops.indexOf('backup')).toBeLessThan(tops.indexOf('stop'))
	})
})
