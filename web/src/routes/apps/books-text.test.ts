// What a part's settings say it books (#1724): a scheduled part books one
// copy, as the server's total counts it; a paused part books nothing, even
// with a schedule.
import { describe, expect, it } from 'vitest'
import { booksText } from './AppSettings'

const MB = 2 ** 20
type Settings = Parameters<typeof booksText>[0]['settings']
const set = (x: Partial<Settings>) => x as Settings
const base = { bookedBytes: 256 * MB, bookedWhy: 'half' as const, bookedPeakBytes: 0, liveSettings: null }

describe('booksText', () => {
	it('a scheduled part books what one run needs', () => {
		expect(booksText({ ...base, settings: set({ memoryBytes: 512 * MB, schedule: '0 * * * *' }) })).toBe(
			'Books about 256 MB: half its ceiling, until it has run a day. A scheduled part books this for its runs.',
		)
	})
	it('a paused part books nothing, schedule or not', () => {
		expect(booksText({ ...base, settings: set({ paused: true, schedule: '0 * * * *' }) })).toBe(
			'Books nothing while it is stopped.',
		)
	})
	it('reads the deployed schedule, not one only saved', () => {
		expect(
			booksText({
				...base,
				settings: set({ schedule: '0 * * * *' }),
				liveSettings: set({ memoryBytes: 512 * MB }),
			}),
		).toBe('Books about 256 MB: half its ceiling, until it has run a day.')
	})
})
