// A try or an upgrade carries what the copies said about the tables' owners
// (#1290), when it passed and when a try did not match.
import { describe, expect, it } from 'vitest'
import { runWords, type UpgradeRun } from './Settings'

const RUN: UpgradeRun = {
	id: 'u1',
	kind: 'rehearsal',
	from: '17',
	to: '18',
	state: 'passed',
	rowsMatch: true,
	queriesMatch: true,
	tables: 12,
	took: 180_000,
	differences: [],
	reason: '',
	startedAt: '2026-12-03T10:00:00Z',
	endedAt: '2026-12-03T10:03:00Z',
	keptUntil: null,
	wentBackAt: null,
	canGoBack: false,
}
const NO_LOGIN = 'Made without a login, as none was found to copy: reporter.'

describe('runWords, owners', () => {
	it('a try that did not match keeps the owners words', () => {
		const lost =
			"Restored without the app's own owners: x. An upgrade copies the live database instead, and stops before the switch if that copy loses them too."
		expect(
			runWords({
				...RUN,
				state: 'failed',
				rowsMatch: false,
				differences: ['table tasks has 1 rows'],
				reason: lost,
			}),
		).toBe(
			`PostgreSQL 18 tried on a copy did not match: table tasks has 1 rows. Nothing live changed. ${lost}`,
		)
	})
	it('an upgrade that passed says roles made without a login', () => {
		expect(runWords({ ...RUN, kind: 'upgrade', reason: NO_LOGIN })).toBe(
			`Upgraded from PostgreSQL 17. ${NO_LOGIN}`,
		)
	})
})

describe('runWords, MariaDB (#96)', () => {
	it('names MariaDB and its lines', () => {
		const r: UpgradeRun = {
			...RUN,
			from: '11.4',
			to: '12.3',
			kind: 'upgrade',
			state: 'running',
			took: 120_000,
		}
		expect(runWords(r, 'MariaDB')).toBe('Upgrading its database to MariaDB 12.3: back in about 2 minutes.')
		expect(runWords({ ...r, state: 'passed', canGoBack: false }, 'MariaDB')).toBe(
			'Upgraded from MariaDB 11.4.',
		)
	})
})
