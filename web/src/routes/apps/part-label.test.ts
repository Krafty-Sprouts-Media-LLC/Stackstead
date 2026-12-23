import { describe, expect, it } from 'vitest'
import { partLabel } from '@/routes/apps/app-state'

describe('partLabel', () => {
	it('names a database by its engine and major version', () => {
		expect(partLabel({ kind: 'database', name: 'postgres', image: 'postgres', tag: '18' })).toBe(
			'PostgreSQL 18',
		)
		expect(partLabel({ kind: 'database', name: 'cache', image: 'valkey/valkey', tag: '8.1-alpine' })).toBe(
			'Valkey 8',
		)
		expect(
			partLabel({ kind: 'database', name: 'events', image: 'clickhouse/clickhouse-server', tag: 'latest' }),
		).toBe('ClickHouse')
	})
	it('keeps an app part, or an engine it does not know, by its own name', () => {
		expect(partLabel({ kind: 'app', name: 'ofelia', image: 'mcuadros/ofelia', tag: 'latest' })).toBe('ofelia')
		expect(partLabel({ kind: 'database', name: 'store', image: 'some/thing', tag: '1' })).toBe('store')
	})
})
