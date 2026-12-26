/** The value that means every part, in an address (?part=all) and in a form's choice. */
export const EVERY_PART = 'all'

/** An address with a part chosen in it, the rest of it kept; with none, or every part, the address as it is. */
export function partHref(href: string, part?: string) {
	if (!part || part === EVERY_PART) return href
	const u = new URL(href, 'http://x')
	u.searchParams.set('part', part)
	return `${u.pathname}${u.search}`
}
