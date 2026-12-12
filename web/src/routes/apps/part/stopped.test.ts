// Tests for putting a stopped copy's kept lines among found lines (#960).
import { describe, expect, it } from 'vitest'
import type { CopyDeath, KeptLine, StoppedCopy } from '@/api/observe'
import { bannerText, stopMarks, withStopped } from '@/routes/apps/part/stopped'

const line = (at: string, text: string, container = 'c-1'): KeptLine => ({
	at,
	stream: 'stdout',
	text,
	container,
})
const copy = (lines: KeptLine[], over: Partial<StoppedCopy> = {}): StoppedCopy => ({
	serviceId: 's1',
	part: 'Worker',
	container: 'c-1',
	copy: 1,
	stoppedAt: '2026-11-29T20:43:13Z',
	exitCode: 1,
	replaced: false,
	lines,
	...over,
})
const make = (l: KeptLine) => l

describe('withStopped', () => {
	const kept = [line('2026-11-29T20:43:09Z', 'starting'), line('2026-11-29T20:43:12Z', 'Error: no database')]

	it('adds the kept lines of a stopped copy that fall in the time searched', () => {
		const out = withStopped(
			[],
			[copy(kept)],
			{ from: '2026-11-29T20:00:00Z', to: '2026-11-29T21:00:00Z' },
			make,
		)
		expect(out.map((l) => l.text)).toEqual(['starting', 'Error: no database'])
		expect(out.every((l) => l.copy?.container === 'c-1')).toBe(true)
	})

	it('leaves out lines outside the time searched and lines that do not match the text', () => {
		const out = withStopped(
			[],
			[copy(kept)],
			{ from: '2026-11-29T20:43:10Z', to: '2026-11-29T21:00:00Z', text: 'ERROR' },
			make,
		)
		expect(out.map((l) => l.text)).toEqual(['Error: no database'])
		expect(
			withStopped([], [copy(kept)], { from: '2026-11-29T21:00:00Z', to: '2026-11-29T22:00:00Z' }, make),
		).toEqual([])
	})

	it('shows a line once when the search found it too, and marks it as from the stopped copy', () => {
		const found = [{ ...line('2026-11-29T20:43:12Z', 'Error: no database'), serviceId: 's1' }]
		const out = withStopped(
			found,
			[copy(kept)],
			{ from: '2026-11-29T20:00:00Z', to: '2026-11-29T21:00:00Z' },
			make,
		)
		expect(out.filter((l) => l.text === 'Error: no database')).toHaveLength(1)
		expect(out.find((l) => l.text === 'Error: no database')?.copy).toBeTruthy()
	})

	it('keeps lines of a copy that is still running unmarked', () => {
		const running = [{ ...line('2026-11-29T20:50:00Z', 'ok', 'c-9'), serviceId: 's1' }]
		const out = withStopped(running, [copy(kept)], {}, make)
		expect(out.find((l) => l.text === 'ok')?.copy).toBeUndefined()
	})

	it('shows both of two identical kept lines when the search found only one (#1836)', () => {
		const twice = [line('2026-11-29T20:43:12Z', 'retrying'), line('2026-11-29T20:43:12Z', 'retrying')]
		const found = [{ ...line('2026-11-29T20:43:12Z', 'retrying'), serviceId: 's1' }]
		const out = withStopped(
			found,
			[copy(twice)],
			{ from: '2026-11-29T20:00:00Z', to: '2026-11-29T21:00:00Z' },
			make,
		)
		expect(out.filter((l) => l.text === 'retrying')).toHaveLength(2)
		// Both found: still two, not four.
		const both = [found[0], { ...found[0] }]
		expect(withStopped(both, [copy(twice)], {}, make).filter((l) => l.text === 'retrying')).toHaveLength(2)
	})

	it("takes only the chosen part's copies", () => {
		const out = withStopped([], [copy(kept, { serviceId: 's2' })], { serviceId: 's1' }, make)
		expect(out).toEqual([])
	})
})

describe('bannerText', () => {
	it('names the copy, how it ended and when', () => {
		expect(bannerText(copy([]), 'Worker')).toMatch(
			/^From Worker's copy 1, which stopped on its own at .* \(exit code 1\)$/,
		)
		expect(bannerText(copy([], { replaced: true, exitCode: null }), 'Worker')).toMatch(
			/^From Worker's copy 1, which was replaced at [^(]*$/,
		)
	})
})

