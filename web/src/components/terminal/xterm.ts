// The terminal on screen (Phase 9, task 5): xterm.js 6 with its fit,
// web-links, search and clipboard add-ons, behind a small interface so the
// page can load it only when a terminal opens, and tests can stand in for it.
import { ClipboardAddon } from '@xterm/addon-clipboard'
import { FitAddon } from '@xterm/addon-fit'
import { SearchAddon } from '@xterm/addon-search'
import { WebLinksAddon } from '@xterm/addon-web-links'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { themeColour } from './colour'

/**
 * Narrower than this is a page still settling, not a terminal (a 320 px phone has over 25). xterm keeps
 * its cursor inside a narrower screen and does not move it back when the screen widens, so one fit to
 * such a box leaves the cursor in the middle of the prompt (#2191).
 */
export const MIN_COLS = 20

/** What the page needs from the terminal on screen. */
export type Screen = {
	write: (data: string) => void
	/** Typed keys and pasted text, as the shell should get them. */
	onData: (cb: (data: string) => void) => void
	/** Sees each key first; return false to keep it from the shell. */
	onKey: (cb: (e: KeyboardEvent) => boolean) => void
	/** Fits the terminal to its box; returns its size, or null while the box is too narrow to be real. */
	fit: () => { cols: number; rows: number } | null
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

/** The factor that makes xterm's rows lineHeight × size apart: its cell is the font's own height. */
export function rowFactor(el: HTMLElement, family: string, size: number, lineHeight: number) {
	const probe = document.createElement('span')
	probe.style.position = 'absolute'
	probe.style.visibility = 'hidden'
	probe.style.whiteSpace = 'pre'
	probe.style.fontFamily = family
	probe.style.fontSize = `${size}px`
	probe.style.lineHeight = 'normal'
	probe.textContent = 'W'
	el.appendChild(probe)
	const h = probe.getBoundingClientRect().height
	probe.remove()
	return h > 0 ? Math.max(1, (size * lineHeight) / h) : lineHeight
}

/** Opens a terminal in el. */
export function makeScreen(el: HTMLElement): Screen {
	// The box's own colours: the first ancestor that paints a background.
	let painted: HTMLElement | null = el
	while (painted && /rgba\(0, 0, 0, 0\)|transparent/.test(getComputedStyle(painted).backgroundColor))
		painted = painted.parentElement
	const css = getComputedStyle(painted ?? el)
	const green = themeColour('--term-ok')
	// The box's own type (the v7 drawing .t7-box): its family, size and line height come from the
	// box's classes (font-mono, text-more, leading-term), not from numbers written here.
	const box = getComputedStyle(el)
	const size = Number.parseFloat(box.fontSize)
	const line = Number.parseFloat(box.lineHeight)
	const term = new Terminal({
		cursorBlink: true,
		fontFamily: box.fontFamily,
		...(size > 0 && { fontSize: size }),
		// xterm multiplies its own cell's height, which is taller than the font's size, so the
		// factor that puts rows the box's line height apart is worked out from it.
		...(size > 0 && line > 0 && { lineHeight: rowFactor(el, box.fontFamily, size, line / size) }),
		scrollback: 5000,
		// The words in the box's own colour, not the panel's inherited ink; the prompt's green
		// is the drawing's (the v7 drawing .t7-in .g), from the theme's --term-ok.
		theme: {
			background: css.backgroundColor,
			foreground: box.color,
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
				const to = fit.proposeDimensions()
				if (!to || !(to.cols >= MIN_COLS)) return null
				fit.fit()
			} catch {
				return null // not laid out yet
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
