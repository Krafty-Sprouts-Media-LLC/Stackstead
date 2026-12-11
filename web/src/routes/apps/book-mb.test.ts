// What a new part books in Add app follows how it is made (#1733): a
// Postgres-family image books the measured figure as a Stackstead database
// and, run as a plain part, what the server counts for its image alone.
import { describe, expect, it } from 'vitest'
import { bookMb, type Part } from './add-app-queries'

const vector = {
	memoryMb: 1024,
	engine: 'postgres',
	estimateMb: 170,
	estimateDatabaseMb: 170,
	estimatePlainMb: undefined,
} as Partial<Part>

describe('bookMb', () => {
	it('books the measured figure as a database', () => {
		expect(bookMb({ ...vector, kind: 'database' } as Part)).toEqual({ mb: 170, why: 'kind' })
	})
	it('books half its ceiling run as a plain part with an unmeasured image', () => {
		expect(bookMb({ ...vector, kind: 'image' } as Part)).toEqual({ mb: 512, why: 'half' })
	})
	it('keeps the measured figure for a plain part whose image was measured', () => {
		expect(bookMb({ ...vector, kind: 'image', estimatePlainMb: 170 } as Part)).toEqual({
			mb: 170,
			why: 'kind',
		})
	})
	it('a part with no engine uses its own figure', () => {
		expect(bookMb({ memoryMb: 1024, kind: 'image', estimateMb: 180 } as Part)).toEqual({
			mb: 180,
			why: 'kind',
		})
	})
	it('a profiled part left out books what it is kept as', () => {
		expect(bookMb({ ...vector, kind: 'left-out', keepAs: 'database' } as Part)).toEqual({
			mb: 170,
			why: 'kind',
		})
	})
})