describe('stopMarks (#1785)', () => {
	const death = (over: Partial<CopyDeath> = {}): CopyDeath => ({
		serviceId: 's1',
		part: 'web',
		container: 'c-1',
		copy: 1,
		at: '2026-12-11T03:18:53Z',
		exitCode: 137,
		oomKilled: true,
		...over,
	})
	const f = { from: '2026-12-11T02:30:00Z', to: '2026-12-11T03:30:00Z' }
	const f2 = { from: '2026-11-29T20:00:00Z', to: '2026-11-29T21:00:00Z' }

	it('says a copy that died silently stopped, and that it was killed for memory', () => {
		const out = stopMarks([], [death()], f)
		expect(out).toHaveLength(1)
		expect(out[0]).toMatchObject({
			at: '2026-12-11T03:18:53Z',
			stream: 'stackstead',
			level: 'error',
			serviceId: 's1',
		})
		expect(out[0].text).toMatch(
			/^Stackstead: web's copy 1 stopped on its own: killed for using all of its memory \(exit code 137\)\.$/,
		)
	})

	it('says how a copy ended when it was not memory, and when its end is unknown', () => {
		expect(stopMarks([], [death({ oomKilled: false, exitCode: 1 })], f)[0].text).toBe(
			"Stackstead: web's copy 1 stopped on its own (exit code 1).",
		)
		expect(stopMarks([], [death({ oomKilled: false, exitCode: null })], f)[0].text).toBe(
			"Stackstead: web's copy 1 stopped on its own.",
		)
	})

	it('marks a stopped copy, even one that wrote nothing, and a replaced one as Stackstead stopping it', () => {
		const out = stopMarks(
			[
				copy([], { part: 'web', stoppedAt: '2026-12-11T03:00:00Z', exitCode: 1 }),
				copy([], {
					part: 'web',
					container: 'c-2',
					copy: 2,
					stoppedAt: '2026-12-11T03:10:00Z',
					replaced: true,
					exitCode: null,
				}),
			],
			[],
			f,
		)
		expect(out.map((m) => [m.text, m.level])).toEqual([
			["Stackstead: web's copy 1 stopped on its own (exit code 1).", 'error'],
			["Stackstead: web's copy 2 was stopped by Stackstead to be replaced.", undefined],
		])
	})

	it('says a copy once when both its death and its kept lines are known, with the memory kill', () => {
		const out = stopMarks(
			[copy([], { part: 'web', stoppedAt: '2026-12-11T03:18:55Z', exitCode: 137 })],
			[death({ at: '2026-12-11T03:18:53Z' })],
			f,
		)
		expect(out).toHaveLength(1)
		expect(out[0].text).toMatch(/killed for using all of its memory/)
	})

	it('says every death close to a stopped copy but one, which the copy already tells (#1786)', () => {
		const out = stopMarks(
			[copy([], { stoppedAt: '2026-12-11T03:18:55Z', container: 'c-1', exitCode: 1 })],
			[
				death({ at: '2026-12-11T03:18:53Z', oomKilled: false, exitCode: 1 }),
				death({ at: '2026-12-11T03:19:40Z', oomKilled: false, exitCode: 1 }),
				death({ at: '2026-12-11T03:20:20Z', oomKilled: false, exitCode: 1 }),
			],
			f,
		)
		expect(out.map((m) => m.at).sort()).toEqual([
			'2026-12-11T03:18:55Z',
			'2026-12-11T03:19:40Z',
			'2026-12-11T03:20:20Z',
		])
	})

	it('says a crash up to 3 minutes before a replaced copy on its own (#1851)', () => {
		const out = stopMarks(
			[copy([], { part: 'web', stoppedAt: '2026-12-11T03:20:00Z', replaced: true, exitCode: null })],
			[death({ at: '2026-12-11T03:18:53Z', oomKilled: false, exitCode: 1 })],
			f,
		)
		expect(out.map((m) => m.text).sort()).toEqual([
			"Stackstead: web's copy 1 stopped on its own (exit code 1).",
			"Stackstead: web's copy 1 was stopped by Stackstead to be replaced.",
		])
	})

	it('keeps to the time searched and the part chosen', () => {
		expect(stopMarks([], [death({ at: '2026-12-11T01:00:00Z' })], f)).toEqual([])
		expect(stopMarks([], [death()], { ...f, serviceId: 's2' })).toEqual([])
	})

	it('says the last peak and the limit of a copy that stopped on its own (#1795)', () => {
		const MB = 1024 ** 2
		const peak = { peakBytes: 740 * MB, limitBytes: 768 * MB }
		expect(stopMarks([copy([], peak)], [], f2)[0].text).toBe(
			"Stackstead: Worker's copy 1 stopped on its own (exit code 1), after using 740 MB of its 768 MB.",
		)
		// From a death too, and with no limit it says only what was used.
		expect(stopMarks([], [death({ oomKilled: false, exitCode: 1, ...peak })], f)[0].text).toBe(
			"Stackstead: web's copy 1 stopped on its own (exit code 1), after using 740 MB of its 768 MB.",
		)
		expect(stopMarks([], [death({ oomKilled: false, exitCode: null, peakBytes: 740 * MB })], f)[0].text).toBe(
			"Stackstead: web's copy 1 stopped on its own, after using 740 MB.",
		)
	})

	it('keeps the words as they were with no peak known, for a memory kill and for a replaced copy', () => {
		const MB = 1024 ** 2
		expect(stopMarks([copy([])], [], f2)[0].text).toBe(
			"Stackstead: Worker's copy 1 stopped on its own (exit code 1).",
		)
		expect(stopMarks([], [death({ peakBytes: 768 * MB, limitBytes: 768 * MB })], f)[0].text).toBe(
			"Stackstead: web's copy 1 stopped on its own: killed for using all of its memory (exit code 137).",
		)
		expect(stopMarks([copy([], { replaced: true, exitCode: null, peakBytes: 5 * MB })], [], f2)[0].text).toBe(
			"Stackstead: Worker's copy 1 was stopped by Stackstead to be replaced.",
		)
	})
})
