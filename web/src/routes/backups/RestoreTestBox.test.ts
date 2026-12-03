// The restore-test box says keys for Redis, even when it counted none (#1100).
import { describe, expect, it } from 'vitest'
import type { RestoreTestLast } from '@/api/backups'
import { restoreTestCopy } from './RestoreTestBox'

const base: RestoreTestLast = {
	part: 'database',
	app: 'SISEtest',
	label: 'Redis',
	state: 'passed',
	found: {},
	reason: '',
	endedAt: new Date().toISOString(),
}

describe('restoreTestCopy for Redis', () => {
	it('says keys, never tables', () => {
		expect(restoreTestCopy({ ...base, engine: 'redis' }, null).body).toBe(
			"SISEtest's Redis was restored into a throwaway copy, opened, and its 0 keys counted.",
		)
		expect(restoreTestCopy({ ...base, engine: 'redis', found: { keys: 1 } }, null).body).toContain(
			'its 1 key counted',
		)
	})
	it('a Valkey counts keys too (#864)', () => {
		expect(
			restoreTestCopy({ ...base, engine: 'valkey', label: 'Valkey', found: { keys: 3 } }, null).body,
		).toBe("SISEtest's Valkey was restored into a throwaway copy, opened, and its 3 keys counted.")
	})
	it('knows Redis by its label from an older server', () => {
		expect(restoreTestCopy(base, null).body).toContain('its 0 keys counted')
	})
	it('PostgreSQL still counts tables', () => {
		expect(
			restoreTestCopy({ ...base, engine: 'postgres', label: 'PostgreSQL', found: { tables: 4 } }, null).body,
		).toContain('its 4 tables counted')
	})
})

// #1268: a pass whose copy lost its tables' owners says so.
describe('restoreTestCopy, owners', () => {
	it('a pass carries the reason the server gave', () => {
		const why =
			"Restored without the app's own owners: the dump's table owners could not be read (it was empty). Its own database user may not reach these tables."
		const body = restoreTestCopy(
			{ ...base, engine: 'postgres', label: 'PostgreSQL', found: { tables: 4 }, reason: why },
			null,
		).body
		expect(body).toContain('its 4 tables counted.')
		expect(body).toContain(why)
	})
})
