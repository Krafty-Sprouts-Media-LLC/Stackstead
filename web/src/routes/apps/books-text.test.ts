// What a part's settings say it sets aside on its server (#1724, #1808): a scheduled part
// counts one copy, as the server's total counts it; a paused part sets nothing aside, even
// with a schedule. The value is short; the explanation is a note in plain words.
import { describe, expect, it } from 'vitest'
import { booksLine, portsLine, volumesLine } from './AppSettings'

const MB = 2 ** 20
type Settings = Parameters<typeof booksLine>[0]['settings']
const set = (x: Partial<Settings>) => x as Settings
const base = { bookedBytes: 256 * MB, bookedWhy: 'half' as const, bookedPeakBytes: 0, liveSettings: null }
const KEEPS = "Stackstead keeps this much of biokpo's memory free for it, so other apps can't take it."
const HALF = `${KEEPS} Until it has run for a day, that's half of its 512 MB limit; then it follows what it really uses.`
const SCHEDULE = " It's kept free even between runs, so the memory is there when its schedule starts it."

describe('booksLine', () => {
	it("yours: what the owner's own parts of its kind use (#2034)", () => {
		expect(
			booksLine(
				{ ...base, bookedBytes: 320 * MB, bookedWhy: 'yours', settings: set({ memoryBytes: 512 * MB }) },
				'biokpo',
			),
		).toEqual({
			text: 'about 320 MB',
			note: `${KEEPS} Until it has run for a day, that's what your own parts of this kind use at their busiest; then it follows what it really uses.`,
		})
	})
	it('full: kept at its whole limit, whatever it uses (#2034)', () => {
		expect(
			booksLine(
				{ ...base, bookedBytes: 3072 * MB, bookedWhy: 'full', settings: set({ memoryBytes: 3072 * MB }) },
				'biokpo',
			),
		).toEqual({
			text: '3 GB',
			note: `${KEEPS} Kept at its whole limit, whatever it uses, as Keep its full size is on.`,
		})
	})
	it('half: the text is short, the note names the server and the limit', () => {
		expect(booksLine({ ...base, settings: set({ memoryBytes: 512 * MB }) }, 'biokpo')).toEqual({
			text: 'about 256 MB',
			note: HALF,
		})
	})
	it('measured: its busiest moment this week, plus a quarter', () => {
		expect(
			booksLine(
				{
					bookedBytes: 448 * MB,
					bookedWhy: 'measured',
					bookedPeakBytes: 336 * MB,
					liveSettings: null,
					settings: set({ memoryBytes: 1024 * MB }),
				},
				'biokpo',
			),
		).toEqual({
			text: '448 MB',
			note: `${KEEPS} It follows what the part really uses: its busiest moment this week was 336 MB, and it keeps a quarter more for room.`,
		})
	})
	it('measured, held down by its limit', () => {
		const r = booksLine(
			{
				bookedBytes: 384 * MB,
				bookedWhy: 'measured',
				bookedPeakBytes: 336 * MB,
				liveSettings: null,
				settings: set({ memoryBytes: 384 * MB }),
			},
			'biokpo',
		)
		expect(r.text).toBe('384 MB')
		expect(r.note).toBe(
			`${KEEPS} It follows what the part really uses: its busiest moment this week was 336 MB, but a quarter more would pass its 384 MB limit, so the limit is what it keeps.`,
		)
	})
	it('kind: the usual figure for this kind of part', () => {
		expect(booksLine({ ...base, bookedWhy: 'kind', settings: set({}) }, 'biokpo').note).toBe(
			`${KEEPS} Until it has run for a day, that's the usual figure for this kind of part; then it follows what it really uses.`,
		)
	})
	it('none: no limit to halve', () => {
		expect(booksLine({ ...base, bookedWhy: 'no-ceiling', settings: set({}) }, 'biokpo').note).toBe(
			`${KEEPS} It has no memory limit, so until it has run for a day this is a starting guess; then it follows what it really uses.`,
		)
	})
	it('half: the 128 MB floor and the limit are said', () => {
		const note = (limit: number, booked: number) =>
			booksLine({ ...base, bookedBytes: booked * MB, settings: set({ memoryBytes: limit * MB }) }, 'biokpo')
				.note
		expect(note(200, 128)).toContain(
			"that's half of its 200 MB limit, and never less than 128 MB; then it follows",
		)
		expect(note(128, 128)).toContain("that's all of its 128 MB limit; then it follows")
		expect(note(512, 256)).toContain("that's half of its 512 MB limit; then it follows")
		expect(booksLine({ ...base, settings: set({}) }, 'biokpo').note).toContain(
			"that's half of its memory limit; then",
		)
	})
	it('kind: held down by its limit says all of the limit', () => {
		expect(
			booksLine({ ...base, bookedWhy: 'kind', settings: set({ memoryBytes: 256 * MB }) }, 'biokpo').note,
		).toContain("that's all of its 256 MB limit, as the usual figure for this kind of part is at least that;")
	})
	it('a paused part sets nothing aside, schedule or not', () => {
		expect(booksLine({ ...base, settings: set({ paused: true, schedule: '0 * * * *' }) }, 'biokpo')).toEqual({
			text: 'Nothing',
			note: "It's stopped, so nothing is set aside for it on biokpo.",
		})
	})
	it('a scheduled part says it is kept free between runs', () => {
		const r = booksLine(
			{ ...base, settings: set({ memoryBytes: 512 * MB, schedule: '0 * * * *' }) },
			'biokpo',
		)
		expect(r.note).toBe(HALF + SCHEDULE)
	})
	it('reads the deployed schedule, not one only saved', () => {
		const r = booksLine(
			{ ...base, settings: set({ schedule: '0 * * * *' }), liveSettings: set({ memoryBytes: 512 * MB }) },
			'biokpo',
		)
		expect(r.note).toBe(HALF)
	})
	it('a deployed schedule counts until the change is deployed', () => {
		expect(
			booksLine({ ...base, settings: set({}), liveSettings: set({ schedule: '0 * * * *' }) }, 'biokpo').note,
		).toMatch(/when its schedule starts it\.$/)
	})
	it('a pause only saved still sets memory aside', () => {
		expect(
			booksLine(
				{ ...base, settings: set({ paused: true }), liveSettings: set({ memoryBytes: 512 * MB }) },
				'biokpo',
			).text,
		).toBe('about 256 MB')
	})
	// #1757: the server counts each copy, so the note says the figure is per copy.
	it('a part with several copies says each has this much', () => {
		const r = booksLine({ ...base, settings: set({ memoryBytes: 512 * MB, replicas: 3 }) }, 'biokpo')
		expect(r.note).toBe(`${HALF} Each of its 3 copies has this much set aside.`)
	})
	it('counts the deployed copies, not ones only saved', () => {
		const r = booksLine(
			{ ...base, settings: set({ replicas: 3 }), liveSettings: set({ memoryBytes: 512 * MB, replicas: 1 }) },
			'biokpo',
		)
		expect(r.note).toBe(HALF)
	})
	it('without a server name it says "its server"', () => {
		expect(booksLine({ ...base, settings: set({ memoryBytes: 512 * MB }) }).note).toContain(
			"of its server's memory",
		)
	})
})

describe('volumesLine (#1808)', () => {
	it('keeps the value short and puts where each is kept in the note', () => {
		expect(
			volumesLine([
				{ name: 'data', path: '/var/lib/data' },
				{ name: 'logs', path: '/logs', readOnly: true },
			]),
		).toEqual({
			text: '2 volumes',
			note: 'data at /var/lib/data, logs at /logs (read-only)',
		})
		expect(volumesLine([{ name: 'data', path: '/d' }]).text).toBe('1 volume')
		expect(volumesLine([])).toEqual({ text: 'None' })
	})
})

describe('portsLine (#1808)', () => {
	it('a count, with each port as a note', () => {
		expect(
			portsLine([
				{ host: 25, container: 25 },
				{ host: 1883, container: 1883, proto: 'udp' },
			]),
		).toEqual({
			text: '2 ports',
			note: '25 → 25/tcp, 1883 → 1883/udp',
		})
		expect(portsLine([])).toEqual({ text: 'None' })
	})
})
