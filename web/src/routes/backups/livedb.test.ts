import { describe, expect, it } from 'vitest'
import { dumpNote, liveDbNote } from './ServiceBackups'

// #599: a volume holding a database engine's files names the engine and
// says the restore test cannot tell whether the copy starts.
describe('liveDbNote', () => {
	it('names a server engine and suggests a dump', () => {
		const note = liveDbNote('MySQL')
		expect(note).toContain('running MySQL database')
		expect(note).toContain('only counts files')
		expect(note).toContain('dump')
		expect(note).not.toContain('Stackstead database')
	})
	it('offers a Stackstead database for PostgreSQL', () => {
		expect(liveDbNote('PostgreSQL')).toContain('move it to a Stackstead database')
	})
	it('keeps the SQLite wording', () => {
		expect(liveDbNote('SQLite')).toContain('SQLite database file')
	})
})

// #1428: a MySQL or MariaDB app part says what its files backup did about
// the database.
describe('dumpNote', () => {
	it('says the dump is in each restore point', () => {
		expect(dumpNote('dump')).toContain('stackstead-dump.sql')
		// #2061: ClickHouse's own backup, by its file.
		expect(dumpNote('dump', false, 'backups/stackstead-dump.zip')).toContain('backups/stackstead-dump.zip')
		expect(dumpNote('dump', false, 'backups/stackstead-dump.zip')).not.toContain('stackstead-dump.sql')
	})
	it('names the TimescaleDB exception for PostgreSQL only', () => {
		expect(dumpNote('dump', true)).toContain('TimescaleDB')
		expect(dumpNote('dump')).not.toContain('TimescaleDB')
		expect(dumpNote('dump', false)).not.toContain('TimescaleDB')
	})
	it('says a stopped part was copied whole', () => {
		expect(dumpNote('stopped')).toContain('copied whole')
	})
	// #1561 item 3: a user that is no superuser dumps only its own database.
	it('says when only its own database was dumped, and how to dump them all', () => {
		expect(dumpNote('one')).toContain('Only its own database')
		expect(dumpNote('one')).toContain('POSTGRESQL_POSTGRES_PASSWORD')
	})
	it('warns when nothing was dumped', () => {
		expect(dumpNote('missing')).toContain('may not restore')
	})
	it('says nothing for any other part', () => {
		expect(dumpNote('')).toBe('')
		expect(dumpNote(undefined)).toBe('')
	})
})
