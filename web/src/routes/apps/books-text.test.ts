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
			'Books about 256 MB: half its ceiling, until it has run a day. It books this all the time, so the memory is free whenever its schedule runs it.',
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
	it('a deployed schedule counts until the change is deployed', () => {
		expect(booksText({ ...base, settings: set({}), liveSettings: set({ schedule: '0 * * * *' }) })).toMatch(
			/whenever its schedule runs it\.$/,
		)
	})
	it('a pause only saved still books', () => {
		expect(booksText({ ...base, settings: set({ paused: true }), liveSettings: set({}) })).toBe(
			'Books about 256 MB: half its ceiling, until it has run a day.',
		)
	})
	it('a measured scheduled part says its peak, then the schedule', () => {
		expect(
			booksText({
				bookedBytes: 640 * MB,
				bookedWhy: 'measured',
				bookedPeakBytes: 512 * MB,
				liveSettings: null,
				settings: set({ memoryBytes: 1024 * MB, schedule: '0 * * * *' }),
			}),
		).toBe(
			'Books 640 MB: its busiest moment this week, 512 MB, plus 25%. It books this all the time, so the memory is free whenever its schedule runs it.',
		)
	})
	// #1757: the server counts each copy, so the page says the figure is per copy.
	it('a part with several copies says each books this', () => {
		expect(booksText({ ...base, settings: set({ memoryBytes: 512 * MB, replicas: 3 }) })).toBe(
			'Books about 256 MB: half its ceiling, until it has run a day. Each of its 3 copies books this.',
		)
	})
	it('one copy says nothing more', () => {
		expect(booksText({ ...base, settings: set({ memoryBytes: 512 * MB, replicas: 1 }) })).toBe(
			'Books about 256 MB: half its ceiling, until it has run a day.',
		)
	})
	it('counts the deployed copies, not ones only saved', () => {
		expect(
			booksText({
				...base,
				settings: set({ replicas: 3 }),
				liveSettings: set({ memoryBytes: 512 * MB, replicas: 1 }),
			}),
		).toBe('Books about 256 MB: half its ceiling, until it has run a day.')
	})
})
