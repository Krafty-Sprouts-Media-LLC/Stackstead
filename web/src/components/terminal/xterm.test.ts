// The terminal on screen takes the drawing's green for a coloured prompt from the theme's
// --term-ok (the v7 drawing .t7-in .g), not from a colour written in the code.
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
const box = { cols: 100, fits: 0 }
vi.mock('@xterm/addon-fit', () => ({
	FitAddon: class {
		proposeDimensions = () => ({ cols: box.cols, rows: 30 })
		fit = () => {
			box.fits++
		}
	},
}))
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

	// #2191: xterm keeps its cursor inside a narrower screen and never moves it back.
	it('is not fitted to a box too narrow to be real', async () => {
		const { makeScreen, MIN_COLS } = await import('./xterm')
		const s = makeScreen(document.createElement('div'))
		box.cols = 9
		expect(s.fit()).toBeNull()
		box.cols = Number.NaN
		expect(s.fit()).toBeNull()
		expect(box.fits).toBe(0)
		box.cols = MIN_COLS
		expect(s.fit()).not.toBeNull()
		expect(box.fits).toBe(1)
	})
})
