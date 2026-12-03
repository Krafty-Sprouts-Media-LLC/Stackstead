// #1201: a deploy's restore-point step ("moment") has a plain name, says it
// was skipped and why, does not look pending, and a finished deploy does not
// open on it.
import { describe, expect, it } from 'vitest'
import { chosen, type Pipeline, rows, type Step } from '@/routes/deployments/model'

const d = {
	services: [
		{ id: 'web1', name: 'web' },
		{ id: 'db1', name: 'postgres' },
	],
	images: {},
	source: 'registry',
} as unknown as Pipeline

const at = '2026-12-01T10:00:00Z'
const step = (key: string, state: Step['state'], message?: string): Step => ({
	key,
	state,
	startedAt: at,
	runAt: at,
	finishedAt: at,
	message,
})

const finished: Step[] = [
	step('queued', 'succeeded'),
	step('pull', 'succeeded'),
	step(
		'moment:db1',
		'skipped',
		'Went on without it: postgres cannot go back to any second until its first base backup, tonight.',
	),
	step('release', 'succeeded'),
	step('start:web1', 'succeeded'),
	step('switch', 'succeeded'),
	step('stop', 'succeeded'),
]

describe('the restore point step', () => {
	it('is named plainly, with its database, and shows as skipped, not pending', () => {
		const list = rows(d, finished)
		const top = list.find((r) => r.key === 'moment')
		expect(top?.label).toBe('Name a restore point')
		expect(top?.state).toBe('skipped')
		const part = list.find((r) => r.key === 'moment:db1')
		expect(part?.parent).toBe('moment')
		expect(part?.label).toBe('postgres')
		expect(part?.message).toMatch(/Went on without it/)
		expect(list.some((r) => r.label === 'moment')).toBe(false)
	})

	it('comes before the release step', () => {
		const tops = rows(d, finished)
			.filter((r) => !r.parent)
			.map((r) => r.key)
		expect(tops.indexOf('moment')).toBeLessThan(tops.indexOf('release'))
	})

	it('is not what a finished deploy opens on', () => {
		expect(chosen(rows(d, finished))?.key).toBe('stop')
		// Even when it is the last step kept.
		const last = [
			step('queued', 'succeeded'),
			step('release', 'succeeded'),
			step('moment:db1', 'skipped', 'x'),
		]
		expect(chosen(rows(d, last))?.key).toBe('release')
	})
})
