// The deploy panel says one cause once (#2169).
import { describe, expect, it } from 'vitest'
import { joinProblems } from '@/routes/apps/part/DeployDialog'
import type { Problem } from '@/routes/services/queries'

const p = (what: string, more: Partial<Problem> = {}) =>
	({ what, matters: 'It cannot be downloaded.', todo: 'Fix the login.', ...more }) as Problem

describe('joinProblems', () => {
	it('puts the parts with the same problem in one line, and keeps different ones apart', () => {
		const got = joinProblems([
			p('web: ghcr.io refused'),
			p('worker: ghcr.io refused'),
			p('worker: DATABASE_URL is not set'),
			p('web: ghcr.io refused', { todo: 'Something else.' }),
			p('The server is full'),
		])
		expect(got.map((x) => x.what)).toEqual([
			'web, worker: ghcr.io refused',
			'worker: DATABASE_URL is not set',
			'web: ghcr.io refused',
			'The server is full',
		])
	})

	it('never joins a warning with what blocks', () => {
		expect(joinProblems([p('web: slow'), p('api: slow', { warning: true })])).toHaveLength(2)
	})
})
