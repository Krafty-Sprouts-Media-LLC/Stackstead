// The terminal on screen (Phase 9, task 5): xterm.js 6 with its fit,
// web-links, search and clipboard add-ons, behind a small interface so the
// page can load it only when a terminal opens, and tests can stand in for it.
import { ClipboardAddon } from '@xterm/addon-clipboard'
import { FitAddon } from '@xterm/addon-fit'
import { SearchAddon } from '@xterm/addon-search'
import { WebLinksAddon } from '@xterm/addon-web-links'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'

/** What the page needs from the terminal on screen. */
export type Screen = {
	write: (data: string) => void
	/** Typed keys and pasted text, as the shell should get them. */
	onData: (cb: (data: string) => void) => void
	/** Sees each key first; return false to keep it from the shell. */
	onKey: (cb: (e: KeyboardEvent) => boolean) => void
	/** Fits the terminal to its box; returns its size. */
	fit: () => { cols: number; rows: number }
	focus: () => void
	hasSelection: () => boolean
	getSelection: () => string
	selectAll: () => void
	/** Pastes as typed text, bracketed when the shell asks for it. */
	paste: (text: string) => void
	/** Finds text in what is on screen and above it; false when not found. */
	find: (text: string, back?: boolean) => boolean
	/** Clears what is on screen and above it. */
	clear: () => void
	dispose: () => void
}

/** Opens a terminal in el. */
export function makeScreen(el: HTMLElement): Screen {
	// The box's own colours: the first ancestor that paints a background.
	let painted: HTMLElement | null = el
	while (painted && /rgba\(0, 0, 0, 0\)|transparent/.test(getComputedStyle(painted).backgroundColor))
		painted = painted.parentElement
	const css = getComputedStyle(painted ?? el)
	const green = getComputedStyle(document.documentElement).getPropertyValue('--term-ok').trim()
	const term = new Terminal({
		cursorBlink: true,
		fontFamily: '"Geist Mono Variable", ui-monospace, monospace',
		fontSize: 13,
		// The drawing's 1.7 (redesign/v7 .t7-box).
		lineHeight: 1.7,
		scrollback: 5000,
		// The prompt's green is the drawing's (redesign/v7 .t7-in .g), from the theme's --term-ok:
		// a shell that colours its prompt green shows it as drawn.
		theme: {
			background: css.backgroundColor,
			foreground: css.color,
			...(green && { green, brightGreen: green }),
		},
	})
	const fit = new FitAddon()
	const search = new SearchAddon()
	term.loadAddon(fit)
	term.loadAddon(search)
	term.loadAddon(new WebLinksAddon())
	term.loadAddon(new ClipboardAddon())
	term.open(el)
	return {
		write: (d) => term.write(d),
		onData: (cb) => {
			term.onData(cb)
		},
		onKey: (cb) => term.attachCustomKeyEventHandler(cb),
		fit: () => {
			try {
				fit.fit()
			} catch {
				// not laid out yet
			}
			return { cols: term.cols, rows: term.rows }
		},
		focus: () => term.focus(),
		hasSelection: () => term.hasSelection(),
		getSelection: () => term.getSelection(),
		selectAll: () => term.selectAll(),
		paste: (t) => term.paste(t),
		find: (t, back) => (back ? search.findPrevious(t) : search.findNext(t)),
		clear: () => term.clear(),
		dispose: () => term.dispose(),
	}
}
