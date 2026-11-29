// Tests for putting a stopped copy's kept lines among found lines (#960).
import { describe, expect, it } from 'vitest'
import type { KeptLine, StoppedCopy } from '@/api/observe'
import { bannerText, withStopped } from '@/routes/apps/part/stopped'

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
