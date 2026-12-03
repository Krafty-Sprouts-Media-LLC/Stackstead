// The connection address the database page shows: the database's own user
// and name, the password escaped, a placeholder shown as it is.
import { describe, expect, it } from 'vitest'
import { connectionAddress, engineLabel, engineOf, linkVariable } from './queries'

describe('connectionAddress', () => {
	it('uses app when the database has no user of its own', () => {
		expect(connectionAddress({ engine: 'postgres', version: '17' }, 'db', 5432, 'abc')).toBe(
			'postgresql://app:abc@db:5432/app',
		)
	})
	it("uses an imported database's user and name, password escaped", () => {
		expect(
			connectionAddress(
				{ engine: 'postgres', version: '16', user: 'shop', dbName: 'orders' },
				'db',
				5432,
				'p@ss:w/rd',
			),
		).toBe('postgresql://shop:p%40ss%3Aw%2Frd@db:5432/orders')
	})
	it('shows a placeholder as it is', () => {
		expect(connectionAddress({ engine: 'redis', version: '8' }, 'cache', 6379, '<password>')).toBe(
			'redis://:<password>@cache:6379/0',
		)
	})
})

describe('Valkey (#864)', () => {
	it('speaks Redis: a redis:// address and REDIS_URL', () => {
		expect(connectionAddress({ engine: 'valkey', version: '9' }, 'cache', 6379, 'pw')).toBe(
			'redis://:pw@cache:6379/0',
		)
		expect(linkVariable('valkey', 'cache', false)).toBe('REDIS_URL')
		expect(linkVariable('valkey', 'cache', true)).toBe('REDIS_URL_CACHE')
	})
	it('is named Valkey', () => {
		expect(engineOf({ image: 'valkey/valkey', tag: '9@sha256:ab' })).toEqual({
			engine: 'valkey',
			label: 'Valkey 9',
		})
		expect(engineLabel({ engine: 'valkey', version: '8' })).toBe('Valkey 8')
	})
})
