// The compare screens (web/visual/screens.mjs) know which drawing they were written for, and compare.mjs
// refuses the wrong pairing instead of measuring nothing (#1508 item 7).
import { describe, expect, it } from 'vitest'

// A variable path keeps the type check out of a plain .mjs file.
const path = '../../visual/screens.mjs'
const mod: {
	SCREENS: Record<string, unknown>
	V6_KEYED: string[]
	BOTH_DRAWINGS: string[]
	drawingProblem: (name: string, v7: boolean) => string
} = await import(/* @vite-ignore */ path)

describe('compare screens and their drawing', () => {
	it('lists only screens that exist', () => {
		for (const name of mod.V6_KEYED) expect(Object.keys(mod.SCREENS), name).toContain(name)
	})

	it('refuses a v6-keyed screen under --v7, and a v7 screen without it', () => {
		expect(mod.drawingProblem('apps', true)).toMatch(/still keyed to the v6 drawing/)
		expect(mod.drawingProblem('apps7', false)).toMatch(/run it with --v7/)
		expect(mod.drawingProblem('apps', false)).toBe('')
		expect(mod.drawingProblem('apps7', true)).toBe('')
	})

	it('a screen valid in either drawing runs under both', () => {
		expect(mod.BOTH_DRAWINGS).toContain('notfound')
		expect(mod.V6_KEYED).not.toContain('notfound')
		// Written out, not derived from the lists: notfound is the same page in v6 and v7.
		expect(mod.drawingProblem('notfound', false)).toBe('')
		expect(mod.drawingProblem('notfound', true)).toBe('')
	})

	it('every screen is accepted under at least one drawing', () => {
		for (const name of Object.keys(mod.SCREENS)) {
			const ok = mod.drawingProblem(name, false) === '' || mod.drawingProblem(name, true) === ''
			expect(ok, name).toBe(true)
		}
	})
})
