// The terminal's colours from the theme (styles.css), not written in the code: xterm's
// green, and the quiet lines the page writes into the box. Kept apart from xterm.ts,
// which is loaded only when a terminal opens.

/** A colour the theme names (a CSS variable on the page), or "" when it has none. */
export function themeColour(name: string) {
	return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
}

/**
 * Text in a theme colour, as the terminal writes it: a 24-bit colour escape from the
 * variable's value (#rrggbb or rgb()), or the text alone when the theme has none.
 */
export function inColour(name: string, text: string) {
	const v = themeColour(name)
	const hex = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(v)
	const rgb = /^rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)/.exec(v)
	const c = hex ? hex.slice(1).map((x) => Number.parseInt(x, 16)) : rgb ? rgb.slice(1).map(Number) : null
	return c ? `\x1b[38;2;${c.join(';')}m${text}\x1b[0m` : text
}
