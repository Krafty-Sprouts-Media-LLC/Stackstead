// The drift guard's finders: pure functions over a file's text, so they can be
// tested on small strings and then run over the whole of src/.

/** Removes comments, so issue numbers like (#414) and prose are not read as colours. */
export function stripComments(src: string): string {
	return src
		.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
		.replace(/(^|[^:'"`])\/\/.*$/gm, '$1')
}

const HEX = /(["'`[\s(:=])#([0-9a-fA-F]{3,8})(?=["'`\]\s);,])/g

/** Raw colours: hex values in a colour position, and rgb(), hsl(), oklch(). */
export function rawColours(src: string): string[] {
	const code = stripComments(src)
	const out: string[] = []
	for (const m of code.matchAll(HEX)) if ([3, 4, 6, 8].includes(m[2].length)) out.push(`#${m[2]}`)
	for (const m of code.matchAll(/\b(?:rgba?|hsla?|oklch|oklab|lab|lch)\(/g)) out.push(m[0])
	return out
}

const PALETTE =
	/\b(?:text|bg|border|fill|stroke|ring|from|to|via|outline|decoration|divide|shadow|accent|caret|placeholder)-(?:(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}|white|black)\b/g

/** Tailwind's own palette colours, which bypass the tokens. */
export function paletteColours(src: string): string[] {
	return [...stripComments(src).matchAll(PALETTE)].map((m) => m[0])
}

/** Arbitrary Tailwind values: w-[232px], text-[13.5px], bg-[...], and variants like [&_svg]:... */
export function arbitraryValues(src: string): string[] {
	return [...stripComments(src).matchAll(/(?<![\w-])(?:[\w:-]*-)?\[[^\]\s"'`]+\](?:[:/][\w-]+)?/g)]
		.map((m) => m[0])
		.filter((v) => /^[\w:-]*-\[/.test(v) || /^\[&/.test(v))
}

/**
 * Spacing classes with a step the scale does not have: Tailwind steps the scale by .25, so
 * top-0.625 or px-1.125 is dropped with no error and the box sits where it was not meant to (#1430).
 */
export function unsteppedSpacing(src: string): string[] {
	return [
		...stripComments(src).matchAll(
			/(?<![\w.-])(?:[a-z-]+:)*-?(?:top|left|right|bottom|inset|inset-x|inset-y|p|px|py|pt|pb|pl|pr|ps|pe|m|mx|my|mt|mb|ml|mr|w|h|size|gap|gap-x|gap-y|min-w|min-h|max-w|max-h|translate-x|translate-y|space-x|space-y)-(\d+\.\d+)(?![\w.])/g,
		),
	]
		.filter((m) => (Number(m[1]) * 4) % 1 !== 0)
		.map((m) => m[0])
}
