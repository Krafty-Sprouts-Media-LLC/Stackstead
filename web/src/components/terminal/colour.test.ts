// The terminal's quiet lines take their colour from the theme (--term-quiet), not from the code.
import { afterEach, describe, expect, it } from 'vitest'
import { inColour } from './colour'

afterEach(() => document.documentElement.style.removeProperty('--term-quiet'))

describe('a line in a theme colour', () => {
	it('writes the theme colour as a 24-bit escape', () => {
		document.documentElement.style.setProperty('--term-quiet', '#8b93a1')
		expect(inColour('--term-quiet', 'Ended.')).toBe('\x1b[38;2;139;147;161mEnded.\x1b[0m')
		document.documentElement.style.setProperty('--term-quiet', 'rgb(1, 2, 3)')
		expect(inColour('--term-quiet', 'Ended.')).toBe('\x1b[38;2;1;2;3mEnded.\x1b[0m')
	})
	it('writes the words alone when the theme has no such colour', () => {
		expect(inColour('--term-quiet', 'Ended.')).toBe('Ended.')
	})
})
