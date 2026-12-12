// #130: a deploy group is one deploy but counts by its parts.
import { describe, expect, it } from 'vitest'
import { headProblems, type Problem, unitsOf, waitsOnGitHub } from '@/routes/services/queries'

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

// #1906: each card is headed with its own part, not with its deploy group's first.
describe('headProblems', () => {
	const group = { kind: 'groups' as const, id: 'g', name: 'web and its deploy group', serviceIds: ['w', 'k'] }
	const p = (part: string, what: string): Problem => ({ what, matters: 'm', todo: 't', part })
	it('heads a card with its own part, whichever part the unit is named for', () => {
		const out = headProblems([[p('web', 'It has no image.'), p('worker', 'worker is waiting.')]], [group])
		expect(out.map((x) => x.what)).toEqual(['web: It has no image.', 'worker is waiting.'])
		expect(out.some((x) => x.what.includes('deploy group'))).toBe(false)
	})
	it('keeps the unit name for a problem about the whole deploy, when there are several units', () => {
		const lone = { kind: 'services' as const, id: 'm', name: 'mailer' }
		const whole: Problem = { what: 'No server.', matters: 'm', todo: 't' }
		expect(headProblems([[whole], [whole]], [group, lone]).map((x) => x.what)).toEqual([
			'web and its deploy group: No server.',
			'mailer: No server.',
		])
		expect(headProblems([[whole]], [group])[0].what).toBe('No server.')
	})
})

describe('waitsOnGitHub', () => {
	it('is true only when every problem that blocks is a first deploy that comes from GitHub', () => {
		const gh: Problem = { what: 'a', matters: 'm', todo: 't', code: 'first_deploy_on_github' }
		const other: Problem = { what: 'b', matters: 'm', todo: 't' }
		expect(waitsOnGitHub([gh, { ...gh, part: 'worker' }])).toBe(true)
		expect(waitsOnGitHub([gh, other])).toBe(false)
		expect(waitsOnGitHub([gh, { ...other, warning: true }])).toBe(true)
		expect(waitsOnGitHub([])).toBe(false)
	})
})
