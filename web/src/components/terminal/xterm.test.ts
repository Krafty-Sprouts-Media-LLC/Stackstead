// The terminal on screen takes the drawing's green for a coloured prompt from the theme's
// --term-ok (redesign/v7 .t7-in .g), not from a colour written in the code.
import { afterEach, describe, expect, it, vi } from 'vitest'

const opened: { theme: Record<string, string> }[] = []

vi.mock('@xterm/xterm', () => ({
	Terminal: class {
		constructor(o: { theme: Record<string, string> }) {
			opened.push(o)
		}
		loadAddon() {}
		open() {}
	},
}))
vi.mock('@xterm/xterm/css/xterm.css', () => ({}))
vi.mock('@xterm/addon-clipboard', () => ({ ClipboardAddon: class {} }))
vi.mock('@xterm/addon-fit', () => ({ FitAddon: class {} }))
vi.mock('@xterm/addon-search', () => ({ SearchAddon: class {} }))
vi.mock('@xterm/addon-web-links', () => ({ WebLinksAddon: class {} }))

afterEach(() => {
	document.documentElement.style.removeProperty('--term-ok')
	opened.length = 0
})

describe('the terminal on screen', () => {
	it('shows a green prompt in the theme green (--term-ok)', async () => {
		document.documentElement.style.setProperty('--term-ok', '#7fd4a0')
		const { makeScreen } = await import('./xterm')
		makeScreen(document.createElement('div'))
		expect(opened[0].theme.green).toBe('#7fd4a0')
		expect(opened[0].theme.brightGreen).toBe('#7fd4a0')
	})

	it('leaves xterm its own green when the theme has none', async () => {
		const { makeScreen } = await import('./xterm')
		makeScreen(document.createElement('div'))
		expect(opened[0].theme.green).toBeUndefined()
	})
})
